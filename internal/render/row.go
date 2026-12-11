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
	// One test of the OR of the rows.
	r := rows[:8:8]
	return !(r[0] | r[1] | r[2] | r[3] | r[4] | r[5] | r[6] | r[7]).Dirty()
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

	// Runs are of cells with the same style, and with graphemes or
	// placeholders also the same kind of content: the same bits under key. It
	// is a mask, not a function, so that the loops below have no call a cell.
	key := page.StyleMask
	if useSpecial {
		key |= page.TagMask
	}

	x := 0
	for x < n {
		cell := pageCells[x]
		start := x
		pat := cell & key

		if !placeholders && pat == 0 {
			x++
			for x < n && pageCells[x]&key == 0 {
				x++
			}
			continue
		}

		x++
		for x < n && pageCells[x]&key == pat {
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
