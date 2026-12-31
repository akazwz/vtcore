// Ported from Ghostty src/terminal/PageList.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"errors"
	"math"

	"github.com/akazwz/vtcore/internal/page"
)

// createPage returns a page without rows that is not in the list.
func (l *List) createPage(c page.Capacity) *Node {
	if n := l.recycleNode; n != nil && page.NewLayout(c).TotalSize <= stdPageSize() {
		l.recycleNode = nil
		n.page.Recycle(c)
		n.page.Size.Rows = 0
		l.InvalidateNodeLayout(n)
		return n
	}
	return l.createPageExt(c, false)
}

// createPageExt is like createPage. If exactSize is set, the page counts for
// its layout even if it would fit in a page of the standard size.
func (l *List) createPageExt(c page.Capacity, exactSize bool) *Node {
	n := l.pool.create(l, c, exactSize)
	l.InvalidateNodeLayout(n)
	l.pageSize += n.size()
	return n
}

// destroyNode destroys a node that is not in the list anymore. It does not
// update totalRows.
func (l *List) destroyNode(n *Node, mode destroyMode) {
	l.pageSize -= n.size()
	l.pool.destroy(n, mode)
}

// Grow adds a row to the end of the active area. It removes history to stay
// within the limits. It returns the node of a new page, or nil.
func (l *List) Grow() *Node {
	n := l.grow()
	l.AssertIntegrity()
	return n
}

// GrowBelow is Grow for the common case that p is the last row, its page has
// room for another one, and no history has to be removed. It moves p to the new
// row, and returns the row where it was and the new one. In other cases it does
// nothing and returns nil.
func (l *List) GrowBelow(p *Pin) (old, fresh *page.Row) {
	n, y := p.Node, p.Y+1
	pg := n.page
	if n != l.pages.last || n.encoded != nil || y != n.Rows() || y >= n.rowsCap() ||
		l.totalRows-l.rows >= l.limits.lines.max() {
		return nil, nil
	}
	l.compression.markActivity()
	pg.Size.Rows++
	l.totalRows++
	p.Y = y
	pg.AssertIntegrity()
	l.AssertIntegrity()
	rows := pg.Rows()
	return &rows[y-1], &rows[y]
}

func (l *List) grow() *Node {
	// A page can move out of the active area.
	l.compression.markActivity()

	last := l.pages.last
	if last.rowsCap() > last.Rows() {
		// Rows that are not in use are always in the default state, because
		// removing a row resets it.
		pg := last.Page()
		pg.Size.Rows++
		pg.AssertIntegrity()
		l.totalRows++

		// The first page can become all history. The next page that is needed
		// reuses its memory.
		l.enforce(limitLines, retain)
		return nil
	}

	grown := l.growCapacity(last)
	size := page.NewLayout(grown.cap).TotalSize
	std := stdPageSize()
	pooled := size <= std
	if pooled {
		size = std
	}

	// Prune the first page if the new one would exceed the limit. There can be
	// only one page, if it was made larger.
	if l.pages.first != last && l.pageSize+size > l.limits.bytes.max() {
		if n := l.growPrune(grown, pooled); n != nil {
			return n
		}
	}

	n := l.createPage(grown.cap)
	n.page.Size.Rows = 1
	n.page.AssertIntegrity()
	l.pages.append(n)
	l.pushGrowHint(grown.growHint)
	l.totalRows++

	// A large page may have replaced a smaller one.
	l.enforce(limitBytes, reclaim)

	// The next page reuses the memory, as above.
	l.enforce(limitLines, retain)
	return n
}

// growPrune removes the first page. If its memory can be used for the new page
// it does that and returns it.
//
// The source only reuses pages of the standard size, which its pool has. Larger
// ones are also reused here for another larger one: text with many graphemes
// needs them all the time, and each would be garbage. A larger one is not
// reused for one of the standard size, which would keep too much memory.
func (l *List) growPrune(grown growCapacity, pooled bool) *Node {
	first, last := l.pages.first, l.pages.last

	// One more row is added below.
	if l.totalRows-first.Rows()+1 < l.rows {
		return nil
	}
	l.pages.remove(first)
	l.totalRows -= first.Rows()
	l.shiftViewportOffset(first.Rows())

	for _, p := range l.tracked.pins {
		if p.Node == first {
			*p = Pin{Node: l.pages.first, Garbage: true}
		}
	}
	l.viewportPin.Garbage = false

	if first.pooled != pooled {
		l.destroyNode(first, reclaim)
		return nil
	}

	l.pageSize -= first.size()
	pg := first.discard()
	pg.Recycle(grown.cap)
	l.pageSize += first.size()
	pg.Size.Rows = 1
	l.pages.insertAfter(last, first)
	l.totalRows++
	l.pushGrowHint(grown.growHint)

	// This does not begin a new epoch: the pages after it can have a lower
	// generation.
	l.InvalidateNodeLayout(first)
	pg.AssertIntegrity()

	// An earlier call may have exceeded the limit, because it would have
	// removed a part of the active area.
	l.enforce(limitBytes, reclaim)
	l.enforce(limitLines, reclaim)
	return first
}

