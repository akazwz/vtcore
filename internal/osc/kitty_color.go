// Ported from Ghostty src/terminal/kitty/color.zig and src/terminal/osc/parsers/kitty_color.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"slices"
	"strconv"
	"strings"

	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/num"
)

// KittyColor is the kitty color protocol (OSC 21). See
// https://sw.kovidgoyal.net/kitty/color-stack/#id1.
type KittyColor struct {
	Requests   []KittyColorRequest
	Terminator Terminator
}

func (KittyColor) isCommand() {}

// KittyColorRequest is one request of a [KittyColor]. Kind is ColorSet,
// ColorQuery, or ColorReset.
type KittyColorRequest struct {
	Kind  ColorRequestKind
	Key   KittyColorKey
	Color color.RGB
}

// KittyColorSpecial is a color that is not in the palette.
type KittyColorSpecial uint8

// The special colors.
const (
	KittyForeground KittyColorSpecial = iota
	KittyBackground
	KittySelectionForeground
	KittySelectionBackground
	KittyCursor
	KittyCursorText
	KittyVisualBell
	KittySecondTransparentBackground
)

var kittyColorSpecials = []string{
	"foreground",
	"background",
	"selection_foreground",
	"selection_background",
	"cursor",
	"cursor_text",
	"visual_bell",
	"second_transparent_background",
}

// KittyColorKey is a palette index, or a special color if IsSpecial is true.
type KittyColorKey struct {
	IsSpecial bool
	Palette   uint8
	Special   KittyColorSpecial
}

// maxKittyColorKeys is the number of palette indexes, less one, plus the
// number of special colors.
var maxKittyColorKeys = 255 + len(kittyColorSpecials)

// ParseKittyColorKey parses a key.
func ParseKittyColorKey(s string) (KittyColorKey, bool) {
	if i := slices.Index(kittyColorSpecials, s); i >= 0 {
		return KittyColorKey{IsSpecial: true, Special: KittyColorSpecial(i)}, true
	}
	n, err := num.Uint(s, 10, 255)
	return KittyColorKey{Palette: uint8(n)}, err == nil
}

// HasTerminalQueryColor reports whether terminals have built-in state for this
// key. Other special colors are valid, but a terminal does not store them.
func (k KittyColorKey) HasTerminalQueryColor() bool {
	if !k.IsSpecial {
		return true
	}
	switch k.Special {
	case KittyForeground, KittyBackground, KittyCursor:
		return true
	}
	return false
}

func (k KittyColorKey) String() string {
	if k.IsSpecial {
		return kittyColorSpecials[k.Special]
	}
	return strconv.Itoa(int(k.Palette))
}

// parseKittyColor parses OSC 21.
func (p *Parser) parseKittyColor(terminator byte) Command {
	data, ok := p.data()
	if !ok {
		return nil
	}
	cmd := KittyColor{Terminator: terminatorOf(terminator)}
	for kv := range strings.SplitSeq(string(data), ";") {
		if len(cmd.Requests) >= maxKittyColorKeys*2 {
			return p.invalid()
		}
		k, value, _ := strings.Cut(kv, "=")
		key, ok := ParseKittyColorKey(k)
		if !ok {
			continue
		}
		req := KittyColorRequest{Key: key}
		switch value = strings.Trim(value, " "); value {
		case "":
			req.Kind = ColorReset
		case "?":
			req.Kind = ColorQuery
		default:
			c, err := color.ParseRGB(value)
			if err != nil {
				continue
			}
			req.Kind, req.Color = ColorSet, c
		}
		cmd.Requests = append(cmd.Requests, req)
	}
	return cmd
}
