// Ported from Ghostty src/unicode/{main,props_uucode}.zig and
// src/simd/codepoint_width.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package unicode

import (
	"testing"

	"github.com/akazwz/vtcore/internal/unicode/ucd"
)

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

// zig: unicode/main.zig: codepointWidth
func TestWidth(t *testing.T) {
	// Narrow (width 1)
	eq(t, Width('a'), 1)
	eq(t, Width(' '), 1)
	eq(t, Width(0x10FFFF), 1) // max codepoint

	// C0/C1 control characters (width 0)
	eq(t, Width(0x00), 0) // NUL
	eq(t, Width(0x07), 0) // BEL
	eq(t, Width(0x1B), 0) // ESC
	eq(t, Width(0x7F), 0) // DEL
	eq(t, Width(0x80), 0) // C1 PAD

	// Zero-width codepoints
	eq(t, Width(0x0301), 0) // combining acute
	eq(t, Width(0x200B), 0) // zero width space
	eq(t, Width(0x200D), 0) // ZWJ
	eq(t, Width(0xFE0F), 0) // VS16
	eq(t, Width(0xD800), 0) // surrogate

	// Wide (width 2)
	eq(t, Width(0x4E00), 2)  // CJK ideograph
	eq(t, Width(0xFF21), 2)  // fullwidth A
	eq(t, Width(0xAC00), 2)  // Hangul syllable
	eq(t, Width(0x1F600), 2) // emoji
	eq(t, Width(0x1F1E6), 2) // regional indicator
	eq(t, Width(0x2E3B), 2)  // three-em dash (clamped)
}

// zig: simd/codepoint_width.zig: codepointWidth basic
func TestWidthBasic(t *testing.T) {
	eq(t, Width('a'), 1)
	eq(t, Width(0x100), 1)   // Ā
	eq(t, Width(0x3400), 2)  // 㐀
	eq(t, Width(0x2E3A), 2)  // ⸺
	eq(t, Width(0x1F1E6), 2) // 🇦
	eq(t, Width(0x4E00), 2)  // 一
	eq(t, Width(0xF900), 2)  // 豈
	eq(t, Width(0x20000), 2) // 𠀀
	eq(t, Width(0x30000), 2) // 𠀀
}

// The source compares only the width, from U+0100. This compares everything.
//
// zig: unicode/props_uucode.zig: unicode props: tables match uucode
func TestTablesMatchUCD(t *testing.T) {
	props, err := ucd.Derive()
	if err != nil {
		t.Fatal(err)
	}
	for cp := range uint32(1 << 21) {
		want := ucd.Properties{Width: 1, WidthZeroInGrapheme: true}
		if cp < ucd.NumCodepoints {
			want = props[cp]
		}
		p := Lookup(cp)
		got := ucd.Properties{
			Width:               p.Width(),
			WidthZeroInGrapheme: p.WidthZeroInGrapheme(),
			GraphemeBreak:       ucd.GraphemeBreak(p.GraphemeBreak()),
			EmojiVSBase:         p.EmojiVSBase(),
		}
		if got != want {
			t.Fatalf("U+%04X: got %+v, want %+v", cp, got, want)
		}
	}
}

// TestTablesArePowersOfTwo checks what Lookup relies on to leave out its
// bounds checks: masking with the lengths changes no index.
func TestTablesArePowersOfTwo(t *testing.T) {
	for _, n := range []int{len(stage1), len(stage2), len(stage3)} {
		if n&(n-1) != 0 {
			t.Fatalf("a table of %d entries", n)
		}
	}
	for cp := uint32(0); cp < 1<<21; cp++ {
		if i := uint32(stage1[cp>>8]) + cp&0xFF; i >= uint32(len(stage2)) || stage2[i] >= uint16(len(stage3)) {
			t.Fatalf("%#x: index out of the tables", cp)
		}
	}
}
