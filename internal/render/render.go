// Ported from Ghostty src/terminal/render.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package render maintains a stateful, renderer-independent snapshot of the
// visible terminal viewport (plus optional overscan rows), optimizing repeated
// updates to only rebuild dirty rows and style runs.
package render

import (
	"slices"
	"unicode/utf8"

	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/terminal"
)

func assert(ok bool) {
	if !ok {
		panic("render: assertion failed")
	}
}

// Dirty reports how much of a [State] changed since it was last cleaned.
type Dirty uint8

const (
	// DirtyFalse means nothing changed since the last Clean.
	DirtyFalse Dirty = iota
	// DirtyPartial means some rows changed, but global state did not.
	DirtyPartial
	// DirtyFull means global state or dimensions changed; redraw all rows.
	DirtyFull
)

// Colors is the resolved color state of the terminal. Background and Foreground
// already account for reverse-video mode.
type Colors struct {
	Background color.RGB
	Foreground color.RGB
	Cursor     *color.RGB
	Palette    color.Palette
}

// CursorViewport is the position of the cursor inside the viewport.
type CursorViewport struct {
	X, Y     int
	WideTail bool
}

// Cursor is the cursor state captured by an update.
type Cursor struct {
	Active        point.Coordinate
	Viewport      *CursorViewport
	Cell          page.Cell
	Style         page.Style
	VisualStyle   screen.CursorStyle
	PasswordInput bool
	Visible       bool
	Blinking      bool
}

// Overscan is a number of extra rows above and below the viewport.
type Overscan struct {
	Above, Below int
}

// RowID identifies a row of terminal content across updates regardless of its
// index in [State.RowData].
type RowID struct {
	Serial uint64
	Y      int
}

// Highlight is a tagged horizontal highlight range within one row (inclusive).
type Highlight struct {
	Tag   uint8
	Range [2]int
}

// Cell is a convenience view of one cell of a [Row].
type Cell struct {
	Raw      page.Cell
	Grapheme []uint32
	Style    page.Style
}

// StyleRun is a contiguous range of cells in one row sharing a non-default
// style, deferred from BeginUpdate to EndUpdate.
type StyleRun struct {
	Y          int
	Start, End int
	Style      page.Style
}

// RowRange is a half-open range [Start, End) of valid indices in [State.RowData].
type RowRange struct {
	Start, End int
}

// Row is one captured viewport or overscan row.
type Row struct {
	Pin    pagelist.Pin
	Serial uint64
	Raw    page.Row

	// Structure-of-arrays cell storage (each has length State.Cols once built).
	// RawCells and Styles are pointer-free so the GC skips scanning them.
	RawCells  []page.Cell
	Styles    []page.Style
	Graphemes [][]uint32

	// Retained backing slab for Graphemes slices, reset on row rebuild.
	graphemeBuf []uint32

	Dirty        bool
	HasSelection bool
	Selection    [2]int
	Highlights   []Highlight
	Placeholders []Placeholder

	// Style runs applied to Styles by the last EndUpdate that modified this row.
	appliedStyles []StyleRun
}

// ID returns the stable identity of this row across viewport scrolls.
func (r *Row) ID() RowID {
	return RowID{Serial: r.Serial, Y: r.Pin.Y}
}

// Len returns the number of cells in this row.
func (r *Row) Len() int { return len(r.RawCells) }

// Cell returns a combined view of cell x.
func (r *Row) Cell(x int) Cell {
	return Cell{
		Raw:      r.RawCells[x],
		Grapheme: r.Graphemes[x],
		Style:    r.Styles[x],
	}
}

type selectionCache struct {
	selection screen.Selection
	tlPin     pagelist.Pin
	brPin     pagelist.Pin
}

// State holds the incrementally updated renderable state of a terminal.
type State struct {
	Rows, Cols int
	Colors     Colors
	Cursor     Cursor
	RowData    []Row
	Dirty      Dirty
	Screen     screen.Key

	OverscanRequest Overscan
	Overscan        Overscan

	// requested is the OverscanRequest of the last update: the rows are laid
	// out by it, so a new request redraws them all.
	requested Overscan

	// Inline storage for pointer fields to avoid per-frame allocations.
	cursorRGB color.RGB
	cursorVP  CursorViewport

	hasViewportPin    bool
	viewportPin       pagelist.Pin
	hasSelectionCache bool
	selectionCache    selectionCache
	pendingStyles     []StyleRun
	kitty             kittyData
}

