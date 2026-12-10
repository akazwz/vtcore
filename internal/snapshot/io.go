// Ported from Ghostty src/terminal/snapshot/io.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package snapshot encodes and decodes Ghostty binary terminal snapshots.
package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

func assert(ok bool) {
	if !ok {
		panic("snapshot: assertion failed")
	}
}

func writeAll(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, err := w.Write(b)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}

// The functions below write to a record payload, which is in memory. They do
// not fail, and what they are given does not escape.

func writeBytes(w *bytes.Buffer, b []byte) error {
	w.Write(b)
	return nil
}

func writeString(w *bytes.Buffer, s string) error {
	w.WriteString(s)
	return nil
}

func writeByte(w *bytes.Buffer, v byte) error {
	w.WriteByte(v)
	return nil
}

func writeU16(w *bytes.Buffer, v uint16) error {
	var buf [2]byte
	binary.LittleEndian.PutUint16(buf[:], v)
	return writeBytes(w, buf[:])
}

func writeU32(w *bytes.Buffer, v uint32) error {
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], v)
	return writeBytes(w, buf[:])
}

func writeI32(w *bytes.Buffer, v int32) error {
	return writeU32(w, uint32(v))
}

func writeU64(w *bytes.Buffer, v uint64) error {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], v)
	return writeBytes(w, buf[:])
}

// memReader reads bytes that are in memory, like bytes.Reader. next also
// hands them out without a copy.
type memReader struct{ b []byte }

func (r *memReader) Read(p []byte) (int, error) {
	if len(r.b) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.b)
	r.b = r.b[n:]
	return n, nil
}

// next returns the next n bytes, which stay valid. If there are less, it
// fails as readFull does.
func (r *memReader) next(n int) ([]byte, error) {
	if n > len(r.b) {
		r.b = r.b[len(r.b):]
		return nil, io.ErrUnexpectedEOF
	}
	b := r.b[:n:n]
	r.b = r.b[n:]
	return b, nil
}

// readFull reads exactly len(buf) bytes from r. Any premature EOF (including
// zero bytes read) is normalized to io.ErrUnexpectedEOF so truncation errors
// are uniform across all wire codecs.
func readFull(r io.Reader, buf []byte) error {
	if len(buf) == 0 {
		return nil
	}
	_, err := io.ReadFull(r, buf)
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}

// scratchLen is the most bytes readSmall reads at once through the scratch of
// a reader.
const scratchLen = 64

// scratchReader passes reads on to r. It has room for small reads: a small
// array of the caller passed to an io.Reader would escape, and each of the
// many small reads of a decode would allocate.
type scratchReader struct {
	r       io.Reader
	scratch [scratchLen]byte
}

func (s *scratchReader) Read(p []byte) (int, error) { return s.r.Read(p) }

// readSmall reads exactly len(buf) bytes, at most scratchLen, as readFull. It
// reads through the scratch of the reader and copies, so that buf does not
// escape.
func readSmall(r io.Reader, buf []byte) error {
	var scratch *[scratchLen]byte
	switch r := r.(type) {
	case *memReader:
		b, err := r.next(len(buf))
		if err != nil {
			return err
		}
		copy(buf, b)
		return nil
	case *recordReader:
		scratch = &r.scratch
	case *scratchReader:
		scratch = &r.scratch
	}
	if scratch == nil || len(buf) > scratchLen {
		b := make([]byte, len(buf))
		if err := readFull(r, b); err != nil {
			return err
		}
		copy(buf, b)
		return nil
	}
	b := scratch[:len(buf)]
	if err := readFull(r, b); err != nil {
		return err
	}
	copy(buf, b)
	return nil
}

func readByte(r io.Reader) (byte, error) {
	var buf [1]byte
	if err := readSmall(r, buf[:]); err != nil {
		return 0, err
	}
	return buf[0], nil
}

func readU16(r io.Reader) (uint16, error) {
	var buf [2]byte
	if err := readSmall(r, buf[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(buf[:]), nil
}

func readU32(r io.Reader) (uint32, error) {
	var buf [4]byte
	if err := readSmall(r, buf[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(buf[:]), nil
}

func readI32(r io.Reader) (int32, error) {
	v, err := readU32(r)
	return int32(v), err
}

func readU64(r io.Reader) (uint64, error) {
	var buf [8]byte
	if err := readSmall(r, buf[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(buf[:]), nil
}

// readSizedBytes reads exactly n bytes from r without pre-allocating unbounded
// buffers for untrusted large length prefixes.
func readSizedBytes(r io.Reader, n uint32) ([]byte, error) {
	if n == 0 {
		return nil, nil
	}
	const directCap = 64 * 1024
	if n <= directCap {
		buf := make([]byte, n)
		if err := readFull(r, buf); err != nil {
			return nil, err
		}
		return buf, nil
	}
	buf, err := io.ReadAll(io.LimitReader(r, int64(n)))
	if err != nil {
		return nil, err
	}
	if uint64(len(buf)) != uint64(n) {
		return nil, io.ErrUnexpectedEOF
	}
	return buf, nil
}

// discardAll consumes exactly n bytes from r, returning io.ErrUnexpectedEOF if
// r ends early.
func discardAll(r io.Reader, n int64) error {
	var buf [512]byte
	for n > 0 {
		step := min(n, int64(len(buf)))
		if err := readFull(r, buf[:step]); err != nil {
			return err
		}
		n -= step
	}
	return nil
}
