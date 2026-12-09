// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"bytes"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
)

// zig: terminal/PageList.zig: PageList incremental compression skips visible history
func TestIncrementalCompressionSkipsVisibleHistory(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, 3)

	initialActivity := s.compression.activitySerial
	expect(t, initialActivity > 0)

	s.ScrollTop()
	topActivity := s.compression.activitySerial
	expect(t, topActivity != initialActivity)
	expectEq(t, drain(s), false)

	first := s.pages.first
	second := first.next
	expectEq(t, s.TopLeft(point.Viewport).Node, first)
	expectEq(t, must(s.BottomRight(point.Viewport)).Node, first)
	expect(t, !first.Compressed())

	eligible := newCompressionIterator(s)
	compressedPages := 0
	for node := eligible.next(); node != nil; node = eligible.next() {
		compressedPages++
		expect(t, node.Compressed())
	}
	expect(t, compressedPages > 0)

	// Move the viewport to the start of the second page. Rendering it restores
	// that page, while the first page which just left view becomes eligible.
	s.ScrollRow(first.Rows())
	expectEq(t, s.TopLeft(point.Viewport).Node, second)
	second.Page()
	expect(t, !second.Compressed())
	drain(s)
	expect(t, first.Compressed())
	expect(t, !second.Compressed())

	// Returning to the active area makes every complete historical page
	// eligible again, including the page which was just visible.
	s.ScrollActive()
	drain(s)
	expect(t, second.Compressed())
	expect(t, !s.compression.didCompress)
	expect(t, !s.compression.verifying)
	expect(t, !s.compression.hasLast)
	expectEq(t, s.compression.nextSerial, 0)
}

// zig: terminal/PageList.zig: PageList owns incremental compression state
func TestOwnsIncrementalCompressionState(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	state := compressionState{didCompress: true, verifying: true, activitySerial: 42, lastSerial: 42, hasLast: true, nextSerial: 43}

	s.compression = state
	s.ScrollTop()
	expectEq(t, s.compression, compressionState{activitySerial: 43})

	// Every scroll restarts traversal, even if clamping leaves the viewport in
	// the same place. Missing an eligible page is worse than a no-op pass.
	s.compression = state
	s.ScrollTop()
	expectEq(t, s.compression, compressionState{activitySerial: 43})

	s.compression = state
	s.ScrollActive()
	expectEq(t, s.compression, compressionState{activitySerial: 43})

	s.compression = state
	s.Resize(Resize{Cols: 80, Rows: 24})
	expectEq(t, s.compression, compressionState{activitySerial: 43})

	s.compression = state
	s.Reset()
	expectEq(t, s.compression, compressionState{activitySerial: 42})

	s.compression = state
	s.CompressAll()
	expectEq(t, s.compression, compressionState{activitySerial: 42})

	s.compression = state
	cloned := cloneList(t, s, CloneOptions{Top: point.Active.At(0, 0)})
	expectEq(t, cloned.compression, compressionState{})
}

// zig: terminal/PageList.zig: PageList replacements preserve compression continuation and mark activity
func TestReplacementsPreserveCompressionContinuationAndMarkActivity(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	state := compressionState{verifying: true, activitySerial: 42, lastSerial: 7, hasLast: true, nextSerial: 8}
	expected := compressionState{verifying: true, activitySerial: 43, lastSerial: 7, hasLast: true, nextSerial: 8}

	s.compression = state
	replacement := noErr2(s.IncreaseCapacity(s.pages.first, Rehash))
	expectEq(t, s.compression, expected)

	s.compression = state
	(s.Compact(replacement))
	expectEq(t, s.compression, expected)
}

