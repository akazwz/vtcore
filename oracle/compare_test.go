package oracle

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/akazwz/vtcore"
)

type modeSpec struct {
	num  int
	ansi bool
	name string
}

var comparedModes = []modeSpec{
	{4, true, "IRM"},
	{20, true, "LNM"},
	{1, false, "DECCKM"},
	{5, false, "DECSCNM"},
	{6, false, "DECOM"},
	{7, false, "DECAWM"},
	{9, false, "X10Mouse"},
	{12, false, "CursorBlink"},
	{25, false, "DECTCEM"},
	{45, false, "ReverseWrap"},
	{47, false, "AltScreen47"},
	{66, false, "DECNKM"},
	{69, false, "DECLRMM"},
	{1000, false, "MouseNormal"},
	{1002, false, "MouseButton"},
	{1003, false, "MouseAny"},
	{1004, false, "FocusEvent"},
	{1006, false, "MouseSGR"},
	{1049, false, "AltScreen1049"},
	{2004, false, "BracketedPaste"},
	{2026, false, "SyncOutput"},
}

type pair struct {
	t      *testing.T
	goTerm *vtcore.Terminal
	cTerm  *Ghostty
	goOut  bytes.Buffer
}

func newPair(t *testing.T, cols, rows int) *pair {
	t.Helper()
	p := &pair{t: t}
	o := vtcore.DefaultOptions(cols, rows)
	o.Events.Reply = func(b []byte) { p.goOut.Write(b) }
	gt, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	ct, err := NewGhostty(cols, rows)
	if err != nil {
		t.Fatal(err)
	}
	p.goTerm = gt
	p.cTerm = ct
	t.Cleanup(func() { ct.Close() })
	return p
}

func (p *pair) write(data []byte) {
	_, _ = p.goTerm.Write(data)
	p.cTerm.Write(data)
}

func (p *pair) writeChunked(data []byte, rng *rand.Rand) {
	for len(data) > 0 {
		n := 1 + rng.IntN(min(7, len(data)))
		p.write(data[:n])
		data = data[n:]
	}
}

func (p *pair) resize(cols, rows int) {
	p.t.Helper()
	if err := p.goTerm.Resize(vtcore.Size{Cols: cols, Rows: rows}); err != nil {
		p.t.Fatalf("vtcore Resize(%d,%d): %v", cols, rows, err)
	}
	if err := p.cTerm.Resize(cols, rows); err != nil {
		p.t.Fatalf("ghostty Resize(%d,%d): %v", cols, rows, err)
	}
}

func (p *pair) assertEqual(label string, checkReplies bool) {
	p.t.Helper()

	// 1. Replies.
	goReply := append([]byte(nil), p.goOut.Bytes()...)
	p.goOut.Reset()
	cReply := p.cTerm.TakeReply()
	if checkReplies && !bytes.Equal(goReply, cReply) {
		p.t.Fatalf("%s: PTY reply mismatch:\n  vtcore:  %q\n  ghostty: %q", label, goReply, cReply)
	}

	// 2. Title & AltScreen & Scrollbar.
	if g, c := p.goTerm.Title(), p.cTerm.Title(); g != c {
		p.t.Fatalf("%s: Title mismatch: vtcore=%q ghostty=%q", label, g, c)
	}
	if g, c := p.goTerm.AltScreen(), p.cTerm.AltScreen(); g != c {
		p.t.Fatalf("%s: AltScreen mismatch: vtcore=%v ghostty=%v", label, g, c)
	}
	if g, c := p.goTerm.Scrollbar(), p.cTerm.Scrollbar(); g != c {
		p.t.Fatalf("%s: Scrollbar mismatch: vtcore=%+v ghostty=%+v", label, g, c)
	}

	// 3. Cursor.
	gc := p.goTerm.Cursor()
	cc, err := p.cTerm.Cursor()
	if err != nil {
		p.t.Fatalf("%s: ghostty Cursor: %v", label, err)
	}
	if gc.X != cc.X || gc.Y != cc.Y || gc.PendingWrap != cc.PendingWrap ||
		gc.Visible != cc.Visible || gc.Blinking != cc.Blinking || gc.Shape != cc.Shape {
		p.t.Fatalf("%s: Cursor mismatch:\n  vtcore:  %+v\n  ghostty: %+v", label, gc, cc)
	}

	// 4. Modes.
	for _, m := range comparedModes {
		gv, gok := p.goTerm.Mode(m.num, m.ansi)
		cv, cok := p.cTerm.Mode(m.num, m.ansi)
		if gok != cok || gv != cv {
			p.t.Fatalf("%s: Mode %s (%d, ansi=%v) mismatch: vtcore=(%v,%v) ghostty=(%v,%v)",
				label, m.name, m.num, m.ansi, gv, gok, cv, cok)
		}
	}

	// 5. Viewport cells (text, width, full style, wrap).
	cRows, err := p.cTerm.ViewportRows()
	if err != nil {
		p.t.Fatalf("%s: ghostty ViewportRows: %v", label, err)
	}
	var gRows []RowSnapshot
	for _, r := range p.goTerm.Rows(vtcore.Viewport) {
		var cells []vtcore.Cell
		for _, cell := range r.Cells() {
			cell.Link = ""
			cell.LinkID = ""
			cells = append(cells, cell)
		}
		gRows = append(gRows, RowSnapshot{Wrapped: r.Wrapped(), Cells: cells})
	}
	if len(gRows) != len(cRows) {
		p.t.Fatalf("%s: row count mismatch: vtcore=%d ghostty=%d", label, len(gRows), len(cRows))
	}
	for y := range gRows {
		if gRows[y].Wrapped != cRows[y].Wrapped {
			p.t.Fatalf("%s: row %d wrap mismatch: vtcore=%v ghostty=%v", label, y, gRows[y].Wrapped, cRows[y].Wrapped)
		}
		if len(gRows[y].Cells) != len(cRows[y].Cells) {
			p.t.Fatalf("%s: row %d cols mismatch: vtcore=%d ghostty=%d", label, y, len(gRows[y].Cells), len(cRows[y].Cells))
		}
		for x := range gRows[y].Cells {
			gcCell, ccCell := gRows[y].Cells[x], cRows[y].Cells[x]
			if gcCell != ccCell {
				p.t.Fatalf("%s: cell (%d,%d) mismatch:\n  vtcore:  %+v\n  ghostty: %+v", label, x, y, gcCell, ccCell)
			}
		}
	}
}

