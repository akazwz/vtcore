// Ported from Ghostty src/terminal/snapshot/style.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"

	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/sgr"
)

const styleEncodedLen = 16

const (
	styleColorNone    uint8 = 0
	styleColorPalette uint8 = 1
	styleColorRGB     uint8 = 2
)

var (
	// ErrInvalidColorKind means a wire color kind is outside version 1 (0..2).
	ErrInvalidColorKind = errors.New("snapshot: invalid style color kind")

	// ErrInvalidColor means unused bytes of a wire color are non-zero.
	ErrInvalidColor = errors.New("snapshot: invalid style color padding")

	// ErrInvalidUnderline means a wire underline kind is outside 0..5.
	ErrInvalidUnderline = errors.New("snapshot: invalid style underline")

	// ErrInvalidStyleFlags means reserved bits 11..15 of wire style flags are set.
	ErrInvalidStyleFlags = errors.New("snapshot: invalid style flags")

	// ErrInvalidReserved means trailing reserved bytes 14..15 of a style entry are non-zero.
	ErrInvalidReserved = errors.New("snapshot: invalid style reserved bytes")
)

func encodeStyleBuf(dst *[styleEncodedLen]byte, s page.Style) {
	*dst = [styleEncodedLen]byte{}
	encodeStyleColor(dst[0:4], s.Fg)
	encodeStyleColor(dst[4:8], s.Bg)
	encodeStyleColor(dst[8:12], s.Underline)

	var flags uint16
	if s.Flags&page.Bold != 0 {
		flags |= 1 << 0
	}
	if s.Flags&page.Italic != 0 {
		flags |= 1 << 1
	}
	if s.Flags&page.Faint != 0 {
		flags |= 1 << 2
	}
	if s.Flags&page.Blink != 0 {
		flags |= 1 << 3
	}
	if s.Flags&page.Inverse != 0 {
		flags |= 1 << 4
	}
	if s.Flags&page.Invisible != 0 {
		flags |= 1 << 5
	}
	if s.Flags&page.Strikethrough != 0 {
		flags |= 1 << 6
	}
	if s.Flags&page.Overline != 0 {
		flags |= 1 << 7
	}
	flags |= uint16(s.Flags.Underline()) << 8
	binary.LittleEndian.PutUint16(dst[12:14], flags)
}

func encodeStyle(s page.Style, w *bytes.Buffer) error {
	var buf [styleEncodedLen]byte
	encodeStyleBuf(&buf, s)
	return writeBytes(w, buf[:])
}

func decodeStyle(r io.Reader) (page.Style, error) {
	var buf [styleEncodedLen]byte
	if err := readSmall(r, buf[:]); err != nil {
		return page.Style{}, err
	}
	return parseStyle(&buf)
}

func decodeStyleOrDiscard(r io.Reader) (page.Style, error) {
	var buf [styleEncodedLen]byte
	if err := readSmall(r, buf[:]); err != nil {
		return page.Style{}, err
	}
	return parseStyle(&buf)
}

func decodeStyleOrNull(r io.Reader) (page.Style, bool, error) {
	s, err := decodeStyleOrDiscard(r)
	if err == nil {
		return s, true, nil
	}
	switch {
	case errors.Is(err, ErrInvalidColorKind),
		errors.Is(err, ErrInvalidColor),
		errors.Is(err, ErrInvalidUnderline),
		errors.Is(err, ErrInvalidStyleFlags),
		errors.Is(err, ErrInvalidReserved):
		return page.Style{}, false, nil
	default:
		return page.Style{}, false, err
	}
}

func parseStyleOrNull(src *[styleEncodedLen]byte) (page.Style, bool) {
	s, err := parseStyle(src)
	if err != nil {
		return page.Style{}, false
	}
	return s, true
}

func parseStyle(src *[styleEncodedLen]byte) (page.Style, error) {
	fg, err := parseStyleColor(src[0:4])
	if err != nil {
		return page.Style{}, err
	}
	bg, err := parseStyleColor(src[4:8])
	if err != nil {
		return page.Style{}, err
	}
	ulColor, err := parseStyleColor(src[8:12])
	if err != nil {
		return page.Style{}, err
	}

	rawFlags := binary.LittleEndian.Uint16(src[12:14])
	if rawFlags>>11 != 0 {
		return page.Style{}, ErrInvalidStyleFlags
	}
	rawUL := (rawFlags >> 8) & 0x7
	if rawUL > uint16(sgr.UnderlineDashed) {
		return page.Style{}, ErrInvalidUnderline
	}
	if binary.LittleEndian.Uint16(src[14:16]) != 0 {
		return page.Style{}, ErrInvalidReserved
	}

	var flags page.StyleFlags
	if rawFlags&(1<<0) != 0 {
		flags |= page.Bold
	}
	if rawFlags&(1<<1) != 0 {
		flags |= page.Italic
	}
	if rawFlags&(1<<2) != 0 {
		flags |= page.Faint
	}
	if rawFlags&(1<<3) != 0 {
		flags |= page.Blink
	}
	if rawFlags&(1<<4) != 0 {
		flags |= page.Inverse
	}
	if rawFlags&(1<<5) != 0 {
		flags |= page.Invisible
	}
	if rawFlags&(1<<6) != 0 {
		flags |= page.Strikethrough
	}
	if rawFlags&(1<<7) != 0 {
		flags |= page.Overline
	}
	flags |= page.UnderlineFlags(sgr.UnderlineStyle(rawUL))

	return page.Style{
		Fg:        fg,
		Bg:        bg,
		Underline: ulColor,
		Flags:     flags,
	}, nil
}

func encodeStyleColor(dst []byte, c page.Color) {
	switch c.Kind() {
	case page.ColorNone:
		dst[0] = styleColorNone
	case page.ColorPalette:
		dst[0] = styleColorPalette
		dst[1] = c.Palette()
	case page.ColorRGB:
		rgb := c.RGB()
		dst[0] = styleColorRGB
		dst[1] = rgb.R
		dst[2] = rgb.G
		dst[3] = rgb.B
	}
}

func parseStyleColor(src []byte) (page.Color, error) {
	switch src[0] {
	case styleColorNone:
		if src[1] != 0 || src[2] != 0 || src[3] != 0 {
			return 0, ErrInvalidColor
		}
		return 0, nil
	case styleColorPalette:
		if src[2] != 0 || src[3] != 0 {
			return 0, ErrInvalidColor
		}
		return page.PaletteColor(src[1]), nil
	case styleColorRGB:
		return page.RGBColor(color.RGB{R: src[1], G: src[2], B: src[3]}), nil
	default:
		return 0, ErrInvalidColorKind
	}
}
