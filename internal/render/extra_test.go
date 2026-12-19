package render

import (
	"math"
	"testing"

	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/sgr"
	"github.com/akazwz/vtcore/internal/terminal"
)

func TestReverseColorsAndBothColorsGuard(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	state := New()

	// Only setting background (without foreground) must not overwrite defaults.
	feedStr(st, "\x1b]11;#112233\x07")
	state.Update(tm)
	if state.Colors.Background != (color.RGB{R: 0, G: 0, B: 0}) ||
		state.Colors.Foreground != (color.RGB{R: 0xff, G: 0xff, B: 0xff}) {
		t.Fatalf("colors changed with only bg set: bg=%+v fg=%+v", state.Colors.Background, state.Colors.Foreground)
	}

	// Once both bg and fg are set, BeginUpdate applies them.
	feedStr(st, "\x1b]10;#445566\x07")
	state.Update(tm)
	bg := color.RGB{R: 0x11, G: 0x22, B: 0x33}
	fg := color.RGB{R: 0x44, G: 0x55, B: 0x66}
	if state.Colors.Background != bg || state.Colors.Foreground != fg {
		t.Fatalf("normal colors = (bg=%+v, fg=%+v), want (%+v, %+v)", state.Colors.Background, state.Colors.Foreground, bg, fg)
	}

	// Reverse-video mode swaps background and foreground.
	feedStr(st, "\x1b[?5h")
	state.Update(tm)
	if state.Colors.Background != fg || state.Colors.Foreground != bg {
		t.Fatalf("reverse colors = (bg=%+v, fg=%+v), want (%+v, %+v)", state.Colors.Background, state.Colors.Foreground, fg, bg)
	}

	// Disabling reverse-video restores them.
	feedStr(st, "\x1b[?5l")
	state.Update(tm)
	if state.Colors.Background != bg || state.Colors.Foreground != fg {
		t.Fatalf("restored colors = (bg=%+v, fg=%+v), want (%+v, %+v)", state.Colors.Background, state.Colors.Foreground, bg, fg)
	}
}

func TestCursorWideTail(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	feedStr(st, "宽\x1b[1;2H") // cursor at x=1 (spacer tail of wide char at x=0)

	state := New()
	state.Update(tm)
	if state.Cursor.Viewport == nil || !state.Cursor.Viewport.WideTail {
		t.Fatalf("Cursor.Viewport = %+v, want WideTail=true", state.Cursor.Viewport)
	}

	feedStr(st, "\x1b[1;1H") // cursor at x=0
	state.Update(tm)
	if state.Cursor.Viewport == nil || state.Cursor.Viewport.WideTail {
		t.Fatalf("Cursor.Viewport = %+v, want WideTail=false", state.Cursor.Viewport)
	}
}

func TestDirtyPreservesDirtyFull(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)

	state := New()
	state.Update(tm)
	if state.Dirty != DirtyFull {
		t.Fatalf("initial Dirty = %v, want DirtyFull", state.Dirty)
	}

	// Do not call Clean(); a partial row update must not downgrade DirtyFull to DirtyPartial.
	feedStr(st, "A")
	state.Update(tm)
	if state.Dirty != DirtyFull {
		t.Fatalf("Dirty downgraded to %v, want DirtyFull", state.Dirty)
	}
}

func TestFlattenedHighlightsMultiRow(t *testing.T) {
	tm := newTerm(t, 10, 4)
	state := New()
	state.Update(tm)
	state.Clean()

	pin0 := state.RowData[0].Pin
	hl := pagelist.FlatHighlight{
		Chunks: []pagelist.FlatChunk{{
			Node:   pin0.Node,
			Serial: pin0.Node.Serial(),
			Start:  pin0.Y,
			End:    pin0.Y + 3,
		}},
		TopX:    3,
		BottomX: 2,
	}

	state.UpdateHighlightsFlattened(7, []pagelist.FlatHighlight{hl})
	wantRanges := [][2]int{{3, 9}, {0, 9}, {0, 2}}
	for y, want := range wantRanges {
		got := state.RowData[y].Highlights
		if len(got) != 1 || got[0].Tag != 7 || got[0].Range != want {
			t.Fatalf("row %d highlights = %+v, want [{Tag:7 Range:%v}]", y, got, want)
		}
	}
	if len(state.RowData[3].Highlights) != 0 {
		t.Fatalf("row 3 unexpectedly highlighted: %+v", state.RowData[3].Highlights)
	}
}

