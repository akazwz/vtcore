// Ported from Ghostty src/terminal/apc/glyph/request.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package glyph has the glyph protocol, with which programs can draw glyphs for
// codepoints of the private use areas, see
// https://raw.githubusercontent.com/raphamorim/rio/779dba839dbb76c551f2efa852b82a2ed669101b/specs/glyph-protocol.md
package glyph

import (
	"encoding/base64"
	"errors"
	"math"
	"strings"

	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/num"
)

// Identifier is the identifier of the protocol in an APC.
const Identifier = "25a1"

// maxPayload is the limit of a decoded payload in the specification.
const maxPayload = 64 * 1024

// Errors of [CommandParser].
var (
	ErrInvalidFormat = errors.New("glyph: invalid request")
	ErrTooLong       = errors.New("glyph: request is too long")
)

// CommandParser parses a request. Use [NewCommandParser].
type CommandParser struct {
	data  []byte
	limit int
}

// NewCommandParser returns a parser with a limit of bytes.
func NewCommandParser(limit int) *CommandParser { return &CommandParser{limit: limit} }

// Feed adds a byte. The first one is after the identifier and a semicolon.
func (p *CommandParser) Feed(c byte) error { return p.FeedSlice([]byte{c}) }

// FeedSlice adds bytes.
func (p *CommandParser) FeedSlice(b []byte) error {
	if len(p.data)+len(b) > p.limit {
		return ErrTooLong
	}
	p.data = append(p.data, b...)
	return nil
}

// Complete returns the request.
func (p *CommandParser) Complete() (Request, error) {
	s := string(p.data)
	// A verb without options has no semicolon.
	if len(s) == 1 {
		s += ";"
	}
	return ParseRequest(s)
}

// ParseRequest parses a verb with a semicolon and options.
func ParseRequest(s string) (Request, error) {
	if len(s) < 2 || s[1] != ';' {
		return nil, ErrInvalidFormat
	}
	opts := options(s[2:])
	switch s[0] {
	case 's':
		return Support{}, nil
	case 'q':
		return Query{opts}, nil
	case 'r':
		i := strings.LastIndexByte(s[2:], ';')
		if i < 0 {
			return nil, ErrInvalidFormat
		}
		return Register{opts[:i], s[2+i+1:]}, nil
	case 'c':
		return Clear{opts}, nil
	}
	return nil, ErrInvalidFormat
}

// Request is a [Support], [Query], [Register], or [Clear].
type Request interface{ isRequest() }

func (Support) isRequest()  {}
func (Query) isRequest()    {}
func (Register) isRequest() {}
func (Clear) isRequest()    {}

// options are options that are decoded when they are used.
type options string

// value returns the last value of an option.
func (o options) value(key string) (v string, ok bool) {
	for opt := range strings.SplitSeq(string(o), ";") {
		if k, val, found := strings.Cut(opt, "="); found && k == key {
			v, ok = val, true
		}
	}
	return v, ok
}

func (o options) codepoint() (cp uint32, ok bool) {
	v, ok := o.value("cp")
	if !ok {
		return 0, false
	}
	n, err := num.Zig(v, 16, 0, 1<<21-1)
	return uint32(n), err == nil
}

// number is an option that is def if it is missing. ok is false if it is not
// valid.
func (o options) number(key string, def uint32) (n uint32, ok bool) {
	v, ok := o.value(key)
	if !ok {
		return def, true
	}
	i, err := num.Zig(v, 10, 0, math.MaxUint32)
	return uint32(i), err == nil
}

// enum is an option that is one of some values, and their index is the result.
func (o options) enum(key string, def uint8, values ...string) (i uint8, ok bool) {
	v, ok := o.value(key)
	if !ok {
		return def, true
	}
	return index(v, values...)
}

func index(v string, values ...string) (i uint8, ok bool) {
	for i, s := range values {
		if s == v {
			return uint8(i), true
		}
	}
	return 0, false
}

// Support asks for the formats that are supported.
type Support struct{}

// Query asks how a codepoint is drawn.
type Query struct{ options options }

// Codepoint returns the codepoint. ok is false if there is no valid one.
func (q Query) Codepoint() (cp uint32, ok bool) { return q.options.codepoint() }

// Clear removes registrations.
type Clear struct{ options options }

// Codepoint returns the codepoint. ok is false if there is no valid one.
func (c Clear) Codepoint() (cp uint32, ok bool) { return c.options.codepoint() }

// HasCodepoint reports whether there is a codepoint, also if it is not valid.
func (c Clear) HasCodepoint() bool {
	_, ok := c.options.value("cp")
	return ok
}

// Register registers a glyph. Options that are missing have the default of the
// protocol. For those that are not valid, ok is false.
type Register struct {
	options options

	// Payload is the glyph as base64. It can be invalid.
	Payload string
}

// Codepoint returns the codepoint. There is no default.
func (r Register) Codepoint() (cp uint32, ok bool) { return r.options.codepoint() }

// Format is the format of a payload.
type Format uint8

