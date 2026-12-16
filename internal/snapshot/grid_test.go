// Ported from Ghostty src/terminal/snapshot/grid.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
)

type wireCellSpec struct {
	kind            uint8
	content         uint32
	styleID         uint16
	width           uint8
	protected       bool
	hyperlink       bool
	semanticContent uint8
	hyperlinkID     uint16
}

func makeWireCell(s wireCellSpec) uint64 {
	var w uint64
	w |= uint64(s.kind & 3)
	w |= uint64(s.content&0xFFFFFF) << gridContentShift
	w |= uint64(s.styleID) << gridStyleShift
	w |= uint64(s.width&3) << gridWideShift
	if s.protected {
		w |= 1 << 44
	}
	if s.hyperlink {
		w |= gridHyperlinkBit
	}
	w |= uint64(s.semanticContent&3) << gridSemanticShift
	w |= uint64(s.hyperlinkID) << gridLinkIDShift
	return w
}

func makeWireRowByte(wrap, wrapCont bool, semanticPrompt uint8, width gridEncodedWidth) byte {
	var b byte
	if wrap {
		b |= 1 << 0
	}
	if wrapCont {
		b |= 1 << 1
	}
	b |= (semanticPrompt & 3) << 2
	b |= byte(width&3) << 4
	return b
}

// zig: terminal/snapshot/grid.zig: cell wire layout registry
func TestGridCellWireLayoutRegistry(t *testing.T) {
	// Verify native page.Cell matches the 48-bit wire registry via three probes.
	c1 := page.NewCell(0x10FFFF)
	c1.SetContentTag(page.ContentGrapheme)
	c1.SetStyleID(0xBEEF)
	c1.SetWide(page.SpacerTail)
	c1.SetProtected(true)
	w1 := makeWireCell(wireCellSpec{
		kind:      1,
		content:   0x10FFFF,
		styleID:   0xBEEF,
		width:     2,
		protected: true,
	})
	if uint64(c1) != w1 {
		t.Fatalf("probe 1 mismatch: got %#x want %#x", uint64(c1), w1)
	}

	c2 := page.NewBgPaletteCell(0xAB)
	c2.SetWide(page.SpacerHead)
	c2.SetHyperlink(true)
	c2.SetSemanticContent(page.SemanticInput)
	w2 := makeWireCell(wireCellSpec{
		kind:            2,
		content:         0xAB,
		width:           3,
		hyperlink:       true,
		semanticContent: 1,
	})
	if uint64(c2) != w2 {
		t.Fatalf("probe 2 mismatch: got %#x want %#x", uint64(c2), w2)
	}

	c3 := page.NewBgRGBCell(0x12, 0x34, 0x56)
	c3.SetWide(page.WideChar)
	c3.SetSemanticContent(page.SemanticPromptContent)
	w3 := makeWireCell(wireCellSpec{
		kind:            3,
		content:         0x563412,
		width:           1,
		semanticContent: 2,
	})
	if uint64(c3) != w3 {
		t.Fatalf("probe 3 mismatch: got %#x want %#x", uint64(c3), w3)
	}
}