// zig: terminal/PageList.zig: PageList incremental compression bounds inspected pages
func TestIncrementalCompressionBoundsInspectedPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, compressMaxInspected+1)

	// Precompress every candidate so the incremental pass exercises its
	// metadata-only skip budget without stopping at a resident attempt.
	s.CompressAll()
	s.compression.reset()
	s.compression.markActivity()
	expectEq(t, s.MemoryStats().CompressedPages, compressMaxInspected+1)

	expectedLast := s.pages.first
	for range compressMaxInspected - (1) {
		expectedLast = expectedLast.next
	}

	first := s.CompressStep()
	expectEq(t, first, true)
	expect(t, s.compression.hasLast)
	expectEq(t, s.compression.lastSerial, expectedLast.serial)

	second := s.CompressStep()
	expectEq(t, second, true)
	expect(t, s.compression.verifying)
	expect(t, !s.compression.hasLast)

	// The verification pass is bounded independently, too.
	expectEq(t, s.CompressStep(), true)
	expectEq(t, s.CompressStep(), false)
}

// zig: terminal/PageList.zig: PageList incremental compression advances after failure
func TestIncrementalCompressionAdvancesAfterFailure(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, 2)

	first := s.pages.first
	second := first.next
	randomize(first, 0x494E435250415353)

	failed := s.CompressStep()
	expectEq(t, failed, true)
	expect(t, !first.Compressed())

	// The unsuccessful first page does not stall the pass. The next step
	// continues at the following serial and compresses that page.
	continued := s.CompressStep()
	expectEq(t, continued, true)
	expect(t, second.Compressed())
}

// zig: terminal/PageList.zig: PageList incremental compression restarts after replacement
func TestIncrementalCompressionRestartsAfterReplacement(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, 1)

	initial := s.CompressStep()
	expectEq(t, initial, true)
	expect(t, s.pages.first.Compressed())

	old := s.pages.first
	oldSerial := old.serial
	replacement := old
	for replacement.Page().TotalSize() <= stdSize {
		replacement = noErr2(s.IncreaseCapacity(replacement, GraphemeBytes))
	}
	expect(t, replacement.serial != oldSerial)
	expect(t, replacement.Page().TotalSize() > stdSize)
	expect(t, !replacement.Compressed())

	// The exact continuation serial disappeared with the old node. The pass
	// restarts at the first page and considers the oversized replacement.
	restarted := s.CompressStep()
	expectEq(t, restarted, true)
	expect(t, replacement.Compressed())
}

// zig: terminal/PageList.zig: PageList incremental compression restarts after reset
func TestIncrementalCompressionRestartsAfterReset(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, 1)

	initial := s.CompressStep()
	expectEq(t, initial, true)
	expect(t, s.pages.first.Compressed())

	// Reset replaces every page and clears the PageList-owned traversal.
	s.Reset()
	growColdPages(s, 1)
	restarted := s.CompressStep()
	expectEq(t, restarted, true)
	expect(t, s.pages.first.Compressed())
}

// zig: terminal/PageList.zig: PageList incremental compression restarts after active boundary resize
func TestIncrementalCompressionRestartsAfterActiveBoundaryResize(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, 1)

	initial := s.CompressStep()
	expectEq(t, initial, true)
	expect(t, s.pages.first.Compressed())

	first := s.pages.first
	allRows := s.totalRows
	s.Resize(Resize{Rows: allRows})
	expectEq(t, s.TopLeft(point.Active).Node, first)

	// Restore the page while it is active. Resize reset the traversal, and
	// active contents remain ineligible.
	first.Page()
	active := s.CompressStep()
	expectEq(t, active, true)
	expectEq(t, s.CompressStep(), false)

	// Shrinking the active area makes the page fully historical again. The
	// resize reset the PageList-owned cursor, so the next step can reclaim it.
	s.Resize(Resize{Rows: 24})
	growColdPages(s, 1)
	expectEq(t, s.CompressStep(), true)
	expect(t, first.Compressed())
}

// zig: terminal/PageList.zig: PageList incremental compression restarts after prune reuse
func TestIncrementalCompressionRestartsAfterPruneReuse(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(2 * stdSize)})
	growColdPages(s, 1)

	initial := s.CompressStep()
	expectEq(t, initial, true)
	expect(t, s.pages.first.Compressed())

	reused := s.pages.first
	oldSerial := reused.serial
	for s.pages.last.Rows() < int(s.pages.last.Capacity().Rows) {
		s.Grow()
	}
	expectEq(t, s.Grow(), reused)
	expect(t, reused.serial != oldSerial)

	// Make the remaining old page fully historical. The continuation serial
	// disappeared when its node was recycled, so the pass safely restarts.
	growColdPages(s, 1)
	s.CompressStep()
	expectEq(t, s.MemoryStats().CompressedPages, 1)
}

