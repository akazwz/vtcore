// Ported from Ghostty src/terminal/kitty/graphics_storage.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

import (
	"bytes"
	"math"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

func init() { page.SlowChecks = true }

func expect(t *testing.T, v bool) {
	t.Helper()
	if !v {
		t.Fatal("condition is false")
	}
}

func expectEq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func must[T any](v T, ok bool) T {
	if !ok {
		panic("no result")
	}
	return v
}

// storageTest is a storage and the list of its screen.
type storageTest struct {
	*Storage
	t *testing.T
	l *pagelist.List
}

func newStorageTest(t *testing.T, size int) storageTest {
	return storageTest{NewStorage(), t, pagelist.New(pagelist.Options{Cols: size, Rows: size})}
}

func (s storageTest) add(i Image) {
	s.t.Helper()
	noErr(s.t, s.AddImage(s.l, i))
}

func (s storageTest) addPending(i Image) PendingImage {
	s.t.Helper()
	p, err := s.AddPendingImage(s.l, i)
	noErr(s.t, err)
	return p
}

func (s storageTest) place(image, id uint32, p Placement) {
	s.t.Helper()
	noErr(s.t, s.AddPlacement(s.l, image, id, p))
}

func (s storageTest) at(x, y int) Placement { return Placement{Pin: s.pin(x, y)} }

func (s storageTest) pin(x, y int) *pagelist.Pin {
	return s.l.TrackPin(must(s.l.Pin(point.Active.At(x, y))))
}

func (s storageTest) pins() int { return len(s.l.TrackedPins()) }

func external(image, id uint32) PlacementKey {
	return PlacementKey{image, PlacementID{External: true, ID: id}}
}

func internal(image, id uint32) PlacementKey { return PlacementKey{image, PlacementID{ID: id}} }

func has[K comparable, V any](m map[K]V, k K) bool {
	_, ok := m[k]
	return ok
}

func stars() Data { return Complete(bytes.Repeat([]byte("*"), 64)) }

func (s storageTest) tick(now uint64) uint64 {
	s.t.Helper()
	d, ok := s.AnimationTick(now)
	expect(s.t, ok)
	return d
}

func (s storageTest) idleTick(now uint64) {
	s.t.Helper()
	_, ok := s.AnimationTick(now)
	expect(s.t, !ok)
}

// animate adds an image with one more frame. It is placed if place is set.
func (s storageTest) animate(a Animation, place bool) (*Image, *Animation) {
	s.add(Image{ID: 1, Width: 1, Height: 1, Format: RGBA, Data: Complete([]byte{255, 0, 0, 255})})
	i := s.Images()[1]
	a.Frames = []Frame{{Data: []byte{0, 0, 255, 255}, Gap: 40}}
	i.Animation = &a
	if place {
		s.place(1, 0, s.at(0, 0))
	}
	return i, &a
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: add placement with zero placement id
func TestAddPlacementWithZeroID(t *testing.T) {
	s := newStorageTest(t, 100)
	s.add(Image{ID: 1, Width: 50, Height: 50})
	s.add(Image{ID: 2, Width: 25, Height: 25})
	s.place(1, 0, s.at(25, 25))
	s.place(1, 0, s.at(25, 25))

	expectEq(t, len(s.Placements()), 2)
	expectEq(t, len(s.Images()), 2)

	// verify the placement is what we expect
	expect(t, has(s.Placements(), internal(1, 0)))
	expect(t, has(s.Placements(), internal(1, 1)))
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: replacing placement releases tracked pin
func TestReplacingPlacementReleasesPin(t *testing.T) {
	s := newStorageTest(t, 3)
	s.add(Image{ID: 1})
	tracked := s.pins()
	s.place(1, 1, s.at(1, 1))
	expectEq(t, s.pins(), tracked+1)

	p := s.at(2, 2)
	s.place(1, 1, p)
	expectEq(t, len(s.Placements()), 1)
	expectEq(t, s.pins(), tracked+1)
	expectEq(t, s.Placements()[external(1, 1)].Pin, p.Pin)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: adding placement reclaims garbage placements
func TestAddingPlacementReclaimsGarbage(t *testing.T) {
	s := newStorageTest(t, 3)
	s.add(Image{ID: 1})
	tracked := s.pins()

	old := s.at(0, 0)
	s.place(1, 0, old)
	old.Pin.Garbage = true

	p := s.at(1, 1)
	s.place(1, 0, p)
	expectEq(t, len(s.Placements()), 1)
	expectEq(t, s.pins(), tracked+1)
	expectEq(t, s.Placements()[internal(1, 1)].Pin, p.Pin)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: placement count limit permits replacement
func TestPlacementCountLimit(t *testing.T) {
	s := newStorageTest(t, 3)
	s.add(Image{ID: 1})
	s.place(1, 1, Placement{})
	s.Images()[1].placements = maxPlacements

	s.place(1, 1, Placement{})
	expectEq(t, s.AddPlacement(s.l, 1, 2, Placement{}), ErrNoSpace)
	expectEq(t, len(s.Placements()), 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: generation stamps on image add and replace
func TestGenerationOfImages(t *testing.T) {
	s := newStorageTest(t, 3)

	// Fresh storage has generation zero (never mutated).
	expectEq(t, s.Generation(), 0)

	s.add(Image{ID: 1, Width: 1, Height: 1})
	gen1 := s.Generation()
	expect(t, gen1 > 0)
	expectEq(t, s.ImageByID(1).Generation, gen1)

	// A second image gets a strictly greater stamp.
	s.add(Image{ID: 2, Width: 1, Height: 1})
	gen2 := s.Generation()
	expect(t, gen2 > gen1)
	expectEq(t, s.ImageByID(2).Generation, gen2)

	// Retransmitting the same image ID (identical dimensions) gets a
	// fresh stamp: this is what makes same-sized retransmissions
	// detectable by renderers.
	s.add(Image{ID: 1, Width: 1, Height: 1})
	gen3 := s.Generation()
	expect(t, gen3 > gen2)
	expectEq(t, s.ImageByID(1).Generation, gen3)

	// Image 2 kept its stamp.
	expectEq(t, s.ImageByID(2).Generation, gen2)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: generation bumps when setLimit evicts or disables
func TestGenerationOfSetLimit(t *testing.T) {
	s := newStorageTest(t, 3)
	s.add(Image{ID: 1, Width: 1, Height: 1, Data: Complete([]byte("1234"))})
	genAdd := s.Generation()

	// Lowering the limit evicts the image and must mark a mutation.
	dirtyAdd := s.Dirty()
	s.SetLimit(s.l, 1)
	expect(t, s.Dirty() != dirtyAdd)
	expect(t, s.Generation() > genAdd)
	expectEq(t, len(s.Images()), 0)
	genEvict := s.Generation()

	// Disabling (limit=0) resets the storage and must mark a mutation.
	dirtyEvict := s.Dirty()
	s.SetLimit(s.l, 0)
	expect(t, s.Dirty() != dirtyEvict)
	expect(t, s.Generation() > genEvict)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: imageByNumber returns most recently transmitted
func TestImageByNumber(t *testing.T) {
	s := newStorageTest(t, 3)

	// Two images sharing a number: the newest transmission wins,
	// regardless of insertion order or clock resolution.
	s.add(Image{ID: 1, Number: 7})
	s.add(Image{ID: 2, Number: 7})
	expectEq(t, s.ImageByNumber(7).ID, 2)

	// Retransmit the first: it becomes the newest.
	s.add(Image{ID: 1, Number: 7})
	expectEq(t, s.ImageByNumber(7).ID, 1)

	// Showing another frame of the second doesn't make it the newest.
	s.markImageChanged(s.Images()[2])
	expectEq(t, s.ImageByNumber(7).ID, 1)
	expectEq(t, s.Image(0, 7).ID, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: nextGeneration is unique and monotonic
func TestNextGeneration(t *testing.T) {
	a, b := generation.Add(1), generation.Add(1)
	expect(t, b > a)
	expect(t, a > 0)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: evicts images in priority order
func TestEvictOrder(t *testing.T) {
	s := newStorageTest(t, 3)
	s.limit = 192
	s.add(Image{ID: 1, Data: stars()})
	s.add(Image{ID: 2, Data: stars(), Transient: true})
	s.add(Image{ID: 3, Data: stars(), Transient: true})
	s.place(2, 1, s.at(1, 1))

	gen, dirty := s.Generation(), s.Dirty()
	ok := s.evict(s.l, 96, 0)
	expect(t, s.Dirty() != dirty)
	expect(t, s.Generation() > gen)
	expect(t, ok)

	expectEq(t, len(s.Images()), 1)
	expect(t, !has(s.Images(), 1))
	expect(t, has(s.Images(), 2))
	expect(t, !has(s.Images(), 3))
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: eviction releases placement pins
func TestEvictReleasesPins(t *testing.T) {
	s := newStorageTest(t, 3)
	s.limit = 128
	tracked := s.pins()
	s.add(Image{ID: 1, Data: stars()})
	s.place(1, 1, s.at(0, 0))
	s.add(Image{ID: 2, Data: stars()})
	s.place(2, 1, s.at(1, 1))
	expectEq(t, s.pins(), tracked+2)

	// Showing another frame of the first doesn't make it newer.
	s.markImageChanged(s.Images()[1])

	// Adding a third image evicts the oldest equally-ranked image and its
	// placement. The newer image's placement and tracked pin remain intact.
	s.add(Image{ID: 3, Data: stars()})
	expect(t, !has(s.Images(), 1))
	expect(t, has(s.Images(), 2))
	expect(t, has(s.Images(), 3))
	expectEq(t, len(s.Placements()), 1)
	expect(t, has(s.Placements(), external(2, 1)))
	expectEq(t, s.pins(), tracked+1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: pending image completes once and preserves age
func TestPendingImage(t *testing.T) {
	s := newStorageTest(t, 3)
	s.limit = 16
	p := s.addPending(Image{ID: 1, Number: 7, Width: 2, Height: 2, Format: RGBA, Data: PendingData(16)})
	expectEq(t, s.TotalBytes(), 16)
	expectEq(t, s.ImageByNumber(7).ID, 1)
	expect(t, s.ImageByID(1).Data.Pending())

	s.place(1, 1, s.at(1, 1))
	expectEq(t, len(s.Placements()), 1)

	expect(t, !p.Complete(s.Storage, []byte("short")))

	gen, imageGen, dirty := s.Generation(), s.ImageByID(1).Generation, s.Dirty()
	pixels := bytes.Repeat([]byte("*"), 16)
	expect(t, p.Complete(s.Storage, pixels))
	expect(t, s.Dirty() != dirty)
	expect(t, s.Generation() > gen)
	expectEq(t, s.ImageByID(1).Generation, imageGen)
	expectEq(t, s.TotalBytes(), 16)
	expect(t, bytes.Equal(must(s.ImageByID(1).Data.Bytes()), pixels))

	expect(t, !p.Complete(s.Storage, bytes.Repeat([]byte("!"), 16)))
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: pending completion survives a change of displayed frame
func TestPendingImageAfterFrame(t *testing.T) {
	s := newStorageTest(t, 3)
	p := s.addPending(Image{ID: 1, Width: 1, Height: 1, Format: RGBA, Data: PendingData(4)})

	// Showing another frame stamps a new image generation, but the image
	// is still the same transmission.
	i := s.Images()[1]
	s.markImageChanged(i)
	expect(t, i.Generation != p.Transmission)
	expectEq(t, i.Transmission, p.Transmission)

	expect(t, p.Complete(s.Storage, []byte("rgba")))
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: pending images share exact eviction ordering
func TestPendingImagesEvictOrder(t *testing.T) {
	s := newStorageTest(t, 3)
	s.limit = 192
	s.addPending(Image{ID: 1, Data: PendingData(64)})
	s.addPending(Image{ID: 2, Data: PendingData(64), Transient: true})
	s.add(Image{ID: 3, Data: stars(), Transient: true})
	s.place(2, 1, s.at(1, 1))

	// ID 3 is transient and unused, so one exact-size eviction is enough.
	expect(t, s.evict(s.l, 64, 0))
	expect(t, has(s.Images(), 1))
	expect(t, has(s.Images(), 2))
	expect(t, !has(s.Images(), 3))
	expectEq(t, s.TotalBytes(), 128)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: nextImageId implicit skips in-use ids and zero
func TestNextImageIDImplicit(t *testing.T) {
	s := newStorageTest(t, 3)

	// A client image already sits on the counter's first two values.
	s.add(Image{ID: 2147483647})
	s.add(Image{ID: 2147483648})
	expectEq(t, s.NextImageID(true), 2147483649)
	expectEq(t, s.NextImageID(true), 2147483650)

	// Wrapping skips zero, which means "no ID" protocol-wide.
	s.nextImage = math.MaxUint32
	expectEq(t, s.NextImageID(true), math.MaxUint32)
	expectEq(t, s.NextImageID(true), 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: resolveChain accumulates offsets to the pin root
func TestResolveChainOffsets(t *testing.T) {
	s := newStorageTest(t, 5)
	s.add(Image{ID: 1})
	s.place(1, 1, s.at(1, 1))
	s.place(1, 2, Placement{Relative: &Relative{external(1, 1), 2, 1}})
	s.place(1, 3, Placement{Relative: &Relative{external(1, 2), -1, 4}})

	chain := must(s.ResolveChain(*s.Placements()[external(1, 3)].Relative))
	expectEq(t, chain.RootKey, external(1, 1))
	expect(t, chain.Root.Pin != nil)
	expectEq(t, chain.H, 1)
	expectEq(t, chain.V, 5)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: resolveChain finds virtual roots
func TestResolveChainVirtual(t *testing.T) {
	s := newStorageTest(t, 5)
	s.add(Image{ID: 1})
	s.place(1, 1, Placement{})
	s.place(1, 2, Placement{Relative: &Relative{Parent: external(1, 1), H: 1}})

	chain := must(s.ResolveChain(*s.Placements()[external(1, 2)].Relative))
	expect(t, chain.Root.Virtual())
	expectEq(t, chain.RootKey, external(1, 1))
	expectEq(t, chain.H, 1)
	expectEq(t, chain.V, 0)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: eviction removes orphaned relative placements
func TestEvictRemovesOrphans(t *testing.T) {
	s := newStorageTest(t, 5)
	s.limit = 8

	// Image 1 holds most of the byte budget and has a pin placement.
	s.add(Image{ID: 1, Width: 2, Height: 1, Data: Complete(make([]byte, 6))})
	s.place(1, 1, s.at(1, 1))

	// Image 2's placement is relative to image 1's placement.
	s.add(Image{ID: 2})
	s.place(2, 1, Placement{Relative: &Relative{Parent: external(1, 1)}})

	// Adding image 3 exceeds the limit and evicts image 1 (oldest),
	// removing its placement, which orphans image 2's placement.
	s.add(Image{ID: 3, Width: 2, Height: 1, Data: Complete(make([]byte, 6))})
	expect(t, s.ImageByID(1) == nil)
	expectEq(t, len(s.Placements()), 0)
	expect(t, s.ImageByID(2) != nil)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: placeholderTarget lookup
func TestPlaceholderTarget(t *testing.T) {
	s := newStorageTest(t, 5)
	s.add(Image{ID: 1})
	s.place(1, 5, Placement{})
	target := func(image, id uint32) (PlacementKey, bool) {
		k, p, ok := s.PlaceholderTarget(image, id)
		expect(t, !ok || p.Virtual())
		return k, ok
	}

	// Exact external ID match.
	expectEq(t, must(target(1, 5)), external(1, 5))

	// Zero placement ID falls back to the image's virtual placement.
	expectEq(t, must(target(1, 0)), external(1, 5))

	_, ok := target(1, 9)
	expect(t, !ok)
	_, ok = target(2, 0)
	expect(t, !ok)

	// A non-virtual placement can't be targeted, even by its exact ID.
	s.place(1, 7, s.at(0, 0))
	_, ok = target(1, 7)
	expect(t, !ok)

	// With multiple virtual placements, the zero-ID fallback picks
	// deterministically by PlacementId.preferredOver: lowest external.
	s.place(1, 3, Placement{})
	expectEq(t, must(target(1, 0)), external(1, 3))
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: animation tick advances and schedules
func TestAnimationTick(t *testing.T) {
	s := newStorageTest(t, 10)
	i, a := s.animate(Animation{State: Running}, false)

	// Without a placement the animation doesn't advance (our
	// approximation of Kitty's visibility gate).
	s.idleTick(0)
	expectEq(t, a.Current, 0)

	s.place(1, 0, s.at(0, 0))
	gen1, dirty := i.Generation, s.Dirty()

	// First tick: the gapless root frame is due immediately and is
	// skipped over to frame 2, which is due again in its 40ms gap.
	expectEq(t, s.tick(0), 40)
	expectEq(t, a.Current, 1)
	expect(t, i.Generation > gen1)
	expect(t, s.Dirty() != dirty)

	// Nothing due yet: no advance, and the delay counts down.
	gen2 := i.Generation
	expectEq(t, s.tick(10), 30)
	expectEq(t, i.Generation, gen2)

	// Wrapping is fine with an infinite loop budget: the gapless
	// root is skipped and frame 2 is shown again.
	expectEq(t, s.tick(40), 40)
	expectEq(t, a.Current, 1)
	expectEq(t, a.Loop, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: animation tick loading state parks on last frame
func TestAnimationTickLoading(t *testing.T) {
	s := newStorageTest(t, 10)
	_, a := s.animate(Animation{State: Loading}, true)

	// Reach the last frame, then park: no wakeup is scheduled while
	// waiting for more frames and the loop counter stays untouched.
	expectEq(t, s.tick(0), 40)
	expectEq(t, a.Current, 1)
	s.idleTick(100)
	expectEq(t, a.Current, 1)
	expectEq(t, a.Loop, 0)

	// A new frame arriving resumes playback. The real frame command
	// calls markMutated, so we do the same by hand.
	a.Frames = append(a.Frames, Frame{Data: []byte{0, 255, 0, 255}, Gap: 25})
	s.MarkMutated()
	expectEq(t, s.tick(150), 25)
	expectEq(t, a.Current, 2)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: animation tick exhausts loop budget
func TestAnimationTickLoops(t *testing.T) {
	s := newStorageTest(t, 10)
	_, a := s.animate(Animation{State: Running, RootGap: 10, MaxLoops: 1}, true)

	// Root shows for 10ms, frame 2 for 40ms, then the wrap exhausts
	// the budget and playback freezes on the last frame for good.
	expectEq(t, s.tick(0), 10)
	expectEq(t, a.Current, 0)
	expectEq(t, s.tick(10), 40)
	expectEq(t, a.Current, 1)
	s.idleTick(50)
	expectEq(t, a.Current, 1)
	s.idleTick(500)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: animation tick ignores ineligible animations
func TestAnimationTickIneligible(t *testing.T) {
	s := newStorageTest(t, 10)
	_, a := s.animate(Animation{}, true)

	// Stopped (the default) never advances.
	s.idleTick(0)

	// An all-gapless animation can never advance either. The real
	// a=a command calls markMutated, so we do the same by hand.
	a.State = Running
	a.Frames[0].Gap = 0
	s.MarkMutated()
	s.idleTick(0)
	expectEq(t, a.Current, 0)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: animation tick skips the walk while idle
func TestAnimationTickIdle(t *testing.T) {
	s := newStorageTest(t, 10)
	_, a := s.animate(Animation{}, true)

	// Nothing can play, so the tick records the current generation.
	s.idleTick(0)
	expect(t, s.idle)
	expectEq(t, s.idleGeneration, s.Generation())

	// Changing the state directly, without markMutated, leaves the
	// generation alone. The next tick returns early and doesn't see
	// the change, which proves it skipped the walk.
	a.State = Running
	s.idleTick(10)
	expectEq(t, a.Current, 0)

	// Once the change is recorded, the tick looks again and plays.
	s.MarkMutated()
	expectEq(t, s.tick(20), 40)
	expectEq(t, a.Current, 1)
	expect(t, !s.idle)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: animation tick re-anchors a restarted clock
func TestAnimationTickClock(t *testing.T) {
	s := newStorageTest(t, 10)
	_, a := s.animate(Animation{State: Running, Current: 1, Shown: true, ShownAt: 1000}, true)

	// A timestamp in the future relative to now means the caller's
	// clock restarted; the animation must not stall until the old
	// timestamp comes around again.
	expectEq(t, s.tick(5), 40)
	expect(t, a.Shown)
	expectEq(t, a.ShownAt, 5)
}
