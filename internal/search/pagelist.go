// Ported from Ghostty src/terminal/search/pagelist.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

import "github.com/akazwz/vtcore/internal/pagelist"

// PageList searches for a substring in reverse order through a PageList
// starting from a given node.
type PageList struct {
	list   *pagelist.List
	window slidingWindow
	pin    *pagelist.Pin
}

// NewPageList initializes a reverse PageList search starting at start and feeds
// the initial page. Call Close before discarding to untrack the frontier pin.
func NewPageList(needle string, list *pagelist.List, start *pagelist.Node) *PageList {
	pin := list.TrackPin(pagelist.Pin{
		Node: start,
		Y:    start.Rows() - 1,
		X:    start.Cols() - 1,
	})
	w := newSlidingWindow(dirReverse, needle)
	w.append(start)
	return &PageList{
		list:   list,
		window: w,
		pin:    pin,
	}
}

// Close untracks the frontier pin from the PageList (corresponds to deinit).
func (p *PageList) Close() {
	if p.pin != nil {
		p.list.UntrackPin(p.pin)
		p.pin = nil
	}
}

// closeListInvalid drops the pin reference without touching a destroyed list.
func (p *PageList) closeListInvalid() {
	p.pin = nil
}

// Next returns the next match in the already-fed pages without accessing the
// PageList.
func (p *PageList) Next() (pagelist.FlatHighlight, bool) {
	return p.window.next()
}

// Feed loads enough earlier pages from the PageList to cover at least one
// needle length. It returns false when there are no more pages to feed.
func (p *PageList) Feed() bool {
	if p.pin == nil || p.pin.Garbage {
		return false
	}

	rem := len(p.window.needle)
	for node := p.pin.Node.Prev(); node != nil; node = node.Prev() {
		appended := p.window.append(node)
		if appended.contentLen >= rem {
			rem = 0
		} else {
			rem -= appended.contentLen
		}

		p.pin.Node = node
		p.pin.Y = node.Rows() - 1
		p.pin.X = node.Cols() - 1
		p.pin.Garbage = false

		if rem == 0 {
			break
		}
	}

	return rem < len(p.window.needle)
}
