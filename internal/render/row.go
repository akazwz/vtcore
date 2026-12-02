// Ported from Ghostty src/terminal/render.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package render

import (
	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/page"
)

const scanGroupLen = 8

func groupRowsClean(rows []page.Row) bool {
	return !rows[0].Dirty() &&
		!rows[1].Dirty() &&
		!rows[2].Dirty() &&
		!rows[3].Dirty() &&
		!rows[4].Dirty() &&
		!rows[5].Dirty() &&
		!rows[6].Dirty() &&
		!rows[7].Dirty()
}

func (s *State) buildRow(pg *page.Page, pageRow *page.Row, vy int) {
	r := &s.RowData[vy]

	if len(r.RawCells) > 0 {
		r.HasSelection = false
		r.Selection = [2]int{}
		r.Highlights = r.Highlights[:0]
		r.graphemeBuf = r.graphemeBuf[:0]
		if r.Raw.Grapheme() {
			clear(r.Graphemes)
		}
		if r.Raw.KittyVirtualPlaceholder() && len(r.Placeholders) > 0 {
			s.kitty.stale = true
		}
		r.Placeholders = r.Placeholders[:0]
	}
	r.Dirty = true

	pageCells := pg.Cells(pageRow)[:s.Cols]

	r.Raw = *pageRow
	r.Raw.SetDirty(false)

	if len(r.RawCells) != s.Cols {
		r.appliedStyles = r.appliedStyles[:0]
		r.RawCells = make([]page.Cell, s.Cols)
		r.Styles = make([]page.Style, s.Cols)
		r.Graphemes = make([][]uint32, s.Cols)
	}

	copy(r.RawCells, pageCells)

	placeholderRow := pageRow.KittyVirtualPlaceholder()
	if !pageRow.ManagedMemory() && !placeholderRow {
		return
	}

	if placeholderRow {
		dec := placeholderDecoder{
			list:  &r.Placeholders,
			stale: &s.kitty.stale,
		}
		s.scanRow(true, true, pg, pageRow, pageCells, r, vy, &dec)
		dec.flush()
		return
	}

	if pageRow.Grapheme() {
		s.scanRow(false, true, pg, pageRow, pageCells, r, vy, nil)
		return
	}

	if page.SlowChecks {
		for _, c := range pageCells {
			assert(!c.HasGrapheme())
		}
	}
	s.scanRow(false, false, pg, pageRow, pageCells, r, vy, nil)
}

func cellSpecialKey(c page.Cell) uint32 {
	return uint32(c.StyleID())<<2 | uint32(c.ContentTag())
}

func cellStyleKey(c page.Cell) uint32 {
	return uint32(c.StyleID())
}

func (s *State) scanRow(
	placeholders bool,
	graphemes bool,
	pg *page.Page,
	pageRow *page.Row,
	pageCells []page.Cell,
	r *Row,
	vy int,
	dec *placeholderDecoder,
) {
	n := len(pageCells)
	useSpecial := graphemes || placeholders

	keyOf := cellStyleKey
	if useSpecial {
		keyOf = cellSpecialKey
	}

	x := 0
	for x < n {
		cell := pageCells[x]
		start := x
		pat := keyOf(cell)

		if !placeholders && pat == 0 {
			x++
			for x < n && keyOf(pageCells[x]) == 0 {
				x++
			}
			continue
		}

		x++
		for x < n && keyOf(pageCells[x]) == pat {
			x++
		}

		var styleVal page.Style
		if cell.HasStyling() {
			styleVal = *pg.Styles.Get(cell.StyleID())
			s.pendingStyles = append(s.pendingStyles, StyleRun{
				Y:     vy,
				Start: start,
				End:   x,
				Style: styleVal,
			})
		}

		isGrapheme := graphemes && cell.ContentTag() == page.ContentGrapheme
		if isGrapheme || placeholders {
			for cx := start; cx < x; cx++ {
				var cps []uint32
				if isGrapheme {
					src := pg.LookupGrapheme(pageRow, cx)
					if len(src) > 0 {
						off := len(r.graphemeBuf)
						r.graphemeBuf = append(r.graphemeBuf, src...)
						cps = r.graphemeBuf[off:len(r.graphemeBuf):len(r.graphemeBuf)]
					}
					r.Graphemes[cx] = cps
				}
				if placeholders && pageCells[cx].Codepoint() == graphics.Placeholder {
					dec.feed(cx, styleVal, cps)
				}
			}
		}
	}
}
