// Ported from Ghostty src/terminal/SelectionGesture.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package gesture turns presses, drags and releases of the pointer into
// selections of text: by cell, word, line or command output, with double and
// triple clicks, and scrolling while dragging past the edge.
package gesture

import (
	"math"
	"time"

	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/terminal"
)

// Selection is the gesture of one pointer. It keeps only the state to
// interpret it: it returns selections, which the caller applies to the
// active screen, and only changes the terminal to scroll while dragging.
//
//	sel, ok := g.Press(t, press)     // apply sel, or clear the selection
//	sel, ok = g.Drag(t, drag)        // apply sel if ok
//	g.Release(t, release)
//
// A press soon after and near the last one counts as a double or triple
// click; Release keeps what is needed for it. Reset forgets the gesture, when
// it is cancelled rather than released: mouse reporting takes over, the
// pointer is lost, the window goes away. Reset also before dropping the
// gesture, so that the pin of the press is no longer tracked.
//
// The press is tracked in the pages of the active screen, so output and
// scrolling move it along. Selections are computed from the screen as it is
// at each call. If the active screen changes, or its screen is removed, the
// gesture produces no selections; the autoscroll tick then resets it.
//
// It is not safe for concurrent use, also not with changes of the terminal.
type Selection struct {
	// The tracked pin of the press, and the screen and its generation.
	pin        *pagelist.Pin
	screen     screen.Key
	generation uint

	count    int       // clicks: 0 to 3
	time     time.Time // of the last press, zero if not known
	behavior Behavior  // of the current click

	// x and y of the press. Scrolling moves the cell under them, they stay.
	x, y float64

	dragged    bool
	autoscroll Autoscroll
}

// Autoscroll is where dragging asks to scroll the viewport. While it is not
// AutoscrollNone, the caller calls [Selection.AutoscrollTick] on a timer;
// about every 15 ms is reasonable.
type Autoscroll uint8

// Directions.
const (
	AutoscrollNone Autoscroll = iota
	AutoscrollUp
	AutoscrollDown
)

// Behavior is what a click selects, and how its drag extends it.
type Behavior uint8

// Behaviors.
const (
	// Cell selects nothing on press and drags by cell.
	Cell Behavior = iota
	// Word selects the word on press and drags by word.
	Word
	// Line selects the line on press and drags by line.
	Line
	// Output selects the semantic command output on press and drags by it.
	Output
)

// DefaultBehaviors are those of single, double and triple clicks.
var DefaultBehaviors = [3]Behavior{Cell, Word, Line}

// autoscrollBuffer is the distance in pixels from the top or bottom edge
// where dragging scrolls, so that it works at the edge of a full screen.
const autoscrollBuffer = 1

// Count is the number of the current click: 1 to 3, or 0 without a gesture.
func (g *Selection) Count() int { return g.count }

// Dragged reports whether the pointer moved away from the pressed cell since
// the press. It can be read when handling the release, for example to not
// open a link that was dragged over.
func (g *Selection) Dragged() bool { return g.dragged }

// Autoscroll is where the last drag asks to scroll.
func (g *Selection) Autoscroll() Autoscroll { return g.autoscroll }

// Reset forgets the gesture: the next press is a single click.
func (g *Selection) Reset(t *terminal.Terminal) {
	g.count = 0
	g.time = time.Time{}
	g.behavior = Cell
	g.dragged = false
	g.autoscroll = AutoscrollNone
	g.untrackPin(t)
}

// clickPin is the pin of the press if it belongs to the active screen as it
// was then: not another screen, nor a screen removed since.
func (g *Selection) clickPin(s *screen.Set) *pagelist.Pin {
	if g.pin == nil || g.screen != s.ActiveKey() || s.Generation(g.screen) != g.generation ||
		s.Get(g.screen) == nil {
		return nil
	}
	return g.pin
}

// Press is a press of the pointer.
type Press struct {
	// Time is when it happened, from a monotonic clock; a time before the
	// last press starts over. Without it, there are only single clicks.
	Time time.Time

	// Pin is the cell, in the active screen. It is copied.
	Pin pagelist.Pin

	// X and Y are the position on the surface from the top left, to tell
	// how far it is from the last press, and for dragging.
	X, Y float64

	// MaxDistance is how far a press can be from the first to repeat it.
	// The width of a cell is a good value.
	MaxDistance float64

	// RepeatInterval is how soon a press must follow to repeat it.
	RepeatInterval time.Duration

	// WordBoundaries are the codepoints between words.
	WordBoundaries []uint32

	// Behaviors are those of single, double and triple clicks; the zero
	// value means [DefaultBehaviors].
	Behaviors *[3]Behavior
}

