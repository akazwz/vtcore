package oracle

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/akazwz/vtcore"
)

// The benchmarks of this file do the same work with vtcore and with the
// official library, as sub-benchmarks lib=vtcore and lib=ghostty, for
//
//	benchstat -col /lib
//
// docs/bench.md has how to run them and the numbers so far. The inputs are
// part of the record: changing one makes the numbers before incomparable.

const benchCols, benchRows = 120, 40

// repeat is about 1 MiB of what line returns for 0, 1, 2 and so on.
func repeat(line func(b []byte, i int) []byte) []byte {
	const size = 1 << 20
	b := make([]byte, 0, size+4096)
	for i := 0; len(b) < size; i++ {
		b = line(b, i)
	}
	return b
}

var benchInputs = []struct {
	name string
	line func(b []byte, i int) []byte
}{
	// Plain lines.
	{"ascii", func(b []byte, i int) []byte {
		return fmt.Appendf(b, "%d the quick brown fox jumps over the lazy dog 0123456789\r\n", i)
	}},
	// Lines so short that it is mostly scrolling.
	{"seq", func(b []byte, i int) []byte { return fmt.Appendf(b, "%d\r\n", i) }},
	// A server's or a build's log, with a few colors a line.
	{"log", func(b []byte, i int) []byte {
		return fmt.Appendf(b, "\x1b[2m2026-12-06T10:%02d\x1b[0m \x1b[32mINFO\x1b[0m request GET /api/%d 200 latency 12ms\r\n", i%60, i)
	}},
	// Wide characters mixed with narrow ones.
	{"cjk", func(b []byte, i int) []byte {
		return fmt.Appendf(b, "第%d行 终端内核 你好世界 日本語テキスト mixed\r\n", i)
	}},
	// Long runs of wide characters, as in Chinese text.
	{"prose", func(b []byte, i int) []byte {
		return append(b, "终端内核负责解析控制码并维护屏幕内容历史记录和折行状态，宿主程序负责绘制界面与管理会话。\r\n"...)
	}},
	// Emoji, joined ones, flags and combining characters.
	{"emoji", func(b []byte, i int) []byte {
		return fmt.Appendf(b, "%d 🙂 ok 👨‍👩‍👧‍👦 🇺🇸 ❤️ e\u0301a\u0308 🚀\r\n", i)
	}},
	// The same with grapheme clustering, the default of Ghostty's application.
	{"clusters", func(b []byte, i int) []byte {
		if i == 0 {
			b = append(b, "\x1b[?2027h"...)
		}
		return fmt.Appendf(b, "%d 🙂 ok 👨‍👩‍👧‍👦 🇺🇸 ❤️ e\u0301a\u0308 🚀\r\n", i)
	}},
	// Moves and colors around a few characters, the worst for the parser.
	{"cursor", func(b []byte, i int) []byte {
		return fmt.Appendf(b, "\x1b[%d;%dH\x1b[38;5;%dm█\x1b[48;2;%d;20;30mxy\x1b[0m", i%40+1, i*7%118+1, i%256, i%256)
	}},
	// A full-screen program that draws every row of every frame.
	{"redraw", func(b []byte, i int) []byte {
		y := i % benchRows
		if y == 0 {
			b = append(b, "\x1b[?2026l\x1b[?2026h\x1b[H"...)
		}
		return fmt.Appendf(b, "\x1b[%d;1H\x1b[38;5;%dm%5d\x1b[0m alice    \x1b[1;32m%2d.5%%\x1b[0m │ \x1b[48;5;%dm src/main.go 终端 \x1b[0m ✓ done\x1b[K", y+1, i%256, i%99999, i%100, 234+i%6)
	}},
}

// writers makes an empty terminal of each library.
var writers = []struct {
	name string
	new  func(b *testing.B) func([]byte)
}{
	{"vtcore", func(b *testing.B) func([]byte) {
		t, err := vtcore.New(vtcore.DefaultOptions(benchCols, benchRows))
		if err != nil {
			b.Fatal(err)
		}
		return func(p []byte) { _, _ = t.Write(p) }
	}},
	{"ghostty", func(b *testing.B) func([]byte) {
		t, err := NewGhostty(benchCols, benchRows)
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(t.Close)
		return t.Write
	}},
}

