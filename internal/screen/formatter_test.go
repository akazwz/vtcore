// Ported from Ghostty src/terminal/formatter.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/formatter"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// zig-pending: terminal/formatter.zig: PageList plain single line
func TestFormatPageListPlainSingleLine(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello, world")
	var pinMap formatter.PinMap
	f := formatter.NewList(term.Pages, formatter.Default(formatter.Plain))
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "hello, world")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))
	node := term.Pages.First()
	for i := range len(output) {
		expectEq(t, must(pinMap.At(i)), pagelist.Pin{Node: node, X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: PageList plain spanning two pages
func TestFormatPageListPlainSpanningTwoPages(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows

	// Fill the first page almost completely
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("page one")

	// Verify we're still on one page
	expect(t, pages.First() == pages.Last())

	// Add one more newline to push content to a second page
	term.feed("\r\n")
	expect(t, pages.First() != pages.Last())

	// Write content on the second page
	term.feed("page two")

	// Format the entire PageList
	var pinMap formatter.PinMap
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	fullOutput := out
	output := strings.TrimLeft(fullOutput, "\n")
	expectEq(t, output, "page one\npage two")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(fullOutput))
	firstNode := pages.First()
	lastNode := pages.Last()
	trimmedCount := len(fullOutput) - len(output)

	// First part (trimmed blank lines) maps to first node
	for i := range trimmedCount {
		expectEq(t, must(pinMap.At(i)).Node, firstNode)
	}

	// "page one" (8 chars) maps to first node
	for i := range 8 {
		idx := trimmedCount + i
		expectEq(t, must(pinMap.At(idx)).Node, firstNode)
		expectEq(t, must(pinMap.At(idx)).X, i)
	}

	// \n - maps to last node as it represents the transition to new page
	expectEq(t, must(pinMap.At(trimmedCount+8)).Node, lastNode)

	// "page two" (8 chars) maps to last node
	for i := range 8 {
		idx := trimmedCount + 9 + i
		expectEq(t, must(pinMap.At(idx)).Node, lastNode)
		expectEq(t, must(pinMap.At(idx)).X, i)
	}
}

// zig-pending: terminal/formatter.zig: PageList soft-wrapped line spanning two pages without unwrap
func TestFormatPageListSoftWrappedLineSpanningTwoPagesWithoutUnwrap(t *testing.T) {
	term := newTerm(t, 10, 3, 10000)
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows

	// Fill the first page with soft-wrapped content
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("hello world test")

	// Verify we're on two pages due to wrapping
	expect(t, pages.First() != pages.Last())

	// Format without unwrap - should show line breaks
	var pinMap formatter.PinMap
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	fullOutput := out
	output := strings.TrimLeft(fullOutput, "\n")
	expectEq(t, output, "hello worl\nd test")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(fullOutput))
	firstNode := pages.First()
	lastNode := pages.Last()
	trimmedCount := len(fullOutput) - len(output)

	// First part (trimmed blank lines) maps to first node
	for i := range trimmedCount {
		expectEq(t, must(pinMap.At(i)).Node, firstNode)
	}

	// First line maps to first node
	for i := range 10 {
		idx := trimmedCount + i
		expectEq(t, must(pinMap.At(idx)).Node, firstNode)
	}

	// \n - maps to last node as it represents the transition to new page
	expectEq(t, must(pinMap.At(trimmedCount+10)).Node, lastNode)

	// "d test" (6 chars) maps to last node
	for i := range 6 {
		idx := trimmedCount + 11 + i
		expectEq(t, must(pinMap.At(idx)).Node, lastNode)
	}
}

// zig-pending: terminal/formatter.zig: PageList soft-wrapped line spanning two pages with unwrap
func TestFormatPageListSoftWrappedLineSpanningTwoPagesWithUnwrap(t *testing.T) {
	term := newTerm(t, 10, 3, 10000)
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows

	// Fill the first page with soft-wrapped content
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("hello world test")

	// Verify we're on two pages due to wrapping
	expect(t, pages.First() != pages.Last())

	// Format with unwrap - should join the wrapped lines
	var pinMap formatter.PinMap
	f := formatter.NewList(pages, formatter.Options{Format: formatter.Plain, Unwrap: true, Trim: true})
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	fullOutput := out
	output := strings.TrimLeft(fullOutput, "\r\n")
	expectEq(t, output, "hello world test")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(fullOutput))
	firstNode := pages.First()
	lastNode := pages.Last()
	trimmedCount := len(fullOutput) - len(output)

	// First part (trimmed blank lines) maps to first node
	for i := range trimmedCount {
		expectEq(t, must(pinMap.At(i)).Node, firstNode)
	}

	// First line from first page
	for i := range 10 {
		idx := trimmedCount + i
		expectEq(t, must(pinMap.At(idx)).Node, firstNode)
	}

	// "d test" (6 chars) from last page
	for i := range 6 {
		idx := trimmedCount + 10 + i
		expectEq(t, must(pinMap.At(idx)).Node, lastNode)
	}
}

