// Ported from Ghostty src/terminal/snapshot/continuation.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"errors"
	"io"
	"math"

	"github.com/akazwz/vtcore/internal/stream"
)

// Continuation holds the minimal canonical unfinished VT/UTF-8 byte sequence
// required to bring a fresh stream to the same parser state. Empty Bytes means
// the ground state.
type Continuation struct {
	Bytes []byte
}

// IsGround reports whether the continuation represents the ground parser state.
func (c Continuation) IsGround() bool { return len(c.Bytes) == 0 }

var (
	// ErrContinuationOverflow means continuation bytes exceed the u32 wire length.
	ErrContinuationOverflow = errors.New("snapshot: continuation length overflow")

	// ErrContinuationLimitExceeded means a decoded CONTINUATION exceeds caller maxBytes.
	ErrContinuationLimitExceeded = errors.New("snapshot: continuation limit exceeded")
)

func validateContinuation(v Continuation) error {
	if len(v.Bytes) == 0 {
		return nil
	}
	if uint64(len(v.Bytes)) > math.MaxUint32 {
		return ErrContinuationOverflow
	}
	return stream.ValidateContinuation(v.Bytes)
}

func encodeContinuation(v Continuation, rw *recordWriter) error {
	if err := validateContinuation(v); err != nil {
		return err
	}
	payload := rw.begin(TagContinuation)
	if len(v.Bytes) > 0 {
		if _, err := payload.Write(v.Bytes); err != nil {
			rw.cancel()
			return err
		}
	}
	return rw.finish()
}

func decodeContinuation(source io.Reader, hdr RecordHeader, maxBytes int) (Continuation, error) {
	rr := newRecordReader(source, hdr)
	if rr.header.Tag != TagContinuation {
		return Continuation{}, ErrUnexpectedRecordTag
	}
	if maxBytes < 0 || uint64(rr.header.PayloadLen) > uint64(maxBytes) {
		return Continuation{}, ErrContinuationLimitExceeded
	}
	if rr.header.PayloadLen == 0 {
		if err := rr.finish(); err != nil {
			return Continuation{}, err
		}
		return Continuation{}, nil
	}
	buf, err := readSizedBytes(rr.payloadReader(), rr.header.PayloadLen)
	if err != nil {
		return Continuation{}, err
	}
	if err := rr.finish(); err != nil {
		return Continuation{}, err
	}
	if err := stream.ValidateContinuation(buf); err != nil {
		return Continuation{}, err
	}
	return Continuation{Bytes: buf}, nil
}
