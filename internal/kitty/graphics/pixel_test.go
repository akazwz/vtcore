package graphics

import (
	"bytes"
	"testing"
)

func pixels(t *testing.T, got []byte, want ...byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// zig: terminal/kitty/graphics_pixel.zig: rgba conversion
func TestToRGBA(t *testing.T) {
	pixels(t, toRGBA(RGB, []byte{1, 2, 3, 4, 5, 6}), 1, 2, 3, 255, 4, 5, 6, 255)
	pixels(t, toRGBA(Gray, []byte{7, 8}), 7, 7, 7, 255, 8, 8, 8, 255)
	pixels(t, toRGBA(GrayAlpha, []byte{7, 100, 8, 200}), 7, 7, 7, 100, 8, 8, 8, 200)
	pixels(t, toRGBA(RGBA, []byte{1, 2, 3, 4}), 1, 2, 3, 4)
}

// zig: terminal/kitty/graphics_pixel.zig: fill background
func TestFillBackground(t *testing.T) {
	b := make([]byte, 8)
	fillBackground(b, Background{1, 2, 3, 4})
	pixels(t, b, 1, 2, 3, 4, 1, 2, 3, 4)
	fillBackground(b, Background{})
	pixels(t, b, 0, 0, 0, 0, 0, 0, 0, 0)
}

// zig: terminal/kitty/graphics_pixel.zig: compose rect overwrite with clipping
func TestComposeClipped(t *testing.T) {
	dst := canvas{make([]byte, 16), 2, 2}
	dst.compose(canvas{[]byte{1, 2, 3, 4, 5, 6, 7, 8}, 2, 1}, 1, 1, Overwrite)
	pixels(t, dst.pixels, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 2, 3, 4)
}

// zig: terminal/kitty/graphics_pixel.zig: compose rect entirely out of bounds
func TestComposeOutside(t *testing.T) {
	nines := bytes.Repeat([]byte{9}, 16)
	dst := canvas{bytes.Clone(nines), 2, 2}
	src := canvas{[]byte{1, 1, 1, 1}, 1, 1}
	dst.compose(src, 2, 0, Overwrite)
	dst.compose(src, 0, 2, Overwrite)
	pixels(t, dst.pixels, nines...)
}

func blend(t *testing.T, dst, src, want [4]byte) {
	t.Helper()
	c := canvas{bytes.Clone(dst[:]), 1, 1}
	c.compose(canvas{src[:], 1, 1}, 0, 0, AlphaBlend)
	pixels(t, c.pixels, want[:]...)
}

// The source tests only the first channel and alpha of one case.
//
// zig: terminal/kitty/graphics_pixel.zig: alpha blend source-over semantics
func TestAlphaBlend(t *testing.T) {
	blend(t, [4]byte{10, 20, 30, 40}, [4]byte{100, 110, 120, 255}, [4]byte{100, 110, 120, 255})
	blend(t, [4]byte{10, 20, 30, 40}, [4]byte{100, 110, 120, 0}, [4]byte{10, 20, 30, 40})
	blend(t, [4]byte{0, 0, 0, 255}, [4]byte{255, 255, 255, 128}, [4]byte{128, 128, 128, 255})
	blend(t, [4]byte{0, 0, 0, 0}, [4]byte{200, 100, 50, 128}, [4]byte{200, 100, 50, 128})
}

// zig: terminal/kitty/graphics_pixel.zig: compose canvas rect
func TestComposePart(t *testing.T) {
	c := canvas{[]byte{1, 2, 3, 4, 0, 0, 0, 0, 9, 9, 9, 9}, 3, 1}
	c.composePart(c, 1, 1, 0, 0, 2, 0, Overwrite)
	pixels(t, c.pixels, 1, 2, 3, 4, 0, 0, 0, 0, 1, 2, 3, 4)
}

// The rest is not from Ghostty.

// TestBlendExact compares with Wuffs's integer formula written differently.
func TestBlendExact(t *testing.T) {
	for da := 0; da < 256; da += 15 {
		for sa := 0; sa < 256; sa += 15 {
			for d := 0; d < 256; d += 51 {
				for s := 0; s < 256; s += 51 {
					want := [4]byte{byte(s), byte(s), byte(s), byte(sa)}
					if da != 0 {
						a16, s16 := uint64(da*257), uint64(sa*257)
						pre := uint64(d*257) * a16 / 65535
						a := s16 + a16*(65535-s16)/65535
						v := (uint64(s*257)*s16 + pre*(65535-s16)) / 65535
						if a > 0 {
							v = v * 65535 / a
						}
						c := byte(v / 256)
						want = [4]byte{c, c, c, byte(a / 256)}
					}
					blend(t, [4]byte{byte(d), byte(d), byte(d), byte(da)}, [4]byte{byte(s), byte(s), byte(s), byte(sa)}, want)
				}
			}
		}
	}
}

func TestComposeLarge(t *testing.T) {
	// 3x3, the part at (1, 0) with 2x2 of a source of 2x3.
	dst := canvas{make([]byte, 36), 3, 2}
	var src []byte
	for i := range 6 {
		src = append(src, byte(i), byte(i), byte(i), 255)
	}
	dst.compose(canvas{src, 2, 3}, 1, 0, Overwrite)
	pixels(t, dst.pixels[:24],
		0, 0, 0, 0, 0, 0, 0, 255, 1, 1, 1, 255,
		0, 0, 0, 0, 2, 2, 2, 255, 3, 3, 3, 255)
	dst.compose(canvas{src, 2, 3}, 1<<32-1, 1<<32-1, Overwrite)
	c := canvas{make([]byte, 24), 3, 2}
	c.composePart(dst, 2, 1, 1, 1, 0, 0, AlphaBlend)
	pixels(t, c.pixels[:8], 2, 2, 2, 255, 3, 3, 3, 255)
	c.composePart(dst, 1, 2, 2, 0, 0, 0, Overwrite)
	pixels(t, c.pixels, 1, 1, 1, 255, 3, 3, 3, 255, 0, 0, 0, 0, 3, 3, 3, 255, 0, 0, 0, 0, 0, 0, 0, 0)
}

func TestNoSizeOfPNG(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	PNG.bytesPerPixel()
}
