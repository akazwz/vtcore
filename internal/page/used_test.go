package page

import (
	"math/rand/v2"
	"testing"
)

// Used and LastNonZero find the cells before the empty ones at the end, and
// Used their OR, as loops over the cells do.
func TestUsedIsTheCellsBeforeTheEmptyEnd(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 10))
	for range 20000 {
		// From every cell set to one in thirty, so that groups of eight and
		// sixteen are found empty and not.
		cells, sparse := make([]Cell, rng.IntN(70)), 1+rng.IntN(30)
		for i := range cells {
			if rng.IntN(sparse) == 0 {
				cells[i] = Cell(rng.Uint64() >> rng.IntN(64))
			}
		}
		want, wantOr := 0, Cell(0)
		for i, c := range cells {
			wantOr |= c
			if c != 0 {
				want = i + 1
			}
		}
		if n, or := Used(cells); n != want || or != wantOr {
			t.Fatalf("Used(%x) = %d, %x, want %d, %x", cells, n, or, want, wantOr)
		}
		if n := LastNonZero(cells); n != want {
			t.Fatalf("LastNonZero(%x) = %d, want %d", cells, n, want)
		}
	}
}

// Words are copied as their memory on a little-endian machine, which gives
// the bytes of converting them one by one, and reads them back.
func TestWordsAreCopiedAsConverted(t *testing.T) {
	if !nativeLittleEndian {
		t.Skip("big endian: words are always converted")
	}
	rng := rand.New(rand.NewPCG(13, 14))
	for range 300 {
		w16 := make([]uint16, rng.IntN(20))
		w32 := make([]uint32, rng.IntN(20))
		w64 := make([]Cell, rng.IntN(20))
		for i := range w16 {
			w16[i] = uint16(rng.Uint32())
		}
		for i := range w32 {
			w32[i] = rng.Uint32()
		}
		for i := range w64 {
			w64[i] = Cell(rng.Uint64())
		}
		n := 2*len(w16) + 4*len(w32) + 8*len(w64)
		raw := func() []byte {
			b := make([]byte, n+3)
			rest := putUint64s(putUint32s(putUint16s(b, w16), w32), w64)
			if len(rest) != 3 {
				t.Fatalf("%d bytes left, want 3", len(rest))
			}
			return b
		}
		fast := raw()
		nativeLittleEndian = false
		slow := raw()
		nativeLittleEndian = true
		if string(fast) != string(slow) {
			t.Fatalf("copied %x, converted %x", fast, slow)
		}
		g16, g32, g64 := make([]uint16, len(w16)), make([]uint32, len(w32)), make([]Cell, len(w64))
		if rest := getUint64s(getUint32s(getUint16s(fast, g16), g32), g64); len(rest) != 3 {
			t.Fatalf("%d bytes left after reading, want 3", len(rest))
		}
		for i := range w16 {
			if g16[i] != w16[i] {
				t.Fatal("uint16 read back differs")
			}
		}
		for i := range w32 {
			if g32[i] != w32[i] {
				t.Fatal("uint32 read back differs")
			}
		}
		for i := range w64 {
			if g64[i] != w64[i] {
				t.Fatal("uint64 read back differs")
			}
		}
	}
}
