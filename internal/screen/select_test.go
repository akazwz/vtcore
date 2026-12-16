// Ported from Ghostty src/terminal/Screen.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"testing"

	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// zig: terminal/Screen.zig: Screen: scrolling moves selection
func TestScrollingMovesSelection(t *testing.T) {
	s := newScreen(t, 5, 3, 1)
	s.write("1ABCD\n2EFGH\n3IJKL")

	// Select a single line
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(0, 1))), must(s.Pages.Pin(point.Active.At(s.Pages.Cols()-1, 1))), false)))

	// Scroll down, should still be bottom
	s.CursorDownScroll()

	// Our selection should've moved up
	{
		sel := s.Selection()
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(s.Pages.Cols()-1, 0))
	}
	{
		// Test our contents rotated
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL")
	}

	// Scrolling to the bottom does nothing
	s.ScrollActive()

	// Our selection should've stayed the same
	{
		sel := s.Selection()
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(s.Pages.Cols()-1, 0))
	}
	{
		// Test our contents rotated
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL")
	}

	// Scroll up again
	s.CursorDownScroll()
	{
		// Test our contents rotated
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "3IJKL")
	}

	// Our selection should be null because it left the screen.
	{
		sel := s.Selection()
		expect(t, !okOf(s.Pages.PointFromPin(point.Active, sel.Start())))
		expect(t, !okOf(s.Pages.PointFromPin(point.Active, sel.End())))
	}
}

// zig: terminal/Screen.zig: Screen: cursorScrollRegionUp moves selection
func TestCursorScrollRegionUpMovesSelection(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	s.write("1ABCD\n2EFGH\n3IJKL\n4MNOP\n5QRST")

	// Select the second row.
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(0, 1))), must(s.Pages.Pin(point.Active.At(s.Pages.Cols()-1, 1))), false)))
	s.CursorAbsolute(0, 2)
	s.CursorScrollRegionUp(2)

	// Our selection should've moved up with its row.
	{
		sel := s.Selection()
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(s.Pages.Cols()-1, 0))
	}
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL\n\n4MNOP\n5QRST")
	}
}

// zig: terminal/Screen.zig: Screen: clone contains full selection
func TestCloneContainsFullSelection(t *testing.T) {
	s := newScreen(t, 5, 3, 1)
	s.write("1ABCD\n2EFGH\n3IJKL")

	// Select a single line
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(0, 1))), must(s.Pages.Pin(point.Active.At(s.Pages.Cols()-1, 1))), false)))

	// Clone
	s2 := s.Clone(point.Active.At(0, 0), nil)

	// Our selection should remain valid
	{
		sel := s2.Selection()
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 1))
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(s2.Pages.Cols()-1, 1))
	}
}

// zig: terminal/Screen.zig: Screen: clone contains none of selection
func TestCloneContainsNoneOfSelection(t *testing.T) {
	s := newScreen(t, 5, 3, 1)
	s.write("1ABCD\n2EFGH\n3IJKL")

	// Select a single line
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(0, 0))), must(s.Pages.Pin(point.Active.At(s.Pages.Cols()-1, 0))), false)))

	// Clone
	s2 := s.Clone(point.Active.At(0, 1), nil)

	// Our selection should be null
	expect(t, s2.Selection() == nil)
}

// zig: terminal/Screen.zig: Screen: clone contains selection start cutoff
func TestCloneContainsSelectionStartCutoff(t *testing.T) {
	s := newScreen(t, 5, 3, 1)
	s.write("1ABCD\n2EFGH\n3IJKL")

	// Select a single line
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(0, 0))), must(s.Pages.Pin(point.Active.At(s.Pages.Cols()-1, 1))), false)))

	// Clone
	s2 := s.Clone(point.Active.At(0, 1), nil)

	// Our selection should remain valid
	{
		sel := s2.Selection()
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 0))
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(s2.Pages.Cols()-1, 0))
	}
}

// zig: terminal/Screen.zig: Screen: clone contains selection end cutoff
func TestCloneContainsSelectionEndCutoff(t *testing.T) {
	s := newScreen(t, 5, 3, 1)
	s.write("1ABCD\n2EFGH\n3IJKL")

	// Select a single line
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(0, 1))), must(s.Pages.Pin(point.Active.At(2, 2))), false)))

	// Clone
	s2 := s.Clone(point.Active.At(0, 0), ptr(point.Active.At(0, 1)))

	// Our selection should remain valid
	{
		sel := s2.Selection()
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 1))
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(s2.Pages.Cols()-1, 2))
	}
}

// zig: terminal/Screen.zig: Screen: clone contains selection end cutoff reversed
func TestCloneContainsSelectionEndCutoffReversed(t *testing.T) {
	s := newScreen(t, 5, 3, 1)
	s.write("1ABCD\n2EFGH\n3IJKL")

	// Select a single line
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(2, 2))), must(s.Pages.Pin(point.Active.At(0, 1))), false)))

	// Clone
	s2 := s.Clone(point.Active.At(0, 0), ptr(point.Active.At(0, 1)))

	// Our selection should remain valid
	{
		sel := s2.Selection()
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 1))
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(s2.Pages.Cols()-1, 2))
	}
}

// zig: terminal/Screen.zig: Screen: clone contains subset of selection
func TestCloneContainsSubsetOfSelection(t *testing.T) {
	s := newScreen(t, 5, 4, 1)
	s.write("1ABCD\n2EFGH\n3IJKL\n4ABCD")

	// Select the full screen
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(0, 0))), must(s.Pages.Pin(point.Active.At(0, 3))), false)))

	// Clone
	s2 := s.Clone(point.Active.At(0, 1), ptr(point.Active.At(0, 2)))

	// Our selection should remain valid
	{
		sel := s2.Selection()
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 0))
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(s2.Pages.Cols()-1, 3))
	}
}

