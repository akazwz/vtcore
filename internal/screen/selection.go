// Ported from Ghostty src/terminal/Selection.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// Selection is a selected range of a screen. The start can be after the end.
//
// An untracked selection is only valid until the screen changes. A tracked one
// stays valid.
type Selection struct {
	start, end *pagelist.Pin   // if it is tracked
	untracked  [2]pagelist.Pin // otherwise

	// Rectangle selects the columns between start and end in every row.
	Rectangle bool
}

// NewSelection returns an untracked selection.
func NewSelection(start, end pagelist.Pin, rectangle bool) Selection {
	return Selection{untracked: [2]pagelist.Pin{start, end}, Rectangle: rectangle}
}

// Untrack untracks the pins, if the selection is tracked.
func (s Selection) Untrack(sc *Screen) {
	if s.Tracked() {
		sc.Pages.UntrackPin(s.start)
		sc.Pages.UntrackPin(s.end)
	}
}

// Eql reports whether the selections are equal.
func (s Selection) Eql(o Selection) bool {
	return s.Start().Eql(o.Start()) && s.End().Eql(o.End()) && s.Rectangle == o.Rectangle
}

// StartPtr returns the start, to change it.
func (s *Selection) StartPtr() *pagelist.Pin {
	if s.Tracked() {
		return s.start
	}
	return &s.untracked[0]
}

// EndPtr returns the end, to change it.
func (s *Selection) EndPtr() *pagelist.Pin {
	if s.Tracked() {
		return s.end
	}
	return &s.untracked[1]
}

// Start returns the start, which can be after the end.
func (s Selection) Start() pagelist.Pin { return *s.StartPtr() }

// End returns the end.
func (s Selection) End() pagelist.Pin { return *s.EndPtr() }

// Tracked reports whether the selection is tracked.
func (s *Selection) Tracked() bool { return s.start != nil }

// Track returns a tracked copy of an untracked selection.
func (s Selection) Track(sc *Screen) Selection {
	assert(!s.Tracked())
	return Selection{
		start:     sc.Pages.TrackPin(s.untracked[0]),
		end:       sc.Pages.TrackPin(s.untracked[1]),
		Rectangle: s.Rectangle,
	}
}

// Order is the order of the start and the end.
type Order uint8

const (
	// Forward is from the top left to the bottom right.
	Forward Order = iota
	// Reverse is from the bottom right to the top left.
	Reverse
	// MirroredForward is a rectangle from the top right to the bottom left.
	MirroredForward
	// MirroredReverse is a rectangle from the bottom left to the top right.
	MirroredReverse
)

// screenPoint returns the position of a pin in the screen.
func screenPoint(sc *Screen, p pagelist.Pin) point.Coordinate {
	return must(sc.Pages.PointFromPin(point.Screen, p)).Coordinate
}

// Order returns the order of the start and the end. This traverses the pages.
func (s Selection) Order(sc *Screen) Order {
	a, b := screenPoint(sc, s.Start()), screenPoint(sc, s.End())
	if s.Rectangle {
		switch {
		case a.Y > b.Y && a.X >= b.X, a.Y >= b.Y && a.X > b.X:
			return Reverse
		case a.Y > b.Y && a.X < b.X:
			return MirroredReverse
		case a.Y < b.Y && a.X > b.X:
			return MirroredForward
		}
		return Forward
	}
	if a.Y < b.Y || a.Y == b.Y && a.X <= b.X {
		return Forward
	}
	return Reverse
}

// withX returns a pin with a column of the row, at most the last one.
func withX(p pagelist.Pin, x int) pagelist.Pin {
	p.X = min(x, p.Node.Cols()-1)
	return p
}

// lastX returns the pin of the last column.
func lastX(p pagelist.Pin) pagelist.Pin { return withX(p, p.Node.Cols()-1) }

// TopLeft returns the top left cell.
func (s Selection) TopLeft(sc *Screen) pagelist.Pin {
	switch s.Order(sc) {
	case Forward:
		return s.Start()
	case Reverse:
		return s.End()
	case MirroredForward:
		return withX(s.Start(), s.End().X)
	}
	return withX(s.End(), s.Start().X)
}

// BottomRight returns the bottom right cell.
func (s Selection) BottomRight(sc *Screen) pagelist.Pin {
	switch s.Order(sc) {
	case Forward:
		return s.End()
	case Reverse:
		return s.Start()
	case MirroredForward:
		return withX(s.End(), s.Start().X)
	}
	return withX(s.Start(), s.End().X)
}

