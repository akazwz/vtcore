package stream

import (
	"math/rand/v2"
	"testing"
)

// printable counts the bytes before the first one below 0x20, as a loop over
// the bytes does, for every length and position of the control byte.
func TestPrintableIsTheBytesBeforeAControl(t *testing.T) {
	naive := func(b []byte) int {
		for i, c := range b {
			if c < 0x20 {
				return i
			}
		}
		return len(b)
	}
	rng := rand.New(rand.NewPCG(3, 4))
	// Bytes next to 0x20 and both ends of ASCII, which borrows could confuse.
	alphabet := []byte{0x00, 0x01, 0x1F, 0x20, 0x21, 0x7E, 0x7F, 'a'}
	buf := make([]byte, 200)
	for range 50000 {
		b := buf[rng.IntN(8):][:rng.IntN(150)]
		for i := range b {
			b[i] = 0x20 + byte(rng.IntN(0x60))
			if rng.IntN(40) == 0 {
				b[i] = alphabet[rng.IntN(len(alphabet))]
			}
		}
		if got, want := Printable(b), naive(b); got != want {
			t.Fatalf("Printable(%q) = %d, want %d", b, got, want)
		}
	}
}
