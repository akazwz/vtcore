// Ported from Ghostty src/terminal/snapshot/page.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"slices"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
)

// zig: terminal/snapshot/page.zig: PAGE header golden encoding and decoding
func TestPageHeaderGoldenEncodingAndDecoding(t *testing.T) {
	fixture := mustLoadFixture(t, "page-header-v1.hex")
	h := PageHeader{
		Columns:                0x0102,
		Rows:                   0x0304,
		StyleCount:             0x0506,
		HyperlinkCount:         0x0708,
		StyleCapacity:          0x090a,
		HyperlinkCapacityBytes: 0x0b0c,
		GraphemeCapacityBytes:  0x0d0e0f10,
		StringCapacityBytes:    0x11121314,
	}

	var buf bytes.Buffer
	if err := h.encode(&buf); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "page-header-v1.hex", fixture, buf.Bytes())

	got, err := decodePageHeader(&oneByteReader{r: bytes.NewReader(fixture)})
	if err != nil {
		t.Fatal(err)
	}
	if got != h {
		t.Fatalf("got %+v, want %+v", got, h)
	}
}

// zig: terminal/snapshot/page.zig: reject every truncation
func TestPageHeaderRejectEveryTruncation(t *testing.T) {
	fixture := mustLoadFixture(t, "page-header-v1.hex")
	for l := range pageHeaderLen {
		_, err := decodePageHeader(bytes.NewReader(fixture[:l]))
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("len=%d: got %v, want ErrUnexpectedEOF", l, err)
		}
	}
}

// zig: terminal/snapshot/page.zig: framed PAGE encode and decode a sparse native page
func TestPageEncodeDecodeSparseNativePage(t *testing.T) {
	fixture := mustLoadFixture(t, "page-v1.hex")
	cap := page.NewCapacity(3, 2)
	cap.Styles = 8
	cap.HyperlinkBytes = 512
	cap.GraphemeBytes = 128
	cap.StringBytes = 256
	p := page.New(cap)

	bold := page.Style{Flags: page.Bold}
	italic := page.Style{Flags: page.Italic}
	bg42 := page.Style{Bg: page.PaletteColor(42)}

	styleA, err := p.Styles.Add(bold)
	if err != nil {
		t.Fatal(err)
	}
	deadStyle, err := p.Styles.Add(italic)
	if err != nil {
		t.Fatal(err)
	}
	styleB, err := p.Styles.Add(bg42)
	if err != nil {
		t.Fatal(err)
	}
	p.Styles.Release(deadStyle)

	r0, first := p.RowAndCell(0, 0)
	first.SetStyleID(styleA)
	r0.SetStyled(true)

	_, second := p.RowAndCell(1, 0)
	second.SetStyleID(styleB)

	_, third := p.RowAndCell(2, 0)
	p.Styles.Use(styleA)
	third.SetStyleID(styleA)

	linkA, err := p.InsertHyperlink(page.Hyperlink{Explicit: true, ID: "a", URI: "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	deadLink, err := p.InsertHyperlink(page.Hyperlink{Explicit: true, ID: "dead-id", URI: "dead-uri"})
	if err != nil {
		t.Fatal(err)
	}
	linkB, err := p.InsertHyperlink(page.Hyperlink{Implicit: 0x01020304, URI: "beta"})
	if err != nil {
		t.Fatal(err)
	}
	p.Hyperlinks.Release(deadLink)

	p.Hyperlinks.Use(linkA)
	if err := p.SetHyperlink(r0, 0, linkA); err != nil {
		t.Fatal(err)
	}
	if err := p.SetHyperlink(r0, 1, linkB); err != nil {
		t.Fatal(err)
	}
	if err := p.SetHyperlink(r0, 2, linkA); err != nil {
		t.Fatal(err)
	}

	r1, gCell := p.RowAndCell(0, 1)
	*gCell = page.NewCell('x')
	if err := p.SetGraphemes(r1, 0, []uint32{0x0301, 0x0302}); err != nil {
		t.Fatal(err)
	}

	first.SetCodepoint('A')
	first.SetWide(page.WideChar)
	first.SetProtected(true)
	first.SetSemanticContent(page.SemanticPromptContent)
	r0.SetSemanticPrompt(page.PromptPrimary)

	second.SetWide(page.SpacerTail)
	second.SetSemanticContent(page.SemanticInput)

	// Set palette bg on col 2 row 0 while preserving its style & hyperlink bits.
	third.SetContentTag(page.ContentBgPalette)
	*third = (*third &^ page.Cell((1<<24-1)<<2)) | page.Cell(7)<<2

	_, rgbCell := p.RowAndCell(1, 1)
	*rgbCell = page.NewBgRGBCell(0xaa, 0xbb, 0xcc)
	rgbCell.SetProtected(true)

	_, headCell := p.RowAndCell(2, 1)
	headCell.SetWide(page.SpacerHead)
	r1.SetWrap(true)
	r1.SetWrapContinuation(true)
	r1.SetSemanticPrompt(page.PromptContinuation)

	wantHeader := PageHeader{
		Columns:                3,
		Rows:                   2,
		StyleCount:             2,
		HyperlinkCount:         2,
		StyleCapacity:          8,
		HyperlinkCapacityBytes: 512,
		GraphemeCapacityBytes:  128,
		StringCapacityBytes:    256,
	}
	if got := pageHeaderFromPage(p); got != wantHeader {
		t.Fatalf("header got %+v, want %+v", got, wantHeader)
	}

	var encoded bytes.Buffer
	if err := encodePagePayload(p, &encoded); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixturePage, "page-v1.hex", fixture, encoded.Bytes())

	decoded, err := decodePagePayload(&oneByteReader{r: bytes.NewReader(fixture)})
	if err != nil {
		t.Fatal(err)
	}
	if got := pageHeaderFromPage(decoded); got != wantHeader {
		t.Fatalf("decoded header got %+v, want %+v", got, wantHeader)
	}
	if err := decoded.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}

	type styleItem struct {
		id page.StyleID
		s  page.Style
	}
	var styles []styleItem
	decoded.Styles.All(func(id page.StyleID, s *page.Style) bool {
		styles = append(styles, styleItem{id, *s})
		return true
	})
	if len(styles) != 2 || styles[0].id != 1 || styles[0].s != bold || styles[1].id != 2 || styles[1].s != bg42 {
		t.Fatalf("decoded styles mismatch: %+v", styles)
	}
	if decoded.Styles.RefCount(1) != 2 || decoded.Styles.RefCount(2) != 1 {
		t.Fatalf("style refcounts = (%d, %d), want (2, 1)", decoded.Styles.RefCount(1), decoded.Styles.RefCount(2))
	}

	var linkIDs []page.HyperlinkID
	decoded.Hyperlinks.All(func(id page.HyperlinkID, _ *page.HyperlinkEntry) bool {
		linkIDs = append(linkIDs, id)
		return true
	})
	if len(linkIDs) != 2 || linkIDs[0] != 1 || linkIDs[1] != 2 {
		t.Fatalf("decoded linkIDs = %v", linkIDs)
	}
	if h := decoded.Hyperlink(1); !h.Explicit || h.ID != "a" || h.URI != "alpha" {
		t.Fatalf("link 1 = %+v", h)
	}
	if h := decoded.Hyperlink(2); h.Explicit || h.Implicit != 0x01020304 || h.URI != "beta" {
		t.Fatalf("link 2 = %+v", h)
	}

	dr0, dFirst := decoded.RowAndCell(0, 0)
	if dFirst.StyleID() != 1 {
		t.Fatalf("first style = %d", dFirst.StyleID())
	}
	if id, ok := decoded.LookupHyperlink(dr0, 0); !ok || id != 1 {
		t.Fatalf("first link = (%d, %v)", id, ok)
	}
	_, dSecond := decoded.RowAndCell(1, 0)
	if dSecond.StyleID() != 2 {
		t.Fatalf("second style = %d", dSecond.StyleID())
	}
	if id, ok := decoded.LookupHyperlink(dr0, 1); !ok || id != 2 {
		t.Fatalf("second link = (%d, %v)", id, ok)
	}

	// Re-encode compacts sparse IDs; second round-trip stabilizes byte-for-byte.
	var reencoded bytes.Buffer
	if err := encodePagePayload(decoded, &reencoded); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(encoded.Bytes(), reencoded.Bytes()) {
		t.Fatalf("compacted re-encode should differ from sparse original")
	}

	decodedAgain, err := decodePagePayload(bytes.NewReader(reencoded.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if err := decodedAgain.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}
	var reencodedAgain bytes.Buffer
	if err := encodePagePayload(decodedAgain, &reencodedAgain); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reencoded.Bytes(), reencodedAgain.Bytes()) {
		t.Fatalf("second re-encode did not stabilize")
	}
}

