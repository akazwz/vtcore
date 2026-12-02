// Ported from Ghostty src/terminal/render.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package render

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

// zig: terminal/render.zig: styled
func TestStyled(t *testing.T) {
	tm := newTerm(t, 80, 24)
	if err := tm.Decaln(); err != nil {
		t.Fatal(err)
	}

	state := New()
	state.Update(tm)
}

// zig: terminal/render.zig: basic text
func TestBasicText(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	feedStr(st, "ABCD")

	state := New()
	state.Update(tm)

	if len(state.RowData) != 3 {
		t.Fatalf("len(RowData) = %d, want 3", len(state.RowData))
	}
	for y := range 3 {
		if state.RowData[y].Len() != 10 {
			t.Fatalf("row %d len = %d, want 10", y, state.RowData[y].Len())
		}
	}

	row0 := &state.RowData[0]
	for i, want := range []uint32{'A', 'B', 'C', 'D', 0} {
		if got := row0.Cell(i).Raw.Codepoint(); got != want {
			t.Fatalf("cell %d codepoint = %#x, want %#x", i, got, want)
		}
	}
}

// zig: terminal/render.zig: styled text
func TestStyledText(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	feedStr(st, "\x1b[1mA")   // Bold
	feedStr(st, "\x1b[0;3mB") // Italic
	feedStr(st, "\x1b[0;4mC") // Underline

	state := New()
	state.Update(tm)

	if len(state.RowData) != 3 {
		t.Fatalf("len(RowData) = %d, want 3", len(state.RowData))
	}
	for y := range 3 {
		if state.RowData[y].Len() != 10 {
			t.Fatalf("row %d len = %d, want 10", y, state.RowData[y].Len())
		}
	}

	row0 := &state.RowData[0]
	c0 := row0.Cell(0)
	if c0.Raw.Codepoint() != 'A' || c0.Style.Flags&page.Bold == 0 {
		t.Fatalf("cell 0 = (%c, flags=%v), want ('A', bold)", c0.Raw.Codepoint(), c0.Style.Flags)
	}
	c1 := row0.Cell(1)
	if c1.Raw.Codepoint() != 'B' || c1.Style.Flags&page.Bold != 0 || c1.Style.Flags&page.Italic == 0 {
		t.Fatalf("cell 1 = (%c, flags=%v), want ('B', !bold & italic)", c1.Raw.Codepoint(), c1.Style.Flags)
	}
	if row0.Cell(2).Raw.Codepoint() != 'C' {
		t.Fatalf("cell 2 = %c, want 'C'", row0.Cell(2).Raw.Codepoint())
	}
	if row0.Cell(3).Raw.Codepoint() != 0 {
		t.Fatalf("cell 3 = %#x, want 0", row0.Cell(3).Raw.Codepoint())
	}
}

// zig: terminal/render.zig: incremental updates match full rebuild
func TestIncrementalUpdatesMatchFullRebuild(t *testing.T) {
	testIncrementalMatchesFresh(t, Overscan{})
}

// zig: terminal/render.zig: incremental updates match full rebuild with overscan
func TestIncrementalUpdatesMatchFullRebuildWithOverscan(t *testing.T) {
	testIncrementalMatchesFresh(t, Overscan{Above: 2, Below: 1})
}

func testIncrementalMatchesFresh(t *testing.T, request Overscan) {
	t.Helper()

	rng := rand.New(rand.NewPCG(0xB0BA_CAFE, 0))
	intRange := func(lo, hi int) int {
		return lo + rng.IntN(hi-lo+1)
	}

	tm := newTermScrollback(t, 20, 8, 500)
	st := newStream(tm)

	inc := New()
	inc.OverscanRequest = request

	for iter := range 300 {
		ops := intRange(1, 6)
		for range ops {
			switch intRange(0, 18) {
			case 0, 1, 2:
				n := intRange(1, 30)
				buf := make([]byte, n)
				for i := range n {
					buf[i] = byte(intRange('A', 'Z'))
				}
				st.NextSlice(buf)
			case 3, 4:
				for range intRange(1, 10) {
					feedStr(st, "x\r\n")
				}
			case 5:
				feedStr(st, fmt.Sprintf("\x1b[%d;%dH", intRange(1, 8), intRange(1, 20)))
			case 6:
				switch intRange(0, 3) {
				case 0:
					feedStr(st, "\x1b[1m")
				case 1:
					feedStr(st, "\x1b[48;2;30;60;90m")
				case 2:
					feedStr(st, "\x1b[38;5;120m")
				default:
					feedStr(st, "\x1b[0m")
				}
			case 7:
				switch intRange(0, 4) {
				case 0:
					feedStr(st, "\x1b[K")
				case 1:
					feedStr(st, "\x1b[1K")
				case 2:
					feedStr(st, "\x1b[J")
				case 3:
					feedStr(st, "\x1b[2J")
				default:
					feedStr(st, "\x1b[3J")
				}
			case 8:
				feedStr(st, fmt.Sprintf("\x1b[%dL", intRange(1, 4)))
			case 9:
				feedStr(st, fmt.Sprintf("\x1b[%dM", intRange(1, 4)))
			case 10:
				feedStr(st, fmt.Sprintf("\x1b[%dS", intRange(1, 4)))
			case 11:
				feedStr(st, fmt.Sprintf("\x1b[%dT", intRange(1, 4)))
			case 12:
				top := intRange(1, 4)
				bot := intRange(top+1, 8)
				feedStr(st, fmt.Sprintf("\x1b[%d;%dr", top, bot))
			case 13:
				feedStr(st, fmt.Sprintf("\x1b[%d@", intRange(1, 5)))
			case 14:
				feedStr(st, fmt.Sprintf("\x1b[%dP", intRange(1, 5)))
			case 15:
				feedStr(st, "\x1bM")
			case 16:
				feedStr(st, "字👨‍👩‍👧")
			case 17:
				if rng.IntN(2) == 0 {
					feedStr(st, "\x1b[?1049h")
				} else {
					feedStr(st, "\x1b[?1049l")
				}
			case 18:
				feedStr(st, "\x1b#8")
			}
		}

		switch intRange(0, 9) {
		case 0:
			tm.ScrollDelta(-3)
		case 1:
			tm.ScrollDelta(2)
		case 2:
			tm.ScrollBottom()
		case 3:
			tm.ScrollTop()
		}

		inc.Update(tm)

		fresh := New()
		fresh.OverscanRequest = request
		fresh.Update(tm)

		if t.Failed() {
			t.Fatalf("failed at iter %d", iter)
		}
		compareStates(t, inc, fresh)
	}
}

