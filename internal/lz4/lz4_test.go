// Ported from Ghostty src/terminal/compress/lz4.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package lz4

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"math/rand/v2"
	"testing"
)

func roundTrip(t *testing.T, input []byte) {
	t.Helper()
	bound, err := CompressBound(len(input))
	noErr(t, err)
	encoded := make([]byte, bound)
	decoded := make([]byte, len(input))
	var table HashTable
	n, err := Compress(input, encoded, &table)
	noErr(t, err)
	noErr(t, Decompress(encoded[:n], decoded))
	if !bytes.Equal(decoded, input) {
		t.Fatalf("%d bytes changed in round trip", len(input))
	}
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func isErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got error %v, want %v", got, want)
	}
}

func decodesTo(t *testing.T, block []byte, want string) {
	t.Helper()
	output := make([]byte, len(want))
	noErr(t, Decompress(block, output))
	if string(output) != want {
		t.Fatalf("got %q, want %q", output, want)
	}
}

// random returns a generator. The sequence differs from the source.
func random(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 0)) }

func randomBytes(r *rand.Rand, b []byte) {
	for i := range b {
		b[i] = byte(r.Uint32())
	}
}

// zig: terminal/compress/lz4.zig: compressBound
func TestCompressBound(t *testing.T) {
	for _, tt := range [][2]int{{0, 16}, {255, 272}} {
		n, err := CompressBound(tt[0])
		noErr(t, err)
		if n != tt[1] {
			t.Fatalf("got %d, want %d", n, tt[1])
		}
	}
	_, err := CompressBound(MaxInputSize + 1)
	isErr(t, err, ErrInputTooLarge)
}

// zig: terminal/compress/lz4.zig: literal-only compatibility vectors
func TestLiteralOnlyVectors(t *testing.T) {
	decodesTo(t, []byte{0}, "")
	decodesTo(t, []byte("\x50hello"), "hello")
	decodesTo(t, []byte("\xF0\x00xxxxxxxxxxxxxxx"), "xxxxxxxxxxxxxxx")
}

// zig: terminal/compress/lz4.zig: overlapping match compatibility vector
func TestOverlappingMatchVector(t *testing.T) {
	decodesTo(t, []byte{0x10, 'a', 0x01, 0x00}, "aaaaa")
}

// zig: terminal/compress/lz4.zig: extended overlapping match compatibility vector
func TestExtendedOverlappingMatchVector(t *testing.T) {
	// One literal and a match of 274 bytes, 4 + 15 + 255 + 0.
	decodesTo(t, []byte{0x1F, 'a', 0x01, 0x00, 0xFF, 0x00}, string(bytes.Repeat([]byte("a"), 275)))
}

// zig: terminal/compress/lz4.zig: short offset compatibility vectors
func TestShortOffsetVectors(t *testing.T) {
	// These end right after the match, so the copies must be exact.
	decodesTo(t, []byte{0x20, 'a', 'b', 0x02, 0x00}, "ababab")
	decodesTo(t, []byte{0x32, 'a', 'b', 'c', 0x03, 0x00}, "abcabcabc")
	decodesTo(t, []byte{0x40, 'a', 'b', 'c', 'd', 0x04, 0x00}, "abcdabcd")
}

// zig: terminal/compress/lz4.zig: bounded wild copies are overwritten by final literals
func TestWildCopiesOverwritten(t *testing.T) {
	decodesTo(t, []byte{0x15, 'a', 0x01, 0x00, 0x50, '1', '2', '3', '4', '5'}, "aaaaaaaaaa12345")
	decodesTo(t, []byte{
		0x85, 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 0x08, 0x00,
		0x50, '1', '2', '3', '4', '5',
	}, "abcdefghabcdefgha12345")
}

// zig: terminal/compress/lz4.zig: maximum match offset compatibility vector
func TestMaximumOffsetVector(t *testing.T) {
	const literals = math.MaxUint16
	const extension = (literals-15)/255 + 1
	encoded := make([]byte, 1+extension+literals+2)
	e := encoder{output: encoded}
	e.byte(0xF0)
	e.length(literals - 15)
	for i := range literals {
		e.byte(byte(i))
	}
	binary.LittleEndian.PutUint16(encoded[e.op:], math.MaxUint16)
	if e.op+2 != len(encoded) {
		t.Fatal(e.op)
	}
	output := make([]byte, literals+minMatch)
	noErr(t, Decompress(encoded, output))
	if !bytes.Equal(output[literals:], encoded[1+extension:][:4]) {
		t.Fatal(output[literals:])
	}
}

// zig: terminal/compress/lz4.zig: round trips boundary-sized inputs
func TestRoundTripBoundarySizes(t *testing.T) {
	for _, n := range []int{
		0, 1, 3, 4, 5, 12, 15, 16, 19,
		20, 254, 255, 256, 269, 270, 271, 510, 511,
		512, 65_535, 65_536, 65_537,
	} {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(i * 31)
		}
		roundTrip(t, b)
	}
}

// zig: terminal/compress/lz4.zig: round trips compressible page-sized inputs
func TestRoundTripPageSizes(t *testing.T) {
	const n = 400 * 1024
	roundTrip(t, make([]byte, n))

	structured := make([]byte, n)
	for i := range n / 8 {
		structured[i*8] = byte(' ' + i%95)
		structured[i*8+4] = byte(i / 80 % 16)
	}
	roundTrip(t, structured)
}

// zig: terminal/compress/lz4.zig: round trips deterministic random inputs
func TestRoundTripRandom(t *testing.T) {
	r := random(0x4C5A_3401)
	for range 256 {
		b := make([]byte, r.IntN(32*1024))
		randomBytes(r, b)
		roundTrip(t, b)
	}
}

// zig: terminal/compress/lz4.zig: compress reports short output
func TestCompressShortOutput(t *testing.T) {
	var table HashTable
	_, err := Compress([]byte("a terminal page needs enough output space"), make([]byte, 4), &table)
	isErr(t, err, ErrOutputTooSmall)
}

// zig: terminal/compress/lz4.zig: decompress rejects malformed blocks
func TestDecompressMalformed(t *testing.T) {
	output := make([]byte, 32)
	isErr(t, Decompress([]byte{0xF0}, output), ErrTruncatedInput)
	isErr(t, Decompress([]byte{0x10, 'a', 1}, output[:5]), ErrTruncatedInput)
	isErr(t, Decompress([]byte{0x10, 'a', 0, 0}, output[:5]), ErrInvalidOffset)
	isErr(t, Decompress([]byte{0x10, 'a', 2, 0}, output[:5]), ErrInvalidOffset)
	isErr(t, Decompress([]byte{0x10, 'a', 1, 0}, output[:4]), ErrOutputTooSmall)
	isErr(t, Decompress([]byte{0}, output[:1]), ErrOutputSizeMismatch)
}