// zig: terminal/snapshot/grid.zig: encoded cell width transport registry
func TestGridEncodedCellWidthTransportRegistry(t *testing.T) {
	word := makeWireCell(wireCellSpec{
		kind:        1,
		content:     0xABCDEF,
		styleID:     0x1234,
		hyperlinkID: 0x5678,
	})
	if got := byte(word >> gridContentShift); got != 0xEF {
		t.Fatalf("width 1 truncate: got %#x want 0xEF", got)
	}
	if got := uint16(word >> gridContentShift); got != 0xCDEF {
		t.Fatalf("width 2 truncate: got %#x want 0xCDEF", got)
	}
	if got := uint32(word); got != uint32(word&math.MaxUint32) {
		t.Fatalf("width 4 truncate mismatch")
	}

	if gridWidthOneMask != 0x0000_0000_0000_03FC {
		t.Fatalf("mask 1: %#x", gridWidthOneMask)
	}
	if gridWidthTwoMask != 0x0000_0000_0003_FFFC {
		t.Fatalf("mask 2: %#x", gridWidthTwoMask)
	}
	if gridWidthFourMask != 0x0000_0000_FFFF_FFFF {
		t.Fatalf("mask 4: %#x", gridWidthFourMask)
	}

	cases := []struct {
		spec  wireCellSpec
		width gridEncodedWidth
	}{
		{wireCellSpec{}, gridWidthOne},
		{wireCellSpec{content: 0xFF}, gridWidthOne},
		{wireCellSpec{content: 0x100}, gridWidthTwo},
		{wireCellSpec{content: 0xFFFF}, gridWidthTwo},
		{wireCellSpec{content: 0x10000}, gridWidthFour},
		{wireCellSpec{kind: 2, content: 7}, gridWidthFour},
		{wireCellSpec{content: 'a', styleID: 63}, gridWidthFour},
		{wireCellSpec{content: 'a', styleID: 64}, gridWidthEight},
		{wireCellSpec{width: 1, content: 'a'}, gridWidthEight},
		{wireCellSpec{protected: true}, gridWidthEight},
		{wireCellSpec{semanticContent: 1}, gridWidthEight},
		{wireCellSpec{hyperlink: true, hyperlinkID: 1}, gridWidthEight},
	}
	for i, tc := range cases {
		cw := makeWireCell(tc.spec)
		if got := selectEncodedWidth(cw); got != tc.width {
			t.Fatalf("case %d: selectEncodedWidth(%#x) = %d, want %d", i, cw, got, tc.width)
		}
		var roundtrip uint64
		switch tc.width {
		case gridWidthOne:
			roundtrip = uint64(byte(cw>>gridContentShift)) << gridContentShift
		case gridWidthTwo:
			roundtrip = uint64(uint16(cw>>gridContentShift)) << gridContentShift
		case gridWidthFour:
			roundtrip = uint64(uint32(cw))
		case gridWidthEight:
			roundtrip = cw
		}
		if roundtrip != cw {
			t.Fatalf("case %d: roundtrip %#x != %#x", i, roundtrip, cw)
		}
	}
}