// zig: terminal/render.zig: begin and end update
func TestBeginAndEndUpdate(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	feedStr(st, "\x1b[1mAB")  // Bold
	feedStr(st, "\x1b[0;3mC") // Italic

	state := New()
	state.BeginUpdate(tm)

	runs := state.pendingStyles
	if len(runs) != 2 {
		t.Fatalf("len(pendingStyles) = %d, want 2", len(runs))
	}
	if runs[0].Y != 0 || runs[0].Start != 0 || runs[0].End != 2 || runs[0].Style.Flags&page.Bold == 0 {
		t.Fatalf("runs[0] = %+v, want bold [0,2) on row 0", runs[0])
	}
	if runs[1].Y != 0 || runs[1].Start != 2 || runs[1].End != 3 || runs[1].Style.Flags&page.Italic == 0 {
		t.Fatalf("runs[1] = %+v, want italic [2,3) on row 0", runs[1])
	}

	state.EndUpdate()
	if len(state.pendingStyles) != 0 {
		t.Fatalf("len(pendingStyles) after EndUpdate = %d, want 0", len(state.pendingStyles))
	}
	row0 := &state.RowData[0]
	if row0.Cell(0).Style.Flags&page.Bold == 0 {
		t.Fatalf("cell 0 not bold")
	}
	if row0.Cell(1).Style.Flags&page.Bold == 0 {
		t.Fatalf("cell 1 not bold")
	}
	if row0.Cell(2).Style.Flags&page.Italic == 0 {
		t.Fatalf("cell 2 not italic")
	}
}

// zig: terminal/render.zig: endUpdate skips unchanged style runs
func TestEndUpdateSkipsUnchangedStyleRuns(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	feedStr(st, "\x1b[1mAB") // Bold

	state := New()
	state.Update(tm)

	if got := state.RowData[0].appliedStyles; len(got) != 1 || got[0].Style.Flags&page.Bold == 0 {
		t.Fatalf("appliedStyles[0] = %+v, want 1 bold run", got)
	}
	if state.RowData[0].Cell(0).Style.Flags&page.Bold == 0 {
		t.Fatalf("cell 0 not bold")
	}

	// Rewrite the text without changing styling.
	feedStr(st, "\x1b[1;1H\x1b[1mXY")
	state.Update(tm)
	if state.RowData[0].Cell(0).Raw.Codepoint() != 'X' {
		t.Fatalf("cell 0 = %c, want 'X'", state.RowData[0].Cell(0).Raw.Codepoint())
	}
	if state.RowData[0].Cell(0).Style.Flags&page.Bold == 0 || state.RowData[0].Cell(1).Style.Flags&page.Bold == 0 {
		t.Fatalf("cells 0..1 lost bold style")
	}

	// Change the styling: cache mismatches and new style is applied.
	feedStr(st, "\x1b[1;1H\x1b[0;3mZW") // Italic
	state.Update(tm)
	c0 := state.RowData[0].Cell(0)
	if c0.Raw.Codepoint() != 'Z' || c0.Style.Flags&page.Bold != 0 || c0.Style.Flags&page.Italic == 0 {
		t.Fatalf("cell 0 = (%c, flags=%v), want ('Z', italic)", c0.Raw.Codepoint(), c0.Style.Flags)
	}
	if got := state.RowData[0].appliedStyles; len(got) != 1 || got[0].Style.Flags&page.Italic == 0 {
		t.Fatalf("appliedStyles[0] = %+v, want 1 italic run", got)
	}
}

// zig: terminal/render.zig: bg color cells
func TestBgColorCells(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	feedStr(st, "\x1b[1mA\x1b[48;5;1m\x1b[K")

	state := New()
	state.Update(tm)

	row0 := &state.RowData[0]
	c0 := row0.Cell(0)
	if c0.Raw.Codepoint() != 'A' || c0.Style.Flags&page.Bold == 0 {
		t.Fatalf("cell 0 = (%c, flags=%v), want ('A', bold)", c0.Raw.Codepoint(), c0.Style.Flags)
	}
	for x := 1; x < 10; x++ {
		c := row0.Cell(x)
		if c.Raw.ContentTag() != page.ContentBgPalette {
			t.Fatalf("cell %d tag = %v, want ContentBgPalette", x, c.Raw.ContentTag())
		}
		bg, ok := (page.Style{}).BgColor(c.Raw, &tm.Colors.Palette.Current)
		if !ok || bg != tm.Colors.Palette.Current[1] {
			t.Fatalf("cell %d bg = (%+v, %v), want %+v", x, bg, ok, tm.Colors.Palette.Current[1])
		}
	}

	applied := row0.appliedStyles
	if len(applied) != 1 || applied[0].Start != 0 || applied[0].End != 1 {
		t.Fatalf("appliedStyles = %+v, want single run [0,1)", applied)
	}
}

