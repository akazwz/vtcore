package snapshot

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"io"

	"github.com/akazwz/vtcore/internal/crc32c"
	"github.com/akazwz/vtcore/internal/screen"
)

// A packed payload (TagKittyImagePackedPayload) is vtcore's own record, not
// Ghostty's: the pixels of a Kitty graphics image frame as a payload record
// has them (TagKittyImagePayload), made smaller for a network. Its payload,
// little-endian:
//
//	key u16, image ID u32, frame u32, decoded length u64: as a payload's
//	width u32: the pixels in a row
//	pixel bytes u8: 1 to 4
//	flags u8: bit 0, the last byte of every pixel was 0xFF and is not stored
//	the rest: a raw DEFLATE stream (RFC 1951) of the rows, each stored byte
//	less the one a pixel before it in its row (0 before the first pixel)
//
// The filter is PNG's Sub; with an opaque image's alpha left out, a photo
// packs to the size of its PNG (7.75 MB of 30.9 MB for one of 3456x2234) at a
// fifth of the cost of encoding the PNG.
//
// A decoder that does not know the record skips it, as it does every record of
// an unknown tag, and the image stays pending: a packed snapshot is for
// decoders that know it. The encoder never writes one; Pack makes them from a
// snapshot, for what reads it across a network.
const TagKittyImagePackedPayload RecordTag = 0x7601

// packMinLen is the smallest payload packed: below it, the record is copied.
const packMinLen = 4096

// packChunk is about how much is filtered at once.
const packChunk = 64 << 10

// packFlagOpaque says that the last byte of every pixel, 0xFF, is not stored.
const packFlagOpaque = 1

// ErrInvalidPackedPayload is a packed payload that does not unpack to its
// decoded length.
var ErrInvalidPackedPayload = errors.New("snapshot: invalid packed kitty payload")

// packKey is an image of a screen.
type packKey struct {
	key screen.Key
	id  uint32
}

// Pack returns the snapshot in snap, through FINISH, with the pixels of its
// Kitty graphics images packed: each payload record of at least packMinLen
// bytes becomes a TagKittyImagePackedPayload record when that is smaller.
// Every other record, and what follows FINISH, is as it was; with nothing to
// pack, the result is snap itself.
func Pack(snap []byte) ([]byte, error) {
	if len(snap) < EnvelopeLen {
		return nil, io.ErrUnexpectedEOF
	}
	if err := decodeEnvelope(bytes.NewReader(snap[:EnvelopeLen])); err != nil {
		return nil, err
	}
	var p packer
	sizes := map[packKey]packSize{}
	var out []byte // what is packed: snap up to copied, its records rewritten
	copied := 0
	for at := EnvelopeLen; ; {
		if len(snap)-at < RecordHeaderLen {
			return nil, io.ErrUnexpectedEOF
		}
		hdr := RecordHeader{
			Tag:        RecordTag(binary.LittleEndian.Uint16(snap[at:])),
			PayloadLen: binary.LittleEndian.Uint32(snap[at+2:]),
			CRC32C:     binary.LittleEndian.Uint32(snap[at+6:]),
		}
		start := at + RecordHeaderLen
		if uint64(len(snap)-start) < uint64(hdr.PayloadLen) {
			return nil, io.ErrUnexpectedEOF
		}
		end := start + int(hdr.PayloadLen)
		payload := snap[start:end]
		switch hdr.Tag {
		case TagKittyImageStorage:
			if err := learnImageSizes(payload, sizes); err != nil {
				return nil, err
			}
		case TagKittyImagePayload:
			record, err := p.pack(hdr, payload, sizes)
			if err != nil {
				return nil, err
			}
			if record != nil {
				out = append(append(out, snap[copied:at]...), record...)
				copied = end
			}
		case TagFinish:
			if out == nil {
				return snap, nil
			}
			return append(out, snap[copied:]...), nil
		}
		at = end
	}
}

// packSize is the size of an image in pixels.
type packSize struct{ width, height uint32 }