// zig: terminal/Screen.zig: Screen: clone clamps clipped selections to mixed-width pages
func TestCloneClampsClippedSelectionsToMixedWidthPages(t *testing.T) {
	s := newScreen(t, 4, 3, 0)
	first := s.Pages.First()
	noErr(t, s.Pages.Split(pagelist.Pin{Node: first, Y: 2}))
	noErr(t, s.Pages.Split(pagelist.Pin{Node: first, Y: 1}))
	middle := first.Next()
	last := middle.Next()
	middle.Page().Size.Cols = 2
	s.Select(ptr(NewSelection(pagelist.Pin{Node: first}, pagelist.Pin{Node: last, X: 3}, false)))
	linear := s.Clone(point.Screen.At(0, 0), ptr(point.Screen.At(0, 1)))
	linearEnd := linear.Selection().End()
	_ = rowAndCell(linearEnd)
	expectEq(t, linearEnd.X, 1)
	s.Select(ptr(NewSelection(pagelist.Pin{Node: first, X: 3}, pagelist.Pin{Node: last, X: 3}, true)))
	rectangle := s.Clone(point.Screen.At(0, 1), nil)
	rectangleStart := rectangle.Selection().Start()
	_ = rowAndCell(rectangleStart)
	expectEq(t, rectangleStart.X, 1)
}

// zig: terminal/Screen.zig: Screen: clone contains subset of rectangle selection
func TestCloneContainsSubsetOfRectangleSelection(t *testing.T) {
	s := newScreen(t, 5, 4, 1)
	s.write("1ABCD\n2EFGH\n3IJKL\n4ABCD")

	// Select the full screen from x=1 to x=3
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(1, 0))), must(s.Pages.Pin(point.Active.At(3, 3))), true)))

	// Clone
	s2 := s.Clone(point.Active.At(0, 1), ptr(point.Active.At(0, 2)))

	// Our selection should remain valid and be properly clipped
	// preserving the columns of the start and end points of the
	// selection.
	{
		sel := s2.Selection()
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(1, 0))
		expectEq(t, must(s2.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(3, 3))
	}
}

// zig: terminal/Screen.zig: Screen: select untracked
func TestSelectUntracked(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("ABC  DEF\n 123\n456")
	expect(t, s.Selection() == nil)
	tracked := len(s.Pages.TrackedPins())
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(0, 0))), must(s.Pages.Pin(point.Active.At(3, 0))), false)))
	expectEq(t, len(s.Pages.TrackedPins()), tracked+2)
	s.Select(nil)
	expectEq(t, len(s.Pages.TrackedPins()), tracked)
}

// zig: terminal/Screen.zig: Screen: select replaces existing pins
func TestSelectReplacesExistingPins(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("ABC  DEF\n 123\n456")
	tracked := len(s.Pages.TrackedPins())
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(0, 0))), must(s.Pages.Pin(point.Active.At(3, 0))), false)))
	expectEq(t, len(s.Pages.TrackedPins()), tracked+2)

	// Replacing the selection must untrack the prior selection's pins
	// rather than leak them.
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(0, 1))), must(s.Pages.Pin(point.Active.At(2, 1))), false)))
	expectEq(t, len(s.Pages.TrackedPins()), tracked+2)
}

// zig: terminal/Screen.zig: Screen: reselecting tracked selection preserves its pins
func TestReselectingTrackedSelectionPreservesItsPins(t *testing.T) {
	s := newScreen(t, 10, 2, 0)
	s.Select(ptr(NewSelection(must(s.Pages.Pin(point.Active.At(1, 0))), must(s.Pages.Pin(point.Active.At(3, 0))), false)))
	s.Select(s.Selection())
	expectEq(t, s.Selection().Order(s), Forward)
}

// zig: terminal/Screen.zig: Screen: selectAll
func TestSelectAll(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	{
		s.write("ABC  DEF\n 123\n456")
		sel := must(s.SelectAll())
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 2))
	}
	{
		s.write("\nFOO\n BAR\n BAZ\n QWERTY\n 12345678")
		sel := must(s.SelectAll())
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(8, 7))
	}
}

// zig: terminal/Screen.zig: Screen: selectLine
func TestSelectLine(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("ABC  DEF\n 123\n456")

	// Outside of active area
	// try testing.expect(s.selectLine(.{ .x = 13, .y = 0 }) == null);
	// try testing.expect(s.selectLine(.{ .x = 0, .y = 5 }) == null);
	// Going forward
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(0, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(7, 0))
	}

	// Going backward
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(7, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(7, 0))
	}

	// Going forward and backward
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(3, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(7, 0))
	}

	// Outside active area
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(9, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(7, 0))
	}
}

// zig: terminal/Screen.zig: Screen: selectLine across soft-wrap
func TestSelectLineAcrossSoftWrap(t *testing.T) {
	s := newScreen(t, 5, 10, 0)
	s.write(" 12 34012   \n 123")

	// Going forward
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(1, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(3, 1))
	}
}

// zig: terminal/Screen.zig: Screen: selectLine across full soft-wrap
func TestSelectLineAcrossFullSoftWrap(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	s.write("1ABCD2EFGH\n3IJKL")
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(2, 1))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(4, 1))
	}
}

// zig: terminal/Screen.zig: Screen: selectLine across soft-wrap ignores blank lines
func TestSelectLineAcrossSoftWrapIgnoresBlankLines(t *testing.T) {
	s := newScreen(t, 5, 10, 0)
	s.write(" 12 34012             \n 123")

	// Going forward
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(1, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(3, 1))
	}

	// Going backward
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(1, 1))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(3, 1))
	}

	// Going forward and backward
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(3, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(3, 1))
	}
}

// zig: terminal/Screen.zig: Screen: selectLine disabled whitespace trimming
func TestSelectLineDisabledWhitespaceTrimming(t *testing.T) {
	s := newScreen(t, 5, 10, 0)
	s.write(" 12 34012   \n 123")

	// Going forward
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(1, 0))), Whitespace: nil, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(4, 2))
	}

	// Non-wrapped
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(1, 3))), Whitespace: nil, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 3))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(4, 3))
	}
}

// zig: terminal/Screen.zig: Screen: selectLine with scrollback
func TestSelectLineWithScrollback(t *testing.T) {
	s := newScreen(t, 2, 3, 5)
	s.write("1A\n2B\n3C\n4D\n5E")

	// Selecting first line
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(0, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(1, 0))
	}

	// Selecting last line
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(0, 2))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 2))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(1, 2))
	}
}

// https://github.com/mitchellh/ghostty/issues/1329
//
// zig: terminal/Screen.zig: Screen: selectLine semantic prompt boundary
func TestSelectLineSemanticPromptBoundary(t *testing.T) {
	s := newScreen(t, 5, 10, 0)
	s.write("ABCDE\n")
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("A    ")
	s.CursorSetOutput()
	s.write("> ")
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "ABCDE\nA    \n> ")
	}

	// Selecting output stops at the prompt even if soft-wrapped
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(1, 1))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		contents := s.SelectionString(sel, false, nil)
		expected := "A"
		expectEq(t, contents, expected)
	}
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(1, 2))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 2))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(0, 2))
	}
}

