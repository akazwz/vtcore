package lz4

import (
	"bytes"
	"testing"
)

// Compress must not write past an output that is too small.
func TestCompressOutputSizes(t *testing.T) {
	r := random(1)
	var inputs [][]byte
	for _, n := range []int{0, 1, 14, 15, 16, 269, 270, 271, 525} {
		literals := make([]byte, n)
		randomBytes(r, literals)
		inputs = append(inputs, literals)
		for _, match := range []int{8, 18, 19, 20, 273, 274, 275, 600} {
			inputs = append(inputs, append(bytes.Clone(literals), bytes.Repeat([]byte{'a'}, match)...))
		}
	}
	for _, input := range inputs {
		bound, _ := CompressBound(len(input))
		output := make([]byte, bound)
		var table HashTable
		n, err := Compress(input, output, &table)
		noErr(t, err)
		for size := range n {
			_, err := Compress(input, output[:size:size], &table)
			isErr(t, err, ErrOutputTooSmall)
		}
		again, err := Compress(input, output[:n:n], &table)
		noErr(t, err)
		if again != n {
			t.Fatal(again, n)
		}
	}
}

// A hash collision with a stale position must not become a match.
func TestCompressRefersOnlyBackwards(t *testing.T) {
	// Positions that are exactly 64 KiB apart have the same low half.
	input := make([]byte, 3<<16)
	r := random(2)
	for i := 0; i < len(input); i += 8 {
		randomBytes(r, input[i:i+2])
	}
	copy(input[1<<16:], input[:100])
	copy(input[2<<16:], input[:100])
	checkCodec(t, input)
}

func TestCompressedSizes(t *testing.T) {
	// The nearest position is used at once: one literal, a match, and the last
	// literals.
	var table HashTable
	output := make([]byte, 200)
	n, err := Compress(make([]byte, 100), output, &table)
	noErr(t, err)
	if n != (1+1+2+1)+(1+5) {
		t.Fatal(n)
	}
}
