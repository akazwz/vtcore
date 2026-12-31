package vec

import (
	"encoding/binary"
	"math/rand/v2"
	"testing"
	"unicode/utf8"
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

// The functions for wide characters do whole groups: what they did must be
// right, and with SIMD they must not stop before a whole group that they can do.
func TestWideFunctions(t *testing.T) {
	r := rand.New(rand.NewPCG(17, 18))
	enough := func(name string, n, all, group int) {
		t.Helper()
		if n > all || FastWide && n < all/group*group {
			t.Fatalf("%s did %d of %d", name, n, all)
		}
	}
	for range 50000 {
		cps := make([]uint32, r.IntN(60))
		for i := range cps {
			cps[i] = 0x4E00 + r.Uint32N(0x5200)
			if r.IntN(12) == 0 {
				cps[i] = r.Uint32N(0x120)
			}
		}
		prefix := func(ok func(uint32) bool) int {
			for i, cp := range cps {
				if !ok(cp) {
					return i
				}
			}
			return len(cps)
		}
		enough("CountAnyBit", CountAnyBit(cps, ^uint32(0x9F)), prefix(func(cp uint32) bool { return cp&^0x9F != 0 }), 8)

		// Codepoints only have 21 bits.
		for i := range cps {
			cps[i] &= 1<<21 - 1
		}
		or, second := r.Uint64()<<26, r.Uint64()
		cells := make([]uint64, 2*len(cps)+3)
		n := WidenPairs(cells, cps, 2, or, second)
		enough("WidenPairs", n, len(cps), 4)
		for i, v := range cells {
			want := uint64(0)
			if i < 2*n {
				want = second
				if i%2 == 0 {
					want = uint64(cps[i/2])<<2 | or
				}
			}
			if v != want {
				t.Fatalf("WidenPairs: cell %d is %#x, want %#x", i, v, want)
			}
		}
	}
}

func TestDecode3(t *testing.T) {
	r := rand.New(rand.NewPCG(19, 20))
	for range 100000 {
		var src []byte
		for range r.IntN(20) {
			src = utf8.AppendRune(src, rune(0x1000+r.IntN(0xC000)))
		}
		for range r.IntN(3) {
			if len(src) > 0 {
				src[r.IntN(len(src))] = byte(r.Uint32())
			}
		}
		// Sequences of three bytes that are valid for any second byte.
		var want []uint32
		for b := src; len(b) >= 3 && b[0]&0xF0 == 0xE0 && b[0] != 0xE0 && b[0] != 0xED && b[1]&0xC0 == 0x80 && b[2]&0xC0 == 0x80; b = b[3:] {
			c, _ := utf8.DecodeRune(b)
			want = append(want, uint32(c))
		}
		dst := make([]uint32, len(src))
		n := Decode3(dst, src)
		// A group of four loads sixteen bytes.
		if n > len(want) || FastWide && len(src) >= 16 && len(want) >= 4 && n == 0 {
			t.Fatalf("%x: %d of %d", src, n, len(want))
		}
		for i := range n {
			if dst[i] != want[i] {
				t.Fatalf("%x: [%d] = %#x, want %#x", src, i, dst[i], want[i])
			}
		}
	}
}