// zig: terminal/Screen.zig: Screen: selectLine semantic boundary around unwritten cells
func TestSelectLineSemanticBoundaryAroundUnwrittenCells(t *testing.T) {
	s := newScreen(t, 5, 1, 0)
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("x")
	s.CursorRight(2)
	s.write("m")
	for x := 1; x < 3; x++ {
		pin := must(s.Pages.Pin(point.Active.At(x, 0)))
		expect(t, !okOf(s.SelectLine(SelectLine{Pin: pin, Whitespace: DefaultLineWhitespace, SemanticBoundary: true})))
	}
}

// zig: terminal/Screen.zig: Screen: selectLine semantic prompt to input boundary
func TestSelectLineSemanticPromptToInputBoundary(t *testing.T) {
	s := newScreen(t, 10, 5, 0)

	// Write prompt followed by user input on same row: "$>command"
	// Using non-whitespace to avoid whitespace trimming affecting the test
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("$>")
	s.CursorSetInput(false)
	s.write("command")

	// Selecting from prompt should only select prompt
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(0, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(1, 0))
	}

	// Selecting from input should only select input
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(5, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(2, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(8, 0))
	}
}

// zig: terminal/Screen.zig: Screen: selectLine semantic input to output boundary
func TestSelectLineSemanticInputToOutputBoundary(t *testing.T) {
	s := newScreen(t, 10, 5, 0)

	// Row 0: user input
	s.CursorSetInput(false)
	s.write("ls -la\n")

	// Row 1: command output
	s.CursorSetOutput()
	s.write("file.txt")

	// Selecting from input should only select input
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(2, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		contents := s.SelectionString(sel, false, nil)
		expectEq(t, contents, "ls -la")
	}

	// Selecting from output should only select output
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(2, 1))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		contents := s.SelectionString(sel, false, nil)
		expectEq(t, contents, "file.txt")
	}
}

// zig: terminal/Screen.zig: Screen: selectLine semantic mid-row boundary
func TestSelectLineSemanticMidRowBoundary(t *testing.T) {
	s := newScreen(t, 10, 5, 0)

	// Single row with output then prompt then input: "out$>cmd"
	// Using non-whitespace to avoid whitespace trimming affecting the test
	s.CursorSetOutput()
	s.write("out")
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("$>")
	s.CursorSetInput(false)
	s.write("cmd")

	// Selecting from output should stop at prompt
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(1, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(2, 0))
	}

	// Selecting from prompt should only select prompt
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(3, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(3, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(4, 0))
	}

	// Selecting from input should only select input
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(6, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(5, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(7, 0))
	}
}

// zig: terminal/Screen.zig: Screen: selectLine semantic boundary soft-wrap with mid-row transition
func TestSelectLineSemanticBoundarySoftWrapWithMidRowTransition(t *testing.T) {
	s := newScreen(t, 5, 5, 0)

	// Row 0: prompt "$ " + input "cmd" (soft-wraps)
	// Row 1: input continues "12" + output "out"
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("$ ")
	s.CursorSetInput(false)
	s.write("cmd12")
	s.CursorSetOutput()
	s.write("out")

	// Verify layout
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "$ cmd\n12out")
	}

	// Selecting from input on row 0 should get all input across soft-wrap
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(3, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		contents := s.SelectionString(sel, false, nil)
		expectEq(t, contents, "cmd12")
	}

	// Selecting from input on row 1 should get all input across soft-wrap
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(0, 1))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		contents := s.SelectionString(sel, false, nil)
		expectEq(t, contents, "cmd12")
	}

	// Selecting from output should only get output
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(3, 1))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		contents := s.SelectionString(sel, false, nil)
		expectEq(t, contents, "out")
	}
}

// zig: terminal/Screen.zig: Screen: selectLine semantic boundary disabled
func TestSelectLineSemanticBoundaryDisabled(t *testing.T) {
	s := newScreen(t, 10, 5, 0)

	// Write prompt followed by input
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("$ ")
	s.CursorSetInput(false)
	s.write("command")

	// With semantic_prompt_boundary = false, should select entire line
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(0, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: false}))
		contents := s.SelectionString(sel, false, nil)
		expectEq(t, contents, "$ command")
	}
}

// zig: terminal/Screen.zig: Screen: selectLine semantic boundary first cell of row
func TestSelectLineSemanticBoundaryFirstCellOfRow(t *testing.T) {
	s := newScreen(t, 5, 5, 0)

	// Row 0: input that soft-wraps
	// Row 1: output starts at first cell
	s.CursorSetInput(false)
	s.write("12345")
	s.CursorSetOutput()
	s.write("ABCDE")

	// Verify soft-wrap happened
	{
		pin := must(s.Pages.Pin(point.Active.At(0, 0)))
		row := rowAndCell(pin).Row
		expect(t, row.Wrap())
	}

	// Selecting from input should stop before output on row 1
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(2, 0))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(4, 0))
	}

	// Selecting from output should only get output
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(2, 1))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(4, 1))
	}
}

// zig: terminal/Screen.zig: Screen: selectLine semantic boundary across mixed-width pages
func TestSelectLineSemanticBoundaryAcrossMixedWidthPages(t *testing.T) {
	s := newScreen(t, 4, 2, 0)
	s.CursorSetInput(false)
	s.write("ABCD")
	s.CursorSetOutput()
	s.write("E")
	first := s.Pages.First()
	noErr(t, s.Pages.Split(pagelist.Pin{Node: first, Y: 1}))
	second := first.Next()
	first.Page().Size.Cols = 2
	s.Pages.PauseIntegrityChecks(true)
	defer func() {
		s.Pages.PauseIntegrityChecks(false)
	}()
	expectEq(t, first.Cols(), 2)
	expectEq(t, second.Cols(), 4)
	sel := must(s.SelectLine(SelectLine{Pin: pagelist.Pin{Node: first, X: 1}, Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
	expect(t, (pagelist.Pin{Node: first, X: 0}).Eql(sel.Start()))
	expect(t, (pagelist.Pin{Node: first, X: 1}).Eql(sel.End()))
}

// zig: terminal/Screen.zig: Screen: selectLine semantic all same content
func TestSelectLineSemanticAllSameContent(t *testing.T) {
	s := newScreen(t, 5, 5, 0)

	// All prompt content that soft-wraps
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("prompt text")

	// Verify soft-wrap
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "promp\nt tex\nt")
	}

	// Should select all prompt content across soft-wraps
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(2, 1))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		contents := s.SelectionString(sel, false, nil)
		expectEq(t, contents, "prompt text")
	}
}