// zig: terminal/PageList.zig: PageList bounded pruning after partial erase preserves live serials
func TestBoundedPruningAfterPartialErasePreservesLiveSerials(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(2 * stdSize)})

	for s.countPages() < 2 {
		s.Grow()
	}
	first := s.pages.first
	oldSerial := first.serial
	oldRows := first.Rows()

	s.EraseHistory(new(point.History.At(0, 0)))
	expectEq(t, s.pages.first, first)
	expectEq(t, first.Rows(), oldRows-1)
	expect(t, !s.NodeIsValid(first, oldSerial))

	fillLastPage(s)
	s.Grow()
	expectLiveSerialsValid(t, s)
}

// zig: terminal/PageList.zig: PageList partial erase restarts compression before continuation
func TestPartialEraseRestartsCompressionBeforeContinuation(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, compressMaxInspected+1)
	s.CompressAll()

	first := s.pages.first
	expect(t, first.Compressed())

	marker := first
	for range compressMaxInspected - (1) {
		marker = marker.next
	}
	s.compression = compressionState{
		verifying:  true,
		lastSerial: marker.serial,
		hasLast:    true,
		nextSerial: s.pageSerial,
	}

	activity := s.compression.activitySerial
	s.EraseHistory(new(point.History.At(0, 0)))
	expect(t, !first.Compressed())
	expect(t, activity != s.compression.activitySerial)

	// The changed generation is before the saved marker, so continuation must
	// restart and recompress it instead of reporting verification complete.
	expectEq(t, s.CompressStep(), true)
	expect(t, first.Compressed())
}

// zig: terminal/PageList.zig: PageList bounded pruning after split invalidation preserves live serials
func TestBoundedPruningAfterSplitInvalidationPreservesLiveSerials(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(2 * stdSize)})

	for s.countPages() < 2 {
		s.Grow()
	}
	first := s.pages.first
	oldSerial := first.serial
	activity := s.compression.activitySerial

	noErr(t, s.Split(Pin{Node: first, Y: first.Rows() / 2, X: 0}))
	expect(t, !s.NodeIsValid(first, oldSerial))
	expect(t, activity != s.compression.activitySerial)

	fillLastPage(s)
	s.Grow()
	expectLiveSerialsValid(t, s)
}

// zig: terminal/PageList.zig: PageList repeated bounded pruning after split preserves live serials
func TestRepeatedBoundedPruningAfterSplitPreservesLiveSerials(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(3 * stdSize)})

	epoch := s.pageSerialEpoch
	for s.countPages() < 3 {
		s.Grow()
	}
	first := s.pages.first
	noErr(t, s.Split(Pin{Node: first, Y: first.Rows() / 2, X: 0}))

	// The split target has a fresh serial but precedes older successor pages.
	// Prune both the old source and then that target while verifying ordinary
	// list mutation does not advance the whole-list validity epoch.
	for range 2 {
		for s.pages.last.Rows() < int(s.pages.last.Capacity().Rows) {
			s.Grow()
		}
		s.Grow()

		// Ordinary pruning invalidates one generation at a time through live
		// list validation; only reset may begin a new whole-list epoch.
		expectEq(t, s.pageSerialEpoch, epoch)
		expectLiveSerialsValid(t, s)
	}
}

// zig: terminal/PageList.zig: PageList bounded pruning after front replacement preserves live serials
func TestBoundedPruningAfterFrontReplacementPreservesLiveSerials(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(2 * stdSize)})

	for s.countPages() < 2 {
		s.Grow()
	}
	old := s.pages.first
	oldSerial := old.serial
	replacement := noErr2(s.IncreaseCapacity(old, Rehash))
	expect(t, replacement != old)
	expect(t, !s.NodeIsValid(old, oldSerial))

	fillLastPage(s)
	s.Grow()

	expectLiveSerialsValid(t, s)
}

