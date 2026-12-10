package terminal

import (
	"math/rand/v2"
	"testing"
)

// bytesFrom counts the first bytes that are at least min, as a loop over the
// bytes does, for each min it is used with and others up to 0x80.
func TestBytesFromIsTheBytesAtLeastMin(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	buf := make([]byte, 200)
	for round := range 50000 {
		min := byte(0x10)
		if round%2 == 1 {
			min = byte(rng.IntN(0x81))
		}
		b := buf[rng.IntN(8):][:rng.IntN(150)]
		for i := range b {
			b[i] = byte(rng.IntN(256))
			if b[i] < min && rng.IntN(8) > 0 {
				b[i] += min
			}
		}
		want := len(b)
		for i, c := range b {
			if c < min {
				want = i
				break
			}
		}
		if got := bytesFrom(b, min); got != want {
			t.Fatalf("bytesFrom(%x, %#x) = %d, want %d", b, min, got, want)
		}
	}
}
