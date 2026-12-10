package snapshot

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

func TestRecordTagKnownBounds(t *testing.T) {
	if RecordTag(0).Known() {
		t.Fatal("tag 0 unexpectedly known")
	}
	for tag := TagTerminal; tag <= TagKittyImagePagePlacements; tag++ {
		if !tag.Known() {
			t.Fatalf("tag %d expected known", tag)
		}
		if name, ok := tag.tagName(); !ok || name == "" {
			t.Fatalf("tag %d missing tagName", tag)
		}
	}
	if (TagKittyImagePagePlacements + 1).Known() {
		t.Fatalf("tag %d unexpectedly known", TagKittyImagePagePlacements+1)
	}
}

func TestContinuationEmptyPayloadValidatesCRC(t *testing.T) {
	ground := mustLoadFixture(t, "continuation-ground-v1.hex")
	corrupt := append([]byte(nil), ground...)
	corrupt[RecordHeaderLen-1] ^= 1

	src := bytes.NewReader(corrupt)
	hdr, err := nextHeader(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeContinuation(src, hdr, 0); !errors.Is(err, ErrInvalidChecksum) {
		t.Fatalf("empty continuation bad crc err = %v, want ErrInvalidChecksum", err)
	}
}

func TestStyleRejectsAllColorPaddingBytes(t *testing.T) {
	// ColorNone bytes 1, 2, 3 must all be zero.
	for _, b := range []int{1, 2, 3} {
		var raw [styleEncodedLen]byte
		raw[b] = 1
		if _, err := decodeStyle(bytes.NewReader(raw[:])); !errors.Is(err, ErrInvalidColor) {
			t.Fatalf("none byte %d err = %v, want ErrInvalidColor", b, err)
		}
	}
	// ColorPalette bytes 2, 3 must both be zero.
	for _, b := range []int{2, 3} {
		var raw [styleEncodedLen]byte
		raw[0] = styleColorPalette
		raw[b] = 1
		if _, err := decodeStyle(bytes.NewReader(raw[:])); !errors.Is(err, ErrInvalidColor) {
			t.Fatalf("palette byte %d err = %v, want ErrInvalidColor", b, err)
		}
	}
}

func TestHyperlinkDecodePageCapacityOverflowPreservesStreamAlignment(t *testing.T) {
	const sentinel byte = 0xAB

	newSmallPage := func() *page.Page {
		c := page.NewCapacity(1, 1)
		c.HyperlinkBytes = 192
		c.StringBytes = 32
		return page.New(c)
	}

	// Implicit URI larger than StringBytes must be discarded cleanly.
	{
		pg := newSmallPage()
		var buf bytes.Buffer
		if err := encodeHyperlink(page.Hyperlink{Implicit: 9, URI: strings.Repeat("u", 64)}, &buf); err != nil {
			t.Fatal(err)
		}
		buf.WriteByte(sentinel)

		r := bytes.NewReader(buf.Bytes())
		id, err := decodePageHyperlink(pg, r)
		if err != nil || id != 0 {
			t.Fatalf("implicit overflow = (%d, %v), want (0, nil)", id, err)
		}
		next, err := readByte(r)
		if err != nil || next != sentinel {
			t.Fatalf("implicit overflow next = (%#x, %v), want %#x", next, err, sentinel)
		}
	}

	// Explicit ID larger than StringBytes must discard both ID and URI cleanly.
	{
		pg := newSmallPage()
		var buf bytes.Buffer
		if err := encodeHyperlink(page.Hyperlink{Explicit: true, ID: strings.Repeat("i", 64), URI: "ok"}, &buf); err != nil {
			t.Fatal(err)
		}
		buf.WriteByte(sentinel)

		r := bytes.NewReader(buf.Bytes())
		id, err := decodePageHyperlink(pg, r)
		if err != nil || id != 0 {
			t.Fatalf("explicit id overflow = (%d, %v), want (0, nil)", id, err)
		}
		next, err := readByte(r)
		if err != nil || next != sentinel {
			t.Fatalf("explicit id overflow next = (%#x, %v), want %#x", next, err, sentinel)
		}
	}

	// Explicit URI larger than StringBytes must discard URI cleanly without leaking ID.
	{
		pg := newSmallPage()
		var buf bytes.Buffer
		if err := encodeHyperlink(page.Hyperlink{Explicit: true, ID: "id", URI: strings.Repeat("u", 64)}, &buf); err != nil {
			t.Fatal(err)
		}
		buf.WriteByte(sentinel)

		r := bytes.NewReader(buf.Bytes())
		id, err := decodePageHyperlink(pg, r)
		if err != nil || id != 0 {
			t.Fatalf("explicit uri overflow = (%d, %v), want (0, nil)", id, err)
		}
		next, err := readByte(r)
		if err != nil || next != sentinel {
			t.Fatalf("explicit uri overflow next = (%#x, %v), want %#x", next, err, sentinel)
		}
		if pg.Hyperlinks.Count() != 0 {
			t.Fatalf("page hyperlink count = %d, want 0", pg.Hyperlinks.Count())
		}
	}

	// Truncated oversized entry must still report io.ErrUnexpectedEOF.
	{
		pg := newSmallPage()
		var buf bytes.Buffer
		_ = writeByte(&buf, hyperlinkKindImplicit)
		_ = writeU32(&buf, 1)
		_ = writeU32(&buf, 1000)
		buf.WriteString("short")

		if _, err := decodePageHyperlink(pg, bytes.NewReader(buf.Bytes())); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("truncated overflow err = %v, want io.ErrUnexpectedEOF", err)
		}
	}
}

