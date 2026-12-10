// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"math"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
)

// zig: terminal/PageList.zig: PageList Builder transfers mixed-width pages
func TestBuilderTransfersMixedWidthPages(t *testing.T) {
	// Build two populated pages whose widths differ from each other and from
	// the final active-area width. The first page also includes one row of
	// incidental history above the three-row active area.
	b := NewBuilder(Options{Cols: 4, Rows: 3})
	first := b.AllocatePage(page.NewCapacity(2, 2))
	first.Size.Rows = 2
	*rowAndCell(first, 0, 0).cell = page.NewCell('A')
	second := b.AllocatePage(page.NewCapacity(4, 2))
	second.Size.Rows = 2
	*rowAndCell(second, 0, 0).cell = page.NewCell('B')
	result := noErr2(b.Finish())

	// Successful finish transfers ownership and initializes the PageList's
	// desired geometry, viewport, and required tracked viewport pin.
	expectEq(t, result.cols, 4)
	expectEq(t, result.rows, 3)
	expectEq(t, result.countPages(), 2)
	expectEq(t, len(result.tracked.pins), 1)
	expectEq(t, result.viewport, ViewportActive)

	// Complete pages and their contents are preserved in insertion order,
	// including widths which have not yet been reflowed.
	screenTop := result.TopLeft(point.Screen)
	expectEq(t, screenTop.Node.Cols(), 2)
	expectEq(t, rowAndCell(screenTop.Node.Page(), 0, 0).cell.Codepoint(), 'A')

	// The active area is calculated backward from the newest page, so it
	// begins at row one of the oldest page and leaves row zero as history.
	activeTop := result.TopLeft(point.Active)
	expectEq(t, activeTop.Node, screenTop.Node)
	expectEq(t, activeTop.Y, 1)
	expectEq(t, activeTop.Node.next.Cols(), 4)
	expectEq(t, rowAndCell(activeTop.Node.next.Page(), 0, 0).cell.Codepoint(), 'B')

	result.AssertIntegrity()
}

// zig: terminal/PageList.zig: PageList Builder validates the finished list
func TestBuilderValidatesTheFinishedList(t *testing.T) {
	// The desired PageList geometry must describe a non-empty screen.
	{
		builder := NewBuilder(Options{Cols: 0, Rows: 1})
		expectErr(t, errOf(builder.Finish()), ErrInvalidDimensions)
	}

	// A PageList cannot be finished without any backing pages.
	{
		builder := NewBuilder(Options{Cols: 1, Rows: 1})
		expectErr(t, errOf(builder.Finish()), ErrNoPages)
	}

	// Allocated capacity alone is insufficient: callers must populate a
	// nonzero logical page size before transferring ownership.
	{
		builder := NewBuilder(Options{Cols: 1, Rows: 1})
		pg := builder.AllocatePage(page.NewCapacity(1, 1))
		pg.Size.Rows = 0
		expectErr(t, errOf(builder.Finish()), ErrInvalidPageDimensions)
	}

	// The populated pages must contain enough rows to cover the active area.
	{
		builder := NewBuilder(Options{Cols: 1, Rows: 2})
		pg := builder.AllocatePage(page.NewCapacity(1, 1))
		pg.Size.Rows = 1
		expectErr(t, errOf(builder.Finish()), ErrInsufficientRows)
	}
}

// zig: terminal/PageList.zig: PageList PageAllocation finalizes pages and preserves live state
func TestPageAllocationFinalizesPagesAndPreservesLiveState(t *testing.T) {
	// Build an existing list with history, a two-row active area, an external
	// active pin, and a pinned viewport whose absolute offset is cached.
	b := NewBuilder(Options{Cols: 4, Rows: 2})
	first := b.AllocatePage(page.NewCapacity(3, 2))
	first.Size.Rows = 2
	*rowAndCell(first, 0, 0).cell = page.NewCell('C')
	second := b.AllocatePage(page.NewCapacity(4, 2))
	second.Size.Rows = 2
	*rowAndCell(second, 0, 0).cell = page.NewCell('D')
	result := noErr2(b.Finish())

	oldFirst := result.pages.first
	oldLast := result.pages.last
	activeTop := result.TopLeft(point.Active)
	trackedActive := result.TrackPin(activeTop)
	result.ScrollRow(1)
	expectEq(t, result.viewport, ViewportPin)
	expectEq(t, result.Scrollbar().Offset, 1)

	// Prepend differently sized historical pages newest-first. Each page is
	// populated while detached and joins the live list only on success.
	{
		allocation := result.AllocatePage(page.NewCapacity(4, 1))
		pg := allocation.Page()
		pg.Size.Rows = 1
		*rowAndCell(pg, 0, 0).cell = page.NewCell('B')
		noErr(t, allocation.Prepend(false))
	}
	{
		allocation := result.AllocatePage(page.NewCapacity(2, 2))
		pg := allocation.Page()
		pg.Size.Rows = 2
		*rowAndCell(pg, 0, 0).cell = page.NewCell('A')
		noErr(t, allocation.Prepend(false))
	}

	// Repeated prepends reconstruct oldest-to-newest order without replacing
	// any existing nodes or tracked pins.
	expectEq(t, result.countPages(), 4)
	expectEq(t, result.totalRows, 7)
	expectEq(t, result.pages.last, oldLast)
	expectEq(t, result.pages.first.next.next, oldFirst)
	expectEq(t, rowAndCell(result.pages.first.Page(), 0, 0).cell.Codepoint(), 'A')
	expectEq(t, rowAndCell(result.pages.first.next.Page(), 0, 0).cell.Codepoint(), 'B')
	expect(t, activeTop.Eql(result.TopLeft(point.Active)))
	expect(t, activeTop.Eql(*trackedActive))

	// The viewport remains pinned to the same content, while its cached row
	// offset and the scrollbar total include the three new historical rows.
	expectEq(t, result.viewport, ViewportPin)
	expectEq(t, result.viewportPin.Node, oldFirst)
	expectEq(t, result.viewportPin.Y, 1)
	scrollbarState := result.Scrollbar()
	expectEq(t, scrollbarState.Total, 7)
	expectEq(t, scrollbarState.Offset, 4)
	expectEq(t, scrollbarState.Len, 2)

	result.AssertIntegrity()
}

