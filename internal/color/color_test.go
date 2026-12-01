// Ported from Ghostty src/terminal/color.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package color

import (
	"errors"
	"math"
	"testing"
)

var (
	black = RGB{0, 0, 0}
	white = RGB{255, 255, 255}
)

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// zig: terminal/color.zig: parsePaletteEntry
func TestParsePaletteEntry(t *testing.T) {
	for _, c := range []struct {
		in   string
		want PaletteEntry
	}{
		{"0=#AABBCC", PaletteEntry{0, RGB{170, 187, 204}}},
		{"0b1=#014589", PaletteEntry{1, RGB{1, 69, 137}}},
		{"0o7=#234567", PaletteEntry{7, RGB{35, 69, 103}}},
		{"0xF=#ABCDEF", PaletteEntry{15, RGB{171, 205, 239}}},
		{"0 =  #AABBCC", PaletteEntry{0, RGB{170, 187, 204}}},
		{" 1= #DDEEFF    ", PaletteEntry{1, RGB{221, 238, 255}}},
		{"  2  =  #123456 ", PaletteEntry{2, RGB{18, 52, 86}}},
		{"1=black", PaletteEntry{1, RGB{0, 0, 0}}},
	} {
		got, err := ParsePaletteEntry(c.in)
		if err != nil || got != c.want {
			t.Errorf("%q: got %v %v, want %v", c.in, got, err, c.want)
		}
	}
	for in, want := range map[string]error{
		" ":           ErrInvalidFormat,
		"a":           ErrInvalidFormat,
		"256=#AABBCC": ErrOverflow,
		"1=notacolor": ErrInvalidFormat,
	} {
		if _, err := ParsePaletteEntry(in); !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", in, err, want)
		}
	}
}

// zig: terminal/color.zig: osc4
func TestSpecialOSC4(t *testing.T) {
	eq(t, SpecialBold.OSC4(), 256)
	eq(t, SpecialUnderline.OSC4(), 257)
	eq(t, SpecialBlink.OSC4(), 258)
	eq(t, SpecialReverse.OSC4(), 259)
	eq(t, SpecialItalic.OSC4(), 260)
}

// zig: terminal/color.zig: next
func TestDynamicNext(t *testing.T) {
	next := func(d Dynamic) Dynamic {
		n, ok := d.Next()
		eq(t, ok, true)
		return n
	}
	eq(t, next(DynamicForeground), DynamicBackground)
	eq(t, next(DynamicBackground), DynamicCursor)
	eq(t, next(DynamicCursor), DynamicPointerForeground)
	eq(t, next(DynamicPointerForeground), DynamicPointerBackground)
	eq(t, next(DynamicPointerBackground), DynamicTektronixForeground)
	eq(t, next(DynamicTektronixForeground), DynamicTektronixBackground)
	eq(t, next(DynamicTektronixBackground), DynamicHighlightBackground)
	eq(t, next(DynamicHighlightBackground), DynamicTektronixCursor)
	eq(t, next(DynamicTektronixCursor), DynamicHighlightForeground)
	_, ok := DynamicHighlightForeground.Next()
	eq(t, ok, false)
}

// zig: terminal/color.zig: palette: default
func TestDefaultPalette(t *testing.T) {
	for i := range 16 {
		want, ok := Name(i).Default()
		eq(t, ok, true)
		eq(t, Default[i], want)
	}
}

