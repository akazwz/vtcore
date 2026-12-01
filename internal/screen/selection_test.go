// Ported from Ghostty src/terminal/Selection.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"testing"

	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// zig: terminal/Selection.zig: Selection: adjust right
func TestAdjustRight(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("A1234\nB5678\nC1234\nD5678")

	// Simple movement right
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(3, 3))), false)
		sel.Adjust(s, AdjustRight)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(5, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(4, 3))
	}

	// Already at end of the line.
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(4, 1))), must(s.Pages.Pin(point.Screen.At(4, 2))), false)
		sel.Adjust(s, AdjustRight)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(4, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(0, 3))
	}

	// Already at end of the screen
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(4, 3))), false)
		sel.Adjust(s, AdjustRight)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(5, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(4, 3))
	}
}

// zig: terminal/Selection.zig: Selection: adjust left
func TestAdjustLeft(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("A1234\nB5678\nC1234\nD5678")

	// Simple movement left
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(3, 3))), false)
		sel.Adjust(s, AdjustLeft)

		// Start line
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(5, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 3))
	}

	// Already at beginning of the line.
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(0, 3))), false)
		sel.Adjust(s, AdjustLeft)

		// Start line
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(5, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(4, 2))
	}
}

// zig: terminal/Selection.zig: Selection: adjust left skips blanks
func TestAdjustLeftSkipsBlanks(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("A1234\nB5678\nC12\nD56")

	// Same line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(4, 3))), false)
		sel.Adjust(s, AdjustLeft)

		// Start line
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(5, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 3))
	}

	// Edge
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(0, 3))), false)
		sel.Adjust(s, AdjustLeft)

		// Start line
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(5, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(2, 2))
	}
}

// zig: terminal/Selection.zig: Selection: adjust up
func TestAdjustUp(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("A\nB\nC\nD\nE")

	// Not on the first line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(3, 3))), false)
		sel.Adjust(s, AdjustUp)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(5, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(3, 2))
	}

	// On the first line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(3, 0))), false)
		sel.Adjust(s, AdjustUp)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(5, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(0, 0))
	}
}

// zig: terminal/Selection.zig: Selection: adjust down
func TestAdjustDown(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("A\nB\nC\nD\nE")

	// Not on the first line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(3, 3))), false)
		sel.Adjust(s, AdjustDown)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(5, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(3, 4))
	}

	// On the last line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(4, 1))), must(s.Pages.Pin(point.Screen.At(3, 4))), false)
		sel.Adjust(s, AdjustDown)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(4, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(9, 4))
	}
}

// zig: terminal/Selection.zig: Selection: adjust down with not full screen
func TestAdjustDownWithNotFullScreen(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("A\nB\nC")

	// On the last line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(4, 1))), must(s.Pages.Pin(point.Screen.At(3, 2))), false)
		sel.Adjust(s, AdjustDown)

		// Start line
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(4, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(9, 2))
	}
}

// zig: terminal/Selection.zig: Selection: adjust home
func TestAdjustHome(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("A\nB\nC")

	// On the last line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(4, 1))), must(s.Pages.Pin(point.Screen.At(1, 2))), false)
		sel.Adjust(s, AdjustHome)

		// Start line
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(4, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(0, 0))
	}
}

// zig: terminal/Selection.zig: Selection: adjust end with not full screen
func TestAdjustEndWithNotFullScreen(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	s.write("A\nB\nC")

	// On the last line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(4, 0))), must(s.Pages.Pin(point.Screen.At(1, 1))), false)
		sel.Adjust(s, AdjustEnd)

		// Start line
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(4, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(9, 2))
	}
}

