// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
)

// zig: terminal/PageList.zig: PageList pageIterator single page
func TestPageIteratorSinglePage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// The viewport should be within a single page
	expect(t, s.pages.first.next == nil)

	// Iterate the active area
	it := s.PageIterator(RightDown, point.Active.At(0, 0), nil)
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		expectEq(t, chunk.Start, 0)
		expectEq(t, chunk.End, s.rows)
	}

	// Should only have one chunk
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList pageIterator two pages
func TestPageIteratorTwoPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow to capacity
	page1Node := s.pages.last
	page1 := page1Node.Page()
	page1Node.Page().PauseIntegrityChecks(true)
	for range int(page1.Capacity().Rows) - int(page1.Size.Rows) {
		expect(t, s.Grow() == nil)
	}
	page1Node.Page().PauseIntegrityChecks(false)
	expect(t, s.Grow() != nil)

	// Iterate the active area
	it := s.PageIterator(RightDown, point.Active.At(0, 0), nil)
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		start := chunk.Node.Rows() - s.rows + 1
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, chunk.Node.Rows())
	}
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.last)
		start := 0
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, start+1)
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList pageIterator history two pages
func TestPageIteratorHistoryTwoPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow to capacity
	page1Node := s.pages.last
	page1 := page1Node.Page()
	page1Node.Page().PauseIntegrityChecks(true)
	for range int(page1.Capacity().Rows) - int(page1.Size.Rows) {
		expect(t, s.Grow() == nil)
	}
	page1Node.Page().PauseIntegrityChecks(false)
	expect(t, s.Grow() != nil)

	// Iterate the active area
	it := s.PageIterator(RightDown, point.History.At(0, 0), nil)
	{
		activeTl := s.TopLeft(point.Active)
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		start := 0
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, activeTl.Y)
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList pageIterator reverse single page
func TestPageIteratorReverseSinglePage(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// The viewport should be within a single page
	expect(t, s.pages.first.next == nil)

	// Iterate the active area
	it := s.PageIterator(LeftUp, point.Active.At(0, 0), nil)
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		expectEq(t, chunk.Start, 0)
		expectEq(t, chunk.End, s.rows)
	}

	// Should only have one chunk
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList pageIterator reverse two pages
func TestPageIteratorReverseTwoPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow to capacity
	page1Node := s.pages.last
	page1 := page1Node.Page()
	page1Node.Page().PauseIntegrityChecks(true)
	for range int(page1.Capacity().Rows) - int(page1.Size.Rows) {
		expect(t, s.Grow() == nil)
	}
	page1Node.Page().PauseIntegrityChecks(false)
	expect(t, s.Grow() != nil)

	// Iterate the active area
	it := s.PageIterator(LeftUp, point.Active.At(0, 0), nil)
	count := 0
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.last)
		start := 0
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, start+1)
		count += chunk.End - chunk.Start
	}
	{
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		start := chunk.Node.Rows() - s.rows + 1
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, chunk.Node.Rows())
		count += chunk.End - chunk.Start
	}
	expect(t, !okOf(it.Next()))
	expectEq(t, count, s.rows)
}

