// Ported from Ghostty src/terminal/render.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package render

import (
	"slices"
	"testing"

	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/sgr"
	"github.com/akazwz/vtcore/internal/terminal"
)

func addFixedImage(t *testing.T, tm *terminal.Terminal, imageID uint32) {
	t.Helper()
	sc := tm.Screens.Active()
	if err := sc.KittyImages.AddImage(sc.Pages, graphics.Image{
		ID:     imageID,
		Width:  1,
		Height: 1,
		Format: graphics.RGB,
		Data:   graphics.Complete(make([]byte, 3)),
	}); err != nil {
		t.Fatal(err)
	}
}

func addFixedPlacement(t *testing.T, tm *terminal.Terminal, placementID uint32, x, y int, columns, rows uint32) {
	t.Helper()
	sc := tm.Screens.Active()
	p, ok := sc.Pages.Pin(point.Active.At(x, y))
	if !ok {
		t.Fatalf("missing active pin at (%d, %d)", x, y)
	}
	pin := sc.Pages.TrackPin(p)
	if err := sc.KittyImages.AddPlacement(sc.Pages, 1, placementID, graphics.Placement{
		Pin:     pin,
		Columns: columns,
		Rows:    rows,
	}); err != nil {
		t.Fatal(err)
	}
}

func addRelativePlacement(t *testing.T, tm *terminal.Terminal, placementID, parentID uint32, h, v int32, columns, rows uint32) {
	t.Helper()
	sc := tm.Screens.Active()
	if err := sc.KittyImages.AddPlacement(sc.Pages, 1, placementID, graphics.Placement{
		Relative: &graphics.Relative{
			Parent: graphics.PlacementKey{
				Image: 1,
				ID:    graphics.PlacementID{External: true, ID: parentID},
			},
			H: h,
			V: v,
		},
		Columns: columns,
		Rows:    rows,
	}); err != nil {
		t.Fatal(err)
	}
}

func onlyPlacement(t *testing.T, state *State) ImagePlacement {
	t.Helper()
	it := state.ImagePlacementIterator()
	p, ok := it.Next()
	if !ok {
		t.Fatal("expected 1 image placement, got 0")
	}
	if extra, ok := it.Next(); ok {
		t.Fatalf("expected 1 image placement, got extra %+v", extra)
	}
	return p
}

func placementByID(t *testing.T, state *State, placementID uint32) ImagePlacement {
	t.Helper()
	var found bool
	var result ImagePlacement
	it := state.ImagePlacementIterator()
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		if p.Kitty.PlacementID != placementID {
			continue
		}
		if found {
			t.Fatalf("duplicate placement id %d", placementID)
		}
		result = p
		found = true
	}
	if !found {
		t.Fatalf("placement id %d not found", placementID)
	}
	return result
}

func placementCount(state *State) int {
	it := state.ImagePlacementIterator()
	n := 0
	for _, ok := it.Next(); ok; _, ok = it.Next() {
		n++
	}
	return n
}

func setupImagesGenerationScene(t *testing.T, tm *terminal.Terminal) {
	t.Helper()
	tm.WidthPx = 100
	tm.HeightPx = 50
	tm.Modes.Set(mode.GraphemeCluster, true)

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 0, 4, 1, 1)
	sc := tm.Screens.Active()
	if err := sc.KittyImages.AddPlacement(sc.Pages, 1, 2, graphics.Placement{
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
	sc.CursorAbsolute(3, 1)
	if err := tm.PrintString("\U0010EEEE\u0305\u0305"); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}); err != nil {
		t.Fatal(err)
	}
}

// zig: terminal/render.zig: placeholders: runs
func TestPlaceholdersRuns(t *testing.T) {
	type run struct {
		y           int
		x           int
		width       int
		imageID     uint32
		placementID uint32
		row         uint32
		col         uint32
	}

	cases := []struct {
		input string
		runs  []run
	}{
		// No placeholders.
		{input: "hello\r\nworld\r\n1\r\n2", runs: nil},

		// A single cell.
		{
			input: "\U0010EEEE\u0305\u0305",
			runs:  []run{{x: 0, width: 1}},
		},

		// Two runs because the column jumps.
		{
			input: "\U0010EEEE\u0305\u0305\U0010EEEE\u0305\u030E",
			runs: []run{
				{x: 0, width: 1},
				{x: 1, width: 1, col: 2},
			},
		},

		// Explicit rows and columns that continue the run.
		{
			input: "\U0010EEEE\u0305\u0305\U0010EEEE\u0305\u030D\U0010EEEE\u0305\u030E",
			runs:  []run{{x: 0, width: 3}},
		},

		// Cells without a column continue the run.
		{
			input: "\U0010EEEE\u0305\u0305\U0010EEEE\u0305\U0010EEEE\u0305",
			runs:  []run{{x: 0, width: 3}},
		},

		// Plain cells with no style or grapheme.
		{
			input: "\U0010EEEE\U0010EEEE\U0010EEEE",
			runs:  []run{{x: 0, width: 3}},
		},

		// Styled plain cells, found through their style run.
		{
			input: "\x1b[38;5;42mA\U0010EEEE\u0305\u030D\U0010EEEE\U0010EEEEB\U0010EEEE\U0010EEEE",
			runs: []run{
				{x: 1, width: 3, imageID: 42, col: 1},
				{x: 5, width: 2, imageID: 42},
			},
		},

		// A run ends at a cell that isn't a placeholder.
		{
			input: "\U0010EEEE\u0305\u0305\U0010EEEE\u0305\u030DABC",
			runs:  []run{{x: 0, width: 2}},
		},

		// A run starting in the middle of the row.
		{
			input: "ABC\U0010EEEE\u0305\u0305\U0010EEEE\u0305\u030D",
			runs:  []run{{x: 3, width: 2}},
		},

		// The image ID as a palette foreground color.
		{
			input: "\x1b[38;5;42m\U0010EEEE\u0305\u0305",
			runs:  []run{{x: 0, width: 1, imageID: 42}},
		},

		// Third diacritic sets the high 8 bits of the image ID.
		{
			input: "\x1b[38;5;42m\U0010EEEE\u0305\u0305\u030E\U0010EEEE\u0305\U0010EEEE\u0305\u030E\u0305",
			runs: []run{
				{x: 0, width: 2, imageID: 42 | (2 << 24)},
				{x: 2, width: 1, imageID: 42, col: 2},
			},
		},

		// Placement ID as underline color; a different placement ID breaks the run.
		{
			input: "\x1b[38;5;42m\x1b[58;5;21m\U0010EEEE\u0305\u0305\U0010EEEE\x1b[58;5;22m\U0010EEEE",
			runs: []run{
				{x: 0, width: 2, imageID: 42, placementID: 21},
				{x: 2, width: 1, imageID: 42, placementID: 22},
			},
		},

		// RGB colors for both IDs, across several rows.
		{
			input: "\x1b[38;2;1;2;3m\x1b[58;2;0;0;7m\U0010EEEE\u0305\u0305\U0010EEEE\r\nx\r\n\U0010EEEE\u030D\u0305\U0010EEEE\U0010EEEE",
			runs: []run{
				{y: 0, x: 0, width: 2, imageID: 0x010203, placementID: 7},
				{y: 2, x: 0, width: 3, imageID: 0x010203, placementID: 7, row: 1},
			},
		},
	}

	for ci, tc := range cases {
		tm := newTerm(t, 10, 5)
		tm.Modes.Set(mode.GraphemeCluster, true)
		st := newStream(tm)
		feedStr(st, tc.input)

		state := New()
		state.Update(tm)

		var actual []run
		for y := range state.RowData {
			for _, r := range state.RowData[y].Placeholders {
				actual = append(actual, run{
					y:           y,
					x:           r.X,
					width:       r.Width,
					imageID:     r.ImageID,
					placementID: r.PlacementID,
					row:         r.Row,
					col:         r.Col,
				})
			}
		}
		if !slices.Equal(actual, tc.runs) {
			t.Fatalf("case %d: got runs %+v, want %+v", ci, actual, tc.runs)
		}
		it := state.ImagePlacementIterator()
		if p, ok := it.Next(); ok {
			t.Fatalf("case %d: unexpected visible placement %+v", ci, p)
		}
	}
}

