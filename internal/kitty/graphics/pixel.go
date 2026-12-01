// Ported from Ghostty src/terminal/kitty/graphics_pixel.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

// toRGBA returns a copy of pixels as RGBA.
func toRGBA(f Format, data []byte) []byte {
	bpp := f.bytesPerPixel()
	out := make([]byte, len(data)/bpp*4)
	for i, j := 0, 0; i < len(data); i, j = i+bpp, j+4 {
		src, dst := data[i:i+bpp], out[j:j+4]
		switch f {
		case RGBA:
			copy(dst, src)
		case RGB:
			dst[0], dst[1], dst[2], dst[3] = src[0], src[1], src[2], 255
		case Gray:
			dst[0], dst[1], dst[2], dst[3] = src[0], src[0], src[0], 255
		case GrayAlpha:
			dst[0], dst[1], dst[2], dst[3] = src[0], src[0], src[0], src[1]
		}
	}
	return out
}

// fillBackground fills RGBA pixels with a color.
func fillBackground(data []byte, bg Background) {
	for i := 0; i+4 <= len(data); i += 4 {
		data[i], data[i+1], data[i+2], data[i+3] = bg.R, bg.G, bg.B, bg.A
	}
}

// canvas has RGBA pixels.
type canvas struct {
	pixels        []byte
	width, height int
}

func (c canvas) row(x, y, width int) []byte {
	i := (y*c.width + x) * 4
	return c.pixels[i : i+width*4]
}

// compose composes src onto a canvas. What is outside of it is clipped.
func (c canvas) compose(src canvas, x, y uint32, mode CompositionMode) {
	if int64(x) >= int64(c.width) || int64(y) >= int64(c.height) {
		return
	}
	width := min(src.width, c.width-int(x))
	for row := range min(src.height, c.height-int(y)) {
		composeRow(c.row(int(x), int(y)+row, width), src.row(0, row, width), mode)
	}
}

// composePart composes a part of a canvas of the same size. It must be inside
// of both.
func (c canvas) composePart(src canvas, width, height, srcX, srcY, x, y int, mode CompositionMode) {
	for row := range height {
		composeRow(c.row(x, y+row, width), src.row(srcX, srcY+row, width), mode)
	}
}

func composeRow(dst, src []byte, mode CompositionMode) {
	if mode == Overwrite {
		copy(dst, src)
		return
	}
	for i := 0; i+4 <= len(dst); i += 4 {
		srcOver(dst[i:i+4:i+4], src[i:i+4:i+4])
	}
}

// srcOver composes a pixel over another, both without premultiplied alpha.
//
// Ported from wuffs_private_impl__composite_nonpremul_nonpremul_u32_axxx of
// Wuffs v0.4.0-alpha.10, which the source uses. Copyright 2023 The Wuffs
// Authors. MIT License, see third_party/wuffs/LICENSE-MIT.
func srcOver(dst, src []byte) {
	// Over a transparent pixel it is a copy, which keeps the color of
	// transparent pixels.
	if dst[3] == 0 {
		copy(dst, src)
		return
	}
	da, sa := 0x101*uint32(dst[3]), 0x101*uint32(src[3])
	ia := 0xFFFF - sa
	a := sa + da*ia/0xFFFF
	for i := range 3 {
		d := 0x101 * uint32(dst[i]) * da / 0xFFFF
		s := 0x101 * uint32(src[i])
		v := (s*sa + d*ia) / 0xFFFF
		if a != 0 {
			v = v * 0xFFFF / a
		}
		dst[i] = uint8(v >> 8)
	}
	dst[3] = uint8(a >> 8)
}