// zig: terminal/render.zig: grapheme
func TestGrapheme(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	feedStr(st, "A")
	feedStr(st, "👨\u200d") // ZWJ

	state := New()
	state.Update(tm)

	if len(state.RowData) != 3 {
		t.Fatalf("len(RowData) = %d, want 3", len(state.RowData))
	}
	for y := range 3 {
		if state.RowData[y].Len() != 10 {
			t.Fatalf("row %d len = %d, want 10", y, state.RowData[y].Len())
		}
	}

	row0 := &state.RowData[0]
	if row0.Cell(0).Raw.Codepoint() != 'A' {
		t.Fatalf("cell 0 = %c, want 'A'", row0.Cell(0).Raw.Codepoint())
	}
	c1 := row0.Cell(1)
	if c1.Raw.Codepoint() != 0x1F468 || c1.Raw.Wide() != page.WideChar || !slices.Equal(c1.Grapheme, []uint32{0x200D}) {
		t.Fatalf("cell 1 = (%#x, wide=%v, grapheme=%v)", c1.Raw.Codepoint(), c1.Raw.Wide(), c1.Grapheme)
	}
	c2 := row0.Cell(2)
	if c2.Raw.Codepoint() != 0 || c2.Raw.Wide() != page.SpacerTail {
		t.Fatalf("cell 2 = (%#x, wide=%v), want (0, SpacerTail)", c2.Raw.Codepoint(), c2.Raw.Wide())
	}
}

// zig: terminal/render.zig: grapheme runs
func TestGraphemeRuns(t *testing.T) {
	tm := newTerm(t, 10, 2)
	st := newStream(tm)

	feedStr(st, "e\u0301o\u0308")
	feedStr(st, "\x1b[1mXa\u0300u\u0302Y")
	feedStr(st, "\x1b[0;41m\x1b[K")

	state := New()
	state.Update(tm)

	type expect struct {
		cp       uint32
		grapheme uint32
		bold     bool
	}
	expected := []expect{
		{'e', 0x301, false},
		{'o', 0x308, false},
		{'X', 0, true},
		{'a', 0x300, true},
		{'u', 0x302, true},
		{'Y', 0, true},
	}

	row0 := &state.RowData[0]
	for x, e := range expected {
		c := row0.Cell(x)
		if c.Raw.Codepoint() != e.cp {
			t.Fatalf("cell %d cp = %#x, want %#x", x, c.Raw.Codepoint(), e.cp)
		}
		if c.Raw.HasGrapheme() != (e.grapheme != 0) {
			t.Fatalf("cell %d HasGrapheme = %v, want %v", x, c.Raw.HasGrapheme(), e.grapheme != 0)
		}
		if e.grapheme != 0 && !slices.Equal(c.Grapheme, []uint32{e.grapheme}) {
			t.Fatalf("cell %d grapheme = %v, want [%#x]", x, c.Grapheme, e.grapheme)
		}
		if (c.Raw.StyleID() != 0) != e.bold {
			t.Fatalf("cell %d styled = %v, want %v", x, c.Raw.StyleID() != 0, e.bold)
		}
		if e.bold && c.Style.Flags&page.Bold == 0 {
			t.Fatalf("cell %d not bold", x)
		}
	}
	for x := len(expected); x < 10; x++ {
		c := row0.Cell(x)
		if c.Raw.ContentTag() != page.ContentBgPalette || c.Raw.BgPalette() != 1 {
			t.Fatalf("cell %d = (tag=%v, pal=%d), want (ContentBgPalette, 1)", x, c.Raw.ContentTag(), c.Raw.BgPalette())
		}
	}
}

// zig: terminal/render.zig: cursor state in viewport
func TestCursorStateInViewport(t *testing.T) {
	tm := newTerm(t, 10, 5)
	st := newStream(tm)
	feedStr(st, "A\x1b[H")

	state := New()
	state.Update(tm)
	if state.Cursor.Active != (point.Coordinate{X: 0, Y: 0}) {
		t.Fatalf("Cursor.Active = %+v, want (0,0)", state.Cursor.Active)
	}
	if state.Cursor.Viewport == nil || state.Cursor.Viewport.X != 0 || state.Cursor.Viewport.Y != 0 {
		t.Fatalf("Cursor.Viewport = %+v, want (0,0)", state.Cursor.Viewport)
	}
	if state.Cursor.Cell.Codepoint() != 'A' {
		t.Fatalf("Cursor.Cell = %c, want 'A'", state.Cursor.Cell.Codepoint())
	}
	if !state.Cursor.Style.IsDefault() {
		t.Fatalf("Cursor.Style = %+v, want default", state.Cursor.Style)
	}

	feedStr(st, "\x1b[1m")
	state.Update(tm)
	if state.Cursor.Style.IsDefault() || state.Cursor.Style.Flags&page.Bold == 0 {
		t.Fatalf("Cursor.Style = %+v, want bold", state.Cursor.Style)
	}
	feedStr(st, "\x1b[0m")

	feedStr(st, "\x1b[2;3H")
	state.Update(tm)
	if state.Cursor.Active != (point.Coordinate{X: 2, Y: 1}) {
		t.Fatalf("Cursor.Active = %+v, want (2,1)", state.Cursor.Active)
	}
	if state.Cursor.Viewport == nil || state.Cursor.Viewport.X != 2 || state.Cursor.Viewport.Y != 1 {
		t.Fatalf("Cursor.Viewport = %+v, want (2,1)", state.Cursor.Viewport)
	}
}