// zig: terminal/PageList.zig: PageList PageAllocation compresses prepended pages unless visible
func TestPageAllocationCompressesPrependedPagesUnlessVisible(t *testing.T) {
	for _, tt := range []struct {
		viewport   Viewport
		compressed bool
	}{
		// The viewport shows the active area, far below the new page.
		{ViewportActive, true},
		// The viewport is pinned to existing history, which is still below the
		// new page.
		{ViewportPin, true},
		// The viewport follows the top of the scrollback, so the new page
		// becomes the first visible page.
		{ViewportTop, false},
	} {
		s := newList(t, Options{Cols: 80, Rows: 24})
		growColdPages(s, 1)
		switch tt.viewport {
		case ViewportPin:
			s.ScrollRow(1)
		case ViewportTop:
			s.ScrollTop()
		}
		expectEq(t, s.viewport, tt.viewport)

		// A full-size page so compression is worthwhile.
		c := s.pages.first.Capacity()
		allocation := s.AllocatePage(c)
		pg := allocation.Page()
		pg.Size.Rows = c.Rows
		*rowAndCell(pg, 0, 0).cell = page.NewCell('X')
		noErr(t, allocation.Prepend(true))

		node := s.pages.first
		expectEq(t, node.Compressed(), tt.compressed)
		compressed := 0
		if tt.compressed {
			compressed = 1
		}
		expectEq(t, s.MemoryStats().CompressedPages, compressed)

		// Reading the page uncompresses it with its contents intact.
		expectEq(t, rowAndCell(node.Page(), 0, 0).cell.Codepoint(), 'X')
		s.AssertIntegrity()
	}
}

// zig: terminal/PageList.zig: PageList PageAllocation stays detached until finalize
func TestPageAllocationStaysDetachedUntilFinalize(t *testing.T) {
	result := newList(t, Options{Cols: 1, Rows: 1})

	initialFirst := result.pages.first
	initialLast := result.pages.last
	initialTotalRows := result.totalRows
	initialPageSize := result.pageSize

	// Allocating and populating a detached page does not alter any live list
	// links or accounting. Deinit returns it to the same PageList pools.
	detached := result.AllocatePage(page.NewCapacity(1, 1))
	detached.Page().Size.Rows = 1
	expectEq(t, result.pages.first, initialFirst)
	expectEq(t, result.pages.last, initialLast)
	expectEq(t, result.totalRows, initialTotalRows)
	expectEq(t, result.pageSize, initialPageSize)
	result.AssertIntegrity()
	result.AssertIntegrity()

	// Invalid populated dimensions leave ownership with the allocation so it
	// can still be released normally.
	invalid := result.AllocatePage(page.NewCapacity(1, 1))
	expectErr(t, invalid.Prepend(false), ErrInvalidPageDimensions)

	expectEq(t, result.pages.first, initialFirst)
	expectEq(t, result.pages.last, initialLast)
	expectEq(t, result.totalRows, initialTotalRows)
	expectEq(t, result.pageSize, initialPageSize)
	result.AssertIntegrity()
}

// zig: terminal/PageList.zig: PageList PageAllocation rejects limits before modifying the destination
func TestPageAllocationRejectsLimitsBeforeModifyingTheDestination(t *testing.T) {
	result := newList(t, Options{Cols: 1, Rows: 1, MaxSize: new(0)})

	// The effective minimum permits one complete page beyond the active page.
	// Fill that allowance so the following allocation exceeds the byte limit.
	{
		allocation := result.AllocatePage(page.NewCapacity(1, 1))
		allocation.Page().Size.Rows = 1
		noErr(t, allocation.Prepend(false))
	}

	beforeFirst := result.pages.first
	beforeTotalRows := result.totalRows
	beforePageSize := result.pageSize

	allocation := result.AllocatePage(page.NewCapacity(1, 1))
	allocation.Page().Size.Rows = 1
	expectErr(t, allocation.Prepend(false), ErrMaxSizeExceeded)

	expectEq(t, result.pages.first, beforeFirst)
	expectEq(t, result.totalRows, beforeTotalRows)
	expectEq(t, result.pageSize, beforePageSize)
	result.AssertIntegrity()
}

