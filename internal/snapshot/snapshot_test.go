// Ported from Ghostty src/terminal/snapshot/snapshot.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"slices"
	"testing"

	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/crc32c"
	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/sgr"
	"github.com/akazwz/vtcore/internal/stream"
	"github.com/akazwz/vtcore/internal/terminal"
)

var (
	testSnapEncodeOpts = EncodeOptions{Continuation: Continuation{}}
	testSnapDecodeOpts = DecodeOptions{MaxContinuationBytes: 1024}
)

func testSnapHistoryTerminal(t *testing.T, historyPages int) *terminal.Terminal {
	t.Helper()
	tm, err := terminal.New(terminal.Options{
		Cols:               2,
		Rows:               3,
		DefaultCursorShape: screen.CursorBlock,
	})
	if err != nil {
		t.Fatal(err)
	}
	b := pagelist.NewBuilder(pagelist.Options{Cols: 2, Rows: 3})
	for i := range historyPages {
		p := b.AllocatePage(page.NewCapacity(2, 2))
		p.Size.Rows = 2
		_, cell := p.RowAndCell(0, 0)
		*cell = page.NewCell(uint32('A' + i))
	}
	active := b.AllocatePage(page.NewCapacity(2, 3))
	active.Size.Rows = 3
	_, cell := active.RowAndCell(0, 0)
	*cell = page.NewCell(uint32('A' + historyPages))
	pages, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	pin, _ := pages.Pin(point.Active.At(0, 0))
	tracked := pages.TrackPin(pin)
	repl := &screen.Screen{
		Pages:       pages,
		Cursor:      screen.Cursor{Shape: screen.CursorBlock, Pin: tracked},
		Charset:     screen.DefaultCharsetState,
		KittyImages: graphics.NewStorage(),
	}
	tm.Screens.Replace(screen.Primary, repl)
	return tm
}