// zig: terminal/render.zig: placeholders: resolved virtual placements
func TestPlaceholdersResolvedVirtualPlacements(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx = 100
	tm.HeightPx = 50
	tm.Modes.Set(mode.GraphemeCluster, true)

	sc := tm.Screens.Active()
	storage := sc.KittyImages
	if err := storage.AddImage(sc.Pages, graphics.Image{
		ID:     1,
		Width:  10,
		Height: 10,
		Format: graphics.RGB,
		Data:   graphics.Complete(make([]byte, 10*10*3)),
	}); err != nil {
		t.Fatal(err)
	}
	if err := storage.AddPlacement(sc.Pages, 1, 1, graphics.Placement{
		Columns: 2,
		Rows:    2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.Fg256, Index: 1}); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.UnderlineColor256, Index: 1}); err != nil {
		t.Fatal(err)
	}
	sc.CursorAbsolute(3, 1)
	if err := tm.PrintString("\U0010EEEE\u0305\u0305\U0010EEEE"); err != nil {
		t.Fatal(err)
	}
	sc.CursorAbsolute(3, 2)
	if err := tm.PrintString("\U0010EEEE\u030D\u0305\U0010EEEE"); err != nil {
		t.Fatal(err)
	}

	state := New()
	state.Update(tm)

	it := state.ImagePlacementIterator()
	imgGen := storage.ImageByID(1).Generation
	for y := range 2 {
		p, ok := it.Next()
		if !ok {
			t.Fatalf("missing placement %d", y)
		}
		if p.Kitty.Kind != KittyVirtual || p.ImageID != 1 || p.Kitty.PlacementID != 1 {
			t.Fatalf("placement %d identity = %+v", y, p)
		}
		if p.X != 3 || p.Y != int32(y+1) || p.Cols != 2 || p.Rows != 1 {
			t.Fatalf("placement %d grid = (%d,%d,%dx%d)", y, p.X, p.Y, p.Cols, p.Rows)
		}
		if p.Width != 20 || p.Height != 10 {
			t.Fatalf("placement %d size = %dx%d, want 20x10", y, p.Width, p.Height)
		}
		if p.SourceX != 0 || p.SourceY != uint32(y*5) || p.SourceWidth != 10 || p.SourceHeight != 5 {
			t.Fatalf("placement %d source = (%d,%d,%dx%d)", y, p.SourceX, p.SourceY, p.SourceWidth, p.SourceHeight)
		}
		if p.Z != -1 || p.Layer != ImageLayerBelowText || p.Protocol != ImageProtocolKitty || p.ImageGeneration != imgGen {
			t.Fatalf("placement %d meta = (z=%d layer=%v proto=%v gen=%d)", y, p.Z, p.Layer, p.Protocol, p.ImageGeneration)
		}
	}
	if p, ok := it.Next(); ok {
		t.Fatalf("unexpected extra placement %+v", p)
	}
}

// zig: terminal/render.zig: placeholders: only dirty rows are resolved again
func TestPlaceholdersOnlyDirtyRowsAreResolvedAgain(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx = 100
	tm.HeightPx = 50
	tm.Modes.Set(mode.GraphemeCluster, true)

	sc := tm.Screens.Active()
	storage := sc.KittyImages
	if err := storage.AddImage(sc.Pages, graphics.Image{
		ID:     1,
		Width:  10,
		Height: 10,
		Format: graphics.RGB,
		Data:   graphics.Complete(make([]byte, 10*10*3)),
	}); err != nil {
		t.Fatal(err)
	}
	if err := storage.AddPlacement(sc.Pages, 1, 1, graphics.Placement{
		Columns: 2,
		Rows:    2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.Fg256, Index: 1}); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.UnderlineColor256, Index: 1}); err != nil {
		t.Fatal(err)
	}
	if err := tm.PrintString("\U0010EEEE\u0305\u0305\U0010EEEE\r\n"); err != nil {
		t.Fatal(err)
	}
	if err := tm.PrintString("\U0010EEEE\u030D\u0305\U0010EEEE"); err != nil {
		t.Fatal(err)
	}

	state := New()
	state.Update(tm)

	const poison = 12345
	for y := range 2 {
		runs := state.RowData[y].Placeholders
		if len(runs) != 1 || runs[0].State != PlaceholderVisible {
			t.Fatalf("row %d runs = %+v", y, runs)
		}
		runs[0].Geometry.Width = poison
	}

	// Quiet update looks up nothing.
	state.Update(tm)
	if state.RowData[0].Placeholders[0].Geometry.Width != poison ||
		state.RowData[1].Placeholders[0].Geometry.Width != poison {
		t.Fatalf("quiet update re-resolved placeholders")
	}

	// Only the dirty row is rebuilt and resolved again.
	pin1, _ := sc.Pages.Pin(point.Active.At(0, 1))
	pin1.MarkDirty()
	state.Update(tm)
	if state.RowData[0].Placeholders[0].Geometry.Width != poison {
		t.Fatalf("clean row 0 was re-resolved")
	}
	if state.RowData[1].Placeholders[0].Geometry.Width != 20 {
		t.Fatalf("dirty row 1 width = %d, want 20", state.RowData[1].Placeholders[0].Geometry.Width)
	}

	// Storage mutation resolves every row again.
	storage.MarkMutated()
	state.Update(tm)
	if state.RowData[0].Placeholders[0].Geometry.Width != 20 {
		t.Fatalf("row 0 width after MarkMutated = %d, want 20", state.RowData[0].Placeholders[0].Geometry.Width)
	}

	// Cell size change resolves every row again and centers the image.
	state.RowData[0].Placeholders[0].Geometry.Width = poison
	tm.WidthPx = 200
	state.Update(tm)
	if state.RowData[0].Placeholders[0].Geometry.Width != 20 ||
		state.RowData[0].Placeholders[0].Geometry.OffsetX != 10 {
		t.Fatalf("row 0 geom after resize = %+v, want width=20 offsetX=10", state.RowData[0].Placeholders[0].Geometry)
	}
}

