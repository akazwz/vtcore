// Ported from Ghostty src/terminal/Screen.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"slices"

	"github.com/akazwz/vtcore/internal/formatter"
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// SelectionString returns the text of a selection. Soft-wrapped rows are joined.
// With trim, spaces at the end of lines are removed. If pins is not nil, it gets
// the pin of every byte.
func (s *Screen) SelectionString(sel Selection, trim bool, pins *formatter.PinMap) string {
	f := NewFormatter(s, formatter.Options{Unwrap: true, Trim: trim})
	f.Selection = &sel
	f.PinMap = pins
	return string(f.Append(nil))
}

// SelectLine are the options of [Screen.SelectLine].
type SelectLine struct {
	Pin pagelist.Pin

	// Whitespace are the codepoints that are removed from both ends. nil
	// removes nothing. See [DefaultLineWhitespace].
	Whitespace []uint32

	// SemanticBoundary ends the line where the semantic content changes.
	SemanticBoundary bool
}

// SelectLine returns the line of a pin, over soft-wrapped rows. ok is false if
// it has nothing but whitespace.
func (s *Screen) SelectLine(o SelectLine) (_ Selection, ok bool) {
	// Otherwise output that is wrapped onto the prompt would include it.
	var content page.SemanticContent
	if o.SemanticBoundary {
		content = o.Pin.ReadCell().SemanticContent()
	}

	startPin := lineStart(o, content)
	endPin, ok := lineEnd(o, content)
	if !ok {
		return Selection{}, false
	}
	if o.Whitespace == nil {
		return NewSelection(startPin, endPin, false), true
	}

	isText := func(c page.Cell) bool {
		return c.HasText() && !slices.Contains(o.Whitespace, c.Codepoint())
	}
	start, ok := findCell(startPin.CellIterator(pagelist.RightDown, endPin), func(p pagelist.Pin) (found, stop bool) {
		// The iterator only limits the row.
		return isText(p.ReadCell()), endPin.Before(p)
	})
	if !ok {
		return Selection{}, false
	}
	end, ok := findCell(endPin.CellIterator(pagelist.LeftUp, startPin), func(p pagelist.Pin) (found, stop bool) {
		return isText(p.ReadCell()), false
	})
	if !ok {
		return Selection{}, false
	}
	return NewSelection(start, end, false), true
}

// findCell returns the first cell that is found, before the search is stopped.
func findCell(it pagelist.CellIterator, f func(pagelist.Pin) (found, stop bool)) (_ pagelist.Pin, ok bool) {
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		found, stop := f(p)
		if stop {
			break
		}
		if found {
			return p, true
		}
	}
	return pagelist.Pin{}, false
}

// lineStart returns the first cell of a line.
func lineStart(o SelectLine, content page.SemanticContent) pagelist.Pin {
	it := o.Pin.RowIterator(pagelist.LeftUp, pagelist.Pin{})
	prev, _ := it.Next()

	if o.SemanticBoundary {
		cells := prev.ReadCells()
		for x := o.Pin.X; x >= 0; x-- {
			if cells[x].SemanticContent() != content {
				prev.X = x + 1
				return prev
			}
		}
	}

	for p, ok := it.Next(); ok; p, ok = it.Next() {
		if !p.ReadRow().Wrap() {
			break
		}
		if !o.SemanticBoundary {
			prev = p
			continue
		}
		cells := p.ReadCells()
		for x := len(cells) - 1; x >= 0; x-- {
			if cells[x].SemanticContent() != content {
				return prev
			}
			prev = withX(p, x)
		}
	}
	return withX(prev, 0)
}

// lineEnd returns the last cell of a line. ok is false if the last row of the
// screen is wrapped.
func lineEnd(o SelectLine, content page.SemanticContent) (_ pagelist.Pin, ok bool) {
	it := o.Pin.RowIterator(pagelist.RightDown, pagelist.Pin{})
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		if o.SemanticBoundary {
			cells := p.ReadCells()

			// The start of the line is known, so the row of the pin only has to
			// be searched from there.
			from := 0
			if p.Node == o.Pin.Node && p.Y == o.Pin.Y {
				from = o.Pin.X
			}
			if from == 0 && cells[0].SemanticContent() != content {
				return lastX(must(p.Up(1))), true
			}
			for x := from; x < len(cells); x++ {
				if cells[x].SemanticContent() != content {
					return withX(p, x-1), true
				}
			}
		}
		if !p.ReadRow().Wrap() {
			return lastX(p), true
		}
	}
	return pagelist.Pin{}, false
}

