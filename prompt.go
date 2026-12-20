// Ported from Ghostty src/Surface.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package vtcore

import (
	"strconv"

	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

// PromptClick returns what a click at a shell's prompt sends to the shell to
// move its cursor there, or nil. The shell says how it takes clicks with the
// prompt it marks (OSC 133): as a mouse event (click_events, as fish does), or
// as the cursor keys that move to the cell clicked (cl=, as zsh and bash with
// Ghostty's integration do). x and y are the cell in the viewport where the left
// button was released, of a click that the caller found to be a plain click:
// no mouse report sent it, it did not drag, and there is no selection. There
// is nothing unless the cursor is at a prompt and the click is not above that
// prompt; a click after the input is still sent as an event, since the shell
// judges it. It is Ghostty's application's click to move the cursor.
func (t *Terminal) PromptClick(x, y int) []byte {
	s := t.terminal.Screen()
	click := s.SemanticPrompt.Click
	if click.Kind == screen.ClickNone || !t.terminal.CursorIsAtPrompt() {
		return nil
	}
	if y < 0 || y >= t.terminal.Rows {
		return nil
	}
	clicked, ok := s.Pages.Pin(point.Viewport.At(x, y))
	if !ok {
		return nil
	}

	// The cursor's prompt. There is one, because the cursor is at a prompt.
	it := s.Cursor.Pin.PromptIterator(pagelist.LeftUp, pagelist.Pin{})
	prompt, ok := it.Next()
	if !ok || clicked.Before(prompt) {
		return nil
	}

	if click.Kind == screen.ClickEvents {
		// A press of the left button, as Kitty sends.
		row := y + 1
		if click.Events == osc.ClickRelative {
			row = promptClickRelativeRow(s.Pages, prompt, clicked)
		}
		b := strconv.AppendInt([]byte("\x1b[<0;"), int64(x+1), 10)
		b = append(b, ';')
		b = strconv.AppendInt(b, int64(row), 10)
		return append(b, 'M')
	}

	left, right := "\x1b[D", "\x1b[C"
	if t.terminal.Modes.Get(mode.CursorKeys) {
		left, right = "\x1bOD", "\x1bOC"
	}
	move := s.PromptClickMove(clicked)
	if move.Left == 0 && move.Right == 0 {
		return nil
	}
	b := make([]byte, 0, len(left)*(move.Left+move.Right))
	for range move.Left {
		b = append(b, left...)
	}
	for range move.Right {
		b = append(b, right...)
	}
	return b
}

// promptClickRelativeRow returns the row of a click at or below a prompt, 1 for
// the prompt's first row.
func promptClickRelativeRow(pages *pagelist.List, prompt, click pagelist.Pin) int {
	p, _ := pages.PointFromPin(point.Screen, prompt)
	c, _ := pages.PointFromPin(point.Screen, click)
	return c.Y - p.Y + 1
}
