// Ported from Ghostty src/simd/vt.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package stream

import (
	"bytes"
	"encoding/binary"

	"github.com/akazwz/vtcore/internal/vec"
)

// isASCII reports whether all bytes are below 0x80.
func isASCII(b []byte) bool {
	for len(b) >= 8 {
		if binary.LittleEndian.Uint64(b)&0x8080808080808080 != 0 {
			return false
		}
		b = b[8:]
	}
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

// decode decodes UTF-8 until an ESC or an incomplete sequence at the end, and
// returns how many bytes it decoded to how many codepoints. Invalid sequences
// are replaced as in "U+FFFD Substitution of Maximal Subparts".
//
// If ascii is true, the bytes are ASCII and out is not used. Otherwise out must
// have room for a codepoint for every byte.
func decode(in []byte, out []uint32) (consumed, decoded int, ascii bool) {
	end := bytes.IndexByte(in, 0x1B)
	atEnd := end < 0
	if atEnd {
		end = len(in)
	}
	b := in[:end]
	if isASCII(b) {
		return len(b), len(b), true
	}
	i, n := decodeText(b, out, atEnd)
	return i, n, false
}

// decodeText is decode of text that is not all ASCII. It is a function of its
// own so that decode, which all text goes through, stays small for ASCII.
func decodeText(b []byte, out []uint32, atEnd bool) (consumed, decoded int) {
	i, n := 0, 0
	for i < len(b) {
		c := b[i]
		if c < 0x80 {
			// A run of ASCII, eight at a time.
			for i+8 <= len(b) {
				w := binary.LittleEndian.Uint64(b[i:])
				if w&0x8080808080808080 != 0 {
					break
				}
				o := out[n : n+8 : n+8]
				for k := range o {
					o[k] = uint32(byte(w >> (8 * k)))
				}
				n += 8
				i += 8
			}
			for i < len(b) && b[i] < 0x80 {
				out[n] = uint32(b[i])
				n++
				i++
			}
			continue
		}

		// Complete sequences of two bytes, and of three whose second byte can
		// be any continuation byte (all but after E0 and ED), which are most
		// of the text that is not ASCII.
		if 0xC2 <= c && c <= 0xDF && i+1 < len(b) && b[i+1]&0xC0 == 0x80 {
			out[n] = uint32(c&0x1F)<<6 | uint32(b[i+1]&0x3F)
			n++
			i += 2
			continue
		}
		if c&0xF0 == 0xE0 && i+4 <= len(b) {
			// A run of them, such as CJK, a load each.
			start := i
			// If sequences begin where the fourth and the eighth of a run
			// would, it most likely is a long one. The call is slower for
			// others.
			if vec.FastWide && len(b)-i >= 3*vec.MinWide && b[i+9]&b[i+21]&0xF0 == 0xE0 {
				m := vec.Decode3(out[n:], b[i:])
				n += m
				i += 3 * m
			}
			for i+4 <= len(b) {
				x := binary.LittleEndian.Uint32(b[i:])
				lead := x & 0x0F
				if x&0xC0C0F0 != 0x8080E0 || lead == 0 || lead == 0x0D {
					break
				}
				out[n] = lead<<12 | x>>8&0x3F<<6 | x>>16&0x3F
				n++
				i += 3
			}
			if i > start {
				continue
			}
		}
		if 0xE1 <= c && c <= 0xEF && c != 0xED && i+2 < len(b) &&
			b[i+1]&0xC0 == 0x80 && b[i+2]&0xC0 == 0x80 {
			out[n] = uint32(c&0x0F)<<12 | uint32(b[i+1]&0x3F)<<6 | uint32(b[i+2]&0x3F)
			n++
			i += 3
			continue
		}

		// Four bytes, such as emoji, if the codepoint is in the range.
		if c&0xF8 == 0xF0 && i+4 <= len(b) {
			x := binary.LittleEndian.Uint32(b[i:])
			cp := x&0x07<<18 | x>>8&0x3F<<12 | x>>16&0x3F<<6 | x>>24&0x3F
			if x&0xC0C0C000 == 0x80808000 && cp-0x10000 < 0x100000 {
				out[n] = cp
				n++
				i += 4
				continue
			}
		}

		// A continuation byte or an invalid byte.
		if c < 0xC2 || c > 0xF4 {
			out[n] = 0xFFFD
			n++
			i++
			continue
		}

		// Only the second byte has a range that depends on the first.
		size, lo, hi := 4, byte(0x80), byte(0xBF)
		switch {
		case c < 0xE0:
			size = 2
		case c < 0xF0:
			size = 3
		}
		switch c {
		case 0xE0:
			lo = 0xA0
		case 0xED:
			hi = 0x9F
		case 0xF0:
			lo = 0x90
		case 0xF4:
			hi = 0x8F
		}

		cp := uint32(c & (0x7F >> size))
		valid := 1
		for ; valid < size; valid++ {
			if i+valid >= len(b) {
				// The rest can still come. After an ESC it can not.
				if atEnd {
					return i, n
				}
				break
			}
			cc := b[i+valid]
			if cc < lo || cc > hi {
				break
			}
			cp = cp<<6 | uint32(cc&0x3F)
			lo, hi = 0x80, 0xBF
		}
		if valid < size {
			cp = 0xFFFD
		}
		out[n] = cp
		n++
		i += valid
	}
	return i, n
}
