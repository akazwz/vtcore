// Ported from Ghostty src/terminal/compress/lz4.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package lz4 implements the raw LZ4 block format without allocations.
//
// A block is a series of sequences: a token, the literals, the offset of a
// match in the output, and extensions of their lengths. The last sequence has
// only literals. The size of the output is not part of a block, so the caller
// has to know it.
//
// The compressor hashes each four-byte input sequence and tests the two most
// recent positions with the same hash. Long runs without matches gradually
// skip positions.
//
// See https://github.com/lz4/lz4/blob/dev/doc/lz4_Block_format.md.
package lz4

import (
	"encoding/binary"
	"errors"
	"math"
	"math/bits"

	"github.com/akazwz/vtcore/internal/vec"
)

// MaxInputSize is the maximum input of the reference LZ4 block API.
const MaxInputSize = 0x7E000000

const (
	// minMatch is the shortest match. The token has the number of bytes beyond
	// it.
	minMatch = 4

	// lastLiterals is the number of bytes at the end of a conforming block
	// that must be literals.
	lastLiterals = 5

	// matchFindLimit is the number of bytes at the end in which no match may
	// begin.
	matchFindLimit = 12

	hashLog        = 12
	hashMultiplier = 2654435761

	noPosition = math.MaxUint16
)

// HashTable is scratch memory of [Compress]. Each entry has the low 16 bits of
// the two most recent input positions of its hash. All ones is an empty half.
type HashTable [1 << hashLog]uint32

// Errors of [Compress] and [Decompress].
var (
	ErrInputTooLarge = errors.New("lz4: input too large")

	// ErrOutputTooSmall means that the output does not fit.
	ErrOutputTooSmall = errors.New("lz4: output too small")

	// ErrTruncatedInput means that the block ends in the middle of a sequence.
	ErrTruncatedInput = errors.New("lz4: truncated input")

	// ErrInvalidOffset means that the offset of a match is zero or before the
	// output.
	ErrInvalidOffset = errors.New("lz4: invalid offset")

	// ErrOutputSizeMismatch means that the block does not fill the output.
	ErrOutputSizeMismatch = errors.New("lz4: output size mismatch")
)

// CompressBound returns the maximum size of a block for n bytes of input.
func CompressBound(n int) (int, error) {
	if n > MaxInputSize {
		return 0, ErrInputTooLarge
	}
	return n + n/255 + 16, nil
}

