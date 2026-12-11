//go:build !goexperiment.simd

package crc32c

import (
	"hash/crc32"
	"math/bits"
)

// haveFast tells whether Update has a way of its own.
const haveFast = true

// partLen is the length of each of the three parts. Each call of the standard
// library is one chain of instructions; the processor runs the next call's
// while the last instructions of the one before wait for each other, if the
// parts are short. On Apple silicon 168 bytes was the fastest of 64, 168, 512
// and 1344 (1.5 times the standard library on 1 MiB).
const partLen = 168

// fastMin is the shortest input that is cut into parts.
const fastMin = 3 * partLen

// shiftTable[b][i] is the checksum, without the inversions, of partLen zero
// bytes from the state i<<(8b): what a state becomes after partLen more zero
// bytes is the XOR of the entries of its four bytes, since appending zeros is
// linear.
var shiftTable = func() (t [4][256]uint32) {
	var single [32]uint32
	zeros := make([]byte, partLen)
	for j := range single {
		single[j] = ^crc32.Update(^(uint32(1) << j), table, zeros)
	}
	for b := range 4 {
		for i := 1; i < 256; i++ {
			t[b][i] = t[b][i&(i-1)] ^ single[8*b+bits.TrailingZeros(uint(i))]
		}
	}
	return t
}()

// shift returns the state c after partLen zero bytes.
func shift(c uint32) uint32 {
	t := &shiftTable
	return t[3][c>>24] ^ t[2][byte(c>>16)] ^ t[1][byte(c>>8)] ^ t[0][byte(c)]
}

// fast is Update for at least fastMin bytes. With states without the
// inversions, the state after parts A, B and C is that after A, moved over B
// with zeros and xored with the state of B from zero, and the same again over
// C: s(ABC) = shift(shift(s(A)) ^ s0(B)) ^ s0(C).
func fast(crc uint32, p []byte) uint32 {
	c := ^crc
	for len(p) >= 3*partLen {
		q := p[: 3*partLen : 3*partLen]
		a := ^crc32.Update(^c, table, q[:partLen])
		b := ^crc32.Update(^uint32(0), table, q[partLen:2*partLen])
		cc := ^crc32.Update(^uint32(0), table, q[2*partLen:])
		c = shift(shift(a)^b) ^ cc
		p = p[3*partLen:]
	}
	return crc32.Update(^c, table, p)
}
