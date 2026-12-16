// Ported from Ghostty src/terminal/PageList.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"slices"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
)

// An allocation of graphemes or strings does not span two words of the bitmap, so
// what fits in a page may not fit when it is copied in another order.

var marks = slices.Repeat([]uint32{0x301}, 64)

func setMarks(t *testing.T, pg *page.Page, x, y, n int) {
	t.Helper()
	row, cell := pg.RowAndCell(x, y)
	*cell = page.NewCell('a')
	noErr(t, pg.SetGraphemes(row, x, marks[:n]))
}

// growGraphemes increases the room for graphemes of a page to n bytes.
func growGraphemes(t *testing.T, s *List, n *Node, bytes int) *Node {
	t.Helper()
	for int(n.Page().Capacity().GraphemeBytes) < bytes {
		n = noErr2(s.IncreaseCapacity(n, GraphemeBytes))
	}
	expectEq(t, n.Page().Capacity().GraphemeBytes, bytes)
	return n
}

// Chunks of the cells are 13 16 13 16 13 16 13 16 12, together both words. The
// ones of 16 are written first and fill the first word.
var (
	packLens  = []int{52, 64, 52, 64, 52, 64, 52, 64, 48}
	packOrder = []int{1, 3, 5, 7, 0, 2, 4, 6, 8}
)

func packedList(t *testing.T) *List {
	t.Helper()
	s := newList(t, Options{Cols: 10, Rows: 2, MaxSize: new(0)})
	n := growGraphemes(t, s, s.pages.first, 2048)
	for _, x := range packOrder {
		setMarks(t, n.Page(), x, 0, packLens[x])
	}
	return s
}

func expectPacked(t *testing.T, s *List) {
	t.Helper()
	expect(t, s.pages.first.Page().Capacity().GraphemeBytes > 2048)
	for x, n := range packLens {
		expectSlice(t, must(s.Pin(point.Active.At(x, 0))).Grapheme(), marks[:n])
	}
}

// zig: terminal/PageList.zig: PageList increaseCapacity when graphemes pack worse in row order
func TestIncreaseCapacityWhenGraphemesPackWorseInRowOrder(t *testing.T) {
	s := packedList(t)
	before := s.pages.first.Page().Capacity().Styles
	n := noErr2(s.IncreaseCapacity(s.pages.first, Styles))
	expect(t, n.Page().Capacity().Styles > before)
	expectPacked(t, s)
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more cols when graphemes pack worse in row order
func TestResizeNoReflowMoreColsWhenGraphemesPackWorseInRowOrder(t *testing.T) {
	s := packedList(t)
	expect(t, s.pages.first.Page().Capacity().Cols < 300)
	s.Resize(Resize{Cols: 300, NoReflow: true})
	expectEq(t, s.cols, 300)
	expectEq(t, s.totalRows, 2)
	expect(t, s.pages.first == s.pages.last)
	expectPacked(t, s)
}

// zig: terminal/PageList.zig: PageList resize (no reflow) more cols when a later row fails to clone
func TestResizeNoReflowMoreColsWhenALaterRowFailsToClone(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 2, MaxSize: new(0)})
	n := growGraphemes(t, s, s.pages.first, 2048)
	for _, x := range packOrder[:8] {
		setMarks(t, n.Page(), x, 1, packLens[x])
	}
	setMarks(t, n.Page(), 0, 0, 48)

	s.Resize(Resize{Cols: 300, NoReflow: true})
	expectEq(t, s.totalRows, 2)
	count := 0
	for n := s.pages.first; n != nil; n = n.next {
		count += n.Page().GraphemeCount()
	}
	expectEq(t, count, 9)
	expectSlice(t, must(s.Pin(point.Active.At(0, 0))).Grapheme(), marks[:48])
	for x, n := range packLens[:8] {
		expectSlice(t, must(s.Pin(point.Active.At(x, 1))).Grapheme(), marks[:n])
	}
}

// secondPage fills the rows of the first page and adds n more.
func secondPage(t *testing.T, s *List, n int) {
	t.Helper()
	pg := s.pages.first.Page()
	pg.PauseIntegrityChecks(true)
	for range int(pg.Capacity().Rows) - int(pg.Size.Rows) {
		s.Grow()
	}
	pg.PauseIntegrityChecks(false)
	s.growRows(n)
	expectEq(t, s.countPages(), 2)
}

// fillLinkSet gives cells of the first page a link each, until it can have no
// more. It starts in a row and goes up, with perRow in each. It returns the
// number of links.
func fillLinkSet(t *testing.T, s *List, y, perRow int) int {
	t.Helper()
	node := s.pages.first
	for n := 0; ; {
		pg := node.Page()
		id, err := pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(n), URI: "u"})
		if err == nil {
			x := n % perRow
			row, cell := pg.RowAndCell(x, y-n/perRow)
			*cell = page.NewCell('A')
			if err = pg.SetHyperlink(row, x, id); err == nil {
				n++
				continue
			}
			pg.Hyperlinks.Release(id)
			*cell = 0
			node = noErr2(s.IncreaseCapacity(node, HyperlinkCells))
			continue
		}
		d := DimensionForError(err)
		next, err := s.IncreaseCapacity(node, d)
		if d == HyperlinkBytes && err == ErrOutOfSpace {
			return n
		}
		noErr(t, err)
		node = next
	}
}