// SelectAll returns everything without the whitespace around it. ok is false if
// there is nothing.
func (s *Screen) SelectAll() (_ Selection, ok bool) {
	isText := func(p pagelist.Pin) (found, stop bool) {
		c := p.ReadCell()
		return c.HasText() && !slices.Contains(DefaultLineWhitespace, c.Codepoint()), false
	}
	top := point.Screen.At(0, 0)
	start, ok := findCell(s.Pages.CellIterator(pagelist.RightDown, top, nil), isText)
	if !ok {
		return Selection{}, false
	}
	end, ok := findCell(s.Pages.CellIterator(pagelist.LeftUp, top, nil), isText)
	if !ok {
		return Selection{}, false
	}
	return NewSelection(start, end, false), true
}

// SelectWordBetween returns the first word from start to end, inclusive. start
// can be after end. ok is false if there is none.
func (s *Screen) SelectWordBetween(start, end pagelist.Pin, boundaries []uint32) (_ Selection, ok bool) {
	d := pagelist.LeftUp
	if start.Before(end) {
		d = pagelist.RightDown
	}
	it := start.CellIterator(d, end)
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		// The iterator only limits the row.
		if d == pagelist.RightDown && end.Before(p) || d == pagelist.LeftUp && p.Before(end) {
			break
		}
		if sel, ok := s.SelectWord(p, boundaries); ok {
			return sel, true
		}
	}
	return Selection{}, false
}

// SelectWord returns the word of a pin, over soft-wrapped rows: the cells around
// it that are all boundaries or all not. ok is false if the cell has no text.
func (s *Screen) SelectWord(pin pagelist.Pin, boundaries []uint32) (_ Selection, ok bool) {
	cp, ok := wordCodepoint(pin)
	if !ok {
		return Selection{}, false
	}
	boundary := slices.Contains(boundaries, cp)
	in := func(p pagelist.Pin) bool {
		cp, ok := wordCodepoint(p)
		return ok && slices.Contains(boundaries, cp) == boundary
	}

	end := pin
	it := pin.CellIterator(pagelist.RightDown, pagelist.Pin{})
	it.Next()
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		if end.X == end.Node.Cols()-1 && !end.ReadRow().Wrap() || !in(p) {
			break
		}
		end = p
	}

	start := pin
	it = pin.CellIterator(pagelist.LeftUp, pagelist.Pin{})
	it.Next()
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		if p.X == p.Node.Cols()-1 && !p.ReadRow().Wrap() || !in(p) {
			break
		}
		start = p
	}
	return NewSelection(start, end, false), true
}

// wordCodepoint returns the codepoint of a cell. For spacers it is the one of
// the wide character.
func wordCodepoint(p pagelist.Pin) (_ uint32, ok bool) {
	c := p.ReadCell()
	switch c.Wide() {
	case page.SpacerTail:
		c = p.Left(1).ReadCell()
	case page.SpacerHead:
		next, ok := p.Down(1)
		if !ok {
			return 0, false
		}
		c = next.ReadCells()[0]
		if c.Wide() != page.WideChar {
			return 0, false
		}
	}
	return c.Codepoint(), c.HasText()
}

// SelectOutput returns the output of the command of a pin, by the marks of the
// shell. ok is false if the pin is in a prompt or input.
func (s *Screen) SelectOutput(pin pagelist.Pin) (_ Selection, ok bool) {
	if pin.ReadCell().SemanticContent() != page.SemanticOutput {
		return Selection{}, false
	}

	var h pagelist.Highlight
	it := pin.PromptIterator(pagelist.LeftUp, pagelist.Pin{})
	if prompt, ok := it.Next(); ok {
		if h, ok = s.Pages.SemanticHighlight(prompt, page.SemanticOutput); !ok {
			return Selection{}, false
		}
	} else {
		// Without a prompt above, it is everything up to the next prompt.
		it = pin.PromptIterator(pagelist.RightDown, pagelist.Pin{})
		next, ok := it.Next()
		if !ok {
			return Selection{}, false
		}
		above, ok := next.Up(1)
		if !ok {
			return Selection{}, false
		}
		h = pagelist.Highlight{Start: s.Pages.TopLeft(point.Screen), End: lastX(above)}
	}

	// Remove cells without text from the end.
	cells := h.End.CellIterator(pagelist.LeftUp, h.Start)
	for p, ok := cells.Next(); ok; p, ok = cells.Next() {
		h.End = p
		if p.ReadCell().HasText() {
			break
		}
	}
	return NewSelection(h.Start, h.End, false), true
}

// LineIterator iterates over lines, which can be several soft-wrapped rows.
type LineIterator struct {
	screen *Screen
	pin    pagelist.Pin // without a node at the end
}

