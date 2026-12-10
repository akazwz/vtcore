// Ported from Ghostty src/terminal/style.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/sgr"
)

func rgb(r, g, b uint8) Color { return RGBColor(color.RGB{R: r, G: g, B: b}) }

func vtEq(t *testing.T, s Style, want string) {
	t.Helper()
	eq(t, string(s.AppendVT(nil, nil)), "\x1b[0m"+want)
}

func vtPaletteEq(t *testing.T, s Style, want string) {
	t.Helper()
	eq(t, string(s.AppendVT(nil, color.Default)), "\x1b[0m"+want)
}

// zig: terminal/style.zig: Style.Color constructors leave unused bits zero
func TestColorBits(t *testing.T) {
	eq(t, Color(0), 0)
	eq(t, PaletteColor(42), 0x0000_2A01)
	eq(t, rgb(1, 2, 3), 0x0302_0102)
}

// zig: terminal/style.zig: Style.hash distinguishes the same value in different fields
func TestStyleHash(t *testing.T) {
	styles := []Style{
		{},
		{Fg: PaletteColor(1)},
		{Bg: PaletteColor(1)},
		{Underline: PaletteColor(1)},
		{Fg: rgb(1, 2, 3)},
		{Underline: rgb(1, 2, 3)},
		{Flags: Bold},
		{Flags: UnderlineFlags(sgr.UnderlineSingle)},
		{Fg: PaletteColor(1), Underline: PaletteColor(1)},
		{Bg: PaletteColor(0), Flags: Bold},
	}
	for i, a := range styles {
		eq(t, a.hash(), a.hash())
		for _, b := range styles[i+1:] {
			ok(t, a != b)
			ok(t, a.hash() != b.hash())
		}
	}
}

// zig: terminal/style.zig: Style.withAttribute reset_bold clears bold and faint only
func TestStyleResetBold(t *testing.T) {
	s := Style{Flags: Bold | Faint | Italic}
	eq(t, s.WithAttribute(sgr.Attribute{Kind: sgr.ResetBold}), Style{Flags: Italic})
}

// zig: terminal/style.zig: Style VT formatting empty
func TestStyleVTEmpty(t *testing.T) { vtEq(t, Style{}, "") }

// zig: terminal/style.zig: Style VT formatting bold
func TestStyleVTBold(t *testing.T) { vtEq(t, Style{Flags: Bold}, "\x1b[1m") }

// zig: terminal/style.zig: Style VT formatting faint
func TestStyleVTFaint(t *testing.T) { vtEq(t, Style{Flags: Faint}, "\x1b[2m") }

// zig: terminal/style.zig: Style VT formatting italic
func TestStyleVTItalic(t *testing.T) { vtEq(t, Style{Flags: Italic}, "\x1b[3m") }

// zig: terminal/style.zig: Style VT formatting blink
func TestStyleVTBlink(t *testing.T) { vtEq(t, Style{Flags: Blink}, "\x1b[5m") }

// zig: terminal/style.zig: Style VT formatting inverse
func TestStyleVTInverse(t *testing.T) { vtEq(t, Style{Flags: Inverse}, "\x1b[7m") }

// zig: terminal/style.zig: Style VT formatting invisible
func TestStyleVTInvisible(t *testing.T) { vtEq(t, Style{Flags: Invisible}, "\x1b[8m") }

// zig: terminal/style.zig: Style VT formatting strikethrough
func TestStyleVTStrikethrough(t *testing.T) { vtEq(t, Style{Flags: Strikethrough}, "\x1b[9m") }

// zig: terminal/style.zig: Style VT formatting overline
func TestStyleVTOverline(t *testing.T) { vtEq(t, Style{Flags: Overline}, "\x1b[53m") }

// zig: terminal/style.zig: Style VT formatting underline single
func TestStyleVTUnderlineSingle(t *testing.T) {
	vtEq(t, Style{Flags: UnderlineFlags(sgr.UnderlineSingle)}, "\x1b[4m")
}

// zig: terminal/style.zig: Style VT formatting underline double
func TestStyleVTUnderlineDouble(t *testing.T) {
	vtEq(t, Style{Flags: UnderlineFlags(sgr.UnderlineDouble)}, "\x1b[4:2m")
}

// zig: terminal/style.zig: Style VT formatting underline curly
func TestStyleVTUnderlineCurly(t *testing.T) {
	vtEq(t, Style{Flags: UnderlineFlags(sgr.UnderlineCurly)}, "\x1b[4:3m")
}

// zig: terminal/style.zig: Style VT formatting underline dotted
func TestStyleVTUnderlineDotted(t *testing.T) {
	vtEq(t, Style{Flags: UnderlineFlags(sgr.UnderlineDotted)}, "\x1b[4:4m")
}

// zig: terminal/style.zig: Style VT formatting underline dashed
func TestStyleVTUnderlineDashed(t *testing.T) {
	vtEq(t, Style{Flags: UnderlineFlags(sgr.UnderlineDashed)}, "\x1b[4:5m")
}

