// Ported from Ghostty src/terminal/formatter.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package formatter

import (
	"sort"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// PinMap has the pin of every byte of an output. It has a coordinate for every
// byte, and the few nodes separately.
type PinMap struct {
	points []point.Coordinate
	nodes  []nodeRun
}

// nodeRun is the node of the bytes from an offset up to the next run.
type nodeRun struct {
	offset int
	node   *pagelist.Node
}

// Len returns the number of bytes.
func (m *PinMap) Len() int { return len(m.points) }

// Clear removes everything and keeps the memory.
func (m *PinMap) Clear() {
	m.points = m.points[:0]
	clear(m.nodes)
	m.nodes = m.nodes[:0]
}

// setNode sets the node of the bytes that are added next.
func (m *PinMap) setNode(n *pagelist.Node) {
	if i := len(m.nodes) - 1; i >= 0 && m.nodes[i].node == n {
		return
	}
	m.nodes = append(m.nodes, nodeRun{len(m.points), n})
}

// Append adds n bytes of a pin.
func (m *PinMap) Append(p pagelist.Pin, n int) {
	if n == 0 {
		return
	}
	m.setNode(p.Node)
	for range n {
		m.points = append(m.points, point.Coordinate{X: p.X, Y: p.Y})
	}
}

// At returns the pin of the byte at an offset. ok is false if there is none.
func (m *PinMap) At(offset int) (_ pagelist.Pin, ok bool) {
	if offset < 0 || offset >= len(m.points) {
		return pagelist.Pin{}, false
	}
	n, ok := m.node(offset)
	c := m.points[offset]
	return pagelist.Pin{Node: n, X: c.X, Y: c.Y}, ok
}

func (m *PinMap) node(offset int) (_ *pagelist.Node, ok bool) {
	i := sort.Search(len(m.nodes), func(i int) bool { return m.nodes[i].offset > offset })
	if i == 0 {
		return nil, false
	}
	return m.nodes[i-1].node, true
}

// Last returns the last pin. ok is false if there is none.
func (m *PinMap) Last() (_ pagelist.Pin, ok bool) { return m.At(len(m.points) - 1) }

// ListFormatter formats the pages of a list. Use [NewList].
type ListFormatter struct {
	List    *pagelist.List
	Options Options

	// TopLeft and BottomRight are the range, inclusive. They must be in this
	// order.
	TopLeft, BottomRight pagelist.Pin

	// Rectangle uses the columns of both for every row.
	Rectangle bool

	// PinMap gets the pin of every byte, if it is not nil.
	PinMap *PinMap
}

// NewList returns a formatter for a whole list.
func NewList(l *pagelist.List, o Options) ListFormatter {
	br, _ := l.BottomRight(point.Screen)
	return ListFormatter{List: l, Options: o, TopLeft: l.TopLeft(point.Screen), BottomRight: br}
}

// Append appends the formatted rows to b.
func (f ListFormatter) Append(b []byte) []byte {
	tl, br := f.TopLeft, f.BottomRight

	// If the end is a spacer head, move it to the wide character, which can be
	// in another page.
	if f.Options.Unwrap && !f.Rectangle && br.ReadCell().Wide() == page.SpacerHead {
		if p, ok := br.RightWrap(1); ok {
			br = p
		}
	}

	var state TrailingState
	pages := false
	it := tl.PageIterator(pagelist.RightDown, br)
	for c, ok := it.Next(); ok; c, ok = it.Next() {
		assert(c.Start < c.End)
		pages = true
		pf := NewPage(c.Node.PagePreservingState(), f.Options)
		pf.StartY, pf.EndY = c.Start, c.End-1
		pf.Trailing = state
		pf.Rectangle = f.Rectangle
		if f.Rectangle || c.Node == tl.Node {
			pf.StartX = tl.X
		}
		if f.Rectangle || c.Node == br.Node {
			pf.EndX = br.X
		}
		if f.PinMap != nil {
			f.PinMap.setNode(c.Node)
			pf.Points = &f.PinMap.points
			pf.Base = len(f.PinMap.points)
		}
		b, state = pf.Append(b)
	}

	// Without trimming, VT keeps the blank rows at the end. Without them the
	// output would scroll less.
	if f.Options.Format != VT || f.Options.Trim || !pages || state.Rows <= 1 {
		return b
	}
	n := state.Rows - 1 // the last row has no line end
	for i := range n {
		b = append(b, "\r\n"...)
		if f.PinMap == nil {
			continue
		}
		// A line end belongs to the row that it ends. The first one is at the
		// end of the last row with text.
		p, ok := br.Up(n - i)
		if !ok {
			p = tl
		}
		if i > 0 {
			p.X = 0
		} else if last, ok := f.PinMap.Last(); ok {
			p = last
		}
		f.PinMap.Append(p, 2)
	}
	return b
}
