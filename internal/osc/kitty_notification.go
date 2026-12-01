// Ported from Ghostty src/terminal/osc/parsers/kitty_desktop_notification.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"slices"
	"strings"

	"github.com/akazwz/vtcore/internal/num"
)

// The largest notification payloads.
const (
	MaxPlainPayload   = 2048
	MaxEncodedPayload = 4096
)

// KittyNotification is the kitty desktop notification protocol (OSC 99). See
// https://sw.kovidgoyal.net/kitty/desktop-notifications/.
//
// The methods read metadata options. They return the protocol default if an
// option is unset or invalid, or ok false if it has none.
type KittyNotification struct {
	Metadata   string
	Payload    string
	Terminator Terminator
}

func (KittyNotification) isCommand() {}

// NotificationAction is what to do when a notification is clicked.
type NotificationAction struct{ Focus, Report bool }

// Occasion is when to honor a notification.
type Occasion uint8

// The occasions.
const (
	OccasionAlways Occasion = iota
	OccasionInvisible
	OccasionUnfocused
)

// NotificationPayload is the type of a payload.
type NotificationPayload uint8

// The payload types. Payloads of unknown type should be ignored.
const (
	PayloadAlive NotificationPayload = iota
	PayloadBody
	PayloadButtons
	PayloadClose
	PayloadIcon
	PayloadQuery
	PayloadTitle
	PayloadUnknown
)

// Urgency is the urgency of a notification.
type Urgency uint8

// The urgencies.
const (
	UrgencyLow Urgency = iota
	UrgencyNormal
	UrgencyHigh
)

// notificationValueBytes are valid in a metadata value. The equals sign is
// against the specification but needed for padded base64, and the question
// mark for the p option.
const notificationValueBytes = identifierBytes + "/,(){}[]*&^%$#@!`~=?"

func (c KittyNotification) values(key string) *ValueIterator {
	return newValueIterator(key, notificationValueBytes, c.Metadata)
}

func (c KittyNotification) option(key string) (string, bool) { return c.values(key).Next() }

// defaultAction is the default of the a option.
var defaultAction = NotificationAction{Focus: true}

// A is what to do when the notification is clicked.
func (c KittyNotification) A() NotificationAction {
	v, ok := c.option("a")
	if !ok {
		return defaultAction
	}
	a := defaultAction
	for part := range strings.SplitSeq(v, ",") {
		name, negated := strings.CutPrefix(strings.Trim(part, asciiWhitespace), "-")
		switch name {
		case "focus":
			a.Focus = !negated
		case "report":
			a.Report = !negated
		default:
			return defaultAction
		}
	}
	return a
}

func (c KittyNotification) boolean(key string, def bool) bool {
	switch v, _ := c.option(key); v {
	case "0":
		return false
	case "1":
		return true
	}
	return def
}

// C is whether to tell the application when the notification is closed.
func (c KittyNotification) C() bool { return c.boolean("c", false) }

// D is whether the notification is complete.
func (c KittyNotification) D() bool { return c.boolean("d", true) }

// E is whether the payload is base64.
func (c KittyNotification) E() bool { return c.boolean("e", false) }

// F is the name of the application.
func (c KittyNotification) F() (string, bool) { return c.option("f") }

func (c KittyNotification) identifier(key string) (string, bool) {
	v, ok := c.option(key)
	if !ok || !onlyBytes(v, identifierBytes) {
		return "", false
	}
	return v, true
}

// G is the identifier of icon data.
func (c KittyNotification) G() (string, bool) { return c.identifier("g") }

// I is the identifier of the notification.
func (c KittyNotification) I() (string, bool) { return c.identifier("i") }

// N are the icon names.
func (c KittyNotification) N() *ValueIterator { return c.values("n") }

// O is when to honor the notification.
func (c KittyNotification) O() Occasion {
	switch v, _ := c.option("o"); v {
	case "invisible":
		return OccasionInvisible
	case "unfocused":
		return OccasionUnfocused
	}
	return OccasionAlways
}

var notificationPayloads = []string{"alive", "body", "buttons", "close", "icon", "?", "title"}

// P is the type of the payload.
func (c KittyNotification) P() NotificationPayload {
	v, ok := c.option("p")
	if !ok {
		return PayloadTitle
	}
	if i := slices.Index(notificationPayloads, v); i >= 0 {
		return NotificationPayload(i)
	}
	return PayloadUnknown
}

// S is the sound name.
func (c KittyNotification) S() string {
	if v, ok := c.option("s"); ok {
		return v
	}
	return "system"
}

// T are the types of the notification.
func (c KittyNotification) T() *ValueIterator { return c.values("t") }

// U is the urgency.
func (c KittyNotification) U() Urgency {
	switch v, _ := c.option("u"); v {
	case "0":
		return UrgencyLow
	case "2":
		return UrgencyHigh
	}
	return UrgencyNormal
}

// W is when to close the notification, or -1.
func (c KittyNotification) W() int32 {
	v, _ := c.option("w")
	n, err := num.Int32(v)
	if err != nil || n < -1 {
		return -1
	}
	return n
}

// parseKittyNotification parses OSC 99.
func (p *Parser) parseKittyNotification(terminator byte) Command {
	data, ok := p.data()
	if !ok {
		return nil
	}
	cmd := KittyNotification{Terminator: terminatorOf(terminator)}
	cmd.Metadata, cmd.Payload, ok = strings.Cut(string(data), ";")
	if !ok {
		return p.invalid()
	}
	limit := MaxPlainPayload
	if cmd.E() {
		limit = MaxEncodedPayload
	}
	if len(cmd.Payload) > limit || !isSafeUTF8(cmd.Payload) {
		return p.invalid()
	}
	return cmd
}