// zig: terminal/render.zig: placeholders: relative placement rooted at a virtual placement
func TestPlaceholdersRelativePlacementRootedAtVirtualPlacement(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx = 100
	tm.HeightPx = 50
	tm.Modes.Set(mode.GraphemeCluster, true)

	sc := tm.Screens.Active()
	storage := sc.KittyImages
	if err := storage.AddImage(sc.Pages, graphics.Image{
		ID:     1,
		Width:  10,
		Height: 10,
		Format: graphics.RGB,
		Data:   graphics.Complete(make([]byte, 10*10*3)),
	}); err != nil {
		t.Fatal(err)
	}
	if err := storage.AddPlacement(sc.Pages, 1, 1, graphics.Placement{
		Columns: 2,
		Rows:    2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.Fg256, Index: 1}); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.UnderlineColor256, Index: 1}); err != nil {
		t.Fatal(err)
	}

	sc.CursorAbsolute(3, 1)
	if err := tm.PrintString("\U0010EEEE\u0305\u0305"); err != nil {
		t.Fatal(err)
	}
	sc.CursorAbsolute(1, 2)
	if err := tm.PrintString("\U0010EEEE\u030D\u0305"); err != nil {
		t.Fatal(err)
	}

	if err := storage.AddPlacement(sc.Pages, 1, 2, graphics.Placement{
		Relative: &graphics.Relative{
			Parent: graphics.PlacementKey{
				Image: 1,
				ID:    graphics.PlacementID{External: true, ID: 1},
			},
			H: 1,
			V: 2,
		},
		Columns: 1,
		Rows:    1,
		Z:       5,
	}); err != nil {
		t.Fatal(err)
	}

	state := New()
	state.Update(tm)

	it := state.ImagePlacementIterator()
	for range 2 {
		p, ok := it.Next()
		if !ok || p.Kitty.Kind != KittyVirtual {
			t.Fatalf("expected virtual placement, got (%+v, %v)", p, ok)
		}
	}
	child, ok := it.Next()
	if !ok {
		t.Fatal("missing relative child")
	}
	if child.Kitty.Kind != KittyRelative || child.ImageID != 1 || child.Kitty.PlacementID != 2 ||
		child.Layer != ImageLayerAboveText || child.X != 2 || child.Y != 3 ||
		child.Cols != 1 || child.Rows != 1 || child.Width != 10 || child.Height != 10 || child.Z != 5 {
		t.Fatalf("child = %+v", child)
	}
	if extra, ok := it.Next(); ok {
		t.Fatalf("unexpected extra placement %+v", extra)
	}

	// New placeholder further left moves the child without storage mutation.
	sc.CursorAbsolute(0, 3)
	if err := tm.PrintString("\U0010EEEE\u0305\u0305"); err != nil {
		t.Fatal(err)
	}
	state.Update(tm)
	it = state.ImagePlacementIterator()
	for range 3 {
		p, ok := it.Next()
		if !ok || p.Kitty.Kind != KittyVirtual {
			t.Fatalf("expected virtual placement, got (%+v, %v)", p, ok)
		}
	}
	moved, ok := it.Next()
	if !ok || moved.X != 1 || moved.Y != 3 {
		t.Fatalf("moved = (%+v, %v), want (1,3)", moved, ok)
	}
	if extra, ok := it.Next(); ok {
		t.Fatalf("unexpected extra placement %+v", extra)
	}

	// Without placeholder cells in the viewport the child isn't drawn.
	tm.EraseDisplay(ansi.EraseDisplayComplete, false)
	state.Update(tm)
	if n := placementCount(state); n != 0 {
		t.Fatalf("placementCount after erase = %d, want 0", n)
	}
}

// zig: terminal/render.zig: fixed: pin placement in viewport
func TestFixedPinPlacementInViewport(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.WidthPx = 100
	tm.HeightPx = 100

	sc := tm.Screens.Active()
	storage := sc.KittyImages
	addFixedImage(t, tm, 1)
	rawPin, _ := sc.Pages.Pin(point.Active.At(2, 1))
	pin := sc.Pages.TrackPin(rawPin)
	if err := storage.AddPlacement(sc.Pages, 1, 7, graphics.Placement{
		Pin:     pin,
		Columns: 3,
		Rows:    2,
		OffsetX: 4,
		OffsetY: 3,
		Z:       -5,
	}); err != nil {
		t.Fatal(err)
	}

	state := New()
	state.Update(tm)

	p := onlyPlacement(t, state)
	img := storage.ImageByID(1)
	sp := storage.Placements()[graphics.PlacementKey{
		Image: 1,
		ID:    graphics.PlacementID{External: true, ID: 7},
	}]
	geo := graphics.Geometry{Cols: tm.Cols, Rows: tm.Rows, Width: tm.WidthPx, Height: tm.HeightPx}
	gridCols, gridRows := sp.GridSize(img, geo)
	destW, destH := sp.PixelSize(img, geo)
	offX, offY := sp.CellOffset(geo)
	src := sp.SourceRect(img)

	if p.Kitty.Kind != KittyFixed || p.Kitty.PlacementID != 7 || p.ImageID != 1 || p.ImageGeneration != img.Generation {
		t.Fatalf("identity = %+v", p)
	}
	if p.X != 2 || p.Y != 1 || p.Cols != 3 || p.Rows != 2 || p.Cols != gridCols || p.Rows != gridRows {
		t.Fatalf("grid = %+v", p)
	}
	if p.OffsetX != 4 || p.OffsetY != 3 || p.OffsetX != offX || p.OffsetY != offY {
		t.Fatalf("offset = (%d,%d), want (%d,%d)", p.OffsetX, p.OffsetY, offX, offY)
	}
	if p.Width != destW || p.Height != destH {
		t.Fatalf("size = (%d,%d), want (%d,%d)", p.Width, p.Height, destW, destH)
	}
	if p.SourceX != src.X || p.SourceY != src.Y || p.SourceWidth != src.Width || p.SourceHeight != src.Height {
		t.Fatalf("source = (%d,%d,%dx%d), want %+v", p.SourceX, p.SourceY, p.SourceWidth, p.SourceHeight, src)
	}
	if p.Z != -5 || p.Layer != ImageLayerBelowText {
		t.Fatalf("z/layer = (%d, %v)", p.Z, p.Layer)
	}
}