// zig: terminal/Screen.zig: Screen: selectWord
func TestSelectWord(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("ABC  DEF\n 123\n456")

	// Default boundary codepoints for word selection
	boundaryCodepoints := []uint32{0, ' ', '\t', '\'', '"', '│', '`', '|', ':', ';', ',', '(', ')', '[', ']', '{', '}', '<', '>', '$'}

	// Outside of active area
	// try testing.expect(s.selectWord(.{ .x = 9, .y = 0 }) == null);
	// try testing.expect(s.selectWord(.{ .x = 0, .y = 5 }) == null);
	// Going forward
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(0, 0))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 0))
	}

	// Going backward
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(2, 0))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 0))
	}

	// Going forward and backward
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(1, 0))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 0))
	}

	// Whitespace
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(3, 0))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(3, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(4, 0))
	}

	// Whitespace single char
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(0, 1))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(0, 1))
	}

	// End of screen
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(1, 2))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 2))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 2))
	}
}

// zig: terminal/Screen.zig: Screen: selectWord at hard line breaks
func TestSelectWordAtHardLineBreaks(t *testing.T) {
	for _, c := range []struct {
		cols int
		text string
	}{
		{5, "abcde\nfghij"},
		{5, "     \n     "},
		{1, "a\nb"},
		{1, " \n "},
	} {
		s := newScreen(t, c.cols, 2, 0)
		s.write(c.text)
		for y := range 2 {
			for x := range c.cols {
				sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(x, y))), []uint32{0, ' '}))
				expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, y))
				expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(c.cols-1, y))
			}
		}
	}
}

// zig: terminal/Screen.zig: Screen: selectWord across soft-wrap at right edge
func TestSelectWordAcrossSoftWrapAtRightEdge(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	s.write("abcdefghij\nklmno")
	for y := range 2 {
		for x := range 5 {
			sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(x, y))), []uint32{0, ' '}))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(4, 1))
		}
	}
}

// zig: terminal/Screen.zig: Screen: selectWord wide characters
func TestSelectWordWideCharacters(t *testing.T) {
	space := []uint32{0, ' '}
	wide := []uint32{0, '語'}
	for _, c := range []struct {
		text       string
		cols       int
		boundaries []uint32
		start, end int
		want       string
	}{
		{"日本語", 10, space, 0, 5, "日本語"},
		{"日本語", 10, []uint32{' '}, 0, 5, "日本語"},
		{"a日b語c", 10, space, 0, 6, "a日b語c"},
		{" 日本語 ", 10, space, 1, 6, "日本語"},
		{"日本語", 4, space, 0, 5, "日本語"},
		{"日本語", 5, space, 0, 6, "日本語"},
		{"日本\n語文", 4, space, 0, 3, "日本"},
		{"日本\n語文", 4, space, 4, 7, "語文"},
		{"a語b", 10, wide, 0, 0, "a"},
		{"a語b", 10, wide, 1, 2, "語"},
		{"a語b", 10, wide, 3, 3, "b"},
		{"abcd語ef", 5, wide, 0, 3, "abcd"},
		{"abcd語ef", 5, wide, 4, 6, "語"},
		{"abcd語ef", 5, wide, 7, 8, "ef"},
	} {
		s := newScreen(t, c.cols, 4, 0)
		s.write(c.text)

		// Selecting any cell in the word should select the whole word.
		for offset := c.start; offset <= c.end; offset++ {
			pin := must(s.Pages.Pin(point.Active.At(offset%c.cols, offset/c.cols)))
			sel := must(s.SelectWord(pin, c.boundaries))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(c.start%c.cols, c.start/c.cols))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(c.end%c.cols, c.end/c.cols))
			expectEq(t, s.SelectionString(sel, true, nil), c.want)
		}
	}
}

// zig: terminal/Screen.zig: Screen: selectWord across soft-wrap
func TestSelectWordAcrossSoftWrap(t *testing.T) {
	s := newScreen(t, 5, 10, 0)
	s.write(" 1234012\n 123")

	// Default boundary codepoints for word selection
	boundaryCodepoints := []uint32{0, ' ', '\t', '\'', '"', '│', '`', '|', ':', ';', ',', '(', ')', '[', ']', '{', '}', '<', '>', '$'}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, " 1234\n012\n 123")
	}

	// Going forward
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(1, 0))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 1))
	}

	// Going backward
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(1, 1))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 1))
	}

	// Going forward and backward
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(3, 0))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 1))
	}
}

// zig: terminal/Screen.zig: Screen: selectWord whitespace across soft-wrap
func TestSelectWordWhitespaceAcrossSoftWrap(t *testing.T) {
	s := newScreen(t, 5, 10, 0)
	s.write("1       1\n 123")

	// Default boundary codepoints for word selection
	boundaryCodepoints := []uint32{0, ' ', '\t', '\'', '"', '│', '`', '|', ':', ';', ',', '(', ')', '[', ']', '{', '}', '<', '>', '$'}

	// Going forward
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(1, 0))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 1))
	}

	// Going backward
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(1, 1))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 1))
	}

	// Going forward and backward
	{
		sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(3, 0))), boundaryCodepoints))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 1))
	}
}

// zig: terminal/Screen.zig: Screen: selectWord with character boundary
func TestSelectWordWithCharacterBoundary(t *testing.T) {
	// Default boundary codepoints for word selection
	boundaryCodepoints := []uint32{0, ' ', '\t', '\'', '"', '│', '`', '|', ':', ';', ',', '(', ')', '[', ']', '{', '}', '<', '>', '$'}
	cases := []string{" 'abc' \n123", " \"abc\" \n123", " │abc│ \n123", " `abc` \n123", " |abc| \n123", " :abc: \n123", " ;abc; \n123", " ,abc, \n123", " (abc( \n123", " )abc) \n123", " [abc[ \n123", " ]abc] \n123", " {abc{ \n123", " }abc} \n123", " <abc< \n123", " >abc> \n123", " $abc$ \n123"}
	for _, c := range cases {
		s := newScreen(t, 20, 10, 0)
		s.write(c)

		// Inside character forward
		{
			sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(2, 0))), boundaryCodepoints))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(2, 0))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(4, 0))
		}

		// Inside character backward
		{
			sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(4, 0))), boundaryCodepoints))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(2, 0))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(4, 0))
		}

		// Inside character bidirectional
		{
			sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(3, 0))), boundaryCodepoints))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(2, 0))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(4, 0))
		}

		// On quote
		// NOTE: this behavior is not ideal, so we can change this one day,
		// but I think its also not that important compared to the above.
		{
			sel := must(s.SelectWord(must(s.Pages.Pin(point.Active.At(1, 0))), boundaryCodepoints))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 0))
			expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(1, 0))
		}
	}
}