func setLink(t *testing.T, pg *page.Page, x, y int, cp uint32, n int) {
	t.Helper()
	row, cell := pg.RowAndCell(x, y)
	if !cell.HasGrapheme() {
		*cell = page.NewCell(cp)
	}
	id := noErr2(pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(n), URI: "u"}))
	noErr(t, pg.SetHyperlink(row, x, id))
}

// zig: terminal/PageList.zig: PageList resize reflow grapheme cell whose hyperlink is out of space
func TestResizeReflowGraphemeCellWhoseHyperlinkIsOutOfSpace(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 10, MaxSize: new(0)})
	secondPage(t, s, 1)
	n := fillLinkSet(t, s, s.pages.first.Rows()-1, 2)

	// The graphemes of the cell are copied before there is no room for its
	// link, and the row moves to a new page with them.
	setMarks(t, s.pages.last.Page(), 0, 0, 1)
	setLink(t, s.pages.last.Page(), 0, 0, 'a', n)
	p := s.TrackPin(Pin{Node: s.pages.last})
	s.Resize(Resize{Cols: 1})

	expectEq(t, p.Cell().Codepoint(), 'a')
	expectSlice(t, p.Grapheme(), marks[:1])
	expectEq(t, p.Node.Page().GraphemeCount(), 1)
	noErr(t, p.Node.Page().VerifyIntegrity())
}

// zig: terminal/PageList.zig: PageList resize reflow moves a joined row that outgrew its source page
func TestResizeReflowMovesAJoinedRowThatOutgrewItsSourcePage(t *testing.T) {
	s := newList(t, Options{Cols: 200, Rows: 10, MaxSize: new(0)})
	secondPage(t, s, 1)
	n := fillLinkSet(t, s, s.pages.first.Rows()-2, 200)

	// fill uses two thirds of the room for graphemes, so one page has no room
	// for two such rows. It returns the first column after them.
	fill := func(pg *page.Page, y int) int {
		for x := 0; ; x++ {
			if u := pg.Usage().GraphemeBytes; u.Used*3 >= u.Capacity*2 {
				return x
			}
			setMarks(t, pg, x, y, 16)
		}
	}
	first, last := s.pages.first.Page(), s.pages.last.Page()
	fill(first, int(first.Size.Rows)-1)
	first.Row(int(first.Size.Rows) - 1).SetWrap(true)
	last.Row(0).SetWrapContinuation(true)
	x := fill(last, 0)
	setLink(t, last, x, 0, 'b', n)
	p := s.TrackPin(Pin{Node: s.pages.last, X: x})
	s.Resize(Resize{Cols: 400})

	expectEq(t, p.Cell().Codepoint(), 'b')
	expect(t, p.Cell().Hyperlink())
}

// zig: terminal/PageList.zig: PageList resize reflow moves a row that packs worse on its own
func TestResizeReflowMovesARowThatPacksWorseOnItsOwn(t *testing.T) {
	s := newList(t, Options{Cols: 24, Rows: 10, MaxSize: new(0)})
	secondPage(t, s, 2)
	n := fillLinkSet(t, s, s.pages.first.Rows()-1, 20)
	growGraphemes(t, s, s.pages.first, 4096)
	growGraphemes(t, s, s.pages.last, 4096)

	// The second row fits in four words only after the 12 chunks of the first.
	pg := s.pages.last.Page()
	chunks := []int{16, 13, 13, 13, 13, 13, 13, 16, 16, 16, 13, 10, 16, 10, 13, 16, 13}
	setMarks(t, pg, 0, 0, 12*4)
	for x, c := range chunks {
		setMarks(t, pg, x, 1, c*4)
	}
	expectEq(t, pg.Capacity().GraphemeBytes, 4096)
	setLink(t, pg, len(chunks), 1, 'b', n)
	p := s.TrackPin(Pin{Node: s.pages.last, X: len(chunks), Y: 1})
	s.Resize(Resize{Cols: 20})

	expect(t, p.Node != s.pages.first)
	expectEq(t, p.Y, 0)
	expect(t, p.Node.Page().Capacity().GraphemeBytes > 4096)
	expectEq(t, p.Cell().Codepoint(), 'b')
	expect(t, p.Cell().Hyperlink())
	for x, c := range chunks {
		expectSlice(t, p.Node.Page().LookupGrapheme(p.Row(), x), marks[:c*4])
	}
}

// A split page was dirty, so both parts are.
func TestSplitKeepsDirty(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 4, MaxSize: new(0)})
	s.pages.first.Page().Dirty = true
	noErr(t, s.Split(Pin{Node: s.pages.first, Y: 2}))
	expect(t, s.pages.first.Page().Dirty && s.pages.last.Page().Dirty)
}

// zig: terminal/PageList.zig: PageList split keeps the page dirty flag
func TestSplitKeepsThePageDirtyFlag(t *testing.T) {
	// All rows of a dirty page are dirty, also the ones that move to the new one.
	for _, dirty := range []bool{false, true} {
		s := newList(t, Options{Cols: 10, Rows: 10, MaxSize: new(0)})
		s.First().Page().Dirty = dirty
		noErr(t, s.Split(Pin{Node: s.First(), Y: 5}))
		expectEq(t, s.First().Page().Dirty, dirty)
		expectEq(t, s.First().Next().Page().Dirty, dirty)
	}
}
