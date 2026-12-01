// Ported from Ghostty src/terminal/formatter.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"slices"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/formatter"
	"github.com/akazwz/vtcore/internal/point"
)

// zig-pending: terminal/formatter.zig: Page plain single line
func TestFormatPagePlainSingleLine(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello, world")

	// Verify we have only a single page
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())

	// Create the f
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))

	// Test our point map.
	var pointMap []point.Coordinate
	f.Points = &pointMap

	// Verify output
	out, state := runPage(f)
	output := out
	expectEq(t, output, "hello, world")
	expectEq(t, state.Rows, pg.Size.Rows)
	expectEq(t, state.Cells, pg.Size.Cols-12)

	// Verify our point map
	expectEq(t, len(pointMap), len(output))
	for i := range len(output) {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page plain single line soft-wrapped unwrapped
func TestFormatPagePlainSingleLineSoftWrappedUnwrapped(t *testing.T) {
	term := newTerm(t, 3, 5, 10000)
	term.feed("hello!")

	// Verify we have only a single page
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())

	// Create the f
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.Plain, Unwrap: true, Trim: true})

	// Test our point map.
	var pointMap []point.Coordinate
	f.Points = &pointMap

	// Verify output
	// Note: we don't test the trailing state, which may have bugs
	// with unwrap...
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "hello!")

	// Verify our point map
	expectEq(t, len(pointMap), len(output))
	expectEq(t, pointMap[0], point.Coordinate{X: 0, Y: 0})
	expectEq(t, pointMap[1], point.Coordinate{X: 1, Y: 0})
	expectEq(t, pointMap[2], point.Coordinate{X: 2, Y: 0})
	expectEq(t, pointMap[3], point.Coordinate{X: 0, Y: 1})
	expectEq(t, pointMap[4], point.Coordinate{X: 1, Y: 1})
	expectEq(t, pointMap[5], point.Coordinate{X: 2, Y: 1})
}

// zig-pending: terminal/formatter.zig: Page plain single wide char
func TestFormatPagePlainSingleWideChar(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("1A⚡")

	// Verify we have only a single page
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())

	// Create the f
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))

	// Test our point map.
	var pointMap []point.Coordinate
	f.Points = &pointMap

	// Full string
	{
		pointMap = nil
		out, state := runPage(f)
		output := out
		expectEq(t, output, "1A⚡")
		expectEq(t, state.Rows, pg.Size.Rows)
		expectEq(t, state.Cells, pg.Size.Cols-4)

		// Verify our point map
		expectEq(t, len(pointMap), len(output))
		for i := 2; i < len(output); i++ {
			expectEq(t, pointMap[i], point.Coordinate{X: 2, Y: 0})
		}
	}

	// Wide only (from start)
	{
		pointMap = nil
		f.StartX = 2
		out, state := runPage(f)
		output := out
		expectEq(t, output, "⚡")
		expectEq(t, state.Rows, pg.Size.Rows)
		expectEq(t, state.Cells, pg.Size.Cols-4)

		// Verify our point map
		expectEq(t, len(pointMap), len(output))
		for i := range len(output) {
			expectEq(t, pointMap[i], point.Coordinate{X: 2, Y: 0})
		}
	}

	// Wide only (from tail)
	{
		pointMap = nil
		f.StartX = 3
		out, state := runPage(f)
		output := out
		expectEq(t, output, "⚡")
		expectEq(t, state.Rows, pg.Size.Rows)
		expectEq(t, state.Cells, pg.Size.Cols-4)

		// Verify our point map
		expectEq(t, len(pointMap), len(output))
		for i := range len(output) {
			expectEq(t, pointMap[i], point.Coordinate{X: 2, Y: 0})
		}
	}
}

// zig-pending: terminal/formatter.zig: Page plain single wide char soft-wrapped unwrapped
func TestFormatPagePlainSingleWideCharSoftWrappedUnwrapped(t *testing.T) {
	term := newTerm(t, 3, 24, 10000)
	term.feed("1A⚡")

	// Verify we have only a single page
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())

	// Create the f
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.Options.Unwrap = true

	// Test our point map.
	var pointMap []point.Coordinate
	f.Points = &pointMap

	// Full string
	{
		pointMap = nil
		out, state := runPage(f)
		output := out
		expectEq(t, output, "1A⚡")
		expectEq(t, state.Rows, pg.Size.Rows-1)
		expectEq(t, state.Cells, pg.Size.Cols-2)

		// Verify our point map
		expectEq(t, len(pointMap), len(output))
		for i := 2; i < len(output); i++ {
			expectEq(t, pointMap[i], point.Coordinate{X: 0, Y: 1})
		}
	}

	// Wide only (from start)
	{
		pointMap = nil
		f.StartX = 2
		out, state := runPage(f)
		output := out
		expectEq(t, output, "⚡")
		expectEq(t, state.Rows, pg.Size.Rows-1)
		expectEq(t, state.Cells, pg.Size.Cols-2)

		// Verify our point map
		expectEq(t, len(pointMap), len(output))
		for i := range len(output) {
			expectEq(t, pointMap[i], point.Coordinate{X: 0, Y: 1})
		}
	}

	// Wide only (from tail)
	{
		pointMap = nil
		f.StartY = 1
		f.StartX = 1
		out, state := runPage(f)
		output := out
		expectEq(t, output, "⚡")
		expectEq(t, state.Rows, pg.Size.Rows-1)
		expectEq(t, state.Cells, pg.Size.Cols-2)

		// Verify our point map
		expectEq(t, len(pointMap), len(output))
		for i := range len(output) {
			expectEq(t, pointMap[i], point.Coordinate{X: 0, Y: 1})
		}
	}
}

// zig-pending: terminal/formatter.zig: Page plain multiline
func TestFormatPagePlainMultiline(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello\r\nworld")

	// Verify we have only a single page
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())

	// Create the f
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	var pointMap []point.Coordinate
	f.Points = &pointMap

	// Verify output
	out, state := runPage(f)
	output := out
	expectEq(t, output, "hello\nworld")
	expectEq(t, state.Rows, pg.Size.Rows-1)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
	expectEq(t, pointMap[5], point.Coordinate{X: 4, Y: 0})

	// \n
	for i := range 5 {
		expectEq(t, pointMap[6+i], point.Coordinate{X: i, Y: 1})
	}
}

// zig-pending: terminal/formatter.zig: Page plain multiline rectangle
func TestFormatPagePlainMultilineRectangle(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello\r\nworld")

	// Verify we have only a single page
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())

	// Create the f
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartX = 1
	f.EndX = 3
	f.Rectangle = true
	var pointMap []point.Coordinate
	f.Points = &pointMap

	// Verify output
	out, state := runPage(f)
	output := out
	expectEq(t, output, "ell\norl")
	expectEq(t, state.Rows, pg.Size.Rows-1)
	expectEq(t, state.Cells, 0)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 3 {
		expectEq(t, pointMap[i], point.Coordinate{X: i + 1, Y: 0})
	}
	expectEq(t, pointMap[3], point.Coordinate{X: 3, Y: 0})

	// \n
	for i := range 3 {
		expectEq(t, pointMap[4+i], point.Coordinate{X: i + 1, Y: 1})
	}
}

