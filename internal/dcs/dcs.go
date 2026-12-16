// Ported from Ghostty src/terminal/dcs.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package dcs handles device control strings.
package dcs

import (
	"fmt"
	"iter"
	"strings"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/parser"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/sgr"
)

// DefaultMaxBytes is the default of [Handler.MaxBytes].
const DefaultMaxBytes = 1024 * 1024

// Handler collects a device control string. Use [NewHandler]. The methods are
// called with the actions of a stream.
type Handler struct {
	// MaxBytes is the limit of the contents. Longer strings are ignored.
	MaxBytes int

	state state
	data  []byte
}

type state uint8

const (
	inactive state = iota
	// ignore is an unknown string, or one that is too long.
	ignore
	xtgettcap
	decrqss
)

// NewHandler returns a handler.
func NewHandler() *Handler { return &Handler{MaxBytes: DefaultMaxBytes} }

// Hook starts a string.
func (h *Handler) Hook(d parser.DCS) {
	if h.state != inactive {
		panic("dcs: already in a string")
	}
	h.state = ignore
	if d.Final != 'q' {
		return
	}
	switch string(d.Intermediates) {
	case "+":
		h.state = xtgettcap
	case "$":
		h.state = decrqss
	}
}

// Put adds a byte.
func (h *Handler) Put(c byte) {
	limit := h.MaxBytes
	switch h.state {
	case inactive, ignore:
		return
	case decrqss:
		// Nothing is longer.
		limit = 3
	}
	if len(h.data) >= limit {
		h.state, h.data = ignore, nil
		return
	}
	h.data = append(h.data, c)
}

// Unhook ends the string. It returns the command, or nil.
func (h *Handler) Unhook() Command {
	st, data := h.state, h.data
	h.state, h.data = inactive, nil
	switch st {
	case xtgettcap:
		for i, c := range data {
			if c >= 'a' && c <= 'z' {
				data[i] = c - 'a' + 'A'
			}
		}
		return XTGETTCAP(data)
	case decrqss:
		switch string(data) {
		case "m":
			return RequestSGR
		case "r":
			return RequestDECSTBM
		case "s":
			return RequestDECSLRM
		case " q":
			return RequestDECSCUSR
		case ">4m": // XTQMODKEYS, only for modifyOtherKeys
			return RequestModifyOtherKeys
		}
		return RequestNone
	}
	return nil
}

// Command is an [XTGETTCAP] or a [DECRQSS].
type Command interface{ isCommand() }

func (XTGETTCAP) isCommand() {}
func (DECRQSS) isCommand()   {}

// XTGETTCAP is a request for terminfo values. It has the names in upper case
// hex, which may be invalid, with semicolons.
type XTGETTCAP string

// Keys returns the names. They are not decoded, so that they can be compared
// with constants.
func (x XTGETTCAP) Keys() iter.Seq[string] {
	return func(yield func(string) bool) {
		for rest := string(x); rest != ""; {
			var key string
			key, rest, _ = strings.Cut(rest, ";")
			if !yield(key) {
				return
			}
		}
	}
}

// DECRQSS is a request for a setting.
type DECRQSS uint8

// Settings. RequestNone is an unknown one.
const (
	RequestNone DECRQSS = iota
	RequestSGR
	RequestDECSCUSR
	RequestDECSTBM
	RequestDECSLRM
	RequestModifyOtherKeys
)

// Settings are the values for the replies to DECRQSS.
type Settings struct {
	Pen         page.Style
	CursorShape screen.CursorStyle
	CursorBlink bool
	Region      point.Region

	// LeftAndRightMargin is the mode EnableLeftAndRightMargin.
	LeftAndRightMargin bool

	// ModifyOtherKeys is the report of XTQMODKEYS without CSI.
	ModifyOtherKeys string
}

// Append appends the reply.
func (r DECRQSS) Append(b []byte, s Settings) []byte {
	var v string
	switch r {
	case RequestSGR:
		v = string(AppendAttributes(nil, s.Pen)) + "m"
	case RequestDECSCUSR:
		n := 0
		switch s.CursorShape {
		case screen.CursorBlock, screen.CursorBlockHollow:
			n = 1
		case screen.CursorUnderline:
			n = 3
		case screen.CursorBar:
			n = 5
		}
		if !s.CursorBlink {
			n++
		}
		v = fmt.Sprintf("%d q", n)
	case RequestDECSTBM:
		v = fmt.Sprintf("%d;%dr", s.Region.Top+1, s.Region.Bottom+1)
	case RequestDECSLRM:
		if s.LeftAndRightMargin {
			v = fmt.Sprintf("%d;%ds", s.Region.Left+1, s.Region.Right+1)
		}
	case RequestModifyOtherKeys:
		v = s.ModifyOtherKeys
	}
	valid := 0
	if v != "" {
		valid = 1
	}
	return fmt.Appendf(b, "\x1bP%d$r%s\x1b\\", valid, v)
}

// AppendAttributes appends the parameters of SGR for a style. They start with a
// 0, see https://vt100.net/docs/vt510-rm/DECRPSS.
func AppendAttributes(b []byte, s page.Style) []byte {
	b = append(b, '0')
	for _, a := range []struct {
		flag page.StyleFlags
		n    int
	}{
		{page.Bold, 1},
		{page.Faint, 2},
		{page.Italic, 3},
		{0, 4},
		{page.Overline, 53},
		{page.Blink, 5},
		{page.Inverse, 7},
		{page.Invisible, 8},
		{page.Strikethrough, 9},
	} {
		switch u := s.Flags.Underline(); {
		case a.n == 4 && u == sgr.UnderlineSingle:
			b = append(b, ";4"...)
		case a.n == 4 && u != sgr.UnderlineNone:
			b = fmt.Appendf(b, ";4:%d", u)
		case s.Flags&a.flag != 0:
			b = fmt.Appendf(b, ";%d", a.n)
		}
	}
	b = appendColor(b, s.Fg, 30, 90)
	return appendColor(b, s.Bg, 40, 100)
}

// appendColor appends a color. base and bright are the parameters of the first
// two groups of 8 colors.
func appendColor(b []byte, c page.Color, base, bright int) []byte {
	switch c.Kind() {
	case page.ColorPalette:
		switch i := int(c.Palette()); {
		case i >= 16:
			return fmt.Appendf(b, ";%d:5:%d", base+8, i)
		case i >= 8:
			return fmt.Appendf(b, ";%d", bright+i-8)
		default:
			return fmt.Appendf(b, ";%d", base+i)
		}
	case page.ColorRGB:
		rgb := c.RGB()
		return fmt.Appendf(b, ";%d:2::%d:%d:%d", base+8, rgb.R, rgb.G, rgb.B)
	}
	return b
}