// zig: terminal/snapshot/grid.zig: grid golden encoding and decoding
func TestGridGoldenEncodingAndDecoding(t *testing.T) {
	fixture := mustLoadFixture(t, "grid-v1.hex")
	cap := page.Capacity{
		Cols:          3,
		Rows:          4,
		GraphemeBytes: 64,
	}
	source := page.New(cap)

	// Row 0: semantic metadata, wide-cell pair, multi-codepoint grapheme.
	r0, wideCell := source.RowAndCell(0, 0)
	r0.SetSemanticPrompt(page.PromptPrimary)
	*wideCell = page.NewCell('A')
	wideCell.SetWide(page.WideChar)
	wideCell.SetProtected(true)
	wideCell.SetSemanticContent(page.SemanticPromptContent)

	_, tailCell := source.RowAndCell(1, 0)
	tailCell.SetWide(page.SpacerTail)
	tailCell.SetSemanticContent(page.SemanticInput)

	gRow, gCell := source.RowAndCell(2, 0)
	*gCell = page.NewCell('x')
	if err := source.SetGraphemes(gRow, 2, []uint32{0x0301, 0x0302}); err != nil {
		t.Fatal(err)
	}

	// Row 1: palette bg, rgb bg + protected, wrapped spacer head.
	_, palCell := source.RowAndCell(0, 1)
	*palCell = page.NewBgPaletteCell(7)

	_, rgbCell := source.RowAndCell(1, 1)
	*rgbCell = page.NewBgRGBCell(0xaa, 0xbb, 0xcc)
	rgbCell.SetProtected(true)

	headRow, headCell := source.RowAndCell(2, 1)
	headCell.SetWide(page.SpacerHead)
	headRow.SetWrap(true)
	headRow.SetWrapContinuation(true)
	headRow.SetSemanticPrompt(page.PromptContinuation)

	// Row 2: bare ASCII with interior blank.
	_, c := source.RowAndCell(0, 2)
	*c = page.NewCell('h')
	_, c = source.RowAndCell(2, 2)
	*c = page.NewCell('i')

	// Row 3: two-byte width for U+0416.
	_, c = source.RowAndCell(0, 3)
	*c = page.NewCell(0x0416)
	_, c = source.RowAndCell(1, 3)
	*c = page.NewCell('!')

	var encoded bytes.Buffer
	if err := encodeGrid(source, &encoded); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "grid-v1.hex", fixture, encoded.Bytes())

	dest := page.New(cap)
	var styleRemap, linkRemap idRemap
	if err := decodeGrid(dest, &oneByteReader{r: bytes.NewReader(fixture)}, &styleRemap, &linkRemap); err != nil {
		t.Fatal(err)
	}
	if err := dest.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}

	dr0, dWide := dest.RowAndCell(0, 0)
	if dWide.Codepoint() != 'A' || dWide.Wide() != page.WideChar || !dWide.Protected() ||
		dWide.SemanticContent() != page.SemanticPromptContent || dr0.SemanticPrompt() != page.PromptPrimary {
		t.Fatalf("row 0 col 0 mismatch")
	}
	_, dTail := dest.RowAndCell(1, 0)
	if dTail.Wide() != page.SpacerTail || dTail.SemanticContent() != page.SemanticInput {
		t.Fatalf("row 0 col 1 mismatch")
	}
	dGRow, _ := dest.RowAndCell(2, 0)
	if got := dest.LookupGrapheme(dGRow, 2); !slices.Equal(got, []uint32{0x0301, 0x0302}) {
		t.Fatalf("grapheme mismatch: %v", got)
	}

	_, dPal := dest.RowAndCell(0, 1)
	if dPal.ContentTag() != page.ContentBgPalette || dPal.BgPalette() != 7 {
		t.Fatalf("palette cell mismatch")
	}
	_, dRGB := dest.RowAndCell(1, 1)
	r, g, b := dRGB.BgRGB()
	if dRGB.ContentTag() != page.ContentBgRGB || r != 0xaa || g != 0xbb || b != 0xcc || !dRGB.Protected() {
		t.Fatalf("rgb cell mismatch")
	}
	dHeadRow, dHead := dest.RowAndCell(2, 1)
	if dHead.Wide() != page.SpacerHead || !dHeadRow.Wrap() || !dHeadRow.WrapContinuation() ||
		dHeadRow.SemanticPrompt() != page.PromptContinuation {
		t.Fatalf("row 1 col 2 mismatch")
	}

	if _, cell := dest.RowAndCell(0, 2); cell.Codepoint() != 'h' {
		t.Fatalf("row 2 col 0 mismatch")
	}
	if _, cell := dest.RowAndCell(1, 2); !cell.IsZero() {
		t.Fatalf("row 2 col 1 should be zero")
	}
	if _, cell := dest.RowAndCell(2, 2); cell.Codepoint() != 'i' {
		t.Fatalf("row 2 col 2 mismatch")
	}
	if _, cell := dest.RowAndCell(0, 3); cell.Codepoint() != 0x0416 {
		t.Fatalf("row 3 col 0 mismatch")
	}
	if _, cell := dest.RowAndCell(1, 3); cell.Codepoint() != '!' {
		t.Fatalf("row 3 col 1 mismatch")
	}

	var reencoded bytes.Buffer
	if err := encodeGrid(dest, &reencoded); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reencoded.Bytes(), fixture) {
		t.Fatalf("re-encoded grid differs from golden fixture")
	}
}

// zig: terminal/snapshot/grid.zig: grid elides trailing default cells
func TestGridElidesTrailingDefaultCells(t *testing.T) {
	p := page.New(page.Capacity{Cols: 80, Rows: 3})
	_, c := p.RowAndCell(2, 1)
	*c = page.NewCell('b')
	_, c = p.RowAndCell(0, 1)
	*c = page.NewCell('a')
	_, c = p.RowAndCell(4, 2)
	c.SetProtected(true)

	var encoded bytes.Buffer
	if err := encodeGrid(p, &encoded); err != nil {
		t.Fatal(err)
	}
	const wantLen = 3 + (3 + 3*1) + (3 + 5*8) + 4
	if encoded.Len() != wantLen {
		t.Fatalf("encoded len = %d, want %d", encoded.Len(), wantLen)
	}

	dest := page.New(page.Capacity{Cols: 80, Rows: 3})
	var styleRemap, linkRemap idRemap
	if err := decodeGrid(dest, bytes.NewReader(encoded.Bytes()), &styleRemap, &linkRemap); err != nil {
		t.Fatal(err)
	}
	if err := dest.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}

	if _, cell := dest.RowAndCell(0, 1); cell.Codepoint() != 'a' {
		t.Fatalf("col 0 row 1 mismatch")
	}
	if _, cell := dest.RowAndCell(2, 1); cell.Codepoint() != 'b' {
		t.Fatalf("col 2 row 1 mismatch")
	}
	if _, cell := dest.RowAndCell(4, 2); !cell.Protected() {
		t.Fatalf("col 4 row 2 should be protected")
	}
	if _, cell := dest.RowAndCell(79, 1); !cell.IsZero() {
		t.Fatalf("col 79 row 1 should be zero")
	}
}

