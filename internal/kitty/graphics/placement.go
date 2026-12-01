// Ported from Ghostty src/terminal/kitty/graphics_storage.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

import (
	"math"

	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// Geometry is the size of a terminal in cells and in pixels. The size in pixels
// can be 0 if it is not known.
type Geometry struct {
	Cols, Rows    int
	Width, Height uint32
}

func (g Geometry) cellWidth() uint32  { return g.Width / uint32(g.Cols) }
func (g Geometry) cellHeight() uint32 { return g.Height / uint32(g.Rows) }

// View is the state of a terminal that commands need.
type View struct {
	// Pages is the list of the active screen.
	Pages *pagelist.List
	Geometry
	CursorX, CursorY int
	Region           point.Region
}

// mulSat and the other functions do not overflow, because the numbers are from
// programs.
func mulSat(a, b uint32) uint32 {
	return uint32(min(uint64(a)*uint64(b), math.MaxUint32))
}

func addSat32(a, b uint32) uint32 {
	return uint32(min(uint64(a)+uint64(b), math.MaxUint32))
}

func subSat(a, b uint32) uint32 { return a - min(a, b) }

// scale scales a dimension and rounds it.
func scale(v, numerator, denominator uint32) uint32 {
	if denominator == 0 {
		return 0
	}
	n := (uint64(v)*uint64(numerator) + uint64(denominator)/2) / uint64(denominator)
	return uint32(min(n, math.MaxUint32))
}

// divCeil is 0 if there is no size of a cell.
func divCeil(a, b uint32) uint32 {
	if b == 0 {
		return 0
	}
	n := a / b
	if a%b != 0 {
		n++
	}
	return n
}

// SourceRect is a part of an image.
type SourceRect struct{ X, Y, Width, Height uint32 }

// SourceRect returns the part of the image that is displayed. A width or height
// of 0 is all.
func (p Placement) SourceRect(i *Image) SourceRect {
	r := SourceRect{min(p.SourceX, i.Width), min(p.SourceY, i.Height), p.SourceWidth, p.SourceHeight}
	if r.Width == 0 {
		r.Width = i.Width
	}
	if r.Height == 0 {
		r.Height = i.Height
	}
	r.Width = min(r.Width, i.Width-r.X)
	r.Height = min(r.Height, i.Height-r.Y)
	return r
}

// CellOffset returns the offset in the first cell, which is less than its size.
func (p Placement) CellOffset(g Geometry) (x, y uint32) {
	if w := g.cellWidth(); w > 0 {
		x = min(p.OffsetX, w-1)
	}
	if h := g.cellHeight(); h > 0 {
		y = min(p.OffsetY, h-1)
	}
	return x, y
}

// PixelSize returns the size of the displayed image in pixels.
func (p Placement) PixelSize(i *Image, g Geometry) (width, height uint32) {
	src := p.SourceRect(i)
	if p.Columns == 0 && p.Rows == 0 {
		return src.Width, src.Height
	}
	x, y := p.CellOffset(g)
	width = subSat(mulSat(g.cellWidth(), p.Columns), x)
	height = subSat(mulSat(g.cellHeight(), p.Rows), y)
	switch {
	case p.Rows == 0:
		height = scale(width, src.Height, src.Width)
	case p.Columns == 0:
		width = scale(height, src.Width, src.Height)
	}
	return width, height
}

// GridSize returns the size of the displayed image in cells. It is 0 if the
// size of a cell is not known but needed.
func (p Placement) GridSize(i *Image, g Geometry) (cols, rows uint32) {
	if p.Columns > 0 && p.Rows > 0 {
		return p.Columns, p.Rows
	}
	w, h := p.PixelSize(i, g)
	x, y := p.CellOffset(g)
	return divCeil(addSat32(w, x), g.cellWidth()), divCeil(addSat32(h, y), g.cellHeight())
}

// Rect returns the cells of a placement. ok is false if it has no pin or no
// size. A relative placement has no position of its own, so it is not deleted
// by position, but with its parent.
func (p Placement) Rect(i *Image, g Geometry) (_ Rect, ok bool) {
	cols, rows := p.GridSize(i, g)
	if p.Pin == nil || p.Pin.Garbage || cols == 0 || rows == 0 {
		return Rect{}, false
	}
	br, _ := p.Pin.DownOverflow(int(rows - 1))
	br.X = int(min(uint64(p.Pin.X)+uint64(cols-1), uint64(g.Cols-1)))
	return Rect{*p.Pin, br}, true
}

// clipTop removes rows at the top of a placement with span rows, by making the
// source smaller. It reports false and does nothing if no pixels would be left.
func (p *Placement) clipTop(i *Image, g Geometry, count, span uint32) bool {
	assert(count > 0 && count < span)
	src := p.SourceRect(i)
	// Without scaling, a row has as many pixels as a cell, like in Kitty.
	crop := mulSat(g.cellHeight(), count)
	if p.Rows > 0 {
		crop = uint32(uint64(src.Height) * uint64(count) / uint64(span))
	}
	if crop >= src.Height {
		return false
	}
	p.SourceX, p.SourceY = src.X, src.Y+crop
	p.SourceWidth, p.SourceHeight = src.Width, src.Height-crop
	if p.Rows > 0 {
		p.Rows -= count
	}
	return true
}

// clipBottom is like clipTop at the bottom.
func (p *Placement) clipBottom(i *Image, g Geometry, count, span uint32) bool {
	assert(count > 0 && count < span)
	src := p.SourceRect(i)
	// A height of 0 would be the whole image.
	if src.Height == 0 {
		return false
	}
	if p.Rows > 0 {
		crop := uint32(uint64(src.Height) * uint64(count) / uint64(span))
		if crop >= src.Height {
			return false
		}
		p.SourceHeight = src.Height - crop
		p.Rows -= count
	} else {
		// The first cell shows less because of the offset.
		visible := mulSat(g.cellHeight(), span-count)
		_, offset := p.CellOffset(g)
		if visible <= offset {
			return false
		}
		p.SourceHeight = min(src.Height, visible-offset)
	}
	p.SourceX, p.SourceY = src.X, src.Y
	p.SourceWidth = src.Width
	return true
}

// ScrollMargins is a scroll that has begun.
type ScrollMargins struct {
	pages    *pagelist.List
	restores []restore
}

type restore struct {
	pin  *pagelist.Pin
	x, y int
}

// ScrollMarginsBegin is called before the scrolling region is scrolled by delta
// rows, where a negative one moves the contents up. [ScrollMargins.End] must be
// called after it. It must not be used if the region is the whole screen: then
// placements move with their rows.
//
// Placements inside of the region move with it, and are clipped or deleted at
// its edges. All others stay, whatever scrolling does to their pins.
//
// windowShift is set if the active area moves down, because rows go to the
// history. Then all placements have to be restored, and otherwise only those in
// the rows of the region.
func (s *Storage) ScrollMarginsBegin(v View, delta int, windowShift bool) ScrollMargins {
	m := ScrollMargins{pages: v.Pages}
	r := v.Region
	mutated := false
	for k, p := range s.placements {
		// Others have no position, and removed ones are reaped later.
		if p.Pin == nil || p.Pin.Garbage {
			continue
		}
		pt, ok := v.Pages.PointFromPin(point.Active, *p.Pin)
		if !ok || !windowShift && (pt.Y < r.Top || pt.Y > r.Bottom) {
			continue
		}

		y := pt.Y
		if i := s.images[k.Image]; i != nil && p.inside(i, v, pt) {
			changed, visible := false, false
			y, changed, visible = p.scroll(i, v, pt.Y, delta)
			if !visible {
				s.removePlacement(v.Pages, k)
				mutated = true
				continue
			}
			if changed {
				s.placements[k] = p
				mutated = true
			}
		}
		m.restores = append(m.restores, restore{p.Pin, p.Pin.X, y})
	}
	if mutated {
		s.removeOrphans(v.Pages, false)
		s.MarkMutated()
	}
	return m
}

// inside reports whether a placement is completely in the region. Kitty has no
// left and right margins.
func (p Placement) inside(i *Image, v View, pt point.Point) bool {
	cols, rows := p.GridSize(i, v.Geometry)
	if cols == 0 || rows == 0 {
		return false
	}
	r := v.Region
	return pt.Y >= r.Top && pt.Y+int(rows)-1 <= r.Bottom &&
		pt.X >= r.Left && min(pt.X+int(cols)-1, v.Cols-1) <= r.Right
}

// scroll clips a placement and returns its new row.
func (p *Placement) scroll(i *Image, v View, y, delta int) (_ int, changed, visible bool) {
	_, rows := p.GridSize(i, v.Geometry)
	newY := y + delta
	top := max(0, v.Region.Top-newY)
	bottom := max(0, newY+int(rows)-1-v.Region.Bottom)
	switch {
	case top >= int(rows) || bottom >= int(rows):
		return y, false, false
	case top > 0:
		return v.Region.Top, true, p.clipTop(i, v.Geometry, uint32(top), rows)
	case bottom > 0:
		return newY, true, p.clipBottom(i, v.Geometry, uint32(bottom), rows)
	}
	return newY, false, true
}

// End is called after the rows were scrolled.
func (m ScrollMargins) End() {
	for _, r := range m.restores {
		if p, ok := m.pages.Pin(point.Active.At(r.x, r.y)); ok {
			*r.pin = p
		}
	}
}
