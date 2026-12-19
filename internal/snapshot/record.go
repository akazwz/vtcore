// Ported from Ghostty src/terminal/snapshot/record.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"sync"

	"github.com/akazwz/vtcore/internal/crc32c"
)

var crc32cTable = crc32c.Table()

func crc32cSum(data []byte) uint32 {
	return crc32c.Update(0, data)
}

func crc32cPrefix(tag RecordTag, payloadLen uint32) uint32 {
	var prefix [6]byte
	binary.LittleEndian.PutUint16(prefix[0:2], uint16(tag))
	binary.LittleEndian.PutUint32(prefix[2:6], payloadLen)
	// A byte at a time with the table, as crc32.Update does for few bytes:
	// passing the prefix to it would move it to the heap.
	crc := ^uint32(0)
	for _, b := range prefix {
		crc = crc32cTable[byte(crc)^b] ^ crc>>8
	}
	return ^crc
}

// RecordTag identifies the layout and meaning of a snapshot record payload.
type RecordTag uint16

const (
	TagTerminal                 RecordTag = 1
	TagScreen                   RecordTag = 2
	TagPage                     RecordTag = 3
	TagHistory                  RecordTag = 4
	TagReady                    RecordTag = 5
	TagFinish                   RecordTag = 6
	TagContinuation             RecordTag = 7
	TagKittyImageStorage        RecordTag = 8
	TagKittyImagePayload        RecordTag = 9
	TagKittyImagePagePlacements RecordTag = 10
)

// Known reports whether this decoder understands records with tag t: Ghostty's,
// and vtcore's packed payloads (pack.go).
func (t RecordTag) Known() bool {
	return t >= TagTerminal && t <= TagKittyImagePagePlacements || t == TagKittyImagePackedPayload
}

func (t RecordTag) tagName() (string, bool) {
	switch t {
	case TagTerminal:
		return "terminal", true
	case TagScreen:
		return "screen", true
	case TagPage:
		return "page", true
	case TagHistory:
		return "history", true
	case TagReady:
		return "ready", true
	case TagFinish:
		return "finish", true
	case TagContinuation:
		return "continuation", true
	case TagKittyImageStorage:
		return "kitty_image_storage", true
	case TagKittyImagePackedPayload:
		return "kitty_image_packed_payload", true
	case TagKittyImagePayload:
		return "kitty_image_payload", true
	case TagKittyImagePagePlacements:
		return "kitty_image_page_placements", true
	default:
		return "", false
	}
}

// RecordHeaderLen is the fixed byte length of every record header.
const RecordHeaderLen = 10

// RecordHeader is the 10-byte framing preceding every record payload.
type RecordHeader struct {
	Tag        RecordTag
	PayloadLen uint32
	CRC32C     uint32
}

var (
	// ErrInvalidChecksum means the payload did not match the header CRC32C.
	ErrInvalidChecksum = errors.New("snapshot: invalid checksum")

	// ErrPayloadNotExhausted means a record decoder did not consume all declared bytes.
	ErrPayloadNotExhausted = errors.New("snapshot: payload not exhausted")

	// ErrPayloadTooLarge means a record payload exceeds the 32-bit wire length limit.
	ErrPayloadTooLarge = errors.New("snapshot: payload too large")

	// ErrUnexpectedRecordTag means a valid record had a tag different from expected.
	ErrUnexpectedRecordTag = errors.New("snapshot: unexpected record tag")
)

func (h RecordHeader) encode(w io.Writer) error {
	var buf [RecordHeaderLen]byte
	h.put(&buf)
	return writeAll(w, buf[:])
}

func (h RecordHeader) put(buf *[RecordHeaderLen]byte) {
	binary.LittleEndian.PutUint16(buf[0:2], uint16(h.Tag))
	binary.LittleEndian.PutUint32(buf[2:6], h.PayloadLen)
	binary.LittleEndian.PutUint32(buf[6:10], h.CRC32C)
}

func decodeRecordHeader(r io.Reader) (RecordHeader, error) {
	var buf [RecordHeaderLen]byte
	if err := readSmall(r, buf[:]); err != nil {
		return RecordHeader{}, err
	}
	return RecordHeader{
		Tag:        RecordTag(binary.LittleEndian.Uint16(buf[0:2])),
		PayloadLen: binary.LittleEndian.Uint32(buf[2:6]),
		CRC32C:     binary.LittleEndian.Uint32(buf[6:10]),
	}, nil
}

// recordWriter buffers one record payload at a time, computes its length and
// CRC32C, and writes header + payload to dst.
type recordWriter struct {
	dst       io.Writer
	scratch   *bytes.Buffer
	header    [RecordHeaderLen]byte // memory for the header, which goes to dst
	hasActive bool
	activeTag RecordTag
	// payloads takes the records of images' pixels in place of dst
	// (EncodeOptions.Payloads).
	payloads *[]Payload
}

