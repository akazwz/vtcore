package graphics

import (
	"math"
	"testing"

	"github.com/akazwz/vtcore/internal/point"
)

// three returns a terminal with images 1 to 3, and placements of some of them.
func three(t *testing.T, placed ...uint32) (*term, int) {
	tm := newTerm(t, 3, 3)
	pins := tm.pins()
	for id := range uint32(3) {
		tm.add(Image{ID: id + 1})
	}
	for _, id := range placed {
		tm.place(id, 1, tm.at(1, 1))
	}
	return tm, pins
}

// after checks the state after a deletion.
func (t *term) after(images, placements, pins int) {
	t.t.Helper()
	t.counts(images, placements)
	expectEq(t.t, t.pins(), pins+placements)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete all visible placements and matching images
func TestDeleteAllAndImages(t *testing.T) {
	tm, pins := three(t, 1, 2)
	expect(t, tm.del(Delete{Data: true}))
	tm.after(1, 0, pins)
	expect(t, has(tm.images, 3))
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete all placements and images preserves limit
func TestDeleteAllKeepsLimit(t *testing.T) {
	tm, pins := three(t, 1, 2)
	tm.limit = 5000
	expect(t, tm.del(Delete{Data: true}))
	tm.after(1, 0, pins)
	expect(t, has(tm.images, 3))
	expectEq(t, tm.limit, 5000)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete all visible placements preserves scrollback
func TestDeleteAllKeepsScrollback(t *testing.T) {
	tm := newTermPx(t, 2, 2, 2, 2)
	tm.add(Image{ID: 1, Width: 1, Height: 1})
	tm.place(1, 1, tm.at(0, 0))
	tm.scrollUp(1)
	expect(t, !okOf(tm.l.PointFromPin(point.Active, *tm.placed(1, 1).Pin)))
	tm.place(1, 2, tm.at(0, 0))
	expect(t, tm.del(Delete{Data: true}))
	tm.counts(1, 1)
	tm.placed(1, 1)
}

func okOf[T any](_ T, ok bool) bool { return ok }

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete all includes placements spanning into active area
func TestDeleteAllSpanning(t *testing.T) {
	tm := newTermPx(t, 2, 2, 2, 2)
	tm.add(Image{ID: 1, Width: 1, Height: 2})
	tm.place(1, 1, tm.at(0, 0))
	tm.scrollUp(1)
	p := tm.placed(1, 1)
	expect(t, !okOf(tm.l.PointFromPin(point.Active, *p.Pin)))
	r := must(p.Rect(tm.images[1], tm.size))
	expect(t, okOf(tm.l.PointFromPin(point.Active, r.BottomRight)))
	expect(t, tm.del(Delete{Data: true}))
	tm.counts(0, 0)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete all placements
func TestDeleteAll(t *testing.T) {
	tm, pins := three(t, 1, 2)
	expect(t, tm.del(Delete{}))
	tm.after(3, 0, pins)
}

func byID(image, placement uint32, data bool) Delete {
	return Delete{What: DeleteByID, Identifiers: Identifiers{ImageID: image, PlacementID: placement}, Data: data}
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete all placements by image id
func TestDeleteImagePlacements(t *testing.T) {
	tm, pins := three(t, 1, 2)
	expect(t, tm.del(byID(2, 0, false)))
	tm.after(3, 1, pins)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete all placements by image id and unused images
func TestDeleteImage(t *testing.T) {
	tm, pins := three(t, 1, 2)
	expect(t, tm.del(byID(2, 0, true)))
	tm.after(2, 1, pins)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete placement by specific id
func TestDeletePlacement(t *testing.T) {
	tm, pins := three(t, 1, 2)
	tm.place(1, 2, tm.at(1, 1))
	expect(t, tm.del(byID(1, 2, true)))
	tm.after(3, 2, pins)
	expect(t, !has(tm.placements, external(1, 2)))
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: uppercase id delete preserves image when placement does not match
func TestDeletePlacementNoMatch(t *testing.T) {
	tm := newTerm(t, 3, 3)
	tm.add(Image{ID: 1})
	expect(t, !tm.del(byID(1, 7, true)))
	tm.counts(1, 0)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: uppercase id delete frees image after placement matches
func TestDeleteLastPlacement(t *testing.T) {
	tm := newTerm(t, 3, 3)
	pins := tm.pins()
	tm.add(Image{ID: 1})
	tm.place(1, 9, tm.at(1, 1))
	expect(t, tm.del(byID(1, 9, true)))
	tm.after(0, 0, pins)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: uppercase id delete without placement frees unplaced image
func TestDeleteUnplaced(t *testing.T) {
	tm := newTerm(t, 3, 3)
	tm.add(Image{ID: 1})
	expect(t, tm.del(byID(1, 0, true)))
	tm.counts(0, 0)
}

// large has placements at (0, 0) and (25, 25) with 50 by 50 cells, and an image
// without placements.
func large(t *testing.T) (*term, int) {
	tm := newTermPx(t, 100, 100, 100, 100)
	pins := tm.pins()
	tm.add(Image{ID: 1, Width: 50, Height: 50})
	tm.add(Image{ID: 2, Width: 25, Height: 25})
	tm.place(1, 1, tm.at(0, 0))
	tm.place(1, 2, tm.at(25, 25))
	return tm, pins
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete intersecting cursor
func TestDeleteCursor(t *testing.T) {
	tm, pins := large(t)
	tm.x, tm.y = 12, 12
	expect(t, tm.del(Delete{What: DeleteAtCursor}))
	tm.after(2, 1, pins)
	tm.placed(1, 2)
}

// sideBySide has placements at columns 0 and 20 with 10 by 10 cells.
func sideBySide(t *testing.T) *term {
	tm := newTermPx(t, 100, 100, 100, 100)
	tm.add(Image{ID: 1, Width: 10, Height: 10})
	tm.place(1, 1, tm.at(0, 0))
	tm.place(1, 2, tm.at(20, 0))
	return tm
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete intersecting cursor checks interior row column
func TestDeleteCursorInterior(t *testing.T) {
	tm := sideBySide(t)
	tm.x, tm.y = 21, 5
	expect(t, tm.del(Delete{What: DeleteAtCursor}))
	tm.counts(1, 1)
	tm.placed(1, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete intersecting cell checks interior row column
func TestDeleteCellInterior(t *testing.T) {
	tm := sideBySide(t)
	expect(t, tm.del(Delete{What: DeleteAtCell, X: 22, Y: 6}))
	tm.counts(1, 1)
	tm.placed(1, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete intersecting cursor plus unused
func TestDeleteCursorUnused(t *testing.T) {
	tm, pins := large(t)
	tm.x, tm.y = 12, 12
	expect(t, tm.del(Delete{What: DeleteAtCursor, Data: true}))
	tm.after(2, 1, pins)
	tm.placed(1, 2)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete intersecting cursor hits multiple
func TestDeleteCursorMultiple(t *testing.T) {
	tm, pins := large(t)
	tm.x, tm.y = 26, 26
	expect(t, tm.del(Delete{What: DeleteAtCursor, Data: true}))
	tm.after(1, 0, pins)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete by column
func TestDeleteColumn(t *testing.T) {
	tm, pins := large(t)
	expect(t, tm.del(Delete{What: DeleteColumn, X: 60}))
	tm.after(2, 1, pins)
	tm.placed(1, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete by column 1x1
func TestDeleteColumn1x1(t *testing.T) {
	tm := newTermPx(t, 100, 100, 100, 100)
	tm.add(Image{ID: 1, Width: 1, Height: 1})
	for i := range 3 {
		tm.place(1, uint32(i+1), tm.at(i, 0))
	}
	expect(t, tm.del(Delete{What: DeleteColumn, X: 2}))
	tm.counts(1, 2)
	tm.placed(1, 1)
	tm.placed(1, 3)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete by row
func TestDeleteRow(t *testing.T) {
	tm, pins := large(t)
	expect(t, tm.del(Delete{What: DeleteRow, Y: 60}))
	tm.after(2, 1, pins)
	tm.placed(1, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete by row 1x1
func TestDeleteRow1x1(t *testing.T) {
	tm := newTermPx(t, 100, 100, 100, 100)
	tm.add(Image{ID: 1, Width: 1, Height: 1})
	for i := range 3 {
		tm.place(1, uint32(i+1), tm.at(0, i))
	}
	expect(t, tm.del(Delete{What: DeleteRow, Y: 2}))
	tm.counts(1, 2)
	tm.placed(1, 1)
	tm.placed(1, 3)
}

func inRange(first, last uint32, data bool) Delete {
	return Delete{What: DeleteRange, X: first, Y: last, Data: data}
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete images by range 1
func TestDeleteImages1(t *testing.T) {
	tm, pins := three(t, 1, 2)
	expect(t, tm.del(inRange(1, 2, false)))
	tm.after(3, 0, pins)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete images by range 2
func TestDeleteImages2(t *testing.T) {
	tm, pins := three(t, 1, 2)
	expect(t, tm.del(inRange(1, 2, true)))
	tm.after(1, 0, pins)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete images by range 3
func TestDeleteImages3(t *testing.T) {
	tm, pins := three(t, 1, 2, 3)
	expect(t, tm.del(inRange(2, 2, false)))
	tm.after(3, 2, pins)
	tm.placed(1, 1)
	tm.placed(3, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete images by range 4
func TestDeleteImages4(t *testing.T) {
	tm, pins := three(t, 1, 2, 3)
	expect(t, tm.del(inRange(2, 2, true)))
	tm.after(2, 2, pins)
	tm.placed(1, 1)
	tm.placed(3, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: uppercase range deletes unplaced image data
func TestDeleteImagesUnplaced(t *testing.T) {
	tm, _ := three(t)
	expect(t, tm.del(inRange(0, 2, true)))
	tm.counts(1, 0)
	expect(t, has(tm.images, 3))
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: delete images by empty range
func TestDeleteImagesEmpty(t *testing.T) {
	tm := newTerm(t, 3, 3)
	pins := tm.pins()
	for id := range uint32(2) {
		tm.add(Image{ID: id + 1})
		tm.place(id+1, 1, tm.at(1, 1))
	}
	expect(t, !tm.del(inRange(5, 4, true)))
	expect(t, !tm.del(inRange(5, 0, true)))
	expect(t, !tm.del(inRange(0, 0, true)))
	tm.after(2, 2, pins)
}

// The terminal erases the display with ClearScreen.
//
// zig-pending: terminal/kitty/graphics_storage.zig: storage: erase display preserves scrollback and reclaims unplaced images
func TestClearScreen(t *testing.T) {
	tm := newTermPx(t, 2, 2, 2, 2)
	tm.add(Image{ID: 1, Width: 1, Height: 1})
	tm.place(1, 1, tm.at(0, 0))
	tm.scrollUp(1)
	tm.add(Image{ID: 2, Width: 1, Height: 1})
	tm.place(2, 1, tm.at(0, 0))
	tm.add(Image{ID: 3, Width: 1, Height: 1})
	expect(t, tm.changes(func() { tm.ClearScreen(tm.View()) }))
	tm.counts(1, 1)
	tm.placed(1, 1)
	expect(t, has(tm.images, 1))
	expect(t, !tm.changes(func() { tm.ClearScreen(tm.View()) }))
}

// The terminal erases the scrollback with EraseHistory.
//
// zig-pending: terminal/kitty/graphics_storage.zig: storage: erase scrollback removes placements in history
func TestEraseScrollback(t *testing.T) {
	tm := newTermPx(t, 2, 2, 2, 2)
	tm.add(Image{ID: 1, Width: 1, Height: 1})
	tm.place(1, 1, tm.at(0, 0))
	tm.scrollUp(1)
	tm.add(Image{ID: 2, Width: 1, Height: 1})
	tm.place(2, 1, tm.at(0, 0))
	tm.EraseHistory(tm.l, nil)
	tm.l.EraseHistory(nil)
	tm.counts(2, 1)
	tm.placed(2, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: partial history erase keeps later history placements
func TestErasePartialHistory(t *testing.T) {
	tm := newTermPx(t, 2, 2, 2, 2)
	for i := range 2 {
		id := uint32(i + 1)
		tm.add(Image{ID: id, Width: 1, Height: 1})
		tm.place(id, 1, tm.at(0, i))
	}
	tm.scrollUp(2)
	bottom := point.History.At(0, 0)
	tm.EraseHistory(tm.l, &bottom)
	tm.l.EraseHistory(&bottom)
	tm.counts(2, 1)
	expectEq(t, tm.where(point.History, 2, 1), point.History.At(0, 0))
}

func sizeOf(t *testing.T, tm *term, p Placement, w, h uint32, wantW, wantH uint32) {
	t.Helper()
	gw, gh := p.PixelSize(&Image{Width: w, Height: h}, tm.size)
	expectEq(t, gw, wantW)
	expectEq(t, gh, wantH)
}

func gridOf(t *testing.T, tm *term, p Placement, w, h uint32, cols, rows uint32) {
	t.Helper()
	c, r := p.GridSize(&Image{Width: w, Height: h}, tm.size)
	expectEq(t, c, cols)
	expectEq(t, r, rows)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: cell offsets stay within explicit destination rectangle
func TestCellOffsets(t *testing.T) {
	tm := newTermPx(t, 5, 5, 50, 100)
	p := Placement{OffsetX: 3, OffsetY: 4, Columns: 2, Rows: 1}
	sizeOf(t, tm, p, 4, 3, 17, 16)
	gridOf(t, tm, p, 4, 3, 2, 1)
}

const big = math.MaxUint32

// zig-pending: terminal/kitty/graphics_storage.zig: storage: cell offsets clamp to cell bounds
func TestCellOffsetsClamp(t *testing.T) {
	tm := newTermPx(t, 5, 5, 50, 100)
	p := Placement{OffsetX: big, OffsetY: big, Columns: 1, Rows: 1}
	x, y := p.CellOffset(tm.size)
	expectEq(t, x, 9)
	expectEq(t, y, 19)
	sizeOf(t, tm, p, 1, 1, 1, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: aspect ratio calculation when only columns or rows specified
func TestAspectRatio(t *testing.T) {
	tm := newTermPx(t, 100, 100, 1000, 2000)
	sizeOf(t, tm, Placement{Columns: 10}, 16, 9, 100, 56)
	sizeOf(t, tm, Placement{Rows: 5}, 16, 9, 178, 100)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: default source rectangle is intersected before sizing
func TestSourceRectDefault(t *testing.T) {
	sizeOf(t, newTerm(t, 5, 5), Placement{SourceX: 3, SourceY: 1}, 4, 3, 1, 2)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: explicit source rectangle is intersected before sizing
func TestSourceRectExplicit(t *testing.T) {
	tm := newTermPx(t, 10, 10, 100, 100)
	p := Placement{SourceX: 8, SourceY: 7, SourceWidth: 8, SourceHeight: 8, Columns: 2}
	sizeOf(t, tm, p, 10, 10, 20, 30)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: placement geometry handles untrusted dimensions
func TestGeometryUntrusted(t *testing.T) {
	tm := newTermPx(t, 2, 2, big, big)
	sizeOf(t, tm, Placement{Columns: 3, Rows: 3}, 1, 1, big, big)
	sizeOf(t, tm, Placement{Columns: 3, SourceHeight: big}, 1, 1, big, big)
	sizeOf(t, tm, Placement{Rows: 3, SourceWidth: big}, 1, 1, big, big)

	tm.size.Width, tm.size.Height = 2, 2
	gridOf(t, tm, Placement{OffsetX: big, OffsetY: big}, 1, 1, 1, 1)

	img := &Image{Width: 1, Height: 1}
	pin := tm.pin(0, 0)
	r := must(Placement{Pin: pin, Columns: big, Rows: 1}.Rect(img, tm.size))
	expectEq(t, r.BottomRight.X, 1)

	pin.Garbage = true
	expect(t, !okOf(Placement{Pin: pin, Columns: 1, Rows: 1}.Rect(img, tm.size)))
	pin.Garbage = false

	tm.size.Width, tm.size.Height = 0, 0
	p := Placement{Pin: pin, Columns: 1}
	gridOf(t, tm, p, 1, 1, 0, 0)
	expect(t, !okOf(p.Rect(img, tm.size)))
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: generation bumps on placement and delete
func TestGenerationPlacement(t *testing.T) {
	tm := newTerm(t, 3, 3)
	tm.add(Image{ID: 1})
	expect(t, tm.changes(func() { tm.place(1, 1, tm.at(1, 1)) }))
	g := tm.generation
	expect(t, tm.del(byID(1, 0, false)))
	expect(t, tm.generation > g)
	// The image itself did not change.
	expect(t, tm.images[1].Generation < g)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: no-op delete does not mark a mutation
func TestDeleteNothing(t *testing.T) {
	tm := newTerm(t, 3, 3)
	expect(t, !tm.del(Delete{Data: true}))
	expectEq(t, tm.dirty, 0)
	expectEq(t, tm.generation, 0)
	tm.add(Image{ID: 1})
	tm.place(1, 1, tm.at(1, 1))
	expect(t, !tm.del(byID(42, 0, false)))
	g := tm.generation
	expect(t, tm.del(byID(1, 0, false)))
	expect(t, tm.generation > g)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: nextImageId number matches Kitty get_free_client_id
func TestNextImageIDNumber(t *testing.T) {
	tm := newTerm(t, 3, 3)
	expectEq(t, tm.NextImageID(false), 1)
	for id := range uint32(3) {
		tm.add(Image{ID: id + 1})
	}
	expectEq(t, tm.NextImageID(false), 4)
	tm.add(Image{ID: 100})
	tm.del(byID(2, 0, true))
	expectEq(t, tm.NextImageID(false), 2)
	tm.del(byID(1, 0, true))
	expectEq(t, tm.NextImageID(false), 1)
}

// marginTerm has cells of 10 by 10 pixels and an image.
func marginTerm(t *testing.T, width, height uint32, p Placement, x, y int) *term {
	tm := newTermPx(t, 10, 6, 100, 60)
	tm.add(Image{ID: 1, Width: width, Height: height})
	p.Pin = tm.pin(x, y)
	tm.place(1, 1, p)
	return tm
}

// source checks the part of the source.
func (t *term) source(y, height uint32) {
	t.t.Helper()
	p := t.placed(1, 1)
	expectEq(t.t, p.SourceY, y)
	expectEq(t.t, p.SourceHeight, height)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: scroll margins placement inside region scrolls and clips at top
func TestMarginsTop(t *testing.T) {
	tm := marginTerm(t, 10, 20, Placement{}, 0, 2)
	tm.margins(2, 5)
	tm.y = 4
	tm.Index()
	tm.isAt(1, 1, 0, 1)
	tm.Index()
	tm.isAt(1, 1, 0, 1)
	tm.source(10, 10)
	tm.Index()
	tm.counts(1, 0)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: scroll margins placement straddling region does not move
func TestMarginsStraddling(t *testing.T) {
	tm := marginTerm(t, 10, 30, Placement{}, 0, 0)
	tm.margins(1, 2)
	tm.y = 1
	tm.Index()
	tm.isAt(1, 1, 0, 0)
	tm.source(0, 0)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: scroll margins placement below region does not move
func TestMarginsBelow(t *testing.T) {
	tm := marginTerm(t, 10, 10, Placement{}, 0, 5)
	tm.margins(1, 4)
	tm.y = 3
	tm.Index()
	tm.Index()
	tm.isAt(1, 1, 0, 5)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: scroll margins reverse index clips at bottom
func TestMarginsReverse(t *testing.T) {
	tm := marginTerm(t, 10, 20, Placement{}, 0, 3)
	tm.margins(2, 5)
	tm.y = 1
	tm.reverseIndex()
	tm.isAt(1, 1, 0, 4)
	tm.source(0, 10)
	tm.reverseIndex()
	tm.counts(1, 0)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: scroll margins scaled placement clips proportionally
func TestMarginsScaled(t *testing.T) {
	tm := marginTerm(t, 10, 40, Placement{Columns: 1, Rows: 2}, 0, 1)
	tm.margins(2, 3)
	tm.y = 2
	tm.Index()
	tm.isAt(1, 1, 0, 1)
	tm.source(20, 20)
	expectEq(t, tm.placed(1, 1).Rows, 1)
	expectEq(t, tm.placed(1, 1).Columns, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: scroll margins left/right margins respect columns
func TestMarginsColumns(t *testing.T) {
	tm := marginTerm(t, 10, 10, Placement{}, 0, 2)
	tm.place(1, 2, tm.at(2, 2))
	tm.region.Left, tm.region.Right = 1, 7
	tm.scrollUp(1)
	tm.isAt(1, 1, 0, 2)
	tm.isAt(1, 2, 2, 1)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: scroll without margins moves placement into scrollback
func TestNoMargins(t *testing.T) {
	tm := marginTerm(t, 10, 20, Placement{}, 0, 0)
	tm.y = 5
	tm.Index()
	expect(t, !okOf(tm.l.PointFromPin(point.Active, *tm.placed(1, 1).Pin)))
	expectEq(t, tm.where(point.Screen, 1, 1), point.Screen.At(0, 0))
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: scroll margins large scroll deletes inside placement
func TestMarginsLargeScroll(t *testing.T) {
	tm := marginTerm(t, 10, 10, Placement{}, 0, 2)
	tm.margins(2, 5)
	tm.scrollUp(10)
	tm.counts(1, 0)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: scroll margins straddling placement pin inside region restored
func TestMarginsStraddlingInside(t *testing.T) {
	tm := marginTerm(t, 10, 20, Placement{}, 0, 4)
	tm.margins(2, 5)
	tm.y = 4
	tm.Index()
	tm.isAt(1, 1, 0, 4)
	tm.source(0, 0)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: scroll margins multi-line scroll up with scrollback
func TestMarginsScrollback(t *testing.T) {
	tm := marginTerm(t, 10, 10, Placement{}, 0, 2)
	tm.margins(1, 4)
	tm.scrollUp(2)
	tm.isAt(1, 1, 0, 0)
	tm.scrollUp(2)
	tm.counts(1, 0)
}

// The rest is not from Ghostty.

func TestDeleteMore(t *testing.T) {
	tm, _ := large(t)
	for _, d := range []Delete{
		{What: DeleteAtCell, X: 0, Y: 1}, {What: DeleteAtCell, X: 1, Y: 0}, {What: DeleteAtCell, X: 101, Y: 1},
		{What: DeleteAtCell, X: 1, Y: 101}, {What: DeleteAtCell, X: big, Y: big}, {What: DeleteColumn},
		{What: DeleteColumn, X: big}, {What: DeleteRow}, {What: DeleteRow, Y: 101}, {What: DeleteRow, Y: big},
		{What: DeleteColumn, X: 76}, {What: DeleteRow, Y: 76}, {What: DeleteZ, Z: 1},
		{What: DeleteAtCellAndZ, X: 1, Y: 1, Z: 1}, {What: DeleteNewest, Identifiers: Identifiers{ImageNumber: 7}},
	} {
		if tm.del(d) {
			t.Fatal(d)
		}
	}
	expect(t, tm.del(Delete{What: DeleteRow, Y: 26}))
	tm.counts(2, 0)
	tm, _ = large(t)
	expect(t, tm.del(Delete{What: DeleteColumn, X: 1}))
	tm.placed(1, 2)
	tm, _ = large(t)
	expect(t, tm.del(Delete{What: DeleteColumn, X: 75}))
	tm.placed(1, 1)
	expect(t, tm.del(Delete{What: DeleteRow, Y: 1, Data: true}))
	tm.counts(1, 0)
}

func TestDeleteZ(t *testing.T) {
	tm := newTermPx(t, 10, 10, 10, 10)
	tm.add(Image{ID: 1, Width: 1, Height: 1})
	tm.add(Image{ID: 2, Width: 1, Height: 1})
	for i, z := range []int32{-1, 5, 5} {
		p := tm.at(i, 0)
		p.Z = z
		tm.place(1, uint32(i+1), p)
	}
	tm.place(1, 4, Placement{Z: 5})
	tm.place(2, 1, Placement{Z: 5, Relative: &Relative{Parent: external(1, 1)}})
	expect(t, tm.del(Delete{What: DeleteAtCellAndZ, X: 2, Y: 1, Z: 5}))
	tm.counts(2, 4)
	expect(t, tm.del(Delete{What: DeleteZ, Z: 5, Data: true}))
	// The virtual one is kept, and the relative one is deleted with its image.
	tm.counts(1, 2)
	tm.placed(1, 1)
	tm.placed(1, 4)
}

func TestClearScreenOrphans(t *testing.T) {
	tm, _ := three(t, 1)
	tm.place(2, 1, Placement{Relative: &Relative{Parent: external(1, 1)}})
	tm.ClearScreen(tm.View())
	tm.counts(0, 0)
}

func TestDeleteImage1(t *testing.T) {
	tm, _ := three(t, 1, 2)
	expect(t, tm.del(inRange(1, 1, true)))
	tm.counts(2, 1)
}

func TestDeleteNewest(t *testing.T) {
	tm := newTerm(t, 3, 3)
	tm.add(Image{ID: 1, Number: 7})
	tm.add(Image{ID: 2, Number: 7})
	expect(t, tm.del(Delete{What: DeleteNewest, Identifiers: Identifiers{ImageNumber: 7}, Data: true}))
	expect(t, has(tm.images, 1) && !has(tm.images, 2))
}

func TestDeleteOrphans(t *testing.T) {
	for _, data := range []bool{false, true} {
		tm := newTermPx(t, 10, 10, 10, 10)
		for id := range uint32(2) {
			tm.add(Image{ID: id + 1, Width: 1, Height: 1})
		}
		tm.place(1, 1, tm.at(0, 0))
		tm.place(2, 1, Placement{Relative: &Relative{Parent: external(1, 1)}})
		expect(t, tm.del(Delete{What: DeleteAtCell, X: 1, Y: 1, Data: data}))
		if data {
			tm.counts(0, 0)
		} else {
			tm.counts(2, 0)
		}
	}
	// Garbage is left for later.
	tm := newTermPx(t, 10, 10, 10, 10)
	tm.add(Image{ID: 1, Width: 1, Height: 1})
	tm.place(1, 1, tm.at(0, 0))
	tm.placed(1, 1).Pin.Garbage = true
	expect(t, !tm.del(Delete{}))
}

// animated has frames 1 to n, whose pixels are their number. The gap is 10
// times the number.
func animated(t *testing.T, n, current int) (*term, *Animation) {
	tm := newTerm(t, 3, 3)
	a := &Animation{Current: current, RootGap: 10, Shown: true}
	tm.add(Image{ID: 1, Number: 5, Width: 1, Height: 1, Format: RGBA, Data: Complete([]byte{1, 1, 1, 1})})
	for i := 2; i <= n; i++ {
		noErr(t, tm.ReserveAnimation(tm.l, 1, 4))
		a.Frames = append(a.Frames, Frame{Data: []byte{byte(i), byte(i), byte(i), byte(i)}, Gap: uint32(i * 10)})
	}
	tm.images[1].Animation = a
	return tm, a
}

// numbers are the frames that are left.
func (t *term) numbers() (n []byte) {
	i := t.images[1]
	b, _ := i.Data.Bytes()
	n = append(n, b[0])
	for _, f := range i.Animation.Frames {
		n = append(n, f.Data[0])
	}
	return n
}

// TestDeleteFrames has the behavior of the source: the current frame changes as
// if the deleted one were the one before it.
func TestDeleteFrames(t *testing.T) {
	for _, c := range []struct {
		frame          uint32
		current        int
		left           string
		wantCurrent    int
		changed, shown bool
	}{
		{0, 0, "\x02\x03\x04", 0, true, false},
		{1, 0, "\x02\x03\x04", 0, true, false},
		{1, 2, "\x02\x03\x04", 1, false, true},
		{1, 3, "\x02\x03\x04", 2, true, false},
		{2, 0, "\x01\x03\x04", 0, true, false},
		{2, 1, "\x01\x03\x04", 0, false, true},
		{2, 2, "\x01\x03\x04", 1, false, true},
		{3, 0, "\x01\x02\x04", 0, false, true},
		{3, 1, "\x01\x02\x04", 1, true, false},
		{3, 2, "\x01\x02\x04", 1, false, true},
		{4, 3, "\x01\x02\x03", 2, true, false},
		{9, 1, "\x01\x02\x03", 1, false, true},
		{big, 2, "\x01\x02\x03", 2, true, false},
	} {
		tm, a := animated(t, 4, c.current)
		g, total := tm.images[1].Generation, tm.totalBytes
		tm.Delete(tm.View(), Delete{What: DeleteFrames, Identifiers: Identifiers{ImageNumber: 5}, Frame: c.frame})
		is(t, string(tm.numbers()), c.left)
		is(t, a.Current, c.wantCurrent)
		is(t, tm.images[1].Generation != g, c.changed)
		is(t, tm.generation != g, true)
		is(t, a.Shown, c.shown)
		is(t, tm.totalBytes, total-4)
		if c.left[0] == 2 {
			is(t, a.RootGap, 20)
		}
	}
}

func TestDeleteFramesPending(t *testing.T) {
	tm, a := animated(t, 3, 0)
	a.Frames[0] = Frame{PendingLen: 4, Gap: 7}
	tm.Delete(tm.View(), Delete{What: DeleteFrames, Identifiers: Identifiers{ImageID: 1}})
	expect(t, tm.images[1].Data.Pending())
	is(t, tm.images[1].Data.Len(), 4)
	is(t, tm.totalBytes, 8)
	a.Frames[0] = Frame{PendingLen: 4}
	tm.Delete(tm.View(), Delete{What: DeleteFrames, Identifiers: Identifiers{ImageID: 1}, Frame: 2})
	is(t, tm.totalBytes, 4)
}

func TestDeleteFramesNothing(t *testing.T) {
	tm, _ := animated(t, 2, 0)
	tm.images[1].Number = 0
	expect(t, !tm.del(Delete{What: DeleteFrames}))
	tm, _ = animated(t, 1, 0)
	expect(t, !tm.del(Delete{What: DeleteFrames, Identifiers: Identifiers{ImageID: 9}, Data: true}))
	expect(t, !tm.del(Delete{What: DeleteFrames, Identifiers: Identifiers{ImageID: 1}}))
	expect(t, tm.del(Delete{What: DeleteFrames, Identifiers: Identifiers{ImageID: 1}, Data: true}))
	tm.counts(0, 0)
	is(t, tm.totalBytes, 0)
}

func TestToRGBAStorage(t *testing.T) {
	tm := newTerm(t, 3, 3)
	tm.add(Image{ID: 1, Width: 1, Height: 1, Format: RGB, Data: Complete([]byte{1, 2, 3})})
	expect(t, tm.changes(func() { tm.toRGBA(tm.images[1]) }))
	tm.data(1, 1, 2, 3, 255)
	is(t, tm.totalBytes, 4)
	is(t, tm.images[1].Format, RGBA)
	expect(t, !tm.changes(func() { tm.toRGBA(tm.images[1]) }))
	tm.addPending(Image{ID: 2, Format: RGB, Data: PendingData(3)})
	expect(t, !tm.changes(func() { tm.toRGBA(tm.images[2]) }))
}

func TestMarginsMore(t *testing.T) {
	// The last row and column of the region are inside.
	tm := marginTerm(t, 20, 20, Placement{}, 2, 3)
	tm.region = point.Region{Top: 2, Bottom: 4, Left: 2, Right: 3}
	tm.scrollUp(1)
	tm.isAt(1, 1, 2, 2)
	for _, r := range []point.Region{
		{Top: 3, Bottom: 4, Left: 2, Right: 3}, {Top: 2, Bottom: 2, Left: 2, Right: 3},
		{Top: 2, Bottom: 4, Left: 3, Right: 4}, {Top: 2, Bottom: 4, Left: 2, Right: 2},
	} {
		tm := marginTerm(t, 20, 20, Placement{}, 2, 2)
		tm.region = r
		expect(t, !tm.changes(func() { tm.scrollUp(1) }))
		tm.isAt(1, 1, 2, 2)
	}

	// The right side is limited to the screen.
	tm = marginTerm(t, 90, 10, Placement{}, 5, 2)
	tm.margins(2, 5)
	expect(t, !tm.changes(func() { tm.scrollUp(1) }))
	tm.isAt(1, 1, 5, 1)

	// Without a size of a cell the placement stays.
	tm = marginTerm(t, 10, 10, Placement{}, 0, 2)
	tm.size.Width, tm.size.Height = 0, 0
	tm.margins(2, 5)
	tm.scrollUp(1)
	tm.isAt(1, 1, 0, 2)

	// Placements relative to a deleted one are deleted.
	tm = marginTerm(t, 10, 10, Placement{}, 0, 1)
	tm.add(Image{ID: 2})
	tm.place(2, 2, Placement{Relative: &Relative{Parent: external(1, 1)}})
	tm.place(1, 3, Placement{})
	tm.margins(2, 5)
	expect(t, tm.changes(func() { tm.scrollUp(1) }))
	tm.counts(2, 1)
	tm.placed(1, 3)

	// Clipping is a change.
	tm = marginTerm(t, 10, 20, Placement{}, 0, 1)
	tm.margins(2, 5)
	expect(t, tm.changes(func() { tm.scrollUp(1) }))

	// Garbage and the history are not touched.
	tm = marginTerm(t, 10, 10, Placement{}, 0, 1)
	tm.placed(1, 1).Pin.Garbage = true
	tm.margins(2, 5)
	expect(t, !tm.changes(func() { tm.scrollUp(1) }))
	tm.counts(1, 1)
	tm = marginTerm(t, 10, 10, Placement{}, 0, 0)
	tm.scrollUp(1)
	tm.margins(1, 5)
	m := tm.ScrollMarginsBegin(tm.View(), -1, true)
	is(t, len(m.restores), 0)

	// Only with a shift are the others restored.
	tm = marginTerm(t, 10, 10, Placement{}, 0, 5)
	tm.margins(2, 5)
	is(t, len(tm.ScrollMarginsBegin(tm.View(), -1, false).restores), 0)
	is(t, len(tm.ScrollMarginsBegin(tm.View(), -1, true).restores), 1)
	tm = marginTerm(t, 10, 10, Placement{}, 0, 0)
	tm.margins(2, 5)
	is(t, len(tm.ScrollMarginsBegin(tm.View(), -1, false).restores), 0)
	tm = marginTerm(t, 10, 10, Placement{}, 0, 4)
	tm.margins(2, 5)
	is(t, len(tm.ScrollMarginsBegin(tm.View(), 0, false).restores), 1)
}

func TestClip(t *testing.T) {
	g := Geometry{Cols: 10, Rows: 6, Width: 100, Height: 60}
	img := &Image{Width: 30, Height: 45}
	for _, c := range []struct {
		p           Placement
		count, span uint32
		bottom      bool
		ok          bool
		want        Placement
	}{
		{Placement{}, 1, 5, false, true, Placement{SourceY: 10, SourceWidth: 30, SourceHeight: 35}},
		{Placement{SourceX: 5, SourceY: 7}, 2, 4, false, true, Placement{SourceX: 5, SourceY: 27, SourceWidth: 25, SourceHeight: 18}},
		{Placement{}, 4, 5, false, true, Placement{SourceY: 40, SourceWidth: 30, SourceHeight: 5}},
		{Placement{SourceY: 5}, 4, 5, false, false, Placement{SourceY: 5}},
		{Placement{Rows: 5}, 2, 5, false, true, Placement{SourceY: 18, SourceWidth: 30, SourceHeight: 27, Rows: 3}},
		{Placement{Rows: 50, SourceHeight: 1}, 49, 50, false, true, Placement{SourceWidth: 30, SourceHeight: 1, Rows: 1}},
		{Placement{SourceY: 45, Rows: 5}, 1, 5, false, false, Placement{SourceY: 45, Rows: 5}},

		{Placement{}, 1, 5, true, true, Placement{SourceWidth: 30, SourceHeight: 40}},
		{Placement{SourceX: 5, SourceY: 7}, 2, 4, true, true, Placement{SourceX: 5, SourceY: 7, SourceWidth: 25, SourceHeight: 20}},
		{Placement{OffsetY: 4}, 4, 5, true, true, Placement{OffsetY: 4, SourceWidth: 30, SourceHeight: 6}},
		{Placement{SourceHeight: 3}, 1, 5, true, true, Placement{SourceWidth: 30, SourceHeight: 3}},
		{Placement{Rows: 5}, 2, 5, true, true, Placement{SourceWidth: 30, SourceHeight: 27, Rows: 3}},
		{Placement{SourceY: 45}, 1, 5, true, false, Placement{SourceY: 45}},
	} {
		p := c.p
		f := p.clipTop
		if c.bottom {
			f = p.clipBottom
		}
		is(t, f(img, g, c.count, c.span), c.ok)
		if p != c.want {
			t.Errorf("%+v: got %+v, want %+v", c.p, p, c.want)
		}
	}
	g.Height = 0
	p := Placement{}
	is(t, p.clipBottom(img, g, 1, 2), false)
	is(t, p.clipTop(img, g, 1, 2), true)
	is(t, p.SourceY, 0)
}

func TestSizes(t *testing.T) {
	x, y := Placement{OffsetX: 5, OffsetY: 6}.CellOffset(Geometry{Cols: 10, Rows: 10, Width: 9, Height: 9})
	is(t, x, 0)
	is(t, y, 0)
	tm := newTermPx(t, 10, 10, 100, 200)
	gridOf(t, tm, Placement{}, 10, 20, 1, 1)
	gridOf(t, tm, Placement{}, 11, 21, 2, 2)
	gridOf(t, tm, Placement{OffsetX: 1, OffsetY: 1}, 10, 20, 2, 2)
	gridOf(t, tm, Placement{Columns: 3}, 10, 20, 3, 3)
	gridOf(t, tm, Placement{Rows: 3, OffsetX: 5}, 10, 20, 4, 3)
	sizeOf(t, tm, Placement{Columns: 2}, 0, 5, 20, 0)
	sizeOf(t, tm, Placement{Rows: 2}, 5, 0, 0, 40)
	sizeOf(t, tm, Placement{Columns: 1}, 4, 1, 10, 3)
	sizeOf(t, tm, Placement{Columns: 1}, 8, 1, 10, 1)
	sizeOf(t, tm, Placement{SourceX: 99, SourceY: 99}, 5, 6, 0, 0)

	r := must(Placement{Pin: tm.pin(8, 8), Columns: 2, Rows: 2}.Rect(&Image{}, tm.size))
	is(t, must(tm.l.PointFromPin(point.Active, r.BottomRight)), point.Active.At(9, 9))
	r = must(Placement{Pin: tm.pin(8, 8), Columns: 3, Rows: 99}.Rect(&Image{}, tm.size))
	is(t, must(tm.l.PointFromPin(point.Active, r.BottomRight)), point.Active.At(9, 9))
	is(t, okOf(Placement{Columns: 1, Rows: 1}.Rect(&Image{}, tm.size)), false)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: stale pending completion loses to delete replacement and eviction
func TestPendingStale(t *testing.T) {
	tm := newTerm(t, 3, 3)
	tm.limit = 8
	deleted := tm.addPending(Image{ID: 1, Data: PendingData(4)})
	tm.del(byID(1, 0, true))
	expect(t, !deleted.Complete(tm.Storage, []byte("gone")))

	replaced := tm.addPending(Image{ID: 2, Data: PendingData(4)})
	tm.add(Image{ID: 2, Data: Complete([]byte("live"))})
	expect(t, !replaced.Complete(tm.Storage, []byte("late")))
	tm.data(2, []byte("live")...)

	evicted := tm.addPending(Image{ID: 3, Data: PendingData(4)})
	tm.add(Image{ID: 4, Data: Complete([]byte("12345678"))})
	expect(t, !has(tm.images, 3))
	expect(t, !evicted.Complete(tm.Storage, []byte("late")))
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: replacement reuses pending reservation and removes placements
func TestPendingReplaced(t *testing.T) {
	tm := newTerm(t, 3, 3)
	tm.limit = 12
	pins := tm.pins()
	p := tm.addPending(Image{ID: 1, Width: 2, Height: 1, Format: RGBA, Data: PendingData(8)})
	tm.place(1, 1, tm.at(1, 1))
	tm.add(Image{ID: 2, Data: Complete([]byte("keep"))})

	tm.add(Image{ID: 1, Width: 2, Height: 1, Format: RGBA, Data: Complete([]byte("12345678"))})
	tm.after(2, 0, pins)
	is(t, tm.images[1].PlacementCount(), 0)
	is(t, tm.totalBytes, 12)
	expect(t, !p.Complete(tm.Storage, []byte("snapshot")))

	tm.add(Image{ID: 1, Data: Complete([]byte("1234567890"))})
	tm.counts(1, 0)
	expect(t, has(tm.images, 1))
	is(t, tm.totalBytes, 10)
	tm.del(byID(1, 0, true))
	tm.counts(0, 0)
}

// zig-pending: terminal/kitty/graphics_storage.zig: storage: pending animation frames
func TestPendingAnimationFrames(t *testing.T) {
	tm := newTerm(t, 3, 3)
	p := tm.addPending(Image{ID: 1, Width: 1, Height: 1, Format: RGBA, Data: PendingData(4)})
	a := &Animation{State: Running, Current: 2, Frames: []Frame{{Gap: 10, PendingLen: 4}, {Gap: 10, PendingLen: 4}}}
	noErr(t, tm.ReserveAnimation(tm.l, 1, a.FrameBytes()))
	img := tm.images[1]
	img.Animation = a
	tm.place(1, 1, tm.at(0, 0))
	is(t, tm.totalBytes, 12)
	is(t, img.StorageSize(), 12)

	expect(t, p.Complete(tm.Storage, []byte("base")))
	expect(t, img.RenderData().Pending())
	_, ok := img.FrameData(3)
	expect(t, !ok)
	tm.idleTick(0)

	expect(t, !p.CompleteFrame(tm.Storage, 2, []byte("short")))
	expect(t, !p.CompleteFrame(tm.Storage, 4, []byte("none")))
	expect(t, !p.CompleteFrame(tm.Storage, 1, []byte("none")))

	g := img.Generation
	expect(t, p.CompleteFrame(tm.Storage, 3, []byte("two!")))
	expect(t, img.Generation != g)
	b, _ := img.RenderData().Bytes()
	is(t, string(b), "two!")
	tm.idleTick(0)

	tm.Delete(tm.View(), Delete{What: DeleteFrames, Identifiers: Identifiers{ImageID: 1}, Frame: 2})
	is(t, tm.totalBytes, 8)
	tm.tick(0)
}
