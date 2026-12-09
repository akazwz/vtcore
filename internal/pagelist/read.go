package pagelist

import (
	"weak"

	"github.com/akazwz/vtcore/internal/page"
)

// readCache keeps the last compressed pages that were decompressed for reading,
// so that reading a page row by row decompresses it once and does not
// decompress it for good. A whole scrollback is read with the memory of two
// pages.
//
// Two, because readers look at a row and the one above or below it, which can
// be in another page. A copy stays valid while it is one of the last two.
//
// The copies are weak: the garbage collector frees them once no reader uses
// them, so a list that is not read holds no decompressed memory.
type readCache struct {
	// slots are the copies, the most recently used first.
	slots [2]readSlot

	// generation changes when the memory of a copy is used for another.
	generation uint64
}

type readSlot struct {
	node *Node
	// encoded is the compressed contents that the copy was made of. The node
	// can be decompressed, changed and compressed again meanwhile; holding the
	// old contents keeps their address from being reused.
	encoded []byte
	page    weak.Pointer[page.Page]
}

// page returns a copy of a compressed page.
func (c *readCache) page(n *Node) *page.Page {
	for i := range c.slots {
		s := c.slots[i]
		if s.node != n || !sameBytes(s.encoded, n.encoded) {
			continue
		}
		if pg := s.page.Value(); pg != nil {
			copy(c.slots[1:i+1], c.slots[:i])
			c.slots[0] = s
			return pg
		}
	}

	// Use the memory of the least recently used copy.
	last := len(c.slots) - 1
	pg := c.slots[last].page.Value()
	if pg == nil {
		pg = new(page.Page)
	}
	if err := n.page.RestoreCloneInto(n.encoded, pg); err != nil {
		panic("pagelist: cloning a compressed page: " + err.Error())
	}
	copy(c.slots[1:], c.slots[:last])
	c.slots[0] = readSlot{node: n, encoded: n.encoded, page: weak.Make(pg)}
	c.generation++
	return pg
}

// ReadGeneration changes when a page that [Node.PagePreservingState] returned
// can have been replaced by another. A reader that keeps one while others read
// can check this instead of asking for the page again.
func (n *Node) ReadGeneration() uint64 { return n.list.reads.generation }

func sameBytes(a, b []byte) bool {
	return len(a) == len(b) && len(a) > 0 && &a[0] == &b[0]
}