func TestAppendStringWrapGraphemeAndPoints(t *testing.T) {
	tm := newTermScrollback(t, 4, 2, 1000)
	tm.Modes.Set(mode.GraphemeCluster, true)
	st := newStream(tm)
	// Push one line into scrollback, then write a wrapped line with a grapheme on row 1.
	feedStr(st, "ZZZZ\r\nabcde\u0301")

	state := New()
	state.OverscanRequest = Overscan{Above: 1}
	state.Update(tm)
	if state.Overscan.Above != 1 {
		t.Fatalf("Overscan.Above = %d, want 1", state.Overscan.Above)
	}

	var pts []point.Coordinate
	got := state.String(&pts)
	// Row 0 is "abcd" (soft-wrapped -> no '\n').
	// Row 1 is "e\u0301\x00\x00\x00\n" (not wrapped -> '\n' mapped to X=4, Y=1).
	// Overscan row "ZZZZ" must not be included.
	want := "abcde\u0301\x00\x00\x00\n"
	if got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
	if len(pts) != len(got) {
		t.Fatalf("len(pts) = %d, want %d", len(pts), len(got))
	}
	// First 4 bytes map to (0..3, 0).
	for x := range 4 {
		if pts[x] != (point.Coordinate{X: x, Y: 0}) {
			t.Fatalf("pts[%d] = %+v, want (%d, 0)", x, pts[x], x)
		}
	}
	// 'e' (1 byte) + U+0301 (2 UTF-8 bytes) all map to (0, 1).
	for i := 4; i < 7; i++ {
		if pts[i] != (point.Coordinate{X: 0, Y: 1}) {
			t.Fatalf("pts[%d] = %+v, want (0, 1)", i, pts[i])
		}
	}
	// Trailing newline maps to (Cols, 1) == (4, 1).
	if last := pts[len(pts)-1]; last != (point.Coordinate{X: 4, Y: 1}) {
		t.Fatalf("newline pt = %+v, want (4, 1)", last)
	}
}

func TestLinkCellsBoundsAndHyperlinkEquality(t *testing.T) {
	tm := newTerm(t, 20, 4)
	st := newStream(tm)

	// Row 0: explicit id=a ("AA"), explicit id=b same URI ("BB"), implicit same URI ("CC"),
	// second separate implicit same URI ("DD").
	feedStr(st, "\x1b]8;id=a;http://example.com\x1b\\AA\x1b]8;;\x1b\\")
	feedStr(st, "\x1b]8;id=b;http://example.com\x1b\\BB\x1b]8;;\x1b\\")
	feedStr(st, "\x1b]8;;http://example.com\x1b\\CC\x1b]8;;\x1b\\")
	feedStr(st, "\x1b]8;;http://example.com\x1b\\DD\x1b]8;;\x1b\\\r\n")
	// Row 1: same explicit id=a with same URI ("EE") and same explicit id=a with different URI ("FF").
	feedStr(st, "\x1b]8;id=a;http://example.com\x1b\\EE\x1b]8;;\x1b\\")
	feedStr(st, "\x1b]8;id=a;http://other.com\x1b\\FF\x1b]8;;\x1b\\")

	state := New()
	state.Update(tm)

	// Negative coordinates must safely return nil.
	if got := state.LinkCells(point.Coordinate{X: -1, Y: 0}); len(got) != 0 {
		t.Fatalf("negative X returned %v", got)
	}
	if got := state.LinkCells(point.Coordinate{X: 0, Y: -1}); len(got) != 0 {
		t.Fatalf("negative Y returned %v", got)
	}

	// id=a with http://example.com matches AA on row 0 and EE on row 1 (4 cells),
	// excluding BB (different explicit id), CC/DD (implicit), and FF (different URI).
	if got := state.LinkCells(point.Coordinate{X: 0, Y: 0}); len(got) != 4 {
		t.Fatalf("id=a http://example.com matched %d cells (%v), want 4", len(got), got)
	}
	// id=b matches only BB (2 cells).
	if got := state.LinkCells(point.Coordinate{X: 2, Y: 0}); len(got) != 2 {
		t.Fatalf("id=b matched %d cells (%v), want 2", len(got), got)
	}
	// First implicit link matches only CC (2 cells), not DD or explicit links.
	if got := state.LinkCells(point.Coordinate{X: 4, Y: 0}); len(got) != 2 {
		t.Fatalf("implicit 1 matched %d cells (%v), want 2", len(got), got)
	}
	// Second implicit link matches only DD (2 cells).
	if got := state.LinkCells(point.Coordinate{X: 6, Y: 0}); len(got) != 2 {
		t.Fatalf("implicit 2 matched %d cells (%v), want 2", len(got), got)
	}
	// id=a with http://other.com matches only FF (2 cells).
	if got := state.LinkCells(point.Coordinate{X: 2, Y: 1}); len(got) != 2 {
		t.Fatalf("id=a other URI matched %d cells (%v), want 2", len(got), got)
	}
}

