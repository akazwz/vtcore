// Ported from Ghostty src/terminal/osc/parsers/kitty_text_sizing.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"strings"

	"github.com/akazwz/vtcore/internal/num"
)

const maxTextSizingPayload = 4096

// VAlign is a vertical alignment.
type VAlign uint8

// The vertical alignments.
const (
	VAlignTop VAlign = iota
	VAlignBottom
	VAlignCenter
)

// HAlign is a horizontal alignment.
type HAlign uint8

// The horizontal alignments.
const (
	HAlignLeft HAlign = iota
	HAlignRight
	HAlignCenter
)

// KittyTextSizing is the kitty text sizing protocol (OSC 66). See
// https://sw.kovidgoyal.net/kitty/text-sizing-protocol/.
type KittyTextSizing struct {
	Scale       uint8 // 1 to 7
	Width       uint8 // 0 to 7, 0 means default
	Numerator   uint8 // 0 to 15
	Denominator uint8 // 0 to 15
	VAlign      VAlign
	HAlign      HAlign
	Text        string
}

func (KittyTextSizing) isCommand() {}

// update sets a field. Unknown keys and invalid values are ignored.
func (c *KittyTextSizing) update(key byte, value string) {
	n, err := num.Uint(value, 10, 15)
	if err != nil {
		return
	}
	v := uint8(n)
	switch {
	case key == 's' && v >= 1 && v <= 7:
		c.Scale = v
	case key == 'w' && v <= 7:
		c.Width = v
	case key == 'n':
		c.Numerator = v
	case key == 'd':
		c.Denominator = v
	case key == 'v' && v <= uint8(VAlignCenter):
		c.VAlign = VAlign(v)
	case key == 'h' && v <= uint8(HAlignCenter):
		c.HAlign = HAlign(v)
	}
}

// parseKittyTextSizing parses OSC 66.
func (p *Parser) parseKittyTextSizing(byte) Command {
	data, ok := p.terminated()
	if !ok {
		return nil
	}
	args, payload, ok := strings.Cut(string(data), ";")
	if !ok || len(payload) > maxTextSizingPayload || !isSafeUTF8(payload) {
		return p.invalid()
	}
	cmd := KittyTextSizing{Scale: 1, Text: payload}
	for kv := range strings.SplitSeq(args, ":") {
		parts := strings.Split(kv, "=")
		if len(parts[0]) == 1 && len(parts) >= 2 {
			cmd.update(parts[0][0], parts[1])
		}
	}
	return cmd
}
