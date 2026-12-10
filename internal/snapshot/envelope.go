// Ported from Ghostty src/terminal/snapshot/envelope.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"encoding/binary"
	"errors"
	"io"
)

const (
	// Magic identifies a Ghostty terminal snapshot at byte zero.
	Magic = "GHOSTSNP"

	// Version is the snapshot wire format version supported by this package.
	Version uint16 = 1

	// EnvelopeLen is the fixed byte length of the snapshot envelope.
	EnvelopeLen = len(Magic) + 2
)

var (
	// ErrInvalidMagic is returned when a snapshot does not begin with Magic.
	ErrInvalidMagic = errors.New("snapshot: invalid magic")

	// ErrUnsupportedVersion is returned when the envelope version is not Version.
	ErrUnsupportedVersion = errors.New("snapshot: unsupported version")
)

func encodeEnvelope(w io.Writer) error {
	var b [len(Magic) + 2]byte
	copy(b[:], Magic)
	binary.LittleEndian.PutUint16(b[len(Magic):], Version)
	return writeAll(w, b[:])
}

func decodeEnvelope(r io.Reader) error {
	var magic [len(Magic)]byte
	if err := readSmall(r, magic[:]); err != nil {
		return err
	}
	if string(magic[:]) != Magic {
		return ErrInvalidMagic
	}
	ver, err := readU16(r)
	if err != nil {
		return err
	}
	if ver != Version {
		return ErrUnsupportedVersion
	}
	return nil
}