// zig: terminal/render.zig: cursor state out of viewport
func TestCursorStateOutOfViewport(t *testing.T) {
	tm := newTerm(t, 10, 2)
	st := newStream(tm)
	feedStr(st, "A\r\nB\r\nC\r\nD\r\n")

	state := New()
	state.Update(tm)
	if state.Cursor.Active != (point.Coordinate{X: 0, Y: 1}) {
		t.Fatalf("Cursor.Active = %+v, want (0,1)", state.Cursor.Active)
	}
	if state.Cursor.Viewport == nil || state.Cursor.Viewport.X != 0 || state.Cursor.Viewport.Y != 1 {
		t.Fatalf("Cursor.Viewport = %+v, want (0,1)", state.Cursor.Viewport)
	}

	tm.ScrollTop()
	state.Update(tm)
	if state.Cursor.Active != (point.Coordinate{X: 0, Y: 1}) {
		t.Fatalf("Cursor.Active = %+v, want (0,1)", state.Cursor.Active)
	}
	if state.Cursor.Viewport != nil {
		t.Fatalf("Cursor.Viewport = %+v, want nil", state.Cursor.Viewport)
	}
}

// zig: terminal/render.zig: dirty state
func TestDirtyState(t *testing.T) {
	tm := newTerm(t, 10, 5)
	st := newStream(tm)

	state := New()

	// First update triggers redraw due to resize.
	state.Update(tm)
	if state.Dirty != DirtyFull {
		t.Fatalf("Dirty = %v, want DirtyFull", state.Dirty)
	}

	// Reset dirty flag and dirty rows.
	state.Dirty = DirtyFalse
	for i := range state.RowData {
		state.RowData[i].Dirty = false
	}

	// Second update with no changes.
	state.Update(tm)
	if state.Dirty != DirtyFalse {
		t.Fatalf("Dirty = %v, want DirtyFalse", state.Dirty)
	}
	for i := range state.RowData {
		if state.RowData[i].Dirty {
			t.Fatalf("row %d unexpectedly dirty", i)
		}
	}

	// Write to first line.
	feedStr(st, "A")
	state.Update(tm)
	if state.Dirty != DirtyPartial {
		t.Fatalf("Dirty = %v, want DirtyPartial", state.Dirty)
	}
	if !state.RowData[0].Dirty {
		t.Fatalf("row 0 not dirty")
	}
	if state.RowData[1].Dirty {
		t.Fatalf("row 1 unexpectedly dirty")
	}
}

// zig: terminal/render.zig: colors
func TestColors(t *testing.T) {
	tm := newTerm(t, 10, 5)
	st := newStream(tm)

	state := New()
	state.Update(tm)

	// Change cursor color.
	feedStr(st, "\x1b]12;#FF0000\x07")
	state.Update(tm)
	if state.Colors.Cursor == nil {
		t.Fatalf("Colors.Cursor = nil, want #FF0000")
	}
	c := *state.Colors.Cursor
	if c.R != 0xFF || c.G != 0 || c.B != 0 {
		t.Fatalf("Colors.Cursor = %+v, want #FF0000", c)
	}

	// Change palette color 0 to white.
	feedStr(st, "\x1b]4;0;#FFFFFF\x07")
	state.Update(tm)
	p0 := state.Colors.Palette[0]
	if p0.R != 0xFF || p0.G != 0xFF || p0.B != 0xFF {
		t.Fatalf("Colors.Palette[0] = %+v, want #FFFFFF", p0)
	}
}

// zig: terminal/render.zig: selection single line
func TestSelectionSingleLine(t *testing.T) {
	tm := newTerm(t, 10, 3)
	sc := tm.Screens.Active()

	p0, ok := sc.Pages.Pin(point.Active.At(0, 1))
	if !ok {
		t.Fatal("missing start pin")
	}
	p1, ok := sc.Pages.Pin(point.Active.At(2, 1))
	if !ok {
		t.Fatal("missing end pin")
	}
	sel := screen.NewSelection(p0, p1, false)
	sc.Select(&sel)

	state := New()
	state.Update(tm)

	if state.RowData[0].HasSelection {
		t.Fatalf("row 0 has selection")
	}
	if !state.RowData[1].HasSelection || state.RowData[1].Selection != [2]int{0, 2} {
		t.Fatalf("row 1 selection = (%v, %v), want (true, [0 2])", state.RowData[1].HasSelection, state.RowData[1].Selection)
	}
	if state.RowData[2].HasSelection {
		t.Fatalf("row 2 has selection")
	}

	// Clear the selection.
	sc.Select(nil)
	state.Update(tm)
	for y := range 3 {
		if state.RowData[y].HasSelection {
			t.Fatalf("row %d still has selection after clear", y)
		}
	}
}

// zig: terminal/render.zig: selection multiple lines
func TestSelectionMultipleLines(t *testing.T) {
	tm := newTerm(t, 10, 3)
	sc := tm.Screens.Active()

	p0, _ := sc.Pages.Pin(point.Active.At(0, 1))
	p1, _ := sc.Pages.Pin(point.Active.At(2, 2))
	sel := screen.NewSelection(p0, p1, false)
	sc.Select(&sel)

	state := New()
	state.Update(tm)

	if state.RowData[0].HasSelection {
		t.Fatalf("row 0 has selection")
	}
	if !state.RowData[1].HasSelection || state.RowData[1].Selection != [2]int{0, sc.Pages.Cols() - 1} {
		t.Fatalf("row 1 selection = (%v, %v), want [0 %d]", state.RowData[1].HasSelection, state.RowData[1].Selection, sc.Pages.Cols()-1)
	}
	if !state.RowData[2].HasSelection || state.RowData[2].Selection != [2]int{0, 2} {
		t.Fatalf("row 2 selection = (%v, %v), want [0 2]", state.RowData[2].HasSelection, state.RowData[2].Selection)
	}
}

