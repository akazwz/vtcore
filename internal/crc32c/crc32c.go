// Package crc32c computes CRC-32C (Castagnoli) as hash/crc32 does with
// crc32.Castagnoli, faster where the standard library is slow.
//
// On arm64 the standard library takes eight bytes at a time with the CRC32CX
// instruction, each waiting for the one before (three cycles on Apple
// silicon), while on amd64 it computes three parts side by side. On arm64,
// with the experiment simd on (GOEXPERIMENT=simd), Update folds the input with
// carryless multiplication (PMULL) in eight independent lanes, and only the
// last sixteen bytes go through the instruction; without it, Update cuts the
// input in three parts and gives each to the standard library, one call after
// the other, which the processor overlaps, and combines their checksums.
// Elsewhere Update is the standard library's.
package crc32c

import "hash/crc32"

var table = crc32.MakeTable(crc32.Castagnoli)

// Update returns the checksum of p continuing crc, as
// crc32.Update(crc, crc32.MakeTable(crc32.Castagnoli), p).
func Update(crc uint32, p []byte) uint32 {
	if haveFast && len(p) >= fastMin {
		return fast(crc, p)
	}
	return crc32.Update(crc, table, p)
}

// Table is the table of the standard library, for code that takes a few bytes
// at a time itself.
func Table() *crc32.Table { return table }

// xPow returns x^n modulo the polynomial, with bit e the coefficient of x^e
// (the polynomial not reflected).
func xPow(n int) uint32 {
	const poly = 0x1EDC6F41 // x^32 is implied
	r := uint32(1)
	for range n {
		top := r & (1 << 31)
		r <<= 1
		if top != 0 {
			r ^= poly
		}
	}
	return r
}
