// Ported from Ghostty src/terminal/apc.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package apc handles application program commands.
package apc

import (
	"github.com/akazwz/vtcore/internal/apc/glyph"
	"github.com/akazwz/vtcore/internal/kitty/graphics"
)

// Protocol is a protocol in application program commands.
type Protocol uint8

const (
	Kitty Protocol = iota
	Glyph
	protocols
)

// DefaultMaxBytes are the default limits. Images can be very large. Glyphs are
// small.
var DefaultMaxBytes = [protocols]int{Kitty: 65 * 1024 * 1024, Glyph: 1024 * 1024}

// Handler collects a command. Use [NewHandler]. The methods are called with the
// actions of a stream.
type Handler struct {
	// UnknownMaxBytes is the most bytes to keep from commands of other
	// protocols. 0 discards them.
	UnknownMaxBytes int

	// MaxBytes are the limits of the protocols.
	MaxBytes [protocols]int

	// Disabled protocols are ignored, and not unknown.
	Disabled [protocols]bool

	state state

	// id is the start of the command, until the protocol is known.
	id      []byte
	kitty   *graphics.CommandParser
	glyph   *glyph.CommandParser
	unknown Unknown
}

type state uint8

const (
	inactive state = iota
	// ignore is a command that is not known, or not valid.
	ignore
	// identify is before the protocol is known. It is Kitty after a G, and
	// otherwise depends on the bytes before a semicolon.
	identify
	kitty
	glyphs
	unknown
)

// NewHandler returns a handler.
func NewHandler() *Handler { return &Handler{MaxBytes: DefaultMaxBytes} }

// Start starts a command.
func (h *Handler) Start() {
	h.reset()
	h.state = identify
}

func (h *Handler) reset() {
	h.state = inactive
	h.id, h.kitty, h.glyph, h.unknown = h.id[:0], nil, nil, Unknown{}
}

// Put adds bytes.
func (h *Handler) Put(b []byte) {
	for h.state == identify && len(b) > 0 {
		h.identify(b[0])
		b = b[1:]
	}
	if len(b) == 0 {
		return
	}
	var err error
	switch h.state {
	case inactive:
		panic("apc: no command")
	case kitty:
		err = h.kitty.FeedSlice(b)
	case glyphs:
		err = h.glyph.FeedSlice(b)
	case unknown:
		h.keep(b)
	}
	if err != nil {
		h.reset()
		h.state = ignore
	}
}

func (h *Handler) identify(c byte) {
	switch {
	case len(h.id) == 0 && c == 'G':
		h.state = ignore
		if !h.Disabled[Kitty] {
			h.state = kitty
			h.kitty = graphics.NewCommandParser(h.MaxBytes[Kitty])
		}
		return

	case c == ';' && string(h.id) == glyph.Identifier:
		h.state = ignore
		if !h.Disabled[Glyph] {
			h.state = glyphs
			h.glyph = glyph.NewCommandParser(h.MaxBytes[Glyph])
		}
		return
	}

	// Anything else that is not the start of an identifier is unknown. The
	// source waits for a semicolon or too many bytes if it is not kept.
	i := len(h.id)
	h.id = append(h.id, c)
	if i < len(glyph.Identifier) && c == glyph.Identifier[i] {
		return
	}
	h.state = ignore
	if h.UnknownMaxBytes > 0 {
		h.state = unknown
		h.keep(h.id)
	}
}

// keep keeps bytes of an unknown command.
func (h *Handler) keep(b []byte) {
	n := min(len(b), h.UnknownMaxBytes-len(h.unknown.Content))
	if n < len(b) {
		h.unknown.Truncated = true
	}
	h.unknown.Content = append(h.unknown.Content, b[:n]...)
}

// End ends the command, and returns it or nil. A command that was canceled must
// be discarded.
func (h *Handler) End() Command {
	defer h.reset()
	switch h.state {
	case inactive:
		panic("apc: no command")
	case kitty:
		if c, err := h.kitty.Complete(); err == nil {
			return KittyCommand(c)
		}
	case glyphs:
		if r, err := h.glyph.Complete(); err == nil {
			return GlyphCommand{r}
		}
	case unknown:
		return h.unknown
	}
	return nil
}

// Command is a [KittyCommand], [GlyphCommand], or [Unknown].
type Command interface{ isCommand() }

func (KittyCommand) isCommand() {}
func (GlyphCommand) isCommand() {}
func (Unknown) isCommand()      {}

// KittyCommand is a command of the Kitty graphics protocol.
type KittyCommand graphics.Command

// GlyphCommand is a request of the glyph protocol.
type GlyphCommand struct{ glyph.Request }

// Unknown is a command of another protocol.
type Unknown struct {
	Content []byte
	// Truncated is true if Content is only the beginning.
	Truncated bool
}