// zig: terminal/render.zig: fixed: scrolled partially above the viewport
func TestFixedScrolledPartiallyAboveTheViewport(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, -1)
	tm.WidthPx = 100
	tm.HeightPx = 50

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 1, 0, 2, 3)

	state := New()
	state.OverscanRequest = Overscan{Above: 1}
	state.Update(tm)
	p := onlyPlacement(t, state)
	if p.X != 1 || p.Y != 0 {
		t.Fatalf("initial = (%d,%d), want (1,0)", p.X, p.Y)
	}

	// Two lines of output move it two rows up.
	tm.SetCursorPos(5, 1)
	tm.Index()
	tm.Index()
	state.Update(tm)
	if state.Overscan.Above != 1 {
		t.Fatalf("Overscan.Above = %d, want 1", state.Overscan.Above)
	}
	p = onlyPlacement(t, state)
	if p.X != 1 || p.Y != -2 || p.Cols != 2 || p.Rows != 3 || p.Width != 20 || p.Height != 30 {
		t.Fatalf("after 2 index = %+v", p)
	}

	// Scrolling viewport up moves it back down.
	tm.ScrollDelta(-1)
	state.Update(tm)
	p = onlyPlacement(t, state)
	if p.Y != -1 || p.Height != 30 {
		t.Fatalf("after scroll -1 = (%d, h=%d), want (-1, 30)", p.Y, p.Height)
	}

	// Three lines up: only overscan row shows it.
	tm.ScrollBottom()
	tm.Index()
	state.Update(tm)
	if got := onlyPlacement(t, state).Y; got != -3 {
		t.Fatalf("after 3 index y = %d, want -3", got)
	}

	// Four lines up: no longer reaches captured rows.
	tm.Index()
	state.Update(tm)
	if n := placementCount(state); n != 0 {
		t.Fatalf("after 4 index count = %d, want 0", n)
	}
}

// zig: terminal/render.zig: fixed: pin on a page above the captured rows
func TestFixedPinOnAPageAboveTheCapturedRows(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, -1)
	tm.WidthPx = 100
	tm.HeightPx = 50
	pages := tm.Screens.Active().Pages
	first := pages.First()
	pageRows := int(first.Capacity().Rows)

	addFixedImage(t, tm, 1)
	distance := pageRows + 6
	tm.SetCursorPos(5, 1)
	for range distance {
		tm.Index()
	}
	if pages.TopLeft(point.Viewport).Node != first.Next() {
		t.Fatal("viewport did not move to second page")
	}

	sc := tm.Screens.Active()
	top := pagelist.Pin{Node: first, Y: 0, X: 1}
	if err := sc.KittyImages.AddPlacement(pages, 1, 1, graphics.Placement{
		Pin:     pages.TrackPin(top),
		Columns: 1,
		Rows:    uint32(distance + 2),
	}); err != nil {
		t.Fatal(err)
	}
	if err := sc.KittyImages.AddPlacement(pages, 1, 2, graphics.Placement{
		Pin:     pages.TrackPin(top),
		Columns: 1,
		Rows:    uint32(distance),
	}); err != nil {
		t.Fatal(err)
	}

	state := New()
	state.Update(tm)

	if len(state.kitty.chunks) != 1 || state.kitty.chunks[0].node == first {
		t.Fatalf("chunks = %+v, want 1 chunk not on first page", state.kitty.chunks)
	}
	p := onlyPlacement(t, state)
	if p.Kitty.PlacementID != 1 || p.X != 1 || p.Y != -int32(distance) || p.Rows != uint32(distance+2) {
		t.Fatalf("placement = %+v", p)
	}
}

// zig: terminal/render.zig: fixed: rowIndexOfPin walks pages above and below
func TestFixedRowIndexOfPinWalksPagesAboveAndBelow(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, -1)
	tm.WidthPx = 100
	tm.HeightPx = 50
	pages := tm.Screens.Active().Pages
	first := pages.First()
	pageRows := int(first.Capacity().Rows)

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 0, 0, 1, 1)
	tm.SetCursorPos(5, 1)
	for range 2*pageRows + 10 {
		tm.Index()
	}
	middle := first.Next()
	last := middle.Next()
	tm.ScrollTop()
	tm.ScrollDelta(pageRows + 3)
	if pages.TopLeft(point.Viewport).Node != middle {
		t.Fatal("viewport not on middle page")
	}

	state := New()
	state.Update(tm)
	chunks := state.kitty.chunks
	if len(chunks) != 1 || chunks[0].node != middle || chunks[0].index != 0 || chunks[0].start != 3 {
		t.Fatalf("chunks = %+v", chunks)
	}
	const captured = 5

	expectIdx := func(name string, pin pagelist.Pin, rows uint32, vOff int32, want int, wantOK bool) {
		t.Helper()
		got, ok := rowIndexOfPin(chunks, pin, captured, rows, vOff)
		if ok != wantOK || (wantOK && got != want) {
			t.Fatalf("%s: got (%d, %v), want (%d, %v)", name, got, ok, want, wantOK)
		}
	}

	// On captured page.
	expectIdx("middle y=3", pagelist.Pin{Node: middle, Y: 3}, 1, 0, 0, true)
	expectIdx("middle y=0", pagelist.Pin{Node: middle, Y: 0}, 1, 0, -3, true)
	expectIdx("middle y=10", pagelist.Pin{Node: middle, Y: 10}, 1, 0, 7, true)

	// Above.
	above := pagelist.Pin{Node: first, Y: pageRows - 1}
	expectIdx("above reach height", above, 5, 0, -4, true)
	expectIdx("above reach offset", above, 1, 4, -4, true)
	expectIdx("above short height", above, 4, 0, 0, false)
	expectIdx("above neg offset", above, 4, -2, 0, false)
	firstTop := pagelist.Pin{Node: first, Y: 0}
	expectIdx("first top", firstTop, uint32(pageRows+4), 0, -3-pageRows, true)

	// Below.
	belowIndex := -3 + middle.Rows()
	below := pagelist.Pin{Node: last, Y: 0}
	expectIdx("below no neg offset", below, 100, 0, 0, false)
	expectIdx("below reaches bottom", below, 1, int32(captured-1-belowIndex), belowIndex, true)
	expectIdx("below just misses", below, 1, int32(captured-belowIndex), 0, false)
	below2 := pagelist.Pin{Node: last, Y: 2}
	expectIdx("below y=2", below2, 1, int32(-(belowIndex + 2)), belowIndex+2, true)
}

