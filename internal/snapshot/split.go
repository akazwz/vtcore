package snapshot

import (
	"bytes"
	"encoding/binary"
	"io"
	"sync"

	"github.com/akazwz/vtcore/internal/crc32c"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/terminal"
)

// Payload is a record of the pixels of a Kitty graphics image frame that Split
// left out of a snapshot, or that Encode did not write
// (EncodeOptions.Payloads).
type Payload struct {
	Key   screen.Key
	Image uint32
	// Frame is 1 for the image itself, 2 and on for its animation's frames.
	Frame uint32
	// Transmission is the image's in the terminal (graphics.Image), of one
	// Encode did not write; 0 of one split from a snapshot, which does not
	// say.
	Transmission uint64
	// Record is the whole record, its header included; nil for one Encode
	// did not write, which is Head and Pixels.
	Record []byte
	// Pixels are the frame's pixels: in Record, at its end, or the
	// terminal's own, which it does not write again, of one Encode did not
	// write; nil for a packed record.
	Pixels []byte
	// size is the image's, to pack its pixels; zero when not known.
	size packSize
}

// Head is the payload's record up to its pixels: the record is Head and
// Pixels after it. Of one Encode did not write, it is made, with the
// checksum of the whole.
func (p Payload) Head() []byte {
	if p.Record != nil {
		return p.Record[:len(p.Record)-len(p.Pixels)]
	}
	prefix := payloadPrefix(p.Key, p.Image, p.Frame, len(p.Pixels))
	head := make([]byte, RecordHeaderLen, RecordHeaderLen+len(prefix))
	hdr := RecordHeader{Tag: TagKittyImagePayload, PayloadLen: uint32(len(prefix) + len(p.Pixels))}
	hdr.CRC32C = crc32c.Update(crc32c.Update(crc32cPrefix(hdr.Tag, hdr.PayloadLen), prefix), p.Pixels)
	hdr.put((*[RecordHeaderLen]byte)(head))
	return append(head, prefix...)
}

// Whole is the payload's record: Record, or Head and Pixels in one.
func (p Payload) Whole() []byte {
	if p.Record != nil {
		return p.Record
	}
	return append(p.Head(), p.Pixels...)
}

// Split returns the snapshot in snap without the records of its images'
// pixels (TagKittyImagePayload, TagKittyImagePackedPayload), and those
// records, in the order they were. The rest is a snapshot as it was: decoded,
// its images are pending until the records are applied (Decoder.Apply). The
// records are of snap; what is left of it is a copy.
func Split(snap []byte) (head []byte, payloads []Payload, err error) {
	if len(snap) < EnvelopeLen {
		return nil, nil, io.ErrUnexpectedEOF
	}
	if err := decodeEnvelope(bytes.NewReader(snap[:EnvelopeLen])); err != nil {
		return nil, nil, err
	}
	sizes := map[packKey]packSize{}
	copied := 0
	for at := EnvelopeLen; ; {
		if len(snap)-at < RecordHeaderLen {
			return nil, nil, io.ErrUnexpectedEOF
		}
		tag := RecordTag(binary.LittleEndian.Uint16(snap[at:]))
		n := binary.LittleEndian.Uint32(snap[at+2:])
		start := at + RecordHeaderLen
		if uint64(len(snap)-start) < uint64(n) {
			return nil, nil, io.ErrUnexpectedEOF
		}
		end := start + int(n)
		switch tag {
		case TagKittyImageStorage:
			if err := learnImageSizes(snap[start:end], sizes); err != nil {
				return nil, nil, err
			}
		case TagKittyImagePayload, TagKittyImagePackedPayload:
			p, err := payloadOf(tag, snap[at:end], sizes)
			if err != nil {
				return nil, nil, err
			}
			payloads = append(payloads, p)
			head = append(head, snap[copied:at]...)
			copied = end
		case TagFinish:
			if payloads == nil {
				return snap, nil, nil
			}
			return append(head, snap[copied:]...), payloads, nil
		}
		at = end
	}
}

