package snapshot

import (
	"bytes"
	"compress/flate"
	"errors"
	"math/rand/v2"
	"testing"
)

// The filter and its inverse give back every byte, of 1 to 4 bytes a pixel,
// with an opaque image's alpha left out and put back; rows of one pixel and
// more, whose last pixels are read and written a byte at a time.
func TestSubFilterRoundTrips(t *testing.T) {
	for _, w := range []int{1, 2, 3, 7, 33} {
		for bpp := 1; bpp <= 4; bpp++ {
			subFilterRoundTrips(t, w, 3, bpp)
		}
	}
}

func subFilterRoundTrips(t *testing.T, w, h, bpp int) {
	{
		data := make([]byte, w*h*bpp)
		for i := range data {
			data[i] = byte(i*37 + 11)
		}
		cases := []byte{0}
		if bpp == 2 || bpp == 4 {
			for i := bpp - 1; i < len(data); i += bpp {
				data[i] = 0xFF
			}
			cases = append(cases, packFlagOpaque)
		}
		for _, flags := range cases {
			stored := bpp
			if flags != 0 {
				stored--
			}
			filtered := make([]byte, w*h*stored)
			subFilter(filtered, data, w, bpp, stored)
			var z bytes.Buffer
			fw, _ := flate.NewWriter(&z, flate.BestSpeed)
			fw.Write(filtered)
			fw.Close()
			got := make([]byte, len(data))
			if err := unpack(bytes.NewReader(z.Bytes()), got, w, bpp, flags); err != nil || !bytes.Equal(got, data) {
				t.Fatalf("%d pixels a row of %d bytes, flags %d: %v", w, bpp, flags, err)
			}
		}
	}
}

// A packed payload that does not unpack to its length, or says rows that do
// not make it, is refused.
func TestAPackedPayloadThatDoesNotFitIsRefused(t *testing.T) {
	deflated := func(b []byte) []byte {
		var z bytes.Buffer
		fw, _ := flate.NewWriter(&z, flate.BestSpeed)
		fw.Write(b)
		fw.Close()
		return z.Bytes()
	}
	data := make([]byte, 4*2*4)
	for _, c := range []struct {
		name   string
		stream []byte
	}{
		{"short", deflated(make([]byte, 4*2*4-1))},
		{"long", deflated(make([]byte, 4*2*4+1))},
		{"not deflate", []byte("not deflate at all")},
	} {
		if err := unpack(bytes.NewReader(c.stream), data, 4, 4, 0); !errors.Is(err, ErrInvalidPackedPayload) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	layout := func(width uint32, bpp, flags byte) []byte {
		return []byte{byte(width), byte(width >> 8), byte(width >> 16), byte(width >> 24), bpp, flags}
	}
	for _, c := range []struct {
		name string
		b    []byte
	}{
		{"no width", layout(0, 4, 0)},
		{"5 bytes a pixel", layout(4, 5, 0)},
		{"opaque of 3 bytes", layout(4, 3, packFlagOpaque)},
		{"unknown flag", layout(4, 4, 2)},
		{"rows not whole", layout(3, 4, 0)},
	} {
		if _, _, _, err := packedLayout(bytes.NewReader(c.b), 4*2*4); !errors.Is(err, ErrInvalidPackedPayload) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// The arithmetic on all the bytes of a word at once is that of each byte
// alone, modulo 256, whatever the carries and borrows.
func TestBytewiseArithmetic(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 100000 {
		a, b := r.Uint64(), r.Uint64()
		if r.IntN(4) == 0 {
			a |= 0xFF00FF0080008000
		}
		sum, diff := addBytes(a, b), subBytes(a, b)
		for k := range 8 {
			x, y := byte(a>>(8*k)), byte(b>>(8*k))
			if byte(sum>>(8*k)) != x+y || byte(diff>>(8*k)) != x-y {
				t.Fatalf("%#x and %#x: byte %d", a, b, k)
			}
		}
	}
}
