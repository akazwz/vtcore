package vtcore

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
)

// disableSlowChecks restores production behavior (SlowChecks=false) during
// benchmarks while leaving SlowChecks=true enabled for unit tests.
func disableSlowChecks(b *testing.B) {
	b.Helper()
	prev := page.SlowChecks
	page.SlowChecks = false
	b.Cleanup(func() { page.SlowChecks = prev })
}

func BenchmarkWriteASCII(b *testing.B) {
	disableSlowChecks(b)
	tm, err := New(DefaultOptions(80, 24))
	if err != nil {
		b.Fatal(err)
	}
	chunk := []byte(strings.Repeat("The quick brown fox jumps over the lazy dog 0123456789.\r\n", 64))
	b.SetBytes(int64(len(chunk)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _ = tm.Write(chunk)
	}
}

func BenchmarkWriteUTF8Wide(b *testing.B) {
	disableSlowChecks(b)
	tm, err := New(DefaultOptions(80, 24))
	if err != nil {
		b.Fatal(err)
	}
	chunk := []byte(strings.Repeat("中文宽字符测试 Hello 世界 🚀 日本語テキスト\r\n", 64))
	b.SetBytes(int64(len(chunk)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _ = tm.Write(chunk)
	}
}

func BenchmarkWriteSGRHeavy(b *testing.B) {
	disableSlowChecks(b)
	tm, err := New(DefaultOptions(80, 24))
	if err != nil {
		b.Fatal(err)
	}
	chunk := []byte(strings.Repeat("\x1b[1;38;2;120;200;255;48;5;236mTOKEN\x1b[0m \x1b[3;31mERR\x1b[0m ", 64) + "\r\n")
	b.SetBytes(int64(len(chunk)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _ = tm.Write(chunk)
	}
}

func BenchmarkRenderStateUpdatePartial(b *testing.B) {
	disableSlowChecks(b)
	tm, err := New(DefaultOptions(80, 24))
	if err != nil {
		b.Fatal(err)
	}
	for range 24 {
		_, _ = tm.Write([]byte("0123456789abcdef0123456789abcdef\r\n"))
	}
	rs := NewRenderState()
	rs.Update(tm)
	rs.Clean()

	update := []byte("\x1b[24;1Hframe tick")
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _ = tm.Write(update)
		rs.Update(tm)
		rs.Clean()
	}
}

// BenchmarkRenderRowCells reads every cell of a screen of mixed text (ASCII,
// CJK, combining marks, a ZWJ sequence), as a renderer does each frame: as
// strings (Cell), and into a buffer (AppendCell).
func BenchmarkRenderRowCells(b *testing.B) {
	disableSlowChecks(b)
	tm, err := New(DefaultOptions(80, 24))
	if err != nil {
		b.Fatal(err)
	}
	_, _ = tm.Write([]byte("\x1b[?2027h"))
	for range 24 {
		_, _ = tm.Write([]byte("ls -la 终端 café e\u0301 \U0001F469\u200d\U0001F4BB \x1b[1mbold\x1b[0m done\r\n"))
	}
	rs := NewRenderState()
	rs.Update(tm)
	b.Run("Cell", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			for y := range rs.Rows() {
				row := rs.Row(y)
				for x := range row.Len() {
					_ = row.Cell(x)
				}
			}
		}
	})
	b.Run("AppendCell", func(b *testing.B) {
		buf := make([]byte, 0, 8192)
		var c Cell
		b.ReportAllocs()
		for range b.N {
			buf = buf[:0]
			for y := range rs.Rows() {
				row := rs.Row(y)
				for x := range row.Len() {
					buf = row.AppendCell(buf, x, &c)
				}
			}
		}
	})
}