// Press handles a press and returns the selection of the click. A press that
// continues the clicks counts up to three and keeps the first pin. Others
// start a new gesture. ok is false for nothing, which clears the selection
// by default for single clicks.
func (g *Selection) Press(t *terminal.Terminal, p Press) (_ screen.Selection, ok bool) {
	if g.count == 0 || !g.pressRepeat(t, p) {
		g.pressInitial(t, p)
	}
	return g.pressSelection(t.Screen(), p)
}

func (p Press) behaviors() *[3]Behavior {
	if p.Behaviors == nil {
		return &DefaultBehaviors
	}
	return p.Behaviors
}

// Geometry is what is needed of the drawn terminal to drag.
type Geometry struct {
	Columns     uint32 // of the drawn grid
	CellWidth   uint32 // in pixels
	PaddingLeft uint32 // in pixels, before the grid
	Height      uint32 // of the surface, in pixels
}

// Drag is a motion of the pointer while it is pressed.
type Drag struct {
	// Pin is the cell under the pointer. It is not kept.
	Pin pagelist.Pin

	// X and Y are the position on the surface from the top left.
	X, Y float64

	// Rectangle selects a rectangle.
	Rectangle bool

	// WordBoundaries are the codepoints between words.
	WordBoundaries []uint32

	Geometry Geometry
}

// Drag handles a drag and returns the selection, as the screen is now. ok
// is false if there is no gesture, its screen is no longer active, or the
// drag did not go far enough to select a cell. It sets the autoscroll: the
// caller starts or stops its timer by it.
func (g *Selection) Drag(t *terminal.Terminal, d Drag) (_ screen.Selection, ok bool) {
	if g.count == 0 {
		assert(g.autoscroll == AutoscrollNone)
		return screen.Selection{}, false
	}
	click := g.clickPin(t.Screens)
	if click == nil {
		return screen.Selection{}, false
	}
	if !d.Pin.Eql(*click) {
		g.dragged = true
	}

	maxY := float64(d.Geometry.Height)
	switch {
	case d.Y <= autoscrollBuffer:
		g.autoscroll = AutoscrollUp
	case d.Y > maxY-autoscrollBuffer:
		g.autoscroll = AutoscrollDown
	default:
		g.autoscroll = AutoscrollNone
	}

	s := t.Screen()
	var sel screen.Selection
	switch g.behavior {
	case Cell:
		sel, ok = dragSelection(*click, d.Pin, pixel(g.x), pixel(d.X), d.Rectangle, d.Geometry)
		// Crossing the threshold within the cell is a drag too, so that
		// callers do not also act on the click, such as opening a link.
		if ok {
			g.dragged = true
		}
	case Word:
		sel, ok = dragSelectionWord(s, *click, d.Pin, d.WordBoundaries)
	case Line:
		sel, ok = dragSelectionLine(s, *click, d.Pin)
	case Output:
		sel, ok = dragSelectionOutput(s, *click, d.Pin)
	}
	return sel, ok
}

// AutoscrollTick is a tick of the timer of autoscroll.
type AutoscrollTick struct {
	// Viewport is the cell under the pointer, taken after scrolling.
	Viewport point.Coordinate

	// The rest is as in [Drag].
	X, Y           float64
	Rectangle      bool
	WordBoundaries []uint32
	Geometry       Geometry
}

// AutoscrollTick scrolls the viewport one row where the drag asks, and drags
// to the cell now under the pointer. Tick faster to scroll faster. If the
// press is no longer on the active screen, the gesture is reset and ok is
// false: the caller stops its timer and leaves the selection.
func (g *Selection) AutoscrollTick(t *terminal.Terminal, tick AutoscrollTick) (_ screen.Selection, ok bool) {
	if g.count == 0 {
		assert(g.autoscroll == AutoscrollNone)
		return screen.Selection{}, false
	}
	var delta int
	switch g.autoscroll {
	case AutoscrollUp:
		delta = -1
	case AutoscrollDown:
		delta = 1
	default:
		return screen.Selection{}, false
	}
	if g.clickPin(t.Screens) == nil {
		g.Reset(t)
		return screen.Selection{}, false
	}

	t.ScrollDelta(delta)

	pin, ok := t.Screen().Pages.Pin(point.Point{Tag: point.Viewport, Coordinate: tick.Viewport})
	if !ok {
		return screen.Selection{}, false
	}
	return g.Drag(t, Drag{
		Pin: pin, X: tick.X, Y: tick.Y, Rectangle: tick.Rectangle,
		WordBoundaries: tick.WordBoundaries, Geometry: tick.Geometry,
	})
}

// DeepPress is a press with force on a pressure-sensitive trackpad, such as
// force click on macOS, while the pointer is already pressed. It is not a
// button, nor a click of the count.
type DeepPress struct {
	// WordBoundaries are the codepoints between words.
	WordBoundaries []uint32
}

