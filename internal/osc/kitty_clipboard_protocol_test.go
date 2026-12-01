// Ported from Ghostty src/terminal/osc/parsers/kitty_clipboard_protocol.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"testing"
)

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: empty metadata and missing payload
func TestOSC5522EmptyMetadataAndMissingPayload(t *testing.T) {
	p := NewParser()
	input := "5522;"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	eq(t, cmd.Metadata, "")
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantNone(t, opt(cmd.Status()))
	wantNone(t, opt(cmd.Type()))
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: empty metadata and empty payload
func TestOSC5522EmptyMetadataAndEmptyPayload(t *testing.T) {
	p := NewParser()
	input := "5522;;"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	eq(t, cmd.Metadata, "")
	wantSome(t, opt(cmd.Payload, cmd.HasPayload), "")
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantNone(t, opt(cmd.Status()))
	wantNone(t, opt(cmd.Type()))
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: non-empty metadata and payload
func TestOSC5522NonEmptyMetadataAndPayload(t *testing.T) {
	p := NewParser()
	input := "5522;type=read;dGV4dC9wbGFpbg=="
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	eq(t, cmd.Metadata, "type=read")
	wantSome(t, opt(cmd.Payload, cmd.HasPayload), "dGV4dC9wbGFpbg==")
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantNone(t, opt(cmd.Status()))
	wantSome(t, opt(cmd.Type()), ClipboardRead)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: empty id
func TestOSC5522EmptyId(t *testing.T) {
	p := NewParser()
	input := "5522;id="
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.ID()))
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: valid id
func TestOSC5522ValidId(t *testing.T) {
	p := NewParser()
	input := "5522;id=5c076ad9-d36f-4705-847b-d4dbf356cc0d"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantSome(t, opt(cmd.ID()), "5c076ad9-d36f-4705-847b-d4dbf356cc0d")
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: invalid id
func TestOSC5522InvalidId(t *testing.T) {
	p := NewParser()
	input := "5522;id=*42*"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.ID()))
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: invalid status
func TestOSC5522InvalidStatus(t *testing.T) {
	p := NewParser()
	input := "5522;status=BOBR"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Status()))
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: valid status
func TestOSC5522ValidStatus(t *testing.T) {
	p := NewParser()
	input := "5522;status=DONE"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantSome(t, opt(cmd.Status()), StatusDONE)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: invalid location
func TestOSC5522InvalidLocation(t *testing.T) {
	p := NewParser()
	input := "5522;loc=bobr"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Loc()))
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: valid location
func TestOSC5522ValidLocation(t *testing.T) {
	p := NewParser()
	input := "5522;loc=primary"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantSome(t, opt(cmd.Loc()), LocationPrimary)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: password 1
func TestOSC5522Password1(t *testing.T) {
	p := NewParser()
	input := "5522;pw=R2hvc3R0eQ==:name=Qk9CUiBLVVJXQQ=="
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantSome(t, opt(cmd.Pw()), "R2hvc3R0eQ==")
	wantSome(t, opt(cmd.Name()), "Qk9CUiBLVVJXQQ==")
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: password 2
func TestOSC5522Password2(t *testing.T) {
	p := NewParser()
	input := "5522;password=R2hvc3R0eQ=="
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantSome(t, opt(cmd.Password()), "R2hvc3R0eQ==")
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 1
func TestOSC5522Example1(t *testing.T) {
	p := NewParser()
	input := "5522;type=read:status=OK"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantSome(t, opt(cmd.Status()), StatusOK)
	wantSome(t, opt(cmd.Type()), ClipboardRead)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 2
func TestOSC5522Example2(t *testing.T) {
	p := NewParser()
	input := "5522;type=read:mime=dGV4dC9wbGFpbg==;R2hvc3R0eQ=="
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantSome(t, opt(cmd.Payload, cmd.HasPayload), "R2hvc3R0eQ==")
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantSome(t, opt(cmd.Mime()), "dGV4dC9wbGFpbg==")
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantNone(t, opt(cmd.Status()))
	wantSome(t, opt(cmd.Type()), ClipboardRead)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 3
func TestOSC5522Example3(t *testing.T) {
	p := NewParser()
	input := "5522;type=read:status=OK"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantSome(t, opt(cmd.Status()), StatusOK)
	wantSome(t, opt(cmd.Type()), ClipboardRead)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 4
func TestOSC5522Example4(t *testing.T) {
	p := NewParser()
	input := "5522;type=write"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantNone(t, opt(cmd.Status()))
	wantSome(t, opt(cmd.Type()), ClipboardWrite)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 5
func TestOSC5522Example5(t *testing.T) {
	p := NewParser()
	input := "5522;type=wdata:mime=dGV4dC9wbGFpbg==;R2hvc3R0eQ=="
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantSome(t, opt(cmd.Payload, cmd.HasPayload), "R2hvc3R0eQ==")
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantSome(t, opt(cmd.Mime()), "dGV4dC9wbGFpbg==")
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantNone(t, opt(cmd.Status()))
	wantSome(t, opt(cmd.Type()), ClipboardWdata)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 6
func TestOSC5522Example6(t *testing.T) {
	p := NewParser()
	input := "5522;type=wdata"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantNone(t, opt(cmd.Status()))
	wantSome(t, opt(cmd.Type()), ClipboardWdata)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 7
func TestOSC5522Example7(t *testing.T) {
	p := NewParser()
	input := "5522;type=write:status=DONE"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantSome(t, opt(cmd.Status()), StatusDONE)
	wantSome(t, opt(cmd.Type()), ClipboardWrite)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 8
func TestOSC5522Example8(t *testing.T) {
	p := NewParser()
	input := "5522;type=write:status=EPERM"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantSome(t, opt(cmd.Status()), StatusEPERM)
	wantSome(t, opt(cmd.Type()), ClipboardWrite)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 9
func TestOSC5522Example9(t *testing.T) {
	p := NewParser()
	input := "5522;type=walias:mime=dGV4dC9wbGFpbg==;dGV4dC9odG1sIGFwcGxpY2F0aW9uL2pzb24="
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantSome(t, opt(cmd.Payload, cmd.HasPayload), "dGV4dC9odG1sIGFwcGxpY2F0aW9uL2pzb24=")
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantSome(t, opt(cmd.Mime()), "dGV4dC9wbGFpbg==")
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantNone(t, opt(cmd.Status()))
	wantSome(t, opt(cmd.Type()), ClipboardWalias)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 10
func TestOSC5522Example10(t *testing.T) {
	p := NewParser()
	input := "5522;type=read:status=OK:password=Qk9CUiBLVVJXQQ=="
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantSome(t, opt(cmd.Password()), "Qk9CUiBLVVJXQQ==")
	wantNone(t, opt(cmd.Pw()))
	wantSome(t, opt(cmd.Status()), StatusOK)
	wantSome(t, opt(cmd.Type()), ClipboardRead)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 11
func TestOSC5522Example11(t *testing.T) {
	p := NewParser()
	input := "5522;type=read:status=DATA:mime=dGV4dC9wbGFpbg=="
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantSome(t, opt(cmd.Mime()), "dGV4dC9wbGFpbg==")
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantSome(t, opt(cmd.Status()), StatusDATA)
	wantSome(t, opt(cmd.Type()), ClipboardRead)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 12
func TestOSC5522Example12(t *testing.T) {
	p := NewParser()
	input := "5522;type=read:mime=dGV4dC9wbGFpbg==:password=Qk9CUiBLVVJXQQ=="
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantSome(t, opt(cmd.Mime()), "dGV4dC9wbGFpbg==")
	wantNone(t, opt(cmd.Name()))
	wantSome(t, opt(cmd.Password()), "Qk9CUiBLVVJXQQ==")
	wantNone(t, opt(cmd.Pw()))
	wantNone(t, opt(cmd.Status()))
	wantSome(t, opt(cmd.Type()), ClipboardRead)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 13
func TestOSC5522Example13(t *testing.T) {
	p := NewParser()
	input := "5522;type=read:status=OK"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantSome(t, opt(cmd.Status()), StatusOK)
	wantSome(t, opt(cmd.Type()), ClipboardRead)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 14
func TestOSC5522Example14(t *testing.T) {
	p := NewParser()
	input := "5522;type=read:status=DATA:mime=dGV4dC9wbGFpbg==;Qk9CUiBLVVJXQQ=="
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantSome(t, opt(cmd.Payload, cmd.HasPayload), "Qk9CUiBLVVJXQQ==")
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantSome(t, opt(cmd.Mime()), "dGV4dC9wbGFpbg==")
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantSome(t, opt(cmd.Status()), StatusDATA)
	wantSome(t, opt(cmd.Type()), ClipboardRead)
}

// zig: terminal/osc/parsers/kitty_clipboard_protocol.zig: OSC: 5522: example 15
func TestOSC5522Example15(t *testing.T) {
	p := NewParser()
	input := "5522;type=read:status=OK"
	feed(p, input)
	cmd := as[KittyClipboard](t, p.End(0x1B))
	wantNone(t, opt(cmd.Payload, cmd.HasPayload))
	wantNone(t, opt(cmd.ID()))
	wantNone(t, opt(cmd.Loc()))
	wantNone(t, opt(cmd.Mime()))
	wantNone(t, opt(cmd.Name()))
	wantNone(t, opt(cmd.Password()))
	wantNone(t, opt(cmd.Pw()))
	wantSome(t, opt(cmd.Status()), StatusOK)
	wantSome(t, opt(cmd.Type()), ClipboardRead)
}
