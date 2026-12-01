package glyph

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"
)

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func isErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// glyf builds an entry: bytes are added as they are, and other integers as
// 16-bit numbers. The bounds are 0.
func glyf(contours int, values ...any) []byte {
	b := binary.BigEndian.AppendUint16(nil, uint16(contours))
	b = append(b, make([]byte, 8)...)
	for _, v := range values {
		switch v := v.(type) {
		case byte:
			b = append(b, v)
		case int:
			b = binary.BigEndian.AppendUint16(b, uint16(v))
		case []byte:
			b = append(b, v...)
		}
	}
	return b
}

func decode(t *testing.T, b []byte) Outline {
	t.Helper()
	o, err := DecodeGlyf(b, noLimit)
	isErr(t, err, nil)
	return o
}

func decodeErr(t *testing.T, b []byte, want error) {
	t.Helper()
	_, err := DecodeGlyf(b, noLimit)
	isErr(t, err, want)
}

func points(t *testing.T, got []Point, want ...Point) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

const on = byte(flagOnCurve)

func triangle() []byte {
	return glyf(1, 2, 0, on, on, on, 500, -400, 800, 900, -800, 0)
}

// Without the bounds, which nothing uses.
//
// zig: font/opentype/glyf.zig: glyf: decode triangle
func TestTriangle(t *testing.T) {
	o := decode(t, triangle())
	eq(t, len(o.Contours), 1)
	points(t, o.Contour(0), Point{500, 900, true}, Point{100, 100, true}, Point{900, 100, true})
}

// zig: font/opentype/glyf.zig: glyf: decode multiple contours
func TestContours(t *testing.T) {
	o := decode(t, glyf(2, 1, 3, 0, on, on, on, on, 0, 10, 10, 10, 0, 0, 10, 0))
	if !slices.Equal(o.Contours, []uint16{1, 3}) {
		t.Fatal(o.Contours)
	}
	eq(t, len(o.Points), 4)
	points(t, o.Contour(0), Point{0, 0, true}, Point{10, 0, true})
	points(t, o.Contour(1), Point{20, 10, true}, Point{30, 10, true})
	eq(t, &o.Contour(0)[0], &o.Points[0])
	eq(t, &o.Contour(1)[0], &o.Points[2])
}

// zig: font/opentype/glyf.zig: glyf: decode repeat and short vector flags
func TestRepeat(t *testing.T) {
	o := decode(t, glyf(1, 3, 0, byte(flagOnCurve|flagXShort|flagYShort|flagRepeat|flagXSame), byte(3),
		[]byte{1, 2, 4, 8, 1, 2, 4, 8}))
	points(t, o.Points, Point{1, -1, true}, Point{3, -3, true}, Point{7, -7, true}, Point{15, -15, true})
}

// zig: font/opentype/glyf.zig: glyf: decode off curve and same coordinate flags
func TestSame(t *testing.T) {
	o := decode(t, glyf(1, 1, 0, byte(flagXSame|flagYSame),
		byte(flagOnCurve|flagXShort|flagYShort|flagXSame|flagYSame), byte(7), byte(9)))
	points(t, o.Points, Point{0, 0, false}, Point{7, 9, true})
}

const same = byte(flagOnCurve | flagXSame | flagYSame)

// zig: font/opentype/glyf.zig: glyf: decode one-point contour
func TestOnePoint(t *testing.T) {
	o := decode(t, glyf(1, 0, 0, same))
	eq(t, len(o.Contours), 1)
	eq(t, o.Contours[0], 0)
	points(t, o.Contour(0), Point{0, 0, true})
}

// run has the flags of n points.
func run(n int) (b []byte) {
	for ; n > 0; n -= 256 {
		if n == 1 {
			return append(b, same)
		}
		b = append(b, same|flagRepeat, byte(min(n, 256)-1))
	}
	return b
}

// zig: font/opentype/glyf.zig: glyf: decode contour ending at max point index
func TestMaxPoint(t *testing.T) {
	o := decode(t, glyf(1, 65535, 0, run(65536)))
	eq(t, len(o.Points), 65536)
	eq(t, len(o.Contour(0)), 65536)
}

// zig: font/opentype/glyf.zig: glyf: zero-contour glyph can be header-only
func TestHeaderOnly(t *testing.T) {
	for _, b := range [][]byte{glyf(0), glyf(0, byte(1))} {
		o := decode(t, b)
		eq(t, len(o.Points)+len(o.Contours), 0)
	}
}

// zig: font/opentype/glyf.zig: glyf: zero-contour glyph can include instruction length
func TestNoInstructions(t *testing.T) {
	o := decode(t, glyf(0, 0))
	eq(t, len(o.Points)+len(o.Contours), 0)
}

// zig: font/opentype/glyf.zig: glyf: zero-contour glyph rejects instructions
func TestInstructions(t *testing.T) { decodeErr(t, glyf(0, 1), errInstructions) }

// The rest is not from Ghostty. The source tests these errors with fonts.

func TestGlyfErrors(t *testing.T) {
	decodeErr(t, glyf(1, 0, 1, byte(0), same), errInstructions)
	decodeErr(t, glyf(-1), errComposite)
	decodeErr(t, glyf(-32768, 0, 0), errComposite)
	decodeErr(t, glyf(2, 1, 1, 0, run(2)), errEndPoints)
	decodeErr(t, glyf(2, 2, 1, 0, run(3)), errEndPoints)
	decodeErr(t, glyf(1, 1, 0, same|flagRepeat, byte(2)), errPoints)
	decodeErr(t, glyf(1, 1, 0, same, same|flagRepeat, byte(1)), errPoints)
	decode(t, glyf(1, 1, 0, same|flagRepeat, byte(1)))
	decode(t, glyf(1, 1, 0, same|flagRepeat, byte(0), same))
	b := triangle()
	for i := range b {
		decodeErr(t, b[:i], errTruncated)
	}
	decode(t, append(b, 1, 2, 3))
	b = glyf(1, 0, 0, byte(flagXShort|flagYShort), byte(1), byte(2))
	for i := range b {
		decodeErr(t, b[:i], errTruncated)
	}
	points(t, decode(t, b).Points, Point{-1, -2, false})
	points(t, decode(t, glyf(1, 0, 0, byte(flagXSame), -300)).Points, Point{0, -300, false})
	points(t, decode(t, glyf(1, 0, 0, byte(flagYSame), -300)).Points, Point{-300, 0, false})
}

func TestGlyfLimit(t *testing.T) {
	b := glyf(1, 9, 0, run(10))
	_, err := DecodeGlyf(b, 120)
	isErr(t, err, nil)
	_, err = DecodeGlyf(b, 119)
	isErr(t, err, errAllocation)
	_, err = DecodeGlyf(glyf(3, 0, 1, 2, 0, run(3)), 5)
	isErr(t, err, errAllocation)
	// Coordinates add up to the limits of 32 bits.
	var x []byte
	for range 65536 {
		x = append(x, 0x80, 0)
	}
	flags := bytes.Repeat([]byte{flagYSame | flagRepeat, 255}, 256)
	o := decode(t, glyf(1, 65535, 0, flags, x))
	eq(t, o.Points[65535].X, -1<<31)
}
