package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"math/rand/v2"
	"slices"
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

// TestRowOfFourByteCellsIsDecodedAsCellByCell checks that decodeRowFour does
// what applyCell does for each cell of four bytes: the cells, the flags of the
// row, and the references of the styles.
func TestRowOfFourByteCellsIsDecodedAsCellByCell(t *testing.T) {
	const cols = 200
	rng := rand.New(rand.NewPCG(1, 2))
	for round := range 200 {
		pages := [2]*page.Page{}
		remap := newIDRemap()
		for i := range pages {
			pages[i] = page.New(page.Capacity{Cols: cols, Rows: 1, Styles: 64})
			for s := range 20 {
				id, err := pages[i].Styles.Add(page.Style{Fg: page.PaletteColor(uint8(s + 1))})
				if err != nil {
					t.Fatal(err)
				}
				if i == 0 && s%3 != 0 {
					remap.put(uint16(s+1), id)
				}
			}
		}
		// Encoded styles 21-63 are not in the remap, as are some below.
		// Styles go on for runs of cells, so that there are groups of eight
		// with one style. Every other round has only plain text.
		plain := round%2 == 0
		style := uint32(0)
		wire := make([]byte, 4*cols)
		for x := range cols {
			var w uint32
			switch k := rng.IntN(16); {
			case plain || k >= 4:
				w = uint32('a'+rng.IntN(26)) << gridContentShift
				if k == 15 {
					w = uint32(0x7F00+rng.IntN(0x200)) << gridContentShift
				}
			case k == 0: // empty
			case k == 1:
				w = uint32(rng.IntN(4)) | uint32(rng.IntN(1<<24))<<gridContentShift
			case k == 2:
				w = page.KittyPlaceholder << gridContentShift
			case k == 3:
				w = uint32(0xD800+rng.IntN(0x800))<<gridContentShift | uint32(rng.IntN(2))
			}
			if rng.IntN(12) == 0 {
				style = uint32(rng.IntN(min(64, 4+round%61)))
			}
			if w != 0 {
				w |= style << gridStyleShift
			}
			binary.LittleEndian.PutUint32(wire[4*x:], w)
		}

		// Rows of any length, so that groups of eight leave cells over.
		n := cols - rng.IntN(16)
		wire = wire[:4*n]
		fast, slow := pages[0], pages[1]
		fastRow, slowRow := fast.Row(0), slow.Row(0)
		decodeRowFour(fast, fastRow, fast.Cells(fastRow)[:n], wire, &remap)
		var noLinks idRemap
		for x := range n {
			applyCell(slow, slowRow, slow.Cells(slowRow), x, uint64(binary.LittleEndian.Uint32(wire[4*x:])), &remap, &noLinks)
		}
		if *fastRow != *slowRow {
			t.Fatalf("round %d: row %x, want %x", round, *fastRow, *slowRow)
		}
		if got, want := fast.Cells(fastRow), slow.Cells(slowRow); !slices.Equal(got, want) {
			t.Fatalf("round %d: cells differ", round)
		}
		for id := range uint16(21) {
			if id == 0 {
				continue
			}
			if got, want := fast.Styles.RefCount(id), slow.Styles.RefCount(id); got != want {
				t.Fatalf("round %d: style %d has %d references, want %d", round, id, got, want)
			}
		}
	}
}

// appendRow writes the cells of a row a word at a time; the bytes are those
// of writing them one at a time, for every width and length.
func TestRowIsWrittenAsCellByCell(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	p := page.New(page.Capacity{Cols: 40, Rows: 1})
	row := p.Row(0)
	for round := range 2000 {
		width := []gridEncodedWidth{gridWidthOne, gridWidthTwo, gridWidthFour, gridWidthEight}[round%4]
		cells := p.Cells(row)[:rng.IntN(41)]
		for i := range cells {
			cells[i] = page.Cell(rng.Uint64() &^ (gridHyperlinkBit | gridLinkIDMask))
		}
		var want []byte
		want = append(want, encodeRowFlags(row, width))
		want = binary.LittleEndian.AppendUint16(want, uint16(len(cells)))
		for _, c := range cells {
			switch width {
			case gridWidthOne:
				want = append(want, byte(uint64(c)>>gridContentShift))
			case gridWidthTwo:
				want = binary.LittleEndian.AppendUint16(want, uint16(uint64(c)>>gridContentShift))
			case gridWidthFour:
				want = binary.LittleEndian.AppendUint32(want, uint32(c))
			case gridWidthEight:
				want = binary.LittleEndian.AppendUint64(want, cellWireBits(c, 0))
			}
		}
		prefix := []byte{0xAA}
		got := appendRow(prefix, p, row, cells, width, false)
		if !slices.Equal(got[1:], want) || got[0] != 0xAA {
			t.Fatalf("width %v, %d cells: %x, want %x", width, len(cells), got[1:], want)
		}
	}
}

