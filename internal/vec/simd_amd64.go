//go:build goexperiment.simd

package vec

import (
	"math/bits"
	"simd/archsimd"
)

// Whether the CPU has AVX2, which GOAMD64=v1 does not promise.
var avx2 = archsimd.X86.AVX2()

func haveSIMD() bool { return avx2 }

// MinLen is the length from which the SIMD versions are used: a vector of 32
// bytes.
const MinLen = 32

// Each function that uses registers of 256 bits clears their upper bits
// before it returns (VZEROUPPER, archsimd.ClearAVXUpperBits). The compiler
// does not: with the upper bits dirty, each SSE instruction that writes a
// register depends on them, and Go uses SSE everywhere (X15 is zero, structs
// are copied with MOVUPS). Without it, one call makes the whole process slower,
// also in code that never calls these functions.
//
// Registers of 512 bits are not used: on Intel chips before Ice Lake their
// instructions lower the clock of the core for milliseconds afterwards, which
// makes writing slower than with registers of 256 bits.
//
// The xxxSIMD functions that use the registers are not inlined, so that each
// clear is in a function of its own that TestUpperBitsAreCleared finds in the
// binary. They are only called for input of at least MinLen, where a call
// costs little.

// widenSIMD is not used (FastWiden): widening with AVX2 made the writing
// benchmarks slower.
func widenSIMD(dst []uint64, src []byte, shift uint, or uint64) int { return 0 }

// low32SIMD does groups of eight words and returns how many.
//
//go:noinline
func low32SIMD(dst []byte, src []uint64) int {
	i := low32AVX2(dst, src)
	archsimd.ClearAVXUpperBits()
	return i
}

// swapMiddle puts the two middle quarters of eight words of 32 bits in order.
var swapMiddle = [8]uint32{0, 1, 4, 5, 2, 3, 6, 7}

func low32AVX2(dst []byte, src []uint64) int {
	idx := archsimd.LoadUint32x8(swapMiddle[:])
	i := 0
	for ; i+8 <= len(src); i += 8 {
		a := archsimd.LoadUint64x4(src[i : i+4]).ReshapeToUint32s()
		b := archsimd.LoadUint64x4(src[i+4 : i+8]).ReshapeToUint32s()
		// The low halves in each half: words 0 1 4 5 | 2 3 6 7 (VSHUFPS),
		// then in order (VPERMD).
		v := a.ConcatPermuteScalarsGrouped(0, 2, 4, 6, b).Permute(idx)
		v.ReshapeToUint8s().Store(dst[4*i : 4*i+32])
	}
	return i
}

// commonPrefixSIMD compares 32 bytes at a time.
//
//go:noinline
func commonPrefixSIMD(a, b []byte) int {
	i := commonPrefixAVX2(a, b)
	archsimd.ClearAVXUpperBits()
	return i
}

func commonPrefixAVX2(a, b []byte) int {
	b = b[:len(a)]
	i := 0
	for ; i+32 <= len(a); i += 32 {
		eq := archsimd.LoadUint8x32(a[i : i+32]).Equal(archsimd.LoadUint8x32(b[i : i+32])).ToBits()
		if eq != 0xFFFFFFFF {
			return i + bits.TrailingZeros32(^eq)
		}
	}
	return i
}

// Not written for amd64 (FastWide), where they could not be measured.

func decode3SIMD([]uint32, []byte) int                            { return 0 }
func widenPairsSIMD([]uint64, []uint32, uint, uint64, uint64) int { return 0 }
func countAnyBitSIMD([]uint32, uint32) int                        { return 0 }
