// Ported from Ghostty src/terminal/osc/parsers/kitty_clipboard_protocol.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"slices"
	"strings"
)

// KittyClipboard is the kitty clipboard protocol (OSC 5522). See
// https://sw.kovidgoyal.net/kitty/clipboard/ and
// https://rockorager.dev/misc/bracketed-paste-mime/.
//
// The methods read metadata options, and return ok false if an option is unset
// or invalid.
type KittyClipboard struct {
	Metadata string

	// Payload is meaningful if HasPayload is true.
	Payload    string
	HasPayload bool

	Terminator Terminator
}

func (KittyClipboard) isCommand() {}

// ClipboardLocation is which clipboard an operation is for.
type ClipboardLocation uint8

// LocationPrimary is the primary selection.
const LocationPrimary ClipboardLocation = 0

// ClipboardOperation is an operation.
type ClipboardOperation uint8

// The operations.
const (
	ClipboardRead ClipboardOperation = iota
	ClipboardWalias
	ClipboardWdata
	ClipboardWrite
)

var clipboardOperations = []string{"read", "walias", "wdata", "write"}

// ClipboardStatus is the status of an operation.
type ClipboardStatus uint8

// The statuses.
const (
	StatusDATA ClipboardStatus = iota
	StatusDONE
	StatusEBUSY
	StatusEFBIG
	StatusEINVAL
	StatusEIO
	StatusENOSYS
	StatusEPERM
	StatusOK
)

// String returns the name of the operation.
func (o ClipboardOperation) String() string { return clipboardOperations[o] }

var clipboardStatuses = []string{
	"DATA", "DONE", "EBUSY", "EFBIG", "EINVAL", "EIO", "ENOSYS", "EPERM", "OK",
}

// String returns the name of the status.
func (s ClipboardStatus) String() string { return clipboardStatuses[s] }

const identifierBytes = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_+."

func (c KittyClipboard) option(key string) (string, bool) {
	return newValueIterator(key, "", c.Metadata).Next()
}

// ID is the id option.
func (c KittyClipboard) ID() (string, bool) {
	v, _ := c.option("id")
	if v == "" || !onlyBytes(v, identifierBytes) {
		return "", false
	}
	return v, true
}

// Loc is the loc option.
func (c KittyClipboard) Loc() (ClipboardLocation, bool) {
	v, _ := c.option("loc")
	return LocationPrimary, v == "primary"
}

// Mime is the mime option.
func (c KittyClipboard) Mime() (string, bool) { return c.option("mime") }

// Name is the name option.
func (c KittyClipboard) Name() (string, bool) { return c.option("name") }

// Password is the password option.
func (c KittyClipboard) Password() (string, bool) { return c.option("password") }

// Pw is the pw option.
func (c KittyClipboard) Pw() (string, bool) { return c.option("pw") }

// Status is the status option.
func (c KittyClipboard) Status() (ClipboardStatus, bool) {
	v, _ := c.option("status")
	i := slices.Index(clipboardStatuses, v)
	return ClipboardStatus(max(i, 0)), i >= 0
}

// Type is the type option.
func (c KittyClipboard) Type() (ClipboardOperation, bool) {
	v, _ := c.option("type")
	i := slices.Index(clipboardOperations, v)
	return ClipboardOperation(max(i, 0)), i >= 0
}

// parseKittyClipboard parses OSC 5522.
func (p *Parser) parseKittyClipboard(terminator byte) Command {
	data, ok := p.data()
	if !ok {
		return nil
	}
	cmd := KittyClipboard{Terminator: terminatorOf(terminator)}
	cmd.Metadata, cmd.Payload, cmd.HasPayload = strings.Cut(string(data), ";")
	return cmd
}
