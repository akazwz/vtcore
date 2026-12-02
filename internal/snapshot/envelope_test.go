// Ported from Ghostty src/terminal/snapshot/envelope.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// zig: terminal/snapshot/envelope.zig: golden encoding
func TestEnvelopeGoldenEncoding(t *testing.T) {
	golden := mustLoadFixture(t, "envelope-v1.hex")

	var buf bytes.Buffer
	if err := encodeEnvelope(&buf); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "envelope-v1.hex", golden, buf.Bytes())

	if err := decodeEnvelope(bytes.NewReader(golden)); err != nil {
		t.Fatalf("decodeEnvelope(golden) = %v, want nil", err)
	}
}

// zig: terminal/snapshot/envelope.zig: reject invalid magic and version
func TestEnvelopeRejectInvalidMagicAndVersion(t *testing.T) {
	if err := decodeEnvelope(bytes.NewReader([]byte("GHOSTSNX\x01\x00"))); !errors.Is(err, ErrInvalidMagic) {
		t.Fatalf("invalid magic err = %v, want ErrInvalidMagic", err)
	}
	if err := decodeEnvelope(bytes.NewReader([]byte("GHOSTSNP\x00\x00"))); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("invalid version err = %v, want ErrUnsupportedVersion", err)
	}
}

// zig: terminal/snapshot/envelope.zig: reject every truncation
func TestEnvelopeRejectEveryTruncation(t *testing.T) {
	golden := mustLoadFixture(t, "envelope-v1.hex")
	for l := range EnvelopeLen {
		if err := decodeEnvelope(bytes.NewReader(golden[:l])); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("len=%d err = %v, want io.ErrUnexpectedEOF", l, err)
		}
	}
}