// zig: terminal/PageList.zig: PageList pageIterator reverse history two pages
func TestPageIteratorReverseHistoryTwoPages(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	// Grow to capacity
	page1Node := s.pages.last
	page1 := page1Node.Page()
	page1Node.Page().PauseIntegrityChecks(true)
	for range int(page1.Capacity().Rows) - int(page1.Size.Rows) {
		expect(t, s.Grow() == nil)
	}
	page1Node.Page().PauseIntegrityChecks(false)
	expect(t, s.Grow() != nil)

	// Iterate the active area
	it := s.PageIterator(LeftUp, point.History.At(0, 0), nil)
	{
		activeTl := s.TopLeft(point.Active)
		chunk := must(it.Next())
		expect(t, chunk.Node == s.pages.first)
		start := 0
		expectEq(t, chunk.Start, start)
		expectEq(t, chunk.End, activeTl.Y)
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList PageIterator reverse count includes row zero
func TestPageIteratorReverseCountIncludesRowZero(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2})

	it := PageIterator{row: s.TopLeft(point.Screen), count: 1, direction: LeftUp}
	chunk := must(it.Next())
	expectEq(t, chunk.Start, 0)
	expectEq(t, chunk.End, 1)
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList PageIterator count crosses page boundaries
func TestPageIteratorCountCrossesPageBoundaries(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})

	first := s.pages.first
	first.Page().PauseIntegrityChecks(true)
	for first.Rows() < int(first.Capacity().Rows) {
		s.Grow()
	}
	first.Page().PauseIntegrityChecks(false)
	second := s.Grow()

	down := PageIterator{row: Pin{Node: first, Y: first.Rows() - 1}, count: 2, direction: RightDown}
	{
		chunk := must(down.Next())
		expectEq(t, chunk.Node, first)
		expectEq(t, chunk.Start, first.Rows()-1)
		expectEq(t, chunk.End, first.Rows())
	}
	{
		chunk := must(down.Next())
		expectEq(t, chunk.Node, second)
		expectEq(t, chunk.Start, 0)
		expectEq(t, chunk.End, 1)
	}
	expect(t, !okOf(down.Next()))

	up := PageIterator{row: Pin{Node: second}, count: 2, direction: LeftUp}
	{
		chunk := must(up.Next())
		expectEq(t, chunk.Node, second)
		expectEq(t, chunk.Start, 0)
		expectEq(t, chunk.End, 1)
	}
	{
		chunk := must(up.Next())
		expectEq(t, chunk.Node, first)
		expectEq(t, chunk.Start, first.Rows()-1)
		expectEq(t, chunk.End, first.Rows())
	}
	expect(t, !okOf(up.Next()))
}

