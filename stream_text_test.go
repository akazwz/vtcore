package vtcore

import (
	"bytes"
	"math/rand/v2"
	"testing"

	"github.com/akazwz/vtcore/internal/stream"
)

// plainHandler hides the Text of a handler, so that the stream prints each run
// and executes each control character itself.
type plainHandler struct{ stream.Handler }

// textPieces are output that Text handles, and what is around it.
var textPieces = []string{
	"abc", "hello world ", "0123456789abcdefghijklmnopqrstuvwxyz", " ", "~\x7f",
	"\r\n", "\n", "\r", "\b", "\t", "\x07", "\x0e", "\x0f", "\x05", "\x0b", "\x0c",
	"\x00", "\x10", "\x1f", "\x18", "\x1a",
	"中文", "é", "é", "\U0001F600", "\xe4\xb8", "\xff",
	"\x1b[31m", "\x1b[0m", "\x1b[1;44m", "\x1b[7m", "\x1b[1;5H", "\x1b[H", "\x1b[2J", "\x1b[K", "\x1b[1K",
	"\x1b[4h", "\x1b[4l", "\x1b[?7l", "\x1b[?7h", "\x1b[20h", "\x1b[20l", "\x1b[?6h", "\x1b[?6l",
	"\x1b(0", "\x1b(B", "\x1b)0", "\x1bN", "\x1bn", "\x1b(A",
	"\x1b]8;;http://example.com\x07", "\x1b]8;;\x1b\\", "\x1b]133;A\x07", "\x1b]133;C\x07",
	"\x1b[3;5r", "\x1b[r", "\x1b[?69h\x1b[3;12s", "\x1b[?69l", "\x1b[s", "\x1b[u", "\x1b7", "\x1b8",
	"\x1b[?1049h", "\x1b[?1049l", "\x1b[3@", "\x1b[2P", "\x1b[5X", "\x1b[2L", "\x1b[M",
	"\x1bD", "\x1bM", "\x1bE", "\x1b[3S", "\x1b[T", "\x1b[1\"q", "\x1bV", "\x1bW", "\x1b[2$~",
}

func TestTextIsTheSameAsEachRunAndControl(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x7E47, 1))
	for _, size := range [][2]int{{80, 24}, {20, 6}, {7, 3}, {1, 2}} {
		for range 12 {
			var effects [2][]string
			terms := [2]*Terminal{}
			for i := range terms {
				o := DefaultOptions(size[0], size[1])
				o.ScrollbackBytes = 64 * 1024
				o.ContinuationMaxBytes = 4096
				o.Events.Reply = func(b []byte) { effects[i] = append(effects[i], "reply "+string(b)) }
				o.Events.Bell = func() { effects[i] = append(effects[i], "bell") }
				tm, err := New(o)
				if err != nil {
					t.Fatal(err)
				}
				terms[i] = tm
			}
			plain := terms[1]
			plain.stream = stream.New(plainHandler{plain.handler}, stream.Options{ContinuationMaxBytes: 4096})

			var out []byte
			for range 400 {
				out = append(out, textPieces[rng.IntN(len(textPieces))]...)
			}
			for len(out) > 0 {
				n := min(1+rng.IntN(300), len(out))
				for _, tm := range terms {
					_, _ = tm.Write(out[:n])
				}
				out = out[n:]

				var snaps [2]bytes.Buffer
				for i, tm := range terms {
					if err := tm.EncodeSnapshot(&snaps[i]); err != nil {
						t.Fatal(err)
					}
				}
				if !bytes.Equal(snaps[0].Bytes(), snaps[1].Bytes()) {
					t.Fatalf("%v: the snapshots differ\ntext:  %q\nplain: %q", size, terms[0].Text(All), terms[1].Text(All))
				}
			}
			if len(effects[0]) != len(effects[1]) {
				t.Fatalf("effects %q, want %q", effects[0], effects[1])
			}
			for i := range effects[0] {
				if effects[0][i] != effects[1][i] {
					t.Fatalf("effects %q, want %q", effects[0], effects[1])
				}
			}
		}
	}
}