// zig-pending: terminal/formatter.zig: Page plain multi blank lines
func TestFormatPagePlainMultiBlankLines(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello\r\n\r\n\r\nworld")

	// Verify we have only a single page
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())

	// Create the f
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	var pointMap []point.Coordinate
	f.Points = &pointMap

	// Verify output
	out, state := runPage(f)
	output := out
	expectEq(t, output, "hello\n\n\nworld")
	expectEq(t, state.Rows, pg.Size.Rows-3)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
	expectEq(t, pointMap[5], point.Coordinate{X: 4, Y: 0})

	// \n after row 0
	expectEq(t, pointMap[6], point.Coordinate{X: 0, Y: 1})

	// \n after blank row 1
	expectEq(t, pointMap[7], point.Coordinate{X: 0, Y: 2})

	// \n after blank row 2
	for i := range 5 {
		expectEq(t, pointMap[8+i], point.Coordinate{X: i, Y: 3})
	}
}

// zig-pending: terminal/formatter.zig: Page plain trailing blank lines
func TestFormatPagePlainTrailingBlankLines(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello\r\nworld\r\n\r\n")

	// Verify we have only a single page
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())

	// Create the f
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	var pointMap []point.Coordinate
	f.Points = &pointMap

	// Verify output. We expect there to be no trailing newlines because
	// we can't differentiate trailing blank lines as being meaningful because
	// the page f can't see the cursor position.
	out, state := runPage(f)
	output := out
	expectEq(t, output, "hello\nworld")
	expectEq(t, state.Rows, pg.Size.Rows-1)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
	expectEq(t, pointMap[5], point.Coordinate{X: 4, Y: 0})

	// \n
	for i := range 5 {
		expectEq(t, pointMap[6+i], point.Coordinate{X: i, Y: 1})
	}
}

// zig-pending: terminal/formatter.zig: Page plain trailing whitespace
func TestFormatPagePlainTrailingWhitespace(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello   \r\nworld   ")

	// Verify we have only a single page
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())

	// Create the f
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	var pointMap []point.Coordinate
	f.Points = &pointMap

	// Verify output. We expect there to be no trailing newlines because
	// we can't differentiate trailing blank lines as being meaningful because
	// the page f can't see the cursor position.
	out, state := runPage(f)
	output := out
	expectEq(t, output, "hello\nworld")
	expectEq(t, state.Rows, pg.Size.Rows-1)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
	expectEq(t, pointMap[5], point.Coordinate{X: 4, Y: 0})

	// \n
	for i := range 5 {
		expectEq(t, pointMap[6+i], point.Coordinate{X: i, Y: 1})
	}
}

// zig-pending: terminal/formatter.zig: Page plain trailing whitespace no trim
func TestFormatPagePlainTrailingWhitespaceNoTrim(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello   \r\nworld  ")

	// Verify we have only a single page
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())

	// Create the f
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.Plain})
	var pointMap []point.Coordinate
	f.Points = &pointMap

	// Verify output. We expect there to be no trailing newlines because
	// we can't differentiate trailing blank lines as being meaningful because
	// the page f can't see the cursor position.
	out, state := runPage(f)
	output := out
	expectEq(t, output, "hello   \nworld  ")
	expectEq(t, state.Rows, pg.Size.Rows-1)
	expectEq(t, state.Cells, pg.Size.Cols-7)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 8 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
	expectEq(t, pointMap[8], point.Coordinate{X: 7, Y: 0})

	// \n
	for i := range 7 {
		expectEq(t, pointMap[9+i], point.Coordinate{X: i, Y: 1})
	}
}

// zig-pending: terminal/formatter.zig: Page plain with prior trailing state rows
func TestFormatPagePlainWithPriorTrailingStateRows(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.Trailing = formatter.TrailingState{Rows: 2, Cells: 0}
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out
	expectEq(t, output, "\n\nhello")
	expectEq(t, state.Rows, pg.Size.Rows)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	expectEq(t, pointMap[0], point.Coordinate{X: 0, Y: 0})

	// \n first blank row
	expectEq(t, pointMap[1], point.Coordinate{X: 0, Y: 1})

	// \n second blank row
	for i := range 5 {
		expectEq(t, pointMap[2+i], point.Coordinate{X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page plain with prior trailing state cells no wrapped line
func TestFormatPagePlainWithPriorTrailingStateCellsNoWrappedLine(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.Trailing = formatter.TrailingState{Rows: 0, Cells: 3}
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out

	// Blank cells are reset when row is not a wrap continuation
	expectEq(t, output, "hello")
	expectEq(t, state.Rows, pg.Size.Rows)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page plain with prior trailing state cells with wrap continuation
func TestFormatPagePlainWithPriorTrailingStateCellsWithWrapContinuation(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("world")
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())
	pg := pages.Last().Page()

	// Surgically modify the first row to be a wrap continuation
	row := pg.Row(0)
	row.SetWrapContinuation(true)
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.Plain, Unwrap: true, Trim: true})
	f.Trailing = formatter.TrailingState{Rows: 0, Cells: 3}
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out

	// Blank cells are preserved when row is a wrap continuation with unwrap enabled
	expectEq(t, output, "   world")
	expectEq(t, state.Rows, pg.Size.Rows)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map - 3 spaces from prior trailing state + "world"
	expectEq(t, len(pointMap), len(output))

	// The 3 blank cells can't go back beyond (0,0) so they all map to (0,0)
	expectEq(t, pointMap[0], point.Coordinate{X: 0, Y: 0})

	// space
	expectEq(t, pointMap[1], point.Coordinate{X: 0, Y: 0})

	// space
	expectEq(t, pointMap[2], point.Coordinate{X: 0, Y: 0})

	// space
	for i := range 5 {
		expectEq(t, pointMap[3+i], point.Coordinate{X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page plain soft-wrapped without unwrap
func TestFormatPagePlainSoftWrappedWithoutUnwrap(t *testing.T) {
	term := newTerm(t, 10, 24, 10000)
	term.feed("hello world test")
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out

	// Without unwrap, wrapped lines show as separate lines
	expectEq(t, output, "hello worl\nd test")
	expectEq(t, state.Rows, pg.Size.Rows-1)
	expectEq(t, state.Cells, pg.Size.Cols-6)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 10 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
	expectEq(t, pointMap[10], point.Coordinate{X: 9, Y: 0})

	// \n
	for i := range 6 {
		expectEq(t, pointMap[11+i], point.Coordinate{X: i, Y: 1})
	}
}

// zig-pending: terminal/formatter.zig: Page plain soft-wrapped with unwrap
func TestFormatPagePlainSoftWrappedWithUnwrap(t *testing.T) {
	term := newTerm(t, 10, 24, 10000)
	term.feed("hello world test")
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.Plain, Unwrap: true, Trim: true})
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out

	// With unwrap, wrapped lines are joined together
	expectEq(t, output, "hello world test")
	expectEq(t, state.Rows, pg.Size.Rows-1)
	expectEq(t, state.Cells, pg.Size.Cols-6)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 10 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
	for i := range 6 {
		expectEq(t, pointMap[10+i], point.Coordinate{X: i, Y: 1})
	}
}

// zig-pending: terminal/formatter.zig: Page plain soft-wrapped 3 lines without unwrap
func TestFormatPagePlainSoftWrapped3LinesWithoutUnwrap(t *testing.T) {
	term := newTerm(t, 10, 24, 10000)
	term.feed("hello world this is a test")
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out

	// Without unwrap, wrapped lines show as separate lines
	expectEq(t, output, "hello worl\nd this is\na test")
	expectEq(t, state.Rows, pg.Size.Rows-2)
	expectEq(t, state.Cells, pg.Size.Cols-6)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 10 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
	expectEq(t, pointMap[10], point.Coordinate{X: 9, Y: 0})

	// \n
	for i := range 9 {
		expectEq(t, pointMap[11+i], point.Coordinate{X: i, Y: 1})
	}
	expectEq(t, pointMap[20], point.Coordinate{X: 8, Y: 1})

	// \n
	for i := range 6 {
		expectEq(t, pointMap[21+i], point.Coordinate{X: i, Y: 2})
	}
}

// zig-pending: terminal/formatter.zig: Page plain soft-wrapped 3 lines with unwrap
func TestFormatPagePlainSoftWrapped3LinesWithUnwrap(t *testing.T) {
	term := newTerm(t, 10, 24, 10000)
	term.feed("hello world this is a test")
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.Plain, Unwrap: true, Trim: true})
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out

	// With unwrap, wrapped lines are joined together
	expectEq(t, output, "hello world this is a test")
	expectEq(t, state.Rows, pg.Size.Rows-2)
	expectEq(t, state.Cells, pg.Size.Cols-6)

	// Verify point map - unwrapped text spans 3 rows
	expectEq(t, len(pointMap), len(output))
	for i := range 10 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
	for i := range 10 {
		expectEq(t, pointMap[10+i], point.Coordinate{X: i, Y: 1})
	}
	for i := range 6 {
		expectEq(t, pointMap[20+i], point.Coordinate{X: i, Y: 2})
	}
}

// zig-pending: terminal/formatter.zig: Page plain start_y subset
func TestFormatPagePlainStartYSubset(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello\r\nworld\r\ntest")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartY = 1
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out
	expectEq(t, output, "world\ntest")
	expectEq(t, state.Rows, pg.Size.Rows-2)
	expectEq(t, state.Cells, pg.Size.Cols-4)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 1})
	}
	expectEq(t, pointMap[5], point.Coordinate{X: 4, Y: 1})

	// \n
	for i := range 4 {
		expectEq(t, pointMap[6+i], point.Coordinate{X: i, Y: 2})
	}
}