// zig: terminal/render.zig: selection starting on wide char spacer tail
func TestSelectionStartingOnWideCharSpacerTail(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	feedStr(st, "a宽b")

	sc := tm.Screens.Active()
	p0, _ := sc.Pages.Pin(point.Active.At(3, 0))
	p1, _ := sc.Pages.Pin(point.Active.At(2, 0))
	sel := screen.NewSelection(p0, p1, false)
	sc.Select(&sel)

	state := New()
	state.Update(tm)

	if !state.RowData[0].HasSelection || state.RowData[0].Selection != [2]int{1, 3} {
		t.Fatalf("row 0 selection = (%v, %v), want [1 3]", state.RowData[0].HasSelection, state.RowData[0].Selection)
	}
	if state.RowData[1].HasSelection {
		t.Fatalf("row 1 has selection")
	}
}

// zig: terminal/render.zig: selection ending on wide char spacer head
func TestSelectionEndingOnWideCharSpacerHead(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	feedStr(st, "abcdefghi宽\x1b[1;10H")

	sc := tm.Screens.Active()
	p0, _ := sc.Pages.Pin(point.Active.At(7, 0))
	p1, _ := sc.Pages.Pin(point.Active.At(9, 0))
	sel := screen.NewSelection(p0, p1, false)

	state := New()

	// Rectangle selection doesn't unwrap so it doesn't extend.
	rectSel := screen.NewSelection(sel.Start(), sel.End(), true)
	sc.Select(&rectSel)
	state.Update(tm)

	if !state.RowData[0].HasSelection || state.RowData[0].Selection != [2]int{7, 9} {
		t.Fatalf("rect row 0 selection = (%v, %v), want [7 9]", state.RowData[0].HasSelection, state.RowData[0].Selection)
	}
	if state.RowData[1].HasSelection {
		t.Fatalf("rect row 1 has selection")
	}

	// Normal selection includes the wrapped wide char.
	sc.Select(&sel)
	state.Update(tm)
	if !state.RowData[0].HasSelection || state.RowData[0].Selection != [2]int{7, 9} {
		t.Fatalf("normal row 0 selection = (%v, %v), want [7 9]", state.RowData[0].HasSelection, state.RowData[0].Selection)
	}
	if !state.RowData[1].HasSelection || state.RowData[1].Selection != [2]int{0, 0} {
		t.Fatalf("normal row 1 selection = (%v, %v), want [0 0]", state.RowData[1].HasSelection, state.RowData[1].Selection)
	}
	if state.RowData[2].HasSelection {
		t.Fatalf("normal row 2 has selection")
	}

	// Removing the spacer head must unselect and redraw the following row.
	state.Clean()
	feedStr(st, "Z")
	state.Update(tm)
	if state.RowData[1].HasSelection {
		t.Fatalf("row 1 still selected after removing spacer head")
	}
	if !state.RowData[1].Dirty {
		t.Fatalf("row 1 not marked dirty")
	}
	if state.RowData[2].Dirty {
		t.Fatalf("row 2 unexpectedly dirty")
	}
}

// zig: terminal/render.zig: linkCells
func TestLinkCells(t *testing.T) {
	tm := newTerm(t, 10, 5)
	st := newStream(tm)

	state := New()
	feedStr(st, "\x1b]8;;http://example.com\x1b\\LINK\x1b]8;;\x1b\\")
	state.Update(tm)

	cells := state.LinkCells(point.Coordinate{X: 0, Y: 0})
	if len(cells) != 4 {
		t.Fatalf("len(cells) = %d, want 4", len(cells))
	}
	for x := range 4 {
		if !slices.Contains(cells, point.Coordinate{X: x, Y: 0}) {
			t.Fatalf("missing cell (%d, 0) in %v", x, cells)
		}
	}

	cells2 := state.LinkCells(point.Coordinate{X: 4, Y: 0})
	if len(cells2) != 0 {
		t.Fatalf("len(cells2) = %d, want 0", len(cells2))
	}
}

// zig: terminal/render.zig: string
func TestString(t *testing.T) {
	tm := newTerm(t, 5, 2)
	st := newStream(tm)
	feedStr(st, "AB")

	state := New()
	state.Update(tm)

	got := state.String(nil)
	want := "AB\x00\x00\x00\n\x00\x00\x00\x00\x00\n"
	if got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}

// zig: terminal/render.zig: linkCells with scrollback spanning pages
func TestLinkCellsWithScrollbackSpanningPages(t *testing.T) {
	const viewportRows = 10
	const tailRows = 5

	tm := newTermScrollback(t, int(page.StdCapacity.Cols), viewportRows, 10_000)
	st := newStream(tm)

	pages := tm.Screens.Active().Pages
	firstPageCap := int(pages.First().Capacity().Rows)

	// Fill first page.
	for range firstPageCap - 1 {
		feedStr(st, "\r\n")
	}

	// Create second page with hyperlink.
	feedStr(st, "\r\n")
	feedStr(st, "\x1b]8;;http://example.com\x1b\\LINK\x1b]8;;\x1b\\")
	for range tailRows - 1 {
		feedStr(st, "\r\n")
	}

	state := New()
	state.Update(tm)

	expectedViewportY := viewportRows - tailRows
	cells := state.LinkCells(point.Coordinate{X: 0, Y: expectedViewportY})
	if len(cells) != 4 {
		t.Fatalf("len(cells) = %d, want 4", len(cells))
	}
}

// zig: terminal/render.zig: linkCells with invalid viewport point
func TestLinkCellsWithInvalidViewportPoint(t *testing.T) {
	tm := newTerm(t, 10, 5)
	state := New()
	state.Update(tm)

	// Row out of bound.
	if cells := state.LinkCells(point.Coordinate{X: 0, Y: tm.Rows + 10}); len(cells) != 0 {
		t.Fatalf("row out of bound len = %d, want 0", len(cells))
	}

	// Col out of bound.
	if cells := state.LinkCells(point.Coordinate{X: tm.Cols + 10, Y: 0}); len(cells) != 0 {
		t.Fatalf("col out of bound len = %d, want 0", len(cells))
	}
}