// BenchmarkWrite writes output in the 4 KiB pieces of a PTY's reader.
func BenchmarkWrite(b *testing.B) {
	for _, in := range benchInputs {
		data := repeat(in.line)
		for _, w := range writers {
			b.Run(fmt.Sprintf("in=%s/lib=%s", in.name, w.name), func(b *testing.B) {
				write := w.new(b)
				write(data) // fills the scrollback
				b.SetBytes(int64(len(data)))
				b.ResetTimer()
				for range b.N {
					for p := data; len(p) > 0; {
						n := min(4096, len(p))
						write(p[:n])
						p = p[n:]
					}
				}
			})
		}
	}
}

// BenchmarkSnapshot encodes a screen with its scrollback, and decodes it. Both
// copy the snapshot once: the official library to Go's memory.
func BenchmarkSnapshot(b *testing.B) {
	for _, in := range benchInputs {
		if in.name != "log" && in.name != "cjk" {
			continue
		}
		data := repeat(in.line)
		g, err := vtcore.New(vtcore.DefaultOptions(benchCols, benchRows))
		if err != nil {
			b.Fatal(err)
		}
		_, _ = g.Write(data)
		c, err := NewGhostty(benchCols, benchRows)
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(c.Close)
		c.Write(data)
		// Both decode the same bytes.
		snap, err := c.EncodeSnapshot()
		if err != nil {
			b.Fatal(err)
		}
		// Pages have other sizes in the two libraries, and so the scrollback
		// other lengths: encoding is per byte.
		b.Run("op=encode/in="+in.name+"/lib=vtcore", func(b *testing.B) {
			for range b.N {
				var buf bytes.Buffer
				if err := g.EncodeSnapshot(&buf); err != nil {
					b.Fatal(err)
				}
				b.SetBytes(int64(buf.Len()))
			}
		})
		b.Run("op=encode/in="+in.name+"/lib=ghostty", func(b *testing.B) {
			for range b.N {
				s, err := c.EncodeSnapshot()
				if err != nil {
					b.Fatal(err)
				}
				b.SetBytes(int64(len(s)))
			}
		})
		b.Run("op=decode/in="+in.name+"/lib=vtcore", func(b *testing.B) {
			b.SetBytes(int64(len(snap)))
			for range b.N {
				if _, err := vtcore.DecodeSnapshot(bytes.NewReader(snap), vtcore.DefaultSnapshotDecodeOptions()); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("op=decode/in="+in.name+"/lib=ghostty", func(b *testing.B) {
			b.SetBytes(int64(len(snap)))
			for range b.N {
				t, err := DecodeGhosttySnapshot(snap)
				if err != nil {
					b.Fatal(err)
				}
				t.Close()
			}
		})
	}
}

// The inputs of the benchmarks leave both libraries with the same screen, so
// that they did the same work.
func TestBenchmarkInputsAgree(t *testing.T) {
	for _, in := range benchInputs {
		t.Run(in.name, func(t *testing.T) {
			p := newPair(t, benchCols, benchRows)
			p.write(repeat(in.line))
			// The scrollback's length depends on the size of a page.
			if g, c := p.goTerm.Text(vtcore.Active), p.official().Text(vtcore.Active); g != c {
				t.Errorf("the screens differ:\n%s\n---\n%s", g, c)
			}
		})
	}
}

// official is the official terminal in vtcore, through its snapshot.
func (p *pair) official() *vtcore.Terminal {
	p.t.Helper()
	s, err := p.cTerm.EncodeSnapshot()
	if err != nil {
		p.t.Fatal(err)
	}
	t, err := vtcore.DecodeSnapshot(bytes.NewReader(s), vtcore.DefaultSnapshotDecodeOptions())
	if err != nil {
		p.t.Fatal(err)
	}
	return t
}
