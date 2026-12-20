package vtcore

import (
	"fmt"
	"io"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
)

func init() { page.SlowChecks = true }

var _ io.Writer = (*Terminal)(nil)

func eq(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// open returns a terminal with a long scrollback.
func open(t *testing.T, cols, rows int) *Terminal {
	t.Helper()
	return openWith(t, cols, rows, Events{})
}

func openWith(t *testing.T, cols, rows int, e Events) *Terminal {
	t.Helper()
	o := DefaultOptions(cols, rows)
	o.ScrollbackBytes = -1
	o.Events = e
	tm, err := New(o)
	eq(t, err, nil)
	return tm
}

func write(t *testing.T, tm *Terminal, list ...string) {
	t.Helper()
	for _, s := range list {
		n, err := tm.Write([]byte(s))
		eq(t, err, nil)
		eq(t, n, len(s))
	}
}

func resize(t *testing.T, tm *Terminal, cols, rows int) {
	t.Helper()
	eq(t, tm.Resize(Size{Cols: cols, Rows: rows}), nil)
}

func lines(tm *Terminal, a Area) (list []string) {
	for _, r := range tm.Rows(a) {
		list = append(list, r.Text())
	}
	return list
}

func cells(tm *Terminal, y int) (list []Cell) {
	for i, r := range tm.Rows(Active) {
		if i == y {
			for _, c := range r.Cells() {
				list = append(list, c)
			}
		}
	}
	return list
}

func TestNew(t *testing.T) {
	for _, s := range []Size{{}, {Cols: 1}, {Rows: 1}, {Cols: 65536, Rows: 1}, {Cols: 1, Rows: 65536}, {Cols: -1, Rows: 1}, {Cols: 1, Rows: 1, CellWidth: -1}} {
		_, err := New(Options{Size: s})
		eq(t, err, ErrInvalidSize)
	}
	tm, err := New(Options{Size: Size{Cols: 1, Rows: 1}})
	eq(t, err, nil)
	write(t, tm, "a\r\nb")
	eq(t, lines(tm, All), []string{"b"})
	eq(t, tm.Size(), Size{Cols: 1, Rows: 1})
}

// The application names the terminal: programs that ask (XTVERSION) are told
// its name, not the library's.
func TestReplyNamesTheApplication(t *testing.T) {
	out := ""
	o := DefaultOptions(80, 24)
	o.Name = "myterm 0.1.0"
	o.Events = Events{Reply: func(b []byte) { out += string(b) }}
	tm, err := New(o)
	eq(t, err, nil)
	write(t, tm, "\x1b[>q")
	eq(t, out, "\x1bP>|myterm 0.1.0\x1b\\")
}

func TestReply(t *testing.T) {
	out := ""
	tm := openWith(t, 80, 24, Events{Reply: func(b []byte) { out += string(b) }})
	for _, c := range [][2]string{
		{"\x1b[6n", "\x1b[1;1R"},
		{"ab\x1b[6n", "\x1b[1;3R"},
		{"\x1b[5n", "\x1b[0n"},
		{"\x1b[c", "\x1b[?62;22c"},
		{"\x1b[?2026$p", "\x1b[?2026;2$y"},
		{"\x1b[>q", "\x1bP>|vtcore\x1b\\"},
		{"\x1b[18t", "\x1b[8;24;80t"},
		// Not supported by the public interface.
		{"\x1b_Ga=q,i=1,s=1,v=1,f=24;AAAA\x1b\\", ""},
		{"\x1b_25a1;s\x1b\\", ""},
		{"\x1b]52;c;?\x1b\\", ""},
		{"\x1b]5522;type=read\x1b\\", "\x1b]5522;type=read:status=EPERM\x1b\\"},
		{"\x1b]72;t=q\x1b\\", ""},
	} {
		out = ""
		write(t, tm, c[0])
		eq(t, out, c[1])
	}

	// A resize is reported.
	out = ""
	write(t, tm, "\x1b[?2048h")
	eq(t, out, "\x1b[48;24;80;0;0t")
	out = ""
	eq(t, tm.Resize(Size{100, 30, 8, 16}), nil)
	eq(t, out, "\x1b[48;30;100;480;800t")
	eq(t, tm.Size(), Size{100, 30, 8, 16})
	out = ""
	for _, s := range []Size{{100, 30, 0, 16}, {100, 30, 8, 0}, {100, 30, 0, 0}} {
		eq(t, tm.Resize(s), nil)
	}
	eq(t, out, "")
	eq(t, tm.Resize(Size{100, 30, 8, 16}), nil)
	eq(t, tm.Resize(Size{Cols: 0, Rows: 1}), ErrInvalidSize)
	eq(t, tm.Size(), Size{100, 30, 8, 16})
}

func TestEvents(t *testing.T) {
	var list []string
	var tm *Terminal
	add := func(format string, args ...any) { list = append(list, fmt.Sprintf(format, args...)) }
	tm = openWith(t, 80, 24, Events{
		Bell:          func() { add("bell") },
		Title:         func(s string) { add("title %s %s", s, tm.Title()) },
		Pwd:           func(s string) { add("pwd %s %s", s, tm.Pwd()) },
		Notification:  func(title, body string) { add("notification %s %s", title, body) },
		ResizeRequest: func(cols, rows int) { add("resize %d %d", cols, rows) },
		Hold:          func(v bool) { add("hold %v %s", v, tm.Text(Active)) },
		Reset:         func() { add("reset %q", tm.Title()) },
	})
	write(t, tm, "\x07\x1b]2;a\x07\x1b]7;file:///\x07\x1b]777;notify;x;y\x07\x1b[8;3;4t", "1\x1b[?2026h2\x1b[?2026l\x1bc")
	eq(t, list, []string{
		"bell", "title a a", "pwd file:/// file:///", "notification x y", "resize 4 3", "hold true 1", "hold false 12",
		`reset ""`,
	})

	// None have to be set.
	write(t, open(t, 80, 24), "\x07\x1b]2;a\x07\x1b]7;file:///\x07\x1b]777;notify;x;y\x07\x1b[8;3;4t\x1b[?2026h\x1bc\x1b[6n")
}

func TestProgressAndCommandEvents(t *testing.T) {
	var list []string
	add := func(format string, args ...any) { list = append(list, fmt.Sprintf(format, args...)) }
	tm := openWith(t, 80, 24, Events{
		Progress: func(p Progress) { add("progress %d %d %v", p.State, p.Percent, p.HasPercent) },
		Command: func(c CommandStep) {
			add("command %d %q %d %v", c.Kind, c.Command, c.ExitCode, c.HasExitCode)
		},
	})
	write(t, tm,
		"\x1b]9;4;1;40\x07\x1b]9;4;3\x07\x1b]9;4;2;10\x07\x1b]9;4;4;70\x07\x1b]9;4;0\x07",
		"\x1b]133;A\x07$ \x1b]133;B\x07false\x1b]133;C\x07\r\n\x1b]133;D;1\x07",
		"\x1b]133;D\x07",
		"\x1b]9;4;1;5\x07\x1bc",
	)
	eq(t, list, []string{
		"progress 1 40 true", "progress 3 0 false", "progress 2 10 true", "progress 4 70 true",
		"progress 0 0 false",
		`command 1 "" 0 false`, `command 2 "" 0 false`, `command 3 "" 0 false`,
		`command 4 "" 1 true`, `command 4 "" 0 false`,
		"progress 1 5 true", "progress 0 0 false",
	})
}

func TestProgramStatusEvents(t *testing.T) {
	var list []string
	var replies []string
	tm := openWith(t, 80, 24, Events{
		Reply: func(b []byte) { replies = append(replies, string(b)) },
		ProgramStatus: func(s ProgramStatus) {
			list = append(list, fmt.Sprintf("%d %q %q %d %d %v %q %q",
				s.State, s.ID, s.App, s.Kind, s.Progress, s.HasProgress, s.Title, s.Msg))
		},
	})
	write(t, tm,
		// Asked for support, then for the device attributes: the answers in that order.
		"\x1b]7501;?\x1b\\\x1b[c",
		// "UnVubmluZw==" is "Running", "V29ya2Vy" is "Worker".
		"\x1b]7501;state=working:app=claude-code:progress=40:msg=UnVubmluZw==\x07",
		"\x1b]7501;state=blocked:kind=permission:id=a/b:title=V29ya2Vy\x07",
		"\x1b]7501;state=done:kind=question:progress=3\x07",
		// Not a state, a control character in the text, a bad id: dropped whole.
		"\x1b]7501;state=sleeping\x07\x1b]7501;state=done:msg=YQpi\x07\x1b]7501;state=idle:id=a//b\x07",
		"\x1b]7501;state=clear:id=a\x07",
		"\x1bc",
	)
	eq(t, list, []string{
		`1 "" "claude-code" 0 40 true "" "Running"`,
		`3 "a/b" "" 1 0 false "Worker" ""`,
		`2 "" "" 0 0 false "" ""`,
		`5 "a" "" 0 0 false "" ""`,
		`5 "" "" 0 0 false "" ""`,
	})
	if len(replies) < 2 || !strings.HasPrefix(replies[0], "\x1b]7501;?") || !strings.HasPrefix(replies[1], "\x1b[?") {
		t.Fatalf("replies %q", replies)
	}
}

func TestReentrant(t *testing.T) {
	var tm *Terminal
	for _, f := range []func(){func() { tm.Write(nil) }, func() { tm.Resize(Size{Cols: 1, Rows: 1}) }} {
		tm = openWith(t, 80, 24, Events{Bell: f})
		func() {
			defer func() { eq(t, recover(), "vtcore: terminal changed by an event") }()
			tm.Write([]byte("\x07"))
		}()
		write(t, tm, "a")
		eq(t, tm.Text(Active), "a")
	}
}

func TestCells(t *testing.T) {
	tm := open(t, 6, 2)
	write(t, tm, "\x1b[1;4:3;31;48;2;1;2;3;58;5;9ma\x1b[0mé\x1b]8;id=x;http://a\x07中\x1b]8;;\x07\x1b[44m\x1b[K")
	red := Style{
		Fg: Color{Kind: ColorPalette, Index: 1}, Bg: Color{Kind: ColorRGB, RGB: RGB{1, 2, 3}},
		Underline: UnderlineCurly, UnderlineColor: Color{Kind: ColorPalette, Index: 9}, Bold: true,
	}
	blue := Cell{Width: 1, Style: Style{Bg: Color{Kind: ColorPalette, Index: 4}}}
	eq(t, cells(tm, 0), []Cell{
		{Text: "a", Width: 1, Style: red},
		{Text: "é", Width: 1},
		{Text: "中", Width: 2, Link: "http://a", LinkID: "x"},
		{Link: "http://a", LinkID: "x"},
		blue, blue,
	})
	eq(t, tm.Cursor(), Cursor{X: 4, Visible: true, Style: blue.Style})

	write(t, tm, "\x1b[m\x1b[2;1He\u0301\x1b[2;3;5;7;8;9;53;21mx\x1b[?25l\x1b[5 q")
	c := cells(tm, 1)
	eq(t, c[0], Cell{Text: "e\u0301", Width: 1})
	eq(t, c[1], Cell{Text: "x", Width: 1, Style: Style{
		Underline: UnderlineDouble, Faint: true, Italic: true, Blink: true, Inverse: true, Invisible: true,
		Strikethrough: true, Overline: true,
	}})
	eq(t, tm.Cursor().Shape, CursorBar)
	eq(t, tm.Cursor().Visible, false)
	eq(t, tm.Cursor().Blinking, true)
	write(t, tm, "\x1b[4 q")
	eq(t, tm.Cursor().Shape, CursorUnderline)
}

func TestStop(t *testing.T) {
	tm := open(t, 2, 3)
	for y, r := range tm.Rows(Active) {
		for x := range r.Cells() {
			eq(t, x, 0)
			break
		}
		eq(t, y, 0)
		break
	}
}

func TestState(t *testing.T) {
	tm := open(t, 80, 24)
	_, ok := tm.Foreground()
	eq(t, ok, false)
	write(t, tm, "\x1b]10;#010203\x07\x1b]11;#040506\x07\x1b]12;#070809\x07\x1b]4;7;#0a0b0c\x07")
	fg, _ := tm.Foreground()
	bg, _ := tm.Background()
	c, _ := tm.CursorColor()
	eq(t, []RGB{fg, bg, c, tm.Palette()[7]}, []RGB{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}, {10, 11, 12}})

	for _, m := range []struct {
		n       int
		ansi    bool
		set, ok bool
	}{{7, false, true, true}, {4, true, false, true}, {7, true, false, false}, {-1, false, false, false}, {65536 + 7, false, false, false}} {
		set, ok := tm.Mode(m.n, m.ansi)
		eq(t, []bool{set, ok}, []bool{m.set, m.ok})
	}
	write(t, tm, "\x1b[4h\x1b[?3l")
	set, _ := tm.Mode(4, true)
	eq(t, set, true)
}

