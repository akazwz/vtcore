// Ported from Ghostty src/terminal/snapshot/checkpoint.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import "io"

// CheckpointKind selects READY or FINISH marker records.
type CheckpointKind uint8

const (
	CheckpointReady CheckpointKind = iota
	CheckpointFinish
)

func (k CheckpointKind) tag() RecordTag {
	switch k {
	case CheckpointReady:
		return TagReady
	case CheckpointFinish:
		return TagFinish
	default:
		panic("snapshot: invalid checkpoint kind")
	}
}

func encodeCheckpoint(kind CheckpointKind, rw *recordWriter) error {
	_ = rw.begin(kind.tag())
	return rw.finish()
}

func decodeCheckpoint(kind CheckpointKind, source io.Reader, hdr RecordHeader) error {
	rr := newRecordReader(source, hdr)
	if rr.header.Tag != kind.tag() {
		return ErrUnexpectedRecordTag
	}
	return rr.finish()
}