// growHintPages is the number of pages that growHints remembers.
const growHintPages = 3

// growHint is what a full page needed, see utilizationCapacity, and which
// dimensions it used.
type growHint struct {
	need page.Capacity
	used [numDimensions]bool
	set  bool
}

// growCapacity is the capacity of a new page and the hint of the page before.
// The hint is added to growHints when the page exists.
type growCapacity struct {
	cap page.Capacity
	growHint
}

// growCapacity chooses the capacity of a new page after last, which is full.
//
// The grid has the standard size. The other dimensions are what last needed,
// so that similar content does not increase the capacity of each page again.
// They are at least what the pages before it needed, because the content of
// pages varies. If two pages in a row do not use a dimension, only the page
// before last counts.
//
// If that does not fit in a page of the standard size, it has less rows if
// that does not reduce the rows per byte by more than 10%. Otherwise it is
// larger than the standard size.
func (l *List) growCapacity(last *Node) growCapacity {
	g := growCapacity{growHint: growHint{need: l.utilizationCapacity(last), set: true}}
	if pg := last.PageIfResident(); pg != nil {
		u := pg.Usage()
		for d := range numDimensions {
			g.used[d] = d.amount(&u).Used > 0
		}
	} else {
		for d := range numDimensions {
			g.used[d] = true
		}
	}

	g.cap = g.need
	if newest := l.growHints[(l.growHintNext+growHintPages-1)%growHintPages]; newest.set {
		for d := range numDimensions {
			hint := d.get(newest.need)
			if g.used[d] || newest.used[d] {
				for _, h := range l.growHints {
					if h.set {
						hint = max(hint, d.get(h.need))
					}
				}
			}
			d.set(&g.cap, max(d.get(g.cap), hint))
		}
	}

	heapSize := page.NewLayout(g.cap).TotalSize
	std := stdPageSize()
	if heapSize > std {
		fitted, ok := g.cap.FitRows(std)
		if ok && int(fitted.Rows)*heapSize*10 >= int(g.cap.Rows)*std*9 {
			g.cap = fitted
			return g
		}
	}
	if heapSize > maxPageSize {
		g.cap = initialCapacity(l.cols)
	}
	return g
}

func (l *List) pushGrowHint(h growHint) {
	l.growHints[l.growHintNext] = h
	l.growHintNext = (l.growHintNext + 1) % growHintPages
}

// hyperlinkSetCarryMin is the lowest number of hyperlinks for which a page
// after one with hyperlinks has room. The number varies a lot between pages,
// and the standard is low.
const hyperlinkSetCarryMin = 32

// utilizationCapacity returns the capacity for a page with content like the
// one of a node. What it uses is scaled to the standard number of rows.
//
// A compressed page counts as needing only the standard capacity.
func (l *List) utilizationCapacity(n *Node) page.Capacity {
	c := initialCapacity(l.cols)
	pg := n.PageIfResident()
	if pg == nil {
		return c
	}
	prev := pg.Capacity()
	usage := scaleUsage(pg.Usage(), int(pg.Size.Rows), int(c.Rows))
	for d := range numDimensions {
		amount := *d.amount(&usage)
		used := headroom(amount.Used)
		var request int
		switch d {
		case Styles:
			request = page.StyleCapacityForCount(used)
		case HyperlinkBytes:
			if amount.Used > 0 {
				request = page.HyperlinkBytesForCount(max(used, hyperlinkSetCarryMin))
			}
		default:
			request = used
		}
		d.set(&c, dimensionUsage{
			prev:     d.get(prev),
			standard: d.get(c),
			usage:    amount,
			request:  request,
			max:      d.max(),
		}.nextCapacity())
	}
	return c
}

// scaleUsage converts the usage of a page to another number of rows. Amounts
// stay within their capacity.
func scaleUsage(u page.Usage, from, to int) page.Usage {
	if from == 0 {
		return u
	}
	for d := range numDimensions {
		a := d.amount(&u)
		a.Used = min(a.Used*to/from, a.Capacity)
	}
	return u
}

// headroom adds 50%.
func headroom(used int) int { return used + used/2 }

// dimensionUsage is how much of a dimension of the capacity a full page used.
type dimensionUsage struct {
	prev     int // the capacity of the page
	standard int // the standard capacity
	usage    page.Amount
	request  int // the capacity for what is used, with headroom
	max      int
}