func TestOracleCoreScenarios(t *testing.T) {
	scenarios := []struct {
		name  string
		cols  int
		rows  int
		input string
	}{
		{
			name: "sgr_and_colors",
			cols: 40, rows: 10,
			input: "\x1b[1;3;4:3;58:2:255:128:0;38:5:196;48:2:10:20:30mHello\x1b[0m plain\r\n" +
				"\x1b[2;5;7;8;9;53mFlags\x1b[22;25;27;28;29;55m reset\r\n" +
				"\x1b[42m   \x1b[K\x1b[0m",
		},
		{
			name: "cursor_and_scroll_region",
			cols: 20, rows: 6,
			input: "L1\r\nL2\r\nL3\r\nL4\r\nL5\r\nL6" +
				"\x1b[2;5r\x1b[2;1H\x1b[2Lins1\r\nins2\x1b[3;1H\x1b[1M\x1b[1S\x1b[1T\x1b[r",
		},
		{
			name: "alt_screen_and_saved_cursor",
			cols: 30, rows: 8,
			input: "primary\x1b[31m text\x1b7\x1b[?1049h\x1b[2;5HALT\x1b[?25l\x1b[?1049l\x1b8restored",
		},
		{
			name: "osc_title_and_modes",
			cols: 30, rows: 6,
			input: "\x1b]2;Oracle Test Title\x07\x1b[?1000h\x1b[?1006h\x1b[?2004h\x1b[4hABC\x1b[1;1HXY\x1b[4l\x1b[6 q",
		},
		{
			name: "left_right_margins_and_pending_wrap",
			cols: 16, rows: 5,
			input: "\x1b[?69h\x1b[3;10s\x1b[1;3H12345678\x1b[?69l",
		},
		{
			name: "tabs_and_erase",
			cols: 24, rows: 5,
			input: "a\tb\tc\r\n\x1b[3g\x1b[1;5H\x1bH\x1b[1;1H\tX\x1b[2;1H0123456789\x1b[2;4H\x1b[3P\x1b[2@++",
		},
	}

	rng := rand.New(rand.NewPCG(1, 2))
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			p := newPair(t, sc.cols, sc.rows)
			p.writeChunked([]byte(sc.input), rng)
			p.assertEqual(sc.name, true)
		})
	}
}

func TestOracleUnicodeWideAndEmoji(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 99))
	p := newPair(t, 11, 6)
	input := "中文测试ABC你好世界\r\n" +
		"e\u0301 a\u0308\u0323 1234567890中\r\n" +
		"👨‍👩‍👧‍👦 flag 🇺🇸 ok\r\n" +
		"日本語テキスト折り返し確認"
	p.writeChunked([]byte(input), rng)
	p.assertEqual("unicode_wide_emoji", true)
}

