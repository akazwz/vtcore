// Ported from Ghostty src/terminal/snapshot/grid.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"math/bits"
	"slices"
	"sync"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/vec"
)

var (
	// ErrInvalidWideCell means a page's wide and spacer cells do not form a valid row.
	ErrInvalidWideCell = errors.New("snapshot: invalid wide cell")

	// ErrTooManyGraphemes means a cell's grapheme suffix exceeds the u16 entry count limit.
	ErrTooManyGraphemes = errors.New("snapshot: too many graphemes")

	// ErrInvalidRowCellCount means an encoded row declares more cells than the grid has columns.
	ErrInvalidRowCellCount = errors.New("snapshot: invalid row cell count")
)

const (
	gridKindMask      uint64 = 3
	gridContentShift         = 2
	gridContentMask   uint64 = (1<<24 - 1) << gridContentShift
	gridStyleShift           = 26
	gridStyleMask     uint64 = math.MaxUint16 << gridStyleShift
	gridWideShift            = 42
	gridWideMask      uint64 = 3 << gridWideShift
	gridHyperlinkBit  uint64 = 1 << 45
	gridSemanticShift        = 46
	gridSemanticMask  uint64 = 3 << gridSemanticShift
	gridLinkIDShift          = 48
	gridLinkIDMask    uint64 = math.MaxUint16 << gridLinkIDShift
)

type gridEncodedWidth uint8

const (
	gridWidthOne   gridEncodedWidth = 0
	gridWidthTwo   gridEncodedWidth = 1
	gridWidthFour  gridEncodedWidth = 2
	gridWidthEight gridEncodedWidth = 3
)

func (w gridEncodedWidth) size() int { return 1 << w }

const (
	gridWidthOneMask  uint64 = uint64(0xFF) << gridContentShift
	gridWidthTwoMask  uint64 = uint64(0xFFFF) << gridContentShift
	gridWidthFourMask uint64 = math.MaxUint32
)

func selectEncodedWidth(word uint64) gridEncodedWidth {
	switch {
	case word&^gridWidthOneMask == 0:
		return gridWidthOne
	case word&^gridWidthTwoMask == 0:
		return gridWidthTwo
	case word&^gridWidthFourMask == 0:
		return gridWidthFour
	default:
		return gridWidthEight
	}
}

func validScalar(cp uint32) bool {
	return cp <= 0x10FFFF && (cp < 0xD800 || cp > 0xDFFF)
}

func encodeRowFlags(row *page.Row, width gridEncodedWidth) byte {
	var b byte
	if row.Wrap() {
		b |= 1 << 0
	}
	if row.WrapContinuation() {
		b |= 1 << 1
	}
	b |= byte(row.SemanticPrompt()&3) << 2
	b |= byte(width&3) << 4
	return b
}

func cellWireBits(c page.Cell, linkID page.HyperlinkID) uint64 {
	word := uint64(c) &^ (gridHyperlinkBit | gridLinkIDMask)
	if linkID != 0 {
		word |= gridHyperlinkBit | uint64(linkID)<<gridLinkIDShift
	}
	return word
}

// scanRow returns the number of cells up to the last that is not zero, and the
// bits of all of them.
func scanRow(cells []page.Cell) (count int, wordOr uint64) {
	count, or := page.Used(cells)
	return count, uint64(or)
}

func encodeGrid(p *page.Page, w *bytes.Buffer) error {
	// Rows are appended to the free memory of the payload. When it runs out,
	// what is there is committed with Write, a copy onto itself, and the
	// payload grows as for a Write of the row.
	b := w.AvailableBuffer()
	for y := range int(p.Size.Rows) {
		row := p.Row(y)
		cells := p.Cells(row)
		count, wordOr := scanRow(cells)
		if wordOr&gridWideMask != 0 {
			if err := checkWide(row, cells, count); err != nil {
				return err
			}
		}
		width := selectEncodedWidth(wordOr)
		if n := 3 + count*width.size(); cap(b)-len(b) < n {
			w.Write(b)
			w.Grow(n)
			b = w.AvailableBuffer()
		}
		b = appendRow(b, p, row, cells[:count], width, wordOr&(gridHyperlinkBit|gridLinkIDMask) != 0)
	}
	w.Write(b)

	if err := encodeGraphemes(p, w); err != nil {
		return err
	}
	p.AssertIntegrity()
	return nil
}