// zig: terminal/render.zig: flattened highlights require matching page serial
func TestFlattenedHighlightsRequireMatchingPageSerial(t *testing.T) {
	tm := newTerm(t, 10, 3)

	livePin := tm.Screens.Active().Pages.TopLeft(point.Viewport)
	liveSerial := livePin.Node.Serial()

	state := New()
	state.Update(tm)

	for i := range state.RowData {
		state.RowData[i].Dirty = false
	}
	state.Dirty = DirtyFalse

	pin := state.RowData[0].Pin
	rowSerial := state.RowData[0].Serial
	if pin.Node != livePin.Node {
		t.Fatalf("pin.Node = %p, want %p", pin.Node, livePin.Node)
	}
	if rowSerial != liveSerial {
		t.Fatalf("rowSerial = %d, want %d", rowSerial, liveSerial)
	}

	hl := pagelist.FlatHighlight{
		Chunks: []pagelist.FlatChunk{{
			Node:   pin.Node,
			Serial: liveSerial ^ 1,
			Start:  pin.Y,
			End:    pin.Y + 1,
		}},
		TopX:    2,
		BottomX: 4,
	}

	state.UpdateHighlightsFlattened(42, []pagelist.FlatHighlight{hl})
	if len(state.RowData[0].Highlights) != 0 || state.RowData[0].Dirty || state.Dirty != DirtyFalse {
		t.Fatalf("mismatched serial accepted: highlights=%v dirty=%v state.Dirty=%v",
			state.RowData[0].Highlights, state.RowData[0].Dirty, state.Dirty)
	}

	// Matching serial is accepted.
	hl.Chunks[0].Serial = liveSerial
	state.UpdateHighlightsFlattened(42, []pagelist.FlatHighlight{hl})
	got := state.RowData[0].Highlights
	if len(got) != 1 || got[0].Tag != 42 || got[0].Range != [2]int{2, 4} {
		t.Fatalf("highlights = %+v, want [{Tag:42 Range:[2 4]}]", got)
	}
	if !state.RowData[0].Dirty || state.Dirty != DirtyPartial {
		t.Fatalf("dirty flags = (%v, %v), want (true, DirtyPartial)", state.RowData[0].Dirty, state.Dirty)
	}
}

// zig: terminal/render.zig: dirty row resets highlights
func TestDirtyRowResetsHighlights(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	feedStr(st, "ABC")

	state := New()
	state.Update(tm)

	state.Dirty = DirtyFalse
	for i := range state.RowData {
		state.RowData[i].Dirty = false
	}

	state.RowData[0].Highlights = append(state.RowData[0].Highlights, Highlight{
		Tag:   1,
		Range: [2]int{0, 2},
	})
	if len(state.RowData[0].Highlights) != 1 {
		t.Fatalf("len(Highlights) = %d, want 1", len(state.RowData[0].Highlights))
	}

	feedStr(st, "\x1b[HX")
	state.Update(tm)

	if len(state.RowData[0].Highlights) != 0 {
		t.Fatalf("len(Highlights) after dirty update = %d, want 0", len(state.RowData[0].Highlights))
	}
}

// zig: terminal/render.zig: overscan zero request unchanged
func TestOverscanZeroRequestUnchanged(t *testing.T) {
	tm := newTermScrollback(t, 10, 10, 1_000_000)
	writeNumberedLines(tm, 50)

	state := New()
	for _, scrolled := range []bool{false, true} {
		if scrolled {
			tm.ScrollDelta(-5)
		}
		state.Update(tm)
		if len(state.RowData) != 10 {
			t.Fatalf("len(RowData) = %d, want 10", len(state.RowData))
		}
		if rng := state.RowDataRange(); rng != (RowRange{Start: 0, End: 10}) {
			t.Fatalf("RowDataRange = %+v, want [0,10)", rng)
		}
		if state.Overscan != (Overscan{}) {
			t.Fatalf("Overscan = %+v, want zero", state.Overscan)
		}
		if state.ViewportStart() != 0 {
			t.Fatalf("ViewportStart = %d, want 0", state.ViewportStart())
		}
	}

	n, ok := rowNumber(state, 0)
	if !ok || n != 36 {
		t.Fatalf("row 0 number = (%d, %v), want 36", n, ok)
	}
}

