// Ported from Ghostty src/terminal/kitty/graphics_storage.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

import (
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// ClearScreen removes the placements on the screen, and then all images without
// placements. Unlike a command, it also removes images that had none before.
func (s *Storage) ClearScreen(v View) {
	defer s.markIfRemoved()()
	s.deleteVisible(v, true)
	s.removeOrphans(v.Pages, false)
	for id := range s.images {
		s.deleteIfUnused(id)
	}
}

// markIfRemoved returns a function that records a change if something was
// removed in between.
func (s *Storage) markIfRemoved() func() {
	placements, images := len(s.placements), len(s.images)
	return func() {
		if len(s.placements) != placements || len(s.images) != images {
			s.MarkMutated()
		}
	}
}

// Delete runs a command that deletes.
func (s *Storage) Delete(v View, d Delete) {
	defer s.markIfRemoved()()

	switch d.What {
	case DeleteAll:
		s.deleteVisible(v, d.Data)

	case DeleteByID:
		s.deleteByID(v.Pages, d.ImageID, d.PlacementID, d.Data)

	case DeleteNewest:
		if i := s.ImageByNumber(d.ImageNumber); i != nil {
			s.deleteByID(v.Pages, i.ID, d.PlacementID, d.Data)
		}

	case DeleteAtCursor:
		s.deleteAt(v, v.CursorX, v.CursorY, d.Data, func(Placement) bool { return true })

	case DeleteAtCell, DeleteAtCellAndZ:
		if d.X > 0 && d.Y > 0 {
			s.deleteAt(v, int(d.X-1), int(d.Y-1), d.Data, func(p Placement) bool {
				return d.What == DeleteAtCell || p.Z == d.Z
			})
		}

	case DeleteColumn:
		if d.X > 0 {
			x := int64(d.X - 1)
			s.deleteRects(v, d.Data, func(_ Placement, r Rect) bool {
				return int64(r.TopLeft.X) <= x && int64(r.BottomRight.X) >= x
			})
		}

	case DeleteRow:
		if d.Y == 0 {
			break
		}
		if row, ok := v.Pages.Pin(point.Active.At(0, int(d.Y-1))); ok {
			s.deleteRects(v, d.Data, func(_ Placement, r Rect) bool {
				// Only the row is compared.
				row.X = r.TopLeft.X
				return row.Between(r.TopLeft, r.BottomRight)
			})
		}

	case DeleteZ:
		for k, p := range s.placements {
			// Placeholders are not deleted, according to the specification.
			if !p.Virtual() && p.Z == d.Z {
				s.removePlacement(v.Pages, k)
				if d.Data {
					s.deleteIfUnused(k.Image)
				}
			}
		}

	case DeleteRange:
		// An empty range is not an error.
		if d.Y == 0 || d.X > d.Y {
			break
		}
		for k := range s.placements {
			if k.Image >= d.X && k.Image <= d.Y {
				s.removePlacement(v.Pages, k)
			}
		}
		// This includes images that had no placements.
		if d.Data {
			for id := range s.images {
				if id >= d.X && id <= d.Y {
					s.deleteIfUnused(id)
				}
			}
		}

	case DeleteFrames:
		s.deleteFrame(v.Pages, d)
	}

	// Their images still had these placements above.
	s.removeOrphans(v.Pages, d.Data)
}

// deleteVisible removes the placements on the screen. With data, it removes
// their images if they have no others.
func (s *Storage) deleteVisible(v View, data bool) {
	for k, p := range s.placements {
		// Virtual ones are never visible, and relative ones are removed with
		// their parents.
		if p.Pin == nil || p.Pin.Garbage {
			continue
		}
		if _, ok := v.Pages.PointFromPin(point.Active, *p.Pin); !ok {
			// It starts in the history, but can end on the screen.
			r, ok := p.Rect(s.images[k.Image], v.Geometry)
			if !ok {
				continue
			}
			if _, ok := v.Pages.PointFromPin(point.Active, r.BottomRight); !ok {
				continue
			}
		}
		s.removePlacement(v.Pages, k)
		if data {
			s.deleteIfUnused(k.Image)
		}
	}
}

func (s *Storage) deleteByID(l *pagelist.List, image, placement uint32, data bool) {
	if placement == 0 {
		s.removePlacementsOf(l, image)
	} else {
		k := PlacementKey{image, PlacementID{External: true, ID: placement}}
		if _, ok := s.placements[k]; !ok {
			// Then the image is kept, too.
			return
		}
		s.removePlacement(l, k)
	}
	if data {
		s.deleteIfUnused(image)
	}
}

func (s *Storage) deleteAt(v View, x, y int, data bool, f func(Placement) bool) {
	target, ok := v.Pages.Pin(point.Active.At(x, y))
	if !ok {
		return
	}
	s.deleteRects(v, data, func(p Placement, r Rect) bool { return r.Contains(target) && f(p) })
}

func (s *Storage) deleteRects(v View, data bool, f func(Placement, Rect) bool) {
	for k, p := range s.placements {
		if r, ok := p.Rect(s.images[k.Image], v.Geometry); ok && f(p, r) {
			s.removePlacement(v.Pages, k)
			if data {
				s.deleteIfUnused(k.Image)
			}
		}
	}
}

// deleteFrame deletes a frame like Kitty. The number is limited to the last
// frame, and 0 is the root frame, for which the next one takes its place. An
// image that has no other frames is only deleted with Data.
func (s *Storage) deleteFrame(l *pagelist.List, d Delete) {
	if d.ImageID == 0 && d.ImageNumber == 0 {
		return
	}
	i := s.Image(d.ImageID, d.ImageNumber)
	if i == nil {
		return
	}
	a := i.Animation
	if a == nil || len(a.Frames) == 0 {
		if d.Data {
			s.removePlacementsOf(l, i.ID)
			s.deleteIfUnused(i.ID)
		}
		return
	}

	number := max(int(min(d.Frame, uint32(a.FrameCount()))), 1)
	removed := 0
	if number == 1 {
		s.ReleaseAnimation(i.Data.Len())
		f := a.Frames[0]
		if f.Pending() {
			i.Data = PendingData(f.PendingLen)
		} else {
			i.Data = Data{bytes: f.Data, shared: f.shared}
		}
		a.RootGap = f.Gap
	} else {
		removed = number - 2
		s.ReleaseAnimation(a.Frames[removed].StorageSize())
	}
	a.Frames = append(a.Frames[:removed:removed], a.Frames[removed+1:]...)

	// The source compares the index in Frames with Current, where 0 is the root
	// frame.
	switch {
	case a.Current > len(a.Frames):
		a.Current = len(a.Frames)
	case removed < a.Current:
		a.Current--
		s.MarkMutated()
		return
	case removed > a.Current:
		s.MarkMutated()
		return
	}
	a.Shown = false
	s.markImageChanged(i)
}

// toRGBA converts an image in place.
func (s *Storage) toRGBA(i *Image) {
	old, ok := i.Data.Bytes()
	if i.Format == RGBA || !ok {
		return
	}
	b := toRGBA(i.Format, old)
	s.totalBytes += len(b) - len(old)
	i.Data, i.Format = Complete(b), RGBA
	s.markImageChanged(i)
}
