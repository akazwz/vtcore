// Ported from Ghostty src/terminal/osc/parsers/kitty_dnd_protocol.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import "strings"

// KittyDnd is the kitty drag and drop protocol (OSC 72). Only the raw metadata
// and payload are captured here, since the protocol is stateful. See
// https://sw.kovidgoyal.net/kitty/dnd-protocol/.
type KittyDnd struct {
	Metadata string

	// Payload is meaningful if HasPayload is true. No payload is different
	// from an empty one.
	Payload    string
	HasPayload bool

	Terminator Terminator
}

func (KittyDnd) isCommand() {}

// parseKittyDnd parses OSC 72.
func (p *Parser) parseKittyDnd(terminator byte) Command {
	data, ok := p.data()
	if !ok {
		return nil
	}
	cmd := KittyDnd{Terminator: terminatorOf(terminator)}
	cmd.Metadata, cmd.Payload, cmd.HasPayload = strings.Cut(string(data), ";")
	return cmd
}
