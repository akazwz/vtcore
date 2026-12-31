//go:build goexperiment.simd

package vec

// Which functions use SIMD on arm64: those measured faster end to end on Apple
// silicon (docs/port.md).
const (
	FastWiden        = true
	FastLow32        = true
	FastCommonPrefix = false
	FastWide         = true
)