// zig: terminal/render.zig: fixed: region scroll moves the placement without a generation change
func TestFixedRegionScrollMovesPlacementWithoutGenerationChange(t *testing.T) {
	tm := newTerm(t, 10, 6)
	tm.WidthPx = 100
	tm.HeightPx = 60
	tm.SwitchScreenMode(terminal.Switch1049, true)

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 2, 3, 1, 1)

	state := New()
	state.Update(tm)
	if got := onlyPlacement(t, state).Y; got != 3 {
		t.Fatalf("initial y = %d, want 3", got)
	}

	const poison = 12345
	state.kitty.roots[0].placement.Width = poison

	storage := tm.Screens.Active().KittyImages
	gen := storage.Generation()
	tm.SetTopAndBottomMargin(2, 5)
	tm.SetCursorPos(5, 1)
	tm.Index()
	if storage.Generation() != gen {
		t.Fatalf("storage generation changed on region scroll")
	}
	state.Update(tm)
	p := onlyPlacement(t, state)
	if p.X != 2 || p.Y != 2 || p.Width != poison {
		t.Fatalf("after scroll = %+v, want x=2 y=2 width=%d", p, poison)
	}

	storage.MarkMutated()
	state.Update(tm)
	if got := onlyPlacement(t, state).Width; got != 10 {
		t.Fatalf("width after MarkMutated = %d, want 10", got)
	}
}

// zig: terminal/render.zig: fixed: viewport scroll does not rebuild roots
func TestFixedViewportScrollDoesNotRebuildRoots(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, -1)
	tm.WidthPx = 100
	tm.HeightPx = 50

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 0, 2, 1, 2)
	tm.SetCursorPos(5, 1)
	for range 3 {
		tm.Index()
	}

	state := New()
	state.Update(tm)
	if got := onlyPlacement(t, state).Y; got != -1 {
		t.Fatalf("initial y = %d, want -1", got)
	}
	const poison = 12345
	state.kitty.roots[0].placement.Width = poison

	tm.ScrollDelta(-2)
	state.Update(tm)
	p := onlyPlacement(t, state)
	if p.Y != 1 || p.Width != poison {
		t.Fatalf("after scroll = (y=%d, width=%d), want (1, %d)", p.Y, p.Width, poison)
	}
}

// zig: terminal/render.zig: fixed: dirty row with only fixed placements skips the slow path
func TestFixedDirtyRowWithOnlyFixedPlacementsSkipsSlowPath(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx = 100
	tm.HeightPx = 50

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 0, 1, 1, 1)

	state := New()
	state.Update(tm)
	const poison = 12345
	state.kitty.placed[0].Width = poison

	for i := range state.RowData {
		state.RowData[i].Dirty = false
	}
	pin3, _ := tm.Screens.Active().Pages.Pin(point.Active.At(0, 3))
	pin3.MarkDirty()
	state.Update(tm)
	if !state.RowData[3].Dirty {
		t.Fatal("row 3 not dirty")
	}
	if got := onlyPlacement(t, state).Width; got != poison {
		t.Fatalf("width = %d, want %d (slow path ran unexpectedly)", got, poison)
	}
}

// zig: terminal/render.zig: fixed: garbage pin is skipped
func TestFixedGarbagePinIsSkipped(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, -1)
	tm.WidthPx = 100
	tm.HeightPx = 50

	pages := tm.Screens.Active().Pages
	pageRows := int(pages.First().Capacity().Rows)
	distance := pageRows + 6
	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 0, 0, 1, uint32(distance+2))
	tm.SetCursorPos(5, 1)
	for range distance {
		tm.Index()
	}

	state := New()
	state.Update(tm)
	if got := onlyPlacement(t, state).Y; got != -int32(distance) {
		t.Fatalf("y = %d, want %d", got, -distance)
	}

	storage := tm.Screens.Active().KittyImages
	gen := storage.Generation()
	one := 1
	tm.SetScrollbackMaxLines(&one)
	if storage.Generation() != gen {
		t.Fatal("storage generation changed on prune")
	}
	if len(storage.Placements()) != 1 {
		t.Fatalf("len(placements) = %d, want 1", len(storage.Placements()))
	}
	for _, pl := range storage.Placements() {
		if !pl.Pin.Garbage {
			t.Fatal("expected placement pin to be garbage")
		}
	}
	state.Update(tm)
	if n := placementCount(state); n != 0 {
		t.Fatalf("placementCount = %d, want 0", n)
	}
}

// zig: terminal/render.zig: fixed: screen switch rebuilds roots
func TestFixedScreenSwitchRebuildsRoots(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx = 100
	tm.HeightPx = 50

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 3, 2, 1, 1)

	state := New()
	state.Update(tm)
	if got := onlyPlacement(t, state).X; got != 3 {
		t.Fatalf("x = %d, want 3", got)
	}

	tm.SwitchScreenMode(terminal.Switch1049, true)
	state.Update(tm)
	if n := placementCount(state); n != 0 {
		t.Fatalf("alt screen placementCount = %d, want 0", n)
	}

	tm.SwitchScreenMode(terminal.Switch1049, false)
	state.Update(tm)
	p := onlyPlacement(t, state)
	if p.X != 3 || p.Y != 2 {
		t.Fatalf("primary screen placement = (%d,%d), want (3,2)", p.X, p.Y)
	}
}

// zig: terminal/render.zig: fixed: relative child at parent plus positive offsets
func TestFixedRelativeChildAtParentPlusPositiveOffsets(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.WidthPx = 100
	tm.HeightPx = 100

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 2, 1, 1, 1)
	addRelativePlacement(t, tm, 2, 1, 3, 2, 2, 3)

	state := New()
	state.Update(tm)

	parent := placementByID(t, state, 1)
	if parent.Kitty.Kind != KittyFixed || parent.X != 2 || parent.Y != 1 {
		t.Fatalf("parent = %+v", parent)
	}
	child := placementByID(t, state, 2)
	if child.Kitty.Kind != KittyRelative || child.ImageID != 1 ||
		child.X != 5 || child.Y != 3 || child.Cols != 2 || child.Rows != 3 ||
		child.Width != 20 || child.Height != 30 {
		t.Fatalf("child = %+v", child)
	}
}

