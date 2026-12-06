// Ported from Ghostty src/terminal/snapshot/grid.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"math/bits"
	"sync"

	"github.com/akazwz/vtcore/internal/page"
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

func scanRow(cells []page.Cell) (count int, wordOr uint64) {
	count = len(cells)
	for count > 0 && cells[count-1].IsZero() {
		count--
	}
	for i := range count {
		wordOr |= uint64(cells[i])
	}
	return count, wordOr
}

func encodeGrid(p *page.Page, w io.Writer) error {
	// Both escape to the writer: declared here, they are made once a page.
	var chunk [1024]byte
	var hdr [3]byte
	for y := range int(p.Size.Rows) {
		row := p.Row(y)
		cells := p.Cells(row)
		count, wordOr := scanRow(cells)

		if wordOr&gridWideMask != 0 {
			for x := range count {
				switch cells[x].Wide() {
				case page.Narrow:
				case page.WideChar:
					if x+1 == len(cells) || cells[x+1].Wide() != page.SpacerTail {
						return ErrInvalidWideCell
					}
				case page.SpacerTail:
					if x == 0 || cells[x-1].Wide() != page.WideChar {
						return ErrInvalidWideCell
					}
				case page.SpacerHead:
					if x+1 != len(cells) || !row.Wrap() {
						return ErrInvalidWideCell
					}
				}
			}
		}

		width := selectEncodedWidth(wordOr)
		hdr[0] = encodeRowFlags(row, width)
		binary.LittleEndian.PutUint16(hdr[1:3], uint16(count))
		if err := writeAll(w, hdr[:]); err != nil {
			return err
		}
		if count == 0 {
			continue
		}

		switch width {
		case gridWidthOne:
			for i := 0; i < count; {
				n := min(count-i, len(chunk))
				for j := range n {
					chunk[j] = byte(uint64(cells[i+j]) >> gridContentShift)
				}
				if err := writeAll(w, chunk[:n]); err != nil {
					return err
				}
				i += n
			}
		case gridWidthTwo:
			const maxPerChunk = len(chunk) / 2
			for i := 0; i < count; {
				n := min(count-i, maxPerChunk)
				for j := range n {
					binary.LittleEndian.PutUint16(chunk[j*2:j*2+2], uint16(uint64(cells[i+j])>>gridContentShift))
				}
				if err := writeAll(w, chunk[:n*2]); err != nil {
					return err
				}
				i += n
			}
		case gridWidthFour:
			const maxPerChunk = len(chunk) / 4
			for i := 0; i < count; {
				n := min(count-i, maxPerChunk)
				for j := range n {
					binary.LittleEndian.PutUint32(chunk[j*4:j*4+4], uint32(cells[i+j]))
				}
				if err := writeAll(w, chunk[:n*4]); err != nil {
					return err
				}
				i += n
			}
		case gridWidthEight:
			const maxPerChunk = len(chunk) / 8
			for i := 0; i < count; {
				n := min(count-i, maxPerChunk)
				for j := range n {
					x := i + j
					c := cells[x]
					var linkID page.HyperlinkID
					if c.Hyperlink() {
						id, ok := p.LookupHyperlink(row, x)
						if !ok {
							panic("snapshot: hyperlink cell missing entry")
						}
						linkID = id
					}
					binary.LittleEndian.PutUint64(chunk[j*8:j*8+8], cellWireBits(c, linkID))
				}
				if err := writeAll(w, chunk[:n*8]); err != nil {
					return err
				}
				i += n
			}
		}
	}

	if err := encodeGraphemes(p, w); err != nil {
		return err
	}
	p.AssertIntegrity()
	return nil
}