// zig: terminal/snapshot/page.zig: PAGE header hyperlink capacity hint covers both tables
func TestPageHeaderHyperlinkCapacityHintCoversBothTables(t *testing.T) {
	c0 := page.NewCapacity(80, 24)
	c0.HyperlinkBytes = 2 * hyperlinkItemSize
	c0.HyperlinkCells = 1500

	c1 := page.NewCapacity(80, 24)
	c1.HyperlinkBytes = 300 * hyperlinkItemSize
	c1.HyperlinkCells = 8

	c2 := page.NewCapacity(80, 24)
	c2.HyperlinkBytes = 0
	c2.HyperlinkCells = 0

	c3 := page.NewCapacity(80, 24)

	c4 := page.NewCapacity(200, 200)
	c4.HyperlinkCells = math.MaxUint16

	c5 := page.NewCapacity(200, 200)
	c5.HyperlinkCells = maxHintedHyperlinkCells + 1

	cases := []page.Capacity{c0, c1, c2, c3, c4, c5}
	for i, c := range cases {
		p := page.New(c)
		decoded, err := pageHeaderFromPage(p).pageCapacity()
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if decoded.HyperlinkBytes < c.HyperlinkBytes {
			t.Fatalf("case %d: hyperlinkBytes %d < %d", i, decoded.HyperlinkBytes, c.HyperlinkBytes)
		}
		cells := int(c.Cols) * int(c.Rows)
		if int(decoded.HyperlinkCells) < min(int(c.HyperlinkCells), cells) {
			t.Fatalf("case %d: hyperlinkCells %d < min(%d, %d)", i, decoded.HyperlinkCells, c.HyperlinkCells, cells)
		}
		if decoded.Styles != c.Styles || decoded.StringBytes != c.StringBytes {
			t.Fatalf("case %d: other fields changed: %+v vs %+v", i, decoded, c)
		}
	}

	// Zero stays zero, default stays default.
	if d, err := pageHeaderFromPage(page.New(c2)).pageCapacity(); err != nil || d.HyperlinkCells != 0 || d.HyperlinkBytes != 0 {
		t.Fatalf("zero case: %+v %v", d, err)
	}
	if d, err := pageHeaderFromPage(page.New(c3)).pageCapacity(); err != nil || d != c3 {
		t.Fatalf("default case: got %+v want %+v err %v", d, c3, err)
	}
}