// DeepPress selects the word under the press, as the text selection of the
// system, and ends the gesture: moving while still pressed does not drag.
// ok is false if the press is no longer valid.
func (g *Selection) DeepPress(t *terminal.Terminal, p DeepPress) (_ screen.Selection, ok bool) {
	click := g.clickPin(t.Screens)
	if click == nil {
		return screen.Selection{}, false
	}
	sel, ok := t.Screen().SelectWord(*click, p.WordBoundaries)

	g.count = 0
	g.time = time.Time{}
	g.behavior = Cell
	g.dragged = true
	g.autoscroll = AutoscrollNone
	g.untrackPin(t)
	return sel, ok
}

// Release is a release of the pointer.
type Release struct {
	// Pin is the cell, if the position is on one.
	Pin *pagelist.Pin
}

// Release ends dragging and autoscroll. It keeps the count and the time, so
// that the next press can be a double or triple click; use Reset to cancel.
// Without a pin the pointer is taken to have moved away.
func (g *Selection) Release(t *terminal.Terminal, r Release) {
	if g.count == 0 {
		assert(g.autoscroll == AutoscrollNone)
		return
	}
	// A press that is no longer valid counts as a drag, so that callers do
	// not act on a click on another or a new screen.
	if click := g.clickPin(t.Screens); r.Pin == nil || click == nil || !r.Pin.Eql(*click) {
		g.dragged = true
	}
	g.autoscroll = AutoscrollNone
}

func (g *Selection) pressInitial(t *terminal.Terminal, p Press) {
	assert(g.pin == nil)
	s := t.Screens
	g.pin = s.Active().Pages.TrackPin(p.Pin)
	g.screen = s.ActiveKey()
	g.generation = s.Generation(g.screen)
	g.count = 1
	g.behavior = p.behaviors()[0]
	g.x, g.y = p.X, p.Y
	g.time = p.Time
	g.dragged = false
	g.autoscroll = AutoscrollNone
}

// pressRepeat continues the clicks. If it can not, it forgets the gesture
// and returns false.
func (g *Selection) pressRepeat(t *terminal.Terminal, p Press) bool {
	s := t.Screens
	// Too late, too far, or on another screen or a new one.
	if p.Time.IsZero() || g.time.IsZero() || p.Time.Before(g.time) || p.Time.Sub(g.time) > p.RepeatInterval ||
		distance(p.X-g.x, p.Y-g.y) > p.MaxDistance ||
		g.screen != s.ActiveKey() || s.Generation(g.screen) != g.generation {
		g.count = 0
		g.behavior = Cell
		g.untrackPin(t)
		return false
	}
	g.time = p.Time
	g.dragged = false
	g.autoscroll = AutoscrollNone
	g.count = min(g.count+1, 3)
	g.behavior = p.behaviors()[g.count-1]
	return true
}

// distance is computed as in the source, which may overflow to infinity where
// math.Hypot would not. The conversions keep the products from fusing.
func distance(dx, dy float64) float64 {
	return math.Sqrt(float64(dx*dx) + float64(dy*dy))
}

func assert(ok bool) {
	if !ok {
		panic("gesture: assertion failed")
	}
}

// pixel converts a position to a pixel. Negative and NaN are 0, as dragging
// left of the surface; too large ones are clamped.
func pixel(v float64) uint32 {
	switch {
	case v != v || v <= 0:
		return 0
	case v >= math.MaxUint32:
		return math.MaxUint32
	}
	return uint32(v)
}

func (g *Selection) pressSelection(s *screen.Screen, p Press) (screen.Selection, bool) {
	switch g.behavior {
	case Word:
		return s.SelectWord(p.Pin, p.WordBoundaries)
	case Line:
		return s.SelectLine(defaultLine(p.Pin))
	case Output:
		return s.SelectOutput(p.Pin)
	}
	return screen.Selection{}, false
}

// defaultLine are the default options of SelectLine in the source.
func defaultLine(pin pagelist.Pin) screen.SelectLine {
	return screen.SelectLine{Pin: pin, Whitespace: screen.DefaultLineWhitespace, SemanticBoundary: true}
}