// nextCapacity returns the capacity for the next page. It stays the same if at
// least a third is used, because a page that needs its capacity mostly uses
// half of it or more.
func (d dimensionUsage) nextCapacity() int {
	v := d.prev
	if d.usage.Used*3 < d.usage.Capacity {
		v = d.request
	}
	return min(max(v, d.standard), d.max)
}

// Dimension is a part of the capacity of a page that can be increased.
type Dimension uint8

// Dimensions.
const (
	Styles Dimension = iota
	GraphemeBytes
	HyperlinkBytes
	HyperlinkCells
	StringBytes
	numDimensions

	// Rehash is no dimension. The page is copied to one with the same
	// capacity.
	Rehash = numDimensions
)

func (d Dimension) get(c page.Capacity) int {
	switch d {
	case Styles:
		return int(c.Styles)
	case GraphemeBytes:
		return int(c.GraphemeBytes)
	case HyperlinkBytes:
		return int(c.HyperlinkBytes)
	case HyperlinkCells:
		return int(c.HyperlinkCells)
	}
	return int(c.StringBytes)
}

func (d Dimension) set(c *page.Capacity, v int) {
	switch d {
	case Styles:
		c.Styles = uint16(v)
	case GraphemeBytes:
		c.GraphemeBytes = uint32(v)
	case HyperlinkBytes:
		c.HyperlinkBytes = uint16(v)
	case HyperlinkCells:
		c.HyperlinkCells = uint16(v)
	default:
		c.StringBytes = uint32(v)
	}
}

func (d Dimension) max() int {
	if d == GraphemeBytes || d == StringBytes {
		return math.MaxUint32
	}
	return math.MaxUint16
}

func (d Dimension) amount(u *page.Usage) *page.Amount {
	switch d {
	case Styles:
		return &u.Styles
	case GraphemeBytes:
		return &u.GraphemeBytes
	case HyperlinkBytes:
		return &u.HyperlinkSet
	case HyperlinkCells:
		return &u.HyperlinkMap
	}
	return &u.StringBytes
}

// DimensionForError returns what has to be increased after an error of
// copying a row.
func DimensionForError(err error) Dimension {
	switch err {
	case page.ErrStyleSetNeedsRehash, page.ErrHyperlinkSetNeedsRehash:
		return Rehash
	case page.ErrStyleSetOutOfMemory:
		return Styles
	case page.ErrStringAllocOutOfMemory:
		return StringBytes
	case page.ErrHyperlinkSetOutOfMemory:
		return HyperlinkBytes
	case page.ErrHyperlinkMapOutOfMemory:
		return HyperlinkCells
	case page.ErrGraphemeMapOutOfMemory, page.ErrGraphemeAllocOutOfMemory:
		return GraphemeBytes
	}
	panic("pagelist: unexpected error: " + err.Error())
}

// ErrOutOfSpace means that a page is already at the maximum capacity, or can
// not be split. The caller has to use a new page or less data.
var ErrOutOfSpace = errors.New("pagelist: out of space")

// IncreaseCapacity replaces a page by one with a higher capacity in a
// dimension. It returns the new node.
func (l *List) IncreaseCapacity(n *Node, d Dimension) (*Node, error) {
	defer l.AssertIntegrity()
	src := n.Page()
	c := src.Capacity()
	if d != Rehash {
		var ok bool
		if c, ok = increasedCapacity(src, c, d); !ok {
			return nil, ErrOutOfSpace
		}
	}
	for {
		dst := l.createPage(c)
		err := l.replacePage(n, dst)
		if err == nil {
			return dst, nil
		}
		l.destroyNode(dst, reclaim)
		if c, err = capacityAfter(err, src, c); err != nil {
			return nil, err
		}
	}
}

// capacityAfter returns the capacity to try after copying rows of a page to an
// empty one with capacity c failed with err, or [ErrOutOfSpace] if what ran
// out can not be increased.
//
// The capacity that the rows had is not always enough. Graphemes and the
// strings of hyperlinks are in bitmap allocators, where an allocation does not
// span two words of the bitmap. Rows are copied in their order, which can pack
// worse than the order in which they were written.
func capacityAfter(err error, src *page.Page, c page.Capacity) (page.Capacity, error) {
	d := DimensionForError(err)
	if d == Rehash {
		// The sets of an empty page never need that.
		panic("pagelist: copying rows to an empty page: " + err.Error())
	}
	c, ok := increasedCapacity(src, c, d)
	if !ok {
		return c, ErrOutOfSpace
	}
	return c, nil
}

// createPageForRow returns a new page, which is not in the list, with a copy
// of a row of another page. It has at least the capacity c. If no page can
// hold everything in the row, the copy is without what does not fit.
func (l *List) createPageForRow(c page.Capacity, src *page.Page, row *page.Row) *Node {
	for {
		n := l.createPage(c)
		n.page.Size.Rows = 1
		err := n.page.CloneRowFrom(src, n.page.Row(0), row)
		if err == nil {
			return n
		}
		next, err := capacityAfter(err, src, c)
		if err != nil {
			n.page.ClonePartialRowFromLossy(src, n.page.Row(0), row, 0, int(n.page.Size.Cols))
			return n
		}
		l.destroyNode(n, reclaim)
		c = next
	}
}

