package snapshot

import "encoding/binary"

// The filter of packed images (pack.go) for the pixels nearly every image
// has: 4 bytes, opaque (3 stored) or not, and 3. Four pixels a turn, read and
// written a word at a time, each byte less the byte a pixel before it, or
// plus it, by arithmetic on all the bytes of a word at once with no carry
// from one into the next. Byte by byte, a 3456x2234 image took 9 ms to filter
// and 13 to undo on an M1 Max, more than DEFLATE of a plain one; a turn
// writes up to 2 bytes past its pixels, which the next turn, or the bytes
// after it, overwrite.

const (
	low7 = 0x7F7F7F7F7F7F7F7F
	high = 0x8080808080808080
)

// subBytes is a-b, and addBytes a+b, byte by byte, modulo 256 each.
func subBytes(a, b uint64) uint64 { return ((a | high) - (b & low7)) ^ ((a ^ ^b) & high) }
func addBytes(a, b uint64) uint64 { return ((a & low7) + (b & low7)) ^ ((a ^ b) & high) }

// subQuads filters the pixels of src into dst four at a time, while whole
// words can be read and written, and says how far it went and the stored
// bytes of the last pixel.
func subQuads(dst, src []byte, bpp, stored int) (i, o int, prev uint64) {
	n, m := len(src), len(dst)
	switch {
	case bpp == 4 && stored == 3:
		for len(src) >= 16 && len(dst) >= 14 {
			v, w := binary.LittleEndian.Uint64(src), binary.LittleEndian.Uint64(src[8:])
			c := v&0xFFFFFF | v>>8&0xFFFFFF000000
			e := w&0xFFFFFF | w>>8&0xFFFFFF000000
			binary.LittleEndian.PutUint64(dst, subBytes(c, prev|c<<24))
			binary.LittleEndian.PutUint64(dst[6:], subBytes(e, c>>24|e<<24))
			prev = e >> 24
			src, dst = src[16:], dst[12:]
		}
	case bpp == 4:
		for len(src) >= 16 && len(dst) >= 16 {
			v, w := binary.LittleEndian.Uint64(src), binary.LittleEndian.Uint64(src[8:])
			binary.LittleEndian.PutUint64(dst, subBytes(v, prev|v<<32))
			binary.LittleEndian.PutUint64(dst[8:], subBytes(w, v>>32|w<<32))
			prev = w >> 32
			src, dst = src[16:], dst[16:]
		}
	case bpp == 3:
		for len(src) >= 14 && len(dst) >= 14 {
			c := binary.LittleEndian.Uint64(src) & 0xFFFFFFFFFFFF
			e := binary.LittleEndian.Uint64(src[6:]) & 0xFFFFFFFFFFFF
			binary.LittleEndian.PutUint64(dst, subBytes(c, prev|c<<24))
			binary.LittleEndian.PutUint64(dst[6:], subBytes(e, c>>24|e<<24))
			prev = e >> 24
			src, dst = src[12:], dst[12:]
		}
	}
	return n - len(src), m - len(dst), prev
}

// unsubQuads undoes subQuads. Each of four pixels is the one before them plus
// the sum of its bytes and those before it in the four, which do not wait on
// it: a turn waits on the turn before for one addition.
func unsubQuads(dst, src []byte, bpp, stored int) (i, o int, prev uint64) {
	n, m := len(src), len(dst)
	switch {
	case bpp == 4 && stored == 3:
		for len(src) >= 14 && len(dst) >= 16 {
			a, b := binary.LittleEndian.Uint64(src), binary.LittleEndian.Uint64(src[6:])
			s0, s1 := a&0xFFFFFF, addBytes(a&0xFFFFFF, a>>24&0xFFFFFF)
			s2 := addBytes(s1, b&0xFFFFFF)
			s3 := addBytes(s2, b>>24&0xFFFFFF)
			p0, p1, p2, p3 := addBytes(prev, s0), addBytes(prev, s1), addBytes(prev, s2), addBytes(prev, s3)
			binary.LittleEndian.PutUint64(dst, p0|p1<<32|0xFF000000FF000000)
			binary.LittleEndian.PutUint64(dst[8:], p2|p3<<32|0xFF000000FF000000)
			prev = p3
			src, dst = src[12:], dst[16:]
		}
	case bpp == 4:
		for len(src) >= 16 && len(dst) >= 16 {
			a, b := binary.LittleEndian.Uint64(src), binary.LittleEndian.Uint64(src[8:])
			s0, s1 := a&0xFFFFFFFF, addBytes(a&0xFFFFFFFF, a>>32)
			s2 := addBytes(s1, b&0xFFFFFFFF)
			s3 := addBytes(s2, b>>32)
			p0, p1, p2, p3 := addBytes(prev, s0), addBytes(prev, s1), addBytes(prev, s2), addBytes(prev, s3)
			binary.LittleEndian.PutUint64(dst, p0|p1<<32)
			binary.LittleEndian.PutUint64(dst[8:], p2|p3<<32)
			prev = p3
			src, dst = src[16:], dst[16:]
		}
	case bpp == 3:
		for len(src) >= 14 && len(dst) >= 14 {
			a, b := binary.LittleEndian.Uint64(src), binary.LittleEndian.Uint64(src[6:])
			s0, s1 := a&0xFFFFFF, addBytes(a&0xFFFFFF, a>>24&0xFFFFFF)
			s2 := addBytes(s1, b&0xFFFFFF)
			s3 := addBytes(s2, b>>24&0xFFFFFF)
			p0, p1, p2, p3 := addBytes(prev, s0), addBytes(prev, s1), addBytes(prev, s2), addBytes(prev, s3)
			binary.LittleEndian.PutUint64(dst, p0|p1<<24)
			binary.LittleEndian.PutUint64(dst[6:], p2|p3<<24)
			prev = p3
			src, dst = src[12:], dst[12:]
		}
	}
	return n - len(src), m - len(dst), prev
}
