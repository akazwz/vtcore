// Ported from Ghostty src/terminal/kitty/color.zig and src/terminal/osc/parsers/kitty_color.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"slices"
	"testing"

	"github.com/akazwz/vtcore/internal/color"
)

// zig: terminal/kitty/color.zig: OSC: kitty color indexes reject digit separators
func TestKittyColorKeyDigitSeparators(t *testing.T) {
	wantNone(t, opt(ParseKittyColorKey("1_0")))
	wantSome(t, opt(ParseKittyColorKey("10")), KittyColorKey{Palette: 10})
	wantSome(t, opt(ParseKittyColorKey("selection_foreground")),
		KittyColorKey{IsSpecial: true, Special: KittySelectionForeground})
}

// zig: terminal/kitty/color.zig: OSC: kitty color protocol kind string
func TestKittyColorKeyString(t *testing.T) {
	special := func(s KittyColorSpecial) KittyColorKey {
		return KittyColorKey{IsSpecial: true, Special: s}
	}
	eq(t, special(KittyForeground).String(), "foreground")
	eq(t, KittyColorKey{Palette: 42}.String(), "42")

	eq(t, KittyColorKey{Palette: 42}.HasTerminalQueryColor(), true)
	eq(t, special(KittyForeground).HasTerminalQueryColor(), true)
	eq(t, special(KittySelectionBackground).HasTerminalQueryColor(), false)
}

const kittyColorInput = "21;foreground=?;background=rgb:f0/f8/ff;cursor=aliceblue;cursor_text;visual_bell=;selection_foreground=#xxxyyzz;selection_background=?;selection_background=#aabbcc;2=?;3=rgbi:1.0/1.0/1.0"

// zig: terminal/osc/parsers/kitty_color.zig: OSC 21: kitty color protocol
func TestOSC21(t *testing.T) {
	p := NewParser()
	feed(p, kittyColorInput)
	cmd := as[KittyColor](t, p.End(0x1B))

	special := func(s KittyColorSpecial) KittyColorKey {
		return KittyColorKey{IsSpecial: true, Special: s}
	}
	want := []KittyColorRequest{
		{Kind: ColorQuery, Key: special(KittyForeground)},
		{ColorSet, special(KittyBackground), color.RGB{R: 0xf0, G: 0xf8, B: 0xff}},
		{ColorSet, special(KittyCursor), color.RGB{R: 0xf0, G: 0xf8, B: 0xff}},
		{Kind: ColorReset, Key: special(KittyCursorText)},
		{Kind: ColorReset, Key: special(KittyVisualBell)},
		{Kind: ColorQuery, Key: special(KittySelectionBackground)},
		{ColorSet, special(KittySelectionBackground), color.RGB{R: 0xaa, G: 0xbb, B: 0xcc}},
		{Kind: ColorQuery, Key: KittyColorKey{Palette: 2}},
		{ColorSet, KittyColorKey{Palette: 3}, color.RGB{R: 0xff, G: 0xff, B: 0xff}},
	}
	if !slices.Equal(cmd.Requests, want) {
		t.Fatalf("got %v, want %v", cmd.Requests, want)
	}
}

// zig: terminal/osc/parsers/kitty_color.zig: OSC 21: kitty color protocol double reset
func TestOSC21DoubleReset(t *testing.T) {
	p := NewParser()
	feed(p, kittyColorInput)
	as[KittyColor](t, p.End(0x1B))
	p.Reset()
	p.Reset()
}

// zig: terminal/osc/parsers/kitty_color.zig: OSC 21: kitty color protocol reset after invalid
func TestOSC21ResetAfterInvalid(t *testing.T) {
	p := NewParser()
	feed(p, kittyColorInput)
	as[KittyColor](t, p.End(0x1B))
	p.Reset()
	eq(t, p.state, stateStart)
	p.Next('X')
	eq(t, p.state, stateInvalid)
	p.Reset()
}

// zig: terminal/osc/parsers/kitty_color.zig: OSC 21: kitty color protocol no key
func TestOSC21NoKey(t *testing.T) {
	p := NewParser()
	feed(p, "21;")
	eq(t, len(as[KittyColor](t, p.End(0x1B)).Requests), 0)
}