// zig: terminal/Selection.zig: Selection: adjust beginning of line
func TestAdjustBeginningOfLine(t *testing.T) {
	s := newScreen(t, 8, 10, 0)
	s.write("A12 B34\nC12 D34")

	// Not at beginning of the line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(5, 1))), false)
		sel.Adjust(s, AdjustBeginningOfLine)

		// Start line
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(5, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(0, 1))
	}

	// Already at beginning of the line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(0, 1))), false)
		sel.Adjust(s, AdjustBeginningOfLine)

		// Start line
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(5, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(0, 1))
	}

	// End pin moves to start pin
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(0, 1))), must(s.Pages.Pin(point.Screen.At(5, 1))), false)
		sel.Adjust(s, AdjustBeginningOfLine)

		// Start line
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(0, 1))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(0, 1))
	}
}

// zig: terminal/Selection.zig: Selection: adjust end of line
func TestAdjustEndOfLine(t *testing.T) {
	s := newScreen(t, 8, 10, 0)
	s.write("A12 B34\nC12 D34")

	// Not at end of the line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 0))), must(s.Pages.Pin(point.Screen.At(1, 0))), false)
		sel.Adjust(s, AdjustEndOfLine)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(7, 0))
	}

	// Already at end of the line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 0))), must(s.Pages.Pin(point.Screen.At(7, 0))), false)
		sel.Adjust(s, AdjustEndOfLine)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(1, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(7, 0))
	}

	// End pin moves to start pin
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(7, 0))), must(s.Pages.Pin(point.Screen.At(1, 0))), false)
		sel.Adjust(s, AdjustEndOfLine)

		// Start line
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.Start())), point.Screen.At(7, 0))
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, sel.End())), point.Screen.At(7, 0))
	}
}

// zig: terminal/Selection.zig: Selection: order, standard
func TestOrderStandard(t *testing.T) {
	s := newScreen(t, 100, 100, 1)
	{
		// forward, multi-line
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(2, 1))), must(s.Pages.Pin(point.Screen.At(2, 2))), false)
		expect(t, sel.Order(s) == Forward)
	}
	{
		// reverse, multi-line
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(2, 2))), must(s.Pages.Pin(point.Screen.At(2, 1))), false)
		expect(t, sel.Order(s) == Reverse)
	}
	{
		// forward, same-line
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(2, 1))), must(s.Pages.Pin(point.Screen.At(3, 1))), false)
		expect(t, sel.Order(s) == Forward)
	}
	{
		// forward, single char
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(2, 1))), must(s.Pages.Pin(point.Screen.At(2, 1))), false)
		expect(t, sel.Order(s) == Forward)
	}
	{
		// reverse, single line
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(2, 1))), must(s.Pages.Pin(point.Screen.At(1, 1))), false)
		expect(t, sel.Order(s) == Reverse)
	}
}

// zig: terminal/Selection.zig: Selection: rectangle corners clamp across mixed-width pages
func TestRectangleCornersClampAcrossMixedWidthPages(t *testing.T) {
	s := newScreen(t, 4, 2, 0)
	first := s.Pages.First()
	noErr(t, s.Pages.Split(pagelist.Pin{Node: first, Y: 1}))
	second := first.Next()
	second.Page().Size.Cols = 2
	sel := NewSelection(pagelist.Pin{Node: first, X: 3}, pagelist.Pin{Node: second, X: 1}, true)
	expectEq(t, sel.Order(s), MirroredForward)
	bottomRight := sel.BottomRight(s)
	_ = rowAndCell(bottomRight)
	expect(t, (pagelist.Pin{Node: second, X: 1}).Eql(bottomRight))
}