func TestGridEncodeRejectsUnwrappedSpacerHead(t *testing.T) {
	p := page.New(page.Capacity{Cols: 2, Rows: 1})
	_, last := p.RowAndCell(1, 0)
	last.SetWide(page.SpacerHead)
	// Row.Wrap() is false, so SpacerHead at the final column is invalid.
	var buf bytes.Buffer
	if err := encodeGrid(p, &buf); !errors.Is(err, ErrInvalidWideCell) {
		t.Fatalf("got %v, want ErrInvalidWideCell", err)
	}
}

func TestPageDecoderRejectsTooFewDestinationRows(t *testing.T) {
	src := page.New(page.Capacity{Cols: 2, Rows: 2})
	var buf bytes.Buffer
	rw := newRecordWriter(&buf)
	if err := encodePage(src, &rw); err != nil {
		t.Fatal(err)
	}

	r := bytes.NewReader(buf.Bytes())
	hdr, err := nextHeader(r)
	if err != nil {
		t.Fatal(err)
	}
	var dec pageDecoder
	if err := dec.init(r, hdr); err != nil {
		t.Fatal(err)
	}
	smallCap := dec.capacity()
	smallCap.Rows = 1
	dst := page.New(smallCap)
	if err := dec.decode(dst); !errors.Is(err, ErrInvalidDestinationCapacity) {
		t.Fatalf("got %v, want ErrInvalidDestinationCapacity", err)
	}
}