// dragSelection is the selection by cell between the press and the drag,
// with their x in pixels.
//
// Normal selections: from left to right, the pressed cell is in if it was
// pressed left of its threshold and the drag is right of it, and the cell
// under the pointer is in if the drag is right of its threshold. From right
// to left it is the other way around. Rectangles are the same with columns
// instead of cells.
func dragSelection(click, drag pagelist.Pin, clickX, dragX uint32, rect bool, geo Geometry) (screen.Selection, bool) {
	if geo.Columns == 0 || geo.CellWidth == 0 {
		return screen.Selection{}, false
	}

	// A cell is in if its threshold lies between start and end: 60% of the
	// width, which felt good.
	threshold := uint32(math.Round(float64(geo.CellWidth) * 0.6))

	// Positions are clamped to the grid.
	span := uint64(geo.Columns) * uint64(geo.CellWidth)
	maxX := uint32(min(span, math.MaxUint32) - 1)
	dragFrac := min(maxX, subSat(dragX, geo.PaddingLeft)) % geo.CellWidth
	clickFrac := min(maxX, subSat(clickX, geo.PaddingLeft)) % geo.CellWidth

	same := drag.Eql(click)

	var endBeforeStart bool
	switch {
	case same:
		endBeforeStart = dragFrac < clickFrac
	case rect:
		// Only x counts.
		endBeforeStart = drag.X < click.X || drag.X == click.X && dragFrac < clickFrac
	default:
		endBeforeStart = drag.Before(click)
	}

	var includeClick, includeDrag bool
	if endBeforeStart {
		includeClick = clickFrac >= threshold
		includeDrag = dragFrac < threshold
	} else {
		includeClick = clickFrac < threshold
		includeDrag = dragFrac >= threshold
	}

	// A cell that is not in is replaced by its neighbor toward the other end.
	toward := func(p pagelist.Pin, left bool) pagelist.Pin {
		switch {
		case rect && left:
			return p.LeftClamp(1)
		case rect:
			return p.RightClamp(1)
		case left:
			if q, ok := p.LeftWrap(1); ok {
				return q
			}
		default:
			if q, ok := p.RightWrap(1); ok {
				return q
			}
		}
		return p
	}
	start, end := click, drag
	if !includeClick {
		start = toward(click, endBeforeStart)
	}
	if !includeDrag {
		end = toward(drag, !endBeforeStart)
	}

	// Nothing is selected if the pressed cell is not in and the ends meet
	// on it, or the cell under the pointer is not in and the ends meet on
	// it; for rectangles, columns are compared.
	if !includeClick && (same || rect && click.X == drag.X || end.Eql(click) || rect && end.X == click.X) ||
		!includeDrag && (start.Eql(drag) || rect && start.X == drag.X) {
		return screen.Selection{}, false
	}

	// The source would like to clamp the selection to the written rows.
	return screen.NewSelection(start, end, rect), true
}

func subSat(a, b uint32) uint32 {
	if b > a {
		return 0
	}
	return a - b
}

// dragSelectionWord is the selection by word of a double click drag.
func dragSelectionWord(s *screen.Screen, click, drag pagelist.Pin, boundaries []uint32) (screen.Selection, bool) {
	// The words nearest to the press and to the pointer.
	first, ok := s.SelectWordBetween(click, drag, boundaries)
	if !ok {
		return screen.Selection{}, false
	}
	current, ok := s.SelectWordBetween(drag, click, boundaries)
	if !ok {
		return screen.Selection{}, false
	}
	if drag.Before(click) {
		return screen.NewSelection(current.Start(), first.End(), false), true
	}
	return screen.NewSelection(first.Start(), current.End(), false), true
}

// dragSelectionLine is the selection by line of a triple click drag. Blank
// lines are selected too, so that the selection does not vanish.
func dragSelectionLine(s *screen.Screen, click, drag pagelist.Pin) (screen.Selection, bool) {
	line := func(p pagelist.Pin) (screen.Selection, bool) {
		if sel, ok := s.SelectLine(defaultLine(p)); ok {
			return sel, true
		}
		o := defaultLine(p)
		o.Whitespace = nil
		return s.SelectLine(o)
	}
	current, ok := line(drag)
	if !ok {
		return screen.Selection{}, false
	}
	sel, ok := line(click)
	if !ok {
		return screen.Selection{}, false
	}
	if drag.Before(click) {
		*sel.StartPtr() = current.Start()
	} else {
		*sel.EndPtr() = current.End()
	}
	return sel, true
}

// dragSelectionOutput extends the output under the press to the output under
// the pointer; off output it stays the output of the press.
func dragSelectionOutput(s *screen.Screen, click, drag pagelist.Pin) (screen.Selection, bool) {
	sel, ok := s.SelectOutput(click)
	if !ok {
		return screen.Selection{}, false
	}
	current, ok := s.SelectOutput(drag)
	if !ok {
		return sel, true
	}
	if drag.Before(click) {
		*sel.StartPtr() = current.Start()
	} else {
		*sel.EndPtr() = current.End()
	}
	return sel, true
}

func (g *Selection) untrackPin(t *terminal.Terminal) {
	pin := g.pin
	if pin == nil {
		return
	}
	g.pin = nil
	// A new generation or no screen: the pin is already gone.
	s := t.Screens
	if s.Generation(g.screen) != g.generation {
		return
	}
	if sc := s.Get(g.screen); sc != nil {
		sc.Pages.UntrackPin(pin)
	}
}