// checkWide checks that the wide characters of the first count cells have
// their spacers. The cells after those are zero.
//
// It does not branch for each cell: in text with wide and narrow characters
// these branches are not predictable.
func checkWide(row *page.Row, cells []page.Cell, count int) error {
	if count == 0 {
		return nil
	}
	c := cells[:count]
	// The first cell can not be a spacer, and the last not a wide character.
	_, bad, _ := wideBits(c[0])
	last, _, head := wideBits(c[count-1])
	bad |= last
	// Every other cell is wide exactly if the next one is a spacer. Eight at a
	// time, so that not every cell waits for the one before.
	for len(c) >= 9 {
		g := (*[9]page.Cell)(c)
		w0, _, h0 := wideBits(g[0])
		w1, t1, h1 := wideBits(g[1])
		w2, t2, h2 := wideBits(g[2])
		w3, t3, h3 := wideBits(g[3])
		w4, t4, h4 := wideBits(g[4])
		w5, t5, h5 := wideBits(g[5])
		w6, t6, h6 := wideBits(g[6])
		w7, t7, h7 := wideBits(g[7])
		_, t8, _ := wideBits(g[8])
		bad |= (((w0 ^ t1) | (w1 ^ t2)) | ((w2 ^ t3) | (w3 ^ t4))) | (((w4 ^ t5) | (w5 ^ t6)) | ((w6 ^ t7) | (w7 ^ t8)))
		head |= ((h0 | h1) | (h2 | h3)) | ((h4 | h5) | (h6 | h7))
		c = c[8:]
	}
	for x := 1; x < len(c); x++ {
		w, _, h := wideBits(c[x-1])
		_, t, _ := wideBits(c[x])
		bad |= w ^ t
		head |= h
	}
	if bad>>gridWideShift&1 != 0 {
		return ErrInvalidWideCell
	}
	if head>>gridWideShift&1 != 0 {
		// Only the last cell of a wrapped row can be one.
		if count != len(cells) || !row.Wrap() {
			return ErrInvalidWideCell
		}
		for _, c := range cells[:count-1] {
			if c.Wide() == page.SpacerHead {
				return ErrInvalidWideCell
			}
		}
	}
	return nil
}

// wideBits returns whether a cell is a wide character, the spacer after one, or
// a spacer head, each in the bit gridWideShift. The other bits have no meaning.
func wideBits(c page.Cell) (wide, tail, head uint64) {
	lo, hi := uint64(c), uint64(c)>>1
	return lo &^ hi, hi &^ lo, lo & hi
}