// zig: terminal/render.zig: fixed: relative child with negative offsets
func TestFixedRelativeChildWithNegativeOffsets(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.WidthPx = 100
	tm.HeightPx = 100

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 0, 0, 1, 1)
	addRelativePlacement(t, tm, 2, 1, -1, -1, 2, 2)

	state := New()
	state.Update(tm)

	child := placementByID(t, state, 2)
	if child.Kitty.Kind != KittyRelative || child.X != -1 || child.Y != -1 || child.Cols != 2 || child.Rows != 2 {
		t.Fatalf("child = %+v", child)
	}
}

// zig: terminal/render.zig: fixed: relative chain two levels deep
func TestFixedRelativeChainTwoLevelsDeep(t *testing.T) {
	tm := newTerm(t, 10, 10)
	tm.WidthPx = 100
	tm.HeightPx = 100

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 1, 1, 1, 1)
	addRelativePlacement(t, tm, 2, 1, 1, 1, 1, 1)
	addRelativePlacement(t, tm, 3, 2, 2, 1, 1, 1)

	state := New()
	state.Update(tm)

	child := placementByID(t, state, 2)
	if child.X != 2 || child.Y != 2 {
		t.Fatalf("child = (%d,%d), want (2,2)", child.X, child.Y)
	}
	grandchild := placementByID(t, state, 3)
	if grandchild.Kitty.Kind != KittyRelative || grandchild.X != 4 || grandchild.Y != 3 {
		t.Fatalf("grandchild = %+v, want relative (4,3)", grandchild)
	}
}

// zig: terminal/render.zig: fixed: relative to a parent above the captured rows
func TestFixedRelativeToParentAboveCapturedRows(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, -1)
	tm.WidthPx = 100
	tm.HeightPx = 50
	pages := tm.Screens.Active().Pages
	first := pages.First()
	pageRows := int(first.Capacity().Rows)

	distance := pageRows + 6
	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 1, 0, 1, 1)
	addRelativePlacement(t, tm, 2, 1, 2, int32(distance+1), 1, 1)
	tm.SetCursorPos(5, 1)
	for range distance {
		tm.Index()
	}
	if pages.TopLeft(point.Viewport).Node != first.Next() {
		t.Fatal("viewport not on second page")
	}

	state := New()
	state.Update(tm)

	if len(state.kitty.chunks) != 1 || state.kitty.chunks[0].node == first {
		t.Fatalf("chunks = %+v", state.kitty.chunks)
	}
	p := onlyPlacement(t, state)
	if p.Kitty.Kind != KittyRelative || p.Kitty.PlacementID != 2 || p.X != 3 || p.Y != 1 {
		t.Fatalf("placement = %+v, want relative id=2 (3,1)", p)
	}
}

// zig: terminal/render.zig: fixed: relative to a parent below the captured rows
func TestFixedRelativeToParentBelowCapturedRows(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, -1)
	tm.WidthPx = 100
	tm.HeightPx = 50
	pages := tm.Screens.Active().Pages
	first := pages.First()
	pageRows := int(first.Capacity().Rows)

	tm.SetCursorPos(5, 1)
	for range pageRows + 10 {
		tm.Index()
	}
	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 1, 0, 1, 1)
	parentPin, _ := pages.Pin(point.Active.At(1, 0))
	if parentPin.Node == first {
		t.Fatal("parent pin still on first page")
	}
	parentPt, _ := pages.PointFromPin(point.Screen, parentPin)
	parentY := int32(parentPt.Y)

	addRelativePlacement(t, tm, 2, 1, 1, 1-parentY, 1, 1)
	tm.ScrollTop()

	state := New()
	state.Update(tm)

	if len(state.kitty.chunks) != 1 || state.kitty.chunks[0].node != first {
		t.Fatalf("chunks = %+v", state.kitty.chunks)
	}
	p := onlyPlacement(t, state)
	if p.Kitty.Kind != KittyRelative || p.X != 2 || p.Y != 1 {
		t.Fatalf("placement = %+v, want relative (2,1)", p)
	}
}

// zig: terminal/render.zig: fixed: relative with a broken chain is not drawn
func TestFixedRelativeWithBrokenChainIsNotDrawn(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx = 100
	tm.HeightPx = 50

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 1, 1, 1, 1)
	addRelativePlacement(t, tm, 2, 99, 1, 1, 1, 1)

	state := New()
	state.Update(tm)

	p := onlyPlacement(t, state)
	if p.Kitty.PlacementID != 1 || len(state.kitty.roots) != 1 {
		t.Fatalf("placement=%+v roots=%d", p, len(state.kitty.roots))
	}
}

// zig: terminal/render.zig: fixed: relative to a parent with a garbage pin is not drawn
func TestFixedRelativeToParentWithGarbagePinIsNotDrawn(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, -1)
	tm.WidthPx = 100
	tm.HeightPx = 50

	pages := tm.Screens.Active().Pages
	pageRows := int(pages.First().Capacity().Rows)
	distance := pageRows + 6
	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 0, 0, 1, 1)
	addRelativePlacement(t, tm, 2, 1, 0, int32(distance+1), 1, 1)
	tm.SetCursorPos(5, 1)
	for range distance {
		tm.Index()
	}

	state := New()
	state.Update(tm)
	if got := onlyPlacement(t, state).Kitty.PlacementID; got != 2 {
		t.Fatalf("placement id = %d, want 2", got)
	}

	storage := tm.Screens.Active().KittyImages
	gen := storage.Generation()
	one := 1
	tm.SetScrollbackMaxLines(&one)
	if storage.Generation() != gen {
		t.Fatal("storage generation changed on prune")
	}
	parent := storage.Placements()[graphics.PlacementKey{
		Image: 1,
		ID:    graphics.PlacementID{External: true, ID: 1},
	}]
	if !parent.Pin.Garbage {
		t.Fatal("parent pin not marked garbage")
	}
	state.Update(tm)
	if n := placementCount(state); n != 0 {
		t.Fatalf("placementCount = %d, want 0", n)
	}
}