// zig: terminal/Screen.zig: Screen: selectOutput
func TestSelectOutput(t *testing.T) {
	s := newScreen(t, 10, 15, 0)

	// Build content with cell-level semantic content:
	// Row 0-1: output1 (output)
	// Row 2: prompt2 (prompt)
	// Row 3: input2 (input)
	// Row 4-7: output2 (output, with overflow causing wrap)
	// Row 8: "$ " (prompt) + "input3" (input)
	// Row 9-11: output3 (output)
	s.CursorSetOutput()
	s.write("output1\n")
	s.write("output1\n")
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("prompt2\n")
	s.CursorSetInput(false)
	s.write("input2\n")
	s.CursorSetOutput()
	s.write("output2output2output2output2\n")
	s.write("output2\n")
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("$ ")
	s.CursorSetInput(false)
	s.write("input3\n")
	s.CursorSetOutput()
	s.write("output3\n")
	s.write("output3\n")
	s.write("output3")

	// First output block (rows 0-1), should select those rows
	{
		sel := must(s.SelectOutput(must(s.Pages.Pin(point.Active.At(1, 1)))))
		contents := s.SelectionString(sel, false, nil)
		expectEq(t, contents, "output1\noutput1")
	}

	// Second output block (rows 4-7)
	{
		sel := must(s.SelectOutput(must(s.Pages.Pin(point.Active.At(3, 7)))))
		contents := s.SelectionString(sel, false, nil)
		expectEq(t, contents, "output2output2output2output2\noutput2")
	}

	// Third output block (rows 9-11)
	{
		sel := must(s.SelectOutput(must(s.Pages.Pin(point.Active.At(2, 10)))))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.Start())), point.Active.At(0, 9))
		expectEq(t, must(s.Pages.PointFromPin(point.Active, sel.End())), point.Active.At(6, 11))
	}

	// Click on prompt should return null
	{
		expect(t, !okOf(s.SelectOutput(must(s.Pages.Pin(point.Active.At(1, 8))))))
	}

	// Click on input should return null
	{
		expect(t, !okOf(s.SelectOutput(must(s.Pages.Pin(point.Active.At(5, 8))))))
	}
}

// zig: terminal/Screen.zig: Screen: selectionString basic
func TestSelectionStringBasic(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(0, 1))), must(s.Pages.Pin(point.Screen.At(2, 2))), false)
		contents := s.SelectionString(sel, true, nil)
		expected := "2EFGH\n3IJ"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: selectionString start outside of written area
func TestSelectionStringStartOutsideOfWrittenArea(t *testing.T) {
	s := newScreen(t, 5, 10, 0)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(0, 5))), must(s.Pages.Pin(point.Screen.At(2, 6))), false)
		contents := s.SelectionString(sel, true, nil)
		expected := ""
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: selectionString end outside of written area
func TestSelectionStringEndOutsideOfWrittenArea(t *testing.T) {
	s := newScreen(t, 5, 10, 0)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(0, 2))), must(s.Pages.Pin(point.Screen.At(2, 6))), false)
		contents := s.SelectionString(sel, true, nil)
		expected := "3IJKL"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: selectionString trim space
func TestSelectionStringTrimSpace(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1AB  \n2EFGH\n3IJKL"
	s.write(str)
	sel := NewSelection(must(s.Pages.Pin(point.Screen.At(0, 0))), must(s.Pages.Pin(point.Screen.At(2, 1))), false)
	{
		contents := s.SelectionString(sel, true, nil)
		expected := "1AB\n2EF"
		expectEq(t, contents, expected)
	}

	// No trim
	{
		contents := s.SelectionString(sel, false, nil)
		expected := "1AB  \n2EF"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: selectionString trim empty line
func TestSelectionStringTrimEmptyLine(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	str := "1AB  \n\n2EFGH\n3IJKL"
	s.write(str)
	sel := NewSelection(must(s.Pages.Pin(point.Screen.At(0, 0))), must(s.Pages.Pin(point.Screen.At(2, 2))), false)
	{
		contents := s.SelectionString(sel, true, nil)
		expected := "1AB\n\n2EF"
		expectEq(t, contents, expected)
	}

	// No trim
	{
		contents := s.SelectionString(sel, false, nil)
		expected := "1AB  \n\n2EF"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: selectionString soft wrap
func TestSelectionStringSoftWrap(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1ABCD2EFGH3IJKL"
	s.write(str)
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(0, 1))), must(s.Pages.Pin(point.Screen.At(2, 2))), false)
		contents := s.SelectionString(sel, true, nil)
		expected := "2EFGH3IJ"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: selectionString wide char
func TestSelectionStringWideChar(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1A⚡"
	s.write(str)
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(0, 0))), must(s.Pages.Pin(point.Screen.At(3, 0))), false)
		contents := s.SelectionString(sel, true, nil)
		expected := str
		expectEq(t, contents, expected)
	}
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(0, 0))), must(s.Pages.Pin(point.Screen.At(2, 0))), false)
		contents := s.SelectionString(sel, true, nil)
		expected := str
		expectEq(t, contents, expected)
	}
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 0))), must(s.Pages.Pin(point.Screen.At(3, 0))), false)
		contents := s.SelectionString(sel, true, nil)
		expected := "⚡"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: selectionString wide char with header
func TestSelectionStringWideCharWithHeader(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1ABC⚡"
	s.write(str)
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(0, 0))), must(s.Pages.Pin(point.Screen.At(4, 0))), false)
		contents := s.SelectionString(sel, true, nil)
		expected := str
		expectEq(t, contents, expected)
	}
}