// Compress writes a block to output and returns its length. The buffers must
// not overlap. The table is reset before use.
func Compress(input, output []byte, table *HashTable) (int, error) {
	if len(input) > MaxInputSize {
		return 0, ErrInputTooLarge
	}
	// Each entry is all ones. Doubling copies is a memmove, much faster than
	// storing each entry.
	table[0] = math.MaxUint32
	for n := 1; n < len(table); n *= 2 {
		copy(table[n:], table[:n])
	}

	// anchor is the first literal that is not emitted yet. The output is
	// written here, not through an encoder: a page is mostly long runs of
	// equal cells, so the block is a series of short sequences without
	// literals, and the work of each is what the time is spent on.
	op, anchor := 0, 0

	// The restrictions on the end of the block are not required by our
	// decoder, but by fast decoders that copy in larger units.
	if len(input) >= matchFindLimit {
		searchEnd := len(input) - matchFindLimit
		matchEndLimit := len(input) - lastLiterals
		attempts := 0

		for ip := 0; ip <= searchEnd; {
			sequence := readU32(input, ip)
			hash := hashSequence(sequence)
			candidates := table[hash]
			table.remember(hash, ip)

			// Hash collisions are expected, so the bytes are compared. If the
			// nearest candidate collided, the older one must match one more
			// byte, so that short matches from the stale half are not emitted.
			older, hasOlder := candidatePosition(ip, uint16(candidates>>16))
			match, ok := candidatePosition(ip, uint16(candidates))
			if !ok {
				match, ok = older, hasOlder
			}
			if ok && readU32(input, match) != sequence {
				match = older
				ok = hasOlder && readU32(input, older) == sequence &&
					input[older+minMatch] == input[ip+minMatch]
			}
			if !ok {
				// The first KiB of a run inspects every byte.
				if attempts == 0 {
					ip++
					if ip-anchor == 1024 {
						attempts = 1
					}
				} else {
					attempts++
					ip += 1 + attempts/64
				}
				continue
			}

			// Pull the match backwards into the literals, which is helpful
			// around aligned cells. Mostly there are no literals, or the
			// byte before differs.
			if ip > anchor && match > 0 && input[ip-1] == input[match-1] {
				n := matchBegin(input, ip, match, anchor)
				ip -= n
				match -= n
			}

			// Most matches end within their first word after minMatch, which
			// is compared here; only longer ones call matchEnd. Calls on the
			// path of every sequence cost more than the work: Go keeps the
			// variables of the loop on the stack across them. ip is at most
			// searchEnd, so the word is in the input; the match may not go
			// past matchEndLimit, which the word may.
			end := ip + minMatch
			if diff := readU64(input, end) ^ readU64(input, match+minMatch); diff != 0 {
				end = min(end+bits.TrailingZeros64(diff)/8, matchEndLimit)
			} else if end+8 < matchEndLimit {
				end = matchEnd(input, end+8, match+minMatch+8, matchEndLimit)
			} else {
				end = matchEndLimit
			}

			// Most sequences have no literals, which fit in the token, and a
			// match of a few bytes or of runs of cells, whose length takes a
			// byte or a few after the offset.
			literals, length, offset := ip-anchor, end-ip-minMatch, uint16(ip-match)
			if literals < 15 && len(output)-op >= 1+literals+2+lengthBytes(length) {
				output[op] = byte(literals<<4 | min(length, 15))
				op++
				if literals > 0 {
					op += copy(output[op:], input[anchor:ip])
				}
				binary.LittleEndian.PutUint16(output[op:], offset)
				op += 2
				if length >= 15 {
					n := length - 15
					for ; n >= 255; n -= 255 {
						output[op] = 255
						op++
					}
					output[op] = byte(n)
					op++
				}
			} else {
				e := encoder{output: output, op: op}
				if !e.sequence(input[anchor:ip], offset, end-ip) {
					return 0, ErrOutputTooSmall
				}
				op = e.op
			}

			// Matched bytes are not hashed. Seed one position near the end so
			// that an adjacent repeated record can refer into this match.
			// end is at least ip+4, so end-2 is a position, and it is at most
			// matchEndLimit, so its four bytes are in the input.
			table.remember(hashSequence(readU32(input, end-2)), end-2)

			ip = end
			anchor = ip
			attempts = 0
		}
	}

	e := encoder{output: output, op: op}
	if !e.lastLiterals(input[anchor:]) {
		return 0, ErrOutputTooSmall
	}
	return e.op, nil
}

// Decompress decodes a block, which must fill output exactly. The buffers must
// not overlap.
func Decompress(input, output []byte) error {
	// Almost every sequence is short. The fast paths copy a fixed number of
	// bytes, of which some may not be meaningful. They are overwritten by
	// later copies, because decoding is in order.
	ip, op := 0, 0
	for {
		// A block ends after the literals of the last sequence. This also
		// accepts the empty block.
		if ip == len(input) {
			break
		}

		token := input[ip]
		ip++

		literals := int(token >> 4)
		if literals != 15 && min(len(input)-ip, len(output)-op) >= 16 {
			copy(output[op:op+16], input[ip:ip+16])
		} else {
			var ok bool
			if literals, ok = decodeLength(input, &ip, literals); !ok {
				return ErrTruncatedInput
			}
			if literals > len(input)-ip {
				return ErrTruncatedInput
			}
			if literals > len(output)-op {
				return ErrOutputTooSmall
			}
			copy(output[op:], input[ip:ip+literals])
		}
		ip += literals
		op += literals

		if ip == len(input) {
			break
		}

		if len(input)-ip < 2 {
			return ErrTruncatedInput
		}
		offset := int(binary.LittleEndian.Uint16(input[ip:]))
		ip += 2
		if offset == 0 || offset > op {
			return ErrInvalidOffset
		}

		// Matches without extension have at most 18 bytes. The copies are safe
		// if the offset is at least a word, because each load is a word behind
		// the store.
		match := int(token & 0x0F)
		if match != 15 && offset >= 8 && len(output)-op >= 18 {
			dst, src := output[op:op+18], output[op-offset:op-offset+18]
			binary.LittleEndian.PutUint64(dst, binary.LittleEndian.Uint64(src))
			binary.LittleEndian.PutUint64(dst[8:], binary.LittleEndian.Uint64(src[8:]))
			binary.LittleEndian.PutUint16(dst[16:], binary.LittleEndian.Uint16(src[16:]))
			op += match + minMatch
			continue
		}

		match, ok := decodeLength(input, &ip, match)
		if !ok {
			return ErrTruncatedInput
		}
		match += minMatch
		if match > len(output)-op {
			return ErrOutputTooSmall
		}
		copyMatch(output, op, offset, match)
		op += match
	}

	if op != len(output) {
		return ErrOutputSizeMismatch
	}
	return nil
}

