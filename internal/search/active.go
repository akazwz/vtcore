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

// Update copies the active area pages (plus any soft-wrapped overlap) into the
// search window. It returns the first page (in reverse order) covered by the
// active area, or nil if the search is inactive or the list is empty.
func (a *Active) Update(list *pagelist.List) *pagelist.Node {
	a.window.clearAndRetainCapacity()

	if len(a.window.needle) == 0 {
		return nil
	}

	rem := list.Rows()
	node := list.Last()
	var lastNode *pagelist.Node
	for node != nil {
		a.window.append(node)
		lastNode = node

		if rem <= node.Rows() {
			node = node.Prev()
			break
		}
		rem -= node.Rows()
		node = node.Prev()
	}

	for node != nil {
		appended, ok := a.window.appendIfWrapped(node)
		if !ok {
			break
		}
		if appended.contentLen >= len(a.window.needle)-1 {
			break
		}
		node = node.Prev()
	}

	return lastNode
}

// Next returns the next match in the active area.
func (a *Active) Next() (pagelist.FlatHighlight, bool) {
	return a.window.next()
}
