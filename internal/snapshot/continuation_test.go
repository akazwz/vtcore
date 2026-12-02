// Ported from Ghostty src/terminal/snapshot/continuation.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"

	"github.com/akazwz/vtcore/internal/stream"
)

// zig: terminal/snapshot/continuation.zig: continuation golden records
func TestContinuationGoldenRecords(t *testing.T) {
	cases := []struct {
		fixture string
		value   Continuation
	}{
		{"continuation-ground-v1.hex", Continuation{}},
		{"continuation-utf8-v1.hex", Continuation{Bytes: []byte("\xF0\x9F\x98")}},
		{"continuation-esc-v1.hex", Continuation{Bytes: []byte("\x1b")}},
		{"continuation-csi-v1.hex", Continuation{Bytes: []byte("\x1b[31")}},
		{"continuation-osc-v1.hex", Continuation{Bytes: []byte("\x1b]2;title")}},
		{"continuation-dcs-v1.hex", Continuation{Bytes: []byte("\x1bPqdata")}},
		{"continuation-apc-v1.hex", Continuation{Bytes: []byte("\x1b_Gdata")}},
	}

	for _, tc := range cases {
		golden := mustLoadFixture(t, tc.fixture)
		var buf bytes.Buffer
		rw := newRecordWriter(&buf)
		if err := encodeContinuation(tc.value, &rw); err != nil {
			t.Fatalf("%s: encode: %v", tc.fixture, err)
		}
		expectFixtureEqual(t, fixtureBytes, tc.fixture, golden, buf.Bytes())
	}
}

// zig: terminal/snapshot/continuation.zig: continuation validates supported unfinished states
func TestContinuationValidatesSupportedUnfinishedStates(t *testing.T) {
	values := []string{
		"\x1b",
		"\x1b[31",
		"\x1b]2;title",
		"\x1bPqdata",
		"\x1b_Gdata",
		"\xF0\x9F\x98",
	}
	for _, s := range values {
		if err := validateContinuation(Continuation{Bytes: []byte(s)}); err != nil {
			t.Fatalf("validate(%q) = %v, want nil", s, err)
		}
	}
}

// zig: terminal/snapshot/continuation.zig: empty continuation bytes encode and decode as ground
func TestContinuationEmptyBytesEncodeAndDecodeAsGround(t *testing.T) {
	goldenGround := mustLoadFixture(t, "continuation-ground-v1.hex")
	if err := validateContinuation(Continuation{Bytes: []byte{}}); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	rw := newRecordWriter(&buf)
	if err := encodeContinuation(Continuation{Bytes: []byte{}}, &rw); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), goldenGround) {
		t.Fatalf("encoded empty bytes != ground fixture")
	}

	src := bytes.NewReader(buf.Bytes())
	hdr, err := nextHeader(src)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeContinuation(src, hdr, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !decoded.IsGround() {
		t.Fatalf("decoded = %+v, want ground", decoded)
	}
}

// zig: terminal/snapshot/continuation.zig: continuation rejects invalid semantic shapes
func TestContinuationRejectsInvalidSemanticShapes(t *testing.T) {
	cases := []struct {
		in   string
		want error
	}{
		{"\x1b[31m", stream.ErrNoPendingState},
		{"\x1b[31\x07", stream.ErrReplayWouldCommit},
		{"prefix\x1b[31", stream.ErrNonCanonicalContinuation},
		{"\x1b[31\x1b[4", stream.ErrNonCanonicalContinuation},
	}
	for _, tc := range cases {
		if err := validateContinuation(Continuation{Bytes: []byte(tc.in)}); !errors.Is(err, tc.want) {
			t.Fatalf("validate(%q) = %v, want %v", tc.in, err, tc.want)
		}
	}
}

// zig: terminal/snapshot/continuation.zig: continuation record round trip and cap
func TestContinuationRecordRoundTripAndCap(t *testing.T) {
	values := []Continuation{
		{},
		{Bytes: []byte("\x1b[31")},
		{Bytes: []byte("\xF0\x9F")},
	}
	for _, val := range values {
		var buf bytes.Buffer
		rw := newRecordWriter(&buf)
		if err := encodeContinuation(val, &rw); err != nil {
			t.Fatal(err)
		}
		src := bytes.NewReader(buf.Bytes())
		hdr, err := nextHeader(src)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodeContinuation(src, hdr, 1024)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Bytes, val.Bytes) {
			t.Fatalf("got %q, want %q", got.Bytes, val.Bytes)
		}
	}

	var buf bytes.Buffer
	rw := newRecordWriter(&buf)
	if err := encodeContinuation(Continuation{Bytes: []byte("\x1b[31")}, &rw); err != nil {
		t.Fatal(err)
	}

	capped := bytes.NewReader(buf.Bytes())
	hdr, err := nextHeader(capped)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeContinuation(capped, hdr, 3); !errors.Is(err, ErrContinuationLimitExceeded) {
		t.Fatalf("capped err = %v, want ErrContinuationLimitExceeded", err)
	}
	if consumed := int(capped.Size()) - capped.Len(); consumed != RecordHeaderLen {
		t.Fatalf("consumed bytes = %d, want %d", consumed, RecordHeaderLen)
	}
}

// zig: terminal/snapshot/continuation.zig: continuation record rejects truncation, checksum, and tag
func TestContinuationRecordRejectsTruncationChecksumAndTag(t *testing.T) {
	csiFixture := mustLoadFixture(t, "continuation-csi-v1.hex")
	groundFixture := mustLoadFixture(t, "continuation-ground-v1.hex")

	for l := range len(csiFixture) {
		src := bytes.NewReader(csiFixture[:l])
		var err error
		if hdr, herr := nextHeader(src); herr != nil {
			err = herr
		} else {
			_, err = decodeContinuation(src, hdr, 1024)
		}
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("len=%d err = %v, want io.ErrUnexpectedEOF", l, err)
		}
	}

	badCRC := append([]byte(nil), csiFixture...)
	badCRC[6] ^= 1
	crcSrc := bytes.NewReader(badCRC)
	hdr, err := nextHeader(crcSrc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeContinuation(crcSrc, hdr, 1024); !errors.Is(err, ErrInvalidChecksum) {
		t.Fatalf("bad crc err = %v, want ErrInvalidChecksum", err)
	}

	wrongTag := append([]byte(nil), groundFixture...)
	binary.LittleEndian.PutUint16(wrongTag[0:2], uint16(TagReady))
	tagSrc := bytes.NewReader(wrongTag)
	hdr, err = nextHeader(tagSrc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeContinuation(tagSrc, hdr, 1024); !errors.Is(err, ErrUnexpectedRecordTag) {
		t.Fatalf("wrong tag err = %v, want ErrUnexpectedRecordTag", err)
	}
}