// zig-pending: terminal/formatter.zig: PageList selection ending on spacer head
func TestFormatPageListSelectionEndingOnSpacerHead(t *testing.T) {
	for _, acrossPages := range []bool{false, true} {
		term := newTerm(t, 3, 3, 10000)
		firstNode := term.Pages.First()
		y := 0
		if acrossPages {
			y = int(firstNode.Capacity().Rows) - 1
		}
		for range y {
			term.feed("\r\n")
		}
		term.feed("1A⚡Z")

		start := pagelist.Pin{Node: firstNode, X: 0, Y: y}
		end := pagelist.Pin{Node: firstNode, X: 2, Y: y}
		glyph := must(end.Down(1))
		glyph.X = 0
		expectEq(t, glyph.Node != firstNode, acrossPages)

		var pinMap formatter.PinMap
		f := formatter.NewList(term.Pages, formatter.Options{Format: formatter.Plain, Unwrap: true, Trim: true})
		f.BottomRight = end
		f.PinMap = &pinMap
		for _, onlyGlyph := range []bool{true, false} {
			pinMap.Clear()
			f.TopLeft = start
			want := "1A⚡"
			if onlyGlyph {
				f.TopLeft = end
				want = "⚡"
			}
			output := string(f.Append(nil))
			expectEq(t, output, want)
			expectEq(t, pinMap.Len(), len(output))
			for i := len(output) - len("⚡"); i < len(output); i++ {
				expectEq(t, must(pinMap.At(i)), glyph)
			}
		}

		// Neither wrapped output nor rectangle selections extend the end.
		for _, c := range []struct{ unwrap, rectangle bool }{{false, false}, {true, true}} {
			f.Options.Unwrap = c.unwrap
			f.Rectangle = c.rectangle
			expectEq(t, string(f.Append(nil)), "1A")
		}
	}
}

// zig-pending: terminal/formatter.zig: PageList VT spanning two pages
func TestFormatPageListVTSpanningTwoPages(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows

	// Fill the first page almost completely
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("\x1b[1mpage one")

	// Verify we're still on one page
	expect(t, pages.First() == pages.Last())

	// Add one more newline to push content to a second page
	term.feed("\r\n")
	expect(t, pages.First() != pages.Last())

	// New content is still styled
	term.feed("page two")

	// Format the entire PageList with VT
	var pinMap formatter.PinMap
	f := formatter.NewList(pages, formatter.Default(formatter.VT))
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	fullOutput := out
	output := strings.TrimLeft(fullOutput, "\r\n")
	expectEq(t, output, "\x1b[0m\x1b[1mpage one\x1b[0m\r\n\x1b[0m\x1b[1mpage two\x1b[0m")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(fullOutput))
	firstNode := pages.First()
	lastNode := pages.Last()

	// Just verify we have entries for both pages in the pin map
	firstCount := 0
	lastCount := 0
	for byteI := range pinMap.Len() {
		pin := must(pinMap.At(byteI))
		if pin.Node == firstNode {
			firstCount += 1
		}
		if pin.Node == lastNode {
			lastCount += 1
		}
	}
	expect(t, firstCount > 0)
	expect(t, lastCount > 0)
}