// zig: terminal/PageList.zig: PageList cellIterator
func TestCellIterator(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	it := s.CellIterator(RightDown, point.Screen.At(0, 0), nil)
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 0))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(1, 0))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 1))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(1, 1))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList cellIterator reverse
func TestCellIteratorReverse(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 2, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	for y := range s.rows {
		for x := range s.cols {
			rac := rowAndCell(pg, x, y)
			*rac.cell = page.NewCell(uint32(x))
		}
	}

	it := s.CellIterator(LeftUp, point.Screen.At(0, 0), nil)
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(1, 1))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 1))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(1, 0))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 0))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator left_up
func TestPromptIteratorLeftUp(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	// Normal prompt
	{
		rac := rowAndCell(pg, 0, 3)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	// Continuation
	{
		rac := rowAndCell(pg, 0, 6)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	{
		rac := rowAndCell(pg, 0, 7)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	{
		rac := rowAndCell(pg, 0, 8)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	// Broken continuation that has non-prompts in between
	{
		rac := rowAndCell(pg, 0, 12)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}

	it := s.PromptIterator(LeftUp, point.Screen.At(0, 0), nil)
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 12))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 6))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 3))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator right_down
func TestPromptIteratorRightDown(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()
	// Normal prompt
	{
		rac := rowAndCell(pg, 0, 3)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	// Continuation (prompt on row 6, continuation on rows 7-8)
	{
		rac := rowAndCell(pg, 0, 6)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	{
		rac := rowAndCell(pg, 0, 7)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	{
		rac := rowAndCell(pg, 0, 8)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	// Broken continuation that has non-prompts in between (orphaned continuation at row 12)
	{
		rac := rowAndCell(pg, 0, 12)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}

	it := s.PromptIterator(RightDown, point.Screen.At(0, 0), nil)
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 3))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 6))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 12))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator right_down continuation at start
func TestPromptIteratorRightDownContinuationAtStart(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt continuation at row 0 (no prior rows - simulates trimmed scrollback)
	{
		rac := rowAndCell(pg, 0, 0)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	{
		rac := rowAndCell(pg, 0, 1)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	// Normal prompt later
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	it := s.PromptIterator(RightDown, point.Screen.At(0, 0), nil)
	{
		// Should return the first continuation line since there's no prior prompt
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 0))
	}
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 5))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator right_down with prompt before continuation
func TestPromptIteratorRightDownWithPromptBeforeContinuation(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 2, continuation on rows 3-4
	// Starting iteration from row 3 should still find the prompt at row 2
	{
		rac := rowAndCell(pg, 0, 2)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	{
		rac := rowAndCell(pg, 0, 3)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}
	{
		rac := rowAndCell(pg, 0, 4)
		rac.row.SetSemanticPrompt(page.PromptContinuation)
	}

	// Start iteration from row 3 (middle of the continuation)
	// Since we start on a continuation line, we treat it as the prompt start
	// (handles case where scrollback pruned the actual prompt)
	it := s.PromptIterator(RightDown, point.Screen.At(0, 3), nil)
	{
		p := must(it.Next())
		// Returns row 3 since that's the first prompt-related line we encounter
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 3))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator right_down limit inclusive
func TestPromptIteratorRightDownLimitInclusive(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Iterate with limit at row 5 (the prompt row) - should include it
	it := s.PromptIterator(RightDown, point.Screen.At(0, 0), new(point.Screen.At(0, 5)))
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 5))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList promptIterator left_up limit inclusive
func TestPromptIteratorLeftUpLimitInclusive(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Iterate with limit at row 10 (the prompt row) - should include it
	// tl_pt is the limit (upper bound), bl_pt is the start point for left_up
	it := s.PromptIterator(LeftUp, point.Screen.At(0, 10), new(point.Screen.At(0, 15)))
	{
		p := must(it.Next())
		expectEq(t, must(s.PointFromPin(point.Screen, p)), point.Screen.At(0, 10))
	}
	expect(t, !okOf(it.Next()))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent prompt
func TestHighlightSemanticContentPrompt(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// Start the prompt for the first 5 cols
		for x := range 5 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'A', semantic: page.SemanticPromptContent}.cell()
		}

		// Next 3 let's make input
		for x := 5; x < 8; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'B', semantic: page.SemanticInput}.cell()
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(2, 5))), page.SemanticPromptContent))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(0, 5))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(7, 5))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent prompt with output
func TestHighlightSemanticContentPromptWithOutput(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// First 3 cols are prompt
		for x := range 3 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		// Next 4 are input
		for x := 3; x < 7; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'l', semantic: page.SemanticInput}.cell()
		}

		// Rest is output (shouldn't be included in prompt highlight)
		for x := 7; x < 10; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting from prompt should include prompt and input, but stop at output
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticPromptContent))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(0, 5))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(6, 5))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent prompt multiline
func TestHighlightSemanticContentPromptMultiline(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt starts on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// First row is all prompt
		for x := range 10 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}
	}
	// Row 6 continues with input
	{
		for x := range 5 {
			cell := rowAndCell(pg, x, 6).cell
			*cell = cellOf{cp: 'c', semantic: page.SemanticInput}.cell()
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting should span both rows
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(2, 5))), page.SemanticPromptContent))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(0, 5))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(4, 6))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent prompt only
func TestHighlightSemanticContentPromptOnly(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5 with only prompt content (no input)
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		for x := range 5 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting should only include the prompt cells
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticPromptContent))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(0, 5))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(4, 5))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent prompt to end of screen
func TestHighlightSemanticContentPromptToEndOfScreen(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Single prompt on row 15, no following prompt
	{
		rac := rowAndCell(pg, 0, 15)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		for x := range 3 {
			cell := rowAndCell(pg, x, 15).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		for x := 3; x < 8; x++ {
			cell := rowAndCell(pg, x, 15).cell
			*cell = cellOf{cp: 'c', semantic: page.SemanticInput}.cell()
		}
	}

	// Highlighting should include prompt and input up to column 7
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 15))), page.SemanticPromptContent))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(0, 15))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(7, 15))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent input basic
func TestHighlightSemanticContentInputBasic(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// First 3 cols are prompt
		for x := range 3 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		// Next 5 are input
		for x := 3; x < 8; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'l', semantic: page.SemanticInput}.cell()
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting input should only include input cells
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticInput))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(3, 5))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(7, 5))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent input with output
func TestHighlightSemanticContentInputWithOutput(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// First 2 cols are prompt
		for x := range 2 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		// Next 3 are input
		for x := 2; x < 5; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'c', semantic: page.SemanticInput}.cell()
		}

		// Rest is output
		for x := 5; x < 10; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting input should stop at output
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticInput))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(2, 5))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(4, 5))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent input multiline with continuation
func TestHighlightSemanticContentInputMultilineWithContinuation(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// First 2 cols are prompt
		for x := range 2 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		// Rest is input
		for x := 2; x < 10; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'c', semantic: page.SemanticInput}.cell()
		}
	}
	// Row 6 has continuation prompt then more input
	{
		// Continuation prompt
		for x := range 2 {
			cell := rowAndCell(pg, x, 6).cell
			*cell = cellOf{cp: '>', semantic: page.SemanticPromptContent}.cell()
		}

		// More input
		for x := 2; x < 6; x++ {
			cell := rowAndCell(pg, x, 6).cell
			*cell = cellOf{cp: 'd', semantic: page.SemanticInput}.cell()
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting input should span both rows, skipping continuation prompts
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticInput))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(2, 5))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(5, 6))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent input no input returns null
func TestHighlightSemanticContentInputNoInputReturnsNull(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5 with only prompt, then immediately output
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// First 3 cols are prompt
		for x := range 3 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		// Rest is output (no input!)
		for x := 3; x < 10; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting input should return null when there's no input
	_, ok := s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticInput)
	expect(t, !ok)
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent input to end of screen
func TestHighlightSemanticContentInputToEndOfScreen(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Single prompt on row 15, no following prompt
	{
		rac := rowAndCell(pg, 0, 15)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		for x := range 2 {
			cell := rowAndCell(pg, x, 15).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		for x := 2; x < 7; x++ {
			cell := rowAndCell(pg, x, 15).cell
			*cell = cellOf{cp: 'c', semantic: page.SemanticInput}.cell()
		}
	}

	// Highlighting input with no following prompt
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 15))), page.SemanticInput))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(2, 15))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(6, 15))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent input prompt only returns null
func TestHighlightSemanticContentInputPromptOnlyReturnsNull(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5 with only prompt content, no input or output
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// All cells are prompt
		for x := range 10 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}
	}
	// Mark rows 6-9 as prompt to ensure no input before next prompt
	{
		for y := 6; y < 10; y++ {
			for x := range 10 {
				cell := rowAndCell(pg, x, y).cell
				cell.SetSemanticContent(page.SemanticPromptContent)
			}
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting input should return null when there's only prompts
	_, ok := s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticInput)
	expect(t, !ok)
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent output basic
func TestHighlightSemanticContentOutputBasic(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// First 2 cols are prompt
		for x := range 2 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		// Next 3 are input
		for x := 2; x < 5; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'l', semantic: page.SemanticInput}.cell()
		}

		// Cols 5-7 are output
		for x := 5; x < 8; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
		}

		// Mark remaining cells as prompt to bound the output
		for x := 8; x < 10; x++ {
			cell := rowAndCell(pg, x, 5).cell
			cell.SetSemanticContent(page.SemanticPromptContent)
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting output should only include output cells
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticOutput))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(5, 5))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(7, 5))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent output multiline
func TestHighlightSemanticContentOutputMultiline(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// First 2 cols are prompt
		for x := range 2 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		// Next 2 are input
		for x := 2; x < 4; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'l', semantic: page.SemanticInput}.cell()
		}

		// Rest of row 5 is output
		for x := 4; x < 10; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
		}
	}
	// Row 6 is all output
	{
		for x := range 10 {
			cell := rowAndCell(pg, x, 6).cell
			*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
		}
	}
	// Row 7 has partial output then input to bound it
	{
		for x := range 5 {
			cell := rowAndCell(pg, x, 7).cell
			*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
		}
		for x := 5; x < 10; x++ {
			cell := rowAndCell(pg, x, 7).cell
			cell.SetSemanticContent(page.SemanticInput)
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting output should span multiple rows
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticOutput))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(4, 5))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(4, 7))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent output stops at next prompt
func TestHighlightSemanticContentOutputStopsAtNextPrompt(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// First 2 cols are prompt
		for x := range 2 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		// Next 2 are input
		for x := 2; x < 4; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'l', semantic: page.SemanticInput}.cell()
		}

		// Rest is output
		for x := 4; x < 10; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
		}
	}
	// Row 6 has output then prompt starts
	{
		for x := range 3 {
			cell := rowAndCell(pg, x, 6).cell
			*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
		}
		// Next prompt marker on same row
		for x := 3; x < 6; x++ {
			cell := rowAndCell(pg, x, 6).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}
	}
	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting output should stop before prompt/input
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticOutput))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(4, 5))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(2, 6))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent output to end of screen
func TestHighlightSemanticContentOutputToEndOfScreen(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Single prompt on row 15, no following prompt
	{
		rac := rowAndCell(pg, 0, 15)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		for x := range 2 {
			cell := rowAndCell(pg, x, 15).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		for x := 2; x < 4; x++ {
			cell := rowAndCell(pg, x, 15).cell
			*cell = cellOf{cp: 'c', semantic: page.SemanticInput}.cell()
		}

		for x := 4; x < 10; x++ {
			cell := rowAndCell(pg, x, 15).cell
			*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
		}
	}
	// Row 16 has output then prompt to bound it
	{
		for x := range 8 {
			cell := rowAndCell(pg, x, 16).cell
			*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
		}
		for x := 8; x < 10; x++ {
			cell := rowAndCell(pg, x, 16).cell
			cell.SetSemanticContent(page.SemanticPromptContent)
		}
	}

	// Highlighting output with no following prompt
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 15))), page.SemanticOutput))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(4, 15))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(7, 16))
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent output no output returns null
func TestHighlightSemanticContentOutputNoOutputReturnsNull(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5 with only prompt and input, no output
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// First 3 cols are prompt
		for x := range 3 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}

		// Rest is input (must explicitly mark all cells to avoid default .output)
		for x := 3; x < 10; x++ {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: 'c', semantic: page.SemanticInput}.cell()
		}
	}
	// Mark rows 6-9 as input to ensure no output between prompts
	{
		for y := 6; y < 10; y++ {
			for x := range 10 {
				cell := rowAndCell(pg, x, y).cell
				cell.SetSemanticContent(page.SemanticInput)
			}
		}
	}
	// Prompt on row 10 (no output between prompts)
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting output should return null when there's no output
	_, ok := s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticOutput)
	expect(t, !ok)
}