func encodeGraphemes(p *page.Page, w io.Writer) error {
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
				if err := writeAll(w, buf[:used]); err != nil {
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
		if err := writeAll(w, buf[:used]); err != nil {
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
	// Both escape to the reader: declared here, they are made once a page.
	var chunk [1024]byte
	var hdr [3]byte
	for y := range int(p.Size.Rows) {
		if err := readFull(r, hdr[:]); err != nil {
			return err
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

		cells := p.Cells(row)
		if count > len(cells) {
			return ErrInvalidRowCellCount
		}
		if count == 0 {
			continue
		}

		width := gridEncodedWidth((flags >> 4) & 3)
		switch width {
		case gridWidthOne:
			for i := 0; i < count; {
				n := min(count-i, len(chunk))
				if err := readFull(r, chunk[:n]); err != nil {
					return err
				}
				for j := range n {
					cells[i+j] = page.Cell(uint64(chunk[j]) << gridContentShift)
				}
				i += n
			}
		case gridWidthTwo:
			const maxPerChunk = len(chunk) / 2
			for i := 0; i < count; {
				n := min(count-i, maxPerChunk)
				if err := readFull(r, chunk[:n*2]); err != nil {
					return err
				}
				for j := range n {
					cp := uint32(binary.LittleEndian.Uint16(chunk[j*2 : j*2+2]))
					if !validScalar(cp) {
						cp = 0xFFFD
					}
					cells[i+j] = page.Cell(uint64(cp) << gridContentShift)
				}
				i += n
			}
		case gridWidthFour:
			const maxPerChunk = len(chunk) / 4
			for i := 0; i < count; {
				n := min(count-i, maxPerChunk)
				if err := readFull(r, chunk[:n*4]); err != nil {
					return err
				}
				for j := range n {
					bitsWire := uint64(binary.LittleEndian.Uint32(chunk[j*4 : j*4+4]))
					applyCell(p, row, cells, i+j, bitsWire, styleRemap, hyperlinkRemap)
				}
				i += n
			}
		case gridWidthEight:
			const maxPerChunk = len(chunk) / 8
			var rowOr uint64
			for i := 0; i < count; {
				n := min(count-i, maxPerChunk)
				if err := readFull(r, chunk[:n*8]); err != nil {
					return err
				}
				for j := range n {
					bitsWire := binary.LittleEndian.Uint64(chunk[j*8 : j*8+8])
					rowOr |= bitsWire
					applyCell(p, row, cells, i+j, bitsWire, styleRemap, hyperlinkRemap)
				}
				i += n
			}
			if rowOr&gridWideMask != 0 {
				for x := range count {
					normalizeWide(row, cells, x)
				}
			}
			if count < len(cells) && cells[count-1].Wide() == page.WideChar {
				cells[count-1].SetWide(page.Narrow)
			}
		}
	}

	return decodeGraphemes(p, r)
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
	for range entries {
		if err := readFull(r, hdr[:]); err != nil {
			return err
		}
		y := int(binary.LittleEndian.Uint16(hdr[0:2]))
		x := int(binary.LittleEndian.Uint16(hdr[2:4]))
		cpCount := int(binary.LittleEndian.Uint16(hdr[4:6]))

		var row *page.Row
		var cell *page.Cell
		if y < int(p.Size.Rows) && x < int(p.Size.Cols) {
			candRow := p.Row(y)
			candCell := p.Cell(candRow, x)
			if candCell.ContentTag() == page.ContentCodepoint && candCell.Codepoint() != 0 {
				row = candRow
				cell = candCell
			}
		}

		if row == nil {
			if err := discardAll(r, int64(cpCount)*4); err != nil {
				return err
			}
			continue
		}

		accept := true
		for range cpCount {
			cp, err := readU32(r)
			if err != nil {
				return err
			}
			if !accept || cp == 0 || !validScalar(cp) {
				continue
			}
			if err := p.AppendGrapheme(row, x, cp); err != nil {
				if cell.HasGrapheme() {
					p.ClearGrapheme(row, x)
					p.UpdateRowGraphemeFlag(row)
				}
				accept = false
			}
		}
	}
	return nil
}
