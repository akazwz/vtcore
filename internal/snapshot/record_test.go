// Ported from Ghostty src/terminal/snapshot/record.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"math"
	"testing"
)

func testWriteRaw(t *testing.T, w io.Writer, tag uint16, payload []byte) {
	t.Helper()
	plen := uint32(len(payload))
	crc := crc32.Update(crc32cPrefix(RecordTag(tag), plen), crc32cTable, payload)
	hdr := RecordHeader{
		Tag:        RecordTag(tag),
		PayloadLen: plen,
		CRC32C:     crc,
	}
	if err := hdr.encode(w); err != nil {
		t.Fatal(err)
	}
	if err := writeAll(w, payload); err != nil {
		t.Fatal(err)
	}
}

// zig: terminal/snapshot/record.zig: golden PAGE record header and checksum
func TestRecordGoldenPageHeaderAndChecksum(t *testing.T) {
	golden := mustLoadFixture(t, "record-page-header-v1.hex")
	pageHeader := []byte{
		0x50, 0x00, 0x18, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	}

	crc := crc32.Update(crc32cPrefix(TagPage, uint32(len(pageHeader))), crc32cTable, pageHeader)
	if crc != 0x7178441b {
		t.Fatalf("crc = %#08x, want 0x7178441b", crc)
	}

	hdr := RecordHeader{
		Tag:        TagPage,
		PayloadLen: uint32(len(pageHeader)),
		CRC32C:     0x7178441b,
	}
	var buf bytes.Buffer
	if err := hdr.encode(&buf); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "record-page-header-v1.hex", golden, buf.Bytes())

	got, err := decodeRecordHeader(bytes.NewReader(golden))
	if err != nil {
		t.Fatal(err)
	}
	if got != hdr {
		t.Fatalf("decoded = %+v, want %+v", got, hdr)
	}
}

// zig: terminal/snapshot/record.zig: headers decode unknown tags
func TestRecordHeadersDecodeUnknownTags(t *testing.T) {
	for _, tag := range []uint16{0, 12, math.MaxUint16} {
		var raw [RecordHeaderLen]byte
		binary.LittleEndian.PutUint16(raw[0:2], tag)
		hdr, err := decodeRecordHeader(bytes.NewReader(raw[:]))
		if err != nil {
			t.Fatalf("tag %d: %v", tag, err)
		}
		if uint16(hdr.Tag) != tag {
			t.Fatalf("tag = %d, want %d", hdr.Tag, tag)
		}
		if hdr.Tag.Known() {
			t.Fatalf("tag %d unexpectedly Known", tag)
		}
	}
}

// zig: terminal/snapshot/record.zig: record reader skips unknown records
func TestRecordReaderSkipsUnknownRecords(t *testing.T) {
	var encoded bytes.Buffer
	testWriteRaw(t, &encoded, 0, nil)
	testWriteRaw(t, &encoded, 0x7fff, []byte("unknown payload"))
	testWriteRaw(t, &encoded, uint16(TagPage), []byte("page"))

	for streaming := range 2 {
		var src io.Reader = bytes.NewReader(encoded.Bytes())
		if streaming == 1 {
			src = &oneByteReader{r: src}
		}
		rr, err := initRecordReader(src)
		if err != nil {
			t.Fatalf("streaming=%d init: %v", streaming, err)
		}
		if rr.header.Tag != TagPage {
			t.Fatalf("streaming=%d tag = %v, want TagPage", streaming, rr.header.Tag)
		}
		var payload [4]byte
		if err := readFull(rr.payloadReader(), payload[:]); err != nil {
			t.Fatalf("streaming=%d read: %v", streaming, err)
		}
		if err := rr.finish(); err != nil {
			t.Fatalf("streaming=%d finish: %v", streaming, err)
		}
		if string(payload[:]) != "page" {
			t.Fatalf("streaming=%d payload = %q, want %q", streaming, payload[:], "page")
		}
	}
}