// zig: terminal/snapshot/grid.zig: grid rejects a row cell count above the column count
func TestGridRejectsRowCellCountAboveColumnCount(t *testing.T) {
	p := page.New(page.Capacity{Cols: 2, Rows: 1})
	var styleRemap, linkRemap idRemap

	var payload bytes.Buffer
	_ = writeByte(&payload, makeWireRowByte(false, false, 0, gridWidthOne))
	_ = writeU16(&payload, 3)
	for range 3 {
		_ = writeU64(&payload, 0)
	}
	_ = writeU32(&payload, 0)

	err := decodeGrid(p, bytes.NewReader(payload.Bytes()), &styleRemap, &linkRemap)
	if !errors.Is(err, ErrInvalidRowCellCount) {
		t.Fatalf("got err %v, want ErrInvalidRowCellCount", err)
	}
}

// zig: terminal/snapshot/grid.zig: grid normalizes incomplete wide cells
func TestGridNormalizesIncompleteWideCells(t *testing.T) {
	for _, cols := range []uint16{1, 2} {
		var payload bytes.Buffer
		_ = writeByte(&payload, makeWireRowByte(false, false, 0, gridWidthEight))
		_ = writeU16(&payload, cols)
		_ = writeU64(&payload, makeWireCell(wireCellSpec{width: 1, content: 'A'}))
		if cols > 1 {
			_ = writeU64(&payload, makeWireCell(wireCellSpec{content: 'B'}))
		}
		_ = writeU32(&payload, 0)

		dest := page.New(page.Capacity{Cols: cols, Rows: 1})
		var styleRemap, linkRemap idRemap
		if err := decodeGrid(dest, bytes.NewReader(payload.Bytes()), &styleRemap, &linkRemap); err != nil {
			t.Fatal(err)
		}
		if err := dest.VerifyIntegrity(); err != nil {
			t.Fatal(err)
		}
		_, c0 := dest.RowAndCell(0, 0)
		if c0.Codepoint() != 'A' || c0.Wide() != page.Narrow {
			t.Fatalf("cols=%d col 0: cp=%#x wide=%v", cols, c0.Codepoint(), c0.Wide())
		}
		if cols > 1 {
			_, c1 := dest.RowAndCell(1, 0)
			if c1.Codepoint() != 'B' || c1.Wide() != page.Narrow {
				t.Fatalf("cols=%d col 1: cp=%#x wide=%v", cols, c1.Codepoint(), c1.Wide())
			}
		}
	}

	// Wide marker with elided spacer tail due to short cell count.
	var payload bytes.Buffer
	_ = writeByte(&payload, makeWireRowByte(false, false, 0, gridWidthEight))
	_ = writeU16(&payload, 1)
	_ = writeU64(&payload, makeWireCell(wireCellSpec{width: 1, content: 'W'}))
	_ = writeU32(&payload, 0)

	p := page.New(page.Capacity{Cols: 4, Rows: 1})
	var styleRemap, linkRemap idRemap
	if err := decodeGrid(p, bytes.NewReader(payload.Bytes()), &styleRemap, &linkRemap); err != nil {
		t.Fatal(err)
	}
	if err := p.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}
	if _, c0 := p.RowAndCell(0, 0); c0.Wide() != page.Narrow {
		t.Fatalf("col 0 wide = %v, want Narrow", c0.Wide())
	}
	if _, c1 := p.RowAndCell(1, 0); !c1.IsZero() {
		t.Fatalf("col 1 should be zero")
	}
}