// New returns an empty [State] initialized with default colors and cursor state.
func New() *State {
	return &State{
		Colors: Colors{
			Background: color.RGB{R: 0, G: 0, B: 0},
			Foreground: color.RGB{R: 0xff, G: 0xff, B: 0xff},
			Palette:    *color.Default,
		},
		Cursor: Cursor{
			VisualStyle: screen.CursorBlock,
			Visible:     true,
		},
		Dirty:  DirtyFalse,
		Screen: screen.Primary,
	}
}

// Update performs BeginUpdate followed immediately by EndUpdate.
func (s *State) Update(t *terminal.Terminal) {
	s.BeginUpdate(t)
	s.EndUpdate()
}

// BeginUpdate captures all terminal-dependent state and clears terminal dirty
// flags. Callers must call EndUpdate before reading per-cell styles.
func (s *State) BeginUpdate(t *terminal.Terminal) {
	sc := t.Screens.Active()
	vpPin := sc.Pages.TopLeft(point.Viewport)

	aboveReq := s.OverscanRequest.Above
	belowReq := s.OverscanRequest.Below
	rowDataLen := aboveReq + sc.Pages.Rows() + belowReq

	topPin := vpPin
	topAbove := 0
	if aboveReq > 0 {
		p, missing := vpPin.UpOverflow(aboveReq)
		topPin = p
		topAbove = aboveReq - missing
	}

	below := 0
	if belowReq > 0 {
		bottom, ok := vpPin.Down(sc.Pages.Rows() - 1)
		assert(ok)
		_, missing := bottom.DownOverflow(belowReq)
		below = belowReq - missing
	}

	first := aboveReq - topAbove

	redraw := t.Screens.ActiveKey() != s.Screen ||
		t.Flags.Dirty != (terminal.Dirty{}) ||
		sc.Dirty != (screen.Dirty{}) ||
		s.Rows != sc.Pages.Rows() ||
		s.Cols != sc.Pages.Cols() ||
		len(s.RowData) != rowDataLen ||
		s.requested != s.OverscanRequest ||
		s.Overscan != (Overscan{Above: topAbove, Below: below}) ||
		(s.hasViewportPin && !s.viewportPin.Eql(vpPin))

	s.Rows = sc.Pages.Rows()
	s.Cols = sc.Pages.Cols()
	s.requested = s.OverscanRequest
	s.viewportPin = vpPin
	s.hasViewportPin = true

	s.Cursor.Active = point.Coordinate{X: sc.Cursor.X, Y: sc.Cursor.Y}
	s.Cursor.Cell = *sc.Cursor.Cell()
	s.Cursor.Style = sc.Cursor.Style
	s.Cursor.VisualStyle = sc.Cursor.Shape
	s.Cursor.PasswordInput = t.Flags.PasswordInput
	s.Cursor.Visible = t.Modes.Get(mode.CursorVisible)
	s.Cursor.Blinking = t.Modes.Get(mode.CursorBlinking)
	s.Cursor.Viewport = nil

	if c, ok := t.Colors.Cursor.Get(); ok {
		s.cursorRGB = c
		s.Colors.Cursor = &s.cursorRGB
	} else {
		s.Colors.Cursor = nil
	}

	if redraw {
		s.Colors.Palette = t.Colors.Palette.Current
	}

	if bg, okBg := t.Colors.Background.Get(); okBg {
		if fg, okFg := t.Colors.Foreground.Get(); okFg {
			if t.Modes.Get(mode.ReverseColors) {
				s.Colors.Background = fg
				s.Colors.Foreground = bg
			} else {
				s.Colors.Background = bg
				s.Colors.Foreground = fg
			}
		}
	}

	if len(s.RowData) != rowDataLen {
		if len(s.RowData) < rowDataLen {
			oldLen := len(s.RowData)
			if cap(s.RowData) >= rowDataLen {
				s.RowData = s.RowData[:rowDataLen]
			} else {
				grown := make([]Row, rowDataLen)
				copy(grown, s.RowData)
				s.RowData = grown
			}
			for y := oldLen; y < rowDataLen; y++ {
				s.RowData[y] = Row{Dirty: true}
			}
		} else {
			clear(s.RowData[rowDataLen:])
			s.RowData = s.RowData[:rowDataLen]
		}
	}

	if redraw {
		s.pendingStyles = s.pendingStyles[:0]
	}

	rowDataEnd := first + topAbove + s.Rows + below
	y := first
	anyDirty := false
	pageIt := topPin.PageIterator(pagelist.RightDown, pagelist.Pin{})
	for y < rowDataEnd {
		chunk, ok := pageIt.Next()
		if !ok {
			break
		}
		node := chunk.Node
		nodeSerial := node.Serial()
		pg := node.Page()

		take := min(chunk.End-chunk.Start, rowDataEnd-y)

		if s.Cursor.Viewport == nil && node == sc.Cursor.Pin.Node {
			cy := sc.Cursor.Pin.Y
			if cy >= chunk.Start && cy < chunk.Start+take {
				idx := y + (cy - chunk.Start)
				vpStart := s.ViewportStart()
				if idx >= vpStart && idx < vpStart+s.Rows {
					wideTail := false
					if sc.Cursor.X > 0 {
						wideTail = sc.CursorCellLeft(1).Wide() == page.WideChar
					}
					s.cursorVP = CursorViewport{
						X:        sc.Cursor.X,
						Y:        idx - vpStart,
						WideTail: wideTail,
					}
					s.Cursor.Viewport = &s.cursorVP
				}
			}
		}

		pageDirty := pg.Dirty
		if pageDirty {
			pg.Dirty = false
		}

		pageRows := pg.Rows()[chunk.Start : chunk.Start+take]
		assert(int(pg.Size.Cols) == s.Cols)

		if redraw ||
			s.RowData[y].Pin.Node != node ||
			s.RowData[y].Pin.Y != chunk.Start ||
			s.RowData[y].Serial != nodeSerial ||
			s.RowData[y+take-1].Pin.Node != node ||
			s.RowData[y+take-1].Pin.Y != chunk.Start+take-1 ||
			s.RowData[y+take-1].Serial != nodeSerial {
			for i := 0; i < take; i++ {
				s.RowData[y+i].Pin = pagelist.Pin{Node: node, Y: chunk.Start + i}
				s.RowData[y+i].Serial = nodeSerial
			}
		}

		if !redraw && !pageDirty {
			i := 0
			for take-i >= scanGroupLen {
				if groupRowsClean(pageRows[i : i+scanGroupLen]) {
					i += scanGroupLen
					continue
				}
				for j := i; j < i+scanGroupLen; j++ {
					pageRow := &pageRows[j]
					if !pageRow.Dirty() {
						continue
					}
					anyDirty = true
					s.buildRow(pg, pageRow, y+j)
					pageRow.SetDirty(false)
				}
				i += scanGroupLen
			}
			for ; i < take; i++ {
				pageRow := &pageRows[i]
				if !pageRow.Dirty() {
					continue
				}
				anyDirty = true
				s.buildRow(pg, pageRow, y+i)
				pageRow.SetDirty(false)
			}
		} else {
			anyDirty = true
			for i := 0; i < take; i++ {
				pageRow := &pageRows[i]
				s.buildRow(pg, pageRow, y+i)
				pageRow.SetDirty(false)
			}
		}

		y += take
	}
	assert(y == rowDataEnd)

	s.Overscan = Overscan{Above: topAbove, Below: below}

	s.updateKitty(t, redraw, anyDirty)

	if sel := sc.Selection(); sel != nil {
		skipSel := false
		var cache selectionCache
		if s.hasSelectionCache && !redraw && s.selectionCache.selection.Eql(*sel) {
			if !anyDirty {
				skipSel = true
			} else {
				cache = s.selectionCache
			}
		} else {
			tlPin := sel.TopLeft(sc)
			brPin := sel.BottomRight(sc)
			s.selectionCache = selectionCache{
				selection: screen.NewSelection(tlPin, brPin, sel.Rectangle),
				tlPin:     tlPin,
				brPin:     brPin,
			}
			s.hasSelectionCache = true
			cache = s.selectionCache
		}

		if !skipSel {
			tlPt, ok := sc.Pages.PointFromPin(point.Screen, cache.tlPin)
			assert(ok)
			tl := tlPt.Coordinate

			brPin := cache.brPin
			if !sel.Rectangle && brPin.ReadCell().Wide() == page.SpacerHead {
				if next, ok := brPin.RightWrap(1); ok {
					brPin = next
				}
			}
			brPt, ok := sc.Pages.PointFromPin(point.Screen, brPin)
			assert(ok)
			br := brPt.Coordinate

			rng := s.RowDataRange()
			for idx := rng.Start; idx < rng.End; idx++ {
				r := &s.RowData[idx]
				pt, ok := sc.Pages.PointFromPin(point.Screen, r.Pin)
				assert(ok)
				rowSel, ok := sel.ContainedRowCached(cache.tlPin, brPin, r.Pin, tl, br, pt.Coordinate)
				if !ok {
					if r.HasSelection {
						r.HasSelection = false
						r.Selection = [2]int{}
						r.Dirty = true
						anyDirty = true
					}
					continue
				}
				start := rowSel.Start()
				end := rowSel.End()
				assert(start.Node == end.Node && start.X <= end.X && start.Y == end.Y)

				startX := start.X
				if startX > 0 && start.ReadCell().Wide() == page.SpacerTail {
					startX--
				}
				r.HasSelection = true
				r.Selection = [2]int{startX, end.X}
			}
		}
	} else if s.hasSelectionCache {
		s.hasSelectionCache = false
		s.selectionCache = selectionCache{}
	}

	if redraw {
		s.Screen = t.Screens.ActiveKey()
		s.Dirty = DirtyFull
	} else if anyDirty && s.Dirty == DirtyFalse {
		s.Dirty = DirtyPartial
	}

	t.Flags.Dirty = terminal.Dirty{}
	sc.Dirty = screen.Dirty{}
}

