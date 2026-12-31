//go:build !goexperiment.simd || !(amd64 || arm64)

package vec

// No function uses SIMD: without the experiment, and on WebAssembly, where
// the versions with SIMD were slower (docs/port.md).
const (
	FastWiden        = false
	FastLow32        = false
	FastCommonPrefix = false
	FastWide         = false
)

// MinLen is the length from which the SIMD versions are used: none are.
const MinLen = 1 << 62

func Widen(dst []uint64, src []byte, shift uint, or uint64) { widenScalar(dst, src, shift, or) }
func Low32(dst []byte, src []uint64)                        { low32Scalar(dst, src) }
func CommonPrefix(a, b []byte) int                          { return commonPrefixScalar(a, b) }

func decode3SIMD([]uint32, []byte) int                            { return 0 }
func widenPairsSIMD([]uint64, []uint32, uint, uint64, uint64) int { return 0 }
func countAnyBitSIMD([]uint32, uint32) int                        { return 0 }