func testSnapTopLeftCodepoint(s *screen.Screen) uint32 {
	_, cell := s.Pages.TopLeft(point.Screen).Node.Page().RowAndCell(0, 0)
	return cell.Codepoint()
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot round trip with history and alternate screen
func TestSnapshotCompleteRoundTripWithHistoryAndAlternateScreen(t *testing.T) {
	fixture := mustLoadFixture(t, "complete-v1.hex")
	tm, err := terminal.New(terminal.Options{
		Cols:               2,
		Rows:               3,
		DefaultCursorShape: screen.CursorBlock,
	})
	if err != nil {
		t.Fatal(err)
	}
	tm.WidthPx = 800
	tm.HeightPx = 600
	tm.Colors.Palette.Set(7, color.RGB{R: 1, G: 2, B: 3})
	tm.Modes.Values |= 1 << mode.BracketedPaste
	tm.Pwd = "file:///tmp/snapshot"
	tm.Title = "complete snapshot"

	b := pagelist.NewBuilder(pagelist.Options{Cols: 2, Rows: 3})
	oldest := b.AllocatePage(page.NewCapacity(2, 2))
	oldest.Size.Rows = 2
	_, c := oldest.RowAndCell(0, 0)
	*c = page.NewCell('A')

	recent := b.AllocatePage(page.NewCapacity(2, 2))
	recent.Size.Rows = 2
	_, c = recent.RowAndCell(0, 0)
	*c = page.NewCell('B')

	active := b.AllocatePage(page.NewCapacity(2, 3))
	active.Size.Rows = 3
	_, c = active.RowAndCell(0, 0)
	*c = page.NewCell('C')
	_, c = active.RowAndCell(0, 1)
	*c = page.NewCell('D')
	_, c = active.RowAndCell(0, 2)
	*c = page.NewCell('E')

	pages, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	pin, _ := pages.Pin(point.Active.At(0, 0))
	tracked := pages.TrackPin(pin)
	primary := &screen.Screen{
		Pages:       pages,
		Cursor:      screen.Cursor{Shape: screen.CursorBlock, Pin: tracked},
		Charset:     screen.DefaultCharsetState,
		KittyImages: graphics.NewStorage(),
	}
	tm.Screens.Replace(screen.Primary, primary)
	if primary.Pages.Scrollbar().Total <= tm.Rows {
		t.Fatalf("expected history rows")
	}

	tm.SwitchScreen(screen.Alternate)
	testKittyFeed(tm, []byte("alternate"))

	var encoded bytes.Buffer
	if err := Encode(&encoded, tm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureSnapshot, "complete-v1.hex", fixture, encoded.Bytes())

	// Stream through a hashing discard writer.
	h := crc32.New(crc32cTable)
	if err := Encode(h, tm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	if h.Sum32() != crc32cSum(fixture) {
		t.Fatalf("streamed crc mismatch")
	}

	// Restore checked-in reference through a 1-byte reader.
	restored, err := Decode(&oneByteReader{r: bytes.NewReader(fixture)}, testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	rt := restored.Terminal
	if rt.Screens.ActiveKey() != screen.Alternate ||
		rt.Screens.Active() != rt.Screens.Get(screen.Alternate) ||
		rt.Pwd != "file:///tmp/snapshot" || rt.Title != "complete snapshot" ||
		rt.Screens.Get(screen.Primary).Pages.Scrollbar().Total != primary.Pages.Scrollbar().Total {
		t.Fatalf("restored terminal mismatch")
	}

	var reencoded bytes.Buffer
	if err := Encode(&reencoded, rt, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reencoded.Bytes(), fixture) {
		t.Fatalf("reencoded complete snapshot differs from golden")
	}

	// Reversed SCREEN and HISTORY order restores cleanly.
	var rev bytes.Buffer
	rw := newRecordWriter(&rev)
	_ = encodeEnvelope(&rev)
	_ = encodeTerminal(tm, &rw)
	_ = encodeScreen(tm.Screens.Get(screen.Alternate), screen.Alternate, &rw)
	_ = encodeScreen(primary, screen.Primary, &rw)
	_ = encodeContinuation(Continuation{}, &rw)
	_ = encodeCheckpoint(CheckpointReady, &rw)
	_ = encodeHistory(tm.Screens.Get(screen.Alternate), screen.Alternate, &rw, nil)
	_ = encodeHistory(primary, screen.Primary, &rw, nil)
	_ = encodeCheckpoint(CheckpointFinish, &rw)

	revRestored, err := Decode(bytes.NewReader(rev.Bytes()), testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	if revRestored.Terminal.Screens.ActiveKey() != screen.Alternate ||
		revRestored.Terminal.Screens.Generation(screen.Primary) != 0 ||
		revRestored.Terminal.Screens.Generation(screen.Alternate) != 0 {
		t.Fatalf("reversed decode mismatch")
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot restores a canonical Stream continuation
func TestSnapshotRestoresCanonicalStreamContinuation(t *testing.T) {
	srcTm, _ := terminal.New(terminal.Options{Cols: 8, Rows: 2, DefaultCursorShape: screen.CursorBlock})
	srcStream := stream.New(terminal.NewHandler(srcTm), stream.Options{ContinuationMaxBytes: 1024})
	srcStream.NextSlice([]byte("A\x1b[31"))

	exp, err := srcStream.AppendContinuation(nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(exp) != "\x1b[31" {
		t.Fatalf("exported = %q", string(exp))
	}

	var enc bytes.Buffer
	if err := Encode(&enc, srcTm, EncodeOptions{Continuation: Continuation{Bytes: exp}}); err != nil {
		t.Fatal(err)
	}
	d, err := Decode(bytes.NewReader(enc.Bytes()), DecodeOptions{MaxContinuationBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(d.Continuation.Bytes, exp) {
		t.Fatalf("continuation = %q, want %q", d.Continuation.Bytes, exp)
	}

	dstStream := stream.New(terminal.NewHandler(d.Terminal), stream.Options{ContinuationMaxBytes: 1024})
	dstStream.NextSlice(d.Continuation.Bytes)
	reexp, err := dstStream.AppendContinuation(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reexp, exp) {
		t.Fatalf("reexported continuation mismatch")
	}

	srcStream.NextSlice([]byte("mB"))
	dstStream.Next('m')
	dstStream.Next('B')
	if srcTm.PlainString() != d.Terminal.PlainString() ||
		srcTm.Screens.Active().Cursor.StyleID != d.Terminal.Screens.Active().Cursor.StyleID {
		t.Fatalf("post-cut replay mismatch: %q vs %q", srcTm.PlainString(), d.Terminal.PlainString())
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot restores semantic prompt state for an input cursor
func TestSnapshotRestoresSemanticPromptStateForInputCursor(t *testing.T) {
	srcTm, _ := terminal.New(terminal.Options{Cols: 10, Rows: 15, DefaultCursorShape: screen.CursorBlock})
	for range 10 {
		testKittyFeed(srcTm, []byte("x\r\n"))
	}
	srcTm.SemanticPrompt(osc.SemanticPrompt{Action: osc.EndPromptStartInput})
	testKittyFeed(srcTm, []byte("echo hi"))

	var enc bytes.Buffer
	if err := Encode(&enc, srcTm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	d, err := Decode(bytes.NewReader(enc.Bytes()), testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	rt := d.Terminal
	if !rt.Screens.Active().SemanticPrompt.Seen {
		t.Fatalf("semantic_prompt.seen should be true")
	}

	testKittyFeed(rt, []byte("\r\nmore"))
	rt.SetCursorPos(1, 1)
	rt.EraseDisplay(ansi.EraseDisplayComplete, false)
	if rt.Screens.Active().Pages.TotalRows() <= rt.Screens.Active().Pages.Rows() {
		t.Fatalf("expected scroll before clear")
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot restores a pending wrap away from the last column
func TestSnapshotRestoresPendingWrapAwayFromLastColumn(t *testing.T) {
	const margin = "\x1b[?69h\x1b[3;12s\x1b[1;3Hten chars!"
	cases := []struct{ setup, after string }{
		{margin, "X"},
		{margin + "\x1b7\r\n", "\x1b8X"},
		{margin + "\x1b[?69l", "X"},
		{margin + "\x1b7\x1b[1;20s\x1b8", "X"},
	}
	for i, tc := range cases {
		src, _ := terminal.New(terminal.Options{Cols: 24, Rows: 6, DefaultCursorShape: screen.CursorBlock})
		srcStream := stream.New(terminal.NewHandler(src), stream.Options{})
		srcStream.NextSlice([]byte(tc.setup))

		var enc bytes.Buffer
		if err := Encode(&enc, src, testSnapEncodeOpts); err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		d, err := Decode(bytes.NewReader(enc.Bytes()), testSnapDecodeOpts)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		rs := d.Terminal
		if src.Screens.Active().Cursor.PendingWrap != rs.Screens.Active().Cursor.PendingWrap {
			t.Fatalf("case %d: pending_wrap mismatch", i)
		}
		if src.Screens.Active().SavedCursor != nil &&
			src.Screens.Active().SavedCursor.PendingWrap != rs.Screens.Active().SavedCursor.PendingWrap {
			t.Fatalf("case %d: saved pending_wrap mismatch", i)
		}

		rsStream := stream.New(terminal.NewHandler(rs), stream.Options{})
		srcStream.NextSlice([]byte(tc.after))
		rsStream.NextSlice([]byte(tc.after))
		if src.Screens.Active().Cursor.X != rs.Screens.Active().Cursor.X ||
			src.Screens.Active().Cursor.Y != rs.Screens.Active().Cursor.Y ||
			src.Screens.Active().Cursor.PendingWrap != rs.Screens.Active().Cursor.PendingWrap ||
			src.PlainString() != rs.PlainString() {
			t.Fatalf("case %d: post-write state diverged", i)
		}
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot validates continuation before writing
func TestSnapshotValidatesContinuationBeforeWriting(t *testing.T) {
	tm, _ := terminal.New(terminal.Options{Cols: 2, Rows: 1, DefaultCursorShape: screen.CursorBlock})
	var dst bytes.Buffer
	dst.WriteString("prefix")
	if err := Encode(&dst, tm, EncodeOptions{Continuation: Continuation{Bytes: []byte("\x1b[31m")}}); !errors.Is(err, stream.ErrNoPendingState) {
		t.Fatalf("got %v, want ErrNoPendingState", err)
	}
	if dst.String() != "prefix" {
		t.Fatalf("dst = %q, want %q", dst.String(), "prefix")
	}

	tail := []byte{0x1b, '[', '3', '1'}
	var enc bytes.Buffer
	if err := Encode(&enc, tm, EncodeOptions{Continuation: Continuation{Bytes: tail}}); err != nil {
		t.Fatal(err)
	}
	tail[2] = '4'
	d, err := Decode(bytes.NewReader(enc.Bytes()), testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	if string(d.Continuation.Bytes) != "\x1b[31" {
		t.Fatalf("continuation = %q", d.Continuation.Bytes)
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot waits for continuation tracking recovery
func TestSnapshotWaitsForContinuationTrackingRecovery(t *testing.T) {
	tm, _ := terminal.New(terminal.Options{Cols: 2, Rows: 1, DefaultCursorShape: screen.CursorBlock})
	st := stream.New(terminal.NewHandler(tm), stream.Options{ContinuationMaxBytes: 4})
	st.NextSlice([]byte("\x1b[123"))

	if _, err := st.AppendContinuation(nil); !errors.Is(err, stream.ErrContinuationUnavailable) {
		t.Fatalf("got %v, want ErrContinuationUnavailable", err)
	}

	st.NextSlice([]byte("\x1b["))
	rec, err := st.AppendContinuation(nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(rec) != "\x1b[" {
		t.Fatalf("recovered = %q", string(rec))
	}

	var enc bytes.Buffer
	if err := Encode(&enc, tm, EncodeOptions{Continuation: Continuation{Bytes: rec}}); err != nil {
		t.Fatal(err)
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot preserves every supported continuation cut
func TestSnapshotPreservesEverySupportedContinuationCut(t *testing.T) {
	corpora := []string{
		"plain \xF0\x9F\x98\x84 utf8",
		"bad \xE0\xA0\xF0\x9F\x98\x84 utf8",
		"\x1b[1\x07;2mstyled\x1b[0m",
		"\x1b]2;window title\x1b\\text",
		"\x1bP$qm\x1b\\text",
		"\x1b_Ga=q;payload\x1b\\text",
		"\x1b_25a1;s\x1b\\text",
		"\x1b]2;first\x1b\\\x1b_Gsecond",
		"\x1b[12\x9D2;title\x1b\\text",
		"\x1b_hello\x9b31mtext",
		"\x1b_Ga=q\x90$qm\x1b\\text",
		"\x1b_hello\x9d2;title\x07text",
		"\x1b[12\x18text\x1b[1\x1Atext",
	}

	for ci, corpus := range corpora {
		for cut := 0; cut <= len(corpus); cut++ {
			srcTm, _ := terminal.New(terminal.Options{Cols: 20, Rows: 4, DefaultCursorShape: screen.CursorBlock})
			srcSt := stream.New(terminal.NewHandler(srcTm), stream.Options{ContinuationMaxBytes: 4096})
			srcSt.NextSlice([]byte(corpus[:cut]))

			cutBuf, err := srcSt.AppendContinuation(nil)
			if err != nil {
				t.Fatalf("corpus %d cut %d: %v", ci, cut, err)
			}
			var snapBuf bytes.Buffer
			if err := Encode(&snapBuf, srcTm, EncodeOptions{Continuation: Continuation{Bytes: cutBuf}}); err != nil {
				t.Fatalf("corpus %d cut %d encode: %v", ci, cut, err)
			}
			d, err := Decode(bytes.NewReader(snapBuf.Bytes()), DecodeOptions{MaxContinuationBytes: 4096})
			if err != nil {
				t.Fatalf("corpus %d cut %d decode: %v", ci, cut, err)
			}
			dstSt := stream.New(terminal.NewHandler(d.Terminal), stream.Options{ContinuationMaxBytes: 4096})
			if len(d.Continuation.Bytes) > 0 {
				dstSt.NextSlice(d.Continuation.Bytes)
			}
			reexp, err := dstSt.AppendContinuation(nil)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(reexp, cutBuf) {
				t.Fatalf("corpus %d cut %d: reexport mismatch", ci, cut)
			}

			srcSt.NextSlice([]byte(corpus[cut:]))
			off := cut
			part := uint64(cut + len(corpus) + 1)
			for off < len(corpus) {
				part = part*1664525 + 1013904223
				l := min(int(1+part%7), len(corpus)-off)
				dstSt.NextSlice([]byte(corpus[off : off+l]))
				off += l
			}

			srcFinal, err := srcSt.AppendContinuation(nil)
			if err != nil {
				t.Fatal(err)
			}
			dstFinal, err := dstSt.AppendContinuation(nil)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(srcFinal, dstFinal) {
				t.Fatalf("corpus %d cut %d: final continuation mismatch", ci, cut)
			}

			var srcFinalSnap, dstFinalSnap bytes.Buffer
			_ = Encode(&srcFinalSnap, srcTm, EncodeOptions{Continuation: Continuation{Bytes: srcFinal}})
			_ = Encode(&dstFinalSnap, d.Terminal, EncodeOptions{Continuation: Continuation{Bytes: srcFinal}})
			if !bytes.Equal(srcFinalSnap.Bytes(), dstFinalSnap.Bytes()) {
				t.Fatalf("corpus %d cut %d: final snapshot diverged", ci, cut)
			}
		}
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot preserves Kitty virtual placeholders
func TestSnapshotPreservesKittyVirtualPlaceholders(t *testing.T) {
	tm, _ := terminal.New(terminal.Options{Cols: 2, Rows: 1, DefaultCursorShape: screen.CursorBlock})
	sc := tm.Screens.Active()
	_ = sc.KittyImages.AddImage(sc.Pages, graphics.Image{ID: 1})
	_ = sc.KittyImages.AddPlacement(sc.Pages, 1, 0, graphics.Placement{Columns: 1, Rows: 1})
	tm.SetAttribute(sgr.Attribute{Kind: sgr.Fg256, Index: 1})
	testKittyFeed(tm, []byte("\U0010EEEE\u0305\u0305"))

	srcPin, _ := sc.Pages.Pin(point.Screen.At(0, 0))
	if srcPin.Cell().Codepoint() != page.KittyPlaceholder || !srcPin.Row().KittyVirtualPlaceholder() {
		t.Fatalf("source placeholder missing")
	}

	var enc bytes.Buffer
	if err := Encode(&enc, tm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	d, err := Decode(bytes.NewReader(enc.Bytes()), testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	rSc := d.Terminal.Screens.Active()
	dstPin, _ := rSc.Pages.Pin(point.Screen.At(0, 0))
	if dstPin.Cell().Codepoint() != page.KittyPlaceholder || !dstPin.Cell().HasGrapheme() || !dstPin.Row().KittyVirtualPlaceholder() {
		t.Fatalf("restored placeholder missing")
	}
	if len(rSc.KittyImages.Images()) != 0 || len(rSc.KittyImages.Placements()) != 0 {
		t.Fatalf("invalid zero-dim image should not be restored")
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot encoding streams from the current writer position
func TestSnapshotEncodingStreamsFromCurrentWriterPosition(t *testing.T) {
	tm, _ := terminal.New(terminal.Options{Cols: 2, Rows: 1, DefaultCursorShape: screen.CursorBlock})
	var nonempty bytes.Buffer
	nonempty.WriteString("prefix")
	off := nonempty.Len()
	if err := Encode(&nonempty, tm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	if nonempty.String()[:off] != "prefix" {
		t.Fatalf("prefix corrupted")
	}
	if _, err := Decode(bytes.NewReader(nonempty.Bytes()[off:]), testSnapDecodeOpts); err != nil {
		t.Fatal(err)
	}

	tm.Colors.Palette.Current[7] = color.RGB{R: 1, G: 2, B: 3}
	var dst bytes.Buffer
	dst.WriteString("prefix")
	if err := Encode(&dst, tm, testSnapEncodeOpts); !errors.Is(err, ErrInvalidPalette) {
		t.Fatalf("got %v, want ErrInvalidPalette", err)
	}
	var wantEnv bytes.Buffer
	_ = encodeEnvelope(&wantEnv)
	if !bytes.Equal(dst.Bytes()[len("prefix"):], wantEnv.Bytes()) {
		t.Fatalf("expected only envelope after prefix")
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot rejects ordering and invalid markers
func TestSnapshotRejectsOrderingAndInvalidMarkers(t *testing.T) {
	tm, _ := terminal.New(terminal.Options{Cols: 2, Rows: 1, DefaultCursorShape: screen.CursorBlock})
	primary := tm.Screens.Get(screen.Primary)

	// Missing CONTINUATION before READY.
	{
		var buf bytes.Buffer
		rw := newRecordWriter(&buf)
		_ = encodeEnvelope(&buf)
		_ = encodeTerminal(tm, &rw)
		_ = encodeScreen(primary, screen.Primary, &rw)
		_ = encodeCheckpoint(CheckpointReady, &rw)
		if _, err := Decode(bytes.NewReader(buf.Bytes()), testSnapDecodeOpts); !errors.Is(err, ErrUnexpectedRecordTag) {
			t.Fatalf("missing continuation: got %v", err)
		}
	}

	// Duplicate CONTINUATION where READY is required.
	{
		var buf bytes.Buffer
		rw := newRecordWriter(&buf)
		_ = encodeEnvelope(&buf)
		_ = encodeTerminal(tm, &rw)
		_ = encodeScreen(primary, screen.Primary, &rw)
		_ = encodeContinuation(Continuation{}, &rw)
		_ = encodeContinuation(Continuation{}, &rw)
		if _, err := Decode(bytes.NewReader(buf.Bytes()), testSnapDecodeOpts); !errors.Is(err, ErrUnexpectedRecordTag) {
			t.Fatalf("duplicate continuation: got %v", err)
		}
	}

	// HISTORY before SCREEN.
	{
		var buf bytes.Buffer
		rw := newRecordWriter(&buf)
		_ = encodeEnvelope(&buf)
		_ = encodeTerminal(tm, &rw)
		_ = encodeHistory(primary, screen.Primary, &rw, nil)
		if _, err := Decode(bytes.NewReader(buf.Bytes()), testSnapDecodeOpts); !errors.Is(err, ErrUnexpectedRecordTag) {
			t.Fatalf("reordered history: got %v", err)
		}
	}

	// Non-empty READY payload.
	{
		var buf bytes.Buffer
		rw := newRecordWriter(&buf)
		_ = encodeEnvelope(&buf)
		_ = encodeTerminal(tm, &rw)
		_ = encodeScreen(primary, screen.Primary, &rw)
		_ = encodeContinuation(Continuation{}, &rw)
		p := rw.begin(TagReady)
		_ = writeByte(p, 0)
		_ = rw.finish()
		if _, err := Decode(bytes.NewReader(buf.Bytes()), testSnapDecodeOpts); !errors.Is(err, ErrPayloadNotExhausted) {
			t.Fatalf("nonempty READY: got %v", err)
		}
	}

	// Undeclared SCREEN key.
	{
		var buf bytes.Buffer
		rw := newRecordWriter(&buf)
		_ = encodeEnvelope(&buf)
		_ = encodeTerminal(tm, &rw)
		_ = encodeScreen(primary, screen.Alternate, &rw)
		if _, err := Decode(bytes.NewReader(buf.Bytes()), testSnapDecodeOpts); !errors.Is(err, ErrUnexpectedScreenKey) {
			t.Fatalf("undeclared screen: got %v", err)
		}
	}

	// Undeclared HISTORY key.
	{
		var buf bytes.Buffer
		rw := newRecordWriter(&buf)
		_ = encodeEnvelope(&buf)
		_ = encodeTerminal(tm, &rw)
		_ = encodeScreen(primary, screen.Primary, &rw)
		_ = encodeContinuation(Continuation{}, &rw)
		_ = encodeCheckpoint(CheckpointReady, &rw)
		_ = encodeHistory(primary, screen.Alternate, &rw, nil)
		if _, err := Decode(bytes.NewReader(buf.Bytes()), testSnapDecodeOpts); !errors.Is(err, ErrUnexpectedHistoryKey) {
			t.Fatalf("undeclared history: got %v", err)
		}
	}

	// Duplicate SCREEN key.
	tm.SwitchScreen(screen.Alternate)
	{
		var buf bytes.Buffer
		rw := newRecordWriter(&buf)
		_ = encodeEnvelope(&buf)
		_ = encodeTerminal(tm, &rw)
		_ = encodeScreen(primary, screen.Primary, &rw)
		_ = encodeScreen(primary, screen.Primary, &rw)
		if _, err := Decode(bytes.NewReader(buf.Bytes()), testSnapDecodeOpts); !errors.Is(err, ErrDuplicateScreen) {
			t.Fatalf("duplicate screen: got %v", err)
		}
	}

	// Duplicate HISTORY key.
	{
		var buf bytes.Buffer
		rw := newRecordWriter(&buf)
		_ = encodeEnvelope(&buf)
		_ = encodeTerminal(tm, &rw)
		_ = encodeScreen(primary, screen.Primary, &rw)
		_ = encodeScreen(tm.Screens.Get(screen.Alternate), screen.Alternate, &rw)
		_ = encodeContinuation(Continuation{}, &rw)
		_ = encodeCheckpoint(CheckpointReady, &rw)
		_ = encodeHistory(primary, screen.Primary, &rw, nil)
		_ = encodeHistory(primary, screen.Primary, &rw, nil)
		if _, err := Decode(bytes.NewReader(buf.Bytes()), testSnapDecodeOpts); !errors.Is(err, ErrDuplicateHistory) {
			t.Fatalf("duplicate history: got %v", err)
		}
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot skips unknown records in every position
func TestSnapshotSkipsUnknownRecordsInEveryPosition(t *testing.T) {
	fx := mustLoadFixture(t, "complete-v1.hex")
	var withUnk bytes.Buffer
	var unkOffsets []int

	withUnk.Write(fx[:EnvelopeLen])
	off := EnvelopeLen
	for i := 0; off < len(fx); i++ {
		l := int(binary.LittleEndian.Uint32(fx[off+2 : off+6]))
		end := off + RecordHeaderLen + l
		unkOffsets = append(unkOffsets, withUnk.Len())
		writeRawRecord(&withUnk, uint16(0x4000+i), bytes.Repeat([]byte{byte(i)}, i%8))
		withUnk.Write(fx[off:end])
		off = end
	}

	// One-shot exact decode.
	d, err := DecodeExact(bytes.NewReader(withUnk.Bytes()), testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	var re bytes.Buffer
	_ = Encode(&re, d.Terminal, testSnapEncodeOpts)
	if !bytes.Equal(re.Bytes(), fx) {
		t.Fatalf("one-shot decode mismatch")
	}

	// Incremental decode through 1-byte reader.
	dec := NewDecoder(&oneByteReader{r: bytes.NewReader(withUnk.Bytes())})
	di, err := dec.Ready(testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	for {
		p, err := dec.Next(di.Terminal)
		if err != nil {
			t.Fatal(err)
		}
		if p == nil {
			break
		}
	}
	re.Reset()
	_ = Encode(&re, di.Terminal, testSnapEncodeOpts)
	if !bytes.Equal(re.Bytes(), fx) {
		t.Fatalf("incremental decode mismatch")
	}

	// Corrupted unknown record fails CRC everywhere.
	for _, uOff := range unkOffsets {
		corrupt := append([]byte(nil), withUnk.Bytes()...)
		l := int(binary.LittleEndian.Uint32(corrupt[uOff+2 : uOff+6]))
		if l > 0 {
			corrupt[uOff+RecordHeaderLen] ^= 1
		} else {
			corrupt[uOff] ^= 1
		}
		if _, err := Decode(bytes.NewReader(corrupt), testSnapDecodeOpts); !errors.Is(err, ErrInvalidChecksum) {
			t.Fatalf("unknown at %d: got %v, want ErrInvalidChecksum", uOff, err)
		}
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot leaves continuation bytes unread
func TestSnapshotLeavesContinuationBytesUnread(t *testing.T) {
	tm, _ := terminal.New(terminal.Options{Cols: 2, Rows: 1, DefaultCursorShape: screen.CursorBlock})
	var enc bytes.Buffer
	if err := Encode(&enc, tm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	snapLen := enc.Len()
	enc.WriteString("pty")

	r := bytes.NewReader(enc.Bytes())
	if _, err := Decode(r, testSnapDecodeOpts); err != nil {
		t.Fatal(err)
	}
	rest, _ := io.ReadAll(r)
	if string(rest) != "pty" {
		t.Fatalf("trailing = %q, want %q", rest, "pty")
	}

	if _, err := DecodeExact(bytes.NewReader(enc.Bytes()), testSnapDecodeOpts); !errors.Is(err, ErrTrailingData) {
		t.Fatalf("DecodeExact trailing got %v, want ErrTrailingData", err)
	}
	if _, err := DecodeExact(bytes.NewReader(enc.Bytes()[:snapLen]), testSnapDecodeOpts); err != nil {
		t.Fatalf("DecodeExact bounded failed: %v", err)
	}
}

// zig: terminal/snapshot/snapshot.zig: complete snapshots decode sequentially from one reader
func TestSnapshotDecodeSequentiallyFromOneReader(t *testing.T) {
	tm, _ := terminal.New(terminal.Options{Cols: 2, Rows: 1, DefaultCursorShape: screen.CursorBlock})
	var enc bytes.Buffer
	_ = Encode(&enc, tm, testSnapEncodeOpts)
	_ = Encode(&enc, tm, testSnapEncodeOpts)

	r := bytes.NewReader(enc.Bytes())
	if _, err := Decode(r, testSnapDecodeOpts); err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(r, testSnapDecodeOpts); err != nil {
		t.Fatal(err)
	}
	if r.Len() != 0 {
		t.Fatalf("remaining bytes = %d, want 0", r.Len())
	}
}

// zig: terminal/snapshot/snapshot.zig: incremental decode restores a renderable terminal at READY
func TestSnapshotIncrementalDecodeRestoresRenderableTerminalAtReady(t *testing.T) {
	fx := mustLoadFixture(t, "complete-v1.hex")
	transport := append(append([]byte(nil), fx...), "pty"...)

	r := bytes.NewReader(transport)
	dec := NewDecoder(r)
	d, err := dec.Ready(testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	rt := d.Terminal
	if rt.Screens.ActiveKey() != screen.Alternate || rt.Title != "complete snapshot" {
		t.Fatalf("READY state mismatch")
	}
	prim := rt.Screens.Get(screen.Primary)
	alt := rt.Screens.Get(screen.Alternate)
	if prim.Pages.Scrollbar().Total != 3 || d.HistoryRows[screen.Primary] != 4 ||
		d.HistoryRows[screen.Alternate] != uint64(alt.Pages.Scrollbar().Total-rt.Rows) {
		t.Fatalf("advisory history rows mismatch")
	}

	first, err := dec.Next(rt)
	if err != nil || first == nil || first.Kind != ProgressPageKind ||
		first.Page != (ProgressPage{Key: screen.Primary, Rows: 2, Remaining: 1}) {
		t.Fatalf("first page = (%+v, %v)", first, err)
	}
	if prim.Pages.Scrollbar().Total != 5 || testSnapTopLeftCodepoint(prim) != 'B' {
		t.Fatalf("after first page mismatch")
	}

	second, err := dec.Next(rt)
	if err != nil || second == nil || second.Kind != ProgressPageKind ||
		second.Page != (ProgressPage{Key: screen.Primary, Rows: 2, Remaining: 0}) {
		t.Fatalf("second page = (%+v, %v)", second, err)
	}
	if prim.Pages.Scrollbar().Total != 7 || testSnapTopLeftCodepoint(prim) != 'A' {
		t.Fatalf("after second page mismatch")
	}

	if p, err := dec.Next(rt); err != nil || p != nil {
		t.Fatalf("expected finish, got (%+v, %v)", p, err)
	}
	if p, err := dec.Next(rt); err != nil || p != nil {
		t.Fatalf("repeated finish call should stay nil")
	}
	rest, _ := io.ReadAll(r)
	if string(rest) != "pty" {
		t.Fatalf("trailing = %q, want %q", rest, "pty")
	}

	var re bytes.Buffer
	_ = Encode(&re, rt, testSnapEncodeOpts)
	if !bytes.Equal(re.Bytes(), fx) {
		t.Fatalf("incremental reencode differs from golden")
	}
}

// zig: terminal/snapshot/snapshot.zig: incremental next reports invalid decoder states
func TestSnapshotIncrementalNextReportsInvalidDecoderStates(t *testing.T) {
	dec := NewDecoder(bytes.NewReader(nil))
	tm, _ := terminal.New(terminal.Options{Cols: 1, Rows: 1, DefaultCursorShape: screen.CursorBlock})
	if _, err := dec.Next(tm); !errors.Is(err, ErrDecoderNotReady) {
		t.Fatalf("got %v, want ErrDecoderNotReady", err)
	}
}

// zig: terminal/snapshot/snapshot.zig: incremental decode applies history below live PTY output
func TestSnapshotIncrementalDecodeAppliesHistoryBelowLivePTYOutput(t *testing.T) {
	tm := testSnapHistoryTerminal(t, 2)
	var enc bytes.Buffer
	if err := Encode(&enc, tm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}

	dec := NewDecoder(bytes.NewReader(enc.Bytes()))
	d, err := dec.Ready(testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	rt := d.Terminal
	testKittyFeed(rt, []byte("1\r\n2\r\n3\r\n4\r\n5\r\n"))
	prim := rt.Screens.Get(screen.Primary)
	liveTotal := prim.Pages.Scrollbar().Total
	if liveTotal <= 3 {
		t.Fatalf("expected live scrollback growth")
	}

	for {
		prog, err := dec.Next(rt)
		if err != nil {
			t.Fatal(err)
		}
		if prog == nil {
			break
		}
		if prog.Kind != ProgressPageKind || prog.Page.Key != screen.Primary || prog.Page.Rows != 2 {
			t.Fatalf("unexpected progress %+v", prog)
		}
	}
	if prim.Pages.Scrollbar().Total != liveTotal+4 || testSnapTopLeftCodepoint(prim) != 'A' {
		t.Fatalf("history did not prepend cleanly")
	}
	newestHist := prim.Pages.TopLeft(point.Screen).Node.Next()
	if _, c := newestHist.Page().RowAndCell(0, 0); c.Codepoint() != 'B' {
		t.Fatalf("second page marker mismatch")
	}
	if _, c := newestHist.Next().Page().RowAndCell(0, 0); c.Codepoint() != '1' {
		t.Fatalf("third page marker mismatch")
	}
}

// zig: terminal/snapshot/snapshot.zig: incremental decode discards history for screens changed since READY
func TestSnapshotIncrementalDecodeDiscardsHistoryForChangedScreens(t *testing.T) {
	tm, _ := terminal.New(terminal.Options{Cols: 2, Rows: 3, DefaultCursorShape: screen.CursorBlock})
	tm.SwitchScreen(screen.Alternate)
	testKittyFeed(tm, []byte("alt"))
	tm.SwitchScreen(screen.Primary)

	var crafted bytes.Buffer
	rw := newRecordWriter(&crafted)
	_ = encodeEnvelope(&crafted)
	_ = encodeTerminal(tm, &rw)
	_ = encodeScreen(tm.Screens.Get(screen.Primary), screen.Primary, &rw)
	_ = encodeScreen(tm.Screens.Get(screen.Alternate), screen.Alternate, &rw)
	_ = encodeContinuation(Continuation{}, &rw)
	_ = encodeCheckpoint(CheckpointReady, &rw)
	p := rw.begin(TagHistory)
	_ = (HistoryHeader{Key: screen.Alternate, PageCount: 1}).encode(p)
	_ = rw.finish()
	_ = encodePage(tm.Screens.Get(screen.Alternate).Pages.TopLeft(point.Screen).Node.Page(), &rw)
	_ = encodeHistory(tm.Screens.Get(screen.Primary), screen.Primary, &rw, nil)
	_ = encodeCheckpoint(CheckpointFinish, &rw)

	// Baseline: unchanged alternate screen accepts crafted history.
	{
		dec := NewDecoder(bytes.NewReader(crafted.Bytes()))
		d, err := dec.Ready(testSnapDecodeOpts)
		if err != nil {
			t.Fatal(err)
		}
		prog, err := dec.Next(d.Terminal)
		if err != nil || prog == nil || prog.Page.Key != screen.Alternate || prog.Page.Rows == 0 {
			t.Fatalf("baseline progress = (%+v, %v)", prog, err)
		}
		if p, err := dec.Next(d.Terminal); err != nil || p != nil {
			t.Fatalf("baseline finish failed")
		}
		if countListPages(d.Terminal.Screens.Get(screen.Alternate).Pages) != 2 {
			t.Fatalf("baseline alternate pages != 2")
		}
	}

	// Removed since READY: discarded.
	{
		dec := NewDecoder(bytes.NewReader(crafted.Bytes()))
		d, err := dec.Ready(testSnapDecodeOpts)
		if err != nil {
			t.Fatal(err)
		}
		d.Terminal.Screens.Remove(screen.Alternate)
		prog, err := dec.Next(d.Terminal)
		if err != nil || prog == nil || prog.Page != (ProgressPage{Key: screen.Alternate, Rows: 0, Remaining: 0}) {
			t.Fatalf("removed progress = (%+v, %v)", prog, err)
		}
		if p, err := dec.Next(d.Terminal); err != nil || p != nil {
			t.Fatalf("removed finish failed")
		}
	}

	// Removed and recreated: generation changed, discarded.
	{
		dec := NewDecoder(bytes.NewReader(crafted.Bytes()))
		d, err := dec.Ready(testSnapDecodeOpts)
		if err != nil {
			t.Fatal(err)
		}
		d.Terminal.Screens.Remove(screen.Alternate)
		d.Terminal.SwitchScreen(screen.Alternate)
		prog, err := dec.Next(d.Terminal)
		if err != nil || prog == nil || prog.Page.Key != screen.Alternate || prog.Page.Rows != 0 {
			t.Fatalf("recreated progress = (%+v, %v)", prog, err)
		}
		if p, err := dec.Next(d.Terminal); err != nil || p != nil {
			t.Fatalf("recreated finish failed")
		}
		if countListPages(d.Terminal.Screens.Get(screen.Alternate).Pages) != 1 {
			t.Fatalf("recreated alternate pages != 1")
		}
	}
}

// zig: terminal/snapshot/snapshot.zig: incremental decode discards history after a resize
func TestSnapshotIncrementalDecodeDiscardsHistoryAfterResize(t *testing.T) {
	tm := testSnapHistoryTerminal(t, 2)
	var enc bytes.Buffer
	_ = Encode(&enc, tm, testSnapEncodeOpts)

	dec := NewDecoder(bytes.NewReader(enc.Bytes()))
	d, err := dec.Ready(testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	rt := d.Terminal
	if err := rt.Resize(terminal.Resize{Cols: 3, Rows: 3}); err != nil {
		t.Fatal(err)
	}
	prim := rt.Screens.Get(screen.Primary)
	resizedTotal := prim.Pages.Scrollbar().Total

	pages := 0
	for {
		prog, err := dec.Next(rt)
		if err != nil {
			t.Fatal(err)
		}
		if prog == nil {
			break
		}
		if prog.Page.Key != screen.Primary || prog.Page.Rows != 0 {
			t.Fatalf("resized page should be dropped: %+v", prog)
		}
		pages++
	}
	if pages != 2 || prim.Pages.Scrollbar().Total != resizedTotal {
		t.Fatalf("pages=%d total=%d want 2, %d", pages, prim.Pages.Scrollbar().Total, resizedTotal)
	}
}

// zig: terminal/snapshot/snapshot.zig: decode drops history beyond the declared scrollback limits
func TestSnapshotDecodeDropsHistoryBeyondScrollbackLimits(t *testing.T) {
	tm := testSnapHistoryTerminal(t, 3)

	var raw bytes.Buffer
	if err := Encode(&raw, tm, testSnapEncodeOpts); err != nil {
		t.Fatal(err)
	}
	// Rewrite the TERMINAL record's MaxScrollbackBytes to 1 while keeping all 3
	// encoded history pages intact, matching upstream's direct limits.set(.bytes, 1).
	rawBytes := raw.Bytes()
	recs := splitSnapshotRecords(rawBytes)
	var enc bytes.Buffer
	if err := encodeEnvelope(&enc); err != nil {
		t.Fatal(err)
	}
	for _, rec := range recs {
		if rec.tag != TagTerminal {
			enc.Write(rawBytes[rec.start:rec.end])
			continue
		}
		payload := rawBytes[rec.start+RecordHeaderLen : rec.end]
		r := bytes.NewReader(payload)
		th, err := decodeTerminalHeader(r)
		if err != nil {
			t.Fatal(err)
		}
		th.MaxScrollbackBytes = u64Ptr(1)
		var patched bytes.Buffer
		if err := th.encode(&patched); err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(&patched, r); err != nil {
			t.Fatal(err)
		}
		writeRawRecord(&enc, uint16(rec.tag), patched.Bytes())
	}

	// Incremental.
	{
		dec := NewDecoder(bytes.NewReader(enc.Bytes()))
		d, err := dec.Ready(testSnapDecodeOpts)
		if err != nil {
			t.Fatal(err)
		}
		var rows []int
		for {
			prog, err := dec.Next(d.Terminal)
			if err != nil {
				t.Fatal(err)
			}
			if prog == nil {
				break
			}
			rows = append(rows, prog.Page.Rows)
		}
		if !slices.Equal(rows, []int{2, 0, 0}) {
			t.Fatalf("rows = %v, want [2 0 0]", rows)
		}
		prim := d.Terminal.Screens.Get(screen.Primary)
		if countListPages(prim.Pages) != 2 || testSnapTopLeftCodepoint(prim) != 'C' {
			t.Fatalf("limited incremental state mismatch")
		}
	}

	// One-shot.
	{
		d, err := Decode(bytes.NewReader(enc.Bytes()), testSnapDecodeOpts)
		if err != nil {
			t.Fatal(err)
		}
		prim := d.Terminal.Screens.Get(screen.Primary)
		if countListPages(prim.Pages) != 2 || testSnapTopLeftCodepoint(prim) != 'C' {
			t.Fatalf("limited one-shot state mismatch")
		}
	}
}

// zig: terminal/snapshot/snapshot.zig: incremental decode failure leaves applied history usable
func TestSnapshotIncrementalDecodeFailureLeavesAppliedHistoryUsable(t *testing.T) {
	tm := testSnapHistoryTerminal(t, 2)
	var enc bytes.Buffer
	_ = Encode(&enc, tm, testSnapEncodeOpts)

	dec := NewDecoder(bytes.NewReader(enc.Bytes()[:enc.Len()-1]))
	d, err := dec.Ready(testSnapDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	rt := d.Terminal
	for range 2 {
		prog, err := dec.Next(rt)
		if err != nil || prog == nil || prog.Page.Rows != 2 {
			t.Fatalf("expected 2 rows")
		}
	}
	if _, err := dec.Next(rt); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected ErrUnexpectedEOF, got %v", err)
	}
	if _, err := dec.Next(rt); !errors.Is(err, ErrDecoderFailed) {
		t.Fatalf("expected ErrDecoderFailed, got %v", err)
	}

	prim := rt.Screens.Get(screen.Primary)
	if countListPages(prim.Pages) != 3 || testSnapTopLeftCodepoint(prim) != 'A' {
		t.Fatalf("applied history corrupted")
	}
	prim.Pages.AssertIntegrity()
	prim.AssertIntegrity()
}

// zig: terminal/snapshot/snapshot.zig: complete snapshot restore keeps writing into its active page
func TestSnapshotRestoreKeepsWritingIntoActivePage(t *testing.T) {
	tm, _ := terminal.New(terminal.Options{Cols: 80, Rows: 24, DefaultCursorShape: screen.CursorBlock})
	for range 40 {
		testKittyFeed(tm, []byte("line\r\n"))
	}
	orig := tm.Screens.Get(screen.Primary)
	if countListPages(orig.Pages) != 1 {
		t.Fatalf("expected 1 page")
	}
	origLast := orig.Pages.Last()
	if origLast.Rows() >= int(origLast.Capacity().Rows) {
		t.Fatalf("expected spare row capacity")
	}
	origSize := orig.Pages.MemoryUsage().ResidentBytes

	cur := tm
	for i := range 3 {
		var enc bytes.Buffer
		if err := Encode(&enc, cur, testSnapEncodeOpts); err != nil {
			t.Fatalf("iter %d encode: %v", i, err)
		}
		d, err := Decode(bytes.NewReader(enc.Bytes()), testSnapDecodeOpts)
		if err != nil {
			t.Fatalf("iter %d decode: %v", i, err)
		}
		cur = d.Terminal
		prim := cur.Screens.Get(screen.Primary)
		if countListPages(prim.Pages) != 1 ||
			prim.Pages.Last().Capacity().Rows != origLast.Capacity().Rows ||
			prim.Pages.MemoryUsage().ResidentBytes != origSize {
			t.Fatalf("iter %d active page capacity/size changed: pages=%d origCap=%+v gotCap=%+v origSize=%d gotSize=%d",
				i, countListPages(prim.Pages), origLast.Capacity(), prim.Pages.Last().Capacity(), origSize, prim.Pages.MemoryUsage().ResidentBytes)
		}
		testKittyFeed(cur, []byte("more\r\n"))
		if countListPages(prim.Pages) != 1 || prim.Pages.MemoryUsage().ResidentBytes != origSize {
			t.Fatalf("iter %d write grew page count or memory", i)
		}
	}
}

func crc32cSum(data []byte) uint32 { return crc32c.Update(0, data) }
