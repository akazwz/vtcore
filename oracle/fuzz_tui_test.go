package oracle

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/akazwz/vtcore"
)

func TestOracleAdversarialMalformedStreams(t *testing.T) {
	cases := []struct {
		name  string
		input []byte
	}{
		{
			name:  "malformed_utf8_sequences",
			input: []byte("A\xC2B\xE0\xA0C\xF0\x9F\x98D\xC0\xAFE\xE0\x80\xAFF\xED\xA0\x80G\x80\xBF\xFFH中\xF0\x9F\x98\x84"),
		},
		{
			name:  "csi_huge_params_and_overflow",
			input: []byte("\x1b[999999999;999999999H!\x1b[2147483648A\x1b[99999L\x1b[999999P\x1b[999999@\x1b[1;2;3;4;5;6;7;8;9;10;11;12;13;14;15;16;17;18;19;20mX\x1b[0m"),
		},
		{
			name:  "c1_8bit_controls",
			input: []byte("\x9B1;31mC1RED\x9B0m\x9D2;c1title\x9C\x90$qm\x9C\x9Funknown-apc\x9Cok"),
		},
		{
			name:  "aborted_and_nested_sequences",
			input: []byte("\x1b[1;3\x1b[32mOK\x1b]2;broken\x18after\x1bPgarbage\x1aok\x1b_apc\x18end\x1b[0m"),
		},
		{
			name:  "long_unknown_osc_dcs_apc",
			input: []byte("\x1b]9999;" + strings.Repeat("x", 4096) + "\x1b\\\x1bP+q" + strings.Repeat("y", 2048) + "\x1b\\\x1b_Z" + strings.Repeat("z", 2048) + "\x1b\\alive"),
		},
		{
			name:  "subparams_and_mixed_sgr",
			input: []byte("\x1b[4:1;4:2;4:3;4:4;4:5;38:2::10:20:30;48:5:201;58:2:1:2:3;59mstyled\x1b[0m"),
		},
	}

	rng := rand.New(rand.NewPCG(1234, 5678))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newPair(t, 24, 6)
			p.writeChunked(tc.input, rng)
			p.assertEqual(tc.name, true)
		})
	}
}

