package vtcore

import (
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// The cases of "promptClickRelativeRow" in Surface.zig, which is not part of
// the reconciliation.
func TestPromptClickRelativeRow(t *testing.T) {
	const (
		noHistory = iota
		offset
		crossPage
		promptAboveViewport
	)
	for _, c := range []struct{ layout, clickY, want int }{
		{noHistory, 1, 1},
		{offset, 3, 3},
		{crossPage, 3, 3},
		{promptAboveViewport, 0, 3},
	} {
		pages := pagelist.New(pagelist.Options{Cols: 80, Rows: 5})
		scroll := 0
		switch c.layout {
		case offset, promptAboveViewport:
			scroll = 10
		case crossPage:
			scroll = int(pages.First().Capacity().Rows) - 2
		}
		for range scroll {
			pages.Grow()
		}

		promptY := scroll + 1
		if c.layout == promptAboveViewport {
			promptY = scroll - 2
		}
		prompt, ok := pages.Pin(point.Screen.At(0, promptY))
		eq(t, ok, true)
		click, ok := pages.Pin(point.Viewport.At(7, c.clickY))
		eq(t, ok, true)
		eq(t, prompt.Node != click.Node, c.layout == crossPage)
		_, visible := pages.PointFromPin(point.Viewport, prompt)
		eq(t, !visible, c.layout == promptAboveViewport)
		eq(t, promptClickRelativeRow(pages, prompt, click), c.want)
	}
}

// zsh and bash with Ghostty's integration: the cursor keys move to the cell,
// counting only the input.
func TestPromptClickKeys(t *testing.T) {
	for _, mark := range []string{"\x1b]133;A;cl=line\x07", "\x1b]133;A;redraw=last;cl=line;aid=42\x07"} {
		tm := open(t, 20, 5)
		write(t, tm, mark+"$ \x1b]133;B\x07hello")
		eq(t, tm.PromptClick(2, 0), []byte(strings.Repeat("\x1b[D", 5)))
		// The prompt itself is before the input.
		eq(t, tm.PromptClick(0, 0), []byte(strings.Repeat("\x1b[D", 5)))

		// The shell moved its cursor back.
		write(t, tm, "\x1b[3D")
		eq(t, tm.PromptClick(6, 0), []byte("\x1b[C\x1b[C"))
		eq(t, tm.PromptClick(4, 0), []byte(nil))
		// After the input, to the end of it.
		eq(t, tm.PromptClick(12, 0), []byte("\x1b[C\x1b[C\x1b[C"))

		// With the cursor keys in the application mode (DECCKM).
		write(t, tm, "\x1b[?1h")
		eq(t, tm.PromptClick(2, 0), []byte("\x1bOD\x1bOD"))
		eq(t, tm.PromptClick(5, 0), []byte("\x1bOC"))

		// Outside of the viewport.
		for _, c := range [][2]int{{-1, 0}, {20, 0}, {2, -1}, {2, 5}} {
			eq(t, tm.PromptClick(c[0], c[1]), []byte(nil))
		}

		// Not while a command runs.
		write(t, tm, "\r\n\x1b]133;C\x07output")
		eq(t, tm.PromptClick(2, 0), []byte(nil))
		eq(t, tm.PromptClick(3, 1), []byte(nil))
	}
}

// fish: a press of the left button, at the cell in the viewport or, with
// click_events=2, at the row from the prompt's first. Also after the input,
// but not above the prompt.
func TestPromptClickEvents(t *testing.T) {
	tm := open(t, 20, 5)
	write(t, tm, "out\r\n\x1b]133;A;click_events=1\x07> \x1b]133;B\x07ls")
	eq(t, string(tm.PromptClick(3, 1)), "\x1b[<0;4;2M")
	eq(t, string(tm.PromptClick(0, 1)), "\x1b[<0;1;2M")
	eq(t, string(tm.PromptClick(10, 3)), "\x1b[<0;11;4M")
	eq(t, tm.PromptClick(1, 0), []byte(nil))

	tm = open(t, 20, 5)
	write(t, tm, "out\r\n\x1b]133;A;click_events=2\x07> \x1b]133;B\x07ls")
	eq(t, string(tm.PromptClick(3, 1)), "\x1b[<0;4;1M")
	eq(t, string(tm.PromptClick(7, 3)), "\x1b[<0;8;3M")
	eq(t, tm.PromptClick(19, 0), []byte(nil))

	// The row of a prompt with history above it is the row in the viewport.
	tm = open(t, 20, 5)
	write(t, tm, strings.Repeat("out\r\n", 8)+"\x1b]133;A;click_events=1\x07> \x1b]133;B\x07ls")
	eq(t, string(tm.PromptClick(2, 4)), "\x1b[<0;3;5M")
	eq(t, tm.PromptClick(2, 3), []byte(nil))
}

// Without a way that the shell takes clicks, or a prompt, there is nothing.
func TestPromptClickNone(t *testing.T) {
	tm := open(t, 20, 5)
	write(t, tm, "$ hello")
	eq(t, tm.PromptClick(2, 0), []byte(nil))
	write(t, tm, "\r\n\x1b]133;A\x07$ \x1b]133;B\x07hello")
	eq(t, tm.PromptClick(2, 1), []byte(nil))

	// The alternate screen has no prompts.
	write(t, tm, "\r\n\x1b]133;A;click_events=1\x07$ \x1b]133;B\x07hi")
	eq(t, string(tm.PromptClick(2, 2)), "\x1b[<0;3;3M")
	write(t, tm, "\x1b[?1049h")
	eq(t, tm.PromptClick(2, 2), []byte(nil))
}