// payloads keeps the buffers of record payloads from one snapshot for the
// next: a payload is built whole before it is written, and a buffer that grew
// for the largest page is not grown again.
var payloads = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// maxPooledPayload is the largest buffer kept for another snapshot.
const maxPooledPayload = 8 << 20

func newRecordWriter(dst io.Writer) recordWriter {
	return recordWriter{dst: dst, scratch: payloads.Get().(*bytes.Buffer)}
}

// release gives the buffer back. The writer is not used after it.
func (w *recordWriter) release() {
	if w.scratch.Cap() <= maxPooledPayload {
		w.scratch.Reset()
		payloads.Put(w.scratch)
	}
	w.scratch = nil
}

func (w *recordWriter) writer() io.Writer {
	assert(!w.hasActive)
	return w.dst
}

func (w *recordWriter) begin(tag RecordTag) *bytes.Buffer {
	assert(!w.hasActive)
	assert(w.scratch.Len() == 0)
	w.hasActive = true
	w.activeTag = tag
	return w.scratch
}

func (w *recordWriter) finish() error {
	assert(w.hasActive)
	tag := w.activeTag
	defer w.cancel()

	payload := w.scratch.Bytes()
	if uint64(len(payload)) > math.MaxUint32 {
		return ErrPayloadTooLarge
	}
	payloadLen := uint32(len(payload))
	crc := crc32c.Update(crc32cPrefix(tag, payloadLen), payload)

	hdr := RecordHeader{
		Tag:        tag,
		PayloadLen: payloadLen,
		CRC32C:     crc,
	}
	hdr.put(&w.header)
	if err := writeAll(w.dst, w.header[:]); err != nil {
		return err
	}
	return writeAll(w.dst, payload)
}

// whole writes a record of parts, which are not copied: a record of an
// image's pixels is tens of MB, and building it in scratch first cost a
// buffer as large, grown to it (and faulted in) for every snapshot.
func (w *recordWriter) whole(tag RecordTag, parts ...[]byte) error {
	assert(!w.hasActive)
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	if uint64(n) > math.MaxUint32 {
		return ErrPayloadTooLarge
	}
	crc := crc32cPrefix(tag, uint32(n))
	for _, p := range parts {
		crc = crc32c.Update(crc, p)
	}
	hdr := RecordHeader{Tag: tag, PayloadLen: uint32(n), CRC32C: crc}
	hdr.put(&w.header)
	if err := writeAll(w.dst, w.header[:]); err != nil {
		return err
	}
	for _, p := range parts {
		if err := writeAll(w.dst, p); err != nil {
			return err
		}
	}
	return nil
}

func (w *recordWriter) cancel() {
	w.scratch.Reset()
	w.hasActive = false
}

// recordReader reads exactly header.PayloadLen bytes from source while updating
// the record CRC32C.
type recordReader struct {
	source    io.Reader
	header    RecordHeader
	remaining uint32
	crc       uint32
	scratch   [scratchLen]byte // for readSmall
}

func newRecordReader(source io.Reader, hdr RecordHeader) recordReader {
	return recordReader{
		source:    source,
		header:    hdr,
		remaining: hdr.PayloadLen,
		crc:       crc32cPrefix(hdr.Tag, hdr.PayloadLen),
	}
}

func initRecordReader(source io.Reader) (recordReader, error) {
	hdr, err := nextHeader(source)
	if err != nil {
		return recordReader{}, err
	}
	return newRecordReader(source, hdr), nil
}

func (r *recordReader) Read(p []byte) (int, error) {
	if r.remaining == 0 {
		return 0, io.EOF
	}
	if uint64(len(p)) > uint64(r.remaining) {
		p = p[:r.remaining]
	}
	n, err := r.source.Read(p)
	if n > 0 {
		r.remaining -= uint32(n)
		r.crc = crc32c.Update(r.crc, p[:n])
	}
	return n, err
}

func (r *recordReader) payloadReader() io.Reader {
	return r
}

func (r *recordReader) finish() error {
	if r.remaining != 0 {
		return ErrPayloadNotExhausted
	}
	if r.crc != r.header.CRC32C {
		return ErrInvalidChecksum
	}
	return nil
}

// nextHeader reads the next record header with a known tag, validating and
// skipping any unknown-tag records encountered along the way.
func nextHeader(source io.Reader) (RecordHeader, error) {
	for {
		hdr, err := decodeRecordHeader(source)
		if err != nil {
			return RecordHeader{}, err
		}
		if hdr.Tag.Known() {
			return hdr, nil
		}
		skipped := newRecordReader(source, hdr)
		if err := discardAll(skipped.payloadReader(), int64(hdr.PayloadLen)); err != nil {
			return RecordHeader{}, err
		}
		if err := skipped.finish(); err != nil {
			return RecordHeader{}, err
		}
	}
}