// zig-pending: terminal/formatter.zig: PageList plain with x offset on single page
func TestFormatPageListPlainWithXOffsetOnSinglePage(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello world\r\ntest case\r\nfoo bar")
	pages := term.Pages
	node := pages.First()
	var pinMap formatter.PinMap
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = pagelist.Pin{Node: node, Y: 0, X: 6}
	f.BottomRight = pagelist.Pin{Node: node, Y: 2, X: 2}
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "world\ntest case\nfoo")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))
	for byteI := range pinMap.Len() {
		pin := must(pinMap.At(byteI))
		expectEq(t, pin.Node, node)
	}

	// "world" starts at x=6, y=0
	for i := range 5 {
		expectEq(t, must(pinMap.At(i)).X, 6+i)
		expectEq(t, must(pinMap.At(i)).Y, 0)
	}
}

// zig-pending: terminal/formatter.zig: PageList plain with x offset spanning two pages
func TestFormatPageListPlainWithXOffsetSpanningTwoPages(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows

	// Fill first page almost completely
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("hello world")

	// Verify we're still on one page
	expect(t, pages.First() == pages.Last())

	// Push to second page
	term.feed("\r\n")
	expect(t, pages.First() != pages.Last())
	term.feed("foo bar test")
	firstNode := pages.First()
	lastNode := pages.Last()
	var pinMap formatter.PinMap
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = pagelist.Pin{Node: firstNode, Y: firstNode.Rows() - 1, X: 6}
	f.BottomRight = pagelist.Pin{Node: lastNode, Y: 1, X: 2}
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	fullOutput := out
	output := strings.TrimLeft(fullOutput, "\n")
	expectEq(t, output, "world\nfoo")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(fullOutput))
	trimmedCount := len(fullOutput) - len(output)

	// "world" (5 chars) from first page
	for i := range 5 {
		idx := trimmedCount + i
		expectEq(t, must(pinMap.At(idx)).Node, firstNode)
		expectEq(t, must(pinMap.At(idx)).X, 6+i)
	}

	// \n - maps to last node as it represents the transition to new page
	expectEq(t, must(pinMap.At(trimmedCount+5)).Node, lastNode)

	// "foo" (3 chars) from last page
	for i := range 3 {
		idx := trimmedCount + 6 + i
		expectEq(t, must(pinMap.At(idx)).Node, lastNode)
		expectEq(t, must(pinMap.At(idx)).X, i)
	}
}

// zig-pending: terminal/formatter.zig: PageList plain with start_x only
func TestFormatPageListPlainWithStartXOnly(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello world")
	pages := term.Pages
	node := pages.First()
	var pinMap formatter.PinMap
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = pagelist.Pin{Node: node, Y: 0, X: 6}
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "world")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))
	for i := range 5 {
		expectEq(t, must(pinMap.At(i)).Node, node)
		expectEq(t, must(pinMap.At(i)).X, 6+i)
		expectEq(t, must(pinMap.At(i)).Y, 0)
	}
}

// zig-pending: terminal/formatter.zig: PageList plain with end_x only
func TestFormatPageListPlainWithEndXOnly(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello world\r\ntest")
	pages := term.Pages
	node := pages.First()
	var pinMap formatter.PinMap
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.BottomRight = pagelist.Pin{Node: node, Y: 1, X: 2}
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "hello world\ntes")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))

	// "hello world" (11 chars) on y=0
	for i := range 11 {
		expectEq(t, must(pinMap.At(i)).Node, node)
		expectEq(t, must(pinMap.At(i)).X, i)
		expectEq(t, must(pinMap.At(i)).Y, 0)
	}

	// \n
	expectEq(t, must(pinMap.At(11)).Node, node)

	// "tes" (3 chars) on y=1
	for i := range 3 {
		expectEq(t, must(pinMap.At(12+i)).Node, node)
		expectEq(t, must(pinMap.At(12+i)).X, i)
		expectEq(t, must(pinMap.At(12+i)).Y, 1)
	}
}

