package vtcore

import (
	"time"

	"github.com/akazwz/vtcore/internal/gesture"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

// Point is a cell coordinate within an [Area] of the active screen.
type Point struct {
	Area Area
	X, Y int
}

// Selection is a selected range of cells in an [Area].
type Selection struct {
	Start, End Point
	Rectangle  bool
}

// SelectLineOptions configures [Terminal.SelectLine].
type SelectLineOptions struct {
	// Whitespace are codepoints trimmed from both ends of the line.
	// Nil trims nothing.
	Whitespace []rune

	// SemanticBoundary stops selection where semantic content changes.
	SemanticBoundary bool
}

func (t *Terminal) pinAt(p Point) (pagelist.Pin, bool) {
	if p.X < 0 || p.Y < 0 || int(p.Area) >= len(areas) {
		return pagelist.Pin{}, false
	}
	return t.terminal.Screen().Pages.Pin(areas[p.Area].At(p.X, p.Y))
}

func runesToU32(rs []rune) []uint32 {
	if rs == nil {
		return nil
	}
	out := make([]uint32, len(rs))
	for i, r := range rs {
		out[i] = uint32(r)
	}
	return out
}

// Select sets the active screen's selection between start and end.
// It reports whether both points resolved to valid cells.
func (t *Terminal) Select(start, end Point, rectangle bool) bool {
	sp, ok := t.pinAt(start)
	if !ok {
		return false
	}
	ep, ok := t.pinAt(end)
	if !ok {
		return false
	}
	sel := screen.NewSelection(sp, ep, rectangle)
	t.terminal.Screen().Select(&sel)
	return true
}

// SelectWord selects the word containing p using optional boundary codepoints.
func (t *Terminal) SelectWord(p Point, boundaries []rune) bool {
	pin, ok := t.pinAt(p)
	if !ok {
		return false
	}
	sc := t.terminal.Screen()
	sel, ok := sc.SelectWord(pin, runesToU32(boundaries))
	if !ok {
		return false
	}
	sc.Select(&sel)
	return true
}

// SelectLine selects the logical line containing p.
func (t *Terminal) SelectLine(p Point, opts SelectLineOptions) bool {
	pin, ok := t.pinAt(p)
	if !ok {
		return false
	}
	sc := t.terminal.Screen()
	sel, ok := sc.SelectLine(screen.SelectLine{
		Pin:              pin,
		Whitespace:       runesToU32(opts.Whitespace),
		SemanticBoundary: opts.SemanticBoundary,
	})
	if !ok {
		return false
	}
	sc.Select(&sel)
	return true
}

// SelectOutput selects the semantic command output containing p.
func (t *Terminal) SelectOutput(p Point) bool {
	pin, ok := t.pinAt(p)
	if !ok {
		return false
	}
	sc := t.terminal.Screen()
	sel, ok := sc.SelectOutput(pin)
	if !ok {
		return false
	}
	sc.Select(&sel)
	return true
}

// SelectAll selects all content in the active screen (including scrollback).
func (t *Terminal) SelectAll() bool {
	sc := t.terminal.Screen()
	sel, ok := sc.SelectAll()
	if !ok {
		return false
	}
	sc.Select(&sel)
	return true
}

// ClearSelection clears the active screen's selection.
func (t *Terminal) ClearSelection() {
	t.terminal.Screen().ClearSelection()
}

// HasSelection reports whether the active screen currently has a selection.
func (t *Terminal) HasSelection() bool {
	return t.terminal.Screen().Selection() != nil
}

// Selection returns the active screen's selection mapped into area a, ordered
// from top-left to bottom-right. ok is false if there is no selection or its
// endpoints fall outside a.
func (t *Terminal) Selection(a Area) (Selection, bool) {
	if int(a) >= len(areas) {
		return Selection{}, false
	}
	sc := t.terminal.Screen()
	sel := sc.Selection()
	if sel == nil {
		return Selection{}, false
	}
	tag := areas[a]
	tl, ok := sc.Pages.PointFromPin(tag, sel.TopLeft(sc))
	if !ok {
		return Selection{}, false
	}
	br, ok := sc.Pages.PointFromPin(tag, sel.BottomRight(sc))
	if !ok {
		return Selection{}, false
	}
	return Selection{
		Start:     Point{Area: a, X: tl.X, Y: tl.Y},
		End:       Point{Area: a, X: br.X, Y: br.Y},
		Rectangle: sel.Rectangle,
	}, true
}

// SelectedRange returns the inclusive column range [startCol, endCol] selected
// in row r, or ok=false if r is not part of the active selection.
func (t *Terminal) SelectedRange(r Row) (startCol, endCol int, ok bool) {
	sc := t.terminal.Screen()
	sel := sc.Selection()
	if sel == nil {
		return 0, 0, false
	}
	rowSel, ok := sel.ContainedRow(sc, r.pin)
	if !ok {
		return 0, 0, false
	}
	return rowSel.Start().X, rowSel.End().X, true
}

// SelectedText returns the text covered by the active selection, or "" if none.
// When trim is true, trailing whitespace is trimmed from non-wrapped lines.
func (t *Terminal) SelectedText(trim bool) string {
	sc := t.terminal.Screen()
	sel := sc.Selection()
	if sel == nil {
		return ""
	}
	return sc.SelectionString(*sel, trim, nil)
}

// GestureBehavior is what a click selects and how dragging extends it.
type GestureBehavior = gesture.Behavior

// Gesture click behaviors.
const (
	GestureCell   = gesture.Cell
	GestureWord   = gesture.Word
	GestureLine   = gesture.Line
	GestureOutput = gesture.Output
)

// DefaultGestureBehaviors are single=cell, double=word, triple=line.
var DefaultGestureBehaviors = gesture.DefaultBehaviors

// Autoscroll is the direction a drag requests the viewport to scroll.
type Autoscroll = gesture.Autoscroll

// Autoscroll directions.
const (
	AutoscrollNone = gesture.AutoscrollNone
	AutoscrollUp   = gesture.AutoscrollUp
	AutoscrollDown = gesture.AutoscrollDown
)

// GestureGeometry describes the drawn grid geometry needed for drag gestures.
type GestureGeometry = gesture.Geometry

// GesturePress describes a pointer press for [SelectionGesture.Press].
type GesturePress struct {
	Time           time.Time
	Point          Point
	X, Y           float64
	MaxDistance    float64
	RepeatInterval time.Duration
	WordBoundaries []rune
	Behaviors      *[3]GestureBehavior
}

// GestureDrag describes pointer motion while pressed for [SelectionGesture.Drag].
type GestureDrag struct {
	Point          Point
	X, Y           float64
	Rectangle      bool
	WordBoundaries []rune
	Geometry       GestureGeometry
}

// GestureAutoscrollTick describes a timer tick while autoscrolling.
type GestureAutoscrollTick struct {
	// ViewportX and ViewportY are the viewport cell coordinates under the pointer
	// after scrolling.
	ViewportX, ViewportY int
	X, Y                 float64
	Rectangle            bool
	WordBoundaries       []rune
	Geometry             GestureGeometry
}

// SelectionGesture tracks pointer clicks, drags, and autoscroll to produce and
// apply selections on a [Terminal]. Call [SelectionGesture.Reset] before
// discarding a gesture to release tracked pins.
type SelectionGesture struct {
	inner gesture.Selection
}

// Press handles a pointer press and applies the resulting selection (or clears
// the selection on a single cell click). It reports whether a selection was set.
func (g *SelectionGesture) Press(t *Terminal, p GesturePress) bool {
	pin, ok := t.pinAt(p.Point)
	if !ok {
		return false
	}
	sel, ok := g.inner.Press(t.terminal, gesture.Press{
		Time:           p.Time,
		Pin:            pin,
		X:              p.X,
		Y:              p.Y,
		MaxDistance:    p.MaxDistance,
		RepeatInterval: p.RepeatInterval,
		WordBoundaries: runesToU32(p.WordBoundaries),
		Behaviors:      p.Behaviors,
	})
	if !ok {
		t.terminal.Screen().ClearSelection()
		return false
	}
	t.terminal.Screen().Select(&sel)
	return true
}

// Drag handles pointer motion while pressed and applies any updated selection.
func (g *SelectionGesture) Drag(t *Terminal, d GestureDrag) bool {
	pin, ok := t.pinAt(d.Point)
	if !ok {
		return false
	}
	sel, ok := g.inner.Drag(t.terminal, gesture.Drag{
		Pin:            pin,
		X:              d.X,
		Y:              d.Y,
		Rectangle:      d.Rectangle,
		WordBoundaries: runesToU32(d.WordBoundaries),
		Geometry:       d.Geometry,
	})
	if !ok {
		return false
	}
	t.terminal.Screen().Select(&sel)
	return true
}

// AutoscrollTick scrolls the viewport one row in the autoscroll direction and
// extends the selection. It reports whether a selection was updated.
func (g *SelectionGesture) AutoscrollTick(t *Terminal, tick GestureAutoscrollTick) bool {
	if tick.ViewportX < 0 || tick.ViewportY < 0 {
		return false
	}
	sel, ok := g.inner.AutoscrollTick(t.terminal, gesture.AutoscrollTick{
		Viewport:       point.Coordinate{X: tick.ViewportX, Y: tick.ViewportY},
		X:              tick.X,
		Y:              tick.Y,
		Rectangle:      tick.Rectangle,
		WordBoundaries: runesToU32(tick.WordBoundaries),
		Geometry:       tick.Geometry,
	})
	if !ok {
		return false
	}
	t.terminal.Screen().Select(&sel)
	return true
}

// DeepPress selects the word under the current press and ends the gesture.
func (g *SelectionGesture) DeepPress(t *Terminal, wordBoundaries []rune) bool {
	sel, ok := g.inner.DeepPress(t.terminal, gesture.DeepPress{
		WordBoundaries: runesToU32(wordBoundaries),
	})
	if !ok {
		return false
	}
	t.terminal.Screen().Select(&sel)
	return true
}

// Release ends dragging and autoscroll while preserving multi-click state.
func (g *SelectionGesture) Release(t *Terminal, p *Point) {
	var r gesture.Release
	if p != nil {
		if pin, ok := t.pinAt(*p); ok {
			r.Pin = &pin
		}
	}
	g.inner.Release(t.terminal, r)
}

// Reset cancels the gesture and releases tracked pins.
func (g *SelectionGesture) Reset(t *Terminal) {
	g.inner.Reset(t.terminal)
}

// Count returns the current click count (1..3, or 0 without an active gesture).
func (g *SelectionGesture) Count() int { return g.inner.Count() }

// Dragged reports whether the pointer moved away from the pressed cell.
func (g *SelectionGesture) Dragged() bool { return g.inner.Dragged() }

// Autoscroll returns the current autoscroll direction requested by dragging.
func (g *SelectionGesture) Autoscroll() Autoscroll { return g.inner.Autoscroll() }
