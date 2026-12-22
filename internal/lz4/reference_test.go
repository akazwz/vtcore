package lz4

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

// The blocks that Compress makes are part of the snapshots, which other
// implementations may make byte for byte too, so they must not change when
// Compress gets faster. referenceCompress is the algorithm as it is described in the
// package documentation, written plainly: a byte at a time, one function for
// each part, and the output appended.
func referenceCompress(input []byte) []byte {
	var table HashTable
	for i := range table {
		table[i] = 0xFFFFFFFF
	}
	var out []byte
	length := func(n int) {
		for ; n >= 255; n -= 255 {
			out = append(out, 255)
		}
		out = append(out, byte(n))
	}
	sequence := func(literals []byte, offset, match int) {
		match -= minMatch
		out = append(out, byte(min(len(literals), 15)<<4|min(match, 15)))
		if len(literals) >= 15 {
			length(len(literals) - 15)
		}
		out = append(out, literals...)
		if offset >= 0 {
			out = append(out, byte(offset), byte(offset>>8))
			if match >= 15 {
				length(match - 15)
			}
		}
	}
	remember := func(pos int) {
		hash := hashSequence(readU32(input, pos))
		if uint16(pos) != 0xFFFF {
			table[hash] = table[hash]<<16 | uint32(uint16(pos))
		}
	}
	// candidate is the nearest position before ip with the low half, if it
	// is one.
	candidate := func(ip int, low uint16) (int, bool) {
		d := int(uint16(ip) - low)
		return ip - d, low != 0xFFFF && d != 0
	}

	anchor := 0
	for ip, attempts := 0, 0; len(input) >= 12 && ip <= len(input)-12; {
		slot := table[hashSequence(readU32(input, ip))]
		remember(ip)
		newer, hasNewer := candidate(ip, uint16(slot))
		older, hasOlder := candidate(ip, uint16(slot>>16))
		equal := func(a, b, n int) bool { return bytes.Equal(input[a:a+n], input[b:b+n]) }
		var match int
		switch {
		case hasNewer && equal(ip, newer, 4):
			match = newer
		case !hasNewer && hasOlder && equal(ip, older, 4):
			match = older
		case hasOlder && equal(ip, older, 5):
			match = older
		default:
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
		for ip > anchor && match > 0 && input[ip-1] == input[match-1] {
			ip, match = ip-1, match-1
		}
		end := ip + 4
		for end < len(input)-5 && input[end] == input[match+end-ip] {
			end++
		}
		sequence(input[anchor:ip], ip-match, end-ip)
		if end >= 2 && end+2 <= len(input) {
			remember(end - 2)
		}
		ip, anchor, attempts = end, end, 0
	}
	sequence(input[anchor:], -1, minMatch)
	return out
}

// pageLike returns n bytes made like the raw form of a page: runs of empty
// cells, cells repeated, cells that differ in a byte, copies of earlier parts
// near and far, and some random bytes.
func pageLike(r *rand.Rand, n int) []byte {
	b := make([]byte, 0, n+2048)
	cell := make([]byte, 8)
	for len(b) < n {
		switch r.IntN(7) {
		case 0:
			b = append(b, make([]byte, r.IntN(3000))...)
		case 1:
			literals := make([]byte, r.IntN(40))
			randomBytes(r, literals)
			b = append(b, literals...)
		case 2, 3:
			if len(b) == 0 {
				continue
			}
			from := len(b) - 1 - r.IntN(min(len(b), 70000))
			for range r.IntN(600) {
				b = append(b, b[from])
				from++
			}
			if r.IntN(2) == 0 {
				b = append(b, byte(r.Uint32()))
			}
		case 4:
			randomBytes(r, cell)
			for range r.IntN(100) {
				b = append(b, cell...)
			}
		case 5:
			randomBytes(r, cell)
			for range r.IntN(120) {
				cell[0] = byte(' ' + r.IntN(95))
				b = append(b, cell...)
			}
		case 6:
			b = append(b, bytes.Repeat([]byte{byte(r.Uint32())}, r.IntN(300))...)
		}
	}
	return b[:n]
}

// TestCompressIsTheReference compares the blocks with those of
// referenceCompress, and the outputs that are too small by a byte.
func TestCompressIsTheReference(t *testing.T) {
	r := random(3)
	var inputs [][]byte
	for n := range 64 {
		inputs = append(inputs, pageLike(r, n), bytes.Repeat([]byte{'a'}, n))
	}
	for range 300 {
		inputs = append(inputs, pageLike(r, r.IntN(5000)))
	}
	for range 20 {
		inputs = append(inputs, pageLike(r, 60000+r.IntN(150000)))
	}
	var table HashTable
	for _, input := range inputs {
		want := referenceCompress(input)
		output := make([]byte, len(want)+64)
		n, err := Compress(input, output, &table)
		noErr(t, err)
		if !bytes.Equal(output[:n], want) {
			i := 0
			for i < min(n, len(want)) && output[i] == want[i] {
				i++
			}
			t.Fatalf("a block of %d bytes differs from the reference at %d of %d", len(input), i, len(want))
		}
		if _, err := Compress(input, output[:len(want)-1], &table); err != ErrOutputTooSmall {
			t.Fatalf("a block of %d bytes in one byte less: %v", len(input), err)
		}
		checkCodec(t, input)
	}
}