// zig: terminal/snapshot/page.zig: framed PAGE keeps every link of a map larger than the hint
func TestPageKeepsEveryLinkOfMapLargerThanHint(t *testing.T) {
	const cols, rows = 200, 150
	const linked = maxHintedHyperlinkCells + 1000
	cap := page.NewCapacity(cols, rows)
	cap.HyperlinkCells = linked
	p := page.New(cap)

	id, err := p.InsertHyperlink(page.Hyperlink{Implicit: 1, URI: "https://example.com/large"})
	if err != nil {
		t.Fatal(err)
	}
	p.PauseIntegrityChecks(true)
	count := 0
outer:
	for y := range rows {
		r := p.Row(y)
		for x := range cols {
			if count == linked {
				break outer
			}
			*p.Cell(r, x) = page.NewCell('L')
			if count > 0 {
				p.Hyperlinks.Use(id)
			}
			if err := p.SetHyperlink(r, x, id); err != nil {
				t.Fatal(err)
			}
			count++
		}
	}
	p.PauseIntegrityChecks(false)
	if err := p.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}
	if p.HyperlinkCount() != linked {
		t.Fatalf("source hyperlinkCount = %d, want %d", p.HyperlinkCount(), linked)
	}

	var encoded bytes.Buffer
	if err := encodePagePayload(p, &encoded); err != nil {
		t.Fatal(err)
	}
	decoded, err := decodePagePayload(bytes.NewReader(encoded.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if err := decoded.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}
	if decoded.HyperlinkCount() != linked || decoded.Capacity().HyperlinkCells < linked {
		t.Fatalf("decoded count=%d cap=%d want >= %d", decoded.HyperlinkCount(), decoded.Capacity().HyperlinkCells, linked)
	}
}

// zig: terminal/snapshot/page.zig: framed PAGE golden empty record
func TestPageGoldenEmptyRecord(t *testing.T) {
	fixture := mustLoadFixture(t, "page-empty-record-v1.hex")
	p := page.New(page.Capacity{Cols: 1, Rows: 1})

	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	if err := encodePage(p, &rw); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "page-empty-record-v1.hex", fixture, dst.Bytes())

	r := bytes.NewReader(fixture)
	hdr, err := nextHeader(r)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodePage(r, hdr)
	if err != nil {
		t.Fatal(err)
	}
	if pageHeaderFromPage(decoded) != pageHeaderFromPage(p) {
		t.Fatalf("header mismatch")
	}
}

// zig: terminal/snapshot/page.zig: framed PAGE rejects incomplete wide cells transactionally
func TestPageRejectsIncompleteWideCellsTransactionally(t *testing.T) {
	for _, cols := range []uint16{1, 2} {
		p := page.New(page.Capacity{Cols: cols, Rows: 1})
		_, first := p.RowAndCell(0, 0)
		*first = page.NewCell('A')
		first.SetWide(page.WideChar)
		if cols > 1 {
			_, second := p.RowAndCell(1, 0)
			*second = page.NewCell('B')
		}

		var dst bytes.Buffer
		dst.WriteString("prefix")
		rw := newRecordWriter(&dst)
		err := encodePage(p, &rw)
		if !errors.Is(err, ErrInvalidWideCell) {
			t.Fatalf("cols=%d: got %v, want ErrInvalidWideCell", cols, err)
		}
		if dst.String() != "prefix" {
			t.Fatalf("cols=%d: partial write leaked: %q", cols, dst.String())
		}
	}
}

// zig: terminal/snapshot/page.zig: framed PAGE rejects a different record tag
func TestPageRejectsDifferentRecordTag(t *testing.T) {
	fixture := append([]byte(nil), mustLoadFixture(t, "page-empty-record-v1.hex")...)
	binary.LittleEndian.PutUint16(fixture[0:2], uint16(TagScreen))
	r := bytes.NewReader(fixture)
	hdr, err := nextHeader(r)
	if err != nil {
		t.Fatal(err)
	}
	_, err = decodePage(r, hdr)
	if !errors.Is(err, ErrUnexpectedRecordTag) {
		t.Fatalf("got %v, want ErrUnexpectedRecordTag", err)
	}
}