// zig: terminal/color.zig: RGB.parse
func TestParseRGB(t *testing.T) {
	for _, c := range []struct {
		in   string
		want RGB
	}{
		{"rgbi:1.0/0/0", RGB{255, 0, 0}},
		{"rgb:7f/a0a0/0", RGB{127, 160, 0}},
		{"rgb:f/ff/fff", RGB{255, 255, 255}},
		{"#ffffff", RGB{255, 255, 255}},
		{"#fff", RGB{255, 255, 255}},
		{"#fffffffff", RGB{255, 255, 255}},
		{"#ffffffffffff", RGB{255, 255, 255}},
		{"#ff0010", RGB{255, 0, 16}},
		{"0A0B0C", RGB{10, 11, 12}},
		{"FFFFFF", RGB{255, 255, 255}},
		{"FFF", RGB{255, 255, 255}},
		{"#345", RGB{51, 68, 85}},
		{" #AABBCC   ", RGB{170, 187, 204}},

		{"black", RGB{0, 0, 0}},
		{"red", RGB{255, 0, 0}},
		{"green", RGB{0, 255, 0}},
		{"blue", RGB{0, 0, 255}},
		{"white", RGB{255, 255, 255}},

		{"LawnGreen", RGB{124, 252, 0}},
		{"medium spring green", RGB{0, 250, 154}},
		{" Forest Green ", RGB{34, 139, 34}},
		{"\tForestGreen\t", RGB{34, 139, 34}},
	} {
		got, err := ParseRGB(c.in)
		if err != nil || got != c.want {
			t.Errorf("%q: got %v %v, want %v", c.in, got, err, c.want)
		}
	}
	for _, s := range []string{
		"", "  ", "rgb;", "rgb:", ":a/a/a", "a/a/a", "rgb:a/a/a/", "rgb:00000///",
		"rgb:000/", "rgbi:a/a/a", "rgb:0.5/0.0/1.0", "rgb:not/hex/zz", "#", "#ff",
		"#ffff", "#fffff", "#gggggg", "#12345", "12345", "nosuchcolor",
	} {
		if got, err := ParseRGB(s); !errors.Is(err, ErrInvalidFormat) {
			t.Errorf("%q: got %v %v", s, got, err)
		}
	}
}

// zig: terminal/color.zig: RGB.parse rejects digit separators
func TestParseRGBDigitSeparators(t *testing.T) {
	for _, s := range []string{"rgb:f_f/0/0", "#f_f000000"} {
		if got, err := ParseRGB(s); !errors.Is(err, ErrInvalidFormat) {
			t.Errorf("%q: got %v %v", s, got, err)
		}
	}
}

// zig: terminal/color.zig: RGB: encode
func TestEncodeRGB(t *testing.T) {
	c := RGB{0x01, 0x23, 0xff}
	eq(t, c.EncodeRGB8(), "rgb:01/23/ff")
	eq(t, c.EncodeRGB16(), "rgb:0101/2323/ffff")
}

// zig: terminal/color.zig: DynamicPalette: init
func TestDynamicPaletteInit(t *testing.T) {
	p := NewDynamicPalette(Default)
	eq(t, p.Current, *Default)
	eq(t, p.Original(), Default)
	eq(t, p.mask.Count(), 0)
}

// zig: terminal/color.zig: DynamicPalette: set
func TestDynamicPaletteSet(t *testing.T) {
	p := NewDynamicPalette(Default)
	c := RGB{255, 0, 0}
	p.Set(0, c)
	eq(t, p.Current[0], c)
	eq(t, p.mask.IsSet(0), true)
	eq(t, p.mask.Count(), 1)
	eq(t, p.Original()[0], Default[0])
}

// zig: terminal/color.zig: DynamicPalette: reset
func TestDynamicPaletteReset(t *testing.T) {
	p := NewDynamicPalette(Default)
	p.Set(0, RGB{255, 0, 0})
	eq(t, p.mask.IsSet(0), true)
	p.Reset(0)
	eq(t, p.Current[0], Default[0])
	eq(t, p.mask.IsSet(0), false)
	eq(t, p.mask.Count(), 0)
}

// zig: terminal/color.zig: DynamicPalette: resetAll
func TestDynamicPaletteResetAll(t *testing.T) {
	p := NewDynamicPalette(Default)
	c := RGB{255, 0, 0}
	p.Set(0, c)
	p.Set(5, c)
	p.Set(10, c)
	eq(t, p.mask.Count(), 3)
	p.ResetAll()
	eq(t, p.Current, *Default)
	eq(t, *p.Original(), *Default)
	eq(t, p.mask.Count(), 0)
}

