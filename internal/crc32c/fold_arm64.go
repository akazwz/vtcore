//go:build goexperiment.simd

package crc32c

import (
	"hash/crc32"
	"math/bits"
	"simd/archsimd"
)

// haveFast tells whether Update folds with carryless multiplication. PMULL is
// part of the cryptographic extension, which Apple silicon has; processors
// without it use the standard library.
var haveFast = archsimd.ARM64.PMULL()

// fastMin is the shortest input that is folded: eight lanes of sixteen bytes,
// and as much again to fold them into.
const fastMin = 256

// A bit of the input that is d bits before the end of a 128-bit lane is moved
// d bits on by multiplying its half of the lane by x^(64+d-1) or x^(d-1)
// modulo the polynomial: the product of two reflected 64-bit halves is one
// bit short of the reflected 128-bit lane. The constants are reflected
// into the 64 bits of a half.
func foldBy(d int) archsimd.Uint64x2 {
	k := [2]uint64{
		bits.Reverse64(uint64(xPow(64 + d - 1))),
		bits.Reverse64(uint64(xPow(d - 1))),
	}
	return archsimd.LoadUint64x2Array(&k)
}

var (
	fold1024 = foldBy(1024) // eight lanes on
	fold128  = foldBy(128)  // one lane on
)

// foldLane moves x on by the distance of k: its first half times the first
// constant, its second times the second.
func foldLane(x, k archsimd.Uint64x2) archsimd.Uint64x2 {
	return x.CarrylessMultiplyEven(k).Xor(x.CarrylessMultiplyOdd(k))
}

func lane(p []byte) archsimd.Uint64x2 { return archsimd.LoadUint8x16(p[:16]).ReshapeToUint64s() }

// fast is Update for at least fastMin bytes, by folding. The checksum of crc is the
// checksum, from zero, of the input with crc in its first four bytes. Each of
// eight lanes holds sixteen bytes; each step moves them on 128 bytes, onto
// the next, which keeps the checksum of what is left. At the end the lanes
// are moved onto one another, then onto the last whole sixteen bytes, and
// those sixteen and the rest go through the instruction. The lanes are
// separate variables: an array would be kept in memory.
func fast(crc uint32, p []byte) uint32 {
	first := [2]uint64{uint64(^crc)}
	x0 := lane(p[0:16]).Xor(archsimd.LoadUint64x2Array(&first))
	x1, x2, x3 := lane(p[16:32]), lane(p[32:48]), lane(p[48:64])
	x4, x5, x6, x7 := lane(p[64:80]), lane(p[80:96]), lane(p[96:112]), lane(p[112:128])
	p = p[128:]
	k := fold1024
	for len(p) >= 128 {
		q := p[:128:128]
		x0 = foldLane(x0, k).Xor(lane(q[0:16]))
		x1 = foldLane(x1, k).Xor(lane(q[16:32]))
		x2 = foldLane(x2, k).Xor(lane(q[32:48]))
		x3 = foldLane(x3, k).Xor(lane(q[48:64]))
		x4 = foldLane(x4, k).Xor(lane(q[64:80]))
		x5 = foldLane(x5, k).Xor(lane(q[80:96]))
		x6 = foldLane(x6, k).Xor(lane(q[96:112]))
		x7 = foldLane(x7, k).Xor(lane(q[112:128]))
		p = p[128:]
	}
	k = fold128
	x := foldLane(x0, k).Xor(x1)
	x = foldLane(x, k).Xor(x2)
	x = foldLane(x, k).Xor(x3)
	x = foldLane(x, k).Xor(x4)
	x = foldLane(x, k).Xor(x5)
	x = foldLane(x, k).Xor(x6)
	x = foldLane(x, k).Xor(x7)
	for len(p) >= 16 {
		x = foldLane(x, k).Xor(lane(p[:16]))
		p = p[16:]
	}
	// The checksum from zero of the sixteen bytes of x, then of the rest,
	// which Update inverts before and after.
	c := slice8(slice8(0, x.GetElem(0)), x.GetElem(1))
	return crc32.Update(^c, table, p)
}

// slices are the tables to take eight bytes at a time: slices[k][b] is the
// checksum, without the inversions, of byte b followed by k zero bytes.
var slices = func() (t [8][256]uint32) {
	t[0] = *table
	for k := 1; k < 8; k++ {
		for b := range 256 {
			prev := t[k-1][b]
			t[k][b] = prev>>8 ^ t[0][byte(prev)]
		}
	}
	return t
}()

// slice8 continues the checksum c, without the inversions, by the eight bytes
// of w in little-endian order.
func slice8(c uint32, w uint64) uint32 {
	w ^= uint64(c)
	t := &slices
	return t[7][byte(w)] ^ t[6][byte(w>>8)] ^ t[5][byte(w>>16)] ^ t[4][byte(w>>24)] ^
		t[3][byte(w>>32)] ^ t[2][byte(w>>40)] ^ t[1][byte(w>>48)] ^ t[0][byte(w>>56)]
}