// zig-pending: terminal/formatter.zig: Page plain end_y subset
func TestFormatPagePlainEndYSubset(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello\r\nworld\r\ntest")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.EndY = 1
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out
	expectEq(t, output, "hello\nworld")
	expectEq(t, state.Rows, 1)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
	expectEq(t, pointMap[5], point.Coordinate{X: 4, Y: 0})

	// \n
	for i := range 5 {
		expectEq(t, pointMap[6+i], point.Coordinate{X: i, Y: 1})
	}
}

// zig-pending: terminal/formatter.zig: Page plain start_y and end_y range
func TestFormatPagePlainStartYAndEndYRange(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello\r\nworld\r\ntest\r\nfoo")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartY = 1
	f.EndY = 2
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out
	expectEq(t, output, "world\ntest")
	expectEq(t, state.Rows, 1)
	expectEq(t, state.Cells, pg.Size.Cols-4)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 1})
	}
	expectEq(t, pointMap[5], point.Coordinate{X: 4, Y: 1})

	// \n
	for i := range 4 {
		expectEq(t, pointMap[6+i], point.Coordinate{X: i, Y: 2})
	}
}

// zig-pending: terminal/formatter.zig: Page plain start_y out of bounds
func TestFormatPagePlainStartYOutOfBounds(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartY = 30
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out
	expectEq(t, output, "")
	expectEq(t, state.Rows, 0)
	expectEq(t, state.Cells, 0)

	// Verify point map is empty
	expectEq(t, len(pointMap), 0)
}

// zig-pending: terminal/formatter.zig: Page plain end_y greater than rows
func TestFormatPagePlainEndYGreaterThanRows(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.EndY = 30
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out

	// Should clamp to page.size.rows and work normally
	expectEq(t, output, "hello")
	expectEq(t, state.Rows, pg.Size.Rows)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page plain end_y less than start_y
func TestFormatPagePlainEndYLessThanStartY(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartY = 5
	f.EndY = 2
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out
	expectEq(t, output, "")
	expectEq(t, state.Rows, 0)
	expectEq(t, state.Cells, 0)

	// Verify point map is empty
	expectEq(t, len(pointMap), 0)
}

// zig-pending: terminal/formatter.zig: Page plain start_x on first row only
func TestFormatPagePlainStartXOnFirstRowOnly(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello world")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartX = 6
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out
	expectEq(t, output, "world")
	expectEq(t, state.Rows, pg.Size.Rows)
	expectEq(t, state.Cells, pg.Size.Cols-11)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i + 6, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page plain end_x on last row only
func TestFormatPagePlainEndXOnLastRowOnly(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("first line\r\nsecond line\r\nthird line")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.EndY = 2
	f.EndX = 4
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out
	expectEq(t, output, "first line\nsecond line\nthird")
	expectEq(t, state.Rows, 1)
	expectEq(t, state.Cells, 0)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 10 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
	expectEq(t, pointMap[10], point.Coordinate{X: 9, Y: 0})

	// \n
	for i := range 11 {
		expectEq(t, pointMap[11+i], point.Coordinate{X: i, Y: 1})
	}
	expectEq(t, pointMap[22], point.Coordinate{X: 10, Y: 1})

	// \n
	for i := range 5 {
		expectEq(t, pointMap[23+i], point.Coordinate{X: i, Y: 2})
	}
}

// zig-pending: terminal/formatter.zig: Page plain start_x and end_x multiline
func TestFormatPagePlainStartXAndEndXMultiline(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello world\r\ntest case\r\nfoo bar")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartX = 6
	f.EndY = 2
	f.EndX = 2
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out

	// First row: "world" (start_x=6 to end of row)
	// Second row: "test case" (full row)
	// Third row: "foo" (start to end_x=2, inclusive)
	expectEq(t, output, "world\ntest case\nfoo")
	expectEq(t, state.Rows, 1)
	expectEq(t, state.Cells, 0)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i + 6, Y: 0})
	}
	expectEq(t, pointMap[5], point.Coordinate{X: 10, Y: 0})

	// \n
	for i := range 9 {
		expectEq(t, pointMap[6+i], point.Coordinate{X: i, Y: 1})
	}
	expectEq(t, pointMap[15], point.Coordinate{X: 8, Y: 1})

	// \n
	for i := range 3 {
		expectEq(t, pointMap[16+i], point.Coordinate{X: i, Y: 2})
	}
}