// appendRow appends a row: its header, and its cells up to the last that is not
// zero, in a width that holds them all. links is whether a cell has a link.
func appendRow(b []byte, p *page.Page, row *page.Row, cells []page.Cell, width gridEncodedWidth, links bool) []byte {
	b = append(b, encodeRowFlags(row, width))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(cells)))
	if len(cells) == 0 {
		return b
	}

	start := len(b)
	n := len(cells) * width.size()
	b = slices.Grow(b, n)[:start+n]
	dst := b[start:]
	// The cells of a word are put together and stored at once: eight of one
	// byte, four of two, two of four.
	switch width {
	case gridWidthOne:
		c := cells
		for len(c) >= 8 && len(dst) >= 8 {
			var v uint64
			for k := range 8 {
				v |= uint64(byte(uint64(c[k])>>gridContentShift)) << (8 * k)
			}
			binary.LittleEndian.PutUint64(dst, v)
			c, dst = c[8:], dst[8:]
		}
		for i, x := range c {
			dst[i] = byte(uint64(x) >> gridContentShift)
		}
	case gridWidthTwo:
		c := cells
		for len(c) >= 4 && len(dst) >= 8 {
			v := uint64(uint16(uint64(c[0])>>gridContentShift)) |
				uint64(uint16(uint64(c[1])>>gridContentShift))<<16 |
				uint64(uint16(uint64(c[2])>>gridContentShift))<<32 |
				uint64(uint16(uint64(c[3])>>gridContentShift))<<48
			binary.LittleEndian.PutUint64(dst, v)
			c, dst = c[4:], dst[8:]
		}
		for _, x := range c {
			binary.LittleEndian.PutUint16(dst, uint16(uint64(x)>>gridContentShift))
			dst = dst[2:]
		}
	case gridWidthFour:
		if vec.FastLow32 && len(cells) >= vec.MinLen {
			vec.Low32(dst, page.Words(cells))
			break
		}
		c := cells
		for len(c) >= 4 && len(dst) >= 16 {
			binary.LittleEndian.PutUint64(dst, uint64(uint32(c[0]))|uint64(c[1])<<32)
			binary.LittleEndian.PutUint64(dst[8:], uint64(uint32(c[2]))|uint64(c[3])<<32)
			c, dst = c[4:], dst[16:]
		}
		for _, x := range c {
			binary.LittleEndian.PutUint32(dst, uint32(x))
			dst = dst[4:]
		}
	case gridWidthEight:
		if !links {
			// The cells are encoded as they are.
			page.PutCells(dst, cells)
			break
		}
		for x, c := range cells {
			var linkID page.HyperlinkID
			if c.Hyperlink() {
				id, ok := p.LookupHyperlink(row, x)
				if !ok {
					panic("snapshot: hyperlink cell missing entry")
				}
				linkID = id
			}
			binary.LittleEndian.PutUint64(dst, cellWireBits(c, linkID))
			dst = dst[8:]
		}
	}
	return b
}

func encodeGraphemes(p *page.Page, w *bytes.Buffer) error {
	entries := p.GraphemeCount()
	if err := writeU32(w, uint32(entries)); err != nil {
		return err
	}
	if entries == 0 {
		return nil
	}

	var buf [4096]byte
	used := 0
	emitted := 0
	for y := range int(p.Size.Rows) {
		row := p.Row(y)
		if !row.Grapheme() {
			continue
		}
		cells := p.Cells(row)
		for x := range cells {
			if !cells[x].HasGrapheme() {
				continue
			}
			cps := p.LookupGrapheme(row, x)
			if len(cps) > math.MaxUint16 {
				return ErrTooManyGraphemes
			}
			emitted++

			needed := 6 + len(cps)*4
			if len(buf)-used < needed {
				if err := writeBytes(w, buf[:used]); err != nil {
					return err
				}
				used = 0
			}
			if needed > len(buf) {
				if err := writeU16(w, uint16(y)); err != nil {
					return err
				}
				if err := writeU16(w, uint16(x)); err != nil {
					return err
				}
				if err := writeU16(w, uint16(len(cps))); err != nil {
					return err
				}
				for _, cp := range cps {
					if err := writeU32(w, cp); err != nil {
						return err
					}
				}
				continue
			}

			binary.LittleEndian.PutUint16(buf[used:used+2], uint16(y))
			binary.LittleEndian.PutUint16(buf[used+2:used+4], uint16(x))
			binary.LittleEndian.PutUint16(buf[used+4:used+6], uint16(len(cps)))
			used += 6
			for _, cp := range cps {
				binary.LittleEndian.PutUint32(buf[used:used+4], cp)
				used += 4
			}
		}
	}
	if used > 0 {
		if err := writeBytes(w, buf[:used]); err != nil {
			return err
		}
	}
	if emitted != entries {
		panic("snapshot: grapheme count mismatch")
	}
	return nil
}

// idRemap maps wire table IDs (u16) to destination page IDs (u16).
// Zero value is an empty remap with no allocations.
type idRemap struct {
	entries []uint16
	seen    []uint64
}