// Lines returns an iterator over the lines from a pin.
func (s *Screen) Lines(start pagelist.Pin) LineIterator { return LineIterator{s, start} }

// Next returns the next line.
func (it *LineIterator) Next() (_ Selection, ok bool) {
	if it.pin.Node == nil {
		return Selection{}, false
	}
	sel, ok := it.screen.SelectLine(SelectLine{Pin: it.pin})
	if !ok {
		it.pin = pagelist.Pin{}
		return Selection{}, false
	}
	it.pin, _ = sel.End().Down(1)
	return sel, true
}

// PromptClickMove is how often the left or right key moves the cursor to a
// click.
type PromptClickMove struct{ Left, Right int }

// PromptClickMove returns how to move the cursor to a click in the input of a
// prompt. Only cells that the shell marks as input are counted. It is nothing
// if the cursor is not in input, or the shell does not support it.
func (s *Screen) PromptClickMove(click pagelist.Pin) PromptClickMove {
	if s.Cursor.SemanticContent != page.SemanticInput &&
		s.Cursor.Cell().SemanticContent() != page.SemanticInput {
		return PromptClickMove{}
	}
	if s.SemanticPrompt.Click.Kind != ClickKeys {
		return PromptClickMove{}
	}
	switch s.SemanticPrompt.Click.Keys {
	case osc.ClickLine, osc.ClickMultiple, osc.ClickConservativeVertical, osc.ClickSmartVertical:
		// All of them move within one line for now.
		return s.promptClickLine(click)
	}
	return PromptClickMove{}
}

// promptClickLine is PromptClickMove within one line, which can be several
// soft-wrapped rows.
func (s *Screen) promptClickLine(click pagelist.Pin) PromptClickMove {
	// The right half of a wide character is that character, and so is the spacer
	// at the end of a row if it wrapped to the next one.
	switch click.Cell().Wide() {
	case page.SpacerTail:
		click.X--
	case page.SpacerHead:
		if next, ok := click.Down(1); ok {
			click = next
			click.X = 0
		}
	}

	cursor := *s.Cursor.Pin
	if cursor.Eql(click) {
		return PromptClickMove{}
	}
	isCursorRow := func(p pagelist.Pin) bool { return p.Node == cursor.Node && p.Y == cursor.Y }
	isClick := func(p pagelist.Pin, x int) bool {
		return p.Node == click.Node && p.Y == click.Y && x == click.X
	}
	isInput := func(c page.Cell) bool { return c.SemanticContent() == page.SemanticInput }
	// counts reports whether an arrow key moves over a cell. A wide character is
	// one move, for its left half.
	counts := func(c page.Cell) bool {
		w := c.Wide()
		return isInput(c) && w != page.SpacerTail && w != page.SpacerHead
	}

	n := 0
	if cursor.Before(click) {
		it := cursor.RowIterator(pagelist.RightDown, click)
		for p, ok := it.Next(); ok; p, ok = it.Next() {
			row, cells := p.ReadRow(), p.ReadCells()
			if !isCursorRow(p) && row.SemanticPrompt() != page.PromptContinuation {
				break
			}

			// In the next rows, the shell moves to the first cell of the
			// input.
			start := 0
			if isCursorRow(p) {
				start = cursor.X + 1
			}
			for x := start; x < len(cells); x++ {
				if !counts(cells[x]) {
					continue
				}
				n++
				if isClick(p, x) {
					return PromptClickMove{Right: n}
				}
			}

			if !row.Wrap() {
				// The click is after the input. Move to the empty cell at its
				// end.
				if isInput(*s.Cursor.Cell()) {
					n++
				}
				break
			}
		}
		return PromptClickMove{Right: n}
	}

	it := cursor.RowIterator(pagelist.LeftUp, click)
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		row, cells := p.ReadRow(), p.ReadCells()
		end := len(cells)
		if isCursorRow(p) {
			end = cursor.X
		}
		for x := end - 1; x >= 0; x-- {
			if !counts(cells[x]) {
				continue
			}
			n++
			if isClick(p, x) {
				return PromptClickMove{Left: n}
			}
		}
		if !row.WrapContinuation() {
			break
		}
	}
	return PromptClickMove{Left: n}
}

// DumpString returns the text of the rows from top to bottom, inclusive. The
// whole rows are included. With unwrap, soft-wrapped rows are joined.
func (s *Screen) DumpString(top, bottom pagelist.Pin, unwrap bool) string {
	sel := NewSelection(top, bottom, false)
	f := NewFormatter(s, formatter.Options{Unwrap: unwrap})
	f.Selection = &sel
	return string(f.Append(nil))
}