// zig: terminal/style.zig: Style VT formatting fg palette
func TestStyleVTFgPalette(t *testing.T) { vtEq(t, Style{Fg: PaletteColor(42)}, "\x1b[38;5;42m") }

// zig: terminal/style.zig: Style VT formatting fg rgb
func TestStyleVTFgRGB(t *testing.T) { vtEq(t, Style{Fg: rgb(255, 128, 64)}, "\x1b[38;2;255;128;64m") }

// zig: terminal/style.zig: Style VT formatting bg palette
func TestStyleVTBgPalette(t *testing.T) { vtEq(t, Style{Bg: PaletteColor(7)}, "\x1b[48;5;7m") }

// zig: terminal/style.zig: Style VT formatting bg rgb
func TestStyleVTBgRGB(t *testing.T) { vtEq(t, Style{Bg: rgb(32, 64, 96)}, "\x1b[48;2;32;64;96m") }

// zig: terminal/style.zig: Style VT formatting underline_color palette
func TestStyleVTUnderlinePalette(t *testing.T) {
	vtEq(t, Style{Underline: PaletteColor(15)}, "\x1b[58;5;15m")
}

// zig: terminal/style.zig: Style VT formatting underline_color rgb
func TestStyleVTUnderlineRGB(t *testing.T) {
	vtEq(t, Style{Underline: rgb(200, 100, 50)}, "\x1b[58;2;200;100;50m")
}

// zig: terminal/style.zig: Style VT formatting multiple flags
func TestStyleVTMultipleFlags(t *testing.T) {
	vtEq(t, Style{Flags: Bold | Italic | UnderlineFlags(sgr.UnderlineSingle)}, "\x1b[1m\x1b[3m\x1b[4m")
}

// zig: terminal/style.zig: Style VT formatting all flags
func TestStyleVTAllFlags(t *testing.T) {
	vtEq(t, Style{
		Flags: Bold | Faint | Italic | Blink | Inverse | Invisible | Strikethrough | Overline |
			UnderlineFlags(sgr.UnderlineCurly),
	}, "\x1b[1m\x1b[2m\x1b[3m\x1b[5m\x1b[7m\x1b[8m\x1b[9m\x1b[53m\x1b[4:3m")
}

// zig: terminal/style.zig: Style VT formatting combined colors and flags
func TestStyleVTCombined(t *testing.T) {
	vtEq(t, Style{
		Fg:        rgb(255, 0, 0),
		Bg:        PaletteColor(8),
		Underline: rgb(0, 255, 0),
		Flags:     Bold | Italic | UnderlineFlags(sgr.UnderlineDouble),
	}, "\x1b[1m\x1b[3m\x1b[4:2m\x1b[38;2;255;0;0m\x1b[48;5;8m\x1b[58;2;0;255;0m")
}

// zig: terminal/style.zig: Style VT formatting all colors rgb
func TestStyleVTAllRGB(t *testing.T) {
	vtEq(t, Style{Fg: rgb(10, 20, 30), Bg: rgb(40, 50, 60), Underline: rgb(70, 80, 90)},
		"\x1b[38;2;10;20;30m\x1b[48;2;40;50;60m\x1b[58;2;70;80;90m")
}

var allPalette = Style{Fg: PaletteColor(1), Bg: PaletteColor(2), Underline: PaletteColor(3)}

// zig: terminal/style.zig: Style VT formatting all colors palette
func TestStyleVTAllPalette(t *testing.T) {
	vtEq(t, allPalette, "\x1b[38;5;1m\x1b[48;5;2m\x1b[58;5;3m")
}

// zig: terminal/style.zig: Style VT formatting palette with palette set emits rgb
func TestStyleVTPaletteSet(t *testing.T) {
	vtPaletteEq(t, Style{Fg: PaletteColor(1)}, "\x1b[38;2;204;102;102m")
}

// zig: terminal/style.zig: Style VT formatting all palette colors with palette set
func TestStyleVTAllPaletteSet(t *testing.T) {
	vtPaletteEq(t, allPalette, "\x1b[38;2;204;102;102m\x1b[48;2;181;189;104m\x1b[58;2;240;198;116m")
}

func newStyleSet(capacity int) *StyleSet {
	return &StyleSet{newSet[Style, StyleID, styleContext](styleSetTypes.layout(capacity))}
}

// zig: terminal/style.zig: Set basic usage
func TestStyleSet(t *testing.T) {
	bold, italic := Style{Flags: Bold}, Style{Flags: Italic}
	s := newStyleSet(16)

	id := must[StyleID](t)(s.Add(bold))
	ok(t, id > 0)
	eq(t, must[StyleID](t)(s.Add(bold)), id)
	eq(t, *s.Get(id), bold)
	eq(t, s.Get(id), s.Get(id))

	id2 := must[StyleID](t)(s.Add(italic))
	eq(t, *s.Get(id2), italic)

	eq(t, s.RefCount(id), 2)
	eq(t, s.RefCount(id2), 1)

	s.Release(id)
	eq(t, s.RefCount(id), 1)
	s.Release(id2)
	eq(t, s.RefCount(id2), 0)
	s.Release(id)
	eq(t, s.RefCount(id), 0)
}