// zig: terminal/snapshot/grid.zig: grid normalizes reserved cell values
func TestGridNormalizesReservedCellValues(t *testing.T) {
	p := page.New(page.Capacity{Cols: 3, Rows: 1})
	var styleRemap, linkRemap idRemap

	var payload bytes.Buffer
	_ = writeByte(&payload, 0xFD) // wrap=1, wrapCont=0, semanticPrompt=3, width=3 (eight), reserved=3
	_ = writeU16(&payload, 3)
	_ = writeU64(&payload, makeWireCell(wireCellSpec{content: 0xD800, semanticContent: 3}))
	_ = writeU64(&payload, makeWireCell(wireCellSpec{kind: 2, content: 0xFFFF07}))
	_ = writeU64(&payload, makeWireCell(wireCellSpec{content: 'x', styleID: 5, hyperlink: true, hyperlinkID: 9}))
	_ = writeU32(&payload, 0)

	if err := decodeGrid(p, bytes.NewReader(payload.Bytes()), &styleRemap, &linkRemap); err != nil {
		t.Fatal(err)
	}
	if err := p.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}

	r0, c0 := p.RowAndCell(0, 0)
	if !r0.Wrap() || r0.SemanticPrompt() != page.PromptNone {
		t.Fatalf("row flags mismatch: wrap=%v sp=%v", r0.Wrap(), r0.SemanticPrompt())
	}
	if c0.Codepoint() != 0xFFFD || c0.SemanticContent() != page.SemanticOutput {
		t.Fatalf("cell 0 mismatch: cp=%#x sc=%v", c0.Codepoint(), c0.SemanticContent())
	}
	_, c1 := p.RowAndCell(1, 0)
	if c1.ContentTag() != page.ContentBgPalette || c1.BgPalette() != 7 {
		t.Fatalf("cell 1 mismatch")
	}
	_, c2 := p.RowAndCell(2, 0)
	if c2.Codepoint() != 'x' || c2.StyleID() != 0 || c2.Hyperlink() {
		t.Fatalf("cell 2 mismatch")
	}
	if _, ok := p.LookupHyperlink(r0, 2); ok {
		t.Fatalf("cell 2 should have no hyperlink entry")
	}
}

// zig: terminal/snapshot/grid.zig: grid drops undeliverable grapheme entries
func TestGridDropsUndeliverableGraphemeEntries(t *testing.T) {
	p := page.New(page.Capacity{Cols: 4, Rows: 1, GraphemeBytes: 64})
	var styleRemap, linkRemap idRemap

	var payload bytes.Buffer
	_ = writeByte(&payload, makeWireRowByte(false, false, 0, gridWidthEight))
	_ = writeU16(&payload, 4)
	_ = writeU64(&payload, makeWireCell(wireCellSpec{kind: 1, content: 'x'}))
	_ = writeU64(&payload, makeWireCell(wireCellSpec{kind: 1, content: 'y'}))
	_ = writeU64(&payload, makeWireCell(wireCellSpec{kind: 2, content: 7}))
	_ = writeU64(&payload, 0)

	_ = writeU32(&payload, 5)
	// Valid entry with NUL and surrogate filtered out.
	_ = writeU16(&payload, 0)
	_ = writeU16(&payload, 0)
	_ = writeU16(&payload, 4)
	_ = writeU32(&payload, 0x0301)
	_ = writeU32(&payload, 0)
	_ = writeU32(&payload, 0xD800)
	_ = writeU32(&payload, 0x0302)
	// Duplicate entry for (0, 0).
	_ = writeU16(&payload, 0)
	_ = writeU16(&payload, 0)
	_ = writeU16(&payload, 1)
	_ = writeU32(&payload, 0x0303)
	// Background cell (0, 2).
	_ = writeU16(&payload, 0)
	_ = writeU16(&payload, 2)
	_ = writeU16(&payload, 1)
	_ = writeU32(&payload, 0x0301)
	// Empty cell (0, 3).
	_ = writeU16(&payload, 0)
	_ = writeU16(&payload, 3)
	_ = writeU16(&payload, 1)
	_ = writeU32(&payload, 0x0301)
	// Out-of-bounds (7, 0).
	_ = writeU16(&payload, 7)
	_ = writeU16(&payload, 0)
	_ = writeU16(&payload, 1)
	_ = writeU32(&payload, 0x0301)

	if err := decodeGrid(p, bytes.NewReader(payload.Bytes()), &styleRemap, &linkRemap); err != nil {
		t.Fatal(err)
	}
	if err := p.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}

	r0, c0 := p.RowAndCell(0, 0)
	if !c0.HasGrapheme() || !slices.Equal(p.LookupGrapheme(r0, 0), []uint32{0x0301, 0x0302}) {
		t.Fatalf("col 0 grapheme mismatch: %v", p.LookupGrapheme(r0, 0))
	}
	_, c1 := p.RowAndCell(1, 0)
	if c1.Codepoint() != 'y' || c1.HasGrapheme() {
		t.Fatalf("col 1 mismatch")
	}
	if _, c2 := p.RowAndCell(2, 0); c2.HasGrapheme() {
		t.Fatalf("col 2 should not have grapheme")
	}
	if _, c3 := p.RowAndCell(3, 0); c3.HasGrapheme() {
		t.Fatalf("col 3 should not have grapheme")
	}
}

