// Ported from Ghostty src/renderer/size.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package input

import (
	"math"

	"github.com/akazwz/vtcore/internal/point"
)

// Size is the size of a drawn terminal in pixels, scaled to the screen.
// Mouse positions are converted to cells with it.
type Size struct {
	Screen  PixelSize // the whole surface, padding included
	Cell    PixelSize
	Padding Padding
}

// PixelSize is a width and a height in pixels.
type PixelSize struct{ Width, Height uint32 }

// Padding is the space around the grid, in pixels.
type Padding struct{ Top, Bottom, Right, Left uint32 }

// maxGrid is the largest number of columns or rows.
const maxGrid = math.MaxUint16

// terminal is the size without padding.
func (s Size) terminal() PixelSize {
	return PixelSize{
		Width:  subSat(s.Screen.Width, s.Padding.Left+s.Padding.Right),
		Height: subSat(s.Screen.Height, s.Padding.Top+s.Padding.Bottom),
	}
}

func subSat(a, b uint32) uint32 {
	if b > a {
		return 0
	}
	return a - b
}

// grid is the number of columns and rows: the size without padding divided
// by the cell, at least 1. The source divides in float32 and crashes if the
// result does not fit 16 bits; here it is clamped, and a cell of 0 is 1
// pixel.
func (s Size) grid() (cols, rows int) {
	t, c := s.terminal(), s.cell()
	return gridCount(float32(t.Width) / float32(c.Width)),
		gridCount(float32(t.Height) / float32(c.Height))
}

// cell is the size of a cell, 0 made 1.
func (s Size) cell() PixelSize {
	return PixelSize{max(1, s.Cell.Width), max(1, s.Cell.Height)}
}

func gridCount(v float32) int {
	switch {
	case v < 1:
		return 1
	case v >= maxGrid:
		return maxGrid
	}
	return int(v)
}

// toTerminal converts a position on the surface to one on the terminal: the
// padding is removed.
func (s Size) toTerminal(x, y float64) (float64, float64) {
	return x - float64(s.Padding.Left), y - float64(s.Padding.Top)
}

// toGrid converts a position on the surface to a cell, clamped to the grid.
func (s Size) toGrid(x, y float64) point.Coordinate {
	tx, ty := s.toTerminal(x, y)
	cols, rows := s.grid()
	c := s.cell()
	return point.Coordinate{
		X: gridIndex(tx, float64(c.Width), cols),
		Y: gridIndex(ty, float64(c.Height), rows),
	}
}

// gridIndex is the cell of a pixel, from 0 to n - 1.
func gridIndex(v, cell float64, n int) int {
	i := math.Max(0, v) / cell
	switch {
	case i != i: // NaN
		return 0
	case i >= float64(n-1):
		return n - 1
	}
	return int(i)
}