// replacePage copies a page to a new one and puts that in its place. If there
// is an error, the list does not change.
func (l *List) replacePage(old, n *Node) error {
	src, dst := old.page, n.page
	dst.Size = src.Size
	if err := dst.CloneFrom(src, 0, int(src.Size.Rows)); err != nil {
		return err
	}
	dst.Dirty = src.Dirty

	l.movePins(old, n)
	l.pages.insertBefore(old, n)
	l.pages.remove(old)
	l.destroyNode(old, reclaim)
	l.compression.markActivity()
	dst.AssertIntegrity()
	return nil
}

// increasedCapacity returns c, for a page with the content of pg, with a
// dimension doubled. ok is false if it is already the maximum, or the page
// would be too large.
//
// If the content so far suggests that a full page needs more, it increases it
// to that, because each increase copies the page.
func increasedCapacity(pg *page.Page, c page.Capacity, d Dimension) (_ page.Capacity, ok bool) {
	old := d.get(c)
	switch {
	case old == 0:
		// Compacted pages can have nothing. Use the default, so that callers
		// that try again have enough room.
		d.set(&c, d.get(page.NewCapacity(0, 0)))
	case old == d.max():
		return c, false
	default:
		d.set(&c, min(old*2, d.max()))
	}
	if page.NewLayout(c).TotalSize > maxPageSize {
		return c, false
	}

	usage := pg.Usage()
	used := d.amount(&usage).Used
	if d == HyperlinkBytes {
		used = page.HyperlinkBytesForCount(used)
	}
	if used == 0 || pg.Size.Rows == 0 {
		return c, true
	}

	// What a full page needs, plus 25%.
	density := used * int(c.Rows) / int(pg.Size.Rows)
	projected := density + density/4

	// A few dense rows should not make the page enormous. The limit is 32
	// times what it was, or a floor that ordinary content can reach.
	var floor int
	switch d {
	case Styles, GraphemeBytes:
		floor = d.get(page.StdCapacity)
	case HyperlinkBytes:
		floor = page.HyperlinkBytesForCount(int(c.Rows)) // one per row
	case HyperlinkCells:
		floor = int(c.Rows)
	case StringBytes:
		floor = int(c.Rows) * 64 // an URI per row
	}
	projected = min(projected, max(old, floor)*32, d.max())
	if projected <= d.get(c) {
		return c, true
	}
	p := c
	d.set(&p, projected)
	if page.NewLayout(p).TotalSize > maxPageSize {
		return c, true
	}
	return p, true
}

// Compact replaces a page by one that has only the capacity that it needs. It
// returns the new node, or nil if that would not save memory.
func (l *List) Compact(n *Node) *Node {
	defer l.AssertIntegrity()
	pg := n.Page()
	assert(pg.Size.Rows > 0)
	c := pg.ExactRowCapacity(0, int(pg.Size.Rows))
	if page.NewLayout(c).TotalSize >= n.size() {
		return nil
	}
	dst := l.createPageExt(c, true)
	if l.replacePage(n, dst) != nil {
		// Not expected, but the old page is as good.
		l.destroyNode(dst, reclaim)
		return nil
	}
	return dst
}

// Split moves the row of a pin and the rows below it to a new page with the
// same capacity. It returns [ErrOutOfSpace] if the page has only one row.
func (l *List) Split(p Pin) error {
	if page.SlowChecks {
		assert(l.PinIsValid(p))
	}
	old := p.Node
	pg := old.Page()
	end := old.Rows()
	if end <= 1 {
		return ErrOutOfSpace
	}
	if p.Y == 0 {
		return nil
	}
	defer l.AssertIntegrity()

	target := l.createPage(pg.Capacity())
	target.page.Size.Rows = uint16(end - p.Y)
	if err := target.page.CloneFrom(pg, p.Y, end); err != nil {
		// The rows can pack worse than before, see capacityAfter.
		l.destroyNode(target, reclaim)
		return ErrOutOfSpace
	}

	l.InvalidateNodeLayout(old)
	l.compression.markActivity()
	l.moveRowPins(old, p.Y, end, target, 0)

	// Rows that are not in use must be in the default state.
	rows := pg.Rows()
	for y := p.Y; y < end; y++ {
		pg.ResetRow(&rows[y])
	}
	pg.Size.Rows = uint16(p.Y)

	// A dirty page means that all its rows are, also the ones that moved.
	target.page.Dirty = pg.Dirty
	l.pages.insertAfter(old, target)
	return nil
}