// zig: terminal/PageList.zig: PageList bounded pruning after middle replacement preserves live serials
func TestBoundedPruningAfterMiddleReplacementPreservesLiveSerials(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(3 * stdSize)})

	for s.countPages() < 3 {
		s.Grow()
	}
	old := s.pages.first.next
	oldSerial := old.serial
	replacement := noErr2(s.IncreaseCapacity(old, Rehash))
	expect(t, replacement != old)
	expect(t, !s.NodeIsValid(old, oldSerial))

	// Prune the original first page and then the fresh middle replacement.
	for range 2 {
		fillLastPage(s)
		s.Grow()
		expectLiveSerialsValid(t, s)
	}
}

// zig: terminal/PageList.zig: PageList incremental compression restarts after earlier replacement
func TestIncrementalCompressionRestartsAfterEarlierReplacement(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, 3)

	s.CompressStep()
	s.CompressStep()
	expect(t, s.pages.first.Compressed())
	expect(t, s.pages.first.next.Compressed())

	// Replace a page before the still-valid continuation marker. The list's
	// allocation serial changes even though the marker itself remains, so the
	// next step must restart and inspect the replacement.
	oldFirst := s.pages.first
	oldSerial := oldFirst.serial
	replacement := noErr2(s.IncreaseCapacity(oldFirst, GraphemeBytes))
	expect(t, replacement.serial != oldSerial)
	expect(t, !replacement.Compressed())

	s.CompressStep()
	expect(t, replacement.Compressed())
}

// zig: terminal/PageList.zig: PageList incremental compression keeps progress after tail growth
func TestIncrementalCompressionKeepsProgressAfterTailGrowth(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, compressMaxInspected+1)
	s.CompressAll()
	s.compression.reset()
	s.compression.markActivity()

	expectedLast := s.pages.first
	for range compressMaxInspected - (1) {
		expectedLast = expectedLast.next
	}

	first := s.CompressStep()
	expectEq(t, first, true)
	expect(t, s.compression.hasLast)
	expectEq(t, s.compression.lastSerial, expectedLast.serial)

	// Allocate a new page at the active tail between steps. It is after the
	// continuation marker and must not restart progress through cold history.
	nextSerial := s.pageSerial
	for s.pageSerial == nextSerial {
		s.Grow()
	}
	continued := s.CompressStep()
	expectEq(t, continued, true)
	expect(t, s.compression.verifying)
}

// zig: terminal/PageList.zig: PageList memory usage
func TestMemoryUsage(t *testing.T) {
	// The source also checks the address space, which does not exist here.
	s := newList(t, Options{Cols: 80, Rows: 24})

	// A fresh list holds the preheated pool items, one of which backs
	// the only page.
	fresh := s.MemoryUsage()
	expectEq(t, fresh.Pages, s.countPages())
	expectEq(t, fresh.ResidentBytes, s.pageSize)
	expectEq(t, fresh.CompressedPages, 0)
	expectEq(t, fresh.CompressedBytes, 0)

	growColdPages(s, 2)
	before := s.MemoryUsage()
	expectEq(t, before.Pages, s.countPages())

	// Compression changes residency but not address space.
	s.CompressAll()
	compressed := s.MemoryUsage()
	expectEq(t, compressed.Pages, before.Pages)
	expect(t, compressed.ResidentBytes < before.ResidentBytes)
	expectEq(t, compressed.CompressedPages, 2)
	expect(t, compressed.CompressedBytes > 0)
	expectEq(t, compressed.ResidentBytes, s.MemoryStats().EstimatedResidentBytes())

	// The query itself never restores a page.
	expectEq(t, s.MemoryUsage(), compressed)

	// Reading a page restores it.
	s.pages.first.Page()
	restored := s.MemoryUsage()
	expectEq(t, restored.CompressedPages, 1)
	expect(t, restored.ResidentBytes > compressed.ResidentBytes)

	// Destroyed pages go back to the pool: the address space is kept but
	// the memory is no longer resident.
	s.eraseRows(point.History.At(0, 0), nil)
	erased := s.MemoryUsage()
	expect(t, erased.Pages < restored.Pages)
	expect(t, erased.ResidentBytes < restored.ResidentBytes)
}