func TestEndUpdateResetsAppliedStylesOnResize(t *testing.T) {
	tm := newTerm(t, 10, 3)
	st := newStream(tm)
	feedStr(st, "\x1b[1mAB")

	state := New()
	state.Update(tm)
	if state.RowData[0].Cell(0).Style.Flags&page.Bold == 0 {
		t.Fatal("initial cell 0 not bold")
	}

	// Resize columns so RowData[0].Styles is reallocated; appliedStyles must be
	// invalidated so EndUpdate repopulates the new Styles slice.
	if err := tm.Resize(terminal.Resize{Cols: 8, Rows: 3}); err != nil {
		t.Fatal(err)
	}
	state.Update(tm)
	if state.RowData[0].Cell(0).Style.Flags&page.Bold == 0 ||
		state.RowData[0].Cell(1).Style.Flags&page.Bold == 0 {
		t.Fatalf("bold style lost after resize: c0=%+v c1=%+v",
			state.RowData[0].Cell(0).Style, state.RowData[0].Cell(1).Style)
	}
}

func TestImageLayerFromZThresholds(t *testing.T) {
	cases := []struct {
		z    int32
		want ImageLayer
	}{
		{math.MinInt32, ImageLayerBelowBackground},
		{math.MinInt32/2 - 1, ImageLayerBelowBackground},
		{math.MinInt32 / 2, ImageLayerBelowText},
		{-1, ImageLayerBelowText},
		{0, ImageLayerAboveText},
		{1, ImageLayerAboveText},
		{math.MaxInt32, ImageLayerAboveText},
	}
	for _, tc := range cases {
		if got := ImageLayerFromZ(tc.z); got != tc.want {
			t.Fatalf("ImageLayerFromZ(%d) = %v, want %v", tc.z, got, tc.want)
		}
	}
}

func TestKittyHeightPxChangeRebuildsRoots(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx = 100
	tm.HeightPx = 50

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 0, 0, 1, 2)

	state := New()
	state.Update(tm)
	if got := onlyPlacement(t, state).Height; got != 20 {
		t.Fatalf("initial height = %d, want 20", got)
	}

	// Changing only HeightPx must invalidate roots and recompute placement height.
	tm.HeightPx = 100
	state.Update(tm)
	if got := onlyPlacement(t, state).Height; got != 40 {
		t.Fatalf("height after HeightPx=100 = %d, want 40", got)
	}
}

func TestKittyHorizontalClipping(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx = 100
	tm.HeightPx = 50

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 0, 0, 1, 1)
	// Completely left of viewport: x=-2, cols=2 -> x+cols-1 == -1 < 0.
	addRelativePlacement(t, tm, 2, 1, -2, 0, 2, 1)
	// Completely right of viewport: x=10, cols=2 -> x >= Cols.
	addRelativePlacement(t, tm, 3, 1, 10, 0, 2, 1)
	// Partially visible on right edge: x=9, cols=2.
	addRelativePlacement(t, tm, 4, 1, 9, 0, 2, 1)

	state := New()
	state.Update(tm)

	if n := placementCount(state); n != 2 {
		t.Fatalf("placementCount = %d, want 2 (id 1 and id 4)", n)
	}
	if p := placementByID(t, state, 4); p.X != 9 || p.Cols != 2 {
		t.Fatalf("partial right placement = %+v", p)
	}
}

