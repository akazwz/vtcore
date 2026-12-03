package vtcore_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/akazwz/vtcore"
)

type replies struct{ bytes.Buffer }

func (r *replies) take() string {
	s := r.String()
	r.Reset()
	return s
}

func newColorTerm(t *testing.T, c vtcore.Colors) (*vtcore.Terminal, *replies) {
	t.Helper()
	r := new(replies)
	o := vtcore.DefaultOptions(20, 5)
	o.Colors = c
	o.Events.Reply = func(b []byte) { r.Write(b) }
	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	return tm, r
}

func rgb(r, g, b uint8) *vtcore.RGB { return &vtcore.RGB{R: r, G: g, B: b} }

func TestColorsAnswerQueries(t *testing.T) {
	tm, r := newColorTerm(t, vtcore.Colors{})
	tm.Write([]byte("\x1b]11;?\x1b\\"))
	if got := r.take(); got != "" {
		t.Fatalf("unset background answered %q", got)
	}

	tm.SetColors(vtcore.Colors{Foreground: rgb(0x19, 0x19, 0x19), Background: rgb(0xff, 0xff, 0xff)})
	tm.Write([]byte("\x1b]10;?\x1b\\\x1b]11;?\x1b\\"))
	got := r.take()
	if !strings.Contains(got, "10;rgb:1919/1919/1919") || !strings.Contains(got, "11;rgb:ffff/ffff/ffff") {
		t.Fatalf("defaults answered %q", got)
	}
}

func TestSetColorsKeepsProgramOverrides(t *testing.T) {
	tm, r := newColorTerm(t, vtcore.Colors{Background: rgb(0xff, 0xff, 0xff)})
	tm.Write([]byte("\x1b]11;#102030\x1b\\\x1b]4;1;#abcdef\x1b\\"))

	pal := vtcore.GeneratePalette([16]vtcore.RGB{}, vtcore.RGB{0x16, 0x16, 0x16}, vtcore.RGB{0xed, 0xed, 0xed})
	pal[1] = vtcore.RGB{R: 0xff, G: 0x8a, B: 0x80}
	pal[2] = vtcore.RGB{R: 0x8f, G: 0xcf, B: 0x88}
	tm.SetColors(vtcore.Colors{Background: rgb(0x16, 0x16, 0x16), Palette: &pal})

	if bg, _ := tm.Background(); bg != (vtcore.RGB{0x10, 0x20, 0x30}) {
		t.Fatalf("program background lost: %v", bg)
	}
	p := tm.Palette()
	if p[1] != (vtcore.RGB{0xab, 0xcd, 0xef}) {
		t.Fatalf("program palette 1 lost: %v", p[1])
	}
	if p[2] != pal[2] {
		t.Fatalf("palette 2 = %v, want theme %v", p[2], pal[2])
	}

	// Resetting returns to the new defaults.
	tm.Write([]byte("\x1b]111\x1b\\\x1b]104;1\x1b\\"))
	if bg, _ := tm.Background(); bg != (vtcore.RGB{0x16, 0x16, 0x16}) {
		t.Fatalf("reset background = %v", bg)
	}
	if p := tm.Palette(); p[1] != pal[1] {
		t.Fatalf("reset palette 1 = %v, want %v", p[1], pal[1])
	}
	r.take()
	tm.Write([]byte("\x1b]4;2;?\x1b\\"))
	if got := r.take(); !strings.Contains(got, "4;2;rgb:8f8f/cfcf/8888") {
		t.Fatalf("palette query answered %q", got)
	}

	d := tm.DefaultColors()
	if d.Background == nil || *d.Background != (vtcore.RGB{0x16, 0x16, 0x16}) || d.Foreground != nil || d.Palette == nil || d.Palette[1] != pal[1] {
		t.Fatalf("DefaultColors = %+v", d)
	}

	tm.SetColors(vtcore.Colors{})
	if p := tm.Palette(); p[2] == pal[2] {
		t.Fatal("nil palette did not restore the xterm palette")
	}
}

func TestColorScheme(t *testing.T) {
	tm, r := newColorTerm(t, vtcore.Colors{})
	tm.Write([]byte("\x1b[?996n"))
	if got := r.take(); got != "" {
		t.Fatalf("unknown scheme answered %q", got)
	}

	tm.SetColorScheme(vtcore.ColorSchemeDark)
	if got := r.take(); got != "" {
		t.Fatalf("change reported without mode 2031: %q", got)
	}
	tm.Write([]byte("\x1b[?996n"))
	if got := r.take(); got != "\x1b[?997;1n" {
		t.Fatalf("dark answered %q", got)
	}

	tm.Write([]byte("\x1b[?2031h"))
	r.take()
	tm.SetColorScheme(vtcore.ColorSchemeLight)
	if got := r.take(); got != "\x1b[?997;2n" {
		t.Fatalf("change with mode 2031 reported %q", got)
	}
	tm.SetColorScheme(vtcore.ColorSchemeLight)
	if got := r.take(); got != "" {
		t.Fatalf("unchanged scheme reported %q", got)
	}
	if tm.ColorScheme() != vtcore.ColorSchemeLight {
		t.Fatal("ColorScheme not kept")
	}
}

func TestColorsSurviveSnapshot(t *testing.T) {
	pal := vtcore.GeneratePalette([16]vtcore.RGB{1: {R: 0xb3, G: 0x26, B: 0x1e}}, vtcore.RGB{0xff, 0xff, 0xff}, vtcore.RGB{0x19, 0x19, 0x19})
	tm, _ := newColorTerm(t, vtcore.Colors{Background: rgb(0xff, 0xff, 0xff), Palette: &pal})
	tm.Write([]byte("\x1b]4;3;#010203\x1b\\"))
	var buf bytes.Buffer
	if err := tm.EncodeSnapshot(&buf); err != nil {
		t.Fatal(err)
	}
	got, err := vtcore.DecodeSnapshot(&buf, vtcore.DefaultSnapshotDecodeOptions())
	if err != nil {
		t.Fatal(err)
	}
	d := got.DefaultColors()
	if d.Background == nil || *d.Background != (vtcore.RGB{0xff, 0xff, 0xff}) || d.Palette == nil || d.Palette[1] != pal[1] {
		t.Fatalf("defaults after snapshot = %+v", d)
	}
	if p := got.Palette(); p[3] != (vtcore.RGB{1, 2, 3}) {
		t.Fatalf("override after snapshot = %v", p[3])
	}
}

func TestGeneratePalette(t *testing.T) {
	base := [16]vtcore.RGB{1: {R: 200}, 15: {R: 1, G: 2, B: 3}}
	dark := vtcore.GeneratePalette(base, vtcore.RGB{0x16, 0x16, 0x16}, vtcore.RGB{0xed, 0xed, 0xed})
	if dark[1] != base[1] || dark[15] != base[15] {
		t.Fatal("base colors not kept")
	}
	if dark[16] != (vtcore.RGB{0x16, 0x16, 0x16}) || dark[231] != (vtcore.RGB{0xed, 0xed, 0xed}) {
		t.Fatalf("dark cube ends = %v, %v", dark[16], dark[231])
	}
	light := vtcore.GeneratePalette(base, vtcore.RGB{0xff, 0xff, 0xff}, vtcore.RGB{0x19, 0x19, 0x19})
	if light[16] != (vtcore.RGB{0x19, 0x19, 0x19}) || light[231] != (vtcore.RGB{0xff, 0xff, 0xff}) {
		t.Fatalf("light cube should still run dark to light: %v, %v", light[16], light[231])
	}
}
