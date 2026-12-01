// Ported from Ghostty src/terminal/osc/parsers/kitty_dnd_protocol.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"testing"
)

// zig: terminal/osc/parsers/kitty_dnd_protocol.zig: OSC 72: metadata only, no payload
func TestOSC72MetadataOnlyNoPayload(t *testing.T) {
	p := NewParser()
	input := "72;t=a"
	feed(p, input)
	cmd := as[KittyDnd](t, p.End(0x1B))
	eq(t, cmd.Metadata, "t=a")
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
}

// zig: terminal/osc/parsers/kitty_dnd_protocol.zig: OSC 72: metadata and empty payload
func TestOSC72MetadataAndEmptyPayload(t *testing.T) {
	p := NewParser()
	input := "72;t=a;"
	feed(p, input)
	cmd := as[KittyDnd](t, p.End(0x1B))
	eq(t, cmd.Metadata, "t=a")
	wantSome(t, opt(cmd.Payload, cmd.HasPayload), "")
}

// zig: terminal/osc/parsers/kitty_dnd_protocol.zig: OSC 72: metadata and non-empty payload
func TestOSC72MetadataAndNonEmptyPayload(t *testing.T) {
	p := NewParser()
	input := "72;t=a:i=5;text/plain text/uri-list"
	feed(p, input)
	cmd := as[KittyDnd](t, p.End(0x1B))
	eq(t, cmd.Metadata, "t=a:i=5")
	wantSome(t, opt(cmd.Payload, cmd.HasPayload), "text/plain text/uri-list")
}

// zig: terminal/osc/parsers/kitty_dnd_protocol.zig: OSC 72: empty metadata with payload
func TestOSC72EmptyMetadataWithPayload(t *testing.T) {
	p := NewParser()
	input := "72;;payload"
	feed(p, input)
	cmd := as[KittyDnd](t, p.End(0x1B))
	eq(t, cmd.Metadata, "")
	wantSome(t, opt(cmd.Payload, cmd.HasPayload), "payload")
}

// zig: terminal/osc/parsers/kitty_dnd_protocol.zig: OSC 72: BEL terminator recorded
func TestOSC72BELTerminatorRecorded(t *testing.T) {
	p := NewParser()
	input := "72;t=q"
	feed(p, input)
	cmd := as[KittyDnd](t, p.End(0x07))
	eq(t, cmd.Terminator, BEL)
}