// zig: terminal/color.zig: DynamicPalette: changeDefault with no changes
func TestDynamicPaletteChangeDefaultNoChanges(t *testing.T) {
	p := NewDynamicPalette(Default)
	def := *Default
	def[0] = RGB{100, 100, 100}
	p.ChangeDefault(def)
	eq(t, *p.Original(), def)
	eq(t, p.Current, def)
	eq(t, p.mask.Count(), 0)
}

// The parts about allocation failure and reusing the copy do not apply. The
// rest is the same: the built-in default is shared.
//
// zig: terminal/color.zig: DynamicPalette: changeDefault shares the built-in default
func TestDynamicPaletteChangeDefaultShares(t *testing.T) {
	def := *Default
	def[0] = RGB{100, 100, 100}

	p := NewDynamicPalette(&def)
	eq(t, p.Original() != Default, true)
	eq(t, *p.Original(), def)

	def[1] = RGB{101, 101, 101}
	p.ChangeDefault(def)
	eq(t, *p.Original(), def)

	p.ChangeDefault(*Default)
	eq(t, p.Original(), Default)
	eq(t, p.Current, *Default)

	p.ChangeDefault(def)
	p.Set(2, RGB{1, 2, 3})
	p.ChangeDefault(*Default)
	eq(t, p.Original(), Default)
	eq(t, p.Current[0], Default[0])
	eq(t, p.Current[2], RGB{1, 2, 3})
	eq(t, p.mask.IsSet(2), true)
}

// zig: terminal/color.zig: DynamicPalette: changeDefault preserves changes
func TestDynamicPaletteChangeDefaultPreserves(t *testing.T) {
	p := NewDynamicPalette(Default)
	custom := RGB{255, 0, 0}
	p.Set(5, custom)

	def := *Default
	def[0] = RGB{100, 100, 100}
	def[5] = RGB{50, 50, 50}
	p.ChangeDefault(def)

	eq(t, *p.Original(), def)
	eq(t, p.Current[0], def[0])
	eq(t, p.Current[5], custom)
	eq(t, p.mask.IsSet(5), true)
	eq(t, p.mask.Count(), 1)
}

// zig: terminal/color.zig: DynamicPalette: changeDefault with multiple changes
func TestDynamicPaletteChangeDefaultMultiple(t *testing.T) {
	p := NewDynamicPalette(Default)
	red, green, blue := RGB{255, 0, 0}, RGB{0, 255, 0}, RGB{0, 0, 255}
	p.Set(1, red)
	p.Set(2, green)
	p.Set(3, blue)

	def := *Default
	def[0] = RGB{50, 50, 50}
	def[1] = RGB{60, 60, 60}
	p.ChangeDefault(def)

	eq(t, p.Current[0], def[0])
	eq(t, p.Current[1], red)
	eq(t, p.Current[2], green)
	eq(t, p.Current[3], blue)
	eq(t, p.mask.Count(), 3)
}

// zig: terminal/color.zig: LAB.fromRgb
func TestLABFromRGB(t *testing.T) {
	for _, c := range []struct {
		in   RGB
		want lab
	}{
		{RGB{255, 255, 255}, lab{100, 0, 0}},
		{RGB{0, 0, 0}, lab{0, 0, 0}},
		{RGB{255, 0, 0}, lab{53.23, 80.11, 67.22}},
		{RGB{0, 128, 0}, lab{46.23, -51.70, 49.90}},
		{RGB{0, 0, 255}, lab{32.30, 79.20, -107.86}},
	} {
		got := labFromRGB(c.in)
		for _, d := range []float32{got.l - c.want.l, got.a - c.want.a, got.b - c.want.b} {
			if math.Abs(float64(d)) > 0.5 {
				t.Errorf("%v: got %v, want %v", c.in, got, c.want)
			}
		}
	}
}