func TestOracleTUISessions(t *testing.T) {
	t.Run("vim_alt_screen_scroll_region", func(t *testing.T) {
		rng := rand.New(rand.NewPCG(101, 202))
		p := newPair(t, 40, 12)
		var b bytes.Buffer
		b.WriteString("user@host:~$ vim main.go\r\n")
		// Enter alt screen, hide cursor, begin sync output.
		b.WriteString("\x1b[?1049h\x1b[?25l\x1b[?2026h")
		// Draw code lines with syntax highlighting and line numbers.
		for row := 1; row <= 10; row++ {
			fmt.Fprintf(&b, "\x1b[%d;1H\x1b[38;5;240m%3d \x1b[38;2;86;156;214mfunc\x1b[0m line%02d() { // 中文注释 }\x1b[K", row, row, row)
		}
		// Status bar (row 11) and command line (row 12).
		b.WriteString("\x1b[11;1H\x1b[7;1m main.go [+]               10,1  All \x1b[0m\x1b[K")
		b.WriteString("\x1b[12;1H-- NORMAL --\x1b[K")
		// Scroll editing region 1..10 up and down.
		b.WriteString("\x1b[1;10r\x1b[1;1H\x1b[2S\x1b[1T\x1b[r")
		b.WriteString("\x1b[5;12H\x1b[?25h\x1b[?2026l")

		p.writeChunked(b.Bytes(), rng)
		p.assertEqual("vim_in_alt", true)

		// Resize while in alt screen.
		p.resize(50, 15)
		p.assertEqual("vim_resized", true)

		// Exit alt screen back to shell prompt.
		p.writeChunked([]byte("\x1b[?1049l$ echo done\r\ndone\r\n"), rng)
		p.assertEqual("vim_after_exit", true)
	})

	t.Run("htop_dashboard_bars", func(t *testing.T) {
		rng := rand.New(rand.NewPCG(303, 404))
		p := newPair(t, 44, 10)
		bars := []string{"█▉▊▋▌▍▎▏", "█████▌  ", "████████"}
		for frame := range 5 {
			var b bytes.Buffer
			b.WriteString("\x1b[?2026h\x1b[H")
			for cpu := range 4 {
				pct := (frame*17 + cpu*23) % 100
				fmt.Fprintf(&b, "\x1b[1;36mCPU%d\x1b[0m [\x1b[32m%s\x1b[0m %3d%%]  \x1b[K\r\n", cpu, bars[(frame+cpu)%len(bars)], pct)
			}
			fmt.Fprintf(&b, "\x1b[7m  PID USER      CPU%%  MEM%%  COMMAND       \x1b[0m\r\n")
			fmt.Fprintf(&b, "%5d root      %2d.1   1.4  vtcore-demo %d\x1b[K\r\n", 1000+frame, frame*3, frame)
			b.WriteString("\x1b[?2026l")
			p.writeChunked(b.Bytes(), rng)
			p.assertEqual(fmt.Sprintf("htop_frame_%d", frame), true)
		}
	})

	t.Run("streaming_markdown_cli_and_snapshot", func(t *testing.T) {
		rng := rand.New(rand.NewPCG(505, 606))
		p := newPair(t, 32, 8)
		var b bytes.Buffer
		b.WriteString("\x1b]2;Assistant Session\x07")
		for i := range 10 {
			fmt.Fprintf(&b, "\x1b[1;38;2;120;200;255m## 第 %d 步：检查结果 🚀\x1b[0m\r\n", i+1)
			fmt.Fprintf(&b, "查看 \x1b]8;;https://example.com/%d\x1b\\文档链接\x1b]8;;\x1b\\ 和 \x1b[48;5;236m code_%d() \x1b[0m 👨‍👩‍👧‍👦\r\n", i, i)
		}
		p.writeChunked(b.Bytes(), rng)
		p.assertEqual("cli_initial", true)

		p.resize(20, 6)
		p.assertEqual("cli_narrow", true)

		p.resize(40, 10)
		p.assertEqual("cli_wide", true)

		// Cross-decode snapshot at end of session.
		var goSnap bytes.Buffer
		if err := p.goTerm.EncodeSnapshot(&goSnap); err != nil {
			t.Fatal(err)
		}
		cFromGo, err := DecodeGhosttySnapshot(goSnap.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		defer cFromGo.Close()
		cSnap, err := p.cTerm.EncodeSnapshot()
		if err != nil {
			t.Fatal(err)
		}
		goFromC, err := vtcore.DecodeSnapshot(bytes.NewReader(cSnap), vtcore.DefaultSnapshotDecodeOptions())
		if err != nil {
			t.Fatal(err)
		}
		cross := &pair{t: t, goTerm: goFromC, cTerm: cFromGo}
		cross.assertEqual("cli_cross_snapshot", false)
	})
}

func FuzzOracleDifferential(f *testing.F) {
	f.Add([]byte("Hello \x1b[1;31m世界\x1b[0m\r\n"), uint8(16), uint8(6), uint8(3))
	f.Add([]byte("\x1b[?1049h\x1b[2;4r\x1b[1L\x1b[?69h\x1b[2;8s中文😀\x1b[?1049l"), uint8(12), uint8(5), uint8(2))
	f.Add([]byte("\x1b]2;title\x07\x1b[38;2;1;2;3;4:3mX\x1b[!p\x1b[6n"), uint8(20), uint8(4), uint8(1))
	f.Add([]byte("bad\xC2\xE0\xA0\xED\xA0\x80\x9B31m\x1b[99999H\x18ok"), uint8(10), uint8(4), uint8(5))

	f.Fuzz(func(t *testing.T, data []byte, rawCols, rawRows, rawChunk uint8) {
		if len(data) > 4096 {
			data = data[:4096]
		}
		cols := 4 + int(rawCols%40)
		rows := 2 + int(rawRows%12)
		chunk := 1 + int(rawChunk%13)

		p := newPair(t, cols, rows)
		for len(data) > 0 {
			n := min(chunk, len(data))
			p.write(data[:n])
			data = data[n:]
		}
		// Skip PTY reply check only if the random bytes triggered XTVERSION (documented exception).
		checkReplies := !bytes.Contains(p.goOut.Bytes(), []byte("\x1bP>|vtcore\x1b\\"))
		p.assertEqual("fuzz", checkReplies)
	})
}
