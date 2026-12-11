package crc32c

import (
	"hash/crc32"
	"math/rand/v2"
	"testing"
)

// TestUpdateIsTheStandardLibrarys compares Update with hash/crc32 over lengths
// around those where the folding starts and ends its steps, at every
// alignment of the input, and continuing other checksums.
func TestUpdateIsTheStandardLibrarys(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	buf := make([]byte, 3000)
	for i := range buf {
		buf[i] = byte(r.Uint32())
	}
	std := crc32.MakeTable(crc32.Castagnoli)
	for n := 0; n <= 2048+40; n++ {
		for _, crc := range []uint32{0, 0xFFFFFFFF, r.Uint32()} {
			off := r.IntN(32)
			p := buf[off : off+n]
			if got, want := Update(crc, p), crc32.Update(crc, std, p); got != want {
				t.Fatalf("n=%d off=%d crc=%#x: %#x, want %#x", n, off, crc, got, want)
			}
		}
	}
}

// TestFastIsTheStandardLibrarys checks the way of this build itself where
// there is one, on more than the shortest input it is given.
func TestFastIsTheStandardLibrarys(t *testing.T) {
	if !haveFast {
		t.Skip("no way of its own on this build")
	}
	r := rand.New(rand.NewPCG(3, 4))
	buf := make([]byte, 1<<16+300)
	for i := range buf {
		buf[i] = byte(r.Uint32())
	}
	std := crc32.MakeTable(crc32.Castagnoli)
	m := fastMin
	for _, n := range []int{m, m + 1, m + 15, m + 16, m + 127, m + 128, 2*m - 1, 2 * m, 1 << 12, 1<<16 + 7} {
		for range 20 {
			crc := r.Uint32()
			off := r.IntN(64)
			p := buf[off : off+n]
			if got, want := fast(crc, p), crc32.Update(crc, std, p); got != want {
				t.Fatalf("n=%d: %#x, want %#x", n, got, want)
			}
		}
	}
}

func TestUpdateDoesNotAllocate(t *testing.T) {
	p := make([]byte, 4096)
	if n := testing.AllocsPerRun(10, func() { _ = Update(1, p) }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func TestXPow(t *testing.T) {
	// x^32 is the polynomial without its top term.
	if got := xPow(32); got != 0x1EDC6F41 {
		t.Fatalf("x^32 = %#x", got)
	}
	if got := xPow(5); got != 1<<5 {
		t.Fatalf("x^5 = %#x", got)
	}
}
