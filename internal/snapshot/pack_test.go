package snapshot

import (
	"bytes"
	"compress/flate"
	"errors"
	"testing"
)

// The filter and its inverse give back every byte, of 1 to 4 bytes a pixel,
// with an opaque image's alpha left out and put back.
func TestSubFilterRoundTrips(t *testing.T) {
	const w, h = 7, 3
	for bpp := 1; bpp <= 4; bpp++ {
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
				t.Fatalf("%d bytes a pixel, flags %d: %v", bpp, flags, err)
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