// zig-pending: terminal/formatter.zig: PageList VT without trim keeps trailing blank rows
func TestFormatPageListVTWithoutTrimKeepsTrailingBlankRows(t *testing.T) {
	term := newTerm(t, 10, 6, 10000)
	term.feed("one\r\ntwo")
	pages := term.Pages
	var pinMap formatter.PinMap
	f := formatter.NewList(pages, formatter.Default(formatter.VT))
	f.Options.Trim = false
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out

	// Six rows, two with text, so five newlines.
	expectEq(t, output, "one\r\ntwo\r\n\r\n\r\n\r\n")

	// Each newline maps to the row it ends: the first to the end of
	// the text, the others to the start of a blank row.
	expectEq(t, pinMap.Len(), len(output))
	trailing := len("one\r\ntwo")
	for i := range 4 {
		pin := must(pinMap.At(trailing + i*2))
		expectEq(t, must(pinMap.At(trailing+i*2+1)), pin)
		expectEq(t, pin.X, 2*max(1-i, 0))
		expectEq(t, pin.Y, 1+i)
	}

	// Trimmed output and other formats still drop them.
	trimming := formatter.NewList(pages, formatter.Default(formatter.VT))
	expectEq(t, string(trimming.Append(nil)), "one\r\ntwo")
	plainFormatter := formatter.NewList(pages, formatter.Options{Format: formatter.Plain})
	expectEq(t, string(plainFormatter.Append(nil)), "one\ntwo")
}

// zig-pending: terminal/formatter.zig: PageList VT without trim keeps a blank screen
func TestFormatPageListVTWithoutTrimKeepsABlankScreen(t *testing.T) {
	term := newTerm(t, 10, 4, 10000)
	f := formatter.NewList(term.Pages, formatter.Default(formatter.VT))
	f.Options.Trim = false
	out := string(f.Append(nil))
	expectEq(t, out, "\r\n\r\n\r\n")
}

// zig-pending: terminal/formatter.zig: PageList VT without trim keeps trailing blank rows across pages
func TestFormatPageListVTWithoutTrimKeepsTrailingBlankRowsAcrossPages(t *testing.T) {
	term := newTerm(t, 10, 3, 10000)

	// Text on the last row of the first page, then two blank rows on
	// the next one.
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("x\r\n\r\n")
	expect(t, pages.First() != pages.Last())
	var pinMap formatter.PinMap
	f := formatter.NewList(pages, formatter.Default(formatter.VT))
	f.Options.Trim = false
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out
	expect(t, strings.HasSuffix(output, "x\r\n\r\n"))
	expectEq(t, pinMap.Len(), len(output))

	// The first newline ends the row with text on the first page, the
	// second the first blank row on the next page.
	first := must(pinMap.At(len(output) - 4))
	expectEq(t, first.Node, pages.First())
	expectEq(t, first.Y, firstPageRows-1)
	second := must(pinMap.At(len(output) - 2))
	expectEq(t, second.Node, pages.Last())
	expectEq(t, second.X, 0)
}

// zig-pending: terminal/formatter.zig: PageList plain rectangle basic
func TestFormatPageListPlainRectangleBasic(t *testing.T) {
	term := newTerm(t, 30, 5, 10000)
	term.feed("Lorem ipsum dolor\r\n")
	term.feed("sit amet, consectetur\r\n")
	term.feed("adipiscing elit, sed do\r\n")
	term.feed("eiusmod tempor incididunt\r\n")
	term.feed("ut labore et dolore")
	pages := term.Pages
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = must(pages.Pin(point.Screen.At(2, 1)))
	f.BottomRight = must(pages.Pin(point.Screen.At(6, 3)))
	f.Rectangle = true
	out := string(f.Append(nil))
	output := out
	expected := "t ame\n" +
		"ipisc\n" +
		"usmod"
	expectEq(t, output, expected)
}

// zig-pending: terminal/formatter.zig: PageList plain rectangle with EOL
func TestFormatPageListPlainRectangleWithEOL(t *testing.T) {
	term := newTerm(t, 30, 5, 10000)
	term.feed("Lorem ipsum dolor\r\n")
	term.feed("sit amet, consectetur\r\n")
	term.feed("adipiscing elit, sed do\r\n")
	term.feed("eiusmod tempor incididunt\r\n")
	term.feed("ut labore et dolore")
	pages := term.Pages
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = must(pages.Pin(point.Screen.At(12, 0)))
	f.BottomRight = must(pages.Pin(point.Screen.At(26, 4)))
	f.Rectangle = true
	out := string(f.Append(nil))
	output := out
	expected := "dolor\n" +
		"nsectetur\n" +
		"lit, sed do\n" +
		"or incididunt\n" +
		" dolore"
	expectEq(t, output, expected)
}

