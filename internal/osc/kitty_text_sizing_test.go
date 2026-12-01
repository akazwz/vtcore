// Ported from Ghostty src/terminal/osc/parsers/kitty_text_sizing.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"strings"
	"testing"
)

// zig: terminal/osc/parsers/kitty_text_sizing.zig: OSC 66: numeric fields reject digit separators
func TestOSC66NumericFieldsRejectDigitSeparators(t *testing.T) {
	p := NewParser()
	feed(p, "66;s=0_2;text")
	cmd := as[KittyTextSizing](t, p.End(0x1B))
	eq(t, cmd, KittyTextSizing{Scale: 1, Text: "text"})
}

// zig: terminal/osc/parsers/kitty_text_sizing.zig: OSC 66: empty parameters
func TestOSC66EmptyParameters(t *testing.T) {
	p := NewParser()
	input := "66;;bobr"
	feed(p, input)
	cmd := as[KittyTextSizing](t, p.End(0x1B))
	eq(t, cmd.Scale, 1)
	eq(t, cmd.Text, "bobr")
}

// zig: terminal/osc/parsers/kitty_text_sizing.zig: OSC 66: single parameter
func TestOSC66SingleParameter(t *testing.T) {
	p := NewParser()
	input := "66;s=2;kurwa"
	feed(p, input)
	cmd := as[KittyTextSizing](t, p.End(0x1B))
	eq(t, cmd.Scale, 2)
	eq(t, cmd.Text, "kurwa")
}

// zig: terminal/osc/parsers/kitty_text_sizing.zig: OSC 66: multiple parameters
func TestOSC66MultipleParameters(t *testing.T) {
	p := NewParser()
	input := "66;s=2:w=7:n=13:d=15:v=1:h=2;long"
	feed(p, input)
	cmd := as[KittyTextSizing](t, p.End(0x1B))
	eq(t, cmd.Scale, 2)
	eq(t, cmd.Width, 7)
	eq(t, cmd.Numerator, 13)
	eq(t, cmd.Denominator, 15)
	eq(t, cmd.VAlign, VAlignBottom)
	eq(t, cmd.HAlign, HAlignCenter)
	eq(t, cmd.Text, "long")
}

// zig: terminal/osc/parsers/kitty_text_sizing.zig: OSC 66: scale is zero
func TestOSC66ScaleIsZero(t *testing.T) {
	p := NewParser()
	input := "66;s=0;nope"
	feed(p, input)
	cmd := as[KittyTextSizing](t, p.End(0x1B))
	eq(t, cmd.Scale, 1)
}

// zig: terminal/osc/parsers/kitty_text_sizing.zig: OSC 66: invalid parameters
func TestOSC66InvalidParameters(t *testing.T) {
	p := NewParser()
	feed(p, "66;w=8:v=3:n=16;")
	cmd := as[KittyTextSizing](t, p.End(0x1B))
	eq(t, cmd.Width, 0)
	eq(t, cmd.VAlign, VAlignTop)
	eq(t, cmd.Numerator, 0)
}

// zig: terminal/osc/parsers/kitty_text_sizing.zig: OSC 66: UTF-8
func TestOSC66UTF8(t *testing.T) {
	p := NewParser()
	input := "66;;👻魑魅魍魉ゴースッティ"
	feed(p, input)
	cmd := as[KittyTextSizing](t, p.End(0x1B))
	eq(t, cmd.Text, "👻魑魅魍魉ゴースッティ")
}

// zig: terminal/osc/parsers/kitty_text_sizing.zig: OSC 66: unsafe UTF-8
func TestOSC66UnsafeUTF8(t *testing.T) {
	p := NewParser()
	input := "66;;\n"
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/kitty_text_sizing.zig: OSC 66: overlong UTF-8
func TestOSC66OverlongUTF8(t *testing.T) {
	p := NewParser()
	feed(p, "66;;")
	feed(p, strings.Repeat("bobr", 1025))
	wantNil(t, p.End(0x1B))
}
