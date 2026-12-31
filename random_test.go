package vtcore

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"testing"
)

var randomInput = []string{
	"a", "hello world ", "中", "日本", "🙂", "👨‍👩‍👧", "e\u0301", "❤\ufe0f", "❤\ufe0e", "\u200d", "\u0600", "한", "🇺🇸",
	"\r\n", "\r\n", "line\r\n", "\n", "\r", "\t", "\b", "\x1bM", "\x1b[H", "\x1b[3;5H", "\x1b[99;99H", "\x1b[2D",
	"\x1b[J", "\x1b[1J", "\x1b[2J", "\x1b[3J", "\x1b[22J", "\x1b[?J", "\x1b[?1J", "\x1b[?2J", "\x1b[K", "\x1b[1K", "\x1b[2K", "\x1b[?K", "\x1b[?1K",
	"\x1b[3X", "\x1b[3b", "\x1b[L", "\x1b[2M", "\x1b[2@", "\x1b[2P", "\x1b[S", "\x1b[2T", "\x1b#8",
	"\x1b[m", "\x1b[1;31m", "\x1b[44m", "\x1b[1\"q", "\x1b[0\"q", "\x1bV", "\x1bW",
	"\x1b[2;5r", "\x1b[r", "\x1b[?69h\x1b[2;10s", "\x1b[?69l", "\x1b7", "\x1b8", "\x1b[!p", "\x1bc",
	"\x1b[?7l", "\x1b[?7h", "\x1b[4h", "\x1b[4l", "\x1b[?1049h", "\x1b[?1049l", "\x1b[?2027h", "\x1b[?2027l",
	"\x1b]8;id=x;https://example.com\x1b\\li", "\x1b]8;;\x1b\\", "\x1b]133;A\x07$ ", "\x1b]133;B\x07", "\x1b]133;C\x07",
}

// After random input, a snapshot restores the same terminal, and a render state
// that is updated has the same rows as a new one: what changed was marked as
// dirty.
func TestRandomInputKeepsStatesConsistent(t *testing.T) {
	for seed := range uint64(400) {
		r := rand.New(rand.NewPCG(seed, 1))
		size := func() Size { return Size{Cols: 1 + r.IntN(40), Rows: 1 + r.IntN(12)} }
		s := size()
		o := DefaultOptions(s.Cols, s.Rows)
		o.ScrollbackBytes = -1 // restoring drops what is above the limit
		tm, err := New(o)
		if err != nil {
			t.Fatal(err)
		}
		state := NewRenderState()
		var log bytes.Buffer
		for range 25 {
			if r.IntN(8) == 0 {
				s := size()
				fmt.Fprintf(&log, " resize %d %d", s.Cols, s.Rows)
				if err := tm.Resize(s); err != nil {
					t.Fatal(err)
				}
			}
			var in []byte
			for range 1 + r.IntN(12) {
				in = append(in, randomInput[r.IntN(len(randomInput))]...)
			}
			fmt.Fprintf(&log, " %q", in)
			_, _ = tm.Write(in)

			state.Update(tm)
			state.Clean()
			fresh := NewRenderState()
			fresh.Update(tm)
			for y := range fresh.RowCount() {
				if got, want := renderedRow(state.Row(y)), renderedRow(fresh.Row(y)); got != want {
					t.Fatalf("seed %d: row %d is stale:\n%s\n%s\nafter%s", seed, y, got, want, log.String())
				}
			}

			var b bytes.Buffer
			if err := tm.EncodeSnapshot(&b); err != nil {
				t.Fatalf("seed %d: %v\nafter%s", seed, err, log.String())
			}
			restored, err := DecodeSnapshot(&b, DefaultSnapshotDecodeOptions())
			if err != nil {
				t.Fatalf("seed %d: %v\nafter%s", seed, err, log.String())
			}
			if got, want := restored.Text(All), tm.Text(All); got != want {
				t.Fatalf("seed %d: restored %q, not %q\nafter%s", seed, got, want, log.String())
			}
		}
	}
}

func renderedRow(r RenderRow) string {
	s := fmt.Sprint(r.Wrapped())
	for _, c := range r.Cells() {
		s += fmt.Sprintf("|%+v", c)
	}
	return s
}

// A wide character is erased as a whole or not at all, also if its cells have
// another protection.
func TestSelectiveEraseKeepsWideCharactersWhole(t *testing.T) {
	for _, c := range []struct {
		cols     int
		in, want string
	}{
		{2, "\x1b[?2027h\u0600\x1bV❤\ufe0f\x1b[?J", ""},
		{10, "\x1b[?2027h\u0600\x1bV日本\x1b[?2J", "  本"},
		{2, "\x1b[?2027h\x1bV\u0600\x1bW한\x1b[J", "\u0600한"},
	} {
		tm, err := New(DefaultOptions(c.cols, 2))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = tm.Write([]byte(c.in))
		if got := tm.Text(Viewport); trimRows(got) != c.want {
			t.Errorf("%q: %q, not %q", c.in, trimRows(got), c.want)
		}
		if err := tm.EncodeSnapshot(&bytes.Buffer{}); err != nil {
			t.Errorf("%q: %v", c.in, err)
		}
	}
}

func trimRows(s string) string { return string(bytes.TrimRight([]byte(s), "\n ")) }

// A row that is blank already but wraps must be drawn again if it does not
// anymore.
func TestClearingABlankWrappedRowMarksIt(t *testing.T) {
	tm, err := New(DefaultOptions(3, 5))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm.Write([]byte("hello world \x1b[?2J"))
	state := NewRenderState()
	state.Update(tm)
	if !state.Row(0).Wrapped() {
		t.Fatal("the row does not wrap")
	}
	state.Clean()
	_, _ = tm.Write([]byte("\x1b[1J"))
	state.Update(tm)
	if state.Row(0).Wrapped() || !state.Row(0).Dirty() {
		t.Errorf("wrapped %v, dirty %v", state.Row(0).Wrapped(), state.Row(0).Dirty())
	}
}