// zig: terminal/render.zig: fixed: relative moves with its parent on a region scroll
func TestFixedRelativeMovesWithItsParentOnRegionScroll(t *testing.T) {
	tm := newTerm(t, 10, 6)
	tm.WidthPx = 100
	tm.HeightPx = 60
	tm.SwitchScreenMode(terminal.Switch1049, true)

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 2, 3, 1, 1)
	addRelativePlacement(t, tm, 2, 1, 1, 1, 1, 1)

	state := New()
	state.Update(tm)
	if placementByID(t, state, 1).Y != 3 || placementByID(t, state, 2).Y != 4 {
		t.Fatal("unexpected initial positions")
	}
	placementsGen := state.ImagePlacementsGeneration()

	storage := tm.Screens.Active().KittyImages
	gen := storage.Generation()
	tm.SetTopAndBottomMargin(2, 5)
	tm.SetCursorPos(5, 1)
	tm.Index()
	if storage.Generation() != gen {
		t.Fatal("storage generation changed on region scroll")
	}
	state.Update(tm)

	parent := placementByID(t, state, 1)
	child := placementByID(t, state, 2)
	if parent.X != 2 || parent.Y != 2 || child.X != 3 || child.Y != 3 {
		t.Fatalf("parent=(%d,%d) child=(%d,%d)", parent.X, parent.Y, child.X, child.Y)
	}
	if state.ImagePlacementsGeneration() == placementsGen {
		t.Fatal("ImagePlacementsGeneration did not change")
	}
}

// zig: terminal/render.zig: placeholders: relative rooted at a virtual placement in an overscan row
func TestPlaceholdersRelativeRootedAtVirtualPlacementInOverscanRow(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, -1)
	tm.WidthPx = 100
	tm.HeightPx = 50
	tm.Modes.Set(mode.GraphemeCluster, true)

	sc := tm.Screens.Active()
	storage := sc.KittyImages
	addFixedImage(t, tm, 1)
	if err := storage.AddPlacement(sc.Pages, 1, 1, graphics.Placement{
		Columns: 1,
		Rows:    1,
	}); err != nil {
		t.Fatal(err)
	}
	addRelativePlacement(t, tm, 2, 1, 1, 2, 1, 1)

	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.Fg256, Index: 1}); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.UnderlineColor256, Index: 1}); err != nil {
		t.Fatal(err)
	}
	sc.CursorAbsolute(3, 0)
	if err := tm.PrintString("\U0010EEEE\u0305\u0305"); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.Unset}); err != nil {
		t.Fatal(err)
	}
	tm.SetCursorPos(5, 1)
	tm.Index()

	state := New()
	state.OverscanRequest = Overscan{Above: 1}
	state.Update(tm)
	if state.Overscan.Above != 1 {
		t.Fatalf("Overscan.Above = %d, want 1", state.Overscan.Above)
	}

	it := state.ImagePlacementIterator()
	parent, ok := it.Next()
	if !ok || parent.Kitty.Kind != KittyVirtual || parent.Y != -1 {
		t.Fatalf("parent = (%+v, %v), want virtual y=-1", parent, ok)
	}
	child, ok := it.Next()
	if !ok || child.Kitty.Kind != KittyRelative || child.X != 4 || child.Y != 1 {
		t.Fatalf("child = (%+v, %v), want relative (4,1)", child, ok)
	}
	if extra, ok := it.Next(); ok {
		t.Fatalf("unexpected extra placement %+v", extra)
	}
}

// zig: terminal/render.zig: placements_generation: zero without images
func TestPlacementsGenerationZeroWithoutImages(t *testing.T) {
	tm := newTerm(t, 10, 5)
	if err := tm.PrintString("hello"); err != nil {
		t.Fatal(err)
	}

	state := New()
	state.Update(tm)
	if gen := state.ImagePlacementsGeneration(); gen != 0 {
		t.Fatalf("gen = %d, want 0", gen)
	}
	if err := tm.PrintString("world"); err != nil {
		t.Fatal(err)
	}
	state.Update(tm)
	if gen := state.ImagePlacementsGeneration(); gen != 0 {
		t.Fatalf("gen after write = %d, want 0", gen)
	}
}

// zig: terminal/render.zig: placements_generation: stable on a quiet update
func TestPlacementsGenerationStableOnQuietUpdate(t *testing.T) {
	tm := newTerm(t, 10, 5)
	setupImagesGenerationScene(t, tm)

	state := New()
	state.Update(tm)
	if n := placementCount(state); n != 2 {
		t.Fatalf("count = %d, want 2", n)
	}
	gen := state.ImagePlacementsGeneration()
	if gen == 0 {
		t.Fatal("gen = 0, want non-zero")
	}

	state.Update(tm)
	if state.ImagePlacementsGeneration() != gen {
		t.Fatalf("gen changed on quiet update: %d -> %d", gen, state.ImagePlacementsGeneration())
	}
}

// zig: terminal/render.zig: placements_generation: stable across a dirty row with only fixed placements
func TestPlacementsGenerationStableAcrossDirtyRowWithOnlyFixedPlacements(t *testing.T) {
	tm := newTerm(t, 10, 5)
	tm.WidthPx = 100
	tm.HeightPx = 50
	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 0, 1, 1, 1)

	state := New()
	state.Update(tm)
	gen := state.ImagePlacementsGeneration()

	const poison = 12345
	state.kitty.placed[0].Width = poison

	pin3, _ := tm.Screens.Active().Pages.Pin(point.Active.At(0, 3))
	pin3.MarkDirty()
	state.Update(tm)
	if state.ImagePlacementsGeneration() != gen {
		t.Fatalf("gen changed: %d -> %d", gen, state.ImagePlacementsGeneration())
	}
	if got := onlyPlacement(t, state).Width; got != poison {
		t.Fatalf("width = %d, want %d", got, poison)
	}
}

// zig: terminal/render.zig: placements_generation: stable across a dirty row that has no placeholders while virtual runs exist elsewhere
func TestPlacementsGenerationStableAcrossDirtyRowWithNoPlaceholdersWhileVirtualRunsExist(t *testing.T) {
	tm := newTerm(t, 10, 5)
	setupImagesGenerationScene(t, tm)

	addRelativePlacement(t, tm, 3, 2, 1, 1, 1, 1)

	state := New()
	state.Update(tm)
	if n := placementCount(state); n != 3 {
		t.Fatalf("count = %d, want 3", n)
	}
	if state.kitty.virtualAnchors == 0 {
		t.Fatal("virtualAnchors = 0, want > 0")
	}
	gen := state.ImagePlacementsGeneration()

	for i := range state.RowData {
		state.RowData[i].Dirty = false
	}
	pin3, _ := tm.Screens.Active().Pages.Pin(point.Active.At(0, 3))
	pin3.MarkDirty()
	state.Update(tm)
	if !state.RowData[3].Dirty || state.RowData[1].Dirty {
		t.Fatalf("dirty flags: row3=%v row1=%v", state.RowData[3].Dirty, state.RowData[1].Dirty)
	}
	if state.ImagePlacementsGeneration() != gen {
		t.Fatalf("gen changed: %d -> %d", gen, state.ImagePlacementsGeneration())
	}
	if n := placementCount(state); n != 3 {
		t.Fatalf("count = %d, want 3", n)
	}
}