// https://github.com/mitchellh/ghostty/issues/289
//
// zig: terminal/Screen.zig: Screen: selectionString empty with soft wrap
func TestSelectionStringEmptyWithSoftWrap(t *testing.T) {
	s := newScreen(t, 5, 2, 0)

	// Let me describe the situation that caused this because this
	// test is not obvious. By writing an emoji below, we introduce
	// one cell with the emoji and one cell as a "wide char spacer".
	// We then soft wrap the line by writing spaces.
	//
	// By selecting only the tail, we'd select nothing and we had
	// a logic error that would cause a crash.
	s.write("👨")
	s.write("      ")
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 0))), must(s.Pages.Pin(point.Screen.At(2, 0))), false)
		contents := s.SelectionString(sel, true, nil)
		expected := "👨"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: selectionString with zero width joiner
func TestSelectionStringWithZeroWidthJoiner(t *testing.T) {
	s := newScreen(t, 10, 1, 0)
	str := "👨‍" // this has a ZWJ
	s.write(str)

	// Integrity check
	{
		pin := must(s.Pages.Pin(point.Screen.At(0, 0)))
		cell := rowAndCell(pin).Cell
		expectEq(t, cell.Codepoint(), 0x1F468)
		expectEq(t, cell.Wide(), page.WideChar)
		cps := pin.Grapheme()
		expectEq(t, len(cps), 1)
	}

	// The real test
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(0, 0))), must(s.Pages.Pin(point.Screen.At(1, 0))), false)
		contents := s.SelectionString(sel, true, nil)
		expected := "👨‍"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: selectionString, rectangle, basic
func TestSelectionStringRectangleBasic(t *testing.T) {
	s := newScreen(t, 30, 5, 0)
	str := "Lorem ipsum dolor\n" +
		"sit amet, consectetur\n" +
		"adipiscing elit, sed do\n" +
		"eiusmod tempor incididunt\n" +
		"ut labore et dolore"
	sel := NewSelection(must(s.Pages.Pin(point.Screen.At(2, 1))), must(s.Pages.Pin(point.Screen.At(6, 3))), true)
	expected := "t ame\n" +
		"ipisc\n" +
		"usmod"
	s.write(str)
	contents := s.SelectionString(sel, true, nil)
	expectEq(t, contents, expected)
}

// zig: terminal/Screen.zig: Screen: selectionString, rectangle, w/EOL
func TestSelectionStringRectangleWEOL(t *testing.T) {
	s := newScreen(t, 30, 5, 0)
	str := "Lorem ipsum dolor\n" +
		"sit amet, consectetur\n" +
		"adipiscing elit, sed do\n" +
		"eiusmod tempor incididunt\n" +
		"ut labore et dolore"
	sel := NewSelection(must(s.Pages.Pin(point.Screen.At(12, 0))), must(s.Pages.Pin(point.Screen.At(26, 4))), true)
	expected := "dolor\n" +
		"nsectetur\n" +
		"lit, sed do\n" +
		"or incididunt\n" +
		" dolore"
	s.write(str)
	contents := s.SelectionString(sel, true, nil)
	expectEq(t, contents, expected)
}

// zig: terminal/Screen.zig: Screen: selectionString, rectangle, more complex w/breaks
func TestSelectionStringRectangleMoreComplexWBreaks(t *testing.T) {
	s := newScreen(t, 30, 8, 0)
	str := "Lorem ipsum dolor\n" +
		"sit amet, consectetur\n" +
		"adipiscing elit, sed do\n" +
		"eiusmod tempor incididunt\n" +
		"ut labore et dolore\n" +
		"\n" +
		"magna aliqua. Ut enim\n" +
		"ad minim veniam, quis"
	sel := NewSelection(must(s.Pages.Pin(point.Screen.At(11, 2))), must(s.Pages.Pin(point.Screen.At(26, 7))), true)
	expected := "elit, sed do\n" +
		"por incididunt\n" +
		"t dolore\n" +
		"\n" +
		"a. Ut enim\n" +
		"niam, quis"
	s.write(str)
	contents := s.SelectionString(sel, true, nil)
	expectEq(t, contents, expected)
}