// EndUpdate finishes deferred style denormalization using only memory owned by
// the [State], requiring no terminal access.
func (s *State) EndUpdate() {
	if len(s.pendingStyles) == 0 {
		return
	}

	rest := s.pendingStyles
	for len(rest) > 0 {
		y := rest[0].Y
		n := 1
		for n < len(rest) && rest[n].Y == y {
			n++
		}
		segment := rest[:n]
		rest = rest[n:]

		if y < 0 || y >= len(s.RowData) {
			continue
		}

		r := &s.RowData[y]
		if runsEql(r.appliedStyles, segment) {
			continue
		}

		styles := r.Styles
		for _, run := range segment {
			end := min(run.End, len(styles))
			start := min(run.Start, end)
			for i := start; i < end; i++ {
				styles[i] = run.Style
			}
		}

		r.appliedStyles = append(r.appliedStyles[:0], segment...)
	}
	s.pendingStyles = s.pendingStyles[:0]
}

// Clean clears both the global dirty state and every per-row dirty flag.
func (s *State) Clean() {
	s.Dirty = DirtyFalse
	for i := range s.RowData {
		s.RowData[i].Dirty = false
	}
}

// ViewportStart returns the index in [State.RowData] of viewport row 0. It is
// that of the last update: a new request moves no row until the next one.
func (s *State) ViewportStart() int {
	return s.requested.Above
}