// zig: terminal/Selection.zig: Selection: order, rectangle
func TestOrderRectangle(t *testing.T) {
	s := newScreen(t, 100, 100, 1)

	// Conventions:
	// TL - top left
	// BL - bottom left
	// TR - top right
	// BR - bottom right
	{
		// forward (TL -> BR)
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 1))), must(s.Pages.Pin(point.Screen.At(2, 2))), true)
		expect(t, sel.Order(s) == Forward)
	}
	{
		// reverse (BR -> TL)
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(2, 2))), must(s.Pages.Pin(point.Screen.At(1, 1))), true)
		expect(t, sel.Order(s) == Reverse)
	}
	{
		// mirrored_forward (TR -> BL)
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 1))), must(s.Pages.Pin(point.Screen.At(1, 3))), true)
		expect(t, sel.Order(s) == MirroredForward)
	}
	{
		// mirrored_reverse (BL -> TR)
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 3))), must(s.Pages.Pin(point.Screen.At(3, 1))), true)
		expect(t, sel.Order(s) == MirroredReverse)
	}
	{
		// forward, single line (left -> right )
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 1))), must(s.Pages.Pin(point.Screen.At(3, 1))), true)
		expect(t, sel.Order(s) == Forward)
	}
	{
		// reverse, single line (right -> left)
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 1))), must(s.Pages.Pin(point.Screen.At(1, 1))), true)
		expect(t, sel.Order(s) == Reverse)
	}
	{
		// forward, single column (top -> bottom)
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(2, 1))), must(s.Pages.Pin(point.Screen.At(2, 3))), true)
		expect(t, sel.Order(s) == Forward)
	}
	{
		// reverse, single column (bottom -> top)
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(2, 3))), must(s.Pages.Pin(point.Screen.At(2, 1))), true)
		expect(t, sel.Order(s) == Reverse)
	}
	{
		// forward, single cell
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 1))), must(s.Pages.Pin(point.Screen.At(1, 1))), true)
		expect(t, sel.Order(s) == Forward)
	}
}

// zig: terminal/Selection.zig: topLeft
func TestTopLeft(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	{
		// forward
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 1))), must(s.Pages.Pin(point.Screen.At(3, 1))), true)
		tl := sel.TopLeft(s)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, tl)), point.Screen.At(1, 1))
	}
	{
		// reverse
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 1))), must(s.Pages.Pin(point.Screen.At(1, 1))), true)
		tl := sel.TopLeft(s)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, tl)), point.Screen.At(1, 1))
	}
	{
		// mirrored_forward
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 1))), must(s.Pages.Pin(point.Screen.At(1, 3))), true)
		tl := sel.TopLeft(s)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, tl)), point.Screen.At(1, 1))
	}
	{
		// mirrored_reverse
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 3))), must(s.Pages.Pin(point.Screen.At(3, 1))), true)
		tl := sel.TopLeft(s)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, tl)), point.Screen.At(1, 1))
	}
}

// zig: terminal/Selection.zig: bottomRight
func TestBottomRight(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	{
		// forward
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 1))), must(s.Pages.Pin(point.Screen.At(3, 1))), false)
		br := sel.BottomRight(s)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, br)), point.Screen.At(3, 1))
	}
	{
		// reverse
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 1))), must(s.Pages.Pin(point.Screen.At(1, 1))), false)
		br := sel.BottomRight(s)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, br)), point.Screen.At(3, 1))
	}
	{
		// mirrored_forward
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 1))), must(s.Pages.Pin(point.Screen.At(1, 3))), true)
		br := sel.BottomRight(s)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, br)), point.Screen.At(3, 3))
	}
	{
		// mirrored_reverse
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 3))), must(s.Pages.Pin(point.Screen.At(3, 1))), true)
		br := sel.BottomRight(s)
		expectEq(t, must(s.Pages.PointFromPin(point.Screen, br)), point.Screen.At(3, 3))
	}
}

