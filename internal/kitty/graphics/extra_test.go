package graphics

import (
	"errors"
	"math"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

func TestLimits(t *testing.T) {
	l := AllLimits("/tmp")
	expect(t, l.File && l.TemporaryFile && l.TempDir == "/tmp" && l.SharedMemory && l.Read == nil)

	s := newStorageTest(t, 3)
	expect(t, s.Enabled())
	expectEq(t, s.Limit(), DefaultLimit)
	s.Limits = AllLimits("/x")
	s.add(Image{ID: 1, Data: stars()})
	s.place(1, 1, s.at(0, 0))
	n := s.pins()
	s.SetLimit(s.l, 0)
	expect(t, !s.Enabled())
	expectEq(t, s.TotalBytes(), 0)
	expectEq(t, len(s.Images()), 0)
	expectEq(t, len(s.Placements()), 0)
	expectEq(t, s.pins(), n-1)
	expectEq(t, s.Limits.TempDir, "/x")
	expect(t, s.Limits.File && s.Limits.TemporaryFile && s.Limits.SharedMemory)
	expectEq(t, s.AddImage(s.l, Image{ID: 1, Data: stars()}), ErrNoSpace)
}

func TestReset(t *testing.T) {
	s := newStorageTest(t, 3)
	s.Limits = AllLimits("/x")
	s.SetLimit(s.l, 1000)
	s.add(Image{ID: 1, Data: stars()})
	s.place(1, 0, s.at(0, 0))
	s.NextImageID(true)
	n, dirty := s.pins(), s.Dirty()
	s.Reset(s.l)
	expectEq(t, s.Dirty(), dirty+1)
	expectEq(t, s.Generation(), 0)
	expectEq(t, s.Limit(), 1000)
	expectEq(t, s.Limits.TempDir, "/x")
	expect(t, s.Limits.File && s.Limits.TemporaryFile && s.Limits.SharedMemory)
	expectEq(t, s.TotalBytes(), 0)
	expectEq(t, len(s.Images())+len(s.Placements()), 0)
	expectEq(t, s.pins(), n-1)
	expectEq(t, s.NextImageID(true), math.MaxInt32)

	s.SetDirty(7)
	s.MarkDirty()
	expectEq(t, s.Dirty(), 8)
	s.SetDirty(math.MaxUint64)
	s.MarkDirty()
	expectEq(t, s.Dirty(), 0)
}

func TestNextImageIDExplicit(t *testing.T) {
	s := newStorageTest(t, 3)
	expectEq(t, s.NextImageID(false), 1)
	expectEq(t, s.NextImageID(false), 1)
	s.add(Image{ID: 1})
	s.add(Image{ID: 2})
	expectEq(t, s.NextImageID(false), 3)
	expectEq(t, s.NextImageID(true), math.MaxInt32)
}

// Adding an image replaces the old one with everything that belongs to it, and
// the old size is available to it.
func TestReplaceImage(t *testing.T) {
	s := newStorageTest(t, 5)
	s.limit = 100
	s.add(Image{ID: 1, Data: stars(), placements: 5})
	expectEq(t, s.Images()[1].PlacementCount(), 0)
	s.add(Image{ID: 2})
	n := s.pins()
	s.place(1, 1, s.at(0, 0))
	s.place(2, 1, Placement{Relative: &Relative{Parent: external(1, 1)}})
	s.place(2, 2, Placement{Relative: &Relative{Parent: external(2, 1)}})
	expectEq(t, s.Images()[2].PlacementCount(), 2)
	s.Images()[1].Animation = &Animation{Frames: []Frame{{Data: make([]byte, 36)}}}
	s.totalBytes += 36

	s.add(Image{ID: 1, Data: Complete(make([]byte, 100))})
	expectEq(t, s.TotalBytes(), 100)
	expectEq(t, len(s.Images()), 2)
	expectEq(t, len(s.Placements()), 0)
	expectEq(t, s.Images()[2].PlacementCount(), 0)
	expectEq(t, s.pins(), n)
	expect(t, s.Images()[1].Animation == nil)

	// Too large by itself, or with nothing to remove.
	expectEq(t, s.AddImage(s.l, Image{ID: 3, Data: Complete(make([]byte, 101))}), ErrNoSpace)
	expectEq(t, len(s.Images()), 2)
	_, err := s.AddPendingImage(s.l, Image{ID: 3, Data: PendingData(101)})
	expectEq(t, err, ErrNoSpace)
}

func TestEviction(t *testing.T) {
	s := newStorageTest(t, 5)
	s.limit = 192
	s.add(Image{ID: 1, Data: stars()})
	s.add(Image{ID: 2, Data: stars()})
	s.add(Image{ID: 3, Data: stars(), Transient: true})
	for id := range uint32(3) {
		s.place(id+1, 0, s.at(0, 0))
	}
	// All are used, so the transient one is first, and then the oldest.
	s.add(Image{ID: 4, Data: stars()})
	expect(t, !has(s.Images(), 3))
	s.place(4, 0, s.at(0, 0))
	s.add(Image{ID: 5, Data: stars()})
	expect(t, !has(s.Images(), 1))
	// Only one is not used.
	s.add(Image{ID: 6, Data: stars()})
	expect(t, !has(s.Images(), 5))
	expectEq(t, s.TotalBytes(), 192)

	// Nothing but the one that is kept.
	gen := s.Generation()
	expect(t, !s.evict(s.l, 192, 2))
	expectEq(t, len(s.Images()), 1)
	expect(t, s.Generation() > gen)
	gen = s.Generation()
	expect(t, !s.evict(s.l, 1, 2))
	expectEq(t, s.Generation(), gen)
}

func TestReserveAnimation(t *testing.T) {
	s := newStorageTest(t, 5)
	s.limit = 192
	s.add(Image{ID: 1, Data: stars()})
	s.add(Image{ID: 2, Data: stars()})
	noErr(t, s.ReserveAnimation(s.l, 1, 64))
	expectEq(t, s.TotalBytes(), 192)
	expectEq(t, len(s.Images()), 2)
	// The image itself is not removed.
	noErr(t, s.ReserveAnimation(s.l, 1, 64))
	expect(t, has(s.Images(), 1))
	expect(t, !has(s.Images(), 2))
	expectEq(t, s.ReserveAnimation(s.l, 1, 193), ErrNoSpace)
	expectEq(t, s.ReserveAnimation(s.l, 1, 64), ErrNoSpace)
	s.ReleaseAnimation(128)
	expectEq(t, s.TotalBytes(), 64)

	// More than all other images is needed.
	s.totalBytes = 192
	expectEq(t, s.ReserveAnimation(s.l, 1, 192), ErrNoSpace)
	s.totalBytes = 193
	expectEq(t, s.ReserveAnimation(s.l, 1, 192), ErrNoSpace)
}

func TestPendingFrames(t *testing.T) {
	s := newStorageTest(t, 5)
	p := s.addPending(Image{ID: 1, Width: 1, Height: 1, Format: RGBA, Data: PendingData(4)})
	expect(t, !p.CompleteFrame(s.Storage, 2, make([]byte, 4)))
	i := s.Images()[1]
	i.Animation = &Animation{State: Running, Frames: []Frame{{PendingLen: 4, Gap: 7}, {PendingLen: 4, Gap: 9}}}
	a := i.Animation
	noErr(t, s.ReserveAnimation(s.l, 1, 8))
	s.place(1, 1, s.at(0, 0))
	expectEq(t, i.StorageSize(), 12)
	expectEq(t, a.Duration(), 16)
	expect(t, a.HasPendingFrames())
	s.idleTick(0)

	for _, n := range []uint32{0, 1, 4} {
		expect(t, !p.CompleteFrame(s.Storage, n, make([]byte, 4)))
	}
	expect(t, !p.CompleteFrame(s.Storage, 2, make([]byte, 3)))

	// Only the frame that is displayed changes the image.
	a.Current = 2
	gen, imageGen := s.Generation(), i.Generation
	expect(t, p.CompleteFrame(s.Storage, 2, []byte("abcd")))
	expect(t, s.Generation() > gen)
	expectEq(t, i.Generation, imageGen)
	expect(t, !p.CompleteFrame(s.Storage, 2, []byte("abcd")))
	expect(t, i.RenderData().Pending())
	expectEq(t, i.RenderData().Len(), 4)
	expectEq(t, a.Frames[0].Gap, 7)

	s.idleTick(0)
	expect(t, p.CompleteFrame(s.Storage, 3, []byte("efgh")))
	expect(t, i.Generation > imageGen)
	expect(t, !a.HasPendingFrames())
	expectEq(t, string(must(i.RenderData().Bytes())), "efgh")
	s.idleTick(0) // the image is still pending
	expect(t, p.Complete(s.Storage, []byte("root")))
	expectEq(t, s.tick(0), 9)

	frame := func(n uint32) string {
		b, ok := i.FrameData(n)
		if !ok {
			return "-"
		}
		return string(b)
	}
	for n, want := range []string{"-", "root", "abcd", "efgh", "-"} {
		expectEq(t, frame(uint32(n)), want)
	}
	a.Frames[0] = Frame{PendingLen: 4}
	expectEq(t, frame(2), "-")
	a.Current = 0
	expectEq(t, string(must(i.RenderData().Bytes())), "root")

	// The ticket is only for this image.
	s.add(Image{ID: 1, Data: Complete([]byte("x"))})
	s.Images()[1].Data = PendingData(1)
	expect(t, !p.Complete(s.Storage, []byte("y")))
	q := PendingImage{9, 1}
	expect(t, !q.Complete(s.Storage, nil))
	_, ok := (&Image{Data: Complete([]byte("z"))}).FrameData(2)
	expect(t, !ok)
}

// The nearest frame of all animations is next.
func TestAnimationTickSeveral(t *testing.T) {
	s := newStorageTest(t, 5)
	for id := range uint32(8) {
		s.add(Image{ID: id + 1, Data: Complete([]byte("x"))})
		s.place(id+1, 1, s.at(0, 0))
		s.Images()[id+1].Animation = &Animation{State: Running, RootGap: 50 + id, Frames: []Frame{{Gap: 5}}}
	}
	expectEq(t, s.tick(0), 50)
	expectEq(t, s.tick(50), 1)
	expectEq(t, s.Images()[1].Animation.Current, 1)
	expectEq(t, s.Images()[2].Animation.Current, 0)

	// Nothing overflows.
	s = newStorageTest(t, 5)
	_, a := s.animate(Animation{State: Running, Current: 1}, true)
	expectEq(t, s.tick(math.MaxUint64-10), 10)
	expectEq(t, a.Current, 1)
	s.idleTick(math.MaxUint64)
}

func TestResolveParent(t *testing.T) {
	s := newStorageTest(t, 5)
	resolve := func(child *PlacementKey, image, id uint32) (PlacementKey, error) {
		return s.ResolveParent(s.l, child, image, id)
	}
	fails := func(want error, child *PlacementKey, image, id uint32) {
		t.Helper()
		if _, err := resolve(child, image, id); !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
	}
	fails(ErrParentImageNotFound, nil, 1, 0)
	s.add(Image{ID: 1})
	fails(ErrParentPlacementNotFound, nil, 1, 0)
	fails(ErrParentPlacementNotFound, nil, 1, 1)

	s.place(1, 0, s.at(0, 0))
	k, err := resolve(nil, 1, 0)
	noErr(t, err)
	expectEq(t, k, internal(1, 0))
	s.place(1, 5, s.at(0, 0))
	s.place(1, 3, s.at(0, 0))
	k, _ = resolve(nil, 1, 0)
	expectEq(t, k, external(1, 3))
	k, _ = resolve(nil, 1, 5)
	expectEq(t, k, external(1, 5))

	self := external(1, 3)
	fails(ErrSelfParent, &self, 1, 3)
	s.place(1, 4, Placement{Relative: &Relative{Parent: self}})
	fails(ErrCycle, &self, 1, 4)

	// 4 is the first of a chain.
	for id := uint32(5); id < 12; id++ {
		s.place(1, id, Placement{Relative: &Relative{Parent: external(1, id-1)}})
		_, err := resolve(nil, 1, id)
		if id < 11 {
			noErr(t, err)
		} else {
			expect(t, errors.Is(err, ErrTooDeep))
		}
	}
	_, ok := s.ResolveChain(*s.Placements()[external(1, 11)].Relative)
	expect(t, ok)
	_, ok = s.ResolveChain(Relative{Parent: external(1, 11)})
	expect(t, !ok)
	_, ok = s.ResolveChain(Relative{Parent: external(9, 9)})
	expect(t, !ok)

	s.placements[external(1, 4)] = Placement{Relative: &Relative{Parent: external(9, 9)}}
	fails(ErrAncestorNotFound, nil, 1, 4)

	// A parent whose contents are gone is not found, and what is relative to
	// it is removed.
	s.placements[external(1, 4)] = Placement{Relative: &Relative{Parent: self}}
	s.Placements()[self].Pin.Garbage = true
	fails(ErrParentPlacementNotFound, nil, 1, 3)
	expectEq(t, len(s.Placements()), 1)
}

// Offsets are limited to what fits.
func TestResolveChainSaturates(t *testing.T) {
	s := newStorageTest(t, 5)
	s.add(Image{ID: 1})
	s.place(1, 1, Placement{})
	s.place(1, 2, Placement{Relative: &Relative{external(1, 1), math.MaxInt32, math.MinInt32}})
	c := must(s.ResolveChain(Relative{external(1, 2), 1, -1}))
	expectEq(t, c.H, math.MaxInt32)
	expectEq(t, c.V, math.MinInt32)
}

func TestRemoveOrphansDeletesUnused(t *testing.T) {
	s := newStorageTest(t, 5)
	s.add(Image{ID: 1, Data: stars()})
	s.add(Image{ID: 2, Data: stars()})
	s.place(1, 1, Placement{Relative: &Relative{Parent: external(9, 9)}})
	s.place(2, 1, Placement{})
	expect(t, s.removeOrphans(s.l, true))
	expect(t, !s.removeOrphans(s.l, true))
	expect(t, !has(s.Images(), 1))
	expect(t, has(s.Images(), 2))
	expectEq(t, s.TotalBytes(), 64)
	s.deleteIfUnused(2)
	expect(t, has(s.Images(), 2))
	s.deleteIfUnused(7)
}

func TestEraseHistory(t *testing.T) {
	for _, limit := range []int{-2, -1, 0, 1} {
		s := newStorageTest(t, 3)
		s.add(Image{ID: 1})
		s.add(Image{ID: 2})
		for range 2 {
			s.l.Grow()
		}
		// Two rows of history and the active area.
		for y := range 5 {
			p := s.l.TrackPin(must(s.l.Pin(point.Screen.At(0, y))))
			s.place(1, uint32(y+1), Placement{Pin: p})
		}
		s.place(2, 1, Placement{Relative: &Relative{Parent: external(1, 1)}})
		s.place(2, 2, Placement{})
		gen := s.Generation()

		removed := limit + 1
		switch limit {
		case -1:
			s.EraseHistory(s.l, nil)
			removed = 2
		case -2:
			// Not in the history.
			pt := point.Active.At(0, 9)
			s.EraseHistory(s.l, &pt)
			removed = 0
		default:
			pt := point.History.At(0, limit)
			s.EraseHistory(s.l, &pt)
		}
		for y := range 5 {
			expectEq(t, has(s.Placements(), external(1, uint32(y+1))), y >= removed)
		}
		expectEq(t, has(s.Placements(), external(2, 1)), removed == 0)
		expect(t, has(s.Placements(), external(2, 2)))
		expectEq(t, s.Generation() > gen, removed > 0)
	}

	// Without history nothing happens.
	s := newStorageTest(t, 3)
	s.add(Image{ID: 1})
	s.place(1, 1, s.at(0, 0))
	s.EraseHistory(s.l, nil)
	expectEq(t, len(s.Placements()), 1)
}

func TestRect(t *testing.T) {
	l := pagelist.New(pagelist.Options{Cols: 5, Rows: 5})
	at := func(x, y int) pagelist.Pin { return must(l.Pin(point.Active.At(x, y))) }
	r := Rect{at(1, 1), at(3, 3)}
	for y := range 5 {
		for x := range 5 {
			expectEq(t, r.Contains(at(x, y)), x >= 1 && x <= 3 && y >= 1 && y <= 3)
		}
	}
	expect(t, page.SlowChecks)
}

func TestEdges(t *testing.T) {
	expectEq(t, maxPlacements, 1073741823)

	// Disabling also removes images without data and resets the IDs.
	s := newStorageTest(t, 3)
	s.add(Image{ID: 1})
	s.NextImageID(true)
	s.SetLimit(s.l, 0)
	expectEq(t, len(s.Images()), 0)
	expectEq(t, s.NextImageID(true), math.MaxInt32)

	// The image of a ticket is gone.
	p := PendingImage{1, 1}
	expect(t, !p.CompleteFrame(s.Storage, 2, nil))

	// Exactly as much as there can be.
	s = newStorageTest(t, 3)
	s.limit = 64
	s.add(Image{ID: 1})
	noErr(t, s.ReserveAnimation(s.l, 1, 64))
	s.ReleaseAnimation(64)
	s.add(Image{ID: 2, Data: stars()})
	noErr(t, s.ReserveAnimation(s.l, 1, 64))
	expect(t, !has(s.Images(), 2))

	// The oldest is the one that was added first, not the one with the lowest
	// ID.
	s = newStorageTest(t, 3)
	s.limit = 128
	s.add(Image{ID: 1, Data: stars()})
	s.add(Image{ID: 2, Data: stars()})
	s.add(Image{ID: 1, Data: stars()})
	s.add(Image{ID: 3, Data: stars()})
	expect(t, has(s.Images(), 1))
	expect(t, !has(s.Images(), 2))

	// Images stay when their placements are removed.
	s = newStorageTest(t, 3)
	s.add(Image{ID: 1})
	s.add(Image{ID: 2})
	s.place(1, 1, s.at(0, 0))
	s.place(2, 1, Placement{Relative: &Relative{Parent: external(1, 1)}})
	expect(t, !s.removeOrphans(s.l, true))
	expectEq(t, len(s.Placements()), 2)
	child := external(2, 5)
	k, err := s.ResolveParent(s.l, &child, 2, 1)
	noErr(t, err)
	expectEq(t, k, external(2, 1))
	s.Placements()[external(1, 1)].Pin.Garbage = true
	s.reapGarbage(s.l)
	expectEq(t, len(s.Placements()), 0)
	expectEq(t, len(s.Images()), 2)
}

func TestAnimationTickTimes(t *testing.T) {
	s := newStorageTest(t, 10)
	_, a := s.animate(Animation{State: Running, RootGap: 10, MaxLoops: 1}, true)
	expectEq(t, s.tick(100), 10)
	expectEq(t, s.tick(104), 6)
	expectEq(t, s.tick(110), 40)
	expectEq(t, a.Current, 1)
	expectEq(t, s.tick(120), 30)
	s.idleTick(150)
	expectEq(t, a.Loop, 1)
	s.MarkMutated()
	s.idleTick(151)
	expectEq(t, a.Loop, 1)
}

// An image without a width or a height is not drawn, whatever the other is.
func TestRenderNoPixels(t *testing.T) {
	for _, img := range []Image{{}, {Width: 5}, {Height: 5}} {
		p, err := VirtualRun{Width: 1, Height: 1}.Render(Placement{}, &img, 10, 10)
		noErr(t, err)
		expectEq(t, p, RenderPlacement{})
	}
}

// The response has the ID of an image that is found by its number.
func TestComposeNumber(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,f=24,s=1,v=1,I=7;/wAA")
	r := tm.fails("a=c,I=7,r=2,c=1", "ENOENT: source frame not found")
	expectEq(t, r.ID, 1)
	expectEq(t, r.ImageNumber, 7)
}