// zig: terminal/snapshot/record.zig: record reader rejects a corrupted unknown record
func TestRecordReaderRejectsCorruptedUnknownRecord(t *testing.T) {
	var encoded bytes.Buffer
	testWriteRaw(t, &encoded, 0x7fff, []byte("unknown payload"))
	testWriteRaw(t, &encoded, uint16(TagPage), []byte("page"))
	raw := append([]byte(nil), encoded.Bytes()...)
	raw[RecordHeaderLen] ^= 1

	if _, err := initRecordReader(bytes.NewReader(raw)); !errors.Is(err, ErrInvalidChecksum) {
		t.Fatalf("err = %v, want ErrInvalidChecksum", err)
	}
}

// zig: terminal/snapshot/record.zig: reject every header truncation
func TestRecordRejectEveryHeaderTruncation(t *testing.T) {
	golden := mustLoadFixture(t, "record-page-header-v1.hex")
	for l := range RecordHeaderLen {
		if _, err := decodeRecordHeader(bytes.NewReader(golden[:l])); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("len=%d err = %v, want io.ErrUnexpectedEOF", l, err)
		}
	}
}

// zig: terminal/snapshot/record.zig: record reader verifies exhaustion and checksum
func TestRecordReaderVerifiesExhaustionAndChecksum(t *testing.T) {
	payload := []byte("snapshot payload")
	crc := crc32.Update(crc32cPrefix(TagPage, uint32(len(payload))), crc32cTable, payload)
	hdr := RecordHeader{
		Tag:        TagPage,
		PayloadLen: uint32(len(payload)),
		CRC32C:     crc,
	}

	var encoded bytes.Buffer
	if err := hdr.encode(&encoded); err != nil {
		t.Fatal(err)
	}
	encoded.Write(payload)
	encoded.WriteString("next")

	src := bytes.NewReader(encoded.Bytes())
	rr, err := initRecordReader(src)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(payload))
	if err := readFull(rr.payloadReader(), got); err != nil {
		t.Fatal(err)
	}
	if err := rr.finish(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload = %q, want %q", got, payload)
	}
	var next [4]byte
	if err := readFull(src, next[:]); err != nil {
		t.Fatal(err)
	}
	if string(next[:]) != "next" {
		t.Fatalf("next = %q, want %q", next[:], "next")
	}
}