// zig-pending: terminal/formatter.zig: Page plain start_x out of bounds
func TestFormatPagePlainStartXOutOfBounds(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartX = 100
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out
	expectEq(t, output, "")
	expectEq(t, state.Rows, 0)
	expectEq(t, state.Cells, 0)

	// Verify point map is empty
	expectEq(t, len(pointMap), 0)
}

// zig-pending: terminal/formatter.zig: Page plain end_x greater than cols
func TestFormatPagePlainEndXGreaterThanCols(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.EndX = 100
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out
	expectEq(t, output, "hello")
	expectEq(t, state.Rows, pg.Size.Rows)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page plain end_x less than start_x single row
func TestFormatPagePlainEndXLessThanStartXSingleRow(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartX = 10
	f.EndY = 0
	f.EndX = 5
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out
	expectEq(t, output, "")
	expectEq(t, state.Rows, 0)
	expectEq(t, state.Cells, 0)

	// Verify point map is empty
	expectEq(t, len(pointMap), 0)
}

// zig-pending: terminal/formatter.zig: Page plain start_y non-zero ignores trailing state
func TestFormatPagePlainStartYNonZeroIgnoresTrailingState(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello\r\nworld")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartY = 1
	f.Trailing = formatter.TrailingState{Rows: 5, Cells: 10}
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out

	// Should NOT output the 5 newlines from trailing_state because start_y is non-zero
	expectEq(t, output, "world")
	expectEq(t, state.Rows, pg.Size.Rows-1)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 1})
	}
}