// lineChars are what lines consist of, besides ASCII: mostly wide characters
// that are printed in the same loop, and what has to stop it.
var lineChars = []string{
	"中", "文", "一", "鿿", "日", "ひ", "ゖ", "カ", "ー", "、", "。", "，", "！", "｠", "《",
	"中", "文", "国", "語", "テ", "ス", "ト", "字", "符", "宽", "度", "测", "试", "行", "列",
	"\u3000", "\u302a", "\u3099", "\u3030", "\u303d", "\u3297", "\uac00", "\u1100", "\u4dff", "\ua000", "\uff61", "\uff00",
	"é", "e\u0301", "\u0301", "\u200d", "\ufe0f", "\ufe0e", "\U0001F600", "👨\u200d👩", "│", "█", "\u0600", "\u0085", "\u0bbf",
	"\x80", "\xe4", "\xe4\xb8", "\xe0\x80\x80", "\xed\xa0\x80", "\xe4\xb8a", "\xff", "\xf0\x9f",
}

// Lines that follow each other are printed in one loop, if nothing is in the
// way. That must be what each character does, whatever is.
func TestLinesAreTheSameAsEachRunAndControl(t *testing.T) {
	states := []string{"", "\x1b[31m", "\x1b[44m", "\x1b[1\"q", "\x1b[4h", "\x1b[20h", "\x1b[?7l", "\x1b[?6h", "\x1b(0", "\x1bn",
		"\x1b[2;4r\x1b[9;1H", "\x1b[1;3r\x1b[9;1H", "\x1b[?69h\x1b[3;12s\x1b[9;1H", "\x1b]8;;http://example.com\x07",
		"\x1b]133;A\x07", "\x1b]133;B\x07", "\x1b]133;C\x07", "\x1b[?1049h", "\x1b[1$}", "\x1bN", "\x1b[3;5H", "\x1b[?2027h", "\x1b[?2027h\x1b[42m"}
	ends := []string{"\r\n", "\r\n", "\r\n", "\r\n", "\r\n", "\n", "\r", "", "\t\r\n", "\r\r\n", "\x1b[m\r\n", "é\r\n", "\x1b[3b\r\n"}
	rng := rand.New(rand.NewPCG(0x11E5, 1))
	const rows = 6
	for k := range 8 * len(states) {
		state := states[k%len(states)]
		cols := []int{20, 21, 1, 2, 7, 20, 40, 81}[k/len(states)]
		{
			var terms [2]*Terminal
			for i := range terms {
				o := DefaultOptions(cols, rows)
				o.ContinuationMaxBytes = 4096
				tm, err := New(o)
				if err != nil {
					t.Fatal(err)
				}
				terms[i] = tm
			}
			terms[1].stream = stream.New(plainHandler{terms[1].handler}, stream.Options{ContinuationMaxBytes: 4096})

			out := []byte("\r\n\r\n\r\n\r\n\r\n\r\n\r\n" + state)
			for range 60 {
				// Often as long as a row, or almost.
				n := rng.IntN(2*cols + 2)
				if rng.IntN(3) == 0 {
					n = cols - 1 + rng.IntN(3)
				}
				// A third of the lines has only ASCII, and one mostly what can
				// be printed at once.
				kind := rng.IntN(3)
				for range n {
					switch {
					case kind == 0 || rng.IntN(3) == 0:
						out = append(out, byte(0x20+rng.IntN(0x60)))
					case kind == 1 && rng.IntN(20) != 0:
						out = append(out, lineChars[rng.IntN(30)]...)
					default:
						out = append(out, lineChars[rng.IntN(len(lineChars))]...)
					}
				}
				out = append(out, ends[rng.IntN(len(ends))]...)
			}
			for len(out) > 0 {
				n := min(1+rng.IntN(900), len(out))
				var snaps [2]bytes.Buffer
				for i, tm := range terms {
					_, _ = tm.Write(out[:n])
					if err := tm.EncodeSnapshot(&snaps[i]); err != nil {
						t.Fatal(err)
					}
				}
				if !bytes.Equal(snaps[0].Bytes(), snaps[1].Bytes()) {
					t.Fatalf("%q: the snapshots differ\nlines: %q\nplain: %q", state, terms[0].Text(All), terms[1].Text(All))
				}
				out = out[n:]
			}
		}
	}
}