func BenchmarkSnapshotEncodeDecode(b *testing.B) {
	disableSlowChecks(b)
	tm, err := New(DefaultOptions(80, 24))
	if err != nil {
		b.Fatal(err)
	}
	for range 200 {
		_, _ = tm.Write([]byte("\x1b[32mhistory line\x1b[0m: alpha beta 中文内容\r\n"))
	}
	var snap bytes.Buffer
	if err := tm.EncodeSnapshot(&snap); err != nil {
		b.Fatal(err)
	}
	raw := snap.Bytes()
	opts := DefaultSnapshotDecodeOptions()
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		snap.Reset()
		if err := tm.EncodeSnapshot(&snap); err != nil {
			b.Fatal(err)
		}
		if _, err := DecodeSnapshot(bytes.NewReader(snap.Bytes()), opts); err != nil {
			b.Fatal(err)
		}
	}
}

// The benchmarks below are a host program's uses: a terminal that keeps a
// shadow of a program's screen, with its options (16 MiB of scrollback,
// continuation tracking), fed output as a PTY hands it over.

// hostOptions are the options a host program that keeps shadow terminals makes
// them with.
func hostOptions(cols, rows int) Options {
	opts := DefaultOptions(cols, rows)
	opts.ScrollbackBytes = 16 * 1024 * 1024
	opts.ScrollbackLines = -1
	opts.ContinuationMaxBytes = 256 * 1024
	opts.KittyImageLimit = DefaultKittyImageLimit
	opts.Events = Events{Reply: func([]byte) {}, Title: func(string) {}, Pwd: func(string) {}, Bell: func() {}}
	return opts
}

func hostTerminal(b *testing.B, cols, rows int) *Terminal {
	b.Helper()
	tm, err := New(hostOptions(cols, rows))
	if err != nil {
		b.Fatal(err)
	}
	return tm
}

// seqOutput is the output of `seq` from start through a PTY (ONLCR): about n
// bytes of numbers, one a line.
func seqOutput(start, n int) []byte {
	out := make([]byte, 0, n+16)
	for i := start; len(out) < n; i++ {
		out = strconv.AppendInt(out, int64(i), 10)
		out = append(out, '\r', '\n')
	}
	return out
}

// logOutput is about n bytes of colored log lines of varied lengths, as a
// build or a server prints.
func logOutput(n int) []byte {
	words := []string{"request", "GET", "/api/v1/sessions", "200", "latency", "12ms", "user=alice", "trace_id=4f9c2a", "cache", "miss", "compiling", "vtcore", "internal/page", "ok"}
	out := make([]byte, 0, n+256)
	for i := 0; len(out) < n; i++ {
		out = fmt.Appendf(out, "\x1b[2m2026-12-06T10:%02d:%02d\x1b[0m \x1b[32mINFO\x1b[0m ", i/60%60, i%60)
		for j := range 3 + i%9 {
			out = append(out, words[(i*7+j*3)%len(words)]...)
			out = append(out, ' ')
		}
		out = append(out, '\r', '\n')
	}
	return out
}

// fillScrollback writes log lines until the scrollback is at its limit, so
// that more output recycles its oldest pages.
func fillScrollback(b *testing.B, tm *Terminal) {
	b.Helper()
	chunk := logOutput(1 << 20)
	last := -1
	for range 256 {
		_, _ = tm.Write(chunk)
		total := tm.Scrollbar().Total
		if total <= last {
			return
		}
		last = total
	}
	b.Fatal("scrollback did not fill")
}

// writeChunks writes out in pieces of n bytes.
func writeChunks(tm *Terminal, out []byte, n int) {
	for len(out) > 0 {
		k := min(n, len(out))
		_, _ = tm.Write(out[:k])
		out = out[k:]
	}
}

// BenchmarkWriteSmallChunks writes `seq` output in the pieces a macOS PTY gives
// to a fast reader (about 15 bytes), with the scrollback full.
func BenchmarkWriteSmallChunks(b *testing.B) {
	disableSlowChecks(b)
	for _, n := range []int{15, 4096} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			tm := hostTerminal(b, 80, 24)
			fillScrollback(b, tm)
			out := seqOutput(1_000_000, 1<<20)
			b.SetBytes(int64(len(out)))
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				writeChunks(tm, out, n)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64((len(out)+n-1)/n), "ns/write")
		})
	}
}