func newIDRemap() idRemap {
	return idRemap{
		entries: make([]uint16, math.MaxUint16+1),
		seen:    make([]uint64, (math.MaxUint16+1)/64),
	}
}

// remapPool keeps remaps for the pages of a snapshot. A remap is 136 KiB,
// more than the cells of most pages.
var remapPool = sync.Pool{New: func() any {
	m := newIDRemap()
	return &m
}}

// takeIDRemap returns an empty remap, to give back with release.
func takeIDRemap() *idRemap { return remapPool.Get().(*idRemap) }

// release empties the remap and keeps it for another page.
func (m *idRemap) release() {
	for i, word := range m.seen {
		for word != 0 {
			m.entries[i*64+bits.TrailingZeros64(word)] = 0
			word &= word - 1
		}
		m.seen[i] = 0
	}
	remapPool.Put(m)
}

func (m *idRemap) put(encoded, native uint16) {
	m.entries[encoded] = native
	m.seen[encoded/64] |= uint64(1) << (encoded % 64)
}

func (m *idRemap) contains(encoded uint16) bool {
	if len(m.seen) == 0 {
		return false
	}
	return m.seen[encoded/64]&(uint64(1)<<(encoded%64)) != 0
}

func (m *idRemap) get(encoded uint16) uint16 {
	if len(m.entries) == 0 {
		return 0
	}
	return m.entries[encoded]
}

func (m *idRemap) forEachSeen(fn func(encoded, native uint16)) {
	for wordIdx, word := range m.seen {
		for word != 0 {
			tz := bits.TrailingZeros64(word)
			encoded := uint16(wordIdx*64 + tz)
			fn(encoded, m.entries[encoded])
			word &= word - 1
		}
	}
}

func decodeGrid(p *page.Page, r io.Reader, styleRemap, hyperlinkRemap *idRemap) error {
	_, err := decodeGridPrompt(p, r, styleRemap, hyperlinkRemap)
	return err
}

// gridReader hands out the bytes of rows: from memory without a copy if the
// payload is there, otherwise read into a buffer.
type gridReader struct {
	mem *memReader
	r   io.Reader
	buf []byte
}

func (g *gridReader) next(n int) ([]byte, error) {
	if g.mem != nil {
		return g.mem.next(n)
	}
	if cap(g.buf) < n {
		g.buf = make([]byte, max(n, 1024))
	}
	b := g.buf[:n]
	return b, readFull(g.r, b)
}

// decodeGridPrompt decodes the rows, and reports whether one of them is a
// prompt or has prompt content (see pageHasSemanticPrompt), which it finds
// while decoding.
func decodeGridPrompt(p *page.Page, r io.Reader, styleRemap, hyperlinkRemap *idRemap) (hasPrompt bool, _ error) {
	g := gridReader{r: r}
	if m, ok := r.(*memReader); ok {
		g.mem = m
	}
	for y := range int(p.Size.Rows) {
		hdr, err := g.next(3)
		if err != nil {
			return false, err
		}
		flags := hdr[0]
		count := int(binary.LittleEndian.Uint16(hdr[1:3]))

		if flags == 0 && count == 0 {
			continue
		}

		row := p.Row(y)
		row.SetWrap(flags&(1<<0) != 0)
		row.SetWrapContinuation(flags&(1<<1) != 0)
		sp := (flags >> 2) & 3
		if sp <= uint8(page.PromptContinuation) {
			row.SetSemanticPrompt(page.SemanticPrompt(sp))
		} else {
			row.SetSemanticPrompt(page.PromptNone)
		}
		if row.SemanticPrompt() != page.PromptNone {
			hasPrompt = true
		}

		cells := p.Cells(row)
		if count > len(cells) {
			return false, ErrInvalidRowCellCount
		}
		if count == 0 {
			continue
		}

		width := gridEncodedWidth((flags >> 4) & 3)
		b, err := g.next(count * width.size())
		if err != nil {
			return false, err
		}
		switch width {
		case gridWidthOne:
			b = b[:count]
			for j, c := range b {
				cells[j] = page.Cell(uint64(c) << gridContentShift)
			}
		case gridWidthTwo:
			for j := range cells[:count] {
				cp := uint32(binary.LittleEndian.Uint16(b))
				b = b[2:]
				if !validScalar(cp) {
					cp = 0xFFFD
				}
				cells[j] = page.Cell(uint64(cp) << gridContentShift)
			}
		case gridWidthFour:
			decodeRowFour(p, row, cells[:count], b, styleRemap)
		case gridWidthEight:
			rowOr := decodeRowEight(p, row, cells[:count], b, styleRemap, hyperlinkRemap)
			if rowOr&gridWideMask != 0 && checkWide(row, cells, count) != nil {
				// Rare: in a valid row this changes nothing.
				for x := range count {
					normalizeWide(row, cells, x)
				}
			}
			if count < len(cells) && cells[count-1].Wide() == page.WideChar {
				cells[count-1].SetWide(page.Narrow)
			}
			// Only these cells have the bits of semantic content.
			if !hasPrompt && rowOr&gridSemanticMask != 0 {
				for _, c := range cells[:count] {
					if c.SemanticContent() == page.SemanticPromptContent {
						hasPrompt = true
						break
					}
				}
			}
		}
	}

	return hasPrompt, decodeGraphemes(p, r)
}