// The rest are sessions with many features together.

func TestAltScreen(t *testing.T) {
	tm := open(t, 10, 3)
	write(t, tm, "one\r\ntwo\r\nthree\r\nfour\x1b[2;3H")
	before := tm.Cursor()
	main := lines(tm, All)
	eq(t, main, []string{"one", "two", "three", "four"})

	write(t, tm, "\x1b[?1049h\x1b[31mfull\x1b[3;1Hscreen\r\nx")
	eq(t, tm.AltScreen(), true)
	// It has no scrollback, and what was written scrolled away.
	eq(t, lines(tm, All), []string{"  full", "screen", "x"})
	eq(t, len(lines(tm, Scrollback)), 0)

	// The size of both changes.
	resize(t, tm, 12, 3)
	write(t, tm, "\x1b[?1049l")
	eq(t, tm.AltScreen(), false)
	eq(t, lines(tm, All), main)
	eq(t, tm.Cursor(), before)
}

func TestRegion(t *testing.T) {
	tm := open(t, 10, 5)
	write(t, tm, "top\r\n1\r\n2\r\n3\r\nbottom", "\x1b[2;4r\x1b[4;1H\n4")
	eq(t, lines(tm, All), []string{"top", "2", "3", "4", "bottom"})
	write(t, tm, "\x1b[2;1H\x1bM0")
	eq(t, lines(tm, All), []string{"top", "0", "2", "3", "bottom"})
	write(t, tm, "\x1b[3;1H\x1b[2L")
	eq(t, lines(tm, All), []string{"top", "0", "", "", "bottom"})

	// The cursor is relative to the region in origin mode.
	write(t, tm, "\x1b[?6h\x1b[2;1Hx\x1b[99;1Hy\x1b[?6l\x1b[r\x1b[5;1H\n")
	eq(t, lines(tm, All), []string{"top", "0", "x", "y", "bottom", ""})
	eq(t, lines(tm, Scrollback), []string{"top"})

	// Left and right margins.
	write(t, tm, "\x1b[2J\x1b[H", "abcde\r\nfghij\r\nklmno", "\x1b[?69h\x1b[2;4s\x1b[1;2H\x1b[M")
	eq(t, lines(tm, Active)[:3], []string{"aghie", "flmnj", "k   o"})
}