type encoder struct {
	output []byte
	op     int
}

// sequence emits a sequence that is not the last one. It returns false and
// writes nothing if it does not fit.
func (e *encoder) sequence(literals []byte, offset uint16, match int) bool {
	if match < minMatch || offset == 0 {
		panic("lz4: assertion failed")
	}
	match -= minMatch

	required := 1 + lengthBytes(len(literals)) + len(literals) + 2 + lengthBytes(match)
	if required > len(e.output)-e.op {
		return false
	}
	e.byte(uint8(min(len(literals), 15))<<4 | uint8(min(match, 15)))
	e.literals(literals)
	binary.LittleEndian.PutUint16(e.output[e.op:], offset)
	e.op += 2
	if match >= 15 {
		e.length(match - 15)
	}
	return true
}

// lastLiterals emits the last sequence. It returns false and writes nothing if
// it does not fit.
func (e *encoder) lastLiterals(literals []byte) bool {
	if 1+lengthBytes(len(literals))+len(literals) > len(e.output)-e.op {
		return false
	}
	e.byte(uint8(min(len(literals), 15)) << 4)
	e.literals(literals)
	return true
}

func (e *encoder) byte(b byte) {
	e.output[e.op] = b
	e.op++
}

func (e *encoder) literals(b []byte) {
	if len(b) >= 15 {
		e.length(len(b) - 15)
	}
	e.op += copy(e.output[e.op:], b)
}

// length writes the part of a length that does not fit in the token. 255 means
// that another byte follows.
func (e *encoder) length(n int) {
	for ; n >= 255; n -= 255 {
		e.byte(255)
	}
	e.byte(uint8(n))
}

// lengthBytes returns the number of bytes that length writes.
func lengthBytes(n int) int {
	if n < 15 {
		return 0
	}
	return (n-15)/255 + 1
}

// decodeLength decodes a length from its part in the token and the bytes after
// it. ok is false if the input is truncated. The sum can not overflow, because
// each byte of input adds at most 255.
func decodeLength(input []byte, ip *int, n int) (_ int, ok bool) {
	if n != 15 {
		return n, true
	}
	for *ip < len(input) {
		v := input[*ip]
		*ip++
		n += int(v)
		if v != 255 {
			return n, true
		}
	}
	return 0, false
}

func readU32(b []byte, i int) uint32 { return binary.LittleEndian.Uint32(b[i:]) }

func readU64(b []byte, i int) uint64 { return binary.LittleEndian.Uint64(b[i:]) }

func hashSequence(v uint32) uint32 { return v * hashMultiplier >> (32 - hashLog) }

// remember adds a position to a slot. A position that looks like the mark of
// an empty half is not stored.
func (t *HashTable) remember(hash uint32, pos int) {
	if low := uint16(pos); low != noPosition {
		t[hash] = t[hash]<<16 | uint32(low)
	}
}

// candidatePosition returns the nearest position before ip with the given low
// half.
func candidatePosition(ip int, low uint16) (_ int, ok bool) {
	distance := uint16(ip) - low
	if low == noPosition || distance == 0 {
		return 0, false
	}
	return ip - int(distance), true
}

// matchBegin returns the number of bytes by which a match extends backwards,
// at most to the anchor or the beginning of the candidate.
func matchBegin(input []byte, pos, candidate, anchor int) int {
	n, limit := 0, min(pos-anchor, candidate)
	for limit-n >= 8 {
		diff := binary.LittleEndian.Uint64(input[pos-n-8:]) ^
			binary.LittleEndian.Uint64(input[candidate-n-8:])
		if diff != 0 {
			return n + bits.LeadingZeros64(diff)/8
		}
		n += 8
	}
	for n < limit && input[pos-n-1] == input[candidate-n-1] {
		n++
	}
	return n
}