// zig: terminal/snapshot/page.zig: framed PAGE preserves following bytes
func TestPagePreservesFollowingBytes(t *testing.T) {
	data := append(append([]byte(nil), mustLoadFixture(t, "page-empty-record-v1.hex")...), "next"...)
	r := bytes.NewReader(data)
	hdr, err := nextHeader(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodePage(r, hdr); err != nil {
		t.Fatal(err)
	}
	rest, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if string(rest) != "next" {
		t.Fatalf("following bytes = %q, want %q", rest, "next")
	}
}

// zig: terminal/snapshot/page.zig: decode sparse page rejects every truncation
func TestPageDecodeSparsePageRejectsEveryTruncation(t *testing.T) {
	fixture := mustLoadFixture(t, "page-v1.hex")
	for l := range len(fixture) {
		_, err := decodePagePayload(bytes.NewReader(fixture[:l]))
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("len=%d: got %v, want ErrUnexpectedEOF", l, err)
		}
	}
}

// zig: terminal/snapshot/page.zig: decode accepts unordered sparse style IDs and ignores zero
func TestPageDecodeAcceptsUnorderedSparseStyleIDsAndIgnoresZero(t *testing.T) {
	bold := page.Style{Flags: page.Bold}
	italic := page.Style{Flags: page.Italic}

	h := PageHeader{Columns: 2, Rows: 1, StyleCount: 2, StyleCapacity: 8}
	var desc bytes.Buffer
	_ = h.encode(&desc)
	_ = writeU16(&desc, 3)
	_ = encodeStyle(bold, &desc)
	_ = writeU16(&desc, 2)
	_ = encodeStyle(italic, &desc)
	_ = writeByte(&desc, makeWireRowByte(false, false, 0, gridWidthEight))
	_ = writeU16(&desc, 2)
	_ = writeU64(&desc, makeWireCell(wireCellSpec{content: 'A', styleID: 3}))
	_ = writeU64(&desc, makeWireCell(wireCellSpec{content: 'B', styleID: 2}))
	_ = writeU32(&desc, 0)

	decoded, err := decodePagePayload(bytes.NewReader(desc.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Styles.Count() != 2 {
		t.Fatalf("style count = %d, want 2", decoded.Styles.Count())
	}
	if _, c := decoded.RowAndCell(0, 0); c.StyleID() != 1 {
		t.Fatalf("col 0 style = %d, want 1", c.StyleID())
	}
	if _, c := decoded.RowAndCell(1, 0); c.StyleID() != 2 {
		t.Fatalf("col 1 style = %d, want 2", c.StyleID())
	}

	// Style ID 0 is ignored.
	h0 := PageHeader{Columns: 1, Rows: 1, StyleCount: 1, StyleCapacity: 8}
	var zeroBuf bytes.Buffer
	_ = h0.encode(&zeroBuf)
	_ = writeU16(&zeroBuf, 0)
	_ = encodeStyle(bold, &zeroBuf)
	_ = encodeGrid(page.New(page.Capacity{Cols: 1, Rows: 1}), &zeroBuf)

	decodedZero, err := decodePagePayload(bytes.NewReader(zeroBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if decodedZero.Styles.Count() != 0 {
		t.Fatalf("zero style count = %d, want 0", decodedZero.Styles.Count())
	}
}

// zig: terminal/snapshot/page.zig: decode accepts unordered sparse hyperlink IDs
func TestPageDecodeAcceptsUnorderedSparseHyperlinkIDs(t *testing.T) {
	h := PageHeader{
		Columns:                2,
		Rows:                   1,
		HyperlinkCount:         2,
		HyperlinkCapacityBytes: 512,
		StringCapacityBytes:    6,
	}
	var buf bytes.Buffer
	_ = h.encode(&buf)
	_ = writeU16(&buf, 3)
	_ = encodeHyperlink(page.Hyperlink{Implicit: 1, URI: "one"}, &buf)
	_ = writeU16(&buf, 2)
	_ = encodeHyperlink(page.Hyperlink{Implicit: 2, URI: "two"}, &buf)
	_ = writeByte(&buf, makeWireRowByte(false, false, 0, gridWidthEight))
	_ = writeU16(&buf, 2)
	_ = writeU64(&buf, makeWireCell(wireCellSpec{content: 'A', hyperlink: true, hyperlinkID: 3}))
	_ = writeU64(&buf, makeWireCell(wireCellSpec{content: 'B', hyperlink: true, hyperlinkID: 2}))
	_ = writeU32(&buf, 0)

	decoded, err := decodePagePayload(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Hyperlinks.Count() != 2 {
		t.Fatalf("hyperlink count = %d, want 2", decoded.Hyperlinks.Count())
	}
	r0 := decoded.Row(0)
	id0, ok0 := decoded.LookupHyperlink(r0, 0)
	id1, ok1 := decoded.LookupHyperlink(r0, 1)
	if !ok0 || !ok1 || decoded.Hyperlinks.RefCount(id0) != 1 || decoded.Hyperlinks.RefCount(id1) != 1 {
		t.Fatalf("links or refcounts mismatch")
	}
	if decoded.Hyperlink(id0).URI != "one" || decoded.Hyperlink(id1).URI != "two" {
		t.Fatalf("URIs mismatch: %q %q", decoded.Hyperlink(id0).URI, decoded.Hyperlink(id1).URI)
	}
}

// zig: terminal/snapshot/page.zig: decode defaults missing sparse cell references
func TestPageDecodeDefaultsMissingSparseCellReferences(t *testing.T) {
	var styleBuf bytes.Buffer
	_ = (PageHeader{Columns: 1, Rows: 1, StyleCapacity: 8}).encode(&styleBuf)
	_ = writeByte(&styleBuf, 0x30)
	_ = writeU16(&styleBuf, 1)
	_ = writeU64(&styleBuf, makeWireCell(wireCellSpec{styleID: 1}))
	_ = writeU32(&styleBuf, 0)

	sp, err := decodePagePayload(bytes.NewReader(styleBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if _, c := sp.RowAndCell(0, 0); c.StyleID() != 0 {
		t.Fatalf("style ID = %d, want 0", c.StyleID())
	}

	var linkBuf bytes.Buffer
	_ = (PageHeader{Columns: 1, Rows: 1, HyperlinkCapacityBytes: 512}).encode(&linkBuf)
	_ = writeByte(&linkBuf, 0x30)
	_ = writeU16(&linkBuf, 1)
	_ = writeU64(&linkBuf, makeWireCell(wireCellSpec{hyperlink: true, hyperlinkID: 1}))
	_ = writeU32(&linkBuf, 0)

	lp, err := decodePagePayload(bytes.NewReader(linkBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	r0, c := lp.RowAndCell(0, 0)
	if c.Hyperlink() {
		t.Fatalf("cell should not be hyperlinked")
	}
	if _, ok := lp.LookupHyperlink(r0, 0); ok {
		t.Fatalf("cell should not have hyperlink entry")
	}
}

// zig: terminal/snapshot/page.zig: decode normalizes invalid grid semantics
func TestPageDecodeNormalizesInvalidGridSemantics(t *testing.T) {
	var buf bytes.Buffer
	_ = (PageHeader{Columns: 3, Rows: 1}).encode(&buf)
	_ = writeByte(&buf, 0xFD)
	_ = writeU16(&buf, 3)
	_ = writeU64(&buf, makeWireCell(wireCellSpec{content: 0xD800, semanticContent: 3}))
	_ = writeU64(&buf, makeWireCell(wireCellSpec{kind: 1, content: 'x'}))
	_ = writeU64(&buf, makeWireCell(wireCellSpec{kind: 2, content: 0xFFFF07}))
	_ = writeU32(&buf, 1)
	_ = writeU16(&buf, 0)
	_ = writeU16(&buf, 1)
	_ = writeU16(&buf, 1)
	_ = writeU32(&buf, 0x0301)

	p, err := decodePagePayload(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}

	r0, c0 := p.RowAndCell(0, 0)
	if !r0.Wrap() || r0.SemanticPrompt() != page.PromptNone ||
		c0.Codepoint() != 0xFFFD || c0.Wide() != page.Narrow ||
		c0.SemanticContent() != page.SemanticOutput || c0.Protected() || c0.HasGrapheme() {
		t.Fatalf("cell 0 mismatch")
	}
	_, c1 := p.RowAndCell(1, 0)
	if c1.Codepoint() != 'x' || c1.HasGrapheme() {
		t.Fatalf("cell 1 mismatch")
	}
	_, c2 := p.RowAndCell(2, 0)
	if c2.ContentTag() != page.ContentBgPalette || c2.BgPalette() != 7 || c2.HasGrapheme() {
		t.Fatalf("cell 2 mismatch")
	}
}

// zig: terminal/snapshot/page.zig: decode rejects capacity exceeding maximum page size
func TestPageDecodeRejectsCapacityExceedingMaxPageSize(t *testing.T) {
	cases := []PageHeader{
		{Columns: 80, Rows: 24, GraphemeCapacityBytes: math.MaxUint32},
		{Columns: 80, Rows: 24, StringCapacityBytes: math.MaxUint32},
		{Columns: 23169, Rows: 23170, HyperlinkCapacityBytes: math.MaxUint16},
		{Columns: math.MaxUint16, Rows: math.MaxUint16},
	}
	for i, h := range cases {
		var buf bytes.Buffer
		_ = h.encode(&buf)
		_, err := decodePagePayload(bytes.NewReader(buf.Bytes()))
		if !errors.Is(err, ErrPageTooLarge) {
			t.Fatalf("case %d: got %v, want ErrPageTooLarge", i, err)
		}
	}
}

// zig: terminal/snapshot/page.zig: decode validates dimensions
func TestPageDecodeValidatesDimensions(t *testing.T) {
	cases := []PageHeader{
		{Columns: 0, Rows: 24},
		{Columns: 80, Rows: 0},
	}
	for i, h := range cases {
		var buf bytes.Buffer
		_ = h.encode(&buf)
		_, err := decodePagePayload(bytes.NewReader(buf.Bytes()))
		if !errors.Is(err, ErrInvalidDimensions) {
			t.Fatalf("case %d: got %v, want ErrInvalidDimensions", i, err)
		}
	}
}

type failOnceReader struct {
	data               []byte
	bytesBeforeFailure int
	failed             bool
	err                error
}

func (f *failOnceReader) Read(p []byte) (int, error) {
	if f.bytesBeforeFailure == 0 && !f.failed {
		f.failed = true
		return 0, f.err
	}
	if len(f.data) == 0 {
		return 0, io.EOF
	}
	n := len(p)
	if !f.failed && n > f.bytesBeforeFailure {
		n = f.bytesBeforeFailure
	}
	if n > len(f.data) {
		n = len(f.data)
	}
	copy(p, f.data[:n])
	f.data = f.data[n:]
	if !f.failed {
		f.bytesBeforeFailure -= n
	}
	return n, nil
}

// zig: terminal/snapshot/page.zig: decode propagates a style table read failure
func TestPageDecodePropagatesStyleTableReadFailure(t *testing.T) {
	h := PageHeader{Columns: 1, Rows: 1, StyleCount: 1, StyleCapacity: 8}
	var buf bytes.Buffer
	_ = h.encode(&buf)
	_ = writeU16(&buf, 1)
	buf.Write(make([]byte, styleEncodedLen))

	sentinel := errors.New("read failed")
	src := &failOnceReader{
		data:               buf.Bytes(),
		bytesBeforeFailure: pageHeaderLen + 2,
		err:                sentinel,
	}
	_, err := decodePagePayload(src)
	if !errors.Is(err, sentinel) {
		t.Fatalf("got %v, want sentinel read error", err)
	}
}

// zig: terminal/snapshot/page.zig: decode normalizes duplicate default and invalid style entries
func TestPageDecodeNormalizesDuplicateDefaultAndInvalidStyleEntries(t *testing.T) {
	dupStyle := page.Style{Flags: page.Bold}
	italic := page.Style{Flags: page.Italic}
	bg1 := page.Style{Bg: page.PaletteColor(1)}

	gridPage := page.New(page.Capacity{Cols: 1, Rows: 1, Styles: 8})
	rA, _ := gridPage.Styles.Add(italic)
	rB, _ := gridPage.Styles.Add(bg1)
	encodedStyleID, _ := gridPage.Styles.Add(dupStyle)
	gridPage.Styles.Release(rA)
	gridPage.Styles.Release(rB)
	gr, gc := gridPage.RowAndCell(0, 0)
	*gc = page.NewCell('A')
	gc.SetStyleID(encodedStyleID)
	gr.SetStyled(true)

	var gridBuf bytes.Buffer
	if err := encodeGrid(gridPage, &gridBuf); err != nil {
		t.Fatal(err)
	}

	// Duplicate concrete style value across two wire IDs.
	var dupBuf bytes.Buffer
	_ = (PageHeader{Columns: 1, Rows: 1, StyleCount: 2, StyleCapacity: 16, HyperlinkCapacityBytes: 512, StringCapacityBytes: 256}).encode(&dupBuf)
	_ = writeU16(&dupBuf, 1)
	_ = encodeStyle(dupStyle, &dupBuf)
	_ = writeU16(&dupBuf, encodedStyleID)
	_ = encodeStyle(dupStyle, &dupBuf)
	dupBuf.Write(gridBuf.Bytes())

	dupDecoded, err := decodePagePayload(bytes.NewReader(dupBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if dupDecoded.Styles.Count() != 1 {
		t.Fatalf("dup styles count = %d, want 1", dupDecoded.Styles.Count())
	}
	_, dc := dupDecoded.RowAndCell(0, 0)
	if dc.StyleID() == 0 || dupDecoded.Styles.Get(dc.StyleID()).Flags&page.Bold == 0 {
		t.Fatalf("dup decoded cell style mismatch")
	}

	// Explicit default style maps to 0.
	defHdr := PageHeader{Columns: 1, Rows: 1, StyleCount: 1, StyleCapacity: 16}
	var defBuf bytes.Buffer
	_ = defHdr.encode(&defBuf)
	_ = writeU16(&defBuf, encodedStyleID)
	_ = encodeStyle(page.Style{}, &defBuf)
	defBuf.Write(gridBuf.Bytes())

	defDecoded, err := decodePagePayload(bytes.NewReader(defBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if _, c := defDecoded.RowAndCell(0, 0); c.StyleID() != 0 {
		t.Fatalf("default style ID = %d, want 0", c.StyleID())
	}

	// Invalid style entry + zero capacity hint maps to 0.
	invHdr := defHdr
	invHdr.StyleCapacity = 0
	var invBuf bytes.Buffer
	_ = invHdr.encode(&invBuf)
	_ = writeU16(&invBuf, encodedStyleID)
	_ = writeByte(&invBuf, 3)
	invBuf.Write(make([]byte, styleEncodedLen-1))
	invBuf.Write(gridBuf.Bytes())

	invDecoded, err := decodePagePayload(bytes.NewReader(invBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if _, c := invDecoded.RowAndCell(0, 0); c.StyleID() != 0 {
		t.Fatalf("invalid style ID = %d, want 0", c.StyleID())
	}
}

// zig: terminal/snapshot/page.zig: decode releases unused style table references
func TestPageDecodeReleasesUnusedStyleTableReferences(t *testing.T) {
	bold := page.Style{Flags: page.Bold}

	var gridBuf bytes.Buffer
	_ = encodeGrid(page.New(page.Capacity{Cols: 1, Rows: 1}), &gridBuf)

	var buf bytes.Buffer
	_ = (PageHeader{Columns: 1, Rows: 1, StyleCount: 1, StyleCapacity: 8}).encode(&buf)
	_ = writeU16(&buf, 7)
	_ = encodeStyle(bold, &buf)
	buf.Write(gridBuf.Bytes())

	decoded, err := decodePagePayload(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Styles.Count() != 0 {
		t.Fatalf("unused style not released: count = %d", decoded.Styles.Count())
	}

	var canonical bytes.Buffer
	if err := encodePagePayload(decoded, &canonical); err != nil {
		t.Fatal(err)
	}
	ch, err := decodePageHeader(bytes.NewReader(canonical.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if ch.StyleCount != 0 {
		t.Fatalf("canonical styleCount = %d, want 0", ch.StyleCount)
	}
}

// zig: terminal/snapshot/page.zig: decode reuses duplicate hyperlinks
func TestPageDecodeReusesDuplicateHyperlinks(t *testing.T) {
	dup := page.Hyperlink{Explicit: true, ID: "id", URI: "uri"}

	gridCap := page.NewCapacity(1, 1)
	gridCap.HyperlinkBytes = 512
	gridCap.StringBytes = 64
	gridPage := page.New(gridCap)
	rA, _ := gridPage.InsertHyperlink(page.Hyperlink{Implicit: 1, URI: "one"})
	rB, _ := gridPage.InsertHyperlink(page.Hyperlink{Implicit: 2, URI: "two"})
	encodedLinkID, _ := gridPage.InsertHyperlink(page.Hyperlink{Implicit: 3, URI: "three"})
	gridPage.Hyperlinks.Release(rA)
	gridPage.Hyperlinks.Release(rB)
	gr, gc := gridPage.RowAndCell(0, 0)
	*gc = page.NewCell('A')
	if err := gridPage.SetHyperlink(gr, 0, encodedLinkID); err != nil {
		t.Fatal(err)
	}

	var gridBuf bytes.Buffer
	if err := encodeGrid(gridPage, &gridBuf); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	_ = (PageHeader{Columns: 1, Rows: 1, HyperlinkCount: 2, HyperlinkCapacityBytes: 512, StringCapacityBytes: 16}).encode(&buf)
	_ = writeU16(&buf, 1)
	_ = encodeHyperlink(dup, &buf)
	_ = writeU16(&buf, encodedLinkID)
	_ = encodeHyperlink(dup, &buf)
	buf.Write(gridBuf.Bytes())

	decoded, err := decodePagePayload(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Hyperlinks.Count() != 1 {
		t.Fatalf("hyperlink count = %d, want 1", decoded.Hyperlinks.Count())
	}
	dr0, dc := decoded.RowAndCell(0, 0)
	if !dc.Hyperlink() {
		t.Fatalf("cell should be hyperlinked")
	}
	id, ok := decoded.LookupHyperlink(dr0, 0)
	if !ok || decoded.Hyperlinks.RefCount(id) != 1 || decoded.Hyperlink(id).URI != "uri" {
		t.Fatalf("decoded hyperlink mismatch")
	}

	decoded.ClearCells(dr0, 0, 1, 0)
	if decoded.Hyperlinks.Count() != 0 {
		t.Fatalf("hyperlink not dead after clearing sole cell: count = %d", decoded.Hyperlinks.Count())
	}
}

// zig: terminal/snapshot/page.zig: discard consumes exactly one PAGE record
func TestPageDiscardConsumesExactlyOnePageRecord(t *testing.T) {
	var buf bytes.Buffer
	rw := newRecordWriter(&buf)
	p := rw.begin(TagPage)
	_, _ = p.Write([]byte("undecodable page payload"))
	if err := rw.finish(); err != nil {
		t.Fatal(err)
	}
	recLen := buf.Len()
	buf.WriteString("next")

	r := bytes.NewReader(buf.Bytes())
	hdr, err := nextHeader(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := discardPage(r, hdr); err != nil {
		t.Fatal(err)
	}
	rest, _ := io.ReadAll(r)
	if string(rest) != "next" {
		t.Fatalf("rest = %q, want %q", rest, "next")
	}

	// Wrong tag rejected.
	var wrongBuf bytes.Buffer
	wrw := newRecordWriter(&wrongBuf)
	wp := wrw.begin(TagHistory)
	_, _ = wp.Write([]byte("payload"))
	_ = wrw.finish()
	wr := bytes.NewReader(wrongBuf.Bytes())
	whdr, _ := nextHeader(wr)
	if err := discardPage(wr, whdr); !errors.Is(err, ErrUnexpectedRecordTag) {
		t.Fatalf("wrong tag got %v, want ErrUnexpectedRecordTag", err)
	}

	// Corrupted CRC rejected.
	corrupted := append([]byte(nil), buf.Bytes()[:recLen]...)
	corrupted[len(corrupted)-1] ^= 1
	cr := bytes.NewReader(corrupted)
	chdr, _ := nextHeader(cr)
	if err := discardPage(cr, chdr); !errors.Is(err, ErrInvalidChecksum) {
		t.Fatalf("corrupted got %v, want ErrInvalidChecksum", err)
	}

	// Truncated rejected.
	tr := bytes.NewReader(buf.Bytes()[:recLen-1])
	thdr, _ := nextHeader(tr)
	if err := discardPage(tr, thdr); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated got %v, want ErrUnexpectedEOF", err)
	}
}

// zig: terminal/snapshot/page.zig: decode ignores empty hyperlink strings
func TestPageDecodeIgnoresEmptyHyperlinkStrings(t *testing.T) {
	h := PageHeader{Columns: 1, Rows: 1, HyperlinkCount: 1, StringCapacityBytes: 16}
	fixtures := [][]byte{
		[]byte("\x01\x01\x00\x00\x00\x00\x00\x00\x00"),
		[]byte("\x02\x00\x00\x00\x00\x03\x00\x00\x00uri"),
		[]byte("\x02\x02\x00\x00\x00id\x00\x00\x00\x00"),
		[]byte("\x01\x01\x00\x00\x00\x03\x00\x00\x00uri"),
	}

	gridCap := page.NewCapacity(1, 1)
	gridCap.HyperlinkBytes = 256
	gridCap.StringBytes = 16
	gridPage := page.New(gridCap)
	encodedLinkID, _ := gridPage.InsertHyperlink(page.Hyperlink{Implicit: 1, URI: "uri"})
	gr, gc := gridPage.RowAndCell(0, 0)
	*gc = page.NewCell('A')
	_ = gridPage.SetHyperlink(gr, 0, encodedLinkID)
	var gridBuf bytes.Buffer
	_ = encodeGrid(gridPage, &gridBuf)

	for i, fx := range fixtures {
		var buf bytes.Buffer
		_ = h.encode(&buf)
		_ = writeU16(&buf, encodedLinkID)
		buf.Write(fx)
		buf.Write(gridBuf.Bytes())

		decoded, err := decodePagePayload(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatalf("fixture %d: %v", i, err)
		}
		if decoded.Hyperlinks.Count() != 0 {
			t.Fatalf("fixture %d: hyperlink count = %d, want 0", i, decoded.Hyperlinks.Count())
		}
		dr0, dc := decoded.RowAndCell(0, 0)
		if dc.Codepoint() != 'A' || dc.Hyperlink() {
			t.Fatalf("fixture %d: cell mismatch", i)
		}
		if _, ok := decoded.LookupHyperlink(dr0, 0); ok {
			t.Fatalf("fixture %d: unexpected hyperlink entry", i)
		}
	}
}

// zig: terminal/snapshot/page.zig: round trip keeps every grapheme of a full page
func TestPageRoundTripKeepsEveryGraphemeOfAFullPage(t *testing.T) {
	suffix := slices.Repeat([]uint32{0x301}, page.GraphemeMaxLen)
	// Lengths that need 2, 3, 4, 5, 9 and 16 chunks of four codepoints.
	for _, n := range []int{5, 9, 13, 17, 33, 64} {
		p := page.New(page.Capacity{Cols: 64, Rows: 8, GraphemeBytes: 8192})
		last := p.Usage().GraphemeBytes.Capacity/16 - (n+3)/4
		length := func(i int) int {
			if i == last {
				return n
			}
			return 1
		}
		for i := range last + 1 {
			row, cell := p.RowAndCell(i%64, i/64)
			*cell = page.NewCell('a')
			if err := p.SetGraphemes(row, i%64, suffix[:length(i)]); err != nil {
				t.Fatal(err)
			}
		}
		if u := p.Usage().GraphemeBytes; u.Used != u.Capacity {
			t.Fatalf("the page is not full: %d of %d", u.Used, u.Capacity)
		}
		var buf bytes.Buffer
		if err := encodePagePayload(p, &buf); err != nil {
			t.Fatal(err)
		}
		q, err := decodePagePayload(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		for i := range last + 1 {
			if got := q.LookupGrapheme(q.Row(i/64), i%64); !slices.Equal(got, suffix[:length(i)]) {
				t.Fatalf("suffix %d: cell %d has %d codepoints", n, i, len(got))
			}
		}
	}
}

// zig: terminal/snapshot/page.zig: decode ignores a hyperlink URI larger than the string capacity
func TestPageDecodeIgnoresAHyperlinkURILargerThanTheStringCapacity(t *testing.T) {
	const strings = 2048
	h := PageHeader{Columns: 1, Rows: 1, HyperlinkCount: 1, HyperlinkCapacityBytes: 256, StringCapacityBytes: strings}
	var buf bytes.Buffer
	_ = h.encode(&buf)
	_ = writeU16(&buf, 1)
	_ = encodeHyperlink(page.Hyperlink{Implicit: 1, URI: string(bytes.Repeat([]byte{'a'}, strings+1))}, &buf)
	_ = writeByte(&buf, makeWireRowByte(false, false, 0, gridWidthEight))
	_ = writeU16(&buf, 1)
	_ = writeU64(&buf, makeWireCell(wireCellSpec{content: 'A', hyperlink: true, hyperlinkID: 1}))
	_ = writeU32(&buf, 0)

	p, err := decodePagePayload(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if n := p.Hyperlinks.Count(); n != 0 {
		t.Fatalf("%d links, want 0", n)
	}
	if _, c := p.RowAndCell(0, 0); c.Codepoint() != 'A' || c.Hyperlink() {
		t.Fatalf("cell %#x, link %v", c.Codepoint(), c.Hyperlink())
	}
}