// fullGrid decodes a row of n cells with graphemes of 64 codepoints, for a page
// with 64 chunks of four.
func fullGrid(t *testing.T, n int) *page.Page {
	t.Helper()
	p := page.New(page.Capacity{Cols: uint16(n), Rows: 1, GraphemeBytes: 512})
	var styleRemap, linkRemap idRemap

	var payload bytes.Buffer
	_ = writeByte(&payload, makeWireRowByte(false, false, 0, gridWidthEight))
	_ = writeU16(&payload, uint16(n))
	for i := range n {
		_ = writeU64(&payload, makeWireCell(wireCellSpec{kind: 1, content: uint32('x' + i)}))
	}
	_ = writeU32(&payload, uint32(n))
	for x := range n {
		writeGrapheme(&payload, x, marksFrom(64))
	}
	if err := decodeGrid(p, &payload, &styleRemap, &linkRemap); err != nil {
		t.Fatal(err)
	}
	if err := p.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}

	// Four fill the page.
	if u := p.Usage().GraphemeBytes; u.Used != u.Capacity || p.GraphemeCount() != 4 {
		t.Fatalf("%d graphemes with %d of %d bytes", p.GraphemeCount(), u.Used, u.Capacity)
	}
	for x := range 4 {
		if cps := p.LookupGrapheme(p.Row(0), x); !slices.Equal(cps, marksFrom(64)) {
			t.Fatalf("col %d has %d codepoints", x, len(cps))
		}
	}
	return p
}

// marksFrom returns n different codepoints.
func marksFrom(n int) []uint32 {
	cps := make([]uint32, n)
	for i := range cps {
		cps[i] = 0x300 + uint32(i)
	}
	return cps
}

func writeGrapheme(w *bytes.Buffer, x int, cps []uint32) {
	_ = writeU16(w, 0)
	_ = writeU16(w, uint16(x))
	_ = writeU16(w, uint16(len(cps)))
	for _, cp := range cps {
		_ = writeU32(w, cp)
	}
}

// zig: terminal/snapshot/grid.zig: grid drops a complete grapheme that exceeds capacity
func TestGridDropsACompleteGraphemeThatExceedsCapacity(t *testing.T) {
	p := fullGrid(t, 5)
	r, c := p.RowAndCell(4, 0)
	if c.Codepoint() != 'x'+4 || c.HasGrapheme() || !r.Grapheme() {
		t.Fatalf("col 4: cp=%#x hasGrapheme=%v rowGrapheme=%v", c.Codepoint(), c.HasGrapheme(), r.Grapheme())
	}
}

// zig: terminal/snapshot/grid.zig: grid restores graphemes that fill the capacity
func TestGridRestoresGraphemesThatFillTheCapacity(t *testing.T) { fullGrid(t, 4) }

// zig: terminal/snapshot/grid.zig: grid caps a grapheme entry at the native cluster length
func TestGridCapsAGraphemeEntryAtTheNativeClusterLength(t *testing.T) {
	p := page.New(page.Capacity{Cols: 3, Rows: 1, GraphemeBytes: 512})
	var styleRemap, linkRemap idRemap

	var payload bytes.Buffer
	_ = writeByte(&payload, makeWireRowByte(false, false, 0, gridWidthEight))
	_ = writeU16(&payload, 3)
	for i := range 3 {
		_ = writeU64(&payload, makeWireCell(wireCellSpec{kind: 1, content: uint32('x' + i)}))
	}
	_ = writeU32(&payload, 3)
	// The invalid one does not count for the limit.
	writeGrapheme(&payload, 0, append([]uint32{0xD800}, marksFrom(80)...))
	// None is valid, so the cell has no grapheme.
	writeGrapheme(&payload, 1, []uint32{0, 0xD800, 0x110000})
	// This is only read if all of the others was.
	writeGrapheme(&payload, 2, []uint32{0x301})

	if err := decodeGrid(p, &payload, &styleRemap, &linkRemap); err != nil {
		t.Fatal(err)
	}
	if err := p.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}
	if payload.Len() != 0 {
		t.Fatalf("%d bytes are left", payload.Len())
	}
	r := p.Row(0)
	if cps := p.LookupGrapheme(r, 0); !slices.Equal(cps, marksFrom(page.GraphemeMaxLen)) {
		t.Fatalf("col 0 has %d codepoints", len(cps))
	}
	if _, c := p.RowAndCell(1, 0); c.Codepoint() != 'y' || c.HasGrapheme() {
		t.Fatalf("col 1: cp=%#x hasGrapheme=%v", c.Codepoint(), c.HasGrapheme())
	}
	if cps := p.LookupGrapheme(r, 2); !slices.Equal(cps, []uint32{0x301}) || p.GraphemeCount() != 2 {
		t.Fatalf("col 2 has %v, of %d graphemes", cps, p.GraphemeCount())
	}
}