// ViewportY converts a [State.RowData] index into a viewport-relative row
// coordinate (negative for overscan rows above the viewport).
func (s *State) ViewportY(index int) int {
	return index - s.ViewportStart()
}

// RowDataRange returns the valid [Start, End) slice range in [State.RowData].
func (s *State) RowDataRange() RowRange {
	vp := s.ViewportStart()
	return RowRange{
		Start: vp - s.Overscan.Above,
		End:   vp + s.Rows + s.Overscan.Below,
	}
}

func runsEql(a, b []StyleRun) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Start != b[i].Start || a[i].End != b[i].End || a[i].Style != b[i].Style {
			return false
		}
	}
	return true
}

// UpdateHighlightsFlattened makes the highlights with a tag those of flattened
// ranges matching captured rows without touching terminal memory. Rows whose
// highlights stay the same are not marked dirty.
func (s *State) UpdateHighlightsFlattened(tag uint8, hls []pagelist.FlatHighlight) {
	anyDirty := false
	var new []Highlight
	rng := s.RowDataRange()
	for idx := rng.Start; idx < rng.End; idx++ {
		r := &s.RowData[idx]
		new = new[:0]
		for _, hl := range hls {
			lastChunk := len(hl.Chunks) - 1
			for i, c := range hl.Chunks {
				if c.Node != r.Pin.Node ||
					c.Serial != r.Serial ||
					r.Pin.Y < c.Start ||
					r.Pin.Y >= c.End {
					continue
				}

				startX := 0
				if i == 0 && r.Pin.Y == hl.Chunks[0].Start {
					startX = hl.TopX
				}
				endX := s.Cols - 1
				if i == lastChunk && r.Pin.Y == hl.Chunks[lastChunk].End-1 {
					endX = hl.BottomX
				}
				new = append(new, Highlight{
					Tag:   tag,
					Range: [2]int{startX, endX},
				})
			}
		}
		// They are in the order of the tags.
		start := 0
		for start < len(r.Highlights) && r.Highlights[start].Tag < tag {
			start++
		}
		end := start
		for end < len(r.Highlights) && r.Highlights[end].Tag == tag {
			end++
		}
		if slices.Equal(r.Highlights[start:end], new) {
			continue
		}
		r.Highlights = slices.Replace(r.Highlights, start, end, new...)
		r.Dirty = true
		anyDirty = true
	}

	if anyDirty && s.Dirty == DirtyFalse {
		s.Dirty = DirtyPartial
	}
}

