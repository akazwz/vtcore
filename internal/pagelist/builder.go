// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"errors"
	"math"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
)

// FillPooled returns a capacity with as many rows as fit in a pooled page,
// which counts for the standard size anyway. If the capacity is too large for
// a pooled page it does not change. Use it for pages that get more rows.
func FillPooled(c page.Capacity) page.Capacity {
	s := stdPageSize()
	if page.NewLayout(c).TotalSize > s {
		return c
	}
	filled, ok := c.FitRows(s)
	if !ok {
		return c
	}
	assert(filled.Rows >= c.Rows)
	return filled
}

// Errors of adding pages.
var (
	ErrInvalidDimensions     = errors.New("pagelist: invalid dimensions")
	ErrInvalidPageDimensions = errors.New("pagelist: page without rows or columns")
	ErrNoPages               = errors.New("pagelist: no pages")
	ErrInsufficientRows      = errors.New("pagelist: too few rows for the active area")
	ErrRowCountOverflow      = errors.New("pagelist: row count overflow")
	ErrPageSizeOverflow      = errors.New("pagelist: page size overflow")
	ErrMaxSizeExceeded       = errors.New("pagelist: max size exceeded")
	ErrMaxLinesExceeded      = errors.New("pagelist: max lines exceeded")
)

// PageAllocation is a page that is not in a list yet.
type PageAllocation struct {
	list *List
	node *Node
}

// AllocatePage returns a page without rows that can be filled and added to the
// list.
func (l *List) AllocatePage(c page.Capacity) *PageAllocation {
	n := l.pool.create(l, c, false)
	l.InvalidateNodeLayout(n)
	return &PageAllocation{l, n}
}

// Page returns the page.
func (a *PageAllocation) Page() *page.Page { return a.node.page }

// Release drops the page, if it was not added.
func (a *PageAllocation) Release() {
	if a.node != nil {
		a.list.pool.destroy(a.node, reclaim)
		a.node = nil
	}
}

// Prepend adds the page before all others. The viewport stays at the same
// content. If compress is set, the page is compressed, unless it is visible.
//
// It returns an error and does nothing if the list would exceed its limits.
func (a *PageAllocation) Prepend(compress bool) error {
	l, n := a.list, a.node
	if n.Cols() == 0 || n.Rows() == 0 {
		return ErrInvalidPageDimensions
	}
	if l.totalRows > math.MaxInt-n.Rows() {
		return ErrRowCountOverflow
	}
	if l.pageSize > math.MaxInt-n.size() {
		return ErrPageSizeOverflow
	}
	totalRows, pageSize := l.totalRows+n.Rows(), l.pageSize+n.size()
	if pageSize > l.limits.bytes.max() {
		return ErrMaxSizeExceeded
	}
	if totalRows-l.rows > l.limits.lines.max() {
		return ErrMaxLinesExceeded
	}

	l.pages.prepend(n)
	l.pageSize = pageSize
	l.totalRows = totalRows
	if l.viewport == ViewportPin && l.viewportPinRowOffset != unknownOffset {
		l.viewportPinRowOffset += n.Rows()
	}
	l.compression.markActivity()
	l.AssertIntegrity()
	a.node = nil

	// The page is above all others, so it is only visible if it is the first
	// of the viewport.
	if compress && l.TopLeft(point.Viewport).Node != n {
		compressNode(n)
	}
	return nil
}

// Builder makes a list from pages.
type Builder struct {
	list *List
	o    Options
}

// NewBuilder returns a builder for a list with the given options.
func NewBuilder(o Options) *Builder { return &Builder{list: newBuilderList(), o: o} }

func newBuilderList() *List { return &List{viewportPinRowOffset: unknownOffset} }

// Reuse gives the memory of the pages of l to the builder, for the pages it
// allocates. l must not be used afterwards: it is what a list is replaced by
// the one that is built, such as the screen that a terminal is made with
// before a snapshot of it is decoded. Its pages would be garbage, and pages
// are large: making them again is a large part of decoding a small snapshot.
func (b *Builder) Reuse(l *List) {
	free := &b.list.pool.free
	for n := l.pages.first; n != nil; n = n.next {
		if n.pooled && n.encoded == nil {
			*free = append(*free, n.page)
		}
	}
	*free = append(*free, l.pool.free...)
	l.pool.free = nil
	l.pages = nodeList{}
}

// AllocatePage adds a page without rows after the others. The caller fills it.
func (b *Builder) AllocatePage(c page.Capacity) *page.Page {
	n := b.list.createPageExt(c, false)
	b.list.pages.append(n)
	return n.page
}

// Finish checks the pages and returns the list. The builder is empty then. If
// there is an error, it does not change.
func (b *Builder) Finish() (*List, error) {
	l, o := b.list, b.o
	if o.Cols <= 0 || o.Cols > math.MaxUint16 || o.Rows <= 0 || o.Rows > math.MaxUint16 {
		return nil, ErrInvalidDimensions
	}
	if l.pages.first == nil {
		return nil, ErrNoPages
	}
	totalRows := 0
	for n := l.pages.first; n != nil; n = n.next {
		if n.Cols() == 0 || n.Rows() == 0 {
			return nil, ErrInvalidPageDimensions
		}
		totalRows += n.Rows()
	}
	if totalRows < o.Rows {
		return nil, ErrInsufficientRows
	}

	b.list = newBuilderList()
	l.cols, l.rows = o.Cols, o.Rows
	l.totalRows = totalRows
	l.limits = newLimits(o.Cols, o.Rows)
	l.limits.bytes.set(o.MaxSize)
	l.limits.lines.set(o.MaxLines)
	l.trackViewport(l.TopLeft(point.Active))
	l.AssertIntegrity()
	return l, nil
}
