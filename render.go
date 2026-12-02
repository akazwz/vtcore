package vtcore

import (
	"iter"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/render"
	"github.com/akazwz/vtcore/internal/screen"
)

// RenderDirty reports how much of a [RenderState] changed since [RenderState.Clean].
type RenderDirty = render.Dirty

// Render dirty states.
const (
	RenderDirtyNone    = render.DirtyFalse
	RenderDirtyPartial = render.DirtyPartial
	RenderDirtyFull    = render.DirtyFull
)

// RenderOverscan specifies extra rows captured above and below the viewport.
type RenderOverscan = render.Overscan

// RenderRowID stably identifies a row across updates regardless of its slice index.
type RenderRowID = render.RowID

// RenderColors is the resolved color state for a frame. Background and
// Foreground already account for reverse-video mode.
type RenderColors struct {
	Background RGB
	Foreground RGB
	Cursor     *RGB
	Palette    [256]RGB
}

// RenderCursor is the captured cursor state for a frame.
type RenderCursor struct {
	ActiveX, ActiveY     int
	ViewportX, ViewportY int
	InViewport           bool
	WideTail             bool
	Shape                CursorShape
	Visible, Blinking    bool
	PasswordInput        bool
	Style                Style
}

// RenderRow is one captured viewport or overscan row in a [RenderState].
type RenderRow struct {
	inner *render.Row
}

// ID returns a stable identifier for this row across incremental updates.
func (r RenderRow) ID() RenderRowID { return r.inner.ID() }

// Dirty reports whether this row changed since the last [RenderState.Clean].
func (r RenderRow) Dirty() bool { return r.inner.Dirty }

// Wrapped reports whether the next row continues this logical line.
func (r RenderRow) Wrapped() bool { return r.inner.Raw.Wrap() }

// Len returns the number of columns in this row.
func (r RenderRow) Len() int { return r.inner.Len() }

// Selection returns the inclusive selected column range [start, end] on this row.
func (r RenderRow) Selection() (start, end int, ok bool) {
	if !r.inner.HasSelection {
		return 0, 0, false
	}
	return r.inner.Selection[0], r.inner.Selection[1], true
}

// Cell returns the cell at column x.
func (r RenderRow) Cell(x int) Cell {
	rc := r.inner.Cell(x)
	var out Cell
	switch rc.Raw.Wide() {
	case page.Narrow:
		out.Width = 1
	case page.WideChar:
		out.Width = 2
	}
	if cp := rc.Raw.Codepoint(); cp != 0 {
		out.Text = string(rune(cp))
		for _, g := range rc.Grapheme {
			out.Text += string(rune(g))
		}
	}
	out.Style = styleOf(rc.Style)
	switch rc.Raw.ContentTag() {
	case page.ContentBgPalette:
		out.Style.Bg = Color{Kind: ColorPalette, Index: rc.Raw.BgPalette()}
	case page.ContentBgRGB:
		cr, cg, cb := rc.Raw.BgRGB()
		out.Style.Bg = Color{Kind: ColorRGB, RGB: RGB{cr, cg, cb}}
	}
	return out
}

// Cells yields all cells in this row with their column index.
func (r RenderRow) Cells() iter.Seq2[int, Cell] {
	return func(yield func(int, Cell) bool) {
		n := r.inner.Len()
		for x := range n {
			if !yield(x, r.Cell(x)) {
				return
			}
		}
	}
}

// RenderState maintains an incrementally updated snapshot of a terminal's
// visible viewport (plus optional overscan rows) for efficient rendering.
type RenderState struct {
	inner *render.State
}

// NewRenderState creates an empty [RenderState].
func NewRenderState() *RenderState {
	return &RenderState{inner: render.New()}
}

// SetOverscan requests extra rows above and below the viewport on the next update.
func (s *RenderState) SetOverscan(above, below int) {
	s.inner.OverscanRequest = render.Overscan{Above: above, Below: below}
}

// Overscan returns the actual overscan rows captured in the latest update.
func (s *RenderState) Overscan() RenderOverscan { return s.inner.Overscan }

// Update incrementally synchronizes the render state with t.
func (s *RenderState) Update(t *Terminal) { s.inner.Update(t.terminal) }

// Clean clears all dirty flags after the caller has rendered the frame.
func (s *RenderState) Clean() { s.inner.Clean() }

// Dirty reports whether nothing, some rows, or the full frame needs redrawing.
func (s *RenderState) Dirty() RenderDirty { return s.inner.Dirty }

// Cols returns the captured grid width.
func (s *RenderState) Cols() int { return s.inner.Cols }

// Rows returns the captured viewport height (excluding overscan).
func (s *RenderState) Rows() int { return s.inner.Rows }

// AltScreen reports whether the captured frame is from the alternate screen.
func (s *RenderState) AltScreen() bool { return s.inner.Screen == screen.Alternate }

// ViewportStart returns the index in [RenderState.Row] where viewport row 0 starts.
func (s *RenderState) ViewportStart() int { return s.inner.ViewportStart() }

// RowCount returns the total number of captured rows (viewport + overscan).
func (s *RenderState) RowCount() int { return len(s.inner.RowData) }

// Row returns the i-th captured row (0 <= i < RowCount()).
func (s *RenderState) Row(i int) RenderRow { return RenderRow{inner: &s.inner.RowData[i]} }

// AllRows yields all captured rows (including overscan) with their slice index.
func (s *RenderState) AllRows() iter.Seq2[int, RenderRow] {
	return func(yield func(int, RenderRow) bool) {
		for i := range s.inner.RowData {
			if !yield(i, RenderRow{inner: &s.inner.RowData[i]}) {
				return
			}
		}
	}
}

// Colors returns the resolved color state for this frame.
func (s *RenderState) Colors() RenderColors {
	c := s.inner.Colors
	out := RenderColors{
		Background: RGB(c.Background),
		Foreground: RGB(c.Foreground),
	}
	if c.Cursor != nil {
		cur := RGB(*c.Cursor)
		out.Cursor = &cur
	}
	for i, p := range c.Palette {
		out.Palette[i] = RGB(p)
	}
	return out
}

// Cursor returns the captured cursor state for this frame.
func (s *RenderState) Cursor() RenderCursor {
	c := s.inner.Cursor
	shape := CursorBlock
	switch c.VisualStyle {
	case screen.CursorBar:
		shape = CursorBar
	case screen.CursorUnderline:
		shape = CursorUnderline
	}
	out := RenderCursor{
		ActiveX:       c.Active.X,
		ActiveY:       c.Active.Y,
		Shape:         shape,
		Visible:       c.Visible,
		Blinking:      c.Blinking,
		PasswordInput: c.PasswordInput,
		Style:         styleOf(c.Style),
	}
	if c.Viewport != nil {
		out.InViewport = true
		out.ViewportX = c.Viewport.X
		out.ViewportY = c.Viewport.Y
		out.WideTail = c.Viewport.WideTail
	}
	return out
}

// ImagePlacementsGeneration returns the monotonic generation of Kitty image
// placements observed during updates.
func (s *RenderState) ImagePlacementsGeneration() uint64 {
	return s.inner.ImagePlacementsGeneration()
}