// AppendString appends the unwrapped UTF-8 contents of the viewport rows
// (never overscan rows) to b. Empty cells are encoded as NUL bytes, matching
// the source. If points is non-nil, one viewport coordinate is appended per
// output byte (newlines get X = len(row.RawCells)).
func (s *State) AppendString(b []byte, points *[]point.Coordinate) []byte {
	vpStart := s.ViewportStart()
	rows := s.RowData[vpStart : vpStart+s.Rows]
	for y := range rows {
		r := &rows[y]
		for x, cell := range r.RawCells {
			startLen := len(b)
			b = utf8.AppendRune(b, rune(cell.Codepoint()))
			if cell.HasGrapheme() {
				for _, cp := range r.Graphemes[x] {
					b = utf8.AppendRune(b, rune(cp))
				}
			}
			if points != nil {
				coord := point.Coordinate{X: x, Y: y}
				for range len(b) - startLen {
					*points = append(*points, coord)
				}
			}
		}
		if !r.Raw.Wrap() {
			b = append(b, '\n')
			if points != nil {
				*points = append(*points, point.Coordinate{X: len(r.RawCells), Y: y})
			}
		}
	}
	return b
}

// String returns the unwrapped viewport text, optionally populating points.
func (s *State) String(points *[]point.Coordinate) string {
	return string(s.AppendString(nil, points))
}

// LinkCells returns all viewport cell coordinates belonging to the OSC 8
// hyperlink at vpPoint. The terminal must not have mutated since the last
// update. Only viewport rows (not overscan) are searched.
func (s *State) LinkCells(vpPoint point.Coordinate) []point.Coordinate {
	if vpPoint.X < 0 || vpPoint.Y < 0 || vpPoint.X >= s.Cols || vpPoint.Y >= s.Rows {
		return nil
	}

	vpStart := s.ViewportStart()
	rows := s.RowData[vpStart : vpStart+s.Rows]

	linkPin := rows[vpPoint.Y].Pin
	linkPage := linkPin.Node.PagePreservingState()
	linkRow, linkCell := linkPage.RowAndCell(vpPoint.X, linkPin.Y)
	if !linkCell.Hyperlink() {
		return nil
	}
	linkID, ok := linkPage.LookupHyperlink(linkRow, vpPoint.X)
	if !ok {
		return nil
	}
	link := linkPage.Hyperlink(linkID)

	var result []point.Coordinate
	for y := range rows {
		r := &rows[y]
		var otherPage *page.Page
		var otherRow *page.Row
		for x, cell := range r.RawCells {
			if !cell.Hyperlink() {
				continue
			}
			if otherPage == nil {
				otherPage = r.Pin.Node.PagePreservingState()
				otherRow = otherPage.Row(r.Pin.Y)
			}
			otherID, ok := otherPage.LookupHyperlink(otherRow, x)
			if !ok {
				continue
			}
			other := otherPage.Hyperlink(otherID)
			if hyperlinkEql(link, other) {
				result = append(result, point.Coordinate{X: x, Y: y})
			}
		}
	}
	return result
}

func hyperlinkEql(a, b page.Hyperlink) bool {
	if a.Explicit != b.Explicit {
		return false
	}
	if a.Explicit {
		if a.ID != b.ID {
			return false
		}
	} else if a.Implicit != b.Implicit {
		return false
	}
	return a.URI == b.URI
}
