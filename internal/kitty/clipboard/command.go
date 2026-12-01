// Ported from Ghostty src/terminal/kitty/clipboard_command.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package clipboard is the clipboard protocol of Kitty, OSC 5522.
//
// It is like the implementation of Kitty, where that and the specification are
// different: Requests with metadata that is not valid or that has no type are
// dropped. The base64 is strict. An ID only has some characters. The data of a
// type is one base64 stream in all its packets, but packets can also be complete
// on their own.
//
// See https://sw.kovidgoyal.net/kitty/clipboard/.
package clipboard

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/akazwz/vtcore/internal/base64"
	"github.com/akazwz/vtcore/internal/clipboard"
	"github.com/akazwz/vtcore/internal/osc"
)

// Limits of decoded metadata.
const (
	maxIDLen       = 512 // as in Kitty
	maxPasswordLen = 128
	maxMIMELen     = 256
	maxNameLen     = 256
)

// ErrInvalid means that data is not valid.
var ErrInvalid = errors.New("clipboard: invalid data")

// Metadata is the part of a command before the payload.
type Metadata struct {
	Op osc.ClipboardOperation

	// Location is [clipboard.Standard] or [clipboard.Primary].
	Location clipboard.Location

	// ID is for responses. It can be empty.
	ID string

	// MIME is the type. An empty one is the same as none.
	MIME string

	// Password is for grants, if there is a name.
	Password string

	// Name is the name of the program. It can be empty.
	Name string
}

// ParseMetadata parses metadata. ok is false if the command has to be dropped.
// With [ErrInvalid], a command that sends data fails.
func ParseMetadata(s string) (m Metadata, ok bool, _ error) {
	raw, ok := parseRaw(s)
	if !ok {
		return m, false, nil
	}
	if m.Op, ok = raw.operation(); !ok {
		return m, false, nil
	}
	if raw.loc == "primary" {
		m.Location = clipboard.Primary
	}
	m.ID = sanitizeID(raw.id)
	var err error
	if m.MIME, err = decodeValue(raw.mime, maxMIMELen); err != nil {
		return m, false, ErrInvalid
	}
	// No grant has a password that is too long.
	if m.Password, err = decodeValue(raw.pw, maxPasswordLen); err != nil && err != errTooLong {
		return m, false, ErrInvalid
	}
	if m.Name, err = decodeValue(raw.name, maxNameLen); err != nil {
		return m, false, ErrInvalid
	}
	return m, true, nil
}

// ParseOperation returns only the operation, also if values are not valid.
func ParseOperation(s string) (_ osc.ClipboardOperation, ok bool) {
	raw, ok := parseRaw(s)
	if !ok {
		return 0, false
	}
	return raw.operation()
}

type rawMetadata struct{ op, loc, id, mime, pw, name string }

// parseRaw parses records. The last one with a key is used.
func parseRaw(s string) (r rawMetadata, ok bool) {
	for record := range strings.SplitSeq(s, ":") {
		key, value, ok := strings.Cut(record, "=")
		if !ok {
			return r, false
		}
		switch key {
		case "type":
			r.op = value
		case "loc":
			r.loc = value
		case "id":
			r.id = value
		case "mime":
			r.mime = value
		case "pw":
			r.pw = value
		case "name":
			r.name = value
		}
	}
	return r, true
}

func (r rawMetadata) operation() (_ osc.ClipboardOperation, ok bool) {
	switch r.op {
	case "read":
		return osc.ClipboardRead, true
	case "walias":
		return osc.ClipboardWalias, true
	case "wdata":
		return osc.ClipboardWdata, true
	case "write":
		return osc.ClipboardWrite, true
	}
	return 0, false
}

func sanitizeID(s string) string {
	b := make([]byte, 0, min(len(s), maxIDLen))
	for i := 0; i < len(s) && len(b) < maxIDLen; i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-_+.", c) >= 0 {
			b = append(b, c)
		}
	}
	return string(b)
}

var errTooLong = errors.New("clipboard: value is too long")

func decodeValue(s string, limit int) (string, error) {
	if len(s) > (limit+2)/3*4 {
		return "", errTooLong
	}
	b, err := base64.AppendStrict(nil, s, false)
	switch {
	case err != nil:
		return "", err
	case !utf8.Valid(b):
		return "", ErrInvalid
	case len(b) > limit:
		return "", errTooLong
	}
	return string(b), nil
}

// DecodeMIMEs decodes a payload with a list of types.
func DecodeMIMEs(payload string) ([]string, error) {
	b, err := base64.AppendStrict(nil, payload, false)
	if err != nil || !utf8.Valid(b) {
		return nil, ErrInvalid
	}
	return strings.FieldsFunc(string(b), func(r rune) bool {
		return r == ' ' || r >= '\t' && r <= '\r'
	}), nil
}

// ReadPromptExempt reports whether the user does not have to be asked to read a
// number of types, without the list.
func ReadPromptExempt(n int) bool { return n == 0 }
