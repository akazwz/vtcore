package terminal

import (
	"testing"

	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
)

// Text for the status line is discarded in all ways to print.
func TestStatusLine(t *testing.T) {
	h := newHost(t, 10, 2)
	h.feed("\x1b[1$}", "abc", "é中", "\x1b[3b")
	h.text("")
	h.at(0, 0)
	h.feed("\x1b[0$}x")
	h.text("x")
}

// A wide character that wrapped and is overwritten takes its spacer head with it.
func TestOverwriteWrapped(t *testing.T) {
	for x := range 2 {
		for _, s := range []string{"x", "中"} {
			h := newHost(t, 5, 3)
			h.feed("abcd中")
			expectEq(t, cellAt(h.tm, point.Active.At(4, 0)).Cell.Wide(), page.SpacerHead)
			h.tm.SetCursorPos(2, x+1)
			h.feed(s)
			want := page.Narrow
			if x == 0 && s == "中" {
				want = page.SpacerHead // it is still there
			}
			expectEq(t, cellAt(h.tm, point.Active.At(4, 0)).Cell.Wide(), want)
		}
	}
}

func TestFreshLineBeforeMargin(t *testing.T) {
	h := newHost(t, 10, 3)
	h.feed("\x1b[?69h\x1b[4;8s\x1b[1;1H\x1b]133;L\x07")
	h.at(0, 0)
	h.feed("\x1b[1;2H\x1b]133;L\x07")
	h.at(0, 1)
	h.feed("\x1b[1;4H\x1b]133;L\x07")
	h.at(3, 0)
	h.feed("\x1b[1;5H\x1b]133;L\x07")
	h.at(3, 1)
}

// All flags for a renderer that the source does not test.
func TestDirtyFlags(t *testing.T) {
	h := newHost(t, 5, 4)
	d := &h.tm.Flags.Dirty
	clean := func() { *d = Dirty{} }
	for _, s := range []string{"\x1b[2J", "\x1b[?1049h", "\x1b[?1049l", "\x1bc"} {
		clean()
		h.feed(s)
		expect(t, d.Clear)
	}
	for _, r := range []Resize{{Cols: 6, Rows: 4}, {Cols: 6, Rows: 5}, {Cols: 6, Rows: 5}} {
		old := [2]int{h.tm.Cols, h.tm.Rows}
		clean()
		noErr(t, h.tm.Resize(r))
		expectEq(t, d.Clear, old != [2]int{r.Cols, r.Rows})
	}
	for _, s := range []string{"\x1b]4;1;red\x07", "\x1b]104;1\x07", "\x1b]4;1;red\x07", "\x1b]104\x07", "\x1b]21;1=red\x07", "\x1b]21;1=\x07"} {
		clean()
		h.feed(s)
		expect(t, d.Palette)
	}

	// Scrolling and lines move images.
	images := h.tm.Screen().KittyImages
	for _, s := range []string{"\x1b[5;1H\n", "\x1b[L", "\x1b[M", "\x1b[S", "\x1b[T", "\x1b[2;3r\x1b[3;1H\n", "\x1b[r\x1b[H\x1bM"} {
		old := images.Dirty()
		h.feed(s)
		expect(t, images.Dirty() != old)
	}
	old := images.Dirty()
	h.feed("\x1b[H\n")
	expectEq(t, images.Dirty(), old)

	// A row that does not wrap any longer is drawn again.
	h = newHost(t, 5, 4)
	h.feed("abcdefgh\r\nijklmnop\x1b[2;1H")
	h.tm.Screen().Pages.ClearDirty()
	h.tm.InsertLines(1)
	expect(t, isDirty(h.tm, point.Active.At(0, 0)))
}

func TestErasePendingWrap(t *testing.T) {
	for _, e := range []ansi.EraseDisplay{
		ansi.EraseDisplayComplete, ansi.EraseDisplayScrollComplete, ansi.EraseDisplayBelow, ansi.EraseDisplayAbove,
	} {
		tm := newTerm(t, 3, 2)
		tm.each("abc")
		expect(t, tm.cursor().PendingWrap)
		tm.EraseDisplay(e, false)
		expect(t, !tm.cursor().PendingWrap)
	}
	tm := newTerm(t, 3, 2)
	tm.each("abc")
	tm.EraseDisplay(ansi.EraseDisplayScrollback, false)
	expect(t, tm.cursor().PendingWrap)
}

// Every edge of the region is a part of it.
func TestRegionEdges(t *testing.T) {
	for _, c := range []struct {
		x, y   int
		inside bool
	}{
		{1, 1, true}, {3, 1, true}, {1, 3, true}, {3, 3, true}, {2, 2, true},
		{0, 1, false}, {4, 1, false}, {1, 0, false}, {1, 4, false}, {0, 3, false}, {4, 3, false}, {3, 0, false}, {3, 4, false},
	} {
		for _, op := range []string{"\x1b[L", "\x1b[M", "\x1b['}", "\x1b['~"} {
			h := newHost(t, 5, 5)
			for y := range 5 {
				h.tm.SetCursorPos(y+1, 1)
				h.tm.each("abcde")
			}
			h.feed("\x1b[?69h\x1b[2;4r\x1b[2;4s")
			h.tm.SetCursorPos(c.y+1, c.x+1)
			old := h.tm.PlainString()
			h.feed(op)
			expectEq(t, h.tm.PlainString() != old, c.inside)
		}
	}
}

func TestKittyColorUnsupported(t *testing.T) {
	h := newPTY(t, 10, 2)
	h.asks("\x1b]21;visual_bell=?;selection_foreground=?;nothing=?\x07")
}

// Colors of the palette, the modes, and more that a reset brings back.
func TestResetState(t *testing.T) {
	h := newHost(t, 10, 4)
	old := *h.tm.Colors.Palette
	h.feed("\x1b]4;1;#010203\x07\x1b[4h\x1b[>4;2m\x1b[1$}\x1b]2;t\x07\x1b]7;p\x07x\x1b[3g\x1b[?1000h\x1b[?1006h\x1b[>1s\x1b[5 q\x1b]133;A;redraw=0\x07\x1b[2;3r")
	tm := h.tm
	tm.Flags.Focused, tm.Flags.Visible, tm.Flags.KeepScrollback = false, false, true
	tm.FullReset()
	expectEq(t, tm.Flags, Flags{Focused: true, KeepScrollback: true, Dirty: Dirty{Clear: true}})
	expectEq(t, *tm.Colors.Palette, old)
	expectEq(t, tm.Modes, newTerm(t, 1, 1).Modes)
	expectEq(t, tm.PreviousChar, 0)
	expectEq(t, tm.Title+tm.Pwd, "")
	expect(t, tm.Tabstops.Get(8))
	expectEq(t, tm.StatusDisplay, ansi.StatusDisplayMain)
	expectEq(t, tm.Region, point.Region{Bottom: 3, Right: 9})
	expect(t, tm.Cursor.IsDefault)
	expect(t, tm.Modes.Get(mode.Wraparound))
}