// zig: terminal/Screen.zig: Screen: selectionString multi-page
func TestSelectionStringMultiPage(t *testing.T) {
	s := newScreen(t, 10, 3, 2048)
	firstPageSize := s.Pages.First().Capacity().Rows

	// Lazy way to seek to the first page boundary.
	s.Pages.First().Page().PauseIntegrityChecks(true)
	for range firstPageSize - 1 {
		s.write("\n")
	}
	s.Pages.First().Page().PauseIntegrityChecks(false)
	s.write("123456789\n!@#$%^&*(\n123456789")
	{
		sel := NewSelection(must(s.Pages.Pin(point.Active.At(0, 0))), must(s.Pages.Pin(point.Active.At(2, 2))), false)
		contents := s.SelectionString(sel, true, nil)
		expected := "123456789\n!@#$%^&*(\n123"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: lineIterator
func TestLineIterator(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	str := "1ABCD\n2EFGH"
	s.write(str)

	// Test the line iterator
	iter := s.Lines(must(s.Pages.Pin(point.Viewport.At(0, 0))))
	{
		sel := must(iter.Next())
		actual := s.SelectionString(sel, false, nil)
		expectEq(t, actual, "1ABCD")
	}
	{
		sel := must(iter.Next())
		actual := s.SelectionString(sel, false, nil)
		expectEq(t, actual, "2EFGH")
	}
}

// zig: terminal/Screen.zig: Screen: lineIterator soft wrap
func TestLineIteratorSoftWrap(t *testing.T) {
	s := newScreen(t, 5, 5, 0)
	str := "1ABCD2EFGH\n3ABCD"
	s.write(str)

	// Test the line iterator
	iter := s.Lines(must(s.Pages.Pin(point.Viewport.At(0, 0))))
	{
		sel := must(iter.Next())
		actual := s.SelectionString(sel, false, nil)
		expectEq(t, actual, "1ABCD2EFGH")
	}
	{
		sel := must(iter.Next())
		actual := s.SelectionString(sel, false, nil)
		expectEq(t, actual, "3ABCD")
	}
	// try testing.expect(iter.next() == null);
}

// zig: terminal/Screen.zig: Screen: promptClickMove line right basic
func TestPromptClickMoveLineRightBasic(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write a prompt and input
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")

	// Move cursor back to start of input (column 2, the 'h')
	s.CursorAbsolute(2, 0)

	// Click on first 'l' (column 4), should require 2 right movements (h->e->l)
	clickPin := must(s.Pages.Pin(point.Active.At(4, 0)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result.Right, 2)
	expectEq(t, result.Left, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove line right cursor not on input
func TestPromptClickMoveLineRightCursorNotOnInput(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write a prompt and input
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")
	s.CursorSetOutput()

	// Move cursor back to prompt area (column 0, the '>')
	s.CursorAbsolute(0, 0)

	// Cursor is on prompt, not input - should return zero
	clickPin := must(s.Pages.Pin(point.Active.At(4, 0)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result, PromptClickMove{})
}

// zig: terminal/Screen.zig: Screen: promptClickMove line right click on same position
func TestPromptClickMoveLineRightClickOnSamePosition(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write a prompt and input
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")

	// Move cursor to column 4
	s.CursorAbsolute(4, 0)

	// Click on same position - no movement needed
	clickPin := must(s.Pages.Pin(point.Active.At(4, 0)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result, PromptClickMove{})
}

// zig: terminal/Screen.zig: Screen: promptClickMove line right skips non-input cells
func TestPromptClickMoveLineRightSkipsNonInputCells(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write: "> h" then output "X" then input "llo"
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("h")
	s.CursorSetOutput()
	s.write("X")
	s.CursorSetInput(false)
	s.write("llo")

	// Move cursor to column 2 (the 'h')
	s.CursorAbsolute(2, 0)

	// Click on 'l' at column 5 - should skip the 'X' output cell
	// Movement: h (start) -> l (col 4) -> l (col 5) = 2 right movements
	clickPin := must(s.Pages.Pin(point.Active.At(5, 0)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result.Right, 2)
	expectEq(t, result.Left, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove line right soft-wrapped line
func TestPromptClickMoveLineRightSoftWrappedLine(t *testing.T) {
	s := newScreen(t, 10, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write a prompt and input that wraps
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)

	// Write 8 chars of input, first row has 2 for prompt + 8 input = 10 cols
	s.write("abcdefgh")

	// Continue on next row (soft-wrapped)
	s.write("ij")

	// Verify soft wrap occurred
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "> abcdefgh\nij")
	}

	// Move cursor to column 2 (the 'a')
	s.CursorAbsolute(2, 0)

	// Click on 'j' at column 1, row 1 - should count all input cells
	// Movement: a->b->c->d->e->f->g->h->i->j = 9 right movements
	clickPin := must(s.Pages.Pin(point.Active.At(1, 1)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result.Right, 9)
	expectEq(t, result.Left, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove disabled when click is none
func TestPromptClickMoveDisabledWhenClickIsNone(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Click mode is .none by default (disabled)
	expectEq(t, s.SemanticPrompt.Click, SemanticClick{})

	// Write a prompt and input
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")

	// Move cursor to start of input
	s.CursorAbsolute(2, 0)

	// Click should return zero since click mode is disabled
	clickPin := must(s.Pages.Pin(point.Active.At(4, 0)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result, PromptClickMove{})
}

// zig: terminal/Screen.zig: Screen: promptClickMove line right stops at hard wrap
func TestPromptClickMoveLineRightStopsAtHardWrap(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write prompt and input on first line
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")

	// Hard wrap (newline)
	s.write("\n")
	s.write("world")

	// Move cursor to column 2 (the 'h')
	s.CursorAbsolute(2, 0)

	// Click on 'w' at column 0, row 1 - but line mode stops at hard wrap
	// Should only move to end of first line: h->e->l->l->o = 4 movements
	clickPin := must(s.Pages.Pin(point.Active.At(0, 1)))
	result := s.PromptClickMove(clickPin)

	// Should stop at end of first line, not cross hard wrap
	expectEq(t, result.Right, 5)
	expectEq(t, result.Left, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove line right stops at non-continuation row
func TestPromptClickMoveLineRightStopsAtNonContinuationRow(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Row 0: PROMPT "> hello"
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello\n")

	// Row 1: CONTINUATION "world"
	s.CursorSetPrompt(osc.PromptContinuation)
	s.CursorSetInput(false)
	s.write("world\n")

	// Row 2: NEW PROMPT "> again"
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("again")

	// Verify content
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "> hello\nworld\n> again")
	}

	// Move cursor to 'w' at column 0, row 1
	s.CursorAbsolute(0, 1)

	// Click on 'a' at column 2, row 2 - but row 2 is a new prompt
	// Should stop at end of "world": w->o->r->l->d = 4 movements
	clickPin := must(s.Pages.Pin(point.Active.At(2, 2)))
	result := s.PromptClickMove(clickPin)

	// Should stop at 'd' (end of world), not cross to new prompt
	expectEq(t, result.Right, 5)
	expectEq(t, result.Left, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove line left basic
func TestPromptClickMoveLineLeftBasic(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write a prompt and input
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")

	// Cursor is at column 7 (after 'o'), move it to column 6 (the 'o')
	s.CursorAbsolute(6, 0)

	// Click on 'h' (column 2), should require 4 left movements (o->l->l->e->h)
	clickPin := must(s.Pages.Pin(point.Active.At(2, 0)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result.Left, 4)
	expectEq(t, result.Right, 0)
}

// wideInput returns a screen with "> " as the prompt and an input, for line
// clicks.
func wideInput(t *testing.T, cols int, input string) (*Screen, func(x int, left, right int)) {
	s := newScreen(t, cols, 5, 0)
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write(input)
	return s, func(x, left, right int) {
		t.Helper()
		r := s.PromptClickMove(must(s.Pages.Pin(point.Active.At(x, 0))))
		expectEq(t, r.Left, left)
		expectEq(t, r.Right, right)
	}
}

// zig: terminal/Screen.zig: Screen: promptClickMove line left over wide character
func TestPromptClickMoveLineLeftOverWideCharacter(t *testing.T) {
	// The wide character is in the columns 3 and 4.
	s, click := wideInput(t, 20, "a漢b")
	expectEq(t, s.Cursor.X, 6)
	click(2, 3, 0)
	click(3, 2, 0)
	click(4, 2, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove line right over wide character
func TestPromptClickMoveLineRightOverWideCharacter(t *testing.T) {
	s, click := wideInput(t, 20, "a漢b")
	s.CursorAbsolute(2, 0)
	click(5, 0, 2)
	click(3, 0, 1)
	click(4, 0, 1)
}

// zig: terminal/Screen.zig: Screen: promptClickMove line over wide character wrapped by a spacer
func TestPromptClickMoveLineOverWideCharacterWrappedByASpacer(t *testing.T) {
	// The wide character does not fit in column 5.
	s, click := wideInput(t, 6, "abc漢d")
	expectEq(t, s.Cursor.Y, 1)
	expectEq(t, s.Cursor.X, 3)
	click(2, 5, 0)
	s.CursorAbsolute(2, 0)
	click(5, 0, 3)
}

// zig: terminal/Screen.zig: Screen: promptClickMove line left skips non-input cells
func TestPromptClickMoveLineLeftSkipsNonInputCells(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write: "> h" then output "X" then input "llo"
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("h")
	s.CursorSetOutput()
	s.write("X")
	s.CursorSetInput(false)
	s.write("llo")

	// Move cursor to column 6 (the 'o')
	s.CursorAbsolute(6, 0)

	// Click on 'h' at column 2 - should skip the 'X' output cell
	// Movement: o->l->l->h = 3 left movements (skipping X)
	clickPin := must(s.Pages.Pin(point.Active.At(2, 0)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result.Left, 3)
	expectEq(t, result.Right, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove line left soft-wrapped line
func TestPromptClickMoveLineLeftSoftWrappedLine(t *testing.T) {
	s := newScreen(t, 10, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write a prompt and input that wraps
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)

	// Write 8 chars of input, first row has 2 for prompt + 8 input = 10 cols
	s.write("abcdefgh")

	// Continue on next row (soft-wrapped)
	s.write("ij")

	// Verify soft wrap occurred
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "> abcdefgh\nij")
	}

	// Cursor is at column 2, row 1 (after 'j'). Move to 'j' at column 1.
	s.CursorAbsolute(1, 1)

	// Click on 'a' at column 2, row 0 - should count all input cells backwards
	// Movement: j->i->h->g->f->e->d->c->b->a = 9 left movements
	clickPin := must(s.Pages.Pin(point.Active.At(2, 0)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result.Left, 9)
	expectEq(t, result.Right, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove line left stops at hard wrap
func TestPromptClickMoveLineLeftStopsAtHardWrap(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write prompt and input on first line, then hard wrap
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")

	// Hard wrap (newline)
	s.write("\n")
	s.write("world")

	// Move cursor to 'd' at column 4, row 1 (an actual input cell)
	s.CursorAbsolute(4, 1)

	// Click on 'h' at column 2, row 0 - but line mode stops at hard wrap
	// Should only move to start of second line, not cross to row 0
	clickPin := must(s.Pages.Pin(point.Active.At(2, 0)))
	result := s.PromptClickMove(clickPin)

	// Should stop at start of second line: d->l->r->o->w = 4 movements
	expectEq(t, result.Left, 4)
	expectEq(t, result.Right, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove click right of input same line
func TestPromptClickMoveClickRightOfInputSameLine(t *testing.T) {
	// Set up: "> hello" where "> " is prompt and "hello" is input
	// Clicking to the right of the 'o' should move cursor past the input
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write a prompt and input
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")

	// Move cursor to start of input (column 2, the 'h')
	s.CursorAbsolute(2, 0)

	// Click beyond the input (column 15) - should move to one past the 'o'
	clickPin := must(s.Pages.Pin(point.Active.At(15, 0)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result.Right, 5)
	expectEq(t, result.Left, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove click right of input cursor at end
func TestPromptClickMoveClickRightOfInputCursorAtEnd(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write a prompt and input
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")

	// Cursor is already at column 7 (one past 'o') after writing
	// Click beyond the input (column 15) - no movement needed since
	// cursor is already at the end position
	clickPin := must(s.Pages.Pin(point.Active.At(15, 0)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result.Right, 0)
	expectEq(t, result.Left, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove click right of input on lower line
func TestPromptClickMoveClickRightOfInputOnLowerLine(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write a prompt and input
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")

	// Move cursor to start of input (column 2, the 'h')
	s.CursorAbsolute(2, 0)

	// Click on a lower line (row 1) - should move to end of input
	// This is outside the prompt area so should clamp to end
	clickPin := must(s.Pages.Pin(point.Active.At(5, 1)))
	result := s.PromptClickMove(clickPin)

	// From 'h', we need to pass e, l, l, o (4 cells) + 1 past end = 5
	expectEq(t, result.Right, 5)
	expectEq(t, result.Left, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove click right of input cursor at end lower line
func TestPromptClickMoveClickRightOfInputCursorAtEndLowerLine(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write a prompt and input
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")

	// Cursor is at column 7 after writing (one past 'o')
	// Click on a lower line (row 1) - cursor already at end, no movement needed
	clickPin := must(s.Pages.Pin(point.Active.At(5, 1)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result.Right, 0)
	expectEq(t, result.Left, 0)
}

// zig: terminal/Screen.zig: Screen: promptClickMove click right of input cursor on last char
func TestPromptClickMoveClickRightOfInputCursorOnLastChar(t *testing.T) {
	s := newScreen(t, 20, 5, 0)

	// Enable line click mode
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}

	// Write a prompt and input
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello")

	// Move cursor to last input char (column 6, the 'o')
	s.CursorAbsolute(6, 0)

	// Click beyond the input (column 15)
	clickPin := must(s.Pages.Pin(point.Active.At(15, 0)))
	result := s.PromptClickMove(clickPin)
	expectEq(t, result.Right, 1)
	expectEq(t, result.Left, 0)
}

// zig: terminal/Screen.zig: Screen: selectLine does not join lines across a recycled row
func TestSelectLineDoesNotJoinLinesAcrossARecycledRow(t *testing.T) {
	s := newScreen(t, 6, 5, 0)

	// A soft-wrapped line across rows 0 and 1: row 0 gets wrap=true.
	s.write("AAAAAAA")

	// Scroll a region of rows 0-2 up by one: row 0 is discarded and
	// its Row storage recycled as the blank row 2.
	s.CursorAbsolute(0, 2)
	s.CursorScrollRegionUp(2)

	// Write unrelated single-line words on the recycled row and below.
	s.CursorAbsolute(0, 2)
	s.write("world")
	s.CursorAbsolute(0, 3)
	s.write("hello")

	// Selecting the line "world" must not extend into "hello": these
	// are separate hard lines. A stale wrap flag on the recycled row
	// would join them.
	{
		sel := must(s.SelectLine(SelectLine{Pin: must(s.Pages.Pin(point.Active.At(0, 2))), Whitespace: DefaultLineWhitespace, SemanticBoundary: true}))
		contents := s.SelectionString(sel, false, nil)
		expectEq(t, contents, "world")
	}
}