// learnImageSizes reads the sizes of the images of a storage record.
func learnImageSizes(payload []byte, sizes map[packKey]packSize) error {
	r := bytes.NewReader(payload)
	key, err := decodeKittyKey(r)
	if err != nil {
		return err
	}
	var counts [4]uint32 // next image ID, next placement ID, images, placements
	for i := range counts {
		if counts[i], err = readU32(r); err != nil {
			return err
		}
	}
	if _, err := readByte(r); err != nil { // the loading image's presence
		return err
	}
	for range counts[2] {
		di, err := decodeKittyImageEntry(r)
		if err != nil {
			return err
		}
		sizes[packKey{key, di.image.ID}] = packSize{di.image.Width, di.image.Height}
	}
	return nil
}

// packer packs payloads, keeping its buffers and compressor for the next.
type packer struct {
	filtered []byte
	record   bytes.Buffer
	fw       *flate.Writer
}

// pack returns payload, a TagKittyImagePayload record's, as a whole packed
// record, or nil for it to be kept as it is: too small, of an image whose
// size is not known, or no smaller packed. The record is the packer's until
// the next.
func (p *packer) pack(hdr RecordHeader, payload []byte, sizes map[packKey]packSize) ([]byte, error) {
	r := bytes.NewReader(payload)
	key, err := decodeKittyKey(r)
	if err != nil {
		return nil, err
	}
	id, err := readU32(r)
	if err != nil {
		return nil, err
	}
	if _, err := readU32(r); err != nil { // frame
		return nil, err
	}
	n, err := readU64(r)
	if err != nil {
		return nil, err
	}
	head := len(payload) - r.Len()
	data := payload[head:]
	size, ok := sizes[packKey{key, id}]
	pixels := uint64(size.width) * uint64(size.height)
	if !ok || n != uint64(len(data)) || len(data) < packMinLen || pixels == 0 || n%pixels != 0 || n/pixels > 4 {
		return nil, nil
	}
	// What is rewritten is checked as a decoder would: packing must not
	// make bytes that went wrong look right.
	if crc32c.Update(crc32cPrefix(hdr.Tag, hdr.PayloadLen), payload) != hdr.CRC32C {
		return nil, ErrInvalidChecksum
	}
	return p.packPixels(payload[:head], data, size)
}

// packPixels is pack's of a record's prefix, before the pixels, and its
// pixels, data, of an image of size; nil for them to be kept as they are.
func (p *packer) packPixels(prefix, data []byte, size packSize) ([]byte, error) {
	pixels := uint64(size.width) * uint64(size.height)
	n := uint64(len(data))
	if len(data) < packMinLen || pixels == 0 || n%pixels != 0 || n/pixels > 4 {
		return nil, nil
	}
	bpp := int(n / pixels)
	width := int(size.width)

	stored, flags := bpp, byte(0)
	if (bpp == 2 || bpp == 4) && opaque(data, bpp) {
		stored, flags = bpp-1, packFlagOpaque
	}

	p.record.Reset()
	p.record.Write(make([]byte, RecordHeaderLen))
	p.record.Write(prefix)
	var layout [6]byte
	binary.LittleEndian.PutUint32(layout[0:], uint32(width))
	layout[4], layout[5] = byte(bpp), flags
	p.record.Write(layout[:])
	if p.fw == nil {
		fw, err := flate.NewWriter(&p.record, flate.BestSpeed)
		if err != nil {
			return nil, err
		}
		p.fw = fw
	} else {
		p.fw.Reset(&p.record)
	}
	// Filtered a few rows at a time, which DEFLATE reads while they are in
	// the cache, into a buffer that stays small.
	rowIn, rowOut := width*bpp, width*stored
	rows := max(1, packChunk/rowOut)
	p.filtered = growTo(p.filtered, rows*rowOut)
	for y := 0; y < len(data); y += rows * rowIn {
		in := data[y:min(y+rows*rowIn, len(data))]
		out := p.filtered[:len(in)/bpp*stored]
		subFilter(out, in, width, bpp, stored)
		if _, err := p.fw.Write(out); err != nil {
			return nil, err
		}
	}
	if err := p.fw.Close(); err != nil {
		return nil, err
	}
	record := p.record.Bytes()
	if len(record) >= RecordHeaderLen+len(prefix)+len(data) {
		return nil, nil
	}
	body := record[RecordHeaderLen:]
	packed := RecordHeader{Tag: TagKittyImagePackedPayload, PayloadLen: uint32(len(body))}
	packed.CRC32C = crc32c.Update(crc32cPrefix(packed.Tag, packed.PayloadLen), body)
	packed.put((*[RecordHeaderLen]byte)(record))
	return record, nil
}

