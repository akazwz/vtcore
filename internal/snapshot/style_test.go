// Ported from Ghostty src/terminal/snapshot/style.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"

	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/sgr"
)

// zig: terminal/snapshot/style.zig: golden encoding and decoding
func TestStyleGoldenEncodingAndDecoding(t *testing.T) {
	golden := mustLoadFixture(t, "style-v1.hex")
	val := page.Style{
		Fg:        0,
		Bg:        page.PaletteColor(0x7f),
		Underline: page.RGBColor(color.RGB{R: 0x12, G: 0x34, B: 0x56}),
		Flags: page.Bold | page.Italic | page.Faint | page.Blink |
			page.Inverse | page.Invisible | page.Strikethrough | page.Overline |
			page.UnderlineFlags(sgr.UnderlineCurly),
	}

	var buf bytes.Buffer
	if err := encodeStyle(val, &buf); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "style-v1.hex", golden, buf.Bytes())

	r := &oneByteReader{r: bytes.NewReader(golden)}
	got, err := decodeStyle(r)
	if err != nil {
		t.Fatal(err)
	}
	if got != val {
		t.Fatalf("decoded = %+v, want %+v", got, val)
	}
}

// zig: terminal/snapshot/style.zig: flag bit layout
func TestStyleFlagBitLayout(t *testing.T) {
	cases := []struct {
		flags page.StyleFlags
		want  uint16
	}{
		{page.Bold, 1 << 0},
		{page.Italic, 1 << 1},
		{page.Faint, 1 << 2},
		{page.Blink, 1 << 3},
		{page.Inverse, 1 << 4},
		{page.Invisible, 1 << 5},
		{page.Strikethrough, 1 << 6},
		{page.Overline, 1 << 7},
		{page.UnderlineFlags(sgr.UnderlineSingle), 1 << 8},
		{page.UnderlineFlags(sgr.UnderlineDouble), 2 << 8},
		{page.UnderlineFlags(sgr.UnderlineCurly), 3 << 8},
		{page.UnderlineFlags(sgr.UnderlineDotted), 4 << 8},
		{page.UnderlineFlags(sgr.UnderlineDashed), 5 << 8},
	}

	for _, tc := range cases {
		var buf [styleEncodedLen]byte
		encodeStyleBuf(&buf, page.Style{Flags: tc.flags})
		got := binary.LittleEndian.Uint16(buf[12:14])
		if got != tc.want {
			t.Fatalf("flags %v encoded as %#04x, want %#04x", tc.flags, got, tc.want)
		}
	}
}

// zig: terminal/snapshot/style.zig: reject invalid colors
func TestStyleRejectInvalidColors(t *testing.T) {
	for _, offset := range []int{0, 4, 8} {
		var invalid [styleEncodedLen]byte
		invalid[offset] = 3
		if _, err := decodeStyle(bytes.NewReader(invalid[:])); !errors.Is(err, ErrInvalidColorKind) {
			t.Fatalf("offset %d err = %v, want ErrInvalidColorKind", offset, err)
		}
	}

	var invalidNone [styleEncodedLen]byte
	invalidNone[1] = 1
	if _, err := decodeStyle(bytes.NewReader(invalidNone[:])); !errors.Is(err, ErrInvalidColor) {
		t.Fatalf("invalid none err = %v, want ErrInvalidColor", err)
	}

	var invalidPalette [styleEncodedLen]byte
	invalidPalette[0] = styleColorPalette
	invalidPalette[2] = 1
	if _, err := decodeStyle(bytes.NewReader(invalidPalette[:])); !errors.Is(err, ErrInvalidColor) {
		t.Fatalf("invalid palette err = %v, want ErrInvalidColor", err)
	}
}

// zig: terminal/snapshot/style.zig: reject invalid flags and reserved field
func TestStyleRejectInvalidFlagsAndReservedField(t *testing.T) {
	for _, ul := range []uint16{6, 7} {
		var invalid [styleEncodedLen]byte
		binary.LittleEndian.PutUint16(invalid[12:14], ul<<8)
		if _, err := decodeStyle(bytes.NewReader(invalid[:])); !errors.Is(err, ErrInvalidUnderline) {
			t.Fatalf("underline %d err = %v, want ErrInvalidUnderline", ul, err)
		}
	}

	var invalidFlags [styleEncodedLen]byte
	binary.LittleEndian.PutUint16(invalidFlags[12:14], 1<<11)
	if _, err := decodeStyle(bytes.NewReader(invalidFlags[:])); !errors.Is(err, ErrInvalidStyleFlags) {
		t.Fatalf("invalid flags err = %v, want ErrInvalidStyleFlags", err)
	}

	var invalidReserved [styleEncodedLen]byte
	binary.LittleEndian.PutUint16(invalidReserved[14:16], 1)
	if _, err := decodeStyle(bytes.NewReader(invalidReserved[:])); !errors.Is(err, ErrInvalidReserved) {
		t.Fatalf("invalid reserved err = %v, want ErrInvalidReserved", err)
	}
}

// zig: terminal/snapshot/style.zig: decodeOrDiscard preserves the next entry boundary
func TestStyleDecodeOrDiscardPreservesNextEntryBoundary(t *testing.T) {
	var raw [styleEncodedLen + 1]byte
	raw[0] = 3
	raw[styleEncodedLen] = 0xFF

	r := bytes.NewReader(raw[:])
	if _, err := decodeStyleOrDiscard(r); !errors.Is(err, ErrInvalidColorKind) {
		t.Fatalf("err = %v, want ErrInvalidColorKind", err)
	}
	next, err := readByte(r)
	if err != nil {
		t.Fatal(err)
	}
	if next != 0xFF {
		t.Fatalf("next byte = %#x, want 0xFF", next)
	}
}

// zig: terminal/snapshot/style.zig: decodeOrNull distinguishes semantic errors from truncation
func TestStyleDecodeOrNullDistinguishesSemanticErrorsFromTruncation(t *testing.T) {
	var invalid [styleEncodedLen]byte
	invalid[0] = 3

	_, ok, err := decodeStyleOrNull(bytes.NewReader(invalid[:]))
	if err != nil || ok {
		t.Fatalf("invalid semantic = (%v, %v), want (false, nil)", ok, err)
	}

	if _, _, err := decodeStyleOrNull(bytes.NewReader(invalid[:styleEncodedLen-1])); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated err = %v, want io.ErrUnexpectedEOF", err)
	}
}

// zig: terminal/snapshot/style.zig: reject every truncation
func TestStyleRejectEveryTruncation(t *testing.T) {
	var raw [styleEncodedLen]byte
	for l := range styleEncodedLen {
		if _, err := decodeStyle(bytes.NewReader(raw[:l])); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("len=%d err = %v, want io.ErrUnexpectedEOF", l, err)
		}
	}
}