const (
	FormatGlyf Format = iota
	FormatColrV0
	FormatColrV1
)

// Format returns the format.
func (r Register) Format() (f Format, ok bool) {
	i, ok := r.options.enum("fmt", uint8(FormatGlyf), "glyf", "colrv0", "colrv1")
	return Format(i), ok
}

// Reply is which replies there are.
type Reply uint8

const (
	ReplyNone Reply = iota
	ReplyAll
	ReplyFailures
)

// Reply returns which replies there are. It is always valid.
func (r Register) Reply() Reply {
	i, ok := r.options.enum("reply", uint8(ReplyAll), "0", "1", "2")
	if !ok {
		return ReplyAll
	}
	return Reply(i)
}

// UnitsPerEm returns the size of the coordinate system.
func (r Register) UnitsPerEm() (n uint32, ok bool) { return r.options.number("upm", 1000) }

// AdvanceWidth returns the width in units. The default is UnitsPerEm.
func (r Register) AdvanceWidth() (n uint32, ok bool) { return r.orUnitsPerEm("aw") }

// LineHeight returns the height in units. The default is UnitsPerEm.
func (r Register) LineHeight() (n uint32, ok bool) { return r.orUnitsPerEm("lh") }

func (r Register) orUnitsPerEm(key string) (n uint32, ok bool) {
	if _, ok := r.options.value(key); !ok {
		return r.UnitsPerEm()
	}
	return r.options.number(key, 0)
}

// Width returns the number of cells, 1 or 2.
func (r Register) Width() (n uint8, ok bool) {
	i, ok := r.options.enum("width", 0, "1", "2")
	if !ok {
		return 0, false
	}
	return i + 1, true
}

// Size is how a glyph is scaled.
type Size uint8

const (
	SizeHeight Size = iota
	SizeAdvance
	SizeContain
	SizeCover
	SizeStretch
)

// Size returns how the glyph is scaled.
func (r Register) Size() (s Size, ok bool) {
	i, ok := r.options.enum("size", uint8(SizeHeight), "height", "advance", "contain", "cover", "stretch")
	return Size(i), ok
}

// Align is where a glyph is on an axis.
type Align uint8

const (
	AlignCenter Align = iota
	AlignStart
	AlignEnd
	AlignBaseline // vertical only
)

// Align returns where the glyph is.
func (r Register) Align() (horizontal, vertical Align, ok bool) {
	v, ok := r.options.value("align")
	if !ok {
		return AlignCenter, AlignCenter, true
	}
	h, v, found := strings.Cut(v, ",")
	if !found {
		return 0, 0, false
	}
	hi, ok1 := index(h, "center", "start", "end")
	vi, ok2 := index(v, "center", "start", "end", "baseline")
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return Align(hi), Align(vi), true
}

// Pad is the space at the edges, from 0 to 1.
type Pad struct{ Top, Right, Bottom, Left float64 }

// Pad returns the space at the edges. If it leaves no room, there is none.
func (r Register) Pad() (p Pad, ok bool) {
	v, ok := r.options.value("pad")
	if !ok {
		return Pad{}, true
	}
	parts := strings.Split(v, ",")
	if len(parts) != 4 {
		return Pad{}, false
	}
	for i, f := range []*float64{&p.Top, &p.Right, &p.Bottom, &p.Left} {
		if *f, ok = color.ParseFraction(parts[i]); !ok {
			return Pad{}, false
		}
	}
	if p.Left+p.Right >= 1 || p.Top+p.Bottom >= 1 {
		return Pad{}, true
	}
	return p, true
}

// Errors of [Register.Outline] and [NewEntry].
var (
	ErrPayloadTooLarge      = errors.New("glyph: payload too large")
	ErrMalformedPayload     = errors.New("glyph: malformed payload")
	ErrCompositeUnsupported = errors.New("glyph: composite unsupported")
	ErrHintingUnsupported   = errors.New("glyph: hinting unsupported")
)

// Outline decodes the payload. No slice of the result has more than maxBytes
// bytes.
func (r Register) Outline(maxBytes int) (Outline, error) {
	s := r.Payload
	// The padding is required.
	if len(s)%4 != 0 {
		return Outline{}, ErrMalformedPayload
	}
	size := len(s) / 4 * 3
	for i := range 2 {
		if len(s) > i && s[len(s)-1-i] == '=' {
			size--
		}
	}
	if size > maxPayload {
		return Outline{}, ErrPayloadTooLarge
	}
	// The decoder would skip these.
	if strings.ContainsAny(s, "\r\n") {
		return Outline{}, ErrMalformedPayload
	}
	b, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil {
		return Outline{}, ErrMalformedPayload
	}
	o, err := DecodeGlyf(b, maxBytes)
	switch err {
	case nil:
		return o, nil
	case errAllocation:
		return Outline{}, ErrPayloadTooLarge
	case errComposite:
		return Outline{}, ErrCompositeUnsupported
	case errInstructions:
		return Outline{}, ErrHintingUnsupported
	}
	return Outline{}, ErrMalformedPayload
}
