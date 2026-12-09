// Ported from Ghostty src/terminal/snapshot/history.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

// zig: terminal/snapshot/history.zig: HISTORY header golden encoding and decoding
func TestHistoryHeaderGoldenEncodingAndDecoding(t *testing.T) {
	fixture := mustLoadFixture(t, "history-header-v1.hex")
	want := HistoryHeader{
		Key:       screen.Alternate,
		PageCount: 0x01020304,
	}

	var buf bytes.Buffer
	if err := want.encode(&buf); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "history-header-v1.hex", fixture, buf.Bytes())
	if len(fixture) != historyHeaderLen {
		t.Fatalf("fixture len = %d, want %d", len(fixture), historyHeaderLen)
	}

	got, err := decodeHistoryHeader(bytes.NewReader(fixture))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	for l := range historyHeaderLen {
		_, err := decodeHistoryHeader(bytes.NewReader(fixture[:l]))
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("len=%d: got %v, want ErrUnexpectedEOF", l, err)
		}
	}

	invKey := append([]byte(nil), fixture...)
	invKey[0] = 2
	if _, err := decodeHistoryHeader(bytes.NewReader(invKey)); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("invalid key got %v, want ErrInvalidKey", err)
	}
}

// zig: terminal/snapshot/history.zig: HISTORY encodes newest first and restores complete history
func TestHistoryEncodesNewestFirstAndRestoresCompleteHistory(t *testing.T) {
	probe := screen.New(screen.Options{Cols: 80, Rows: 1, MaxScrollbackBytes: zeroIntPtr()})
	pageRows := int(probe.Pages.TopLeft(point.Screen).Node.Capacity().Rows)
	screenRows := pageRows + 1

	srcScreen := screen.New(screen.Options{Cols: 80, Rows: screenRows})
	srcScreen.CursorAbsolute(0, screenRows-1)
	for countListPages(srcScreen.Pages) < 4 {
		writeTestStringToScreen(srcScreen, "\n")
	}

	activeTop := srcScreen.Pages.TopLeft(point.Active)
	newestHistory := activeTop.Node.Prev()
	oldestHistory := newestHistory.Prev()
	if srcScreen.Pages.TopLeft(point.Screen).Node != oldestHistory || oldestHistory.Prev() != nil {
		t.Fatalf("unexpected history layout")
	}

	rOld, cOld := oldestHistory.Page().RowAndCell(0, 0)
	*cOld = page.NewCell('A')
	cOld.SetSemanticContent(page.SemanticPromptContent)
	rOld.SetBlank(false)

	rNew, cNew := newestHistory.Page().RowAndCell(0, 0)
	*cNew = page.NewCell('B')
	rNew.SetBlank(false)

	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	if err := encodeScreen(srcScreen, screen.Primary, &rw); err != nil {
		t.Fatal(err)
	}
	historyOffset := dst.Len()
	if err := encodeHistory(srcScreen, screen.Primary, &rw, nil); err != nil {
		t.Fatal(err)
	}

	// Inspect HISTORY manifest and PAGE records independently (newest first).
	histSrc := bytes.NewReader(dst.Bytes()[historyOffset:])
	rr, err := initRecordReader(histSrc)
	if err != nil {
		t.Fatal(err)
	}
	if rr.header.Tag != TagHistory {
		t.Fatalf("tag = %v, want TagHistory", rr.header.Tag)
	}
	hh, err := decodeHistoryHeader(rr.payloadReader())
	if err != nil {
		t.Fatal(err)
	}
	if err := rr.finish(); err != nil {
		t.Fatal(err)
	}
	if hh.Key != screen.Primary || hh.PageCount != 2 {
		t.Fatalf("history header = %+v", hh)
	}

	pHdr1, err := nextHeader(histSrc)
	if err != nil {
		t.Fatal(err)
	}
	decNewest, err := decodePage(histSrc, pHdr1)
	if err != nil {
		t.Fatal(err)
	}
	if _, c := decNewest.RowAndCell(0, 0); c.Codepoint() != 'B' {
		t.Fatalf("newest page marker = %#x, want 'B'", c.Codepoint())
	}

	pHdr2, err := nextHeader(histSrc)
	if err != nil {
		t.Fatal(err)
	}
	decOldest, err := decodePage(histSrc, pHdr2)
	if err != nil {
		t.Fatal(err)
	}
	if _, c := decOldest.RowAndCell(0, 0); c.Codepoint() != 'A' {
		t.Fatalf("oldest page marker = %#x, want 'A'", c.Codepoint())
	}
	if histSrc.Len() != 0 {
		t.Fatalf("trailing history bytes: %d", histSrc.Len())
	}

	// Restore SCREEN then prepend HISTORY.
	restoreSrc := bytes.NewReader(dst.Bytes())
	sHdr, err := nextHeader(restoreSrc)
	if err != nil {
		t.Fatal(err)
	}
	ds, err := decodeScreen(restoreSrc, sHdr, screen.Options{Cols: 80, Rows: screenRows})
	if err != nil {
		t.Fatal(err)
	}
	if ds.Key != screen.Primary || ds.HistoryRows != uint64(srcScreen.Pages.TotalRows()-screenRows) {
		t.Fatalf("decoded screen header mismatch")
	}
	restored := ds.Screen
	if restored.SemanticPrompt.Seen {
		t.Fatalf("semantic_prompt.seen should be false before history")
	}

	hHdr, err := nextHeader(restoreSrc)
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeHistory(restoreSrc, hHdr, screen.Primary, restored, HistoryDecodeOptions{}); err != nil {
		t.Fatal(err)
	}
	if countListPages(restored.Pages) != countListPages(srcScreen.Pages) {
		t.Fatalf("page count = %d, want %d", countListPages(restored.Pages), countListPages(srcScreen.Pages))
	}
	rOldest := restored.Pages.TopLeft(point.Screen).Node
	if _, c := rOldest.Page().RowAndCell(0, 0); c.Codepoint() != 'A' {
		t.Fatalf("restored oldest = %#x, want 'A'", c.Codepoint())
	}
	if _, c := rOldest.Next().Page().RowAndCell(0, 0); c.Codepoint() != 'B' {
		t.Fatalf("restored second = %#x, want 'B'", c.Codepoint())
	}
	if !restored.SemanticPrompt.Seen {
		t.Fatalf("semantic_prompt.seen should be true after history")
	}
	if restoreSrc.Len() != 0 {
		t.Fatalf("trailing bytes after restore: %d", restoreSrc.Len())
	}

	// Failure-path fixtures: truncate first PAGE after its header.
	encoded := append([]byte(nil), dst.Bytes()...)
	firstPageOff := historyOffset + RecordHeaderLen + historyHeaderLen
	firstPayloadLen := int(binary.LittleEndian.Uint32(encoded[firstPageOff+2 : firstPageOff+6]))
	secondPageOff := firstPageOff + RecordHeaderLen + firstPayloadLen

	truncSrc := bytes.NewReader(encoded[:secondPageOff-1])
	tsHdr, _ := nextHeader(truncSrc)
	tds, err := decodeScreen(truncSrc, tsHdr, screen.Options{Cols: 80, Rows: screenRows})
	if err != nil {
		t.Fatal(err)
	}
	truncFirst := tds.Screen.Pages.TopLeft(point.Screen).Node
	truncCount := countListPages(tds.Screen.Pages)
	thHdr, _ := nextHeader(truncSrc)
	if err := decodeHistory(truncSrc, thHdr, screen.Primary, tds.Screen, HistoryDecodeOptions{}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated history err = %v, want ErrUnexpectedEOF", err)
	}
	if countListPages(tds.Screen.Pages) != truncCount || tds.Screen.Pages.TopLeft(point.Screen).Node != truncFirst {
		t.Fatalf("truncated history mutated live screen")
	}
	tds.Screen.Pages.AssertIntegrity()
	tds.Screen.AssertIntegrity()

	// Corrupt only the older PAGE tag: newer page stays prepended.
	binary.LittleEndian.PutUint16(encoded[secondPageOff:secondPageOff+2], uint16(TagScreen))
	partSrc := bytes.NewReader(encoded)
	psHdr, _ := nextHeader(partSrc)
	pds, err := decodeScreen(partSrc, psHdr, screen.Options{Cols: 80, Rows: screenRows})
	if err != nil {
		t.Fatal(err)
	}
	beforeCount := countListPages(pds.Screen.Pages)
	phHdr, _ := nextHeader(partSrc)
	if err := decodeHistory(partSrc, phHdr, screen.Primary, pds.Screen, HistoryDecodeOptions{}); !errors.Is(err, ErrUnexpectedRecordTag) {
		t.Fatalf("partial history err = %v, want ErrUnexpectedRecordTag", err)
	}
	if countListPages(pds.Screen.Pages) != beforeCount+1 {
		t.Fatalf("partial history page count = %d, want %d", countListPages(pds.Screen.Pages), beforeCount+1)
	}
	if _, c := pds.Screen.Pages.TopLeft(point.Screen).Node.Page().RowAndCell(0, 0); c.Codepoint() != 'B' {
		t.Fatalf("partial history top marker mismatch")
	}
	if pds.Screen.SemanticPrompt.Seen {
		t.Fatalf("semantic_prompt.seen should remain false")
	}
	pds.Screen.Pages.AssertIntegrity()
	pds.Screen.AssertIntegrity()
}

