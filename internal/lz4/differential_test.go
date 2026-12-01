// Ported from Ghostty src/terminal/compress/lz4_differential.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package lz4

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"os"
	"testing"
)

// Constants independent of the codec, so that it can not weaken the checks.
const (
	diffLastLiterals   = 5
	diffMatchFindLimit = 12
)

// Sizes around the boundaries of the encoding.
var boundarySizes = []int{
	0, 1, 2, 3, 4, 5, 6, 7,
	8, 9, 11, 12, 13, 14, 15, 16,
	17, 18, 19, 20, 31, 32, 33, 63,
	64, 65, 254, 255, 256, 269, 270, 271,
	272, 1023, 1024, 4095, 4096, 4097,
}

var words = []string{
	"the", "terminal", "page", "compress",
	"row", "cell", "style", "zig",
	"lz4", "block", "offset", "match",
	"a", "of", "and", "literal",
	"0x00", "0xFF", "    ", "\r\n",
	"-----", "=", "pub fn", "const",
}

// The generators of input. mixed must be the last.
var generators = []func(r *rand.Rand, b []byte){
	randomBytes, fillRuns, fillPeriodicRandom, fillCells, fillWords, fillSparse, nil,
}

func init() { generators[len(generators)-1] = fillMixed }

func between(r *rand.Rand, lo, hi int) int { return lo + r.IntN(hi-lo+1) }

func fillRuns(r *rand.Rand, b []byte) {
	for len(b) > 0 {
		n := min(between(r, 1, 300), len(b))
		v := byte(r.Uint32())
		for i := range n {
			b[i] = v
		}
		b = b[n:]
	}
}

func fillPeriodicRandom(r *rand.Rand, b []byte) { fillPeriodic(r, b, between(r, 1, 40)) }

func fillPeriodic(r *rand.Rand, b []byte, period int) {
	head := min(period, len(b))
	randomBytes(r, b[:head])
	for i := head; i < len(b); i++ {
		b[i] = b[i-period]
	}
}

// fillCells fills with records like cells, some of them repeated.
func fillCells(r *rand.Rand, b []byte) {
	i := 0
	for ; i+8 <= len(b); i += 8 {
		cell := b[i : i+8]
		if i >= 8 && r.IntN(2) == 0 {
			copy(cell, b[i-8*between(r, 1, min(i/8, 256)):])
		} else {
			clear(cell)
			cell[0] = ' ' + byte(r.IntN(95))
			cell[1] = byte(r.IntN(4))
		}
	}
	randomBytes(r, b[i:])
}

func fillWords(r *rand.Rand, b []byte) {
	for len(b) > 0 {
		b = b[copy(b, words[r.IntN(len(words))]):]
		if len(b) > 0 {
			b[0] = " \n"[r.IntN(2)]
			b = b[1:]
		}
	}
}

func fillSparse(r *rand.Rand, b []byte) {
	clear(b)
	if len(b) == 0 {
		return
	}
	for range len(b)/32 + 1 {
		b[r.IntN(len(b))] = byte(r.Uint32())
	}
}

func fillMixed(r *rand.Rand, b []byte) {
	for len(b) > 0 {
		n := min(between(r, 1, 2048), len(b))
		generators[r.IntN(len(generators)-1)](r, b[:n])
		b = b[n:]
	}
}

// checkCodec compresses an input and checks everything the codec promises. It
// returns the block.
func checkCodec(t *testing.T, input []byte) []byte {
	t.Helper()
	bound, err := CompressBound(len(input))
	noErr(t, err)
	encoded := make([]byte, bound)
	var table HashTable
	n, err := Compress(input, encoded, &table)
	noErr(t, err)
	encoded = encoded[:n]
	checkBlock(t, encoded, len(input))

	// One more byte, to test a size that is too large.
	decoded := bytes.Repeat([]byte{0xAA}, len(input)+1)
	noErr(t, Decompress(encoded, decoded[:len(input)]))
	if !bytes.Equal(decoded[:len(input)], input) {
		t.Fatalf("%d bytes changed in round trip", len(input))
	}
	if len(input) > 0 {
		isErr(t, Decompress(encoded, decoded[:len(input)-1]), ErrOutputTooSmall)
	}
	isErr(t, Decompress(encoded, decoded), ErrOutputSizeMismatch)
	return encoded
}

