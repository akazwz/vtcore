// Ported from Ghostty src/font/opentype/glyf.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package glyph

import (
	"encoding/binary"
	"errors"
	"math"
)

// Errors of decoding an outline.
var (
	errTruncated    = errors.New("glyph: truncated")
	errInstructions = errors.New("glyph: instructions are not supported")
	errComposite    = errors.New("glyph: composite glyphs are not supported")
	errEndPoints    = errors.New("glyph: end points out of order")
	errPoints       = errors.New("glyph: too many points")
	errCoordinates  = errors.New("glyph: coordinate overflow")
	errAllocation   = errors.New("glyph: outline is too large")
)

// Outline is the outline of a glyph.
type Outline struct {
	// Contours are the indexes of the last points of the contours.
	Contours []uint16
	Points   []Point
}

// Point is a point of a contour.
type Point struct {
	X, Y    int32
	OnCurve bool
}

// pointSize is the size of a point in the source, for the limit.
const pointSize = 12

// Contour returns the points of a contour.
func (o Outline) Contour(i int) []Point {
	start := 0
	if i > 0 {
		start = int(o.Contours[i-1]) + 1
	}
	return o.Points[start : int(o.Contours[i])+1]
}

const headerSize = 10

// Flags of points. If a coordinate is short, it is a byte, and the other flag
// is its sign. Otherwise it is a 16-bit number, or with the other flag the same
// as before.
const (
	flagOnCurve = 1 << iota
	flagXShort
	flagYShort
	flagRepeat
	flagXSame
	flagYSame
)

type reader struct {
	b   []byte
	err error
}

func (r *reader) take(n int) []byte {
	if len(r.b) < n {
		r.err = errTruncated
		r.b = nil
		return make([]byte, n)
	}
	b := r.b[:n]
	r.b = r.b[n:]
	return b
}

func (r *reader) byte() byte     { return r.take(1)[0] }
func (r *reader) uint16() uint16 { return binary.BigEndian.Uint16(r.take(2)) }

// DecodeGlyf decodes an entry of a glyf table with a simple glyph, without
// instructions. No slice of the result has more than maxBytes bytes.
func DecodeGlyf(b []byte, maxBytes int) (Outline, error) {
	r := &reader{b: b}
	header := r.take(headerSize)
	if r.err != nil {
		return Outline{}, r.err
	}
	contours := int(int16(binary.BigEndian.Uint16(header)))
	if contours < 0 {
		return Outline{}, errComposite
	}

	// Without contours there can be nothing more.
	if contours == 0 && len(r.b) < 2 {
		return Outline{}, nil
	}
	if contours*2 > maxBytes {
		return Outline{}, errAllocation
	}

	o := Outline{Contours: make([]uint16, contours)}
	last := -1
	for i := range o.Contours {
		end := r.uint16()
		if r.err != nil {
			return Outline{}, r.err
		}
		if int(end) <= last {
			return Outline{}, errEndPoints
		}
		last = int(end)
		o.Contours[i] = end
	}
	n := last + 1

	instructions := r.uint16()
	if r.err != nil {
		return Outline{}, r.err
	}
	if instructions > 0 {
		return Outline{}, errInstructions
	}
	if n == 0 {
		return o, nil
	}

	if n*pointSize > maxBytes {
		return Outline{}, errAllocation
	}
	o.Points = make([]Point, n)
	flags := make([]byte, 0, n)
	for len(flags) < n {
		f := r.byte()
		repeat := 0
		if f&flagRepeat != 0 {
			repeat = int(r.byte())
		}
		if r.err != nil {
			return Outline{}, r.err
		}
		if len(flags)+1+repeat > n {
			return Outline{}, errPoints
		}
		for range repeat + 1 {
			flags = append(flags, f)
		}
	}

	delta := func(f, short, same byte) int64 {
		switch {
		case f&short != 0 && f&same != 0:
			return int64(r.byte())
		case f&short != 0:
			return -int64(r.byte())
		case f&same != 0:
			return 0
		}
		return int64(int16(r.uint16()))
	}
	var x, y int64
	for i, f := range flags {
		x += delta(f, flagXShort, flagXSame)
		if x != int64(int32(x)) {
			return Outline{}, errCoordinates
		}
		o.Points[i] = Point{X: int32(x), OnCurve: f&flagOnCurve != 0}
	}
	for i, f := range flags {
		y += delta(f, flagYShort, flagYSame)
		if y != int64(int32(y)) {
			return Outline{}, errCoordinates
		}
		o.Points[i].Y = int32(y)
	}
	if r.err != nil {
		return Outline{}, r.err
	}
	return o, nil
}

// noLimit is for DecodeGlyf.
const noLimit = math.MaxInt