// zig: terminal/PageList.zig: PageList memory stats do not restore compressed pages
func TestMemoryStatsDoNotRestoreCompressedPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, 2)

	before := s.MemoryStats()
	expectEq(t, before.ResidentPages, s.countPages())
	expectEq(t, before.CompressedPages, 0)
	expectEq(t, before.RawBytes, s.pageSize)
	expectEq(t, before.ResidentRawBytes, before.RawBytes)
	expectEq(t, before.DecommittedRawBytes, 0)
	expectEq(t, before.ResidentBackingBytes, s.pageSize)
	expectEq(t, before.EncodedBytes, 0)
	expectEq(t, before.EstimatedResidentBytes(), before.ResidentBackingBytes)
	expectEq(t, before.EstimatedSavings(), 0)

	s.CompressAll()
	first := s.pages.first
	expectEq(t, first.Compressed(), true)
	expect(t, first.PageIfResident() == nil)

	after := s.MemoryStats()
	expect(t, first.Compressed())
	expectEq(t, after.ResidentPages+after.CompressedPages, s.countPages())
	expectEq(t, after.CompressedPages, 2)
	expectEq(t, after.RawBytes, s.pageSize)
	expectEq(t, after.ResidentRawBytes+after.DecommittedRawBytes, after.RawBytes)
	expectEq(t, after.EstimatedResidentBytes(), after.ResidentBackingBytes+after.EncodedBytes)
	expectEq(t, after.EstimatedSavings(), after.DecommittedRawBytes-after.EncodedBytes)

	firstRawLen := first.page.TotalSize()
	firstEncodedLen := len(first.encoded)
	first.Page()
	expectEq(t, first.Compressed(), false)
	expect(t, first.PageIfResident() != nil)

	restored := s.MemoryStats()
	expectEq(t, restored.ResidentPages, after.ResidentPages+1)
	expectEq(t, restored.CompressedPages, after.CompressedPages-1)
	expectEq(t, restored.RawBytes, after.RawBytes)
	expectEq(t, restored.ResidentRawBytes, after.ResidentRawBytes+firstRawLen)
	expectEq(t, restored.DecommittedRawBytes, after.DecommittedRawBytes-firstRawLen)
	expectEq(t, restored.ResidentBackingBytes, after.ResidentBackingBytes+firstRawLen)
	expectEq(t, restored.EncodedBytes, after.EncodedBytes-firstEncodedLen)
}

// zig: terminal/PageList.zig: PageList preserved page keeps compressed storage
func TestPreservedPageKeepsCompressedStorage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	node := s.pages.first
	resident := node.Page()
	resident.Dirty = true
	*rowAndCell(resident, 3, 2).cell = page.NewCell('X')

	// A resident node is borrowed.
	expect(t, node.PagePreservingState() == resident)

	expected := contents(resident)

	expect(t, compressNode(node))
	stats := s.MemoryStats()
	expectedEncoded := bytes.Clone(node.encoded)

	// The source also checks what happens if there is no memory.

	preserved := node.PagePreservingState()
	expect(t, preserved != resident)
	bytesEqual(t, contents(preserved), expected)
	expect(t, preserved.Dirty)
	expectEq(t, rowAndCell(preserved, 3, 2).cell.Codepoint(), 'X')

	// The node still has the same compressed contents.
	expect(t, node.Compressed())
	expectEq(t, s.MemoryStats(), stats)
	expect(t, node.page == resident)
	bytesEqual(t, node.encoded, expectedEncoded)
}