// zig-pending: terminal/formatter.zig: PageList plain rectangle more complex with breaks
func TestFormatPageListPlainRectangleMoreComplexWithBreaks(t *testing.T) {
	term := newTerm(t, 30, 8, 10000)
	term.feed("Lorem ipsum dolor\r\n")
	term.feed("sit amet, consectetur\r\n")
	term.feed("adipiscing elit, sed do\r\n")
	term.feed("eiusmod tempor incididunt\r\n")
	term.feed("ut labore et dolore\r\n")
	term.feed("\r\n")
	term.feed("magna aliqua. Ut enim\r\n")
	term.feed("ad minim veniam, quis")
	pages := term.Pages
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = must(pages.Pin(point.Screen.At(11, 2)))
	f.BottomRight = must(pages.Pin(point.Screen.At(26, 7)))
	f.Rectangle = true
	out := string(f.Append(nil))
	output := out
	expected := "elit, sed do\n" +
		"por incididunt\n" +
		"t dolore\n" +
		"\n" +
		"a. Ut enim\n" +
		"niam, quis"
	expectEq(t, output, expected)
}

// zig-pending: terminal/formatter.zig: Screen plain single line
func TestFormatScreenPlainSingleLine(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello, world")
	var pinMap formatter.PinMap
	f := NewFormatter(term, formatter.Default(formatter.Plain))
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "hello, world")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))
	node := term.Pages.First()
	for i := range len(output) {
		expectEq(t, must(pinMap.At(i)), pagelist.Pin{Node: node, X: i, Y: 0})
	}
}

// zig-pending: terminal/formatter.zig: Screen plain multiline
func TestFormatScreenPlainMultiline(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("hello\r\nworld")
	var pinMap formatter.PinMap
	f := NewFormatter(term, formatter.Default(formatter.Plain))
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "hello\nworld")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))
	node := term.Pages.First()

	// "hello" (5 chars)
	for i := range 5 {
		expectEq(t, must(pinMap.At(i)).Node, node)
		expectEq(t, must(pinMap.At(i)).X, i)
		expectEq(t, must(pinMap.At(i)).Y, 0)
	}

	// "\n" maps to end of first line
	expectEq(t, must(pinMap.At(5)).Node, node)

	// "world" (5 chars)
	for i := range 5 {
		idx := 6 + i
		expectEq(t, must(pinMap.At(idx)).Node, node)
		expectEq(t, must(pinMap.At(idx)).X, i)
		expectEq(t, must(pinMap.At(idx)).Y, 1)
	}
}

// zig-pending: terminal/formatter.zig: Screen plain with selection
func TestFormatScreenPlainWithSelection(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)
	term.feed("line1\r\nline2\r\nline3")
	var pinMap formatter.PinMap
	f := NewFormatter(term, formatter.Default(formatter.Plain))
	f.Selection = ptr(NewSelection(must(term.Pages.Pin(point.Active.At(0, 1))), must(term.Pages.Pin(point.Active.At(4, 1))), false))
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "line2")

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))
	node := term.Pages.First()

	// "line2" (5 chars) from row 1
	for i := range 5 {
		expectEq(t, must(pinMap.At(i)).Node, node)
		expectEq(t, must(pinMap.At(i)).X, i)
		expectEq(t, must(pinMap.At(i)).Y, 1)
	}
}

// zig-pending: terminal/formatter.zig: Screen vt with cursor position
func TestFormatScreenVtWithCursorPosition(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Position cursor at a specific location
	term.feed("hello\r\nworld")
	var pinMap formatter.PinMap
	f := NewFormatter(term, formatter.Default(formatter.VT))
	f.Extra.Cursor = true
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newTerm(t, 80, 24, 10000)
	t2.feed(output)

	// Verify cursor positions match
	expectEq(t, t2.Cursor.X, term.Cursor.X)
	expectEq(t, t2.Cursor.Y, term.Cursor.Y)

	// Verify pin map - the extras should be mapped to the last pin
	expectEq(t, pinMap.Len(), len(output))
	node := term.Pages.First()
	contentLen := len("hello\r\nworld")

	// Content bytes map to their positions
	for i := range contentLen {
		expectEq(t, must(pinMap.At(i)).Node, node)
	}

	// Extra bytes (cursor position) map to last content pin
	for i := contentLen; i < len(output); i++ {
		expectEq(t, must(pinMap.At(i)).Node, node)
	}
}