// opaque reports whether the last byte of every pixel of data is 0xFF: of
// pixels of 4 bytes, two at a time.
func opaque(data []byte, bpp int) bool {
	i := 0
	if bpp == 4 {
		const alphas = 0xFF000000FF000000
		for ; i+8 <= len(data); i += 8 {
			if binary.LittleEndian.Uint64(data[i:])&alphas != alphas {
				return false
			}
		}
	}
	for i += bpp - 1; i < len(data); i += bpp {
		if data[i] != 0xFF {
			return false
		}
	}
	return true
}

// subFilter writes to dst the first stored bytes of each pixel of src, rows
// of width pixels of bpp bytes, each less the byte a pixel before it in its
// row.
func subFilter(dst, src []byte, width, bpp, stored int) {
	row, out := width*bpp, width*stored
	for y, o := 0, 0; y+row <= len(src); y, o = y+row, o+out {
		subRow(dst[o:o+out], src[y:y+row], bpp, stored)
	}
}

// subRow is subFilter's for one row. Pixels of 3 and 4 bytes, nearly all
// there are, go four at a time (subfilter.go).
func subRow(dst, src []byte, bpp, stored int) {
	i, o := 0, 0
	var prev uint64
	if bpp >= 3 {
		i, o, prev = subQuads(dst, src, bpp, stored)
	}
	for ; i < len(src); i += bpp {
		for c := range stored {
			dst[o] = src[i+c] - byte(prev>>(8*c))
			o++
		}
		prev = 0
		for c := range stored {
			prev |= uint64(src[i+c]) << (8 * c)
		}
	}
}

// unsubRow undoes subRow: src the stored bytes of a row's pixels, dst the
// pixels, each byte not stored 0xFF.
func unsubRow(dst, src []byte, bpp, stored int) {
	i, o := 0, 0
	var prev uint64
	if bpp >= 3 {
		i, o, prev = unsubQuads(dst, src, bpp, stored)
	}
	for ; i < len(src); o += bpp {
		for c := range stored {
			v := src[i] + byte(prev>>(8*c))
			dst[o+c] = v
			prev = prev&^(0xFF<<(8*c)) | uint64(v)<<(8*c)
			i++
		}
		if stored < bpp {
			dst[o+bpp-1] = 0xFF
		}
	}
}

// unpack reads from r a packed payload's DEFLATE stream into data, rows of
// width pixels of bpp bytes, and the end of the stream after them.
func unpack(r io.Reader, data []byte, width, bpp int, flags byte) error {
	stored := bpp
	if flags&packFlagOpaque != 0 {
		stored = bpp - 1
	}
	fr := flate.NewReader(r)
	defer fr.Close()
	in := make([]byte, width*stored)
	row := width * bpp
	for y := 0; y < len(data); y += row {
		if _, err := io.ReadFull(fr, in); err != nil {
			return ErrInvalidPackedPayload
		}
		unsubRow(data[y:y+row], in, bpp, stored)
	}
	var one [1]byte
	if n, err := fr.Read(one[:]); n != 0 || err != io.EOF {
		return ErrInvalidPackedPayload
	}
	return nil
}

// packedLayout reads what a packed payload says of its rows after the
// payload's fields, and checks it against the decoded length.
func packedLayout(r io.Reader, decodedLen uint64) (width, bpp int, flags byte, err error) {
	w, err := readU32(r)
	if err != nil {
		return 0, 0, 0, err
	}
	b, err := readByte(r)
	if err != nil {
		return 0, 0, 0, err
	}
	flags, err = readByte(r)
	if err != nil {
		return 0, 0, 0, err
	}
	width, bpp = int(w), int(b)
	row := uint64(w) * uint64(b)
	if w == 0 || b < 1 || b > 4 || flags&^packFlagOpaque != 0 ||
		flags&packFlagOpaque != 0 && b != 2 && b != 4 || decodedLen%row != 0 {
		return 0, 0, 0, ErrInvalidPackedPayload
	}
	return width, bpp, flags, nil
}

func growTo(b []byte, n int) []byte {
	if cap(b) < n {
		return make([]byte, n)
	}
	return b[:n]
}