// zig: terminal/Selection.zig: ordered
func TestOrdered(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	{
		// forward
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 1))), must(s.Pages.Pin(point.Screen.At(3, 1))), false)
		selReverse := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 1))), must(s.Pages.Pin(point.Screen.At(1, 1))), false)
		expect(t, sel.Ordered(s, Forward).Eql(sel))
		expect(t, sel.Ordered(s, Reverse).Eql(selReverse))
		expect(t, sel.Ordered(s, MirroredForward).Eql(sel))
	}
	{
		// reverse
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 1))), must(s.Pages.Pin(point.Screen.At(1, 1))), false)
		selForward := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 1))), must(s.Pages.Pin(point.Screen.At(3, 1))), false)
		expect(t, sel.Ordered(s, Forward).Eql(selForward))
		expect(t, sel.Ordered(s, Reverse).Eql(sel))
		expect(t, sel.Ordered(s, MirroredForward).Eql(selForward))
	}
	{
		// mirrored_forward
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 1))), must(s.Pages.Pin(point.Screen.At(1, 3))), true)
		selForward := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 1))), must(s.Pages.Pin(point.Screen.At(3, 3))), true)
		selReverse := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 3))), must(s.Pages.Pin(point.Screen.At(1, 1))), true)
		expect(t, sel.Ordered(s, Forward).Eql(selForward))
		expect(t, sel.Ordered(s, Reverse).Eql(selReverse))
		expect(t, sel.Ordered(s, MirroredReverse).Eql(selForward))
	}
	{
		// mirrored_reverse
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 3))), must(s.Pages.Pin(point.Screen.At(3, 1))), true)
		selForward := NewSelection(must(s.Pages.Pin(point.Screen.At(1, 1))), must(s.Pages.Pin(point.Screen.At(3, 3))), true)
		selReverse := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 3))), must(s.Pages.Pin(point.Screen.At(1, 1))), true)
		expect(t, sel.Ordered(s, Forward).Eql(selForward))
		expect(t, sel.Ordered(s, Reverse).Eql(selReverse))
		expect(t, sel.Ordered(s, MirroredForward).Eql(selForward))
	}
}

// zig: terminal/Selection.zig: Selection: contains
func TestContains(t *testing.T) {
	s := newScreen(t, 10, 10, 0)
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(3, 2))), false)
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(6, 1)))))
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(1, 2)))))
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(1, 1)))))
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 2)))))
	}

	// Reverse
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 2))), must(s.Pages.Pin(point.Screen.At(5, 1))), false)
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(6, 1)))))
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(1, 2)))))
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(1, 1)))))
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 2)))))
	}

	// Single line
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(8, 1))), false)
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(6, 1)))))
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(2, 1)))))
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(9, 1)))))
	}
}

// zig: terminal/Selection.zig: Selection: contains, rectangle
func TestContainsRectangle(t *testing.T) {
	s := newScreen(t, 15, 15, 0)
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 3))), must(s.Pages.Pin(point.Screen.At(7, 9))), true)
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 6)))))

		// Center
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(3, 6)))))

		// Left border
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(7, 6)))))

		// Right border
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 3)))))

		// Top border
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 9)))))

		// Bottom border
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 2)))))

		// Above center
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 10)))))

		// Below center
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(2, 6)))))

		// Left center
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(8, 6)))))

		// Right center
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(8, 3)))))

		// Just right of top right
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(2, 9)))))
		// Just left of bottom left
	}

	// Reverse
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(7, 9))), must(s.Pages.Pin(point.Screen.At(3, 3))), true)
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 6)))))

		// Center
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(3, 6)))))

		// Left border
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(7, 6)))))

		// Right border
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 3)))))

		// Top border
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 9)))))

		// Bottom border
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 2)))))

		// Above center
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(5, 10)))))

		// Below center
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(2, 6)))))

		// Left center
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(8, 6)))))

		// Right center
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(8, 3)))))

		// Just right of top right
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(2, 9)))))
		// Just left of bottom left
	}

	// Single line
	// NOTE: This is the same as normal selection but we just do it for brevity
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(10, 1))), true)
		expect(t, sel.Contains(s, must(s.Pages.Pin(point.Screen.At(6, 1)))))
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(2, 1)))))
		expect(t, !sel.Contains(s, must(s.Pages.Pin(point.Screen.At(12, 1)))))
	}
}