// decodeRowFour decodes cells of four bytes, which is what applyCell does for
// them: they only have a tag, content, and a style below 64. Adjacent cells
// mostly have the same style, so its ID is mapped once for a run of them, and
// their references are taken at once. Groups of eight cells that only need
// their style mapped are decoded together.
func decodeRowFour(p *page.Page, row *page.Row, cells []page.Cell, b []byte, styleRemap *idRemap) {
	r := styleRun{p: p, remap: styleRemap}
	j := 0
	for ; j+8 <= len(cells) && len(b) >= 32; j += 8 {
		x0 := binary.LittleEndian.Uint64(b[0:])
		x1 := binary.LittleEndian.Uint64(b[8:])
		x2 := binary.LittleEndian.Uint64(b[16:])
		x3 := binary.LittleEndian.Uint64(b[24:])
		e := uint16(uint32(x0) >> gridStyleShift)
		style := uint64(e)<<gridStyleShift | uint64(e)<<(32+gridStyleShift)
		if (x0|x1|x2|x3)&groupSlowBits != 0 ||
			((x0^style)|(x1^style)|(x2^style)|(x3^style))&groupStyleBits != 0 {
			// Not a group: one by one.
			for k := range 8 {
				cells[j+k] = r.cell(row, binary.LittleEndian.Uint32(b[4*k:]))
			}
			b = b[32:]
			continue
		}
		b = b[32:]
		if e != r.encoded {
			r.set(e)
		}
		const content = 1<<gridStyleShift - 1
		c := cells[j : j+8 : j+8]
		c[0] = page.Cell(x0&content | r.bits)
		c[1] = page.Cell(x0>>32&content | r.bits)
		c[2] = page.Cell(x1&content | r.bits)
		c[3] = page.Cell(x1>>32&content | r.bits)
		c[4] = page.Cell(x2&content | r.bits)
		c[5] = page.Cell(x2>>32&content | r.bits)
		c[6] = page.Cell(x3&content | r.bits)
		c[7] = page.Cell(x3>>32&content | r.bits)
		if r.native != 0 {
			r.uses += 8
		}
	}
	// The cells after the groups: those of the run, as in a group, without
	// a call.
	for ; j < len(cells) && len(b) >= 4; j++ {
		w := binary.LittleEndian.Uint32(b)
		b = b[4:]
		if w&(groupSlowBits&0xFFFFFFFF) == 0 && uint16(w>>gridStyleShift) == r.encoded {
			cells[j] = page.Cell(uint64(w)&(1<<gridStyleShift-1) | r.bits)
			if r.native != 0 {
				r.uses++
			}
			continue
		}
		cells[j] = r.cell(row, w)
	}
	r.flush()
	if r.styled {
		row.SetStyled(true)
	}
}

