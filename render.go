package vtcore

import (
	"iter"
	"unicode/utf8"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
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

// RenderHighlight is a tagged inclusive horizontal highlight range within a row.
type RenderHighlight = render.Highlight

// Render image placement types.
type (
	RenderImageProtocol      = render.ImageProtocol
	RenderImageLayer         = render.ImageLayer
	RenderKittyPlacementKind = render.KittyPlacementKind
	RenderKittyPlacement     = render.KittyPlacement
	RenderImagePlacement     = render.ImagePlacement
)

// Render image protocol, layer, and placement kind constants.
const (
	RenderImageProtocolKitty = render.ImageProtocolKitty

	RenderImageLayerBelowBackground = render.ImageLayerBelowBackground
	RenderImageLayerBelowText       = render.ImageLayerBelowText
	RenderImageLayerAboveText       = render.ImageLayerAboveText

	RenderKittyVirtual  = render.KittyVirtual
	RenderKittyRelative = render.KittyRelative
	RenderKittyFixed    = render.KittyFixed
)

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

// Highlights returns the tagged highlight ranges attached to this row (such as
// search matches from [RenderState.UpdateSearchHighlights]).
func (r RenderRow) Highlights() []RenderHighlight {
	if len(r.inner.Highlights) == 0 {
		return nil
	}
	return append([]RenderHighlight(nil), r.inner.Highlights...)
}

// Cell returns the cell at column x.
func (r RenderRow) Cell(x int) (out Cell) {
	in := r.inner
	raw := in.RawCells[x]
	out.Width = int(cellWidths[raw.Wide()&3])
	if raw.StyleID() != 0 || raw.ContentTag() >= page.ContentBgPalette {
		fillStyle(&out, raw, &in.Styles[x])
	}
	if cp := raw.Codepoint(); cp != 0 {
		out.Text = cellText(cp, in.Graphemes[x])
	}
	return out
}

// AppendCell appends the text of the cell at column x to dst, in UTF-8, and
// puts the rest of the cell in c, its Text left empty: a renderer that copies
// every cell's text into a buffer of its own does so without a string a cell.
//
// A plain ASCII cell (see page.Cell.PlainASCII) going into a dst with room is
// done here without a call; the others by appendCell, called last, so that
// nothing has to be kept on the stack across it. The strings of c are set only
// if they are not empty already: storing them needs a check of the write
// barrier, and they are mostly empty.
func (r RenderRow) AppendCell(dst []byte, x int, c *Cell) []byte {
	raw := r.inner.RawCells[x]
	n := len(dst)
	if !raw.PlainASCII() || n == cap(dst) {
		return r.appendCell(dst, x, c)
	}
	c.Width = int(cellWidths[raw.Wide()&3])
	c.Style = Style{}
	if len(c.Text)|len(c.Link)|len(c.LinkID) != 0 {
		c.Text, c.Link, c.LinkID = "", "", ""
	}
	cp := raw.Codepoint()
	if cp == 0 {
		return dst
	}
	dst = dst[:n+1]
	dst[n] = byte(cp)
	return dst
}

func (r RenderRow) appendCell(dst []byte, x int, c *Cell) []byte {
	in := r.inner
	raw := in.RawCells[x]
	c.Width = int(cellWidths[raw.Wide()&3])
	if raw.StyleID() != 0 {
		c.Style.set(&in.Styles[x])
	} else {
		c.Style = Style{}
	}
	if len(c.Text)|len(c.Link)|len(c.LinkID) != 0 {
		c.Text, c.Link, c.LinkID = "", "", ""
	}
	if raw.ContentTag() >= page.ContentBgPalette {
		c.Style.Bg = bgOf(raw)
	}
	cp := raw.Codepoint()
	if cp == 0 {
		return dst
	}
	if cp < utf8.RuneSelf {
		dst = append(dst, byte(cp))
	} else {
		dst = utf8.AppendRune(dst, rune(cp))
	}
	for _, g := range in.Graphemes[x] {
		dst = utf8.AppendRune(dst, rune(g))
	}
	return dst
}

// cellWidths is the Width of a cell by its role for wide characters: spacers
// have none.
var cellWidths = [4]int8{page.Narrow: 1, page.WideChar: 2}

// fillStyle puts the style of a cell with a style or a background in out,
// whose Style is zero. Most cells have neither, so Cell tests that itself.
func fillStyle(out *Cell, raw page.Cell, style *page.Style) {
	if raw.StyleID() != 0 {
		out.Style.set(style)
	}
	if raw.ContentTag() >= page.ContentBgPalette {
		out.Style.Bg = bgOf(raw)
	}
}

// bgOf returns the background of a cell without text that has one
// (page.ContentBgPalette or page.ContentBgRGB).
func bgOf(raw page.Cell) Color {
	if raw.ContentTag() == page.ContentBgPalette {
		return Color{Kind: ColorPalette, Index: raw.BgPalette()}
	}
	cr, cg, cb := raw.BgRGB()
	return Color{Kind: ColorRGB, RGB: RGB{cr, cg, cb}}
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

// ImagePlacements yields all visible Kitty image placements captured in the
// latest update, sorted for rendering. Fixed and relative placements require
// non-zero [Size.CellWidth] and [Size.CellHeight] on the terminal. A placement
// of an image whose pixels have not arrived is Pending: draw nothing for it.
func (s *RenderState) ImagePlacements() iter.Seq[RenderImagePlacement] {
	return func(yield func(RenderImagePlacement) bool) {
		it := s.inner.ImagePlacementIterator()
		for {
			pl, ok := it.Next()
			if !ok || !yield(pl) {
				return
			}
		}
	}
}

// UpdateSearchHighlights makes the highlights with the given tag the viewport
// matches cached in search, without touching terminal memory. A nil search
// removes them.
func (s *RenderState) UpdateSearchHighlights(tag uint8, search *Search) {
	if search == nil {
		s.inner.UpdateHighlightsFlattened(tag, nil)
		return
	}
	s.inner.UpdateHighlightsFlattened(tag, search.inner.ViewportMatches())
}

// LinkCells returns all viewport cell coordinates belonging to the OSC 8
// hyperlink at viewport position (x, y). The terminal must not have mutated
// since the last [RenderState.Update].
func (s *RenderState) LinkCells(x, y int) []Point {
	if x < 0 || y < 0 {
		return nil
	}
	raw := s.inner.LinkCells(point.Coordinate{X: x, Y: y})
	if len(raw) == 0 {
		return nil
	}
	out := make([]Point, len(raw))
	for i, c := range raw {
		out[i] = Point{Area: Viewport, X: c.X, Y: c.Y}
	}
	return out
}