func TestPageDecodeReleasesIgnoredDuplicateAndZeroHyperlinkIDs(t *testing.T) {
	h := PageHeader{
		Columns:                1,
		Rows:                   1,
		HyperlinkCount:         2,
		HyperlinkCapacityBytes: 512,
		StringCapacityBytes:    64,
	}
	var buf bytes.Buffer
	_ = h.encode(&buf)
	_ = writeU16(&buf, 0) // ID 0 is reserved and ignored.
	_ = encodeHyperlink(page.Hyperlink{Implicit: 1, URI: "zero"}, &buf)
	_ = writeU16(&buf, 1)
	_ = encodeHyperlink(page.Hyperlink{Implicit: 2, URI: "one"}, &buf)
	_ = encodeGrid(page.New(page.Capacity{Cols: 1, Rows: 1}), &buf)

	decoded, err := decodePagePayload(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Hyperlinks.Count() != 0 {
		t.Fatalf("ignored/unused hyperlinks leaked: count = %d", decoded.Hyperlinks.Count())
	}
}

func TestTerminalHeaderRejectsInvalidScrollingRegionAndClearsReservedModeBits(t *testing.T) {
	h := testTerminalHeader()
	h.ScrollingRegionTop = 3
	h.ScrollingRegionBottom = 2
	var buf bytes.Buffer
	if err := h.encode(&buf); !errors.Is(err, ErrInvalidScrollingRegion) || buf.Len() != 0 {
		t.Fatalf("invalid region: err=%v len=%d", err, buf.Len())
	}

	raw := append([]byte(nil), mustLoadFixture(t, "terminal-header-v1.hex")...)
	raw[44] |= 0xF8 // Set reserved bits in current_modes (bits 43..47).
	d, err := decodeTerminalHeader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if uint64(d.CurrentModes)&^terminalModeMask != 0 {
		t.Fatalf("reserved mode bits survived: %#x", uint64(d.CurrentModes))
	}
}

func TestHistoryDecodeCompressPreservesContent(t *testing.T) {
	tm := testSnapHistoryTerminal(t, 2)
	var enc bytes.Buffer
	if err := Encode(&enc, tm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	opts := testSnapDecodeOpts
	opts.CompressHistory = true
	d, err := Decode(bytes.NewReader(enc.Bytes()), opts)
	if err != nil {
		t.Fatal(err)
	}
	if d.Terminal.PlainString() != tm.PlainString() {
		t.Fatalf("compressed history content mismatch:\ngot:  %q\nwant: %q", d.Terminal.PlainString(), tm.PlainString())
	}
}

func TestHistoryDecodeRejectsExistingHistory(t *testing.T) {
	tm := testSnapHistoryTerminal(t, 1)
	prim := tm.Screens.Get(screen.Primary)
	var histBuf bytes.Buffer
	rw := newRecordWriter(&histBuf)
	if err := encodeHistory(prim, screen.Primary, &rw, nil); err != nil {
		t.Fatal(err)
	}
	r := bytes.NewReader(histBuf.Bytes())
	hdr, err := nextHeader(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeHistory(r, hdr, screen.Primary, prim, HistoryDecodeOptions{}); !errors.Is(err, ErrExistingHistory) {
		t.Fatalf("got %v, want ErrExistingHistory", err)
	}
}

func TestHistoryDecodeRowSemanticPromptSetsSeen(t *testing.T) {
	tm := testSnapHistoryTerminal(t, 1)
	prim := tm.Screens.Get(screen.Primary)
	histNode := prim.Pages.TopLeft(point.Active).Node.Prev()
	row := &histNode.Page().Rows()[0]
	row.SetSemanticPrompt(page.PromptPrimary)

	var enc bytes.Buffer
	if err := Encode(&enc, tm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	d, err := Decode(bytes.NewReader(enc.Bytes()), testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Terminal.Screens.Get(screen.Primary).SemanticPrompt.Seen {
		t.Fatal("expected SemanticPrompt.Seen=true from row-level semantic prompt in history")
	}
}

func TestSnapshotDecoderRejectsSecondReadyCall(t *testing.T) {
	tm := testSnapHistoryTerminal(t, 1)
	var enc bytes.Buffer
	if err := Encode(&enc, tm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	dec := NewDecoder(bytes.NewReader(enc.Bytes()))
	if _, err := dec.Ready(testSnapDecodeOpts); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected second Ready call to panic")
		}
	}()
	_, _ = dec.Ready(testSnapDecodeOpts)
}

// The terminal clears to the end of the line only after input (OSC 133;B with
// clear-eol), and Index asserts that output never has it. A snapshot can say
// so anyway; the restored cursor then does not.
func TestRestoredOutputCursorDoesNotClearToTheEndOfTheLine(t *testing.T) {
	tm := testSnapHistoryTerminal(t, 1)
	c := &tm.Screen().Cursor
	c.SemanticContent = page.SemanticOutput
	c.SemanticContentClearEOL = true
	var enc bytes.Buffer
	if err := Encode(&enc, tm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	d, err := Decode(bytes.NewReader(enc.Bytes()), testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	rc := d.Terminal.Screen().Cursor
	if rc.SemanticContent != page.SemanticOutput || rc.SemanticContentClearEOL {
		t.Fatalf("restored cursor: content %v, clear EOL %v", rc.SemanticContent, rc.SemanticContentClearEOL)
	}
	d.Terminal.Index()
}
