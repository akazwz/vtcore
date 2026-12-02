// Ported from Ghostty src/terminal/snapshot/checkpoint.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"errors"
	"testing"
)

// zig: terminal/snapshot/checkpoint.zig: READY golden encoding
func TestCheckpointReadyGoldenEncoding(t *testing.T) {
	const prefix = "abc"
	golden := mustLoadFixture(t, "checkpoint-ready-v1.hex")

	var buf bytes.Buffer
	rw := newRecordWriter(&buf)
	if err := writeAll(rw.writer(), []byte(prefix)); err != nil {
		t.Fatal(err)
	}
	if err := encodeCheckpoint(CheckpointReady, &rw); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "checkpoint-ready-v1.hex", golden, buf.Bytes())

	src := bytes.NewReader(golden)
	if err := discardAll(src, int64(len(prefix))); err != nil {
		t.Fatal(err)
	}
	hdr, err := nextHeader(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeCheckpoint(CheckpointReady, src, hdr); err != nil {
		t.Fatalf("decodeCheckpoint(READY) = %v", err)
	}
}

// zig: terminal/snapshot/checkpoint.zig: READY and FINISH are empty marker records
func TestCheckpointReadyAndFinishAreEmptyMarkerRecords(t *testing.T) {
	var buf bytes.Buffer
	rw := newRecordWriter(&buf)
	if err := writeAll(rw.writer(), []byte("prefix")); err != nil {
		t.Fatal(err)
	}

	readyOffset := buf.Len()
	if err := encodeCheckpoint(CheckpointReady, &rw); err != nil {
		t.Fatal(err)
	}
	if err := writeAll(rw.writer(), []byte("history")); err != nil {
		t.Fatal(err)
	}
	finishOffset := buf.Len()
	if err := encodeCheckpoint(CheckpointFinish, &rw); err != nil {
		t.Fatal(err)
	}

	if got := finishOffset - readyOffset - len("history"); got != RecordHeaderLen {
		t.Fatalf("READY record size = %d, want %d", got, RecordHeaderLen)
	}
	if got := buf.Len() - finishOffset; got != RecordHeaderLen {
		t.Fatalf("FINISH record size = %d, want %d", got, RecordHeaderLen)
	}

	src := bytes.NewReader(buf.Bytes())
	if err := discardAll(src, int64(readyOffset)); err != nil {
		t.Fatal(err)
	}
	hdr, err := nextHeader(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeCheckpoint(CheckpointReady, src, hdr); err != nil {
		t.Fatal(err)
	}
	if err := discardAll(src, int64(len("history"))); err != nil {
		t.Fatal(err)
	}
	hdr, err = nextHeader(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeCheckpoint(CheckpointFinish, src, hdr); err != nil {
		t.Fatal(err)
	}
}

// zig: terminal/snapshot/checkpoint.zig: checkpoint rejects wrong tags and nonempty payloads
func TestCheckpointRejectsWrongTagsAndNonemptyPayloads(t *testing.T) {
	var buf bytes.Buffer
	rw := newRecordWriter(&buf)
	if err := encodeCheckpoint(CheckpointReady, &rw); err != nil {
		t.Fatal(err)
	}

	wrongTagSrc := bytes.NewReader(buf.Bytes())
	hdr, err := nextHeader(wrongTagSrc)
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeCheckpoint(CheckpointFinish, wrongTagSrc, hdr); !errors.Is(err, ErrUnexpectedRecordTag) {
		t.Fatalf("wrong tag err = %v, want ErrUnexpectedRecordTag", err)
	}

	var invalid bytes.Buffer
	invalidRW := newRecordWriter(&invalid)
	payload := invalidRW.begin(TagReady)
	payload.WriteByte(0)
	if err := invalidRW.finish(); err != nil {
		t.Fatal(err)
	}

	invalidSrc := bytes.NewReader(invalid.Bytes())
	hdr, err = nextHeader(invalidSrc)
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeCheckpoint(CheckpointReady, invalidSrc, hdr); !errors.Is(err, ErrPayloadNotExhausted) {
		t.Fatalf("nonempty payload err = %v, want ErrPayloadNotExhausted", err)
	}
}

// zig: terminal/snapshot/checkpoint.zig: FINISH leaves continuation bytes unread
func TestCheckpointFinishLeavesContinuationBytesUnread(t *testing.T) {
	var buf bytes.Buffer
	rw := newRecordWriter(&buf)
	if err := encodeCheckpoint(CheckpointFinish, &rw); err != nil {
		t.Fatal(err)
	}
	buf.WriteByte(0)

	src := bytes.NewReader(buf.Bytes())
	hdr, err := nextHeader(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeCheckpoint(CheckpointFinish, src, hdr); err != nil {
		t.Fatal(err)
	}
	b, err := readByte(src)
	if err != nil {
		t.Fatal(err)
	}
	if b != 0 {
		t.Fatalf("trailing byte = %#x, want 0", b)
	}
}