// zig: terminal/style.zig: Set capacities
func TestStyleSetCapacities(t *testing.T) {
	ok(t, styleSetTypes.layout(16384).cap > 0)
}

// The source also checks the memory after the set, which has none here.
//
// zig: terminal/style.zig: Set zero capacity
func TestStyleSetZeroCapacity(t *testing.T) {
	eq(t, styleSetTypes.layout(0).totalSize, 0)
	s := newStyleSet(0)
	eq(t, s.Lookup(Style{Flags: Bold}), 0)
	_, err := s.Add(Style{Flags: Bold})
	isErr(t, err, ErrOutOfMemory)
	eq(t, s.Count(), 0)
}

func html(s Style, p *color.Palette) string { return string(s.AppendHTML(nil, p)) }

func contains(t *testing.T, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Errorf("%q does not contain %q", s, sub)
		}
	}
}

// zig: terminal/style.zig: Style HTML formatting basic bold
func TestStyleHTMLBold(t *testing.T) { eq(t, html(Style{Flags: Bold}, nil), "font-weight: bold;") }

// zig: terminal/style.zig: Style HTML formatting fg color rgb
func TestStyleHTMLFgRGB(t *testing.T) {
	eq(t, html(Style{Fg: rgb(255, 128, 64)}, nil), "color: rgb(255, 128, 64);")
}

// zig: terminal/style.zig: Style HTML formatting bg color palette
func TestStyleHTMLBgPalette(t *testing.T) {
	eq(t, html(Style{Bg: PaletteColor(7)}, nil), "background-color: var(--vt-palette-7);")
}

// zig: terminal/style.zig: Style HTML formatting combined colors and flags
func TestStyleHTMLCombined(t *testing.T) {
	contains(t, html(Style{Fg: rgb(255, 0, 0), Bg: rgb(0, 0, 255), Flags: Bold | Italic}, nil),
		"color: rgb(255, 0, 0);",
		"background-color: rgb(0, 0, 255);",
		"font-weight: bold;",
		"font-style: italic;")
}

// zig: terminal/style.zig: Style HTML formatting single decoration line
func TestStyleHTMLDecoration(t *testing.T) {
	contains(t, html(Style{Flags: UnderlineFlags(sgr.UnderlineSingle)}, nil),
		"text-decoration-line: underline;",
		"text-decoration-style: solid;")
}

// zig: terminal/style.zig: Style HTML formatting multiple decoration lines
func TestStyleHTMLDecorations(t *testing.T) {
	contains(t, html(Style{Flags: UnderlineFlags(sgr.UnderlineCurly) | Strikethrough | Overline}, nil),
		"text-decoration-line: underline line-through overline;",
		"text-decoration-style: wavy;")
}

// zig: terminal/style.zig: Style HTML formatting palette with palette set emits rgb
func TestStyleHTMLPaletteSet(t *testing.T) {
	eq(t, html(Style{Bg: PaletteColor(7)}, color.Default), "background-color: rgb(197, 200, 198);")
}

// zig: terminal/style.zig: Style HTML formatting all palette colors with palette set
func TestStyleHTMLAllPaletteSet(t *testing.T) {
	eq(t, html(allPalette, color.Default),
		"color: rgb(204, 102, 102);background-color: rgb(181, 189, 104);text-decoration-color: rgb(240, 198, 116);")
}

// Add finds styles without the generic lookup of Set. It must give the same
// IDs and leave the set as add does, with dead items to trim and to reuse.
func TestStyleSetAddIsAdd(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 11))
	styles := make([]Style, 24)
	for i := range styles {
		styles[i] = Style{Fg: Color(r.Uint32() & 0x3000003), Flags: StyleFlags(r.IntN(3))}
	}
	for _, capacity := range []int{4, 8, 16, 64} {
		fast, slow := newStyleSet(capacity), newStyleSet(capacity)
		var held []StyleID
		for range 20000 {
			if len(held) > 0 && r.IntN(2) == 0 {
				i := r.IntN(len(held))
				fast.Release(held[i])
				slow.Release(held[i])
				held = append(held[:i], held[i+1:]...)
				continue
			}
			v := styles[r.IntN(len(styles))]
			id1, err1 := fast.Add(v)
			id2, err2 := slow.add(v, styleContext{})
			eq(t, id1, id2)
			eq(t, err1, err2)
			if err1 == nil {
				held = append(held, id1)
				eq(t, fast.Lookup(v), id1)
			}
			eq(t, fast.nextID, slow.nextID)
			eq(t, fast.living, slow.living)
			eq(t, fast.maxPSL, slow.maxPSL)
			eq(t, fast.freeCursor, slow.freeCursor)
			ok(t, slices.Equal(fast.table, slow.table))
			ok(t, slices.Equal(fast.items, slow.items))
		}
	}
}