// zig: terminal/PageList.zig: PageList memory stats include unused pool backing
func TestMemoryStatsIncludeUnusedPoolBacking(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Pool allocation ownership is based on the requested layout fitting in a
	// standard item. The Page itself exposes only the initialized prefix.
	node := s.createPage(page.NewCapacity(1, 1))
	expectEq(t, node.pooled, true)
	expect(t, node.Page().TotalSize() < stdSize)
	node.Page().Size.Rows = 1
	s.pages.append(node)
	s.totalRows++

	rawLen := node.page.TotalSize()
	before := s.MemoryStats()
	expect(t, before.RawBytes < s.pageSize)
	expectEq(t, before.ResidentRawBytes, before.RawBytes)
	expectEq(t, before.ResidentBackingBytes, s.pageSize)
	expectEq(t, before.EstimatedResidentBytes(), s.pageSize)

	expect(t, compressNode(node))
	encodedLen := len(node.encoded)
	compressed := s.MemoryStats()
	expectEq(t, compressed.RawBytes, before.RawBytes)
	expectEq(t, compressed.ResidentRawBytes, before.ResidentRawBytes-rawLen)
	expectEq(t, compressed.DecommittedRawBytes, rawLen)
	expectEq(t, compressed.ResidentBackingBytes, before.ResidentBackingBytes-rawLen)
	expectEq(t, compressed.EncodedBytes, encodedLen)
	expectEq(t, compressed.EstimatedResidentBytes(), before.EstimatedResidentBytes()-rawLen+encodedLen)
}

// zig: terminal/PageList.zig: PageList does not compress the mixed history and active page
func TestDoesNotCompressTheMixedHistoryAndActivePage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// One additional row creates history, but the history and all active rows
	// still share the first page. The active boundary therefore has a
	// historical prefix and must remain resident as one indivisible mapping.
	s.Grow()
	active := s.TopLeft(point.Active)
	expectEq(t, active.Node, s.pages.first)
	expect(t, active.Y > 0)

	s.CompressAll()
	expect(t, !s.pages.first.Compressed())
}

// zig: terminal/PageList.zig: PageList compresses only complete cold history pages
func TestCompressesOnlyCompleteColdHistoryPages(t *testing.T) {
	// More active rows than one page at these dimensions can hold ensures the
	// active area spans multiple nodes when the pass chooses its boundary.
	activeRows := int(initialCapacity(80).Rows) + 1
	s := newList(t, Options{Cols: 80, Rows: activeRows})
	growColdPages(s, 2)

	// Move the active top into the boundary page so it has both a historical
	// prefix and active rows while the active area still spans later pages.
	s.Grow()

	active := s.TopLeft(point.Active)
	activeNode := active.Node
	expect(t, active.Y > 0)
	expect(t, activeNode != s.pages.last)

	expectedCompressed := 0
	expectedRawBytes := 0
	current := s.pages.first
	for node := current; node != nil; node = node.next {
		if node == activeNode {
			break
		}
		expectedCompressed++
		expectedRawBytes += node.page.TotalSize()
	}
	expectEq(t, expectedCompressed, 2)

	first := s.pages.first
	*rowAndCell(first.Page(), 0, 0).cell = page.NewCell('X')
	expected := contents(first.Page())
	firstMemory := first.page
	pageSize := s.pageSize

	s.CompressAll()
	memory := s.MemoryStats()
	expectEq(t, memory.CompressedPages, expectedCompressed)
	expectEq(t, memory.DecommittedRawBytes, expectedRawBytes)
	expect(t, memory.EncodedBytes < memory.DecommittedRawBytes)
	expectEq(t, s.pageSize, pageSize)

	current = s.pages.first
	actualEncodedBytes := 0
	for node := current; node != nil; node = node.next {
		if node == activeNode {
			break
		}
		expect(t, node.Compressed())
		actualEncodedBytes += len(node.encoded)
	}
	expectEq(t, memory.EncodedBytes, actualEncodedBytes)
	current = activeNode
	for node := current; node != nil; node = node.next {
		expect(t, !node.Compressed())
	}
	expect(t, first.page == firstMemory)
	bytesEqual(t, contents(first.Page()), expected)
	expect(t, first.page == firstMemory)
}