// zig: terminal/snapshot/grid.zig: grid encodes rows at their narrowest width
func TestGridEncodesRowsAtNarrowestWidth(t *testing.T) {
	p := page.New(page.Capacity{Cols: 2, Rows: 4, Styles: 8})

	// Row 0: width 0 (Latin-1).
	_, c := p.RowAndCell(0, 0)
	*c = page.NewCell('A')
	_, c = p.RowAndCell(1, 0)
	*c = page.NewCell(0xFF)

	// Row 1: width 1 (BMP).
	_, c = p.RowAndCell(0, 1)
	*c = page.NewCell(0x0100)

	// Row 2: width 2 (small style ID + bg palette).
	boldStyle := page.Style{Flags: page.Bold}
	styleID, err := p.Styles.Add(boldStyle)
	if err != nil {
		t.Fatal(err)
	}
	if styleID > 63 {
		t.Fatalf("styleID = %d, want <= 63", styleID)
	}
	r2, styledCell := p.RowAndCell(0, 2)
	*styledCell = page.NewCell('s')
	styledCell.SetStyleID(styleID)
	r2.SetStyled(true)
	_, bgCell := p.RowAndCell(1, 2)
	*bgCell = page.NewBgPaletteCell(7)

	// Row 3: width 3 (protected).
	_, protCell := p.RowAndCell(0, 3)
	protCell.SetProtected(true)

	var encoded bytes.Buffer
	if err := encodeGrid(p, &encoded); err != nil {
		t.Fatal(err)
	}
	b := encoded.Bytes()
	const wantLen = (3 + 2*1) + (3 + 1*2) + (3 + 2*4) + (3 + 1*8) + 4
	if len(b) != wantLen {
		t.Fatalf("encoded len = %d, want %d", len(b), wantLen)
	}
	if b[0]&0x30 != 0<<4 || b[5]&0x30 != 1<<4 || b[10]&0x30 != 2<<4 || b[21]&0x30 != 3<<4 {
		t.Fatalf("row width bits mismatch: %#x %#x %#x %#x", b[0]&0x30, b[5]&0x30, b[10]&0x30, b[21]&0x30)
	}

	dest := page.New(page.Capacity{Cols: 2, Rows: 4, Styles: 8})
	styleRemap := newIDRemap()
	var linkRemap idRemap
	nativeStyle, err := dest.Styles.Add(boldStyle)
	if err != nil {
		t.Fatal(err)
	}
	styleRemap.put(styleID, nativeStyle)

	if err := decodeGrid(dest, bytes.NewReader(b), &styleRemap, &linkRemap); err != nil {
		t.Fatal(err)
	}
	if err := dest.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}

	if _, cell := dest.RowAndCell(0, 0); cell.Codepoint() != 'A' {
		t.Fatalf("row 0 col 0 mismatch")
	}
	if _, cell := dest.RowAndCell(1, 0); cell.Codepoint() != 0xFF {
		t.Fatalf("row 0 col 1 mismatch")
	}
	if _, cell := dest.RowAndCell(0, 1); cell.Codepoint() != 0x0100 {
		t.Fatalf("row 1 col 0 mismatch")
	}
	dr2, ds := dest.RowAndCell(0, 2)
	if ds.Codepoint() != 's' || ds.StyleID() != nativeStyle || !dr2.Styled() {
		t.Fatalf("row 2 col 0 mismatch")
	}
	if _, cell := dest.RowAndCell(1, 2); cell.BgPalette() != 7 {
		t.Fatalf("row 2 col 1 mismatch")
	}
	if _, cell := dest.RowAndCell(0, 3); !cell.Protected() {
		t.Fatalf("row 3 col 0 mismatch")
	}
}