// checkWide finds what a check of each cell with its neighbors finds.
func TestWideCellsAreCheckedAsCellByCell(t *testing.T) {
	want := func(row *page.Row, cells []page.Cell) bool {
		for x, c := range cells {
			switch c.Wide() {
			case page.WideChar:
				if x+1 == len(cells) || cells[x+1].Wide() != page.SpacerTail {
					return false
				}
			case page.SpacerTail:
				if x == 0 || cells[x-1].Wide() != page.WideChar {
					return false
				}
			case page.SpacerHead:
				if x+1 != len(cells) || !row.Wrap() {
					return false
				}
			}
		}
		return true
	}
	rng := rand.New(rand.NewPCG(17, 18))
	p := page.New(page.Capacity{Cols: 40, Rows: 1})
	row := p.Row(0)
	valid := 0
	for round := range 20000 {
		cells := p.Cells(row)[:1+rng.IntN(40)]
		clear(cells)
		row.SetWrap(rng.IntN(2) == 0)
		count := rng.IntN(len(cells) + 1)
		if rng.IntN(2) == 0 {
			count = len(cells)
		}
		for x := 0; x < count; x++ {
			// Everything else in the cells must not matter.
			cells[x] = page.Cell(rng.Uint64())
			cells[x].SetWide(page.Narrow)
			if rng.IntN(2) == 0 && x+1 < count {
				cells[x].SetWide(page.WideChar)
				x++
				cells[x] = page.Cell(rng.Uint64())
				cells[x].SetWide(page.SpacerTail)
			}
		}
		if count > 0 && rng.IntN(4) == 0 {
			cells[count-1].SetWide(page.SpacerHead)
		}
		if count > 0 && rng.IntN(2) == 0 {
			cells[rng.IntN(count)].SetWide(page.Wide(rng.IntN(4)))
		}
		w := want(row, cells)
		if w {
			valid++
		}
		if err := checkWide(row, cells, count); (err == nil) != w {
			t.Fatalf("round %d: %v for %d of %d cells %x, want valid %v", round, err, count, len(cells), cells, w)
		}
		// The decoder relies on this.
		before := slices.Clone(cells)
		for x := range count {
			normalizeWide(row, cells, x)
		}
		if w && !slices.Equal(cells, before) {
			t.Fatalf("round %d: valid cells %x became %x", round, before, cells)
		}
	}
	if valid < 5000 || valid > 15000 {
		t.Fatalf("%d rows were valid", valid)
	}
}

// The CRC of the prefix of a record is that of the standard library.
func TestRecordPrefixCRCIsCRC32C(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 12))
	for range 1000 {
		tag, n := RecordTag(rng.Uint32()), rng.Uint32()
		var prefix [6]byte
		binary.LittleEndian.PutUint16(prefix[0:2], uint16(tag))
		binary.LittleEndian.PutUint32(prefix[2:6], n)
		if got, want := crc32cPrefix(tag, n), crc32.Update(0, crc32cTable, prefix[:]); got != want {
			t.Fatalf("crc32cPrefix(%d, %d) = %#x, want %#x", tag, n, got, want)
		}
	}
}

// decodeRowEight decodes as applyCell does cell by cell: the cells, the row
// flags, and the references of the styles.
func TestRowOfEightByteCellsIsDecodedAsCellByCell(t *testing.T) {
	const cols = 100
	rng := rand.New(rand.NewPCG(15, 16))
	for round := range 300 {
		pages := [2]*page.Page{}
		remap := newIDRemap()
		for i := range pages {
			pages[i] = page.New(page.Capacity{Cols: cols, Rows: 1, Styles: 64})
			for s := range 20 {
				id, err := pages[i].Styles.Add(page.Style{Fg: page.PaletteColor(uint8(s + 1))})
				if err != nil {
					t.Fatal(err)
				}
				if i == 0 && s%3 != 0 {
					remap.put(uint16(s+1), id)
				}
			}
		}
		n := cols - rng.IntN(16)
		style := uint64(0)
		wire := make([]byte, 8*n)
		for x := range n {
			var w uint64
			switch k := rng.IntN(20); {
			case k >= 6:
				w = uint64('a'+rng.IntN(0x7F00)) << gridContentShift
			case k == 0: // empty
			case k == 1:
				w = rng.Uint64() &^ (gridHyperlinkBit | gridLinkIDMask)
			case k == 2:
				w = page.KittyPlaceholder << gridContentShift
			case k == 3:
				w = uint64(0xD800+rng.IntN(0x800))<<gridContentShift | uint64(rng.IntN(2))
			case k == 4:
				w = uint64(rng.IntN(4))<<gridWideShift | uint64(0x4E00+rng.IntN(0x100))<<gridContentShift
			case k == 5:
				w = uint64(rng.IntN(4))<<gridSemanticShift | 'x'<<gridContentShift
			}
			if rng.IntN(12) == 0 {
				style = uint64(rng.IntN(min(64, 4+round%61)))
			}
			if w != 0 && w&gridStyleMask == 0 {
				w |= style << gridStyleShift
			}
			binary.LittleEndian.PutUint64(wire[8*x:], w)
		}

		fast, slow := pages[0], pages[1]
		fastRow, slowRow := fast.Row(0), slow.Row(0)
		var noLinks idRemap
		decodeRowEight(fast, fastRow, fast.Cells(fastRow)[:n], wire, &remap, &noLinks)
		for x := range n {
			applyCell(slow, slowRow, slow.Cells(slowRow), x, binary.LittleEndian.Uint64(wire[8*x:]), &remap, &noLinks)
		}
		if *fastRow != *slowRow {
			t.Fatalf("round %d: row %x, want %x", round, *fastRow, *slowRow)
		}
		if got, want := fast.Cells(fastRow), slow.Cells(slowRow); !slices.Equal(got, want) {
			t.Fatalf("round %d: cells differ", round)
		}
		for id := range uint16(21) {
			if id == 0 {
				continue
			}
			if got, want := fast.Styles.RefCount(id), slow.Styles.RefCount(id); got != want {
				t.Fatalf("round %d: style %d has %d references, want %d", round, id, got, want)
			}
		}
	}
}
