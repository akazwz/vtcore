package vec

import (
	"encoding/binary"
	"math/rand/v2"
	"testing"
)

// The tests compare each function, with SIMD or without, and the version
// without SIMD with loops over the elements, for lengths and positions around
// the sizes of the vectors.

// randomBytes returns n random bytes at an offset of up to 31 in a larger
// slice.
func randomBytes(r *rand.Rand, n int) []byte {
	b := make([]byte, n+32)[r.IntN(32):][:n]
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return b
}

func TestWiden(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	for range 50000 {
		src := randomBytes(r, r.IntN(150))
		shift, or := uint(r.IntN(9)), r.Uint64()&^0xFFFF
		dst := make([]uint64, len(src)+3)
		for i := range dst {
			dst[i] = 0xDEAD
		}
		for _, f := range []struct {
			name string
			f    func([]uint64, []byte, uint, uint64)
		}{{"Widen", Widen}, {"widenScalar", widenScalar}} {
			for i := range dst {
				dst[i] = 0xDEAD
			}
			f.f(dst, src, shift, or)
			for i, c := range src {
				if want := uint64(c)<<shift | or; dst[i] != want {
					t.Fatalf("%s(%q)[%d] = %#x, want %#x", f.name, src, i, dst[i], want)
				}
			}
			for i := len(src); i < len(dst); i++ {
				if dst[i] != 0xDEAD {
					t.Fatalf("%s(%q) wrote %d", f.name, src, i)
				}
			}
		}
	}
}

func TestLow32(t *testing.T) {
	r := rand.New(rand.NewPCG(13, 14))
	for range 20000 {
		src := make([]uint64, r.IntN(150))
		for i := range src {
			src[i] = r.Uint64()
		}
		want := make([]byte, 4*len(src))
		for i, w := range src {
			binary.LittleEndian.PutUint32(want[4*i:], uint32(w))
		}
		for _, f := range []struct {
			name string
			f    func([]byte, []uint64)
		}{{"Low32", Low32}, {"low32Scalar", low32Scalar}} {
			got := make([]byte, len(want)+3)
			f.f(got, src)
			if string(got[:len(want)]) != string(want) || string(got[len(want):]) != "\x00\x00\x00" {
				t.Fatalf("%s(%x) = %x, want %x", f.name, src, got, want)
			}
		}
	}
}

func TestCommonPrefix(t *testing.T) {
	r := rand.New(rand.NewPCG(15, 16))
	for range 50000 {
		a := randomBytes(r, r.IntN(150))
		b := make([]byte, len(a), len(a)+r.IntN(8))
		copy(b, a)
		b = b[:cap(b)]
		if len(a) > 0 && r.IntN(4) != 0 {
			b[r.IntN(len(a))] ^= byte(1 + r.IntN(255))
		}
		want := 0
		for want < len(a)&^31 && a[want] == b[want] {
			want++
		}
		for _, f := range []struct {
			name string
			f    func([]byte, []byte) int
		}{{"CommonPrefix", CommonPrefix}, {"commonPrefixScalar", commonPrefixScalar}} {
			if got := f.f(a, b); got != want {
				t.Fatalf("%s(%x, %x) = %d, want %d", f.name, a, b, got, want)
			}
		}
	}
}