// BenchmarkWriteScrollbackFull writes colored log lines in 4 KiB pieces with
// the scrollback full, so pages are recycled.
func BenchmarkWriteScrollbackFull(b *testing.B) {
	disableSlowChecks(b)
	tm := hostTerminal(b, 120, 40)
	fillScrollback(b, tm)
	out := logOutput(1 << 20)
	b.SetBytes(int64(len(out)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		writeChunks(tm, out, 4096)
	}
}

// tuiFrames are full-screen redraws of a cols x rows alternate screen, as htop,
// vim, or an agent's TUI draw: each row positioned, colored runs, CJK text.
func tuiFrames(cols, rows, frames int) [][]byte {
	text := []string{"PID", "USER", "终端", "37.5%", "src/main.go", "│", "✓ done", "読み込み中", "func (t *Terminal) Write", "██▌", "error:", "⏺ Reading"}
	out := make([][]byte, frames)
	for f := range frames {
		var buf []byte
		buf = append(buf, "\x1b[?2026h\x1b[H"...)
		for y := range rows {
			buf = fmt.Appendf(buf, "\x1b[%d;1H", y+1)
			w := 0
			for k := 0; w < cols-12; k++ {
				i := (f + y*5 + k*3) % len(text)
				switch k % 4 {
				case 0:
					buf = fmt.Appendf(buf, "\x1b[38;5;%dm", (y*11+k+f)%256)
				case 1:
					buf = fmt.Appendf(buf, "\x1b[1;38;2;%d;%d;%dm", (y*40+f)%256, (k*30)%256, 200)
				case 2:
					buf = fmt.Appendf(buf, "\x1b[48;5;%dm", 234+(y+k)%6)
				case 3:
					buf = append(buf, "\x1b[0m"...)
				}
				buf = append(buf, text[i]...)
				buf = append(buf, ' ')
				w += uniseg(text[i]) + 1
			}
			buf = append(buf, "\x1b[0m\x1b[K"...)
		}
		buf = append(buf, "\x1b[?2026l"...)
		out[f] = buf
	}
	return out
}

// uniseg is the width of s for tuiFrames: 2 a CJK rune, 1 the others.
func uniseg(s string) int {
	w := 0
	for _, r := range s {
		if r >= 0x3000 && r < 0xA000 {
			w += 2
		} else {
			w++
		}
	}
	return w
}

// BenchmarkWriteTUIRedraw writes full-screen redraws on the alternate screen,
// whole, and in the 15-byte pieces of a macOS PTY.
func BenchmarkWriteTUIRedraw(b *testing.B) {
	disableSlowChecks(b)
	frames := tuiFrames(120, 40, 8)
	size := 0
	for _, f := range frames {
		size += len(f)
	}
	for _, n := range []int{1 << 20, 15} {
		name := "Whole"
		if n == 15 {
			name = "15"
		}
		b.Run(name, func(b *testing.B) {
			tm := hostTerminal(b, 120, 40)
			_, _ = tm.Write([]byte("\x1b[?1049h"))
			b.SetBytes(int64(size))
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for _, f := range frames {
					writeChunks(tm, f, n)
				}
			}
		})
	}
}

// BenchmarkTUIFrame is a client's frame of a full-screen redraw: the output
// written, the render state updated, and every cell of the dirty rows read.
func BenchmarkTUIFrame(b *testing.B) {
	disableSlowChecks(b)
	frames := tuiFrames(120, 40, 8)
	tm := hostTerminal(b, 120, 40)
	_, _ = tm.Write([]byte("\x1b[?1049h"))
	rs := NewRenderState()
	buf := make([]byte, 0, 1<<16)
	var c Cell
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		_, _ = tm.Write(frames[i%len(frames)])
		rs.Update(tm)
		buf = buf[:0]
		for y := range rs.Rows() {
			row := rs.Row(y)
			if !row.Dirty() {
				continue
			}
			for x := range row.Len() {
				buf = row.AppendCell(buf, x, &c)
			}
		}
		rs.Clean()
	}
}

