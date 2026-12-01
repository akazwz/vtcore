// Ported from Ghostty src/terminal/osc/parsers/kitty_desktop_notification.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"strings"
	"testing"
)

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: empty metadata and payload
func TestOSC99EmptyMetadataAndPayload(t *testing.T) {
	p := NewParser()
	input := "99;;"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Metadata, "")
	eq(t, cmd.Payload, "")
	eq(t, cmd.A(), defaultAction)
	eq(t, cmd.C(), false)
	eq(t, cmd.D(), true)
	eq(t, cmd.E(), false)
	wantNone(t, opt(cmd.F()))
	wantNone(t, opt(cmd.G()))
	wantNone(t, opt(cmd.I()))
	{
		it := cmd.N()
		wantNone(t, opt(it.Next()))
	}
	eq(t, cmd.O(), OccasionAlways)
	eq(t, cmd.P(), PayloadTitle)
	eq(t, cmd.S(), "system")
	{
		it := cmd.T()
		wantNone(t, opt(it.Next()))
	}
	eq(t, cmd.U(), UrgencyNormal)
	eq(t, cmd.W(), -1)
	eq(t, cmd.Terminator, ST)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: empty metadata with payload
func TestOSC99EmptyMetadataWithPayload(t *testing.T) {
	p := NewParser()
	input := "99;;bobr"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Metadata, "")
	eq(t, cmd.Payload, "bobr")
	eq(t, cmd.A(), defaultAction)
	eq(t, cmd.C(), false)
	eq(t, cmd.D(), true)
	eq(t, cmd.E(), false)
	wantNone(t, opt(cmd.F()))
	wantNone(t, opt(cmd.G()))
	wantNone(t, opt(cmd.I()))
	{
		it := cmd.N()
		wantNone(t, opt(it.Next()))
	}
	eq(t, cmd.O(), OccasionAlways)
	eq(t, cmd.P(), PayloadTitle)
	eq(t, cmd.S(), "system")
	{
		it := cmd.T()
		wantNone(t, opt(it.Next()))
	}
	eq(t, cmd.U(), UrgencyNormal)
	eq(t, cmd.W(), -1)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: payload size limits