// checkBlock checks the structure of a block without the codec.
func checkBlock(t *testing.T, b []byte, rawLen int) {
	t.Helper()
	ok := func(v bool) {
		t.Helper()
		if !v {
			t.Fatal("invalid block")
		}
	}
	extension := func() int {
		total := 0
		for {
			ok(len(b) > 0)
			v := b[0]
			b = b[1:]
			total += int(v)
			if v != 255 {
				return total
			}
		}
	}

	op, lastMatchEnd := 0, 0
	for {
		ok(len(b) > 0)
		token := b[0]
		b = b[1:]
		literals := int(token >> 4)
		if literals == 15 {
			literals += extension()
		}
		ok(len(b) >= literals)
		b = b[literals:]
		op += literals

		if len(b) == 0 {
			ok(op == rawLen)
			ok(lastMatchEnd == 0 || rawLen-lastMatchEnd >= diffLastLiterals)
			return
		}

		ok(len(b) >= 2)
		offset := int(binary.LittleEndian.Uint16(b))
		b = b[2:]
		ok(offset >= 1 && offset <= op)
		ok(op+diffMatchFindLimit <= rawLen)

		match := int(token&0x0F) + 4
		if token&0x0F == 15 {
			match += extension()
		}
		op += match
		ok(op+diffLastLiterals <= rawLen)
		lastMatchEnd = op
	}
}

// checkMutations decodes corruptions of a block. Any result is fine except a
// panic.
func checkMutations(r *rand.Rand, original []byte, rawLen, mutations int) {
	output := make([]byte, rawLen)
	for range mutations {
		block := bytes.Clone(original)
		switch r.IntN(4) {
		case 0:
			for range between(r, 1, 8) {
				block[r.IntN(len(block))] ^= 1 << r.IntN(8)
			}
		case 1:
			block[r.IntN(len(block))] = byte(r.Uint32())
		case 2:
			at := r.IntN(len(block))
			randomBytes(r, block[at:][:min(between(r, 1, 16), len(block)-at)])
		}
		n := len(block)
		if r.IntN(2) == 0 {
			n = r.IntN(len(block) + 1)
		}
		_ = Decompress(block[:n], output)
	}
}

type budget struct {
	sweepMax     int
	randomInputs int
	randomMax    int
	periods      []int
	periodLen    int
	mutations    int
}

func runSuite(t *testing.T, b budget, seed uint64) {
	t.Helper()
	r := random(seed)
	for _, fill := range generators {
		check := func(n int) {
			input := make([]byte, n)
			fill(r, input)
			checkCodec(t, input)
		}
		for _, n := range boundarySizes {
			check(n)
		}
		for n := range b.sweepMax + 1 {
			check(n)
		}
	}

	for range b.randomInputs {
		scale := r.Float64()
		input := make([]byte, int(scale*scale*float64(b.randomMax)))
		generators[r.IntN(len(generators))](r, input)
		encoded := checkCodec(t, input)
		checkMutations(r, encoded, len(input), b.mutations/b.randomInputs+1)
	}

	for _, period := range b.periods {
		input := make([]byte, b.periodLen)
		fillPeriodic(r, input, period)
		checkCodec(t, input)
	}

	input := make([]byte, min(16*1024, b.randomMax))
	fillWords(r, input)
	encoded := checkCodec(t, input)
	checkMutations(r, encoded, len(input), b.mutations)
	output := make([]byte, len(input))
	for n := range encoded {
		_ = Decompress(encoded[:n], output)
	}
}

// zig: terminal/compress/lz4_differential.zig: lz4 differential light
func TestDifferentialLight(t *testing.T) {
	runSuite(t, budget{
		sweepMax:     96,
		randomInputs: 24,
		randomMax:    32 * 1024,
		periods:      []int{1, 2, 3, 4, 8, 9, 17, 65534, 65535, 65536, 65537},
		periodLen:    160 * 1024,
		mutations:    64,
	}, 0x4C5A_3403)
}

// zig: terminal/compress/lz4_differential.zig: lz4 differential exhaustive
func TestDifferentialExhaustive(t *testing.T) {
	if os.Getenv("VTCORE_LZ4_SLOW") == "" {
		t.Skip("slow, set VTCORE_LZ4_SLOW to run it")
	}
	for seed := range uint64(4) {
		runSuite(t, budget{
			sweepMax:     2048,
			randomInputs: 512,
			randomMax:    512 * 1024,
			periods: []int{
				1, 2, 3, 4, 5, 6, 7, 8,
				9, 10, 11, 12, 13, 14, 15, 16,
				17, 18, 19, 23, 24, 31, 32, 33,
				48, 63, 64, 65, 127, 128, 255, 256,
				257, 4095, 4096, 32768, 65533, 65534, 65535, 65536,
				65537, 65538,
			},
			periodLen: 320 * 1024,
			mutations: 4096,
		}, 0x4C5A_4000+seed)
	}
}
