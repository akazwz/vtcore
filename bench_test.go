package vtcore

import (
	"bytes"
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