// zig: terminal/PageList.zig: PageList lazily restores compressed history made active by resize
func TestLazilyRestoresCompressedHistoryMadeActiveByResize(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, 1)

	first := s.pages.first
	*rowAndCell(first.Page(), 0, 0).cell = page.NewCell('X')
	memoryPtr := first.page
	memoryLen := first.Page().TotalSize()
	pageSize := s.pageSize

	s.CompressAll()
	expect(t, first.Compressed())

	// Pull all scrollback into the active area by making the viewport as tall
	// as the complete screen. A row-only resize needs only page metadata, so
	// the newly active page can remain compressed until its contents are used.
	allRows := s.totalRows
	s.Resize(Resize{Rows: allRows})
	active := s.TopLeft(point.Active)
	expectEq(t, active.Node, first)
	expectEq(t, active.Y, 0)
	expect(t, first.Compressed())
	expectEq(t, s.pageSize, pageSize)

	// The compression pass must not reconsider the node now that it is active.
	// Content access follows the normal page boundary, which recommits and
	// restores the retained mapping before returning the cell.
	s.CompressAll()
	expect(t, first.Compressed())
	cell := must(s.GetCell(point.Active.At(0, 0)))
	expectEq(t, cell.Cell.Codepoint(), 'X')
	expect(t, !first.Compressed())
	expect(t, first.page == memoryPtr)
	expectEq(t, first.Page().TotalSize(), memoryLen)
	expectEq(t, s.pageSize, pageSize)
}

// zig: terminal/PageList.zig: PageList full and incremental compression skip a spanning viewport
func TestFullAndIncrementalCompressionSkipASpanningViewport(t *testing.T) {
	full := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(full, 3)

	incremental := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(incremental, 3)

	// Start near the end of the first page so the viewport intersects both
	// the first and second historical page mappings.
	first := full.pages.first
	overlapRows := full.rows / 2
	viewportRow := first.Rows() - overlapRows
	full.ScrollRow(viewportRow)
	incremental.ScrollRow(viewportRow)
	expect(t, full.TopLeft(point.Viewport).Node != must(full.BottomRight(point.Viewport)).Node)
	second := first.next
	expectEq(t, full.TopLeft(point.Viewport).Node, first)
	expectEq(t, must(full.BottomRight(point.Viewport)).Node, second)

	full.CompressAll()
	drain(incremental)
	expectEq(t, incremental.MemoryStats(), full.MemoryStats())
	expect(t, !first.Compressed())
	expect(t, !second.Compressed())

	fullActive := full.TopLeft(point.Active).Node
	incrementalActive := incremental.TopLeft(point.Active).Node
	fullNode := full.pages.first
	incrementalNode := incremental.pages.first
	for fullNode != fullActive {
		expectEq(t, incrementalNode.Compressed(), fullNode.Compressed())

		fullNode = fullNode.next
		incrementalNode = incrementalNode.next
	}
	expectEq(t, incrementalNode, incrementalActive)

	eligible := newCompressionIterator(full)
	compressedPages := 0
	for node := eligible.next(); node != nil; node = eligible.next() {
		compressedPages++
		expect(t, node.Compressed())
	}
	expect(t, compressedPages > 0)
}

// zig: terminal/PageList.zig: PageList cold compression continues after an incompressible page
func TestColdCompressionContinuesAfterAnIncompressiblePage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	growColdPages(s, 2)

	first := s.pages.first
	second := first.next
	randomize(first, 0x434F4C4450414745)

	pageSize := s.pageSize
	s.CompressAll()
	memory := s.MemoryStats()
	expectEq(t, memory.CompressedPages, 1)
	expect(t, !first.Compressed())
	expect(t, second.Compressed())
	expectEq(t, memory.DecommittedRawBytes, second.page.TotalSize())
	expect(t, memory.EncodedBytes < memory.DecommittedRawBytes)
	expectEq(t, s.pageSize, pageSize)

	// Failed resident candidates are deliberately retried on later passes,
	// while the successful page remains compressed and is skipped.
	s.CompressAll()
	expectEq(t, s.MemoryStats(), memory)
}