// zig: terminal/render.zig: placements_generation: changes when a placeholder row is overwritten with text
func TestPlacementsGenerationChangesWhenPlaceholderRowOverwrittenWithText(t *testing.T) {
	tm := newTerm(t, 10, 5)
	setupImagesGenerationScene(t, tm)

	state := New()
	state.Update(tm)
	if n := placementCount(state); n != 2 {
		t.Fatalf("count = %d, want 2", n)
	}
	gen := state.ImagePlacementsGeneration()

	tm.Screens.Active().CursorAbsolute(3, 1)
	if err := tm.PrintString("x"); err != nil {
		t.Fatal(err)
	}
	state.Update(tm)
	if state.ImagePlacementsGeneration() == gen {
		t.Fatal("gen did not change after overwriting placeholder")
	}
	p := onlyPlacement(t, state)
	if p.Kitty.Kind != KittyFixed {
		t.Fatalf("remaining placement kind = %v, want KittyFixed", p.Kitty.Kind)
	}
}

// zig: terminal/render.zig: placements_generation: changes when a placeholder run is added
func TestPlacementsGenerationChangesWhenPlaceholderRunAdded(t *testing.T) {
	tm := newTerm(t, 10, 5)
	setupImagesGenerationScene(t, tm)

	state := New()
	state.Update(tm)
	gen := state.ImagePlacementsGeneration()

	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.Fg256, Index: 1}); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetAttribute(sgr.Attribute{Kind: sgr.UnderlineColor256, Index: 2}); err != nil {
		t.Fatal(err)
	}
	tm.Screens.Active().CursorAbsolute(5, 2)
	if err := tm.PrintString("\U0010EEEE\u0305\u0305"); err != nil {
		t.Fatal(err)
	}
	state.Update(tm)
	if state.ImagePlacementsGeneration() == gen {
		t.Fatal("gen did not change after adding placeholder run")
	}
	if n := placementCount(state); n != 3 {
		t.Fatalf("count = %d, want 3", n)
	}
}

// zig: terminal/render.zig: placements_generation: changes on viewport scroll with a fixed placement
func TestPlacementsGenerationChangesOnViewportScrollWithFixedPlacement(t *testing.T) {
	tm := newTermScrollback(t, 10, 5, -1)
	tm.WidthPx = 100
	tm.HeightPx = 50

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 0, 2, 1, 2)
	tm.SetCursorPos(5, 1)
	for range 3 {
		tm.Index()
	}

	state := New()
	state.Update(tm)
	if got := onlyPlacement(t, state).Y; got != -1 {
		t.Fatalf("initial y = %d, want -1", got)
	}
	gen := state.ImagePlacementsGeneration()

	tm.ScrollDelta(-2)
	state.Update(tm)
	if got := onlyPlacement(t, state).Y; got != 1 {
		t.Fatalf("scrolled y = %d, want 1", got)
	}
	scrolled := state.ImagePlacementsGeneration()
	if scrolled == gen {
		t.Fatal("gen did not change on viewport scroll")
	}

	// Stable on a quiet update.
	state.Update(tm)
	if state.ImagePlacementsGeneration() != scrolled {
		t.Fatalf("gen changed on quiet update: %d -> %d", scrolled, state.ImagePlacementsGeneration())
	}
}

// zig: terminal/render.zig: placements_generation: changes on a storage mutation
func TestPlacementsGenerationChangesOnStorageMutation(t *testing.T) {
	tm := newTerm(t, 10, 5)
	setupImagesGenerationScene(t, tm)

	state := New()
	state.Update(tm)
	gen := state.ImagePlacementsGeneration()

	// Add a placement.
	addFixedPlacement(t, tm, 4, 5, 0, 1, 1)
	state.Update(tm)
	if state.ImagePlacementsGeneration() == gen || placementCount(state) != 3 {
		t.Fatalf("after add: gen=%d count=%d", state.ImagePlacementsGeneration(), placementCount(state))
	}
	gen = state.ImagePlacementsGeneration()

	// Delete it again.
	sc := tm.Screens.Active()
	storage := sc.KittyImages
	storage.Delete(graphics.View{
		Pages:    sc.Pages,
		Geometry: graphics.Geometry{Cols: tm.Cols, Rows: tm.Rows, Width: tm.WidthPx, Height: tm.HeightPx},
		CursorX:  sc.Cursor.X,
		CursorY:  sc.Cursor.Y,
		Region:   tm.Region,
	}, graphics.Delete{
		What:        graphics.DeleteByID,
		Identifiers: graphics.Identifiers{ImageID: 1, PlacementID: 4},
	})
	state.Update(tm)
	if state.ImagePlacementsGeneration() == gen || placementCount(state) != 2 {
		t.Fatalf("after delete: gen=%d count=%d", state.ImagePlacementsGeneration(), placementCount(state))
	}
	gen = state.ImagePlacementsGeneration()

	// Any mutation, even one that doesn't move anything.
	storage.MarkMutated()
	state.Update(tm)
	if state.ImagePlacementsGeneration() == gen {
		t.Fatal("gen did not change after MarkMutated")
	}
}

// zig: terminal/render.zig: placements_generation: changes on a region scroll that moves a fixed placement
func TestPlacementsGenerationChangesOnRegionScrollMovingFixedPlacement(t *testing.T) {
	tm := newTerm(t, 10, 6)
	tm.WidthPx = 100
	tm.HeightPx = 60
	tm.SwitchScreenMode(terminal.Switch1049, true)

	addFixedImage(t, tm, 1)
	addFixedPlacement(t, tm, 1, 2, 3, 1, 1)

	state := New()
	state.Update(tm)
	if got := onlyPlacement(t, state).Y; got != 3 {
		t.Fatalf("initial y = %d, want 3", got)
	}
	gen := state.ImagePlacementsGeneration()

	storage := tm.Screens.Active().KittyImages
	storageGen := storage.Generation()
	tm.SetTopAndBottomMargin(2, 5)
	tm.SetCursorPos(5, 1)
	tm.Index()
	if storage.Generation() != storageGen {
		t.Fatal("storage generation changed on region scroll")
	}
	state.Update(tm)
	if got := onlyPlacement(t, state).Y; got != 2 {
		t.Fatalf("scrolled y = %d, want 2", got)
	}
	if state.ImagePlacementsGeneration() == gen {
		t.Fatal("ImagePlacementsGeneration did not change")
	}
}