// zig: terminal/snapshot/history.zig: HISTORY encodes and restores an empty sequence
func TestHistoryEncodesAndRestoresEmptySequence(t *testing.T) {
	s := screen.New(screen.Options{Cols: 2, Rows: 2})
	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	if err := encodeHistory(s, screen.Primary, &rw, nil); err != nil {
		t.Fatal(err)
	}

	inspectSrc := bytes.NewReader(dst.Bytes())
	rr, err := initRecordReader(inspectSrc)
	if err != nil {
		t.Fatal(err)
	}
	hh, err := decodeHistoryHeader(rr.payloadReader())
	if err != nil {
		t.Fatal(err)
	}
	if err := rr.finish(); err != nil {
		t.Fatal(err)
	}
	if hh.PageCount != 0 || inspectSrc.Len() != 0 {
		t.Fatalf("empty history header = %+v, rem = %d", hh, inspectSrc.Len())
	}

	decSrc := bytes.NewReader(dst.Bytes())
	initialFirst := s.Pages.TopLeft(point.Screen).Node
	hdr, _ := nextHeader(decSrc)
	if err := decodeHistory(decSrc, hdr, screen.Primary, s, HistoryDecodeOptions{Compress: true}); err != nil {
		t.Fatal(err)
	}
	if s.Pages.TopLeft(point.Screen).Node != initialFirst || decSrc.Len() != 0 {
		t.Fatalf("empty history restore altered screen")
	}
}