// zig: terminal/snapshot/grid.zig: grid decodes non-canonical cell widths
func TestGridDecodesNonCanonicalCellWidths(t *testing.T) {
	p := page.New(page.Capacity{Cols: 2, Rows: 1})
	var styleRemap, linkRemap idRemap

	var payload bytes.Buffer
	_ = writeByte(&payload, makeWireRowByte(false, false, 0, gridWidthEight))
	_ = writeU16(&payload, 2)
	_ = writeU64(&payload, makeWireCell(wireCellSpec{content: 'o'}))
	_ = writeU64(&payload, makeWireCell(wireCellSpec{content: 'k'}))
	_ = writeU32(&payload, 0)

	if err := decodeGrid(p, bytes.NewReader(payload.Bytes()), &styleRemap, &linkRemap); err != nil {
		t.Fatal(err)
	}
	if err := p.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}
	if _, c0 := p.RowAndCell(0, 0); c0.Codepoint() != 'o' {
		t.Fatalf("col 0 mismatch")
	}
	if _, c1 := p.RowAndCell(1, 0); c1.Codepoint() != 'k' {
		t.Fatalf("col 1 mismatch")
	}

	var reencoded bytes.Buffer
	if err := encodeGrid(p, &reencoded); err != nil {
		t.Fatal(err)
	}
	if reencoded.Len() != 3+2+4 {
		t.Fatalf("re-encoded len = %d, want 9", reencoded.Len())
	}
}

// zig: terminal/snapshot/grid.zig: grid normalizes surrogates in two-byte cells
func TestGridNormalizesSurrogatesInTwoByteCells(t *testing.T) {
	p := page.New(page.Capacity{Cols: 2, Rows: 1})
	var styleRemap, linkRemap idRemap

	var payload bytes.Buffer
	_ = writeByte(&payload, makeWireRowByte(false, false, 0, gridWidthTwo))
	_ = writeU16(&payload, 2)
	_ = writeU16(&payload, 0xD800)
	_ = writeU16(&payload, 0x0416)
	_ = writeU32(&payload, 0)

	if err := decodeGrid(p, bytes.NewReader(payload.Bytes()), &styleRemap, &linkRemap); err != nil {
		t.Fatal(err)
	}
	if err := p.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}
	if _, c0 := p.RowAndCell(0, 0); c0.Codepoint() != 0xFFFD {
		t.Fatalf("col 0 = %#x, want 0xFFFD", c0.Codepoint())
	}
	if _, c1 := p.RowAndCell(1, 0); c1.Codepoint() != 0x0416 {
		t.Fatalf("col 1 = %#x, want 0x0416", c1.Codepoint())
	}
}

// zig: terminal/snapshot/grid.zig: grid four-byte cells run full normalization
func TestGridFourByteCellsRunFullNormalization(t *testing.T) {
	p := page.New(page.Capacity{Cols: 3, Rows: 1, Styles: 8})
	var styleRemap, linkRemap idRemap

	var payload bytes.Buffer
	_ = writeByte(&payload, makeWireRowByte(false, false, 0, gridWidthFour))
	_ = writeU16(&payload, 3)
	_ = writeU32(&payload, uint32(makeWireCell(wireCellSpec{content: page.KittyPlaceholder})))
	_ = writeU32(&payload, uint32(makeWireCell(wireCellSpec{content: 'x', styleID: 63})))
	_ = writeU32(&payload, uint32(makeWireCell(wireCellSpec{kind: 2, content: 0xFFFF07})))
	_ = writeU32(&payload, 0)

	if err := decodeGrid(p, bytes.NewReader(payload.Bytes()), &styleRemap, &linkRemap); err != nil {
		t.Fatal(err)
	}
	if err := p.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}

	r0, c0 := p.RowAndCell(0, 0)
	if c0.Codepoint() != page.KittyPlaceholder || !r0.KittyVirtualPlaceholder() {
		t.Fatalf("col 0 mismatch: cp=%#x hint=%v", c0.Codepoint(), r0.KittyVirtualPlaceholder())
	}
	_, c1 := p.RowAndCell(1, 0)
	if c1.Codepoint() != 'x' || c1.StyleID() != 0 {
		t.Fatalf("col 1 mismatch")
	}
	_, c2 := p.RowAndCell(2, 0)
	if c2.ContentTag() != page.ContentBgPalette || c2.BgPalette() != 7 {
		t.Fatalf("col 2 mismatch")
	}
}
