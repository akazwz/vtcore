// Ported from Ghostty src/terminal/kitty/graphics_storage.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

import (
	"errors"
	"math"
	"sync/atomic"

	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// DefaultLimit is the default limit of a storage in bytes.
const DefaultLimit = 320 * 1000 * 1000

// generation is the last stamp. It is shared by all storages, so that a stamp
// alone identifies contents, also across screens and terminals.
var generation atomic.Uint64

// ErrNoSpace means that an image or placement does not fit in the limits.
var ErrNoSpace = errors.New("graphics: out of memory")

// Storage has the images and placements of a screen. Use [NewStorage].
//
// Methods that can remove placements have the list of the screen as a
// parameter, to untrack the pins. It must always be the same.
type Storage struct {
	dirty       uint64
	generation  uint64
	nextImage   uint32
	nextPlacing uint32

	// idle is set if nothing was playing at idleGeneration, so nothing has to
	// be checked until the generation changes: whatever can start an animation
	// changes it, and nothing starts only because time passes.
	idle           bool
	idleGeneration uint64

	images     map[uint32]*Image
	placements map[PlacementKey]Placement

	// loading is the image that comes in chunks, or nil.
	loading *LoadingImage

	// Limits are the ways of transmission that are allowed.
	Limits Limits

	// DecodePNG decodes PNG. If it is nil, PNG is not supported.
	DecodePNG PNGDecoder

	totalBytes, limit int
}

// NewStorage returns an empty storage with the default limit.
func NewStorage() *Storage {
	return &Storage{
		// Programs usually choose low IDs.
		nextImage:  math.MaxInt32,
		images:     map[uint32]*Image{},
		placements: map[PlacementKey]Placement{},
		limit:      DefaultLimit,
	}
}

// Dirty is a counter that changes with everything that can affect how images
// are drawn, also if placements only move. Compare it for equality only.
func (s *Storage) Dirty() uint64 { return s.dirty }

// SetDirty sets the counter. It is only for switching screens, where the one of
// the new screen must differ from the one of the old screen.
func (s *Storage) SetDirty(v uint64) { s.dirty = v }

// Generation is the stamp of the last change of the images and placements. It
// does not change if placements only move. 0 is an unused storage. A stamp
// never occurs twice in the process.
func (s *Storage) Generation() uint64 { return s.generation }

// TotalBytes is the number of bytes of image data.
func (s *Storage) TotalBytes() int { return s.totalBytes }

// Limit is the limit of the number of bytes.
func (s *Storage) Limit() int { return s.limit }

// Enabled reports whether the limit is not 0.
func (s *Storage) Enabled() bool { return s.limit != 0 }

// Images returns the images by ID. It must not be changed.
func (s *Storage) Images() map[uint32]*Image { return s.images }

// Placements returns the placements. It must not be changed.
func (s *Storage) Placements() map[PlacementKey]Placement { return s.placements }

// NextImageCounter returns the internal next implicit image ID counter.
func (s *Storage) NextImageCounter() uint32 { return s.nextImage }

// NextPlacementCounter returns the internal next placement ID counter.
func (s *Storage) NextPlacementCounter() uint32 { return s.nextPlacing }

// SetCounters restores the internal image and placement ID counters.
func (s *Storage) SetCounters(nextImage, nextPlacing uint32) {
	s.nextImage = nextImage
	s.nextPlacing = nextPlacing
}

// Loading returns the in-progress chunked load, or nil.
func (s *Storage) Loading() *LoadingImage { return s.loading }

// SetLoading sets the in-progress chunked load.
func (s *Storage) SetLoading(l *LoadingImage) { s.loading = l }

// RestorePlacement inserts a placement under its exact key if the image exists,
// the key is unused, and the image has room for another placement. It does not
// reap garbage pins.
func (s *Storage) RestorePlacement(key PlacementKey, p Placement) bool {
	img := s.images[key.Image]
	if img == nil {
		return false
	}
	if _, exists := s.placements[key]; exists {
		return false
	}
	if img.placements == maxPlacements {
		return false
	}
	s.placements[key] = p
	img.placements++
	s.MarkMutated()
	return true
}

// Reset removes everything. It keeps the limits, and the counter of [Dirty],
// so that consumers see a change.
func (s *Storage) Reset(l *pagelist.List) {
	old := *s
	s.clearPlacements(l)
	*s = *NewStorage()
	s.dirty, s.Limits, s.DecodePNG, s.limit = old.dirty, old.Limits, old.DecodePNG, old.limit
	s.MarkDirty()
}

// MarkMutated records that images or placements changed. Do not use it if
// placements only move.
func (s *Storage) MarkMutated() {
	s.MarkDirty()
	s.generation = generation.Add(1)
}

// MarkDirty records that placements may have moved.
func (s *Storage) MarkDirty() { s.dirty++ }

// markImageChanged records that what an image displays changed.
func (s *Storage) markImageChanged(i *Image) {
	s.MarkMutated()
	i.Generation = s.generation
}

// SetLimit sets the limit of the number of bytes, and removes images if there
// are too many. 0 disables images.
func (s *Storage) SetLimit(l *pagelist.List, limit int) {
	if limit == 0 {
		old := *s
		s.clearPlacements(l)
		*s = *NewStorage()
		s.Limits, s.DecodePNG = old.Limits, old.DecodePNG
		s.MarkMutated()
	}
	if limit < s.totalBytes {
		s.evict(l, s.totalBytes-limit, 0)
	}
	s.limit = limit
}

// NextImageID returns an ID that is not used and not 0.
func (s *Storage) NextImageID(implicit bool) uint32 {
	// Starting with 1 is what Kitty does.
	id := uint32(1)
	if implicit {
		id = s.nextImage
	}
	for range len(s.images) + 2 {
		if id != 0 && s.images[id] == nil {
			break
		}
		id++
	}
	if id == 0 {
		id = 1
	}
	if implicit {
		s.nextImage = id + 1
	}
	return id
}

// AddImage adds an image. It replaces the one with the same ID, with its
// placements and its animation.
func (s *Storage) AddImage(l *pagelist.List, img Image) error {
	n := img.Data.Len()
	if n > s.limit {
		return ErrNoSpace
	}

	old := s.images[img.ID]
	oldLen := 0
	if old != nil {
		oldLen = old.StorageSize()
	}
	assert(oldLen <= s.totalBytes)

	if total := s.totalBytes - oldLen + n; total > s.limit {
		if !s.evict(l, total-s.limit, img.ID) {
			return ErrNoSpace
		}
	}
	if old != nil {
		s.removePlacementsOf(l, img.ID)
		s.removeOrphans(l, false)
		s.totalBytes -= old.StorageSize()
	}

	img.placements = 0
	s.totalBytes += n
	s.MarkMutated()
	img.Generation = s.generation
	img.Transmission = s.generation
	s.images[img.ID] = &img
	return nil
}

// AddPendingImage adds an image with pending data. It returns a ticket for
// adding the pixels later.
func (s *Storage) AddPendingImage(l *pagelist.List, img Image) (PendingImage, error) {
	assert(img.Data.Pending())
	if err := s.AddImage(l, img); err != nil {
		return PendingImage{}, err
	}
	return PendingImage{img.ID, s.images[img.ID].Transmission}, nil
}

// PendingImage is a ticket for adding the pixels of an image that was added
// before them. It is only valid for that image: if it was removed or replaced,
// nothing happens.
type PendingImage struct {
	ID           uint32
	Transmission uint64
}

func (p PendingImage) image(s *Storage) *Image {
	if i := s.images[p.ID]; i != nil && i.Transmission == p.Transmission {
		return i
	}
	return nil
}

// Complete adds the pixels. It reports false and does nothing if the image is
// gone, not pending, or has another size.
func (p PendingImage) Complete(s *Storage, data []byte) bool {
	i := p.image(s)
	if i == nil || !i.Data.Pending() || len(data) != i.Data.Len() {
		return false
	}
	i.Data = Complete(data)
	s.MarkMutated()
	return true
}

// CompleteFrame adds the pixels of a frame, from 2. It reports false and does
// nothing if the image is gone, or the frame is not pending or has another
// size. The storage draws into data later.
func (p PendingImage) CompleteFrame(s *Storage, number uint32, data []byte) bool {
	i := p.image(s)
	if number < 2 || i == nil || i.Animation == nil ||
		int(number-2) >= len(i.Animation.Frames) {
		return false
	}
	f := &i.Animation.Frames[number-2]
	if !f.Pending() || len(data) != f.PendingLen {
		return false
	}
	*f = Frame{Data: data, Gap: f.Gap}
	if i.Animation.Current == int(number-1) {
		old := i.Generation
		s.markImageChanged(i)
		// The image is the same: a frame being loaded into it still is
		// (completeFrame tells a replaced image by its generation). The
		// source leaves the load to fail.
		if l := s.loading; l != nil && l.frame != nil && l.frame.generation == old &&
			s.Image(l.image.ID, l.image.Number) == i {
			l.frame.generation = i.Generation
		}
	} else {
		s.MarkMutated()
	}
	return true
}

// AddPlacement adds a placement of an image, which must exist. It replaces the
// one with the same ID, unless it is 0. The storage owns the pin, but not if
// there is an error.
func (s *Storage) AddPlacement(l *pagelist.List, image, id uint32, p Placement) error {
	img := s.images[image]
	assert(img != nil)

	// Placements that were removed with the scrollback are only removed here,
	// not when it is trimmed.
	s.reapGarbage(l)

	key := PlacementKey{image, PlacementID{External: true, ID: id}}
	if id == 0 {
		key.ID = PlacementID{ID: s.nextPlacing}
		s.nextPlacing++
	}
	if old, ok := s.placements[key]; ok {
		old.untrack(l)
	} else {
		if img.placements == maxPlacements {
			return ErrNoSpace
		}
		img.placements++
	}
	s.placements[key] = p
	s.MarkMutated()
	return nil
}

// reapGarbage removes placements whose pin is garbage.
func (s *Storage) reapGarbage(l *pagelist.List) {
	s.removeIf(l, func(p *pagelist.Pin) bool { return p.Garbage })
}

// EraseHistory removes the placements in the rows of the history that are about
// to be erased, up to bottom or all. It must be called before they are erased,
// because the pins move then.
func (s *Storage) EraseHistory(l *pagelist.List, bottom *point.Point) {
	rows := l.TotalRows() - l.Rows()
	if rows == 0 {
		return
	}
	limit := rows - 1
	if bottom != nil {
		p, ok := l.Pin(*bottom)
		if !ok {
			return
		}
		pt, ok := l.PointFromPin(point.History, p)
		if !ok {
			return
		}
		limit = pt.Y
	}
	s.removeIf(l, func(p *pagelist.Pin) bool {
		pt, ok := l.PointFromPin(point.History, *p)
		return ok && pt.Y <= limit
	})
}

// removeIf removes placements by their pin, and the ones that are relative to
// them.
func (s *Storage) removeIf(l *pagelist.List, f func(*pagelist.Pin) bool) {
	removed := false
	for k, p := range s.placements {
		if p.Pin != nil && f(p.Pin) {
			s.removePlacement(l, k)
			removed = true
		}
	}
	if removed {
		s.removeOrphans(l, false)
		s.MarkMutated()
	}
}

func (s *Storage) clearPlacements(l *pagelist.List) {
	for _, p := range s.placements {
		p.untrack(l)
	}
	clear(s.placements)
}

func (s *Storage) removePlacementsOf(l *pagelist.List, image uint32) {
	for k := range s.placements {
		if k.Image == image {
			s.removePlacement(l, k)
		}
	}
}

func (s *Storage) removePlacement(l *pagelist.List, k PlacementKey) {
	s.placements[k].untrack(l)
	i := s.images[k.Image]
	assert(i.placements > 0)
	i.placements--
	delete(s.placements, k)
}

// removeOrphans removes placements that are relative to one that is gone, also
// through several others. With deleteUnused it removes their images if they
// have no placements left. It must be called after placements were removed, and
// reports whether it removed any.
func (s *Storage) removeOrphans(l *pagelist.List, deleteUnused bool) bool {
	removedAny := false
	for removed := true; removed; {
		removed = false
		for k, p := range s.placements {
			if p.Relative == nil {
				continue
			}
			if _, ok := s.placements[p.Relative.Parent]; ok {
				continue
			}
			s.removePlacement(l, k)
			removed, removedAny = true, true
			if deleteUnused {
				s.deleteIfUnused(k.Image)
			}
		}
	}
	return removedAny
}

// deleteIfUnused removes an image without placements.
func (s *Storage) deleteIfUnused(image uint32) {
	if i := s.images[image]; i != nil && i.placements == 0 {
		s.totalBytes -= i.StorageSize()
		delete(s.images, image)
	}
}

// parentChainLimit is the maximum number of links from a relative placement to
// the one that it is relative to in the end. Kitty has the same.
const parentChainLimit = 8

// Errors of [Storage.ResolveParent].
var (
	ErrParentImageNotFound     = errors.New("graphics: parent image not found")
	ErrParentPlacementNotFound = errors.New("graphics: parent placement not found")
	ErrSelfParent              = errors.New("graphics: placement is its own parent")
	ErrCycle                   = errors.New("graphics: parents are a cycle")
	ErrTooDeep                 = errors.New("graphics: too many parents")
	ErrAncestorNotFound        = errors.New("graphics: ancestor not found")
)

// ResolveParent returns the placement that a relative placement refers to.
// child is the key of the relative placement, or nil if it has no ID.
func (s *Storage) ResolveParent(l *pagelist.List, child *PlacementKey, image, id uint32) (PlacementKey, error) {
	// A removed parent must not be found.
	s.reapGarbage(l)

	var none PlacementKey
	if s.images[image] == nil {
		return none, ErrParentImageNotFound
	}

	parent := PlacementKey{image, PlacementID{External: true, ID: id}}
	if id > 0 {
		if _, ok := s.placements[parent]; !ok {
			return none, ErrParentPlacementNotFound
		}
	} else {
		// Kitty uses the oldest. The order is not known here, but usually
		// there is only one.
		var ok bool
		if parent, ok = s.preferred(image, func(Placement) bool { return true }); !ok {
			return none, ErrParentPlacementNotFound
		}
	}

	// This has an error of its own, so it is not left to the loop.
	if child != nil && parent == *child {
		return none, ErrSelfParent
	}
	depth := 1
	for key := parent; ; depth++ {
		if child != nil && key == *child {
			return none, ErrCycle
		}
		p, ok := s.placements[key]
		if !ok {
			return none, ErrAncestorNotFound
		}
		if p.Relative == nil {
			return parent, nil
		}
		if depth >= parentChainLimit {
			return none, ErrTooDeep
		}
		key = p.Relative.Parent
	}
}

// preferred returns the preferred placement of an image.
func (s *Storage) preferred(image uint32, f func(Placement) bool) (best PlacementKey, ok bool) {
	for k, p := range s.placements {
		if k.Image == image && f(p) && (!ok || k.ID.preferredOver(best.ID)) {
			best, ok = k, true
		}
	}
	return best, ok
}

// ResolvedChain is what a relative placement is relative to in the end, and the
// sum of the offsets in cells.
type ResolvedChain struct {
	RootKey PlacementKey
	Root    Placement // with a pin, or virtual
	H, V    int32
}

// ResolveChain follows a relative placement. ok is false if the chain is broken
// or too long. The latter can happen if a placement in it was replaced.
func (s *Storage) ResolveChain(r Relative) (_ ResolvedChain, ok bool) {
	c := ResolvedChain{H: r.H, V: r.V}
	key := r.Parent
	for depth := 1; ; depth++ {
		p, ok := s.placements[key]
		if !ok {
			return ResolvedChain{}, false
		}
		if p.Relative == nil {
			c.RootKey, c.Root = key, p
			return c, true
		}
		if depth >= parentChainLimit {
			return ResolvedChain{}, false
		}
		c.H = addSat(c.H, p.Relative.H)
		c.V = addSat(c.V, p.Relative.V)
		key = p.Relative.Parent
	}
}

func addSat(a, b int32) int32 {
	return int32(min(max(int64(a)+int64(b), math.MinInt32), math.MaxInt32))
}

// PlaceholderTarget returns the virtual placement that a placeholder cell
// refers to. If id is 0, it is the preferred one of the image.
func (s *Storage) PlaceholderTarget(image, id uint32) (_ PlacementKey, _ Placement, ok bool) {
	k := PlacementKey{image, PlacementID{External: true, ID: id}}
	if id == 0 {
		if k, ok = s.preferred(image, Placement.Virtual); !ok {
			return PlacementKey{}, Placement{}, false
		}
	}
	p, ok := s.placements[k]
	if !ok || !p.Virtual() {
		return PlacementKey{}, Placement{}, false
	}
	return k, p, true
}

// ImageByID returns an image, or nil.
func (s *Storage) ImageByID(id uint32) *Image { return s.images[id] }

// ImageByNumber returns the newest image with a number, or nil.
func (s *Storage) ImageByNumber(number uint32) *Image {
	var newest *Image
	for _, i := range s.images {
		if i.Number == number && (newest == nil || i.Transmission > newest.Transmission) {
			newest = i
		}
	}
	return newest
}

// Image returns an image by ID, or by number if the ID is 0, or nil.
func (s *Storage) Image(id, number uint32) *Image {
	if id != 0 {
		return s.images[id]
	}
	return s.ImageByNumber(number)
}

// ReserveAnimation reserves bytes for frames of an image. It removes other
// images if there is not enough room. The bytes must be added to the image or
// released.
func (s *Storage) ReserveAnimation(l *pagelist.List, image uint32, n int) error {
	if n > s.limit {
		return ErrNoSpace
	}
	if total := s.totalBytes + n; total > s.limit {
		req := total - s.limit
		// Removing other images is not enough.
		if req > s.limit {
			return ErrNoSpace
		}
		if !s.evict(l, req, image) {
			return ErrNoSpace
		}
	}
	s.totalBytes += n
	return nil
}

// ReleaseAnimation releases bytes of frames.
func (s *Storage) ReleaseAnimation(n int) {
	assert(n <= s.totalBytes)
	s.totalBytes -= n
}

// AnimationTick advances all animations to a time in milliseconds, on any clock
// that does not go back. It returns the time until the next frame. ok is false
// if nothing plays.
func (s *Storage) AnimationTick(now uint64) (delay uint64, ok bool) {
	if s.idle && s.idleGeneration == s.generation {
		return 0, false
	}
	for _, i := range s.images {
		a := i.Animation
		if a == nil || a.State == Stopped || len(a.Frames) == 0 ||
			// Images that are not placed do not play.
			i.placements == 0 ||
			i.Data.Pending() || a.HasPendingFrames() ||
			// No frame can be displayed.
			a.Duration() == 0 ||
			a.MaxLoops > 0 && a.Loop >= a.MaxLoops {
			continue
		}

		// If the time is in the future, the clock was restarted.
		if !a.Shown || a.ShownAt > now {
			a.Shown, a.ShownAt = true, now
		}

		next := satAdd(a.ShownAt, a.Gap(a.Current))
		if now >= next && s.advance(a) {
			a.ShownAt = now
			s.markImageChanged(i)
			next = satAdd(now, a.Gap(a.Current))
		}

		// An animation that stays at a frame has a time in the past. What ends
		// that causes another tick.
		if next > now && (!ok || next-now < delay) {
			delay, ok = next-now, true
		}
	}
	s.idle, s.idleGeneration = !ok, s.generation
	return delay, ok
}

// advance moves to the next frame that is displayed. It advances by only one
// frame, whatever the time is, like Kitty. It reports false if the animation
// stays at the last frame.
func (s *Storage) advance(a *Animation) bool {
	for i := a.Current; ; {
		next := (i + 1) % a.FrameCount()
		if next == 0 {
			if a.State == Loading {
				return false
			}
			a.Loop++
			if a.MaxLoops > 0 && a.Loop >= a.MaxLoops {
				return false
			}
		}
		i = next
		if a.Gap(i) != 0 {
			a.Current = i
			return true
		}
	}
}

func satAdd(a uint64, b uint32) uint64 {
	if a > math.MaxUint64-uint64(b) {
		return math.MaxUint64
	}
	return a + uint64(b)
}

// evict removes images until there are req bytes less, but not the one with the
// ID except, if it is not 0. It reports whether it could. Images that are
// transient or have no placements are removed first, and then the oldest.
func (s *Storage) evict(l *pagelist.List, req int, except uint32) bool {
	assert(req <= s.limit)

	before := len(s.images)
	defer func() {
		if len(s.images) != before {
			s.removeOrphans(l, false)
			s.MarkMutated()
		}
	}()

	for evicted := 0; evicted < req; {
		var best *Image
		for _, i := range s.images {
			if i.ID != except && (best == nil || i.evictBefore(best)) {
				best = i
			}
		}
		if best == nil {
			return false
		}
		s.removePlacementsOf(l, best.ID)
		n := best.StorageSize()
		evicted += n
		s.totalBytes -= n
		delete(s.images, best.ID)
	}
	return true
}

func (i *Image) evictBefore(o *Image) bool {
	if a, b := i.evictPriority(), o.evictPriority(); a != b {
		return a < b
	}
	if i.Transmission != o.Transmission {
		return i.Transmission < o.Transmission
	}
	return i.ID < o.ID
}

func (i *Image) evictPriority() int {
	n := 0
	if !i.Transient {
		n++
	}
	if i.placements > 0 {
		n += 2
	}
	return n
}

// PlacementKey identifies a placement.
type PlacementKey struct {
	Image uint32
	ID    PlacementID
}

// PlacementID is an ID of a program, or one of ours for a placement without.
type PlacementID struct {
	External bool
	ID       uint32
}

// preferredOver is the order if one of several placements has to be used.
func (p PlacementID) preferredOver(o PlacementID) bool {
	if p.External != o.External {
		return p.External
	}
	return p.ID < o.ID
}

// Placement is where an image is drawn. It has a tracked pin, or is relative to
// another placement, or is virtual: its position is that of placeholder cells.
type Placement struct {
	Pin      *pagelist.Pin
	Relative *Relative

	// The offset from the top left of the cell, in pixels.
	OffsetX, OffsetY uint32

	// The part of the image.
	SourceX, SourceY          uint32
	SourceWidth, SourceHeight uint32

	Columns, Rows uint32

	Z int32
}

// Relative is a placement that another one is relative to, and the offset in
// cells.
type Relative struct {
	Parent PlacementKey
	H, V   int32
}

// Virtual reports whether the placement is virtual.
func (p Placement) Virtual() bool { return p.Pin == nil && p.Relative == nil }

func (p Placement) untrack(l *pagelist.List) {
	if p.Pin != nil {
		l.UntrackPin(p.Pin)
	}
}