// A pending image (a snapshot's, whose pixels follow it) is placed as any
// other, its fixed and virtual placements marked pending: where it goes is
// known, what it shows is not yet.
func TestKittyPendingImageIsPlacedPendingAndZeroCellSizeSkipped(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx = 100
	tm.HeightPx = 50
	tm.Modes.Set(mode.GraphemeCluster, true)

	sc := tm.Screens.Active()
	storage := sc.KittyImages
	ticket, err := storage.AddPendingImage(sc.Pages, graphics.Image{
		ID:     1,
		Width:  2,
		Height: 2,
		Format: graphics.RGB,
		Data:   graphics.PendingData(12),
	})
	if err != nil {
		t.Fatal(err)
	}
	addFixedPlacement(t, tm, 1, 0, 0, 1, 1)
	if err := storage.AddPlacement(sc.Pages, 1, 2, graphics.Placement{
		Columns: 1,
		Rows:    1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.Fg256, Index: 1}); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.UnderlineColor256, Index: 2}); err != nil {
		t.Fatal(err)
	}
	sc.CursorAbsolute(2, 1)
	if err := tm.PrintString("\U0010EEEE\u0305\u0305"); err != nil {
		t.Fatal(err)
	}

	state := New()
	state.Update(tm)
	var kinds []KittyPlacementKind
	it := state.ImagePlacementIterator()
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		if !p.Pending || p.ImageID != 1 || p.Width == 0 || p.Height == 0 {
			t.Fatalf("placement of a pending image: %+v", p)
		}
		kinds = append(kinds, p.Kitty.Kind)
	}
	if len(kinds) != 2 || kinds[0] != KittyVirtual || kinds[1] != KittyFixed {
		t.Fatalf("a pending image placed %v, want virtual and fixed", kinds)
	}

	// Its pixels come: the placements are as they were, no longer pending,
	// of the same generation (Ghostty: completing an image keeps it).
	gen := storage.ImageByID(1).Generation
	if !ticket.Complete(storage, make([]byte, 12)) {
		t.Fatal("the pending image not completed")
	}
	state.Update(tm)
	it = state.ImagePlacementIterator()
	n := 0
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		if p.Pending || p.ImageGeneration != gen {
			t.Fatalf("placement after the pixels came: %+v", p)
		}
		n++
	}
	if n != 2 {
		t.Fatalf("%d placements after the pixels came, want 2", n)
	}

	// Complete image with zero pixel dimensions must keep placeholders hidden.
	tm2 := newTerm(t, 10, 5)
	tm2.WidthPx = 0
	tm2.HeightPx = 0
	tm2.Modes.Set(mode.GraphemeCluster, true)
	sc2 := tm2.Screens.Active()
	if err := sc2.KittyImages.AddImage(sc2.Pages, graphics.Image{
		ID:     1,
		Width:  10,
		Height: 10,
		Format: graphics.RGB,
		Data:   graphics.Complete(make([]byte, 10*10*3)),
	}); err != nil {
		t.Fatal(err)
	}
	if err := sc2.KittyImages.AddPlacement(sc2.Pages, 1, 1, graphics.Placement{
		Columns: 1,
		Rows:    1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tm2.SetAttribute(sgr.Attribute{Kind: sgr.Fg256, Index: 1}); err != nil {
		t.Fatal(err)
	}
	if err := tm2.SetAttribute(sgr.Attribute{Kind: sgr.UnderlineColor256, Index: 1}); err != nil {
		t.Fatal(err)
	}
	if err := tm2.PrintString("\U0010EEEE\u0305\u0305"); err != nil {
		t.Fatal(err)
	}

	state2 := New()
	state2.Update(tm2)
	if n := placementCount(state2); n != 0 {
		t.Fatalf("zero cell size produced %d placements, want 0", n)
	}
}

// An overscan request that moves rows from one side of the viewport to the
// other redraws every row, even with as many rows in all and none to capture
// on either side: the viewport starts where the new request puts it, so each
// row is at a new place.
func TestOverscanRequestMovedAcrossTheViewportRedraws(t *testing.T) {
	tm := newTerm(t, 2, 3)
	feedStr(newStream(tm), "a\r\nb\r\nc")

	state := New()
	state.OverscanRequest = Overscan{Above: 2}
	state.Update(tm)
	state.Clean()
	if got := state.String(nil); got != "a\x00\nb\x00\nc\x00\n" {
		t.Fatalf("String = %q before the move", got)
	}

	state.OverscanRequest = Overscan{Below: 2}
	state.Update(tm)
	if state.Dirty != DirtyFull {
		t.Fatalf("Dirty = %v, want DirtyFull", state.Dirty)
	}
	if state.Overscan != (Overscan{}) || state.ViewportStart() != 0 {
		t.Fatalf("Overscan = %+v, ViewportStart = %d", state.Overscan, state.ViewportStart())
	}
	if got := state.String(nil); got != "a\x00\nb\x00\nc\x00\n" {
		t.Fatalf("String = %q, want the three rows", got)
	}
}

// A new overscan request changes nothing that is read before the next update:
// the rows, and where the viewport starts among them, are those of the last
// one.
func TestANewOverscanRequestMovesNoRowUntilTheUpdate(t *testing.T) {
	tm := newTermScrollback(t, 2, 3, -1)
	feedStr(newStream(tm), "a\r\nb\r\nc\r\nd")

	state := New()
	state.OverscanRequest = Overscan{Above: 1}
	state.Update(tm)
	for _, when := range []string{"after the update", "after a new request"} {
		if vp := state.ViewportStart(); vp != 1 {
			t.Fatalf("ViewportStart = %d %s, want 1", vp, when)
		}
		if got := state.String(nil); got != "b\x00\nc\x00\nd\x00\n" {
			t.Fatalf("String = %q %s", got, when)
		}
		state.OverscanRequest = Overscan{Below: 1}
	}
}