func TestOracleResizeReflow(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	p := newPair(t, 20, 5)
	for i := range 12 {
		line := fmt.Sprintf("line-%02d: alpha beta 中文宽字 %d\r\n", i, i)
		p.writeChunked([]byte(line), rng)
	}
	p.assertEqual("before_resize", true)

	for _, sz := range [][2]int{{12, 4}, {30, 8}, {8, 3}, {25, 6}, {20, 5}} {
		p.resize(sz[0], sz[1])
		p.assertEqual(fmt.Sprintf("resize_%dx%d", sz[0], sz[1]), true)
	}
}

// The prompt stays when the terminal is resized, unless the shell says that it
// draws it again. After a full reset the two differ, see exceptions.tsv.
func TestOracleResizeWithPrompt(t *testing.T) {
	const prompt = "out\r\n\x1b]133;A\x07$ \x1b]133;B\x07ls"
	for name, in := range map[string]string{
		"plain":   prompt,
		"redraws": "out\r\n\x1b]133;A;redraw=1\x07$ \x1b]133;B\x07ls",
		"reset":   "\x1bc\x1b]133;A;redraw=0\x07" + prompt,
	} {
		t.Run(name, func(t *testing.T) {
			p := newPair(t, 20, 6)
			p.write([]byte(in))
			p.assertEqual("before", true)
			p.resize(12, 6)
			p.assertEqual("after", true)
		})
	}

	p := newPair(t, 20, 6)
	p.write([]byte("\x1bc" + prompt))
	p.resize(12, 6)
	official, err := p.cTerm.PlainText()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(official, "$ ls") {
		t.Error("the official library keeps the prompt after a reset: remove the exception")
	}
	if got := p.goTerm.Text(vtcore.All); !strings.Contains(got, "$ ls") {
		t.Errorf("the prompt is gone after a reset: %q", got)
	}
}

func TestOracleQueriesAndReplies(t *testing.T) {
	p := newPair(t, 40, 12)
	// DA1, DA2, DSR 5n, CPR 6n, DECRQM for DEC 25 & ANSI 4.
	p.write([]byte("hello\r\nworld\x1b[c\x1b[>c\x1b[5n\x1b[6n\x1b[?25$p\x1b[4$p"))
	p.assertEqual("queries", true)

	// The reports of hardware that is not there, XTQMODKEYS and DECRQSS.
	for _, in := range []string{
		"\x1b[?15n\x1b[?25n\x1b[?26n\x1b[?55n\x1b[?56n\x1b[?62n\x1b[?75n\x1b[?85n",
		"\x1b[?63n\x1b[?63;123n\x1b[?63;1;2n\x1b[?26;1n\x1b[?64n",
		"\x1b[?4m\x1b[>4;2m\x1b[?4m\x1bP$q>4m\x1b\\\x1b[>4m\x1b[?4m\x1b[?1m\x1b[?4;2m",
		"\x1bP$q>1m\x1b\\\x1bP$q>m\x1b\\\x1bP$qfoob\x1b\\",
		"\x1b[?9001$p\x1b[?9001h\x1b[?9001$p\x1b[?9001l",
	} {
		p.write([]byte(in))
		p.assertEqual(fmt.Sprintf("%q", in), true)
	}

	// Known documented exception in exceptions.tsv: XTVERSION returns "vtcore" vs "libghostty".
	p.write([]byte("\x1b[>0q"))
	goReply := p.goOut.String()
	p.goOut.Reset()
	cReply := string(p.cTerm.TakeReply())
	if goReply != "\x1bP>|vtcore\x1b\\" {
		t.Fatalf("vtcore XTVERSION = %q", goReply)
	}
	if cReply == "" {
		t.Fatalf("ghostty XTVERSION unexpectedly empty")
	}
}