// zig: terminal/Selection.zig: Selection: containedRow
func TestContainedRow(t *testing.T) {
	s := newScreen(t, 10, 5, 0)
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(5, 1))), must(s.Pages.Pin(point.Screen.At(3, 3))), false)

		// Not contained
		expect(t, !okOf(sel.ContainedRow(s, must(s.Pages.Pin(point.Screen.At(1, 4))))))

		// Start line
		expectEq(t, must(sel.ContainedRow(s, must(s.Pages.Pin(point.Screen.At(1, 1))))), NewSelection(sel.Start(), must(s.Pages.Pin(point.Screen.At(s.Pages.Cols()-1, 1))), false))

		// End line
		expectEq(t, must(sel.ContainedRow(s, must(s.Pages.Pin(point.Screen.At(2, 3))))), NewSelection(must(s.Pages.Pin(point.Screen.At(0, 3))), sel.End(), false))

		// Middle line
		expectEq(t, must(sel.ContainedRow(s, must(s.Pages.Pin(point.Screen.At(2, 2))))), NewSelection(must(s.Pages.Pin(point.Screen.At(0, 2))), must(s.Pages.Pin(point.Screen.At(s.Pages.Cols()-1, 2))), false))
	}

	// Rectangle
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(3, 1))), must(s.Pages.Pin(point.Screen.At(6, 3))), true)

		// Not contained
		expect(t, !okOf(sel.ContainedRow(s, must(s.Pages.Pin(point.Screen.At(1, 4))))))

		// Start line
		expectEq(t, must(sel.ContainedRow(s, must(s.Pages.Pin(point.Screen.At(1, 1))))), NewSelection(must(s.Pages.Pin(point.Screen.At(3, 1))), must(s.Pages.Pin(point.Screen.At(6, 1))), true))

		// End line
		expectEq(t, must(sel.ContainedRow(s, must(s.Pages.Pin(point.Screen.At(2, 3))))), NewSelection(must(s.Pages.Pin(point.Screen.At(3, 3))), must(s.Pages.Pin(point.Screen.At(6, 3))), true))

		// Middle line
		expectEq(t, must(sel.ContainedRow(s, must(s.Pages.Pin(point.Screen.At(2, 2))))), NewSelection(must(s.Pages.Pin(point.Screen.At(3, 2))), must(s.Pages.Pin(point.Screen.At(6, 2))), true))
	}

	// Single-line selection
	{
		sel := NewSelection(must(s.Pages.Pin(point.Screen.At(2, 1))), must(s.Pages.Pin(point.Screen.At(6, 1))), false)

		// Not contained
		expect(t, !okOf(sel.ContainedRow(s, must(s.Pages.Pin(point.Screen.At(1, 0))))))
		expect(t, !okOf(sel.ContainedRow(s, must(s.Pages.Pin(point.Screen.At(1, 2))))))

		// Contained
		expectEq(t, must(sel.ContainedRow(s, must(s.Pages.Pin(point.Screen.At(1, 1))))), sel)
	}
}

// zig: terminal/Selection.zig: Selection: containedRow clamps mixed-width pages
func TestContainedRowClampsMixedWidthPages(t *testing.T) {
	s := newScreen(t, 4, 3, 0)
	first := s.Pages.First()
	noErr(t, s.Pages.Split(pagelist.Pin{Node: first, Y: 2}))
	noErr(t, s.Pages.Split(pagelist.Pin{Node: first, Y: 1}))
	middle := first.Next()
	last := middle.Next()
	middle.Page().Size.Cols = 2
	linear := NewSelection(pagelist.Pin{Node: first, X: 1}, pagelist.Pin{Node: last, X: 1}, false)
	linearRow := must(linear.ContainedRow(s, pagelist.Pin{Node: middle}))
	_ = rowAndCell(linearRow.End())
	expect(t, (pagelist.Pin{Node: middle}).Eql(linearRow.Start()))
	expect(t, (pagelist.Pin{Node: middle, X: 1}).Eql(linearRow.End()))
	rectangle := NewSelection(pagelist.Pin{Node: first, X: 1}, pagelist.Pin{Node: last, X: 3}, true)
	rectangleRow := must(rectangle.ContainedRow(s, pagelist.Pin{Node: middle}))
	_ = rowAndCell(rectangleRow.End())
	expect(t, (pagelist.Pin{Node: middle, X: 1}).Eql(rectangleRow.Start()))
	expect(t, (pagelist.Pin{Node: middle, X: 1}).Eql(rectangleRow.End()))
}