// zig-pending: terminal/formatter.zig: Screen vt with style
func TestFormatScreenVtWithStyle(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Set some style attributes
	term.feed("\x1b[1;31mhello")
	var pinMap formatter.PinMap
	f := NewFormatter(term, formatter.Default(formatter.VT))
	f.Extra.Style = true
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newTerm(t, 80, 24, 10000)
	t2.feed(output)

	// Verify styles match
	expectEq(t, t2.Cursor.Style, term.Cursor.Style)

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))
	node := term.Pages.First()
	for i := range len(output) {
		expectEq(t, must(pinMap.At(i)).Node, node)
	}
}

// zig-pending: terminal/formatter.zig: Screen vt with hyperlink
func TestFormatScreenVtWithHyperlink(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Set a hyperlink
	term.feed("\x1b]8;;http://example.com\x1b\\hello")
	var pinMap formatter.PinMap
	f := NewFormatter(term, formatter.Default(formatter.VT))
	f.Extra.Hyperlink = true
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newTerm(t, 80, 24, 10000)
	t2.feed(output)

	// Verify hyperlinks match
	hasLink1 := term.Cursor.Hyperlink != nil
	hasLink2 := t2.Cursor.Hyperlink != nil
	expectEq(t, hasLink2, hasLink1)
	if hasLink1 {
		link1 := term.Cursor.Hyperlink
		link2 := t2.Cursor.Hyperlink
		expectEq(t, link2.URI, link1.URI)
	}

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))
	node := term.Pages.First()
	for i := range len(output) {
		expectEq(t, must(pinMap.At(i)).Node, node)
	}
}

// zig-pending: terminal/formatter.zig: Screen vt with protection
func TestFormatScreenVtWithProtection(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Enable protection mode
	term.feed("\x1b[1\"qhello")
	var pinMap formatter.PinMap
	f := NewFormatter(term, formatter.Default(formatter.VT))
	f.Extra.Protection = true
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newTerm(t, 80, 24, 10000)
	t2.feed(output)

	// Verify protection state matches
	expectEq(t, t2.Cursor.Protected, term.Cursor.Protected)

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))
	node := term.Pages.First()
	for i := range len(output) {
		expectEq(t, must(pinMap.At(i)).Node, node)
	}
}

// zig-pending: terminal/formatter.zig: Screen vt with kitty keyboard
func TestFormatScreenVtWithKittyKeyboard(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Set kitty keyboard flags (disambiguate + report_events = 3)
	term.feed("\x1b[=3;1uhello")
	var pinMap formatter.PinMap
	f := NewFormatter(term, formatter.Default(formatter.VT))
	f.Extra.KittyKeyboard = true
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newTerm(t, 80, 24, 10000)
	t2.feed(output)

	// Verify kitty keyboard state matches
	flags1 := term.KittyKeyboard.Current()
	flags2 := t2.KittyKeyboard.Current()
	expectEq(t, flags2, flags1)

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))
	node := term.Pages.First()
	for i := range len(output) {
		expectEq(t, must(pinMap.At(i)).Node, node)
	}
}

// zig-pending: terminal/formatter.zig: Screen vt with charsets
func TestFormatScreenVtWithCharsets(t *testing.T) {
	term := newTerm(t, 80, 24, 10000)

	// Set G0 to DEC special and shift to G1
	term.feed("\x1b(0\x0ehello")
	var pinMap formatter.PinMap
	f := NewFormatter(term, formatter.Default(formatter.VT))
	f.Extra.Charsets = true
	f.PinMap = &pinMap
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newTerm(t, 80, 24, 10000)
	t2.feed(output)

	// Verify charset state matches
	expectEq(t, t2.Charset.GL, term.Charset.GL)
	expectEq(t, t2.Charset.GR, term.Charset.GR)
	expectEq(t, t2.Charset.Charsets[0], term.Charset.Charsets[0])

	// Verify pin map
	expectEq(t, pinMap.Len(), len(output))
	node := term.Pages.First()
	for i := range len(output) {
		expectEq(t, must(pinMap.At(i)).Node, node)
	}
}