// decodeRowEight decodes cells of eight bytes, which is what applyCell does for
// them, and returns the OR of their bits. Cells with a codepoint below 0x8000
// and no link, which are most, are put together directly, and the references
// of a run of a style are taken at once.
func decodeRowEight(p *page.Page, row *page.Row, cells []page.Cell, b []byte, styleRemap, hyperlinkRemap *idRemap) (rowOr uint64) {
	const slow = gridKindMask | gridContentMask&^(0x7FFF<<gridContentShift) | gridHyperlinkBit | gridLinkIDMask
	r := styleRun{p: p, remap: styleRemap}
	for j := 0; j < len(cells) && len(b) >= 8; j++ {
		w := binary.LittleEndian.Uint64(b)
		b = b[8:]
		rowOr |= w
		if w&slow == 0 && w&gridSemanticMask != gridSemanticMask {
			if e := uint16(w >> gridStyleShift); e != r.encoded {
				r.set(e)
			}
			cells[j] = page.Cell(w&^gridStyleMask | r.bits)
			if r.native != 0 {
				r.uses++
			}
			continue
		}
		applyCell(p, row, cells, j, w, styleRemap, hyperlinkRemap)
	}
	r.flush()
	if r.styled {
		row.SetStyled(true)
	}
	return rowOr
}

// In two cells of four bytes in a word, the bits of a tag and of a codepoint
// from 0x8000 (which may be invalid or a placeholder), and of the style.
const (
	groupSlowBits  = 0x03FE0003_03FE0003
	groupStyleBits = 0xFC000000_FC000000
)

// styleRun maps the style of a run of cells, and counts their references.
type styleRun struct {
	p     *page.Page
	remap *idRemap

	encoded uint16 // the style of the run
	native  uint16 // what it is mapped to
	bits    uint64 // native in the bits of a cell
	uses    uint16 // references of the run not taken yet
	styled  bool   // whether a cell has a style
}

// set starts a run of another style.
func (r *styleRun) set(e uint16) {
	r.flush()
	r.encoded = e
	r.native = 0
	if e != 0 {
		r.native = r.remap.get(e)
	}
	r.bits = uint64(r.native) << gridStyleShift
	if r.native != 0 {
		r.styled = true
	}
}

// flush takes the references of the run.
func (r *styleRun) flush() {
	if r.uses > 0 {
		r.p.Styles.UseMultiple(r.native, r.uses)
		r.uses = 0
	}
}

// cell decodes a cell of four bytes, as applyCell.
func (r *styleRun) cell(row *page.Row, w uint32) page.Cell {
	const tagMask = uint32(gridKindMask)
	const contentMask = uint32(gridContentMask)
	if w == 0 {
		return 0
	}
	switch page.ContentTag(w & tagMask) {
	case page.ContentCodepoint, page.ContentGrapheme:
		w &^= tagMask
		cp := (w & contentMask) >> gridContentShift
		if !validScalar(cp) {
			cp = 0xFFFD
			w = w&^contentMask | cp<<gridContentShift
		}
		if cp == page.KittyPlaceholder {
			row.SetKittyVirtualPlaceholder(true)
		}
	case page.ContentBgPalette:
		w &^= contentMask &^ (0xFF << gridContentShift)
	case page.ContentBgRGB:
	}

	e := uint16(w >> gridStyleShift)
	if e == 0 {
		return page.Cell(w)
	}
	if e != r.encoded {
		r.set(e)
	}
	if r.native != 0 {
		r.uses++
	}
	return page.Cell(uint64(w)&^gridStyleMask | r.bits)
}

