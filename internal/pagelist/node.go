// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"github.com/akazwz/vtcore/internal/page"
)

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("pagelist: assertion failed")
	}
}

// Node is a page in a [List].
//
// A list can reuse a node for another page, so a node that is kept outside of
// it must be compared together with its serial, see [List.NodeIsValid].
type Node struct {
	prev, next *Node

	// list is the list that made the node.
	list *List

	// page is nil once the node is destroyed, so that using it panics.
	page *page.Page

	// encoded is the compressed contents. If it is not nil, the contents of
	// page are discarded.
	encoded []byte

	serial uint64

	// pooled pages count as a page of the standard size, whatever their layout
	// is. This does not follow from the layout: a compacted page is not
	// pooled.
	pooled bool
}

// Prev returns the node above, or nil.
func (n *Node) Prev() *Node { return n.prev }

// Next returns the node below, or nil.
func (n *Node) Next() *Node { return n.next }

// Serial returns the generation of the page. It changes when coordinates in
// the page change their meaning.
func (n *Node) Serial() uint64 { return n.serial }

// Page returns the page to change it. This decompresses it for good. To read
// it use [Node.PagePreservingState], and for the size and the capacity the
// other methods, which do not.
func (n *Node) Page() *page.Page {
	if n.encoded != nil {
		n.restore()
	}
	return n.page
}

// PageIfResident returns the page, or nil if it is compressed.
func (n *Node) PageIfResident() *page.Page {
	if n.encoded != nil {
		return nil
	}
	return n.page
}

// PagePreservingState returns the page to read it. A compressed page stays
// compressed: this returns a decompressed copy, in memory that the list reuses.
// The copy must not be changed. It is only valid until the list changes, or
// until two other compressed pages of the list are read (see [readCache]).
func (n *Node) PagePreservingState() *page.Page {
	if n.encoded == nil {
		return n.page
	}
	return n.list.reads.page(n)
}

// Compressed reports whether the page is compressed.
func (n *Node) Compressed() bool { return n.encoded != nil }

// Rows returns the number of rows.
func (n *Node) Rows() int { return int(n.page.Size.Rows) }

// Cols returns the number of columns.
func (n *Node) Cols() int { return int(n.page.Size.Cols) }

// Capacity returns the capacity of the page.
func (n *Node) Capacity() page.Capacity { return n.page.Capacity() }

// restore decompresses the page. The encoded data is only made by us and never
// changes, so an error is a bug.
func (n *Node) restore() {
	if err := n.page.Restore(n.encoded); err != nil {
		panic("pagelist: restoring a compressed page: " + err.Error())
	}
	n.encoded = nil
}

// discard drops the compressed contents. The page must be recycled or
// destroyed next.
func (n *Node) discard() *page.Page {
	n.encoded = nil
	return n.page
}

// rowsCap is the number of rows the page has room for.
func (n *Node) rowsCap() int { return int(n.page.Capacity().Rows) }

// size is the number of bytes that the page counts for.
func (n *Node) size() int {
	if n.pooled {
		return stdPageSize()
	}
	return n.page.TotalSize()
}

// nodeList is a linked list of nodes.
type nodeList struct{ first, last *Node }

func (l *nodeList) append(n *Node) {
	if l.last == nil {
		l.first, l.last = n, n
		return
	}
	l.insertAfter(l.last, n)
}

func (l *nodeList) prepend(n *Node) {
	if l.first == nil {
		l.first, l.last = n, n
		return
	}
	l.insertBefore(l.first, n)
}

func (l *nodeList) insertAfter(at, n *Node) {
	n.prev, n.next = at, at.next
	if at.next == nil {
		l.last = n
	} else {
		at.next.prev = n
	}
	at.next = n
}

func (l *nodeList) insertBefore(at, n *Node) {
	n.prev, n.next = at.prev, at
	if at.prev == nil {
		l.first = n
	} else {
		at.prev.next = n
	}
	at.prev = n
}

func (l *nodeList) remove(n *Node) {
	if n.prev == nil {
		l.first = n.next
	} else {
		n.prev.next = n.next
	}
	if n.next == nil {
		l.last = n.prev
	} else {
		n.next.prev = n.prev
	}
	n.prev, n.next = nil, nil
}

// pool creates and destroys pages. It keeps the memory of a few of them for
// reuse.
type pool struct{ free []*page.Page }

// poolLimit is how many pages are kept. The source allocates as many in
// advance, which costs only address space there.
const poolLimit = 4

// create returns a page of a list without rows.
func (p *pool) create(l *List, c page.Capacity, exactSize bool) *Node {
	size := page.NewLayout(c).TotalSize
	assert(size <= maxPageSize)
	n := &Node{list: l, pooled: !exactSize && size <= stdPageSize()}
	if last := len(p.free) - 1; n.pooled && last >= 0 {
		n.page = p.free[last]
		p.free[last] = nil
		p.free = p.free[:last]
		n.page.Recycle(c)
	} else {
		n.page = page.New(c)
	}
	n.page.Size.Rows = 0
	return n
}

// destroyMode says what happens with the memory of a pooled page.
type destroyMode uint8

const (
	// reclaim leaves it to the garbage collector.
	reclaim destroyMode = iota
	// retain keeps it, if another page is expected soon.
	retain
)

// destroy destroys a node that is not in a list anymore.
func (p *pool) destroy(n *Node, mode destroyMode) {
	if mode == retain && n.pooled && n.encoded == nil && len(p.free) < poolLimit {
		p.free = append(p.free, n.page)
	}
	*n = Node{}
}