func TestOSC99PayloadSizeLimits(t *testing.T) {
	for _, c := range []struct {
		metadata string
		size     int
		valid    bool
	}{
		{"", MaxPlainPayload, true},
		{"", MaxPlainPayload + 1, false},
		{"e=1", MaxEncodedPayload, true},
		{"e=1", MaxEncodedPayload + 1, false},
	} {
		p := NewParser()
		feed(p, "99;")
		feed(p, c.metadata)
		p.Next(';')
		feed(p, strings.Repeat("a", c.size))
		eq(t, p.End(0x1B) != nil, c.valid)
	}
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: unknown prefix does not hide dotted identifier
func TestOSC99UnknownPrefixDoesNotHideDottedIdentifier(t *testing.T) {
	p := NewParser()
	input := "99;invalid=wrong:i=org.ghostty;payload"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	wantSome(t, opt(cmd.I()), "org.ghostty")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: single parameter i
func TestOSC99SingleParameterI(t *testing.T) {
	p := NewParser()
	input := "99;i=bobr;payload"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	wantSome(t, opt(cmd.I()), "bobr")
	eq(t, cmd.Payload, "payload")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: repeated parameter i
func TestOSC99RepeatedParameterI(t *testing.T) {
	p := NewParser()
	input := "99;i=bobr:i=foobar;payload"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	wantSome(t, opt(cmd.I()), "bobr")
	eq(t, cmd.Payload, "payload")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: multiple types
func TestOSC99MultipleTypes(t *testing.T) {
	p := NewParser()
	input := "99;t=mail: t = chat : t = alert ;notification"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "notification")
	it := cmd.T()
	wantSome(t, opt(it.Next()), "mail")
	wantSome(t, opt(it.Next()), "chat")
	wantSome(t, opt(it.Next()), "alert")
	wantNone(t, opt(it.Next()))
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: a 1
func TestOSC99A1(t *testing.T) {
	p := NewParser()
	input := "99;a=report,focus;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.A(), NotificationAction{Report: true, Focus: true})
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: a 2
func TestOSC99A2(t *testing.T) {
	p := NewParser()
	input := "99;a=report,-focus;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.A(), NotificationAction{Report: true, Focus: false})
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: a 3
func TestOSC99A3(t *testing.T) {
	p := NewParser()
	input := "99;a=-report,focus;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.A(), NotificationAction{Report: false, Focus: true})
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: a 4
func TestOSC99A4(t *testing.T) {
	p := NewParser()
	input := "99;a=-report,-focus;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.A(), NotificationAction{Report: false, Focus: false})
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: c 1
func TestOSC99C1(t *testing.T) {
	p := NewParser()
	input := "99;c=0;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.C(), false)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: c 2
func TestOSC99C2(t *testing.T) {
	p := NewParser()
	input := "99;c=1;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.C(), true)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: c 3
func TestOSC99C3(t *testing.T) {
	p := NewParser()
	input := "99;c=bobr;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.C(), false)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: d 1
func TestOSC99D1(t *testing.T) {
	p := NewParser()
	input := "99;d=0;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.D(), false)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: d 2
func TestOSC99D2(t *testing.T) {
	p := NewParser()
	input := "99;d=1;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.D(), true)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: d 3
func TestOSC99D3(t *testing.T) {
	p := NewParser()
	input := "99;d=bobr;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.D(), true)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: e 1
func TestOSC99E1(t *testing.T) {
	p := NewParser()
	input := "99;e=0;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.E(), false)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: e 2
func TestOSC99E2(t *testing.T) {
	p := NewParser()
	input := "99;e=1;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.E(), true)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: e 3
func TestOSC99E3(t *testing.T) {
	p := NewParser()
	input := "99;e=bobr;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.E(), false)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: f 1
func TestOSC99F1(t *testing.T) {
	p := NewParser()
	input := "99;f=R2hvc3R0eQ==;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	wantSome(t, opt(cmd.F()), "R2hvc3R0eQ==")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: f 2
func TestOSC99F2(t *testing.T) {
	p := NewParser()
	input := "99;c=0:f= R2hvc3R0eQ== ;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	wantSome(t, opt(cmd.F()), "R2hvc3R0eQ==")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: g 1
func TestOSC99G1(t *testing.T) {
	p := NewParser()
	input := "99;c=0:g=7f8a9129-a35d-4e9f-8043-ce2700e15e2c;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	wantSome(t, opt(cmd.G()), "7f8a9129-a35d-4e9f-8043-ce2700e15e2c")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: g 2
func TestOSC99G2(t *testing.T) {
	p := NewParser()
	input := "99;c=0:g=aaa*bbb;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	wantNone(t, opt(cmd.G()))
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: i 1
func TestOSC99I1(t *testing.T) {
	p := NewParser()
	input := "99;;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	wantNone(t, opt(cmd.I()))
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: i 2
func TestOSC99I2(t *testing.T) {
	p := NewParser()
	input := "99;i=bobr;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	wantSome(t, opt(cmd.I()), "bobr")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: i 3
func TestOSC99I3(t *testing.T) {
	p := NewParser()
	input := "99;i=;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	wantSome(t, opt(cmd.I()), "")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: i 4
func TestOSC99I4(t *testing.T) {
	p := NewParser()
	input := "99;i= :;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	wantSome(t, opt(cmd.I()), "")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: i 5
func TestOSC99I5(t *testing.T) {
	p := NewParser()
	input := "99;i= bobr ;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	wantSome(t, opt(cmd.I()), "bobr")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: i 6
func TestOSC99I6(t *testing.T) {
	p := NewParser()
	input := "99;i= bobr : i=kurwa ;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	wantSome(t, opt(cmd.I()), "bobr")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: n 1
func TestOSC99N1(t *testing.T) {
	p := NewParser()
	input := "99;n=R2hvc3R0eQ==;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	it := cmd.N()
	wantSome(t, opt(it.Next()), "R2hvc3R0eQ==")
	wantNone(t, opt(it.Next()))
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: n 2
func TestOSC99N2(t *testing.T) {
	p := NewParser()
	input := "99;n=R2hvc3R0eQ==:n=R2hvc3R0eQ==;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	it := cmd.N()
	wantSome(t, opt(it.Next()), "R2hvc3R0eQ==")
	wantSome(t, opt(it.Next()), "R2hvc3R0eQ==")
	wantNone(t, opt(it.Next()))
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: o 1
func TestOSC99O1(t *testing.T) {
	p := NewParser()
	input := "99;o= ;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.O(), OccasionAlways)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: o 2
func TestOSC99O2(t *testing.T) {
	p := NewParser()
	input := "99;o=always;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.O(), OccasionAlways)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: o 3
func TestOSC99O3(t *testing.T) {
	p := NewParser()
	input := "99;o=unfocused;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.O(), OccasionUnfocused)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: o 4
func TestOSC99O4(t *testing.T) {
	p := NewParser()
	input := "99;o=invisible;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.O(), OccasionInvisible)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: o 5
func TestOSC99O5(t *testing.T) {
	p := NewParser()
	input := "99;o=bobr;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.O(), OccasionAlways)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: p 1
func TestOSC99P1(t *testing.T) {
	p := NewParser()
	input := "99;p=alive;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.P(), PayloadAlive)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: p 2
func TestOSC99P2(t *testing.T) {
	p := NewParser()
	input := "99;p=body;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.P(), PayloadBody)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: p 3
func TestOSC99P3(t *testing.T) {
	p := NewParser()
	input := "99;p=buttons;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.P(), PayloadButtons)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: p 4
func TestOSC99P4(t *testing.T) {
	p := NewParser()
	input := "99;p=close;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.P(), PayloadClose)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: p 5
func TestOSC99P5(t *testing.T) {
	p := NewParser()
	input := "99;p=icon;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.P(), PayloadIcon)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: p 6
func TestOSC99P6(t *testing.T) {
	p := NewParser()
	input := "99;p=?;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.P(), PayloadQuery)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: p 7
func TestOSC99P7(t *testing.T) {
	p := NewParser()
	input := "99;p=title;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.P(), PayloadTitle)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: p 8
func TestOSC99P8(t *testing.T) {
	p := NewParser()
	input := "99;p=query;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.P(), PayloadUnknown)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: p 9
func TestOSC99P9(t *testing.T) {
	p := NewParser()
	input := "99;p=bobr;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.P(), PayloadUnknown)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: s 1
func TestOSC99S1(t *testing.T) {
	p := NewParser()
	input := "99;s=R2hvc3R0eQ==;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.S(), "R2hvc3R0eQ==")
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: t 1
func TestOSC99T1(t *testing.T) {
	p := NewParser()
	input := "99;t=R2hvc3R0eQ==;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	it := cmd.T()
	wantSome(t, opt(it.Next()), "R2hvc3R0eQ==")
	wantNone(t, opt(it.Next()))
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: t 2
func TestOSC99T2(t *testing.T) {
	p := NewParser()
	input := "99;t=R2hvc3R0eQ==:t=R2hvc3R0eQ==;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	it := cmd.T()
	wantSome(t, opt(it.Next()), "R2hvc3R0eQ==")
	wantSome(t, opt(it.Next()), "R2hvc3R0eQ==")
	wantNone(t, opt(it.Next()))
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: u 1
func TestOSC99U1(t *testing.T) {
	p := NewParser()
	input := "99;u=0;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.U(), UrgencyLow)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: u 2
func TestOSC99U2(t *testing.T) {
	p := NewParser()
	input := "99;u=1;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.U(), UrgencyNormal)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: u 3
func TestOSC99U3(t *testing.T) {
	p := NewParser()
	input := "99;u=2;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.U(), UrgencyHigh)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: u 4
func TestOSC99U4(t *testing.T) {
	p := NewParser()
	input := "99;u=bobr;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.U(), UrgencyNormal)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: w 1
func TestOSC99W1(t *testing.T) {
	p := NewParser()
	input := "99;w=0;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.W(), 0)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: w 2
func TestOSC99W2(t *testing.T) {
	p := NewParser()
	input := "99;w=-1;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.W(), -1)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: w 3
func TestOSC99W3(t *testing.T) {
	p := NewParser()
	input := "99;w=-42;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.W(), -1)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: w 4
func TestOSC99W4(t *testing.T) {
	p := NewParser()
	input := "99;w=4294967296;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.W(), -1)
}

// zig: terminal/osc/parsers/kitty_desktop_notification.zig: OSC 99: w 5
func TestOSC99W5(t *testing.T) {
	p := NewParser()
	input := "99;w=4_2;foobar"
	feed(p, input)
	cmd := as[KittyNotification](t, p.End(0x1B))
	eq(t, cmd.Payload, "foobar")
	eq(t, cmd.W(), -1)
}