func TestWide(t *testing.T) {
	tm := open(t, 5, 3)
	// A wide character that does not fit, and one that is overwritten.
	write(t, tm, "中文字a")
	eq(t, lines(tm, Active), []string{"中文", "字a", ""})
	eq(t, tm.Text(Active), "中文字a")
	c := cells(tm, 0)
	eq(t, []int{c[0].Width, c[1].Width, c[4].Width}, []int{2, 0, 0})
	write(t, tm, "\x1b[1;2Hx\x1b[2;1H")
	eq(t, lines(tm, Active), []string{" x文", "字a", ""})
	write(t, tm, "\x1b[1;4Hy")
	eq(t, lines(tm, Active), []string{" x y", "字a", ""})

	// Clusters only with the mode.
	const family = "\U0001F468\u200d\U0001F469\u200d\U0001F467"
	write(t, tm, "\x1bc\x1b[?2027h", family, "|")
	eq(t, tm.Cursor().X, 3)
	eq(t, cells(tm, 0)[0], Cell{Text: family, Width: 2})
}

func TestWrap(t *testing.T) {
	tm := open(t, 5, 4)
	write(t, tm, "12345")
	eq(t, tm.Cursor().PendingWrap, true)
	eq(t, tm.Cursor().X, 4)
	write(t, tm, "6\r\nab")
	eq(t, lines(tm, Active), []string{"12345", "6", "ab", ""})
	eq(t, tm.Text(Active), "123456\nab")
	write(t, tm, "\x1b[?7l\x1b[4;1Habcdefgh")
	eq(t, lines(tm, Active)[3], "abcdh")
}

