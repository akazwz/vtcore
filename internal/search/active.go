// Ported from Ghostty src/terminal/search/active.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

import "github.com/akazwz/vtcore/internal/pagelist"

// Active searches for a substring within the active area of a PageList.
type Active struct {
	window slidingWindow
}

// NewActive initializes an active area search for needle.
func NewActive(needle string) *Active {
	return &Active{window: newSlidingWindow(dirForward, needle)}
}

// Update copies the pages of the active area into the search window. It
// returns the first of them, or nil if the search is inactive.
//
// The window searches forward, so the pages go in the order of the list. The
// first page can have rows of the history: the history search starts at it
// and skips matches that start in it, so this search has the matches that
// start in that page or later, and the history search those that start
// before.
func (a *Active) Update(list *pagelist.List) *pagelist.Node {
	a.window.clearAndRetainCapacity()

	if len(a.window.needle) == 0 {
		return nil
	}

	first := list.Last()
	for rem := list.Rows(); rem > first.Rows(); first = first.Prev() {
		rem -= first.Rows()
	}
	for n := first; n != nil; n = n.Next() {
		a.window.append(n)
	}
	return first
}

// Next returns the next match in the active area.
func (a *Active) Next() (pagelist.FlatHighlight, bool) {
	return a.window.next()
}