// zig: terminal/color.zig: generate256Color: base16 preserved
func TestGenerate256Base16(t *testing.T) {
	p := Generate256(Default, PaletteMask{}, black, white, false)
	for i := range 16 {
		eq(t, p[i], Default[i])
	}
}

// zig: terminal/color.zig: generate256Color: cube corners match base colors
func TestGenerate256CubeCorners(t *testing.T) {
	p := Generate256(Default, PaletteMask{}, black, white, false)
	eq(t, p[16], black)
	eq(t, p[231], white)
}

// zig: terminal/color.zig: generate256Color: cube corners black/white with harmonious=false
func TestGenerate256CubeCornersNotHarmonious(t *testing.T) {
	dark := Generate256(Default, PaletteMask{}, black, white, false)
	eq(t, dark[16], black)
	eq(t, dark[231], white)

	light := Generate256(Default, PaletteMask{}, white, black, false)
	eq(t, light[16], black)
	eq(t, light[231], white)
}

// zig: terminal/color.zig: generate256Color: light theme cube corners with harmonious=true
func TestGenerate256CubeCornersHarmonious(t *testing.T) {
	p := Generate256(Default, PaletteMask{}, white, black, true)
	eq(t, p[16], white)
	eq(t, p[231], black)
}

// zig: terminal/color.zig: generate256Color: grayscale ramp monotonic luminance
func TestGenerate256GrayRamp(t *testing.T) {
	p := Generate256(Default, PaletteMask{}, black, white, false)
	prev := 0.0
	for _, c := range p[232:] {
		if c.Luminance() < prev {
			t.Fatalf("%v is darker than the color before", c)
		}
		prev = c.Luminance()
	}
}

// zig: terminal/color.zig: generate256Color: skip mask preserves original colors
func TestGenerate256Skip(t *testing.T) {
	var skip PaletteMask
	skip.Set(20)
	skip.Set(100)
	skip.Set(240)
	p := Generate256(Default, skip, black, white, false)
	eq(t, p[20], Default[20])
	eq(t, p[100], Default[100])
	eq(t, p[240], Default[240])
	eq(t, p[21] != Default[21], true)
}

// zig: terminal/color.zig: generate256Color: dark theme harmonious has no effect
func TestGenerate256DarkHarmonious(t *testing.T) {
	eq(t, Generate256(Default, PaletteMask{}, black, white, true),
		Generate256(Default, PaletteMask{}, black, white, false))
}

// zig: terminal/color.zig: generate256Color: light theme harmonious skips inversion
func TestGenerate256LightHarmonious(t *testing.T) {
	inverted := Generate256(Default, PaletteMask{}, white, black, false)
	harmonious := Generate256(Default, PaletteMask{}, white, black, true)
	eq(t, harmonious[16], white)
	eq(t, inverted[16] != white, true)

	differ := 0
	for i := 16; i < 232; i++ {
		if inverted[i] != harmonious[i] {
			differ++
		}
	}
	eq(t, differ > 0, true)
}

// zig: terminal/color.zig: generate256Color: light theme harmonious grayscale ramp
func TestGenerate256LightGrayRamp(t *testing.T) {
	p := Generate256(Default, PaletteMask{}, white, black, false)
	prev := 0.0
	for _, c := range p[232:] {
		if c.Luminance() < prev {
			t.Fatalf("%v is darker than the color before", c)
		}
		prev = c.Luminance()
	}

	p = Generate256(Default, PaletteMask{}, white, black, true)
	prev = 1.0
	for _, c := range p[232:] {
		if c.Luminance() > prev {
			t.Fatalf("%v is lighter than the color before", c)
		}
		prev = c.Luminance()
	}
}

// zig: terminal/color.zig: LAB.toRgb
func TestLABToRGB(t *testing.T) {
	for _, c := range []RGB{
		{255, 255, 255}, {0, 0, 0}, {255, 0, 0}, {0, 128, 0}, {0, 0, 255},
		{128, 128, 128}, {64, 224, 208},
	} {
		eq(t, labFromRGB(c).rgb(), c)
	}
}