// zig: terminal/PageList.zig: PageList compression restores through page access
//
// The last step differs: Clone only reads the source pages, so the page stays
// compressed here (see "与来源的已知差异" in docs/port.md).
func TestCompressionRestoresThroughPageAccess(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	node := s.pages.first
	pg := node.Page()
	pg.Dirty = true
	*rowAndCell(pg, 3, 2).cell = page.NewCell('X')

	expected := contents(node.Page())
	memoryPtr := node.page
	memoryLen := pg.TotalSize()
	pageSize := s.pageSize

	expect(t, compressNode(node))
	expect(t, node.Compressed())
	expectEq(t, node.Rows(), 24)
	expectEq(t, node.Cols(), 80)
	expect(t, node.page == memoryPtr)
	expectEq(t, node.page.TotalSize(), memoryLen)
	expectEq(t, s.pageSize, pageSize)

	// Pin access restores the page without changing its retained mapping.
	pagePin := Pin{Node: node, X: 3, Y: 2}
	expectEq(t, pagePin.rac().cell.Codepoint(), 'X')
	expect(t, !node.Compressed())
	expect(t, node.page == memoryPtr)
	bytesEqual(t, contents(node.Page()), expected)
	expect(t, node.Page().Dirty)

	// Recompressing exercises reuse of the page-pool scratch item. Page
	// iterator chunks also restore before exposing row memory.
	expect(t, compressNode(node))
	pageIt := (Pin{Node: node}).PageIterator(RightDown, Pin{})
	chunk := must(pageIt.Next())
	expectEq(t, len(chunk.Rows()), node.Rows())
	expect(t, !node.Compressed())
	bytesEqual(t, contents(node.Page()), expected)

	// Read-only PageList operations read a copy and leave the page compressed.
	expect(t, compressNode(node))
	cloned := cloneList(t, s, CloneOptions{Top: point.Screen.At(0, 0)})
	expect(t, node.Compressed())
	expectEq(t, rowAndCell(cloned.pages.first.Page(), 3, 2).cell.Codepoint(), 'X')
	expect(t, cloned.pages.first.Page().Dirty)
}

// zig: terminal/PageList.zig: PageList compression uses temporary scratch for oversized pages
func TestCompressionUsesTemporaryScratchForOversizedPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	node := s.pages.first
	for node.Page().TotalSize() <= stdSize {
		node = noErr2(s.IncreaseCapacity(node, GraphemeBytes))
	}

	expected := contents(node.Page())
	memoryPtr := node.page
	memoryLen := node.Page().TotalSize()
	pageSize := s.pageSize

	expect(t, compressNode(node))
	expect(t, node.Compressed())
	expectEq(t, s.pageSize, pageSize)
	expect(t, node.page == memoryPtr)
	expectEq(t, node.page.TotalSize(), memoryLen)

	bytesEqual(t, contents(node.Page()), expected)
	expect(t, !node.Compressed())
	expect(t, node.page == memoryPtr)
}

// zig: terminal/PageList.zig: PageList compression leaves incompressible pages resident
func TestCompressionLeavesIncompressiblePagesResident(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	node := s.pages.first

	randomize(node, 0x504147454C495354)
	pageSize := s.pageSize

	expect(t, !compressNode(node))
	expect(t, !node.Compressed())
	expectEq(t, s.pageSize, pageSize)
}

// zig: terminal/PageList.zig: PageList reset discards malformed compressed data
func TestResetDiscardsMalformedCompressedData(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	node := s.pages.first
	expect(t, compressNode(node))
	for i := range node.encoded {
		node.encoded[i] = 0xFF
	}

	s.Reset()
	expect(t, !s.pages.first.Compressed())
	expectEq(t, s.countPages(), 1)
}

// zig: terminal/PageList.zig: PageList prune reuses malformed compressed page memory
func TestPruneReusesMalformedCompressedPageMemory(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(2 * stdSize)})

	// Allocate the second page so the first one can be pruned and reused.
	for s.pages.first == s.pages.last {
		s.Grow()
	}
	first := s.pages.first
	expect(t, compressNode(first))
	for i := range first.encoded {
		first.encoded[i] = 0xFF
	}

	reused := false
	growthLimit := int(s.pages.last.Capacity().Rows) + 1
	for range growthLimit {
		if newNode := s.Grow(); newNode != nil {
			if newNode == first {
				reused = true
				break
			}
		}
	}

	expect(t, reused)
	expectEq(t, s.pages.last, first)
	expect(t, !first.Compressed())
	expectEq(t, first.Rows(), 1)
	first.Page().AssertIntegrity()
}
