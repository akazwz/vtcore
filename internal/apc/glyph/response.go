// Ported from Ghostty src/terminal/apc/glyph/response.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package glyph

import (
	"fmt"
	"strings"
)

// Response is a response to a request: a [SupportResponse], [QueryResponse],
// [RegisterResponse], or [ClearResponse].
type Response interface {
	// Append appends the control sequence.
	Append(b []byte) []byte
}

func appendResponse(b []byte, format string, args ...any) []byte {
	b = append(b, "\x1b_"+Identifier+";"...)
	b = fmt.Appendf(b, format, args...)
	return append(b, "\x1b\\"...)
}

// names joins names that are set.
func names(set ...any) string {
	var s []string
	for i := 0; i < len(set); i += 2 {
		if set[i].(bool) {
			s = append(s, set[i+1].(string))
		}
	}
	return strings.Join(s, ",")
}

// SupportResponse has the formats that are supported.
type SupportResponse struct{ Glyf, ColrV0, ColrV1 bool }

// Append appends the response.
func (r SupportResponse) Append(b []byte) []byte {
	return appendResponse(b, "s;fmt=%s", names(r.Glyf, "glyf", r.ColrV0, "colrv0", r.ColrV1, "colrv1"))
}

// Coverage is how a codepoint can be drawn.
type Coverage struct {
	System   bool // with a font of the system
	Glossary bool // with a registered glyph
}

// ParseCoverage parses a list of names. Unknown ones are ignored.
func ParseCoverage(s string) (c Coverage) {
	for name := range strings.SplitSeq(s, ",") {
		switch name {
		case "system":
			c.System = true
		case "glossary":
			c.Glossary = true
		}
	}
	return c
}

// QueryResponse is how a codepoint can be drawn. The fonts of the system are
// not known here, so the caller must set that.
type QueryResponse struct {
	Codepoint uint32
	Coverage  Coverage
}

// Append appends the response.
func (r QueryResponse) Append(b []byte) []byte {
	c := names(r.Coverage.System, "system", r.Coverage.Glossary, "glossary")
	return appendResponse(b, "q;cp=%x;status=%s", r.Codepoint, c)
}

// Status is a result. Other values are allowed.
type Status uint8

const (
	StatusOK Status = iota
	StatusError
)

// Reasons of errors.
const (
	ReasonOutOfNamespace       = "out_of_namespace"
	ReasonCompositeUnsupported = "composite_unsupported"
	ReasonHintingUnsupported   = "hinting_unsupported"
	ReasonMalformedPayload     = "malformed_payload"
	ReasonPayloadTooLarge      = "payload_too_large"
)

// RegisterResponse is the result of a registration.
type RegisterResponse struct {
	Codepoint uint32
	Status    Status
	Reason    string // or empty
}

// Append appends the response.
func (r RegisterResponse) Append(b []byte) []byte {
	return appendResponse(b, "r;cp=%x;status=%d%s", r.Codepoint, r.Status, reason(r.Reason))
}

// ClearResponse is the result of removing registrations.
type ClearResponse struct {
	Status Status
	Reason string // or empty
}

// Append appends the response.
func (r ClearResponse) Append(b []byte) []byte {
	return appendResponse(b, "c;status=%d%s", r.Status, reason(r.Reason))
}

func reason(s string) string {
	if s == "" {
		return ""
	}
	return ";reason=" + s
}
