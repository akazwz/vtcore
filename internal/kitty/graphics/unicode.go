// Ported from Ghostty src/terminal/kitty/graphics_unicode.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

import (
	"errors"
	"math"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
)

// Placeholder is the character that stands for a cell of an image.
const Placeholder = 0x10EEEE

// RenderPlacement is how to draw a part of an image on the screen, in pixels.
type RenderPlacement struct {
	// TopLeft is the cell of the top left corner, and the offset is from the
	// top left of it.
	TopLeft          pagelist.Pin
	OffsetX, OffsetY uint32

	// Source is the part of the image. It is scaled to the destination.
	Source                SourceRect
	DestWidth, DestHeight uint32
}

// VirtualRun is a run of placeholder cells that show a part of an image.
type VirtualRun struct {
	// Pin is the first cell.
	Pin pagelist.Pin

	ImageID, PlacementID uint32

	// Col and Row are the first cell of the part, from 0.
	Col, Row uint32

	// Width and Height are the size of the run in cells.
	Width, Height uint32
}

// ErrPlacementGridOutOfBounds means that a placement has too many cells.
var ErrPlacementGridOutOfBounds = errors.New("graphics: placement grid is out of bounds")

// Render returns how to draw a run. target is from
// [Storage.PlaceholderTarget]. The size of a cell must not be 0. If nothing of
// the image is visible, the size of the result is 0.
func (r VirtualRun) Render(target Placement, img *Image, cellWidth, cellHeight uint32) (RenderPlacement, error) {
	rows, cols := target.Rows, target.Columns
	if rows == 0 {
		rows = divCeil(img.Height, cellHeight)
	}
	if cols == 0 {
		cols = divCeil(img.Width, cellWidth)
	}
	if rows > math.MaxUint16 || cols > math.MaxUint16 {
		return RenderPlacement{}, ErrPlacementGridOutOfBounds
	}
	// An image without pixels. The source does not check this.
	if rows == 0 || cols == 0 {
		return RenderPlacement{TopLeft: r.Pin}, nil
	}

	// Products are converted before they are added, so that they are rounded
	// as in the source.
	gridW := float64(uint64(cols) * uint64(cellWidth))
	gridH := float64(uint64(rows) * uint64(cellHeight))
	imgW, imgH := float64(img.Width), float64(img.Height)

	// The image is fit into the grid, and centered.
	var scale, blankW, blankH float64
	if imgW*gridH > imgH*gridW {
		scale = gridW / max(imgW, 1)
		blankH = gridH - float64(imgH*scale)
	} else {
		scale = gridH / max(imgH, 1)
		blankW = gridW - float64(imgW*scale)
	}

	x := newAxis(imgW, blankW, scale, r.Col, r.Width, cols, cellWidth)
	y := newAxis(imgH, blankH, scale, r.Row, r.Height, rows, cellHeight)
	if x.size <= 0 || y.size <= 0 {
		return RenderPlacement{TopLeft: r.Pin}, nil
	}
	return RenderPlacement{
		TopLeft: r.Pin,
		OffsetX: round(x.offset * scale),
		OffsetY: round(y.offset * scale),
		Source: SourceRect{
			X: round(x.start), Y: round(y.start), Width: round(x.size), Height: round(y.size),
		},
		DestWidth:  round(x.dest),
		DestHeight: round(y.dest),
	}, nil
}

// axis is the part of an image along one axis. start, size and offset are in
// pixels of the image, and dest in those of the screen.
type axis struct{ start, size, offset, dest float64 }

// newAxis returns an axis of an image with blank space around it, where cells
// of all cells are displayed.
func newAxis(img, blank, scale float64, cell, cells, total, cellSize uint32) axis {
	pad := blank / 2 / scale
	padded := img + float64(pad*2)

	a := axis{
		start: float64(padded * (float64(cell) / float64(total))),
		size:  float64(padded * (float64(cells) / float64(total))),
		dest:  float64(uint64(cells) * uint64(cellSize)),
	}
	switch {
	case a.start < pad:
		// It starts in the blank space, which is not in the image.
		a.offset = pad - a.start
		a.size -= a.offset
		a.dest -= float64(a.offset * scale)
		a.start = 0
		// It also ends in it.
		if a.size > img {
			a.size = img
			a.dest = img * scale
		}
	case a.start+a.size > padded-pad:
		// It ends in it.
		a.start -= pad
		a.size = padded - pad - a.start
		a.size -= pad
		a.dest = a.size * scale
	default:
		a.start -= pad
	}
	return a
}

func round(f float64) uint32 {
	return uint32(min(max(math.Round(f), 0), math.MaxUint32))
}

// IncompleteRun is what placeholder cells say. Parts can be missing, and then
// they continue the cell on the left.
type IncompleteRun struct {
	imageLow uint32 // 24 bits

	imageHigh, placement, row, col optional

	// Width is the number of cells.
	Width uint32
}

// optional is a number that can be missing.
type optional struct {
	v  uint32
	ok bool
}

// NewIncompleteRun returns what a cell says, by its style and its combining
// characters. Diacritics that are not valid are missing, like in Kitty.
func NewIncompleteRun(s page.Style, cps []uint32) IncompleteRun {
	r := IncompleteRun{imageLow: colorID(s.Fg), Width: 1}
	if id := colorID(s.Underline); id != 0 {
		r.placement = optional{id, true}
	}
	for i, o := range []*optional{&r.row, &r.col, &r.imageHigh} {
		if i >= len(cps) {
			break
		}
		if v, ok := diacriticIndex(cps[i]); ok && (i < 2 || v <= math.MaxUint8) {
			*o = optional{v, true}
		}
	}
	return r
}

// Start returns the cell as the first one of a run, where missing rows and
// columns are 0.
func (r IncompleteRun) Start() IncompleteRun {
	r.row.ok, r.col.ok = true, true
	return r
}

// Append adds a cell to a run. It reports false if it does not continue it.
func (r *IncompleteRun) Append(o IncompleteRun) bool {
	// This is the logic of Kitty.
	if r.imageLow != o.imageLow || r.placement != o.placement ||
		o.row.ok && o.row != r.row ||
		o.col.ok && o.col.v != r.col.v+r.Width ||
		o.imageHigh.ok && o.imageHigh != r.imageHigh {
		return false
	}
	r.Width++
	return true
}

// ImageID is the ID of the image.
func (r IncompleteRun) ImageID() uint32 { return r.imageLow | r.imageHigh.v<<24 }

// PlacementID is the ID of the placement, or 0.
func (r IncompleteRun) PlacementID() uint32 { return r.placement.v }

// Row is the row of the image.
func (r IncompleteRun) Row() uint32 { return r.row.v }

// Col is the column of the image.
func (r IncompleteRun) Col() uint32 { return r.col.v }

// colorID is the ID that a color stands for.
func colorID(c page.Color) uint32 {
	switch c.Kind() {
	case page.ColorPalette:
		return uint32(c.Palette())
	case page.ColorRGB:
		rgb := c.RGB()
		return uint32(rgb.R)<<16 | uint32(rgb.G)<<8 | uint32(rgb.B)
	}
	return 0
}