// zig: terminal/render.zig: overscan row_data layout
func TestOverscanRowDataLayout(t *testing.T) {
	tm := newTermScrollback(t, 10, 10, 1_000_000)
	writeNumberedLines(tm, 50)

	state := New()
	state.OverscanRequest = Overscan{Above: 3, Below: 2}

	// Viewport follows active area: nothing exists below.
	{
		state.Update(tm)
		if state.Overscan != (Overscan{Above: 3, Below: 0}) {
			t.Fatalf("Overscan = %+v, want {3, 0}", state.Overscan)
		}
		if len(state.RowData) != 15 {
			t.Fatalf("len(RowData) = %d, want 15", len(state.RowData))
		}
		if rng := state.RowDataRange(); rng != (RowRange{Start: 0, End: 13}) {
			t.Fatalf("RowDataRange = %+v, want [0,13)", rng)
		}
		if state.ViewportStart() != 3 {
			t.Fatalf("ViewportStart = %d, want 3", state.ViewportStart())
		}
		if state.ViewportY(0) != -3 || state.ViewportY(3) != 0 {
			t.Fatalf("ViewportY(0)=%d, ViewportY(3)=%d", state.ViewportY(0), state.ViewportY(3))
		}

		plain := New()
		plain.Update(tm)
		vp := state.ViewportStart()
		for y := range state.Rows {
			a := &state.RowData[vp+y]
			b := &plain.RowData[y]
			if a.Pin.Node != b.Pin.Node || a.Pin.Y != b.Pin.Y {
				t.Fatalf("row %d pin mismatch", y)
			}
			if a.Raw != b.Raw {
				t.Fatalf("row %d raw = %#x, want %#x", y, uint64(a.Raw), uint64(b.Raw))
			}
			if !slices.Equal(a.RawCells, b.RawCells) {
				t.Fatalf("row %d cells mismatch", y)
			}
		}
		for _, tc := range []struct{ idx, want int }{{vp, 41}, {0, 38}, {vp - 1, 40}} {
			n, ok := rowNumber(state, tc.idx)
			if !ok || n != tc.want {
				t.Fatalf("row %d number = (%d, %v), want %d", tc.idx, n, ok, tc.want)
			}
		}
	}

	// Scrolled into history: both sides are fully captured.
	{
		tm.ScrollDelta(-5)
		state.Update(tm)
		if state.Overscan != (Overscan{Above: 3, Below: 2}) {
			t.Fatalf("Overscan = %+v, want {3, 2}", state.Overscan)
		}
		if len(state.RowData) != 15 || state.RowDataRange() != (RowRange{Start: 0, End: 15}) {
			t.Fatalf("len=%d range=%+v", len(state.RowData), state.RowDataRange())
		}
		vp := state.ViewportStart()
		for _, tc := range []struct{ idx, want int }{
			{vp, 36},
			{vp - 1, 35},
			{vp + state.Rows, 46},
			{vp + state.Rows + 1, 47},
		} {
			n, ok := rowNumber(state, tc.idx)
			if !ok || n != tc.want {
				t.Fatalf("row %d number = (%d, %v), want %d", tc.idx, n, ok, tc.want)
			}
		}
	}

	// At top of history: nothing exists above.
	{
		tm.ScrollTop()
		state.Update(tm)
		if state.Overscan.Above != 0 || state.Overscan.Below != 2 {
			t.Fatalf("Overscan = %+v, want {0, 2}", state.Overscan)
		}
		if state.RowDataRange().Start != state.ViewportStart() || len(state.RowData) != 15 {
			t.Fatalf("start=%d vp=%d len=%d", state.RowDataRange().Start, state.ViewportStart(), len(state.RowData))
		}
		if n, ok := rowNumber(state, state.ViewportStart()); !ok || n != 0 {
			t.Fatalf("top row = (%d, %v), want 0", n, ok)
		}

		tm.ScrollRow(1)
		state.Update(tm)
		if state.Overscan.Above != 1 || state.RowDataRange().Start != 2 || len(state.RowData) != 15 {
			t.Fatalf("Overscan=%+v range=%+v len=%d", state.Overscan, state.RowDataRange(), len(state.RowData))
		}
		if n, ok := rowNumber(state, 2); !ok || n != 0 {
			t.Fatalf("row 2 = (%d, %v), want 0", n, ok)
		}
		if n, ok := rowNumber(state, 3); !ok || n != 1 {
			t.Fatalf("row 3 = (%d, %v), want 1", n, ok)
		}
	}

	// Partially scrolled: fewer rows below than requested.
	{
		tm.ScrollBottom()
		tm.ScrollDelta(-1)
		state.Update(tm)
		if state.Overscan != (Overscan{Above: 3, Below: 1}) {
			t.Fatalf("Overscan = %+v, want {3, 1}", state.Overscan)
		}
		if state.RowDataRange().End != 14 || len(state.RowData) != 15 {
			t.Fatalf("range=%+v len=%d", state.RowDataRange(), len(state.RowData))
		}
	}
}

// zig: terminal/render.zig: overscan request change forces redraw
func TestOverscanRequestChangeForcesRedraw(t *testing.T) {
	tm := newTermScrollback(t, 10, 10, 1_000_000)
	writeNumberedLines(tm, 50)

	state := New()
	state.Update(tm)
	state.Clean()

	state.Update(tm)
	if state.Dirty != DirtyFalse {
		t.Fatalf("Dirty = %v, want DirtyFalse", state.Dirty)
	}

	state.OverscanRequest = Overscan{Above: 4, Below: 1}
	state.Update(tm)
	if state.Dirty != DirtyFull || len(state.RowData) != 15 || state.ViewportStart() != 4 {
		t.Fatalf("Dirty=%v len=%d vp=%d", state.Dirty, len(state.RowData), state.ViewportStart())
	}
	if n, ok := rowNumber(state, 4); !ok || n != 41 {
		t.Fatalf("row 4 = (%d, %v), want 41", n, ok)
	}

	// And back to nothing.
	state.Clean()
	state.OverscanRequest = Overscan{}
	state.Update(tm)
	if state.Dirty != DirtyFull || len(state.RowData) != 10 {
		t.Fatalf("Dirty=%v len=%d", state.Dirty, len(state.RowData))
	}
	if n, ok := rowNumber(state, 0); !ok || n != 41 {
		t.Fatalf("row 0 = (%d, %v), want 41", n, ok)
	}
}