// zig: terminal/PageList.zig: PageList highlightSemanticContent output skips empty cells
func TestHighlightSemanticContentOutputSkipsEmptyCells(t *testing.T) {
	// Tests that empty cells with default .output semantic content are
	// not selected as output. This can happen when a prompt/input line
	// doesn't fill the entire row - trailing cells have default .output.
	s := newList(t, Options{Cols: 10, Rows: 20, MaxSize: new(0)})
	expect(t, s.pages.first == s.pages.last)
	pg := s.pages.first.Page()

	// Prompt on row 5 - only fills first 3 cells, rest are empty with default .output
	{
		rac := rowAndCell(pg, 0, 5)
		rac.row.SetSemanticPrompt(page.PromptPrimary)

		// First 3 cols are prompt with text
		for x := range 3 {
			cell := rowAndCell(pg, x, 5).cell
			*cell = cellOf{cp: '$', semantic: page.SemanticPromptContent}.cell()
		}
		// Cells 3-9 are empty (codepoint = 0) with default .output semantic content
		// This simulates what happens when a short prompt is written
	}

	// Row 6 has input (short, doesn't fill line)
	{
		for x := range 4 {
			cell := rowAndCell(pg, x, 6).cell
			*cell = cellOf{cp: 'l', semantic: page.SemanticInput}.cell()
		}
		// Cells 4-9 are empty with default .output
	}

	// Row 7-8 have actual output with text
	{
		for y := 7; y < 9; y++ {
			for x := range 5 {
				cell := rowAndCell(pg, x, y).cell
				*cell = cellOf{cp: 'o', semantic: page.SemanticOutput}.cell()
			}
		}
	}

	// Prompt on row 10
	{
		rac := rowAndCell(pg, 0, 10)
		rac.row.SetSemanticPrompt(page.PromptPrimary)
	}

	// Highlighting output should skip empty cells on rows 5-6 and find
	// the actual output starting at row 7
	hl := must(s.SemanticHighlight(must(s.Pin(point.Screen.At(0, 5))), page.SemanticOutput))
	// Output should start at row 7, not row 5 (where empty cells have default .output)
	expectEq(t, must(s.PointFromPin(point.Screen, hl.Start)), point.Screen.At(0, 7))
	expectEq(t, must(s.PointFromPin(point.Screen, hl.End)), point.Screen.At(4, 8))
}
