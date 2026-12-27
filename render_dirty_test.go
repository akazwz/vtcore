package vtcore

import (
	"strings"
	"testing"
)

// A frame drawn between two writes must not hide what the second one changes:
// the state that is updated for each write is the same as a new one.
func TestRenderStateSeesEveryChange(t *testing.T) {
	for _, c := range []struct{ name, before, after string }{
		{"combining mark", "cafe", "\u0301"},
		{"combining mark after a wide character", "中", "\u0301"},
		{"combining mark in the last column", "0123456789", "\u0301"},
		{"variation selector", "\u2764", "\ufe0f"},
		{"spacer head, wide character overwritten", "012345678中\r", "x"},
		{"spacer head, tail overwritten", "012345678中\r\x1b[C", "x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tm, err := New(DefaultOptions(10, 4))
			eq(t, err, nil)
			got := NewRenderState()
			write(t, tm, c.before)
			got.Update(tm)
			got.Clean()
			write(t, tm, c.after)
			got.Update(tm)
			want := NewRenderState()
			want.Update(tm)
			for y := range want.Rows() {
				g, w := got.Row(y), want.Row(y)
				for x := range w.Len() {
					if g.Cell(x) != w.Cell(x) {
						t.Errorf("cell %d,%d: %+v, want %+v", x, y, g.Cell(x), w.Cell(x))
					}
				}
			}
		})
	}
}

// A resize clears the prompt only if the shell said that it draws it again,
// and a full reset forgets that it did.
func TestResizeKeepsThePromptOfAPlainShell(t *testing.T) {
	const prompt = "$ \x1b]133;B\x07ls -la"
	for _, c := range []struct {
		name, in string
		kept     bool
	}{
		{"plain", "\x1b]133;A\x07" + prompt, true},
		{"after a reset", "\x1bc\x1b]133;A\x07" + prompt, true},
		{"redraws", "\x1b]133;A;redraw=1\x07" + prompt, false},
		{"redrew before a reset", "\x1b]133;A;redraw=1\x07\x1bc\x1b]133;A\x07" + prompt, true},
	} {
		tm, err := New(DefaultOptions(20, 4))
		eq(t, err, nil)
		write(t, tm, c.in)
		eq(t, tm.Resize(Size{Cols: 24, Rows: 4}), nil)
		if kept := strings.Contains(tm.Text(All), "$ ls -la"); kept != c.kept {
			t.Errorf("%s: kept %v, want %v: %q", c.name, kept, c.kept, tm.Text(All))
		}
	}
}