// zig: terminal/snapshot/record.zig: record reader rejects remaining bytes and invalid checksum
func TestRecordReaderRejectsRemainingBytesAndInvalidChecksum(t *testing.T) {
	payload := []byte("payload")
	hdr := RecordHeader{
		Tag:        TagPage,
		PayloadLen: uint32(len(payload)),
		CRC32C:     0,
	}

	var encoded bytes.Buffer
	if err := hdr.encode(&encoded); err != nil {
		t.Fatal(err)
	}
	encoded.Write(payload)

	{
		rr, err := initRecordReader(bytes.NewReader(encoded.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := readByte(rr.payloadReader()); err != nil {
			t.Fatal(err)
		}
		if err := rr.finish(); !errors.Is(err, ErrPayloadNotExhausted) {
			t.Fatalf("err = %v, want ErrPayloadNotExhausted", err)
		}
	}

	{
		rr, err := initRecordReader(bytes.NewReader(encoded.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		if err := discardAll(rr.payloadReader(), int64(len(payload))); err != nil {
			t.Fatal(err)
		}
		if err := rr.finish(); !errors.Is(err, ErrInvalidChecksum) {
			t.Fatalf("err = %v, want ErrInvalidChecksum", err)
		}
	}
}

// zig: terminal/snapshot/record.zig: payload limit does not consume the next record
func TestRecordPayloadLimitDoesNotConsumeNextRecord(t *testing.T) {
	payload := []byte("ab")
	crc := crc32.Update(crc32cPrefix(TagPage, uint32(len(payload))), crc32cTable, payload)
	hdr := RecordHeader{
		Tag:        TagPage,
		PayloadLen: uint32(len(payload)),
		CRC32C:     crc,
	}

	var encoded bytes.Buffer
	if err := hdr.encode(&encoded); err != nil {
		t.Fatal(err)
	}
	encoded.Write(payload)
	encoded.WriteString("next")

	src := bytes.NewReader(encoded.Bytes())
	rr, err := initRecordReader(src)
	if err != nil {
		t.Fatal(err)
	}
	var tooLong [3]byte
	if err := readFull(rr.payloadReader(), tooLong[:]); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v, want io.ErrUnexpectedEOF", err)
	}
	if err := rr.finish(); err != nil {
		t.Fatalf("finish = %v, want nil", err)
	}
	var next [4]byte
	if err := readFull(src, next[:]); err != nil {
		t.Fatal(err)
	}
	if string(next[:]) != "next" {
		t.Fatalf("next = %q, want %q", next[:], "next")
	}
}

// zig: terminal/snapshot/record.zig: record writer buffers a payload and appends framing
func TestRecordWriterBuffersPayloadAndAppendsFraming(t *testing.T) {
	var dst bytes.Buffer
	dst.WriteString("prefix")
	rw := newRecordWriter(&dst)

	payload := rw.begin(TagPage)
	payload.WriteString("payload")
	if err := rw.finish(); err != nil {
		t.Fatal(err)
	}

	encoded := dst.Bytes()
	if string(encoded[:6]) != "prefix" {
		t.Fatalf("prefix = %q", encoded[:6])
	}

	rr, err := initRecordReader(bytes.NewReader(encoded[6:]))
	if err != nil {
		t.Fatal(err)
	}
	if rr.header.Tag != TagPage || rr.header.PayloadLen != 7 {
		t.Fatalf("header = %+v", rr.header)
	}
	var got [7]byte
	if err := readFull(rr.payloadReader(), got[:]); err != nil {
		t.Fatal(err)
	}
	if err := rr.finish(); err != nil {
		t.Fatal(err)
	}
	if string(got[:]) != "payload" {
		t.Fatalf("payload = %q, want %q", got[:], "payload")
	}
}

// zig: terminal/snapshot/record.zig: record writer cancel preserves preceding bytes
func TestRecordWriterCancelPreservesPrecedingBytes(t *testing.T) {
	var dst bytes.Buffer
	dst.WriteString("prefix")
	rw := newRecordWriter(&dst)

	partial := rw.begin(TagPage)
	partial.WriteString("partial")
	capBefore := rw.scratch.Cap()
	rw.cancel()

	if dst.String() != "prefix" {
		t.Fatalf("dst = %q, want %q", dst.String(), "prefix")
	}
	if rw.scratch.Cap() != capBefore {
		t.Fatalf("scratch cap changed: %d -> %d", capBefore, rw.scratch.Cap())
	}

	next := rw.begin(TagPage)
	next.WriteString("next")
	if err := rw.finish(); err != nil {
		t.Fatal(err)
	}

	rr, err := initRecordReader(bytes.NewReader(dst.Bytes()[6:]))
	if err != nil {
		t.Fatal(err)
	}
	var got [4]byte
	if err := readFull(rr.payloadReader(), got[:]); err != nil {
		t.Fatal(err)
	}
	if err := rr.finish(); err != nil {
		t.Fatal(err)
	}
	if string(got[:]) != "next" {
		t.Fatalf("payload = %q, want %q", got[:], "next")
	}
}

// zig: terminal/snapshot/record.zig: record writer clears active state after destination failure
func TestRecordWriterClearsActiveStateAfterDestinationFailure(t *testing.T) {
	dst := &fixedCapWriter{buf: make([]byte, RecordHeaderLen)}
	rw := newRecordWriter(dst)

	payload := rw.begin(TagPage)
	payload.WriteByte(0)
	if err := rw.finish(); !errors.Is(err, errWriteFailed) {
		t.Fatalf("finish err = %v, want errWriteFailed", err)
	}
	if rw.hasActive {
		t.Fatal("hasActive = true after failure, want false")
	}
	if rw.scratch.Len() != 0 {
		t.Fatalf("scratch.Len() = %d after failure, want 0", rw.scratch.Len())
	}
}