// Ordered returns an untracked selection in an order. Orders other than Reverse
// are Forward, unless the selection already has that order.
func (s Selection) Ordered(sc *Screen, o Order) Selection {
	if s.Order(sc) == o {
		return NewSelection(s.Start(), s.End(), s.Rectangle)
	}
	tl, br := s.TopLeft(sc), s.BottomRight(sc)
	if o == Reverse {
		tl, br = br, tl
	}
	return NewSelection(tl, br, s.Rectangle)
}

// Contains reports whether a cell is in the selection. This traverses the pages.
func (s Selection) Contains(sc *Screen, pin pagelist.Pin) bool {
	tl := screenPoint(sc, s.TopLeft(sc))
	br := screenPoint(sc, s.BottomRight(sc))
	p := screenPoint(sc, pin)

	switch {
	case s.Rectangle:
		return p.Y >= tl.Y && p.Y <= br.Y && p.X >= tl.X && p.X <= br.X
	case tl.Y == br.Y:
		return p.Y == tl.Y && p.X >= tl.X && p.X <= br.X
	case p.Y == tl.Y:
		return p.X >= tl.X
	case p.Y == br.Y:
		return p.X <= br.X
	}
	return p.Y > tl.Y && p.Y < br.Y
}

// ContainedRow returns the part of the selection in the row of a pin. ok is
// false if there is none. This traverses the pages, see
// [Selection.ContainedRowCached].
func (s Selection) ContainedRow(sc *Screen, pin pagelist.Pin) (_ Selection, ok bool) {
	tl, br := s.TopLeft(sc), s.BottomRight(sc)
	return s.ContainedRowCached(tl, br, pin,
		screenPoint(sc, tl), screenPoint(sc, br), screenPoint(sc, pin))
}

// ContainedRowCached is [Selection.ContainedRow] with the top left, the bottom
// right, and their positions and the one of the row in the screen.
func (s Selection) ContainedRowCached(tlPin, brPin, pin pagelist.Pin, tl, br, p point.Coordinate) (_ Selection, ok bool) {
	if p.Y < tl.Y || p.Y > br.Y {
		return Selection{}, false
	}
	if s.Rectangle {
		return NewSelection(withX(pin, tl.X), withX(pin, br.X), true), true
	}
	start, end := withX(pin, 0), lastX(pin)
	if p.Y == tl.Y {
		start = tlPin
	}
	if p.Y == br.Y {
		end = brPin
	}
	return NewSelection(start, end, false), true
}

// Adjustment is a change of the end of a selection.
type Adjustment uint8

// Adjustments.
const (
	AdjustLeft Adjustment = iota
	AdjustRight
	AdjustUp
	AdjustDown
	AdjustHome
	AdjustEnd
	AdjustPageUp
	AdjustPageDown
	AdjustBeginningOfLine
	AdjustEndOfLine
)

// Adjust moves the end, whether it is before or after the start: it is where
// the mouse was last.
func (s *Selection) Adjust(sc *Screen, a Adjustment) {
	end := s.EndPtr()
	move := func(p pagelist.Pin, ok bool, otherwise Adjustment) {
		if ok {
			*end = p
		} else {
			s.Adjust(sc, otherwise)
		}
	}

	switch a {
	case AdjustUp:
		p, ok := end.Up(1)
		move(p, ok, AdjustBeginningOfLine)

	case AdjustDown:
		// The next row with text.
		p, ok := end.Down(1)
		for ok && !page.HasTextAny(p.ReadCells()) {
			p, ok = p.Down(1)
		}
		move(p, ok, AdjustEndOfLine)

	case AdjustLeft, AdjustRight:
		// The next cell with text.
		d := pagelist.LeftUp
		if a == AdjustRight {
			d = pagelist.RightDown
		}
		it := end.CellIterator(d, pagelist.Pin{})
		it.Next()
		for p, ok := it.Next(); ok; p, ok = it.Next() {
			if p.ReadCell().HasText() {
				*end = p
				return
			}
		}

	case AdjustPageUp:
		p, ok := end.Up(sc.Pages.Rows())
		move(p, ok, AdjustHome)

	case AdjustPageDown:
		p, ok := end.Down(sc.Pages.Rows())
		move(p, ok, AdjustEnd)

	case AdjustHome:
		*end = must(sc.Pages.Pin(point.Screen.At(0, 0)))

	case AdjustEnd:
		// The last row with text.
		it := sc.Pages.RowIterator(pagelist.LeftUp, point.Screen.At(0, 0), nil)
		for p, ok := it.Next(); ok; p, ok = it.Next() {
			if cells := p.ReadCells(); page.HasTextAny(cells) {
				p.X = len(cells) - 1
				*end = p
				return
			}
		}

	case AdjustBeginningOfLine:
		end.X = 0

	case AdjustEndOfLine:
		end.X = end.Node.Cols() - 1
	}
}