func applyCell(
	p *page.Page,
	row *page.Row,
	cells []page.Cell,
	x int,
	bitsWire uint64,
	styleRemap *idRemap,
	hyperlinkRemap *idRemap,
) {
	if bitsWire == 0 {
		cells[x] = 0
		return
	}

	linkEncoded := uint16(bitsWire >> gridLinkIDShift)
	word := bitsWire &^ (gridHyperlinkBit | gridLinkIDMask)

	switch page.ContentTag(word & gridKindMask) {
	case page.ContentCodepoint, page.ContentGrapheme:
		word &^= gridKindMask
		cp := uint32((word & gridContentMask) >> gridContentShift)
		if !validScalar(cp) {
			cp = 0xFFFD
		}
		word = (word &^ gridContentMask) | (uint64(cp) << gridContentShift)
		if cp == page.KittyPlaceholder {
			row.SetKittyVirtualPlaceholder(true)
		}
	case page.ContentBgPalette:
		idx := uint8((word & gridContentMask) >> gridContentShift)
		word = (word &^ gridContentMask) | (uint64(idx) << gridContentShift)
	case page.ContentBgRGB:
	}

	if (word&gridSemanticMask)>>gridSemanticShift == 3 {
		word &^= gridSemanticMask
	}

	if styleEncoded := uint16(word >> gridStyleShift); styleEncoded != 0 {
		styleNative := styleRemap.get(styleEncoded)
		word = (word &^ gridStyleMask) | (uint64(styleNative) << gridStyleShift)
		if styleNative != 0 {
			p.Styles.Use(styleNative)
			row.SetStyled(true)
		}
	}

	cells[x] = page.Cell(word)

	if linkEncoded != 0 {
		linkNative := hyperlinkRemap.get(linkEncoded)
		if linkNative != 0 {
			p.Hyperlinks.Use(linkNative)
			if err := p.SetHyperlink(row, x, linkNative); err != nil {
				p.Hyperlinks.Release(linkNative)
			}
		}
	}
}

func normalizeWide(row *page.Row, cells []page.Cell, x int) {
	if x > 0 && cells[x-1].Wide() == page.WideChar && cells[x].Wide() != page.SpacerTail {
		cells[x-1].SetWide(page.Narrow)
	}
	switch cells[x].Wide() {
	case page.Narrow:
	case page.WideChar:
		if x+1 == len(cells) {
			cells[x].SetWide(page.Narrow)
		}
	case page.SpacerTail:
		if x == 0 || cells[x-1].Wide() != page.WideChar {
			cells[x].SetWide(page.Narrow)
		}
	case page.SpacerHead:
		if x+1 != len(cells) || !row.Wrap() {
			cells[x].SetWide(page.Narrow)
		}
	}
}

func decodeGraphemes(p *page.Page, r io.Reader) error {
	entries, err := readU32(r)
	if err != nil {
		return err
	}
	var hdr [6]byte
	var cps [page.GraphemeMaxLen]uint32
	for range entries {
		if err := readSmall(r, hdr[:]); err != nil {
			return err
		}
		y := int(binary.LittleEndian.Uint16(hdr[0:2]))
		x := int(binary.LittleEndian.Uint16(hdr[2:4]))
		cpCount := int(binary.LittleEndian.Uint16(hdr[4:6]))

		var row *page.Row
		if y < int(p.Size.Rows) && x < int(p.Size.Cols) {
			candRow := p.Row(y)
			candCell := p.Cell(candRow, x)
			if candCell.ContentTag() == page.ContentCodepoint && candCell.Codepoint() != 0 {
				row = candRow
			}
		}

		if row == nil {
			if err := discardAll(r, int64(cpCount)*4); err != nil {
				return err
			}
			continue
		}

		// Attach all codepoints at once. Appending them one at a time needs
		// more room than the result: a cluster that outgrows its chunks is
		// copied while it still has the old ones, and the page has room for
		// the results only.
		n := 0
		for range cpCount {
			cp, err := readU32(r)
			if err != nil {
				return err
			}
			if cp != 0 && validScalar(cp) && n < len(cps) {
				cps[n] = cp
				n++
			}
		}
		if n > 0 {
			// If there is no room the cell keeps its first codepoint.
			_ = p.SetGraphemes(row, x, cps[:n])
		}
	}
	return nil
}