// zig: terminal/snapshot/history.zig: HISTORY rejects invalid routing and incomplete sequences
func TestHistoryRejectsInvalidRoutingAndIncompleteSequences(t *testing.T) {
	s := screen.New(screen.Options{Cols: 2, Rows: 2})
	cases := []struct {
		hdr  HistoryHeader
		want error
	}{
		{HistoryHeader{Key: screen.Alternate, PageCount: 0}, ErrUnexpectedScreenKey},
		{HistoryHeader{Key: screen.Primary, PageCount: 1}, io.ErrUnexpectedEOF},
	}
	for i, tc := range cases {
		var dst bytes.Buffer
		rw := newRecordWriter(&dst)
		p := rw.begin(TagHistory)
		_ = tc.hdr.encode(p)
		_ = rw.finish()

		r := bytes.NewReader(dst.Bytes())
		hdr, _ := nextHeader(r)
		if err := decodeHistory(r, hdr, screen.Primary, s, HistoryDecodeOptions{}); !errors.Is(err, tc.want) {
			t.Fatalf("case %d: got %v, want %v", i, err, tc.want)
		}
		s.Pages.AssertIntegrity()
		s.AssertIntegrity()
	}
}

// zig: terminal/snapshot/history.zig: HISTORY decode compresses history pages when requested
func TestHistoryDecodeCompressesHistoryPagesWhenRequested(t *testing.T) {
	o := screen.Options{Cols: 80, Rows: 24}

	// Numbered lines until there are several pages of history, so that the
	// comparison of the contents also checks that pages are restored in order.
	src := screen.New(o)
	for line := 0; countListPages(src.Pages) < 5; line++ {
		writeTestStringToScreen(src, fmt.Sprintf("line %d\n", line))
	}
	dump := func(s *screen.Screen) string {
		bottom, _ := s.Pages.BottomRight(point.Screen)
		return s.DumpString(s.Pages.TopLeft(point.Screen), bottom, false)
	}
	expected := dump(src)

	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	if err := encodeScreen(src, screen.Primary, &rw); err != nil {
		t.Fatal(err)
	}
	if err := encodeHistory(src, screen.Primary, &rw, nil); err != nil {
		t.Fatal(err)
	}

	for _, compress := range []bool{false, true} {
		r := bytes.NewReader(dst.Bytes())
		hdr, err := nextHeader(r)
		if err != nil {
			t.Fatal(err)
		}
		ds, err := decodeScreen(r, hdr, o)
		if err != nil {
			t.Fatal(err)
		}
		restored := ds.Screen
		if hdr, err = nextHeader(r); err != nil {
			t.Fatal(err)
		}
		if err := decodeHistory(r, hdr, screen.Primary, restored, HistoryDecodeOptions{Compress: compress}); err != nil {
			t.Fatal(err)
		}
		if got, want := countListPages(restored.Pages), countListPages(src.Pages); got != want {
			t.Fatalf("compress=%v: %d pages, want %d", compress, got, want)
		}

		// The viewport shows the active area, so every history page is off
		// screen and can be compressed. Pages in the active area never are.
		storage := func() {
			t.Helper()
			active := restored.Pages.TopLeft(point.Active).Node
			historyPages := 0
			for n := restored.Pages.First(); n != active; n = n.Next() {
				historyPages++
				if n.Compressed() != compress {
					t.Fatalf("compress=%v: a history page is compressed: %v", compress, n.Compressed())
				}
			}
			if historyPages < 3 {
				t.Fatalf("%d history pages", historyPages)
			}
			for n := active; n != nil; n = n.Next() {
				if n.Compressed() {
					t.Fatalf("compress=%v: an active page is compressed", compress)
				}
			}
			want := 0
			if compress {
				want = historyPages
			}
			if got := restored.Pages.MemoryStats().CompressedPages; got != want {
				t.Fatalf("compress=%v: %d compressed pages, want %d", compress, got, want)
			}
		}
		storage()

		if got := dump(restored); got != expected {
			t.Fatalf("compress=%v: restored contents differ", compress)
		}
		// The source restores the pages to format them. Here formatting reads
		// copies, so they stay compressed.
		storage()
	}
}
