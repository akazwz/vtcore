//go:build goexperiment.simd && (amd64 || arm64)

package vec

// Each function uses SIMD on an architecture only where that was measured
// faster than SWAR there, in the benchmarks of the module (FastXxx, in
// fast_<arch>.go; docs/port.md has the numbers). Callers in the hot paths
// check FastXxx and the length themselves and keep their own loops otherwise:
// short input is common (a write of fifteen bytes, a row of a few cells), and
// a call more costs.

// Widen sets dst[i] to src[i]<<shift | or for each byte of src. dst must be at
// least as long, and shift at most 8.
func Widen(dst []uint64, src []byte, shift uint, or uint64) {
	i := 0
	if FastWiden && haveSIMD() && len(src) >= MinLen {
		i = widenSIMD(dst[:len(src)], src, shift, or)
	}
	widenScalar(dst[i:], src[i:], shift, or)
}

// Low32 writes the low 32 bits of each word of src to dst, little-endian. dst
// must have four bytes for each word.
func Low32(dst []byte, src []uint64) {
	i := 0
	if FastLow32 && haveSIMD() && len(src) >= MinLen {
		i = low32SIMD(dst[:4*len(src)], src)
	}
	low32Scalar(dst[4*i:], src[i:])
}

// CommonPrefix returns the number of equal bytes at the start of a and b, of
// which only whole blocks of 32 bytes of a are compared: if it is less than
// len(a) rounded down to 32, the bytes there differ. b must be at least as
// long as a.
func CommonPrefix(a, b []byte) int {
	if FastCommonPrefix && haveSIMD() {
		return commonPrefixSIMD(a, b)
	}
	return commonPrefixScalar(a, b)
}