// matchEnd returns the first position where two runs differ, or limit.
// Matches in pages are mostly long, so 32 bytes are compared at a time first:
// with SIMD where that is faster (vec.CommonPrefix), up to the last 31 bytes.
func matchEnd(input []byte, pos, candidate, limit int) int {
	if vec.FastCommonPrefix && limit-pos >= vec.MinLen {
		n := vec.CommonPrefix(input[pos:limit], input[candidate:])
		if n < (limit-pos)&^31 {
			return pos + n
		}
		pos += n
		candidate += n
	}
	for limit-pos >= 32 {
		a, b := input[pos:pos+32], input[candidate:candidate+32]
		d0 := binary.LittleEndian.Uint64(a[0:]) ^ binary.LittleEndian.Uint64(b[0:])
		d1 := binary.LittleEndian.Uint64(a[8:]) ^ binary.LittleEndian.Uint64(b[8:])
		d2 := binary.LittleEndian.Uint64(a[16:]) ^ binary.LittleEndian.Uint64(b[16:])
		d3 := binary.LittleEndian.Uint64(a[24:]) ^ binary.LittleEndian.Uint64(b[24:])
		if d0|d1|d2|d3 != 0 {
			switch {
			case d0 != 0:
				return pos + bits.TrailingZeros64(d0)/8
			case d1 != 0:
				return pos + 8 + bits.TrailingZeros64(d1)/8
			case d2 != 0:
				return pos + 16 + bits.TrailingZeros64(d2)/8
			}
			return pos + 24 + bits.TrailingZeros64(d3)/8
		}
		pos += 32
		candidate += 32
	}
	for limit-pos >= 8 {
		diff := binary.LittleEndian.Uint64(input[pos:]) ^
			binary.LittleEndian.Uint64(input[candidate:])
		if diff != 0 {
			return pos + bits.TrailingZeros64(diff)/8
		}
		pos += 8
		candidate += 8
	}
	for pos < limit && input[pos] == input[candidate] {
		pos++
		candidate++
	}
	return pos
}

// copyMatch copies a match from offset bytes behind op. It must fit. Wide
// copies may write past its end, but not past the output.
func copyMatch(output []byte, op, offset, n int) {
	end := op + n
	if offset >= n && n >= 64 {
		copy(output[op:end], output[op-offset:])
		return
	}

	switch {
	case offset == 1 || offset == 2 || offset == 4 || offset == 8:
		// A period that divides a word is a repeated word, so that the stores
		// do not wait for loads of preceding stores.
		var pattern uint64
		switch offset {
		case 1:
			pattern = uint64(output[op-1]) * 0x0101010101010101
		case 2:
			pattern = uint64(binary.LittleEndian.Uint16(output[op-2:])) * 0x0001000100010001
		case 4:
			pattern = uint64(binary.LittleEndian.Uint32(output[op-4:])) * 0x0000000100000001
		case 8:
			pattern = binary.LittleEndian.Uint64(output[op-8:])
		}
		// Sixteen bytes a step, of a window whose bounds are checked once.
		for limit := min(end, len(output)-15); op < limit; op += 16 {
			d := output[op : op+16 : op+16]
			binary.LittleEndian.PutUint64(d, pattern)
			binary.LittleEndian.PutUint64(d[8:], pattern)
		}
		for limit := min(end, len(output)-7); op < limit; op += 8 {
			binary.LittleEndian.PutUint64(output[op:], pattern)
		}
	case offset >= 16:
		// Each load is at least sixteen bytes behind the store: one copy of
		// sixteen bytes a step, which is a load and a store of a vector.
		for limit := min(end, len(output)-15); op < limit; op += 16 {
			copy(output[op:op+16], output[op-offset:op-offset+16])
		}
		for limit := min(end, len(output)-7); op < limit; op += 8 {
			binary.LittleEndian.PutUint64(output[op:],
				binary.LittleEndian.Uint64(output[op-offset:]))
		}
	case offset >= 8:
		// Each load is at least a word behind the store.
		for limit := min(end, len(output)-7); op < limit; op += 8 {
			binary.LittleEndian.PutUint64(output[op:],
				binary.LittleEndian.Uint64(output[op-offset:]))
		}
	}
	for ; op < end; op++ {
		output[op] = output[op-offset]
	}
}