// zig-pending: terminal/formatter.zig: Page plain start_x non-zero ignores trailing state
func TestFormatPagePlainStartXNonZeroIgnoresTrailingState(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello world")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartX = 6
	f.Trailing = formatter.TrailingState{Rows: 2, Cells: 8}
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out

	// Should NOT output the 2 newlines or 8 spaces from trailing_state because start_x is non-zero
	expectEq(t, output, "world")
	expectEq(t, state.Rows, pg.Size.Rows)
	expectEq(t, state.Cells, pg.Size.Cols-11)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i + 6, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page plain start_y and start_x zero uses trailing state
func TestFormatPagePlainStartYAndStartXZeroUsesTrailingState(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	f.StartY = 0
	f.StartX = 0
	f.Trailing = formatter.TrailingState{Rows: 2, Cells: 0}
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, state := runPage(f)
	output := out

	// SHOULD output the 2 newlines from trailing_state because both start_y and start_x are 0
	expectEq(t, output, "\n\nhello")
	expectEq(t, state.Rows, pg.Size.Rows)
	expectEq(t, state.Cells, pg.Size.Cols-5)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	expectEq(t, pointMap[0], point.Coordinate{X: 0, Y: 0})

	// \n first blank row
	expectEq(t, pointMap[1], point.Coordinate{X: 0, Y: 1})

	// \n second blank row
	for i := range 5 {
		expectEq(t, pointMap[2+i], point.Coordinate{X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page plain single line with styling
func TestFormatPagePlainSingleLineWithStyling(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello, \x1b[1mworld\x1b[0m")

	// Verify we have only a single page
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())

	// Create the f
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.Plain))
	var pointMap []point.Coordinate
	f.Points = &pointMap

	// Verify output
	out, state := runPage(f)
	output := out
	expectEq(t, output, "hello, world")
	expectEq(t, state.Rows, pg.Size.Rows)
	expectEq(t, state.Cells, pg.Size.Cols-12)

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 12 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page VT single line plain text
func TestFormatPageVTSingleLinePlainText(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "hello")

	// Verify point map
	expectEq(t, len(pointMap), len(output))
	for i := range 5 {
		expectEq(t, pointMap[i], point.Coordinate{X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page VT single line with bold
func TestFormatPageVTSingleLineWithBold(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("\x1b[1mhello\x1b[0m")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "\x1b[0m\x1b[1mhello\x1b[0m")

	// Verify point map - style sequences should point to first character they style
	expectEq(t, len(pointMap), len(output))

	// \x1b[0m = 4 bytes, \x1b[1m = 4 bytes, total 8 bytes of style sequences
	// All style bytes should map to the first styled character at (0, 0)
	for i := range 8 {
		expectEq(t, pointMap[i], point.Coordinate{X: 0, Y: 0})
	}

	// Then "hello" maps to its respective positions
	for i := range 5 {
		expectEq(t, pointMap[8+i], point.Coordinate{X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page VT multiple styles
func TestFormatPageVTMultipleStyles(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("\x1b[1mhello \x1b[3mworld\x1b[0m")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "\x1b[0m\x1b[1mhello \x1b[0m\x1b[1m\x1b[3mworld\x1b[0m")

	// Verify point map matches output length
	expectEq(t, len(pointMap), len(output))
}

// zig-pending: terminal/formatter.zig: Page VT with foreground color
func TestFormatPageVTWithForegroundColor(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("\x1b[31mred\x1b[0m")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "\x1b[0m\x1b[38;5;1mred\x1b[0m")

	// Verify point map - style sequences should point to first character they style
	expectEq(t, len(pointMap), len(output))

	// \x1b[0m = 4 bytes, \x1b[38;5;1m = 9 bytes, total 13 bytes of style sequences
	// All style bytes should map to the first styled character at (0, 0)
	for i := range 13 {
		expectEq(t, pointMap[i], point.Coordinate{X: 0, Y: 0})
	}

	// Then "red" maps to its respective positions
	for i := range 3 {
		expectEq(t, pointMap[13+i], point.Coordinate{X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page VT with background and foreground colors
func TestFormatPageVTWithBackgroundAndForegroundColors(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.VT, Trim: true, Background: &color.RGB{R: 0x12, G: 0x34, B: 0x56}, Foreground: &color.RGB{R: 0xab, G: 0xcd, B: 0xef}})
	out, _ := runPage(f)
	output := out

	// Should emit OSC 10 for foreground, OSC 11 for background, then the text
	expectEq(t, output, "\x1b]10;rgb:ab/cd/ef\x1b\\\x1b]11;rgb:12/34/56\x1b\\hello")
}

// zig-pending: terminal/formatter.zig: Page VT multi-line with styles
func TestFormatPageVTMultiLineWithStyles(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("\x1b[1mfirst\x1b[0m\r\n\x1b[3msecond\x1b[0m")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, _ := runPage(f)
	output := out

	// Note: style is reset before newline to prevent background colors from
	// bleeding to the next line's leading cells.
	expectEq(t, output, "\x1b[0m\x1b[1mfirst\x1b[0m\r\n\x1b[0m\x1b[3msecond\x1b[0m")

	// Verify point map matches output length
	expectEq(t, len(pointMap), len(output))
}

// zig-pending: terminal/formatter.zig: Page VT duplicate style not emitted twice
func TestFormatPageVTDuplicateStyleNotEmittedTwice(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("\x1b[1mhel\x1b[1mlo\x1b[0m")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "\x1b[0m\x1b[1mhello\x1b[0m")

	// Verify point map matches output length
	expectEq(t, len(pointMap), len(output))
}

// zig-pending: terminal/formatter.zig: Page VT with hyperlinks
func TestFormatPageVTWithHyperlinks(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("\x1b]8;;https://example.com\x1b\\link text\x1b]8;;\x1b\\ normal")
	pages := term.Pages
	pg := pages.Last().Page()
	var pointMap []point.Coordinate
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	f.Points = &pointMap
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "\x1b]8;;https://example.com\x1b\\link text\x1b]8;;\x1b\\ normal")
	expectEq(t, len(pointMap), len(output))
}

// zig-pending: terminal/formatter.zig: Page VT with explicit hyperlink id
func TestFormatPageVTWithExplicitHyperlinkId(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("\x1b]8;id=a;https://example.com\x1b\\one\x1b]8;;\x1b\\")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	out, _ := runPage(f)
	expectEq(t, out, "\x1b]8;id=a;https://example.com\x1b\\one\x1b]8;;\x1b\\")
}

// zig-pending: terminal/formatter.zig: Page VT with hyperlink across rows
func TestFormatPageVTWithHyperlinkAcrossRows(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// The hyperlink stays open across the line break.
	term.feed("\x1b]8;;https://example.com\x1b\\ab\r\ncd\x1b]8;;\x1b\\")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	out, _ := runPage(f)
	expectEq(t, out, "\x1b]8;;https://example.com\x1b\\ab\r\ncd\x1b]8;;\x1b\\")
}

// zig-pending: terminal/formatter.zig: Page VT steps over blank cells in a hyperlink
func TestFormatPageVTStepsOverBlankCellsInAHyperlink(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// The cells skipped by the cursor movement are blank and have no
	// hyperlink. Stepping over them doesn't write them, so the
	// hyperlink stays open.
	term.feed("\x1b]8;;https://example.com\x1b\\ab\x1b[5Gcd\x1b]8;;\x1b\\")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	out, _ := runPage(f)
	expectEq(t, out, "\x1b]8;;https://example.com\x1b\\ab\x1b[2Ccd\x1b]8;;\x1b\\")
}

// zig-pending: terminal/formatter.zig: Page VT unwrap closes a hyperlink before blank cells
func TestFormatPageVTUnwrapClosesAHyperlinkBeforeBlankCells(t *testing.T) {
	term := newTerm(t, 10, 5, 10000)

	// The blanks before the wrapped wide character carry over to the
	// next row, so they are written as spaces, which must not have the
	// hyperlink.
	term.feed("\x1b]8;;https://example.com\x1b\\abc\x1b[10G中\x1b]8;;\x1b\\")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	f.Options.Unwrap = true
	out, _ := runPage(f)
	expectEq(t, out, "\x1b]8;;https://example.com\x1b\\abc\x1b]8;;\x1b\\"+"      "+"\x1b]8;;https://example.com\x1b\\中\x1b]8;;\x1b\\")
}

// zig-pending: terminal/formatter.zig: Page VT switches between hyperlinks without closing
func TestFormatPageVTSwitchesBetweenHyperlinksWithoutClosing(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Opening a hyperlink replaces the open one, so no close is needed
	// between two hyperlinks.
	term.feed("\x1b]8;;https://a.example\x1b\\ab\x1b]8;;https://b.example\x1b\\cd\x1b]8;;\x1b\\")
	pages := term.Pages
	pg := pages.Last().Page()
	var pointMap []point.Coordinate
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	f.Points = &pointMap
	out, _ := runPage(f)
	openA := "\x1b]8;;https://a.example\x1b\\"
	openB := "\x1b]8;;https://b.example\x1b\\"
	close := "\x1b]8;;\x1b\\"
	expectEq(t, out, openA+"ab"+openB+"cd"+close)

	// Each opening maps to its first cell, the close to the last cell.
	var expected []point.Coordinate
	expected = append(expected, slices.Repeat([]point.Coordinate{{X: 0}}, len(openA)+1)...)
	expected = append(expected, slices.Repeat([]point.Coordinate{{X: 1}}, 1)...)
	expected = append(expected, slices.Repeat([]point.Coordinate{{X: 2}}, len(openB)+1)...)
	expected = append(expected, slices.Repeat([]point.Coordinate{{X: 3}}, 1+len(close))...)
	expectSlice(t, pointMap, expected)
}

// zig-pending: terminal/formatter.zig: Page VT closes a hyperlink on a row without hyperlinks
func TestFormatPageVTClosesAHyperlinkOnARowWithoutHyperlinks(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// The hyperlink is still open at the end of the first row, and the
	// second row has none.
	term.feed("\x1b]8;;https://example.com\x1b\\ab\x1b]8;;\x1b\\\r\ncd")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	out, _ := runPage(f)
	expectEq(t, out, "\x1b]8;;https://example.com\x1b\\ab\r\n\x1b]8;;\x1b\\cd")
}

// zig-pending: terminal/formatter.zig: Page html with multiple styles
func TestFormatPageHtmlWithMultipleStyles(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Set bold, then italic, then reset
	term.feed("\x1b[1mbold\x1b[3mitalic\x1b[0mnormal")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">"+"<div style=\"display: inline;font-weight: bold;\">bold</div>"+"<div style=\"display: inline;font-weight: bold;font-style: italic;\">italic</div>"+"normal"+"</div>")
}

// zig-pending: terminal/formatter.zig: Page html plain text
func TestFormatPageHtmlPlainText(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello, world")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out

	// Plain text without styles should be wrapped in monospace div
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">hello, world</div>")
}

// zig-pending: terminal/formatter.zig: Page html with colors
func TestFormatPageHtmlWithColors(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Set red foreground, blue background
	term.feed("\x1b[31;44mcolored")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">"+"<div style=\"display: inline;color: var(--vt-palette-1);background-color: var(--vt-palette-4);\">colored</div>"+"</div>")
}

// zig-pending: terminal/formatter.zig: Page html with background and foreground colors
func TestFormatPageHtmlWithBackgroundAndForegroundColors(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true, Background: &color.RGB{R: 0x12, G: 0x34, B: 0x56}, Foreground: &color.RGB{R: 0xab, G: 0xcd, B: 0xef}})
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;background-color: #123456;color: #abcdef;\">hello</div>")
}

// zig-pending: terminal/formatter.zig: Page html with escaping
func TestFormatPageHtmlWithEscaping(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("<tag>&\"'text")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">&lt;tag&gt;&amp;&quot;&#39;text</div>")

	// Verify point map length matches output
	expectEq(t, len(pointMap), len(output))

	// Opening wrapper div
	wrapperStart := "<div style=\"font-family: monospace; white-space: pre;\">"
	wrapperStartLen := len(wrapperStart)
	for i := range wrapperStartLen {
		expectEq(t, pointMap[i], point.Coordinate{X: 0, Y: 0})
	}

	// Verify each character maps correctly, accounting for escaping
	offset := wrapperStartLen

	// < (4 bytes: &lt;) -> x=0
	for i := range 4 {
		expectEq(t, pointMap[offset+i], point.Coordinate{X: 0, Y: 0})
	}

	// t (1 byte) -> x=1
	expectEq(t, pointMap[offset+4], point.Coordinate{X: 1, Y: 0})

	// a (1 byte) -> x=2
	expectEq(t, pointMap[offset+5], point.Coordinate{X: 2, Y: 0})

	// g (1 byte) -> x=3
	expectEq(t, pointMap[offset+6], point.Coordinate{X: 3, Y: 0})

	// > (4 bytes: &gt;) -> x=4
	for i := range 4 {
		expectEq(t, pointMap[offset+7+i], point.Coordinate{X: 4, Y: 0})
	}

	// & (5 bytes: &amp;) -> x=5
	for i := range 5 {
		expectEq(t, pointMap[offset+11+i], point.Coordinate{X: 5, Y: 0})
	}

	// " (6 bytes: &quot;) -> x=6
	for i := range 6 {
		expectEq(t, pointMap[offset+16+i], point.Coordinate{X: 6, Y: 0})
	}

	// ' (5 bytes: &#39;) -> x=7
	for i := range 5 {
		expectEq(t, pointMap[offset+22+i], point.Coordinate{X: 7, Y: 0})
	}

	// t (1 byte) -> x=8
	expectEq(t, pointMap[offset+27], point.Coordinate{X: 8, Y: 0})

	// e (1 byte) -> x=9
	expectEq(t, pointMap[offset+28], point.Coordinate{X: 9, Y: 0})

	// x (1 byte) -> x=10
	expectEq(t, pointMap[offset+29], point.Coordinate{X: 10, Y: 0})

	// t (1 byte) -> x=11
	expectEq(t, pointMap[offset+30], point.Coordinate{X: 11, Y: 0})
}

// zig-pending: terminal/formatter.zig: Page html with unicode as numeric entities
func TestFormatPageHtmlWithUnicodeAsNumericEntities(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Box drawing characters that caused issue #9426
	term.feed("╰─ ❯")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out

	// Expected: box drawing chars as numeric entities
	// ╰ = U+2570 = 9584, ─ = U+2500 = 9472, ❯ = U+276F = 10095
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">&#9584;&#9472; &#10095;</div>")
}

// zig-pending: terminal/formatter.zig: Page html trailing blank lines
func TestFormatPageHtmlTrailingBlankLines(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello\r\nworld\r\n\r\n")
	pages := term.Pages
	expect(t, pages.First() != nil)
	expect(t, pages.First() == pages.Last())
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, state := runPage(f)
	output := out

	// The closing div behaves as a newline
	expectEq(t, state.Rows, pg.Size.Rows-2)
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">hello\nworld</div>")
}

// zig-pending: terminal/formatter.zig: Page html ascii characters unchanged
func TestFormatPageHtmlAsciiCharactersUnchanged(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello world")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out

	// ASCII should be emitted directly
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">hello world</div>")
}