func TestResize(t *testing.T) {
	tm := open(t, 10, 4)
	write(t, tm, "0123456789abc\r\n中文中文中文\r\n$ ")
	for _, c := range []struct {
		cols, rows int
		want       []string
	}{
		{5, 4, []string{"01234", "56789", "abc", "中文", "中文", "中文", "$ "}},
		{4, 6, []string{"0123", "4567", "89ab", "c", "中文", "中文", "中文", "$ "}},
		{20, 6, []string{"0123456789abc", "中文中文中文", "$ ", "", "", ""}},
		{3, 2, []string{"012", "345", "678", "9ab", "c", "中", "文", "中", "文", "中", "文", "$ "}},
		{10, 4, []string{"0123456789", "abc", "中文中文中", "文", "$ "}},
	} {
		resize(t, tm, c.cols, c.rows)
		eq(t, lines(tm, All), c.want)
		eq(t, tm.Text(All), "0123456789abc\n中文中文中文\n$ ")
		// The cursor stays after the prompt.
		eq(t, tm.Cursor().X, min(2, c.cols-1))
		eq(t, lines(tm, Active)[tm.Cursor().Y], "$ ")
	}
}

func TestViewport(t *testing.T) {
	tm := open(t, 3, 2)
	write(t, tm, "1\r\n2\r\n3\r\n4")
	eq(t, lines(tm, Viewport), []string{"3", "4"})
	tm.Scroll(-1)
	eq(t, lines(tm, Viewport), []string{"2", "3"})
	tm.ScrollTop()
	eq(t, lines(tm, Viewport), []string{"1", "2"})
	// Output does not move it.
	write(t, tm, "\r\n5")
	eq(t, lines(tm, Viewport), []string{"1", "2"})
	eq(t, lines(tm, Active), []string{"4", "5"})
	tm.ScrollBottom()
	eq(t, lines(tm, Viewport), []string{"4", "5"})
	eq(t, lines(tm, Scrollback), []string{"1", "2", "3"})
}