// zig: terminal/render.zig: overscan row ids stable
func TestOverscanRowIDsStable(t *testing.T) {
	tm := newTermScrollback(t, 10, 10, 1_000_000)
	writeNumberedLines(tm, 50)

	state := New()
	state.OverscanRequest = Overscan{Above: 3, Below: 2}
	state.Update(tm)

	rng := state.RowDataRange()
	if rng != (RowRange{Start: 0, End: 13}) {
		t.Fatalf("RowDataRange = %+v, want [0,13)", rng)
	}
	ids := make([]RowID, 13)
	for i := range ids {
		ids[i] = state.RowData[rng.Start+i].ID()
	}

	// IDs within one update are distinct.
	for i, a := range ids {
		for _, b := range ids[i+1:] {
			if a == b {
				t.Fatalf("duplicate row id %+v", a)
			}
		}
	}

	// Write a line while following active area: every row moves up one index.
	writeNumberedLines(tm, 1)
	state.Update(tm)
	if state.RowDataRange().End != 13 {
		t.Fatalf("End = %d, want 13", state.RowDataRange().End)
	}
	for i, id := range ids[1:] {
		if state.RowData[i].ID() != id {
			t.Fatalf("after write row %d id = %+v, want %+v", i, state.RowData[i].ID(), id)
		}
	}

	// Scroll up one row: recorded IDs return to their original indices.
	tm.ScrollDelta(-1)
	state.Update(tm)
	if state.RowDataRange().End != 14 {
		t.Fatalf("End = %d, want 14", state.RowDataRange().End)
	}
	for i, id := range ids {
		if state.RowData[i].ID() != id {
			t.Fatalf("after scroll row %d id = %+v, want %+v", i, state.RowData[i].ID(), id)
		}
	}
}

// zig: terminal/render.zig: overscan row ids and dirty on in-place rewrite
func TestOverscanRowIDsAndDirtyOnInPlaceRewrite(t *testing.T) {
	tm := newTerm(t, 10, 5)
	st := newStream(tm)

	// Alternate screen has no scrollback, so scrolling a region rewrites rows in place.
	feedStr(st, "\x1b[?1049h")
	feedStr(st, "0\r\n1\r\n2\r\n3\r\n4")
	feedStr(st, "\x1b[2;5r\x1b[5;2H")

	state := New()
	state.OverscanRequest = Overscan{Above: 2, Below: 2}
	state.Update(tm)
	if state.Overscan != (Overscan{}) {
		t.Fatalf("Overscan = %+v, want zero", state.Overscan)
	}

	vp := state.ViewportStart()
	var ids [5]RowID
	var nums [5]int
	var hasNum [5]bool
	for i := range 5 {
		ids[i] = state.RowData[vp+i].ID()
		nums[i], hasNum[i] = rowNumber(state, vp+i)
	}
	state.Clean()

	// Scroll region up one row.
	feedStr(st, "\r\n5")
	state.Update(tm)
	if state.Dirty == DirtyFalse {
		t.Fatalf("Dirty = DirtyFalse, want non-false")
	}

	for i := range 5 {
		row := &state.RowData[vp+i]
		newNum, ok := rowNumber(state, vp+i)
		wantNum := i + 1
		if i == 0 {
			wantNum = 0
		}
		if !ok || newNum != wantNum {
			t.Fatalf("row %d number = (%d, %v), want %d", i, newNum, ok, wantNum)
		}
		if ids[i] == row.ID() && !row.Dirty {
			if !hasNum[i] || nums[i] != newNum {
				t.Fatalf("row %d unchanged id & clean but content changed: %d -> %d", i, nums[i], newNum)
			}
		}
		if !hasNum[i] || nums[i] != newNum {
			if !row.Dirty {
				t.Fatalf("row %d content changed but not dirty", i)
			}
		}
	}

	// Rotating rows in place invalidates the page serial, so no ID survives.
	for i := range 5 {
		if ids[i] == state.RowData[vp+i].ID() {
			t.Fatalf("row %d id unexpectedly survived in-place rotation", i)
		}
	}
}

// zig: terminal/render.zig: overscan cursor in overscan row
func TestOverscanCursorInOverscanRow(t *testing.T) {
	tm := newTermScrollback(t, 10, 10, 1_000_000)
	writeNumberedLines(tm, 50)

	state := New()
	state.OverscanRequest = Overscan{Below: 2}

	tm.ScrollDelta(-1)
	state.Update(tm)
	if state.Overscan.Below != 1 {
		t.Fatalf("Overscan.Below = %d, want 1", state.Overscan.Below)
	}
	if state.Cursor.Viewport != nil {
		t.Fatalf("Cursor.Viewport = %+v, want nil", state.Cursor.Viewport)
	}

	tm.ScrollBottom()
	state.Update(tm)
	if state.Cursor.Viewport == nil || state.Cursor.Viewport.Y != state.Rows-1 || state.Cursor.Viewport.X != 0 {
		t.Fatalf("Cursor.Viewport = %+v, want (0, %d)", state.Cursor.Viewport, state.Rows-1)
	}
}

// zig: terminal/render.zig: overscan selection on overscan rows
func TestOverscanSelectionOnOverscanRows(t *testing.T) {
	tm := newTermScrollback(t, 10, 10, 1_000_000)
	writeNumberedLines(tm, 50)

	sc := tm.Screens.Active()
	p0, _ := sc.Pages.Pin(point.Active.At(0, 8))
	p1, _ := sc.Pages.Pin(point.Active.At(2, 9))
	sel := screen.NewSelection(p0, p1, false)
	sc.Select(&sel)

	state := New()
	state.OverscanRequest = Overscan{Below: 2}

	tm.ScrollDelta(-1)
	state.Update(tm)
	if state.Overscan.Below != 1 {
		t.Fatalf("Overscan.Below = %d, want 1", state.Overscan.Below)
	}

	vp := state.ViewportStart()
	if r := &state.RowData[vp+state.Rows-1]; !r.HasSelection || r.Selection != [2]int{0, 9} {
		t.Fatalf("last viewport row selection = (%v, %v), want [0 9]", r.HasSelection, r.Selection)
	}
	if r := &state.RowData[vp+state.Rows]; !r.HasSelection || r.Selection != [2]int{0, 2} {
		t.Fatalf("overscan-below row selection = (%v, %v), want [0 2]", r.HasSelection, r.Selection)
	}
	if state.RowData[vp+state.Rows-2].HasSelection {
		t.Fatalf("row above selection unexpectedly selected")
	}
}