// zig-pending: terminal/formatter.zig: Page html mixed ascii and unicode
func TestFormatPageHtmlMixedAsciiAndUnicode(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("test ╰─❯ ok")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out

	// Mix of ASCII and Unicode entities
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">test &#9584;&#9472;&#10095; ok</div>")
}

// zig-pending: terminal/formatter.zig: Page VT with palette option emits RGB
func TestFormatPageVTWithPaletteOptionEmitsRGB(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Set a custom palette color and use it
	palette := *color.Default
	palette[1] = color.RGB{R: 0xAB, G: 0xCD, B: 0xEF}
	term.feed("\x1b[31mred")
	pg := term.Pages.Last().Page()

	// Without palette option
	{
		f := formatter.NewPage(pg, formatter.Default(formatter.VT))
		out, _ := runPage(f)
		expectEq(t, out, "\x1b[0m\x1b[38;5;1mred\x1b[0m")
	}

	// With palette option - should emit RGB directly
	{
		opts := formatter.Default(formatter.VT)
		opts.Palette = &palette
		f := formatter.NewPage(pg, opts)
		out, _ := runPage(f)
		expectEq(t, out, "\x1b[0m\x1b[38;2;171;205;239mred\x1b[0m")
	}
}

// zig-pending: terminal/formatter.zig: Page html with palette option emits RGB
func TestFormatPageHtmlWithPaletteOptionEmitsRGB(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Set a custom palette color and use it
	palette := *color.Default
	palette[1] = color.RGB{R: 0xAB, G: 0xCD, B: 0xEF}
	term.feed("\x1b[31mred")
	pg := term.Pages.Last().Page()

	// Without palette option
	{
		f := formatter.NewPage(pg, formatter.Default(formatter.HTML))
		out, _ := runPage(f)
		expectEq(t, out, "<div style=\"font-family: monospace; white-space: pre;\">"+
			"<div style=\"display: inline;color: var(--vt-palette-1);\">red</div>"+
			"</div>")
	}

	// With palette option - should emit RGB directly
	{
		opts := formatter.Default(formatter.HTML)
		opts.Palette = &palette
		f := formatter.NewPage(pg, opts)
		out, _ := runPage(f)
		expectEq(t, out, "<div style=\"font-family: monospace; white-space: pre;\">"+
			"<div style=\"display: inline;color: rgb(171, 205, 239);\">red</div>"+
			"</div>")
	}
}

// zig-pending: terminal/formatter.zig: Page VT style reset properly closes styles
func TestFormatPageVTStyleResetProperlyClosesStyles(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Set bold, then reset with SGR 0
	term.feed("\x1b[1mbold\x1b[0mnormal")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	out, _ := runPage(f)
	output := out

	// The reset should properly close the bold style
	expectEq(t, output, "\x1b[0m\x1b[1mbold\x1b[0mnormal")
}