// zig: terminal/PageList.zig: PageList Pin row movement clamps across mixed-width pages
func TestPinRowMovementClampsAcrossMixedWidthPages(t *testing.T) {
	s := mixedWidthList(t)

	first := s.pages.first
	second := first.next
	third := second.next

	expect(t, (Pin{Node: third, X: 2}).Eql(must((Pin{Node: second, X: 3}).Down(1))))
	expect(t, (Pin{Node: first, X: 1}).Eql(must((Pin{Node: second, X: 3}).Up(1))))

	{
		end, missing := Pin{Node: second, X: 3}.DownOverflow(10)
		expect(t, missing > 0)
		expect(t, end.Eql(Pin{Node: third, X: 2}))
	}
	{
		end, missing := Pin{Node: second, X: 3}.UpOverflow(10)
		expect(t, missing > 0)
		expect(t, end.Eql(Pin{Node: first, X: 1}))
	}
}

// zig: terminal/PageList.zig: PageList Pin wrapping crosses mixed-width pages
func TestPinWrappingCrossesMixedWidthPages(t *testing.T) {
	s := mixedWidthList(t)

	first := s.pages.first
	second := first.next
	third := second.next

	expect(t, (Pin{Node: third, X: 2}).Eql(must((Pin{Node: first, X: 1}).RightWrap(7))))
	expect(t, (Pin{Node: second, X: 0}).Eql(must((Pin{Node: third, X: 2}).LeftWrap(6))))
	expect(t, !okOf((Pin{Node: first}).LeftWrap(1)))
	expect(t, !okOf((Pin{Node: third, X: 2}).RightWrap(1)))
}

// zig: terminal/PageList.zig: PageList Pin rejects columns beyond mixed-width page bounds
func TestPinRejectsColumnsBeyondMixedWidthPageBounds(t *testing.T) {
	s := mixedWidthList(t)

	expect(t, okOf(s.Pin(point.Screen.At(1, 0))))
	expect(t, !okOf(s.Pin(point.Screen.At(2, 0))))
	expect(t, okOf(s.Pin(point.Screen.At(3, 1))))
	expect(t, !okOf(s.Pin(point.Screen.At(3, 2))))
}

// zig: terminal/PageList.zig: PageList Pin rightWrap exact row multiple
func TestPinRightWrapExactRowMultiple(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3})

	start := must(s.Pin(point.Active.At(5, 0)))
	wrapped := must(start.RightWrap(14))
	wrapped.rac()

	expectEq(t, must(s.PointFromPin(point.Active, wrapped)), point.Active.At(9, 1))
}

// zig: terminal/PageList.zig: PageList Pin leftWrap exact row multiple
func TestPinLeftWrapExactRowMultiple(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3})

	start := must(s.Pin(point.Active.At(5, 2)))
	wrapped := must(start.LeftWrap(15))
	wrapped.rac()

	expectEq(t, must(s.PointFromPin(point.Active, wrapped)), point.Active.At(0, 1))
}

// zig: terminal/PageList.zig: PageList Pin rightWrap maximum distance
func TestPinRightWrapMaximumDistance(t *testing.T) {
	s := newList(t, Options{Cols: 1, Rows: 3})

	start := must(s.Pin(point.Active.At(0, 0)))
	expect(t, !okOf(start.RightWrap(math.MaxInt)))
}

// zig: terminal/PageList.zig: PageList Pin leftWrap maximum distance
func TestPinLeftWrapMaximumDistance(t *testing.T) {
	s := newList(t, Options{Cols: 1, Rows: 3})

	start := must(s.Pin(point.Active.At(0, 2)))
	expect(t, !okOf(start.LeftWrap(math.MaxInt)))
}

// TestBuilderReusesTheMemoryOfAList checks that a builder makes its pages in
// the memory of the pages of a list that it replaces, and that the list has
// no pages afterwards: they are not its anymore.
func TestBuilderReusesTheMemoryOfAList(t *testing.T) {
	old := New(Options{Cols: 80, Rows: 24})
	mem := old.First().page
	b := NewBuilder(Options{Cols: 80, Rows: 24})
	b.Reuse(old)
	expectEq(t, old.First(), (*Node)(nil))
	p := b.AllocatePage(FillPooled(page.NewCapacity(80, 24)))
	expectEq(t, p, mem)
	p.Size.Rows = 24
	*rowAndCell(p, 0, 0).cell = page.NewCell('A')
	l := noErr2(b.Finish())
	expectEq(t, l.First().page, mem)
}