func TestOracleSnapshotInterop(t *testing.T) {
	p := newPair(t, 24, 6)
	for i := range 15 {
		p.write([]byte(fmt.Sprintf("\x1b[38;5;%dmRow %02d 中文\x1b[0m\r\n", 16+i, i)))
	}
	// Leave an incomplete SGR sequence at the snapshot cut point.
	p.write([]byte("cut:\x1b[1;32"))
	p.assertEqual("pre_snapshot", true)

	// Direction 1: vtcore encodes -> official libghostty-vt decodes.
	var goSnap bytes.Buffer
	if err := p.goTerm.EncodeSnapshot(&goSnap); err != nil {
		t.Fatalf("vtcore EncodeSnapshot: %v", err)
	}
	cFromGo, err := DecodeGhosttySnapshot(goSnap.Bytes())
	if err != nil {
		t.Fatalf("ghostty decode vtcore snapshot: %v", err)
	}
	defer cFromGo.Close()

	// Direction 2: official libghostty-vt encodes -> vtcore decodes.
	cSnap, err := p.cTerm.EncodeSnapshot()
	if err != nil {
		t.Fatalf("ghostty EncodeSnapshot: %v", err)
	}
	goFromC, err := vtcore.DecodeSnapshot(bytes.NewReader(cSnap), vtcore.DefaultSnapshotDecodeOptions())
	if err != nil {
		t.Fatalf("vtcore decode ghostty snapshot: %v", err)
	}

	// Finish the incomplete SGR sequence on both cross-decoded terminals and compare.
	tail := []byte("mDONE!")
	_, _ = goFromC.Write(tail)
	cFromGo.Write(tail)

	cross := &pair{t: t, goTerm: goFromC, cTerm: cFromGo}
	cross.assertEqual("snapshot_cross_decoded", false)
}

func TestOracleRandomChunkedFuzz(t *testing.T) {
	tokens := []string{
		"a", "Z", "0", " ", "中", "日", "🙂", "\r\n", "\n", "\t", "\b", "\x1bM",
		"\x1b[A", "\x1b[B", "\x1b[C", "\x1b[D", "\x1b[E", "\x1b[F", "\x1b[3G", "\x1b[2d",
		"\x1b[1;1H", "\x1b[3;5H", "\x1b[0J", "\x1b[1J", "\x1b[2J", "\x1b[3J",
		"\x1b[K", "\x1b[1K", "\x1b[2K", "\x1b[3X", "\x1b[3b",
		"\x1b[1L", "\x1b[1M", "\x1b[2@", "\x1b[2P", "\x1b[1S", "\x1b[1T",
		"\x1b[0m", "\x1b[1;31m", "\x1b[3;38;5;200;48;2;12;34;56m", "\x1b[4:3m", "\x1b[58:5:42m",
		"\x1b[2;5r", "\x1b[r", "\x1b[?69h\x1b[2;10s", "\x1b[?69l",
		"\x1b[?6h", "\x1b[?6l", "\x1b[?5h", "\x1b[?5l",
		"\x1b[1 q", "\x1b[3 q", "\x1b[5 q", "\x1b[6 q",
		"\x1b7", "\x1b8", "\x1b[!p",
		"\x1b[?25l", "\x1b[?25h", "\x1b[?7l", "\x1b[?7h", "\x1b[4h", "\x1b[4l",
		"\x1b[?1049h", "\x1b[?1049l", "\x1b]2;fuzz\x07",
		"\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\",
	}

	for seed := uint64(1); seed <= 100; seed++ {
		rng := rand.New(rand.NewPCG(seed, seed*31+7))
		p := newPair(t, 16, 6)
		var streamBuf bytes.Buffer
		for range 100 {
			streamBuf.WriteString(tokens[rng.IntN(len(tokens))])
		}
		p.writeChunked(streamBuf.Bytes(), rng)
		p.assertEqual(fmt.Sprintf("fuzz_seed_%d_initial", seed), true)

		// Mid-stream resize + more random input.
		cols := 8 + rng.IntN(25)
		rows := 3 + rng.IntN(8)
		p.resize(cols, rows)
		p.assertEqual(fmt.Sprintf("fuzz_seed_%d_resize", seed), true)

		streamBuf.Reset()
		for range 80 {
			streamBuf.WriteString(tokens[rng.IntN(len(tokens))])
		}
		p.writeChunked(streamBuf.Bytes(), rng)
		p.assertEqual(fmt.Sprintf("fuzz_seed_%d_after", seed), true)
	}
}

func TestOracleScrollbackAndPlainText(t *testing.T) {
	p := newPair(t, 16, 4)
	for i := range 30 {
		p.write([]byte(fmt.Sprintf("scroll-line-%02d 中文\r\n", i)))
	}
	p.assertEqual("scrollback_state", true)

	cPlain, err := p.cTerm.PlainText()
	if err != nil {
		t.Fatalf("ghostty PlainText: %v", err)
	}
	gPlain := p.goTerm.Text(vtcore.All)
	if gPlain != cPlain {
		t.Fatalf("PlainText mismatch:\n  vtcore:  %q\n  ghostty: %q", gPlain, cPlain)
	}
}
