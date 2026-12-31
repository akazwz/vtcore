//go:build goexperiment.simd

package vec

// Which functions use SIMD on amd64 (with AVX2): those measured faster end to
// end (docs/port.md).
const (
	FastWiden        = false
	FastLow32        = true
	FastCommonPrefix = true
	FastWide         = false
)