// session is input with control sequences and characters that can be split.
const session = "plain é中\U0001F600e\u0301\r\n\x1b[1;38;2;1;2;3mstyle\x1b[0m\t\x1b]2;title\x1b\\" +
	"\x1b]8;id=a;http://a/\x07link\x1b]8;;\x07\r\n\x1b[2;4r\x1b[4;1H\n\nregion\x1b[r" +
	"\x1b[?2027h\U0001F468\u200d\U0001F469\x1b[?2027l\xff\xe4\xb8\x1b[6n\x1b[c" +
	"\x1bP$qm\x1b\\\x1b_Gq\x1b\\\x1b[?1049h\x1b[Halt 中文\x1b[2K\x1b[5b\x1b[?1049l" +
	"\x1b]10;?\x07\x1b(0lqk\x1b(B\x1b[10X\x1b[3Pend\x1b[5;70Hwrapped line of text 中文 here\x1b7\x1b[H\x1b8!"

// record feeds input and returns everything that can be seen.
func record(t *testing.T, chunks [][]byte) (out []any) {
	t.Helper()
	replies := ""
	tm := openWith(t, 80, 6, Events{Reply: func(b []byte) { replies += string(b) }})
	for _, c := range chunks {
		if _, err := tm.Write(c); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range tm.Rows(All) {
		out = append(out, r.Wrapped())
		for _, c := range r.Cells() {
			out = append(out, c)
		}
	}
	return append(out, tm.Cursor(), tm.Title(), tm.AltScreen(), replies)
}

// TestChunks writes the same in all ways.
func TestChunks(t *testing.T) {
	in := []byte(strings.Repeat(session, 2))
	want := record(t, [][]byte{in})
	if n := len(want); n < 8*81 {
		t.Fatalf("only %d values", n)
	}
	var bytes [][]byte
	for i := range in {
		bytes = append(bytes, in[i:i+1])
		eq(t, record(t, [][]byte{in[:i], in[i:]}), want)
	}
	eq(t, record(t, bytes), want)

	r := rand.New(rand.NewPCG(1, 2))
	for range 50 {
		var chunks [][]byte
		for rest := in; len(rest) > 0; {
			n := 1 + r.IntN(min(len(rest), 40))
			chunks = append(chunks, rest[:n])
			rest = rest[n:]
		}
		eq(t, record(t, chunks), want)
	}
}

// TestRandom writes random sequences and resizes, with all checks.
func TestRandom(t *testing.T) {
	parts := []string{
		"a", "中", "\U0001F600", "e\u0301", "\r", "\n", "\t", "\b", "\x1b[%dA", "\x1b[%dB", "\x1b[%dC", "\x1b[%dD",
		"\x1b[%d;%dH", "\x1b[%dJ", "\x1b[%dK", "\x1b[%dL", "\x1b[%dM", "\x1b[%d@", "\x1b[%dP", "\x1b[%dX", "\x1b[%dS",
		"\x1b[%dT", "\x1b[%d;%dr", "\x1b[?69h\x1b[%d;%ds", "\x1b[?69l", "\x1bM", "\x1bD", "\x1b7", "\x1b8", "\x1b[%db",
		"\x1b[3%dm", "\x1b[4%dm", "\x1b[m", "\x1b[?1049h", "\x1b[?1049l", "\x1b[?2027h", "\x1b[?2027l", "\x1b[4h", "\x1b[4l",
		"\x1b[?7l", "\x1b[?7h", "\x1b[?6h", "\x1b[?6l", "\x1b]8;;http://%d\x07", "\x1b]8;;\x07", "\x1b#8", "\x1b[!p", "\x1bc",
		"\x1b]133;A\x07", "\x1b]133;B\x07", "\x1b]133;C\x07", "\x1b[22J", "\x1b['}", "\x1b['~", "\x1b6", "\x1b9", "\x1b[?45h",
		"abcdefghijklmnop", "中文字中文字中文字",
	}
	for seed := range uint64(20) {
		r := rand.New(rand.NewPCG(seed, 0))
		tm := open(t, 1+r.IntN(20), 1+r.IntN(8))
		for range 400 {
			if r.IntN(40) == 0 {
				resize(t, tm, 1+r.IntN(30), 1+r.IntN(10))
				continue
			}
			p := parts[r.IntN(len(parts))]
			args := []any{r.IntN(8), r.IntN(12)}
			write(t, tm, fmt.Sprintf(p, args[:strings.Count(p, "%")]...))
		}
		c, s := tm.Cursor(), tm.Size()
		if c.X < 0 || c.X >= s.Cols || c.Y < 0 || c.Y >= s.Rows || len(lines(tm, Active)) != s.Rows {
			t.Fatalf("cursor %+v, size %+v", c, s)
		}
		tm.Text(All)
	}
}

// With GraphemeClusters, mode 2027 is set from the start and after a full
// reset, as in Ghostty's application, and a family of emoji joined with ZWJ
// takes two cells. A snapshot keeps it, also for a reset.
func TestGraphemeClusters(t *testing.T) {
	out := ""
	ask := func(tm *Terminal, want string) {
		t.Helper()
		out = ""
		write(t, tm, "\x1b[?2027$p")
		eq(t, out, want)
	}
	o := DefaultOptions(80, 24)
	o.GraphemeClusters = true
	o.Events.Reply = func(b []byte) { out += string(b) }
	tm, err := New(o)
	eq(t, err, nil)
	ask(tm, "\x1b[?2027;1$y")
	write(t, tm, "👨\u200d👩\u200d👧")
	eq(t, tm.Cursor().X, 2)
	write(t, tm, "\x1b[?2027l")
	ask(tm, "\x1b[?2027;2$y")
	write(t, tm, "\x1bc")
	ask(tm, "\x1b[?2027;1$y")

	var snap strings.Builder
	eq(t, tm.EncodeSnapshot(&snap), nil)
	do := DefaultSnapshotDecodeOptions()
	do.Events.Reply = o.Events.Reply
	restored, err := DecodeSnapshot(strings.NewReader(snap.String()), do)
	eq(t, err, nil)
	ask(restored, "\x1b[?2027;1$y")
	write(t, restored, "\x1b[?2027l\x1bc")
	ask(restored, "\x1b[?2027;1$y")

	// Without it, as the library: each emoji takes two cells.
	tm = openWith(t, 80, 24, Events{Reply: o.Events.Reply})
	ask(tm, "\x1b[?2027;2$y")
	write(t, tm, "👨\u200d👩\u200d👧")
	eq(t, tm.Cursor().X, 6)
	write(t, tm, "\x1bc")
	ask(tm, "\x1b[?2027;2$y")
}