// payloadOf reads which frame a payload record is of.
func payloadOf(tag RecordTag, record []byte, sizes map[packKey]packSize) (Payload, error) {
	r := bytes.NewReader(record[RecordHeaderLen:])
	key, err := decodeKittyKey(r)
	if err != nil {
		return Payload{}, err
	}
	var ids [2]uint32 // image ID, frame
	for i := range ids {
		if ids[i], err = readU32(r); err != nil {
			return Payload{}, err
		}
	}
	n, err := readU64(r)
	if err != nil {
		return Payload{}, err
	}
	p := Payload{Key: key, Image: ids[0], Frame: ids[1], Record: record, size: sizes[packKey{key, ids[0]}]}
	if tag == TagKittyImagePayload {
		switch {
		case n > uint64(r.Len()):
			return Payload{}, io.ErrUnexpectedEOF
		case n < uint64(r.Len()):
			return Payload{}, ErrPayloadNotExhausted
		}
		p.Pixels = record[len(record)-r.Len():]
	}
	return p, nil
}

// packers keeps packers, and their compressors, for the next payload.
var packers = sync.Pool{New: func() any { return new(packer) }}

// Pack returns the record packed as Pack packs it, or Record when that would
// not make it smaller. The result is the caller's.
func (p Payload) Pack() ([]byte, error) {
	if p.Pixels == nil {
		return p.Record, nil
	}
	pk := packers.Get().(*packer)
	defer packers.Put(pk)
	var record []byte
	var err error
	if p.Record == nil {
		record, err = pk.packPixels(payloadPrefix(p.Key, p.Image, p.Frame, len(p.Pixels)), p.Pixels, p.size)
	} else {
		var hdr RecordHeader
		if hdr, err = decodeRecordHeader(bytes.NewReader(p.Record)); err != nil {
			return nil, err
		}
		record, err = pk.pack(hdr, p.Record[RecordHeaderLen:], map[packKey]packSize{{p.Key, p.Image}: p.size})
	}
	if err != nil || record == nil {
		return p.Whole(), err
	}
	// The packer's buffer is given away, and the next gets its own.
	pk.record = bytes.Buffer{}
	return record, nil
}

// payloadTarget is the screen key restored, for the pixels of its images.
func (d *Decoder) payloadTarget(tm *terminal.Terminal, key screen.Key) (kittyPayloadTarget, bool) {
	s := d.restoredScreen(tm, key)
	if s == nil {
		return kittyPayloadTarget{}, false
	}
	return kittyPayloadTarget{screen: s, readyGen: d.kittyGenerations[key]}, true
}

// Apply applies a record of pixels that Split left out of the snapshot, as
// Next applies one in it: it completes a frame of an image the snapshot had,
// if the frame is still pending and the image the same. It can be called once
// Ready returned, before the history is done or after; a record that does not
// read is an error, and changes nothing else.
func (d *Decoder) Apply(tm *terminal.Terminal, record []byte) (*Progress, error) {
	switch d.state {
	case decoderStart:
		return nil, ErrDecoderNotReady
	case decoderFailed:
		return nil, ErrDecoderFailed
	}
	r := bytes.NewReader(record)
	hdr, err := decodeRecordHeader(r)
	if err != nil {
		return nil, err
	}
	if hdr.Tag != TagKittyImagePayload && hdr.Tag != TagKittyImagePackedPayload {
		return nil, ErrUnexpectedRecordTag
	}
	if uint64(r.Len()) > uint64(hdr.PayloadLen) {
		return nil, ErrPayloadNotExhausted
	}
	return d.payload(tm, r, hdr)
}

// Pending reports the length of the pixels of a frame, 1 for the image itself,
// of an image the snapshot had, that are still pending: ok is false when they
// came, or the image is gone or another.
func (d *Decoder) Pending(tm *terminal.Terminal, key screen.Key, image, frame uint32) (n int, ok bool) {
	if d.state == decoderStart || d.state == decoderFailed {
		return 0, false
	}
	t, ok := d.payloadTarget(tm, key)
	if !ok {
		return 0, false
	}
	_, n, ok = t.pendingFrame(image, frame)
	return n, ok
}

// Fill completes a pending frame of an image the snapshot had with pixels the
// caller has, as Apply does with a record: it reports false, and changes
// nothing, unless Pending reports len(pixels). The storage keeps pixels, and
// draws into them later.
func (d *Decoder) Fill(tm *terminal.Terminal, key screen.Key, image, frame uint32, pixels []byte) bool {
	if d.state == decoderStart || d.state == decoderFailed {
		return false
	}
	t, ok := d.payloadTarget(tm, key)
	if !ok {
		return false
	}
	ticket, n, ok := t.pendingFrame(image, frame)
	return ok && n == len(pixels) && t.complete(ticket, frame, pixels)
}