// fullSnapshot is a snapshot of a 120x40 terminal with its scrollback full.
func fullSnapshot(b *testing.B) (*Terminal, []byte) {
	b.Helper()
	tm := hostTerminal(b, 120, 40)
	fillScrollback(b, tm)
	var snap bytes.Buffer
	if err := tm.EncodeSnapshot(&snap); err != nil {
		b.Fatal(err)
	}
	return tm, snap.Bytes()
}

func BenchmarkSnapshotEncodeFull(b *testing.B) {
	disableSlowChecks(b)
	tm, raw := fullSnapshot(b)
	var snap bytes.Buffer
	snap.Grow(len(raw))
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		snap.Reset()
		if err := tm.EncodeSnapshot(&snap); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSnapshotDecodeFull(b *testing.B) {
	disableSlowChecks(b)
	_, raw := fullSnapshot(b)
	for _, compress := range []bool{false, true} {
		name := "Plain"
		if compress {
			name = "CompressHistory"
		}
		b.Run(name, func(b *testing.B) {
			opts := DefaultSnapshotDecodeOptions()
			opts.CompressHistory = compress
			b.SetBytes(int64(len(raw)))
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if _, err := DecodeSnapshot(bytes.NewReader(raw), opts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkReadCompressedScrollback reads a full scrollback that is
// compressed, as a host does for a client that connects (a snapshot) or copies
// all of it. An op is one read; before each the scrollback is compressed again,
// untimed, if the read decompressed it. resident-MiB is the memory of the pages
// that are not compressed after the reads.
func BenchmarkReadCompressedScrollback(b *testing.B) {
	disableSlowChecks(b)
	tm, raw := fullSnapshot(b)
	var snap bytes.Buffer
	snap.Grow(len(raw))
	reads := []struct {
		name string
		read func()
	}{
		{"Snapshot", func() {
			snap.Reset()
			if err := tm.EncodeSnapshot(&snap); err != nil {
				b.Fatal(err)
			}
		}},
		{"Text", func() { _ = tm.Text(All) }},
		{"SelectedText", func() {
			tm.SelectAll()
			_ = tm.SelectedText(false)
		}},
	}
	for _, r := range reads {
		b.Run(r.name, func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				b.StopTimer()
				for tm.CompressStep() {
				}
				b.StartTimer()
				r.read()
			}
			b.StopTimer()
			stats := tm.terminal.Screen().Pages.MemoryStats()
			b.ReportMetric(float64(stats.ResidentBackingBytes)/(1<<20), "resident-MiB")
		})
	}
}

// BenchmarkCompressScrollback compresses a full scrollback with CompressStep
// until it is done; an op is the whole of it.
func BenchmarkCompressScrollback(b *testing.B) {
	disableSlowChecks(b)
	_, raw := fullSnapshot(b)
	opts := DefaultSnapshotDecodeOptions()
	steps := 0
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		b.StopTimer()
		tm, err := DecodeSnapshot(bytes.NewReader(raw), opts)
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		for tm.CompressStep() {
			steps++
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(max(steps, 1)), "ns/step")
}

// BenchmarkSearchTyping searches a full scrollback for each prefix of a word,
// as someone types it into find.
func BenchmarkSearchTyping(b *testing.B) {
	disableSlowChecks(b)
	tm := hostTerminal(b, 120, 40)
	fillScrollback(b, tm)
	word := "trace_id"
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for i := 1; i <= len(word); i++ {
			s := NewSearch(word[:i])
			s.Run(tm)
			s.Close(tm)
		}
	}
}

// BenchmarkSearchOutput writes a line while a search is open on a full
// scrollback, and brings the search up to date, as a client does per frame.
func BenchmarkSearchOutput(b *testing.B) {
	disableSlowChecks(b)
	tm := hostTerminal(b, 120, 40)
	fillScrollback(b, tm)
	s := NewSearch("latency")
	s.Run(tm)
	out := logOutput(1 << 16)
	lines := bytes.SplitAfter(out, []byte("\r\n"))
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		_, _ = tm.Write(lines[i%len(lines)])
		s.Feed(tm, true)
		s.Run(tm)
	}
}

// BenchmarkSnapshotImages is a terminal with one full-screen image of a Retina
// screen (3456x2234, 30.9 MB of RGBA): Photo's pixels smooth with noise, as a
// photo's are; Plain's white with lines, as a chart's. Encode and Decode are
// the snapshot as the encoder writes it; EncodeSplit is it without the pixels
// (EncodeSnapshotSplit); Pack packs it (PackSnapshot), DecodePacked reads that.
func BenchmarkSnapshotImages(b *testing.B) {
	disableSlowChecks(b)
	const w, h = 3456, 2234
	photo := make([]byte, 0, w*h*4)
	seed := uint32(1)
	for y := range h {
		for x := range w {
			seed = seed*1664525 + 1013904223
			n := byte(seed>>28) - 8
			photo = append(photo, byte(x*255/w)+n, byte(y*255/h)+n, byte((x+y)*255/(w+h))+n, 255)
		}
	}
	plain := bytes.Repeat([]byte{255}, w*h*4)
	for y := range h {
		for x := range w {
			if x%100 == 0 || y%100 == 0 || y == h/2+int(float64(h/3)*math.Sin(float64(x)/300)) {
				copy(plain[(y*w+x)*4:], []byte{31, 119, 180})
			}
		}
	}
	for _, c := range []struct {
		name string
		pix  []byte
	}{{"Photo", photo}, {"Plain", plain}} {
		b.Run(c.name, func(b *testing.B) { benchmarkSnapshotImage(b, w, h, c.pix) })
	}
}

func benchmarkSnapshotImage(b *testing.B, w, h int, pix []byte) {
	o := DefaultOptions(200, 60)
	o.Size.CellWidth, o.Size.CellHeight = 17, 37
	o.KittyImageLimit = 320 * 1000 * 1000
	tm, err := New(o)
	if err != nil {
		b.Fatal(err)
	}
	cmd := fmt.Sprintf("\x1b_Ga=T,f=32,s=%d,v=%d,i=1,c=200,r=60,q=2;", w, h) + base64.StdEncoding.EncodeToString(pix) + "\x1b\\"
	if _, err := tm.Write([]byte(cmd)); err != nil {
		b.Fatal(err)
	}
	var raw bytes.Buffer
	if err := tm.EncodeSnapshot(&raw); err != nil {
		b.Fatal(err)
	}
	packed, err := PackSnapshot(raw.Bytes())
	if err != nil {
		b.Fatal(err)
	}
	decode := func(b *testing.B, snap []byte) {
		opts := DefaultSnapshotDecodeOptions()
		opts.KittyImageLimit = 320 * 1000 * 1000
		b.SetBytes(int64(len(pix)))
		b.ReportAllocs()
		for b.Loop() {
			r, err := DecodeSnapshot(bytes.NewReader(snap), opts)
			if err != nil {
				b.Fatal(err)
			}
			if img, ok := r.Image(1); !ok || img.Pending {
				b.Fatal("no image")
			}
		}
	}
	b.Run("Encode", func(b *testing.B) {
		b.SetBytes(int64(len(pix)))
		b.ReportAllocs()
		var snap bytes.Buffer
		for b.Loop() {
			snap.Reset()
			if err := tm.EncodeSnapshot(&snap); err != nil {
				b.Fatal(err)
			}
		}
	})
	// What a viewer's text waits for: the snapshot without the pixels.
	b.Run("EncodeSplit", func(b *testing.B) {
		b.SetBytes(int64(len(pix)))
		b.ReportAllocs()
		var snap bytes.Buffer
		for b.Loop() {
			snap.Reset()
			if _, err := tm.EncodeSnapshotSplit(&snap); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Pack", func(b *testing.B) {
		b.SetBytes(int64(len(pix)))
		b.ReportAllocs()
		var out []byte
		for b.Loop() {
			if out, err = PackSnapshot(raw.Bytes()); err != nil {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(len(out)), "packed-bytes")
	})
	b.Run("Decode", func(b *testing.B) { decode(b, raw.Bytes()) })
	b.Run("DecodePacked", func(b *testing.B) { decode(b, packed) })
}
