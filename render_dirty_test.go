package vtcore

import (
	"bytes"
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

// promptKept is whether the prompt is still there after a resize.
func promptKept(t *testing.T, tm *Terminal) bool {
	t.Helper()
	eq(t, tm.Resize(Size{Cols: 24, Rows: 4}), nil)
	return strings.Contains(tm.Text(All), "$ ls -la")
}

// The option is for shells that do not say if they draw the prompt again.
func TestShellRedrawsPrompt(t *testing.T) {
	const prompt = "$ \x1b]133;B\x07ls -la"
	for _, c := range []struct {
		name, in string
		off, on  bool // whether the prompt is kept
	}{
		{"not said", "\x1b]133;A;cl=line\x07", true, false},
		{"redraw=0", "\x1b]133;A;redraw=0\x07", true, true},
		{"redraw=1", "\x1b]133;A;redraw=1\x07", false, false},
		// The last line of the prompt, which is all of it here.
		{"redraw=last", "\x1b]133;A;redraw=last\x07", false, false},
		{"redraw=0 before a reset", "\x1b]133;A;redraw=0\x07\x1bc\x1b]133;A\x07", true, false},
		{"redraw=1 before a reset", "\x1b]133;A;redraw=1\x07\x1bc\x1b]133;A\x07", true, false},
	} {
		for _, on := range []bool{false, true} {
			want := c.off
			if on {
				want = c.on
			}
			o := DefaultOptions(20, 4)
			o.ShellRedrawsPrompt = on
			tm, err := New(o)
			eq(t, err, nil)
			write(t, tm, c.in+prompt)
			if kept := promptKept(t, tm); kept != want {
				t.Errorf("%s, option %v: kept %v, want %v", c.name, on, kept, want)
			}
		}
	}
}

// A restored terminal goes on with the value of the snapshot. The option is what
// a full reset goes back to.
func TestShellRedrawsPromptAfterASnapshot(t *testing.T) {
	const prompt = "\x1b]133;A\x07$ \x1b]133;B\x07ls -la"
	decoders := map[string]func([]byte, SnapshotDecodeOptions) (*Terminal, error){
		"DecodeSnapshot": func(b []byte, o SnapshotDecodeOptions) (*Terminal, error) {
			return DecodeSnapshot(bytes.NewReader(b), o)
		},
		"SnapshotDecoder": func(b []byte, o SnapshotDecodeOptions) (*Terminal, error) {
			d := NewSnapshotDecoder(bytes.NewReader(b))
			tm, err := d.Ready(o)
			for p := (*SnapshotProgress)(nil); err == nil; {
				if p, err = d.Next(tm); p == nil {
					break
				}
			}
			return tm, err
		},
	}
	for name, decode := range decoders {
		for _, before := range []bool{false, true} {
			for _, after := range []bool{false, true} {
				o := DefaultOptions(20, 4)
				o.ShellRedrawsPrompt = before
				tm, err := New(o)
				eq(t, err, nil)
				write(t, tm, prompt)
				var b bytes.Buffer
				eq(t, tm.EncodeSnapshot(&b), nil)

				do := DefaultSnapshotDecodeOptions()
				do.ShellRedrawsPrompt = after
				for _, reset := range []bool{false, true} {
					tm, err := decode(b.Bytes(), do)
					eq(t, err, nil)
					want := !before
					if reset {
						write(t, tm, "\x1bc"+prompt)
						want = !after
					}
					if kept := promptKept(t, tm); kept != want {
						t.Errorf("%s, option %v then %v, reset %v: kept %v, want %v", name, before, after, reset, kept, want)
					}
				}
			}
		}
	}
}
