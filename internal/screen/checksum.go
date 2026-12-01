// Ported from Ghostty src/terminal/xt_checksum.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/report"
	"github.com/akazwz/vtcore/internal/sgr"
)

// Region is a scrolling region. All sides are from 0 and inside.
type Region struct{ Top, Bottom, Left, Right int }

// ChecksumSelection returns the rectangle of a request, limited to the screen.
// If origin is not nil, the request is relative to its top left. ok is false if
// the rectangle is empty.
func (s *Screen) ChecksumSelection(r report.ChecksumRequest, origin *Region) (_ Selection, ok bool) {
	rows, cols := s.Pages.Rows(), s.Pages.Cols()
	if rows == 0 || cols == 0 {
		return Selection{}, false
	}
	var o Region
	if origin != nil {
		o = *origin
	}
	limit := func(v uint16, def, margin, limit int) int {
		n := int(v)
		if n == 0 {
			n = def
		}
		return min(max(min(n+margin, 0xFFFF), 1), limit)
	}
	top := limit(r.Top, 1, o.Top, rows)
	left := limit(r.Left, 1, o.Left, cols)
	bottom := limit(r.Bottom, rows, o.Top, rows)
	right := limit(r.Right, cols, o.Left, cols)
	if top > bottom || left > right {
		return Selection{}, false
	}
	start, ok := s.Pages.Pin(point.Active.At(left-1, top-1))
	if !ok {
		return Selection{}, false
	}
	end, ok := s.Pages.Pin(point.Active.At(right-1, bottom-1))
	if !ok {
		return Selection{}, false
	}
	return NewSelection(start, end, true), true
}

// Checksum computes the checksum of a rectangle like xterm. There was no real
// VT420 to compare with. An empty rectangle, which is nil, has the checksum 0.
func (s *Screen) Checksum(sel *Selection, f report.ChecksumFlags) uint16 {
	if sel == nil {
		return 0
	}
	has := func(b report.ChecksumFlags) bool { return f&b != 0 }
	tl, br := sel.TopLeft(s), sel.BottomRight(s)

	var sum uint16

	// Spaces are only counted in the first cell.
	first := true

	for it := tl.RowIterator(pagelist.RightDown, br); ; {
		row, ok := it.Next()
		if !ok {
			break
		}
		// Pages can be narrower than the rectangle.
		cells := row.Cells()
		left := min(tl.X, len(cells))
		right := max(left, min(br.X+1, len(cells)))
		for x, cell := range cells[left:right] {
			ch, kind := checksumValue(cell, has(report.ChecksumFull))
			switch kind {
			case checksumSkip:
				continue
			case checksumUndrawn:
				if !has(report.ChecksumNoTrim | report.ChecksumUndrawn) {
					continue
				}
				ch = ' '
			}

			style := row.Style(cell).Flags
			if !has(report.ChecksumNoAttributes) {
				ch += checksumAttributes(cell, style)
			}

			if has(report.ChecksumNoTrim) {
				sum += ch

				// xterm adds combining marks only here.
				if !has(report.ChecksumFull) && cell.HasGrapheme() {
					row.X = left + x
					for _, cp := range row.Grapheme() {
						sum += uint16(cp)
					}
				}
			} else if first || ch != ' ' || checksumExtended(style) {
				sum += ch
			}
			first = has(report.ChecksumNoTrim)
		}
		if !has(report.ChecksumNoTrim) {
			first = false
		}
	}
	if has(report.ChecksumPositive) {
		return sum
	}
	return -sum
}

const (
	checksumSkip = iota
	checksumUndrawn
	checksumChar
)

func checksumValue(c page.Cell, full bool) (v uint16, kind int) {
	// xterm has a placeholder outside of 8 bits in the right half of a wide
	// character, which counts as ESC.
	if c.Wide() == page.SpacerTail {
		if full {
			return 0, checksumSkip
		}
		return 0x1B, checksumChar
	}
	if !c.HasText() {
		return 0, checksumUndrawn
	}
	cp := c.Codepoint()
	switch {
	case full:
		return uint16(cp), checksumChar

	// xterm uses the received byte, before it is translated by a character
	// set. Only the translated one is known here.
	case cp == 0x7F || cp == 0xFF:
		return 0, checksumChar
	case cp >= 0x20 && cp <= 0x7E, cp >= 0x80 && cp <= 0x9F, cp >= 0xA1 && cp <= 0xFE:
		return uint16(cp & 0x7F), checksumChar
	}
	return 0x1B, checksumChar
}

// checksumAttributes are the attributes of the VT100 that xterm adds.
func checksumAttributes(c page.Cell, f page.StyleFlags) (v uint16) {
	for _, a := range []struct {
		on bool
		v  uint16
	}{
		{c.Protected(), 0x04},
		{f&page.Invisible != 0, 0x08},
		{f.Underline() != sgr.UnderlineNone, 0x10},
		{f&page.Inverse != 0, 0x20},
		{f&page.Blink != 0, 0x40},
		{f&page.Bold != 0, 0x80},
	} {
		if a.on {
			v += a.v
		}
	}
	return v
}

// checksumExtended reports attributes that are not added, but that keep a space
// from being omitted.
func checksumExtended(f page.StyleFlags) bool {
	return f&(page.Faint|page.Italic|page.Strikethrough) != 0 ||
		f.Underline() == sgr.UnderlineDouble
}