// zig-pending: terminal/formatter.zig: Page codepoint_map single replacement
func TestFormatPageCodepointMapSingleReplacement(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello world")
	opts := formatter.Default(formatter.Plain)
	opts.CodepointMap = []formatter.CodepointMap{{First: 'o', Last: 'o', Codepoint: 'x'}}
	f := formatter.NewPage(term.Pages.Last().Page(), opts)
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, _ := runPage(f)
	expectEq(t, out, "hellx wxrld")

	// Verify point map - each output byte should map to original cell position
	expectEq(t, len(pointMap), len(out))
	for i, x := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10} {
		expectEq(t, pointMap[i], point.Coordinate{X: x, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page codepoint_map conflicting replacement prefers last
func TestFormatPageCodepointMapConflicting(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	opts := formatter.Default(formatter.Plain)
	opts.CodepointMap = []formatter.CodepointMap{{First: 'o', Last: 'o', Codepoint: 'x'}, {First: 'o', Last: 'o', Codepoint: 'y'}}
	f := formatter.NewPage(term.Pages.Last().Page(), opts)
	out, _ := runPage(f)
	expectEq(t, out, "helly")
}

// zig-pending: terminal/formatter.zig: Page codepoint_map replace with string
func TestFormatPageCodepointMapString(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello")
	opts := formatter.Default(formatter.Plain)
	opts.CodepointMap = []formatter.CodepointMap{{First: 'o', Last: 'o', Text: "XYZ"}}
	f := formatter.NewPage(term.Pages.Last().Page(), opts)
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, _ := runPage(f)
	expectEq(t, out, "hellXYZ")

	// Verify point map - each output byte should map to original cell position
	expectEq(t, len(pointMap), len(out))
	for i, x := range []int{0, 1, 2, 3, 4, 4, 4} {
		expectEq(t, pointMap[i], point.Coordinate{X: x, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page codepoint_map range replacement
func TestFormatPageCodepointMapRange(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("abcdefg")
	opts := formatter.Default(formatter.Plain)
	opts.CodepointMap = []formatter.CodepointMap{{First: 'b', Last: 'e', Codepoint: 'X'}}
	f := formatter.NewPage(term.Pages.Last().Page(), opts)
	out, _ := runPage(f)
	expectEq(t, out, "aXXXXfg")
}

// zig-pending: terminal/formatter.zig: Page codepoint_map multiple ranges
func TestFormatPageCodepointMapMultiple(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello world")
	opts := formatter.Default(formatter.Plain)
	opts.CodepointMap = []formatter.CodepointMap{{First: 'a', Last: 'm', Codepoint: 'A'}, {First: 'n', Last: 'z', Codepoint: 'Z'}}
	f := formatter.NewPage(term.Pages.Last().Page(), opts)
	out, _ := runPage(f)
	expectEq(t, out, "AAAAZ ZZZAA")
}

// zig-pending: terminal/formatter.zig: Page codepoint_map unicode replacement
func TestFormatPageCodepointMapUnicode(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello ⚡ world")
	opts := formatter.Default(formatter.Plain)
	opts.CodepointMap = []formatter.CodepointMap{{First: '⚡', Last: '⚡', Text: "🔥"}}
	f := formatter.NewPage(term.Pages.Last().Page(), opts)
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, _ := runPage(f)
	expectEq(t, out, "hello 🔥 world")

	// Verify point map - each output byte should map to original cell position
	expectEq(t, len(pointMap), len(out))
	for i, x := range []int{0, 1, 2, 3, 4, 5, 6, 6, 6, 6, 8, 9, 10, 11, 12, 13} {
		expectEq(t, pointMap[i], point.Coordinate{X: x, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page codepoint_map with styled formats
func TestFormatPageCodepointMapStyled(t *testing.T) {
	term := newTerm(t, 10, 24, 10000)
	term.feed("\x1b[31mred text\x1b[0m")
	opts := formatter.Default(formatter.VT)
	opts.CodepointMap = []formatter.CodepointMap{{First: 'e', Last: 'e', Codepoint: 'X'}}
	f := formatter.NewPage(term.Pages.Last().Page(), opts)
	out, _ := runPage(f)
	expectEq(t, out, "\x1b[0m\x1b[38;5;1mrXd tXxt\x1b[0m")
}

// zig-pending: terminal/formatter.zig: Page codepoint_map empty map
func TestFormatPageCodepointMapEmpty(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello world")
	opts := formatter.Default(formatter.Plain)
	opts.CodepointMap = []formatter.CodepointMap{}
	f := formatter.NewPage(term.Pages.Last().Page(), opts)
	out, _ := runPage(f)
	expectEq(t, out, "hello world")
}

// zig-pending: terminal/formatter.zig: Page VT background color on trailing blank cells
func TestFormatPageVTBackgroundColorOnTrailingBlankCells(t *testing.T) {
	term := newTerm(t, 20, 5, 10000)

	// Simulate a TUI row: "CPU:" with text, then trailing cells with red background
	// to end of line (no text after the colored region).
	// \x1b[41m sets red background, then EL fills rest of row with that bg.
	term.feed("CPU:\x1b[41m\x1b[K")
	// Reset colors and move to next line with different content
	term.feed("\x1b[0m\r\nline2")

	f := formatter.NewPage(term.Pages.Last().Page(), formatter.Default(formatter.VT))
	f.Options.Trim = false // Don't trim so we can see the trailing behavior
	out, _ := runPage(f)

	// The red background should appear BEFORE the newline, not after.
	line1, _, ok := strings.Cut(out, "\r\n")
	expect(t, ok)
	expect(t, strings.Contains(line1, "\x1b[41m") || strings.Contains(line1, "\x1b[48;5;1m"))
}

// zig-pending: terminal/formatter.zig: Page VT steps over a gap
func TestFormatPageVTStepsOverAGap(t *testing.T) {
	term := newTerm(t, 20, 5, 10000)

	// The gap after the red text is empty and has no background.
	term.feed("\x1b[41mred\x1b[0m\x1b[10Gplain")
	pages := term.Pages
	pg := pages.Last().Page()
	var pointMap []point.Coordinate
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	f.Points = &pointMap
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "\x1b[0m\x1b[48;5;1mred\x1b[6C\x1b[0mplain")
	expectEq(t, len(pointMap), len(output))

	// The CUF maps to the first cell of the gap.
	cuf := strings.Index(output, "\x1b[6C")
	for i := cuf; i < cuf+4; i++ {
		expectEq(t, pointMap[i], point.Coordinate{X: 3, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Page VT erases cells that only have a background
func TestFormatPageVTErasesCellsThatOnlyHaveABackground(t *testing.T) {
	term := newTerm(t, 10, 5, 10000)

	// Erasing to the end of the row with a background set.
	term.feed("CPU:\x1b[41m\x1b[K\x1b[0m")
	pages := term.Pages
	pg := pages.Last().Page()
	var pointMap []point.Coordinate
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	f.Points = &pointMap
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "CPU:\x1b[0m\x1b[48;5;1m\x1b[6X\x1b[6C\x1b[0m")
	expectEq(t, len(pointMap), len(output))
}

// zig-pending: terminal/formatter.zig: Page VT keeps rows that only have a background
func TestFormatPageVTKeepsRowsThatOnlyHaveABackground(t *testing.T) {
	term := newTerm(t, 5, 2, 10000)

	// Erasing the screen with a background set paints every cell.
	term.feed("\x1b[44m\x1b[2J\x1b[Hab\x1b[0m")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	out, _ := runPage(f)
	expectEq(t, out, "\x1b[0m\x1b[48;5;4mab\x1b[3X\x1b[3C\x1b[0m\r\n"+"\x1b[0m\x1b[48;5;4m\x1b[5X\x1b[5C\x1b[0m")
}

// zig-pending: terminal/formatter.zig: Page VT unwrap writes blanks before a wrapped wide character
func TestFormatPageVTUnwrapWritesBlanksBeforeAWrappedWideCharacter(t *testing.T) {
	term := newTerm(t, 10, 5, 10000)

	// The wide character doesn't fit in the last column, so it wraps,
	// and the blanks before it carry over to the next row.
	term.feed("\x1b[41mabc\x1b[0m\x1b[10G中")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Default(formatter.VT))
	f.Options.Unwrap = true

	// CUF can't cross the row, so the blanks are spaces, written
	// without the pen of the text before them.
	out, _ := runPage(f)
	expectEq(t, out, "\x1b[0m\x1b[48;5;1mabc\x1b[0m      中")
}

// zig-pending: terminal/formatter.zig: Page HTML with hyperlinks
func TestFormatPageHTMLWithHyperlinks(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Start a hyperlink, write some text, end it
	term.feed("\x1b]8;;https://example.com\x1b\\link text\x1b]8;;\x1b\\ normal")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">"+"<a href=\"https://example.com\">link text</a> normal"+"</div>")
}

// zig-pending: terminal/formatter.zig: Page HTML hyperlink href is only written for allowed URIs
func TestFormatPageHTMLHyperlinkHrefIsOnlyWrittenForAllowedURIs(t *testing.T) {
	const no = `<a href="#">`
	for _, c := range []struct{ uri, open string }{
		{"http://example.com", `<a href="http://example.com">`},
		{"https://example.com", `<a href="https://example.com">`},
		{"HTTPS://example.com", `<a href="HTTPS://example.com">`},
		{"mailto:a@example.com", `<a href="mailto:a@example.com">`},

		// Script and document schemes.
		{"javascript:alert(1)", no},
		{"JaVaScRiPt:alert(1)", no},
		{"vbscript:msgbox(1)", no},
		{"data:text/html,<script>alert(1)</script>", no},
		{"blob:https://example.com/1", no},

		// Browsers skip a leading space before they read the scheme.
		{" javascript:alert(1)", no},
		{" https://example.com", no},

		// Files, with or without a host.
		{"file:///home/user/a.txt", `<a href="file:///home/user/a.txt">`},
		{"file://localhost/home/user/a.txt", `<a href="file://localhost/home/user/a.txt">`},
		{"file://myhost/home/user/a.txt", `<a href="file://myhost/home/user/a.txt">`},
		{"FILE:///C:/Users/a.txt", `<a href="FILE:///C:/Users/a.txt">`},

		// Schemes that start another application.
		{"ssh://example.com", no},
		{"x-custom://example.com", no},

		// No scheme, or no "//" after it.
		{"//example.com/a", no},
		{"/etc/passwd", no},
		{"example.com", no},
		{"https:example.com", no},
		{"file:/home/user/a.txt", no},
		{"file:home/user/a.txt", no},
		{"http", no},
	} {
		term := newTerm(t, 80, 24, 10000)
		term.feed("\x1b]8;;" + c.uri + "\x1b\\link\x1b]8;;\x1b\\ normal")
		f := formatter.NewPage(term.Pages.Last().Page(), formatter.Default(formatter.HTML))
		var pointMap []point.Coordinate
		f.Points = &pointMap
		out, _ := runPage(f)
		expectEq(t, out, `<div style="font-family: monospace; white-space: pre;">`+
			c.open+"link</a> normal</div>")
		expectEq(t, len(pointMap), len(out))
	}
}

// zig-pending: terminal/formatter.zig: Page HTML hyperlink href percent-encodes bytes outside printable ASCII
func TestFormatPageHTMLHyperlinkHrefPercentEncodesBytesOutsidePrintableASCII(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// UTF-8, a space, an invalid byte, DEL, then HTML special characters.
	term.feed("\x1b]8;;https://example.com/caf\xC3\xA9 a\xFF\x7F?a=\"1\"&b=<2>\x1b\\link\x1b]8;;\x1b\\")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">"+"<a href=\"https://example.com/caf%C3%A9%20a%FF%7F?a=&quot;1&quot;&amp;b=&lt;2&gt;\">link</a>"+"</div>")
}

// zig-pending: terminal/formatter.zig: Page HTML with multiple hyperlinks
func TestFormatPageHTMLWithMultipleHyperlinks(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Two different hyperlinks
	term.feed("\x1b]8;;https://first.com\x1b\\first\x1b]8;;\x1b\\ ")
	term.feed("\x1b]8;;https://second.com\x1b\\second\x1b]8;;\x1b\\")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">"+"<a href=\"https://first.com\">first</a>"+" "+"<a href=\"https://second.com\">second</a>"+"</div>")
}

// zig-pending: terminal/formatter.zig: Page HTML with hyperlink escaping
func TestFormatPageHTMLWithHyperlinkEscaping(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// URL with special characters that need escaping
	term.feed("\x1b]8;;https://example.com?a=1&b=2\x1b\\link\x1b]8;;\x1b\\")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">"+"<a href=\"https://example.com?a=1&amp;b=2\">link</a>"+"</div>")
}

// zig-pending: terminal/formatter.zig: Page HTML with styled hyperlink
func TestFormatPageHTMLWithStyledHyperlink(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Bold hyperlink
	term.feed("\x1b]8;;https://example.com\x1b\\\x1b[1mbold link\x1b[0m\x1b]8;;\x1b\\")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">"+"<div style=\"display: inline;font-weight: bold;\">"+"<a href=\"https://example.com\">bold link</div></a>"+"</div>")
}

// zig-pending: terminal/formatter.zig: Page HTML hyperlink closes style before anchor
func TestFormatPageHTMLHyperlinkClosesStyleBeforeAnchor(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Styled hyperlink followed by plain text
	term.feed("\x1b]8;;https://example.com\x1b\\\x1b[1mbold\x1b[0m plain")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	out, _ := runPage(f)
	output := out
	expectEq(t, output, "<div style=\"font-family: monospace; white-space: pre;\">"+"<div style=\"display: inline;font-weight: bold;\">"+"<a href=\"https://example.com\">bold</div> plain</a>"+"</div>")
}

// zig-pending: terminal/formatter.zig: Page HTML hyperlink point map maps closing to previous cell
func TestFormatPageHTMLHyperlinkPointMapMapsClosingToPreviousCell(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\ normal")
	pages := term.Pages
	pg := pages.Last().Page()
	f := formatter.NewPage(pg, formatter.Options{Format: formatter.HTML, Trim: true})
	var pointMap []point.Coordinate
	f.Points = &pointMap
	out, _ := runPage(f)
	output := out
	expectedOutput := "<div style=\"font-family: monospace; white-space: pre;\">" + "<a href=\"https://example.com\">link</a> normal" + "</div>"
	expectEq(t, output, expectedOutput)
	expectEq(t, len(pointMap), len(expectedOutput))

	// The </a> closing tag bytes should all map to the last cell of the link
	closingIdx := strings.Index(expectedOutput, "</a>")
	expectedCoord := pointMap[closingIdx-1]
	for i := closingIdx; i < closingIdx+len("</a>"); i++ {
		expectEq(t, pointMap[i], expectedCoord)
	}
}
