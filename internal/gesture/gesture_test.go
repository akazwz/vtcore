// Ported from Ghostty src/terminal/SelectionGesture.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package gesture

import (
	"math"
	"testing"
	"time"

	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/terminal"
)

func init() {
	page.SlowChecks = true
}

func newTerm(t *testing.T, cols, rows int) *terminal.Terminal {
	t.Helper()
	return newTermOpts(t, terminal.DefaultOptions(cols, rows))
}

func newTermScrollback(t *testing.T, cols, rows, bytes int) *terminal.Terminal {
	t.Helper()
	o := terminal.DefaultOptions(cols, rows)
	o.MaxScrollbackBytes = &bytes
	if bytes < 0 {
		o.MaxScrollbackBytes = nil
	}
	return newTermOpts(t, o)
}

func newTermOpts(t *testing.T, o terminal.Options) *terminal.Terminal {
	t.Helper()
	tm, err := terminal.New(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if !t.Failed() {
			checkTerm(tm)
		}
	})
	return tm
}

func checkTerm(tm *terminal.Terminal) {
	for _, k := range [...]screen.Key{screen.Primary, screen.Alternate} {
		s := tm.Screens.Get(k)
		if s == nil {
			continue
		}
		s.AssertIntegrity()
		s.Pages.AssertIntegrity()
		for n := s.Pages.First(); n != nil; n = n.Next() {
			n.PagePreservingState().AssertIntegrity()
		}
	}
}

func printStr(t *testing.T, tm *terminal.Terminal, s string) {
	t.Helper()
	if err := tm.PrintString(s); err != nil {
		t.Fatal(err)
	}
}

func testPin(t *testing.T, tm *terminal.Terminal, x, y int) pagelist.Pin {
	t.Helper()
	p, ok := tm.Screen().Pages.Pin(point.Active.At(x, y))
	if !ok {
		t.Fatalf("no active pin at (%d, %d)", x, y)
	}
	return p
}

func testPress(t *testing.T, tm *terminal.Terminal, x, y int, ts time.Time) Press {
	t.Helper()
	return Press{
		Time:           ts,
		Pin:            testPin(t, tm, x, y),
		X:              float64(x),
		Y:              float64(y),
		MaxDistance:    1,
		RepeatInterval: math.MaxInt64,
	}
}

func testDrag(t *testing.T, tm *terminal.Terminal, x, y int, xpos, ypos float64) Drag {
	t.Helper()
	return Drag{
		Pin: testPin(t, tm, x, y),
		X:   xpos,
		Y:   ypos,
		Geometry: Geometry{
			Columns:     5,
			CellWidth:   10,
			PaddingLeft: 0,
			Height:      100,
		},
	}
}

func testAutoscrollTick(vp point.Coordinate, xpos, ypos float64) AutoscrollTick {
	return AutoscrollTick{
		Viewport: vp,
		X:        xpos,
		Y:        ypos,
		Geometry: Geometry{
			Columns:     5,
			CellWidth:   10,
			PaddingLeft: 0,
			Height:      100,
		},
	}
}

func expectSel(t *testing.T, got screen.Selection, ok bool, want screen.Selection) {
	t.Helper()
	if !ok {
		t.Fatalf("got no selection, want %+v", want)
	}
	if !got.Eql(want) {
		t.Fatalf("got selection (%+v..%+v rect=%v), want (%+v..%+v rect=%v)",
			got.Start(), got.End(), got.Rectangle,
			want.Start(), want.End(), want.Rectangle)
	}
}

func expectNoSel(t *testing.T, got screen.Selection, ok bool) {
	t.Helper()
	if ok {
		t.Fatalf("got selection (%+v..%+v rect=%v), want none", got.Start(), got.End(), got.Rectangle)
	}
}

func testDragSelection(
	t *testing.T,
	clickX float64, clickY int,
	dragX float64, dragY int,
	startX, startY int,
	endX, endY int,
	rect bool,
) {
	t.Helper()
	geo := Geometry{
		Columns:     10,
		CellWidth:   10,
		PaddingLeft: 5,
		Height:      110,
	}
	zero := 0
	s := screen.New(screen.Options{Cols: 10, Rows: 5, MaxScrollbackBytes: &zero})

	clickPin, ok := s.Pages.Pin(point.Viewport.At(int(math.Floor(clickX)), clickY))
	if !ok {
		t.Fatal("missing clickPin")
	}
	dragPin, ok := s.Pages.Pin(point.Viewport.At(int(math.Floor(dragX)), dragY))
	if !ok {
		t.Fatal("missing dragPin")
	}

	cellW := float64(geo.CellWidth)
	clickXPos := uint32(math.Floor(clickX*cellW)) + geo.PaddingLeft
	dragXPos := uint32(math.Floor(dragX*cellW)) + geo.PaddingLeft

	startPin, ok := s.Pages.Pin(point.Viewport.At(startX, startY))
	if !ok {
		t.Fatal("missing startPin")
	}
	endPin, ok := s.Pages.Pin(point.Viewport.At(endX, endY))
	if !ok {
		t.Fatal("missing endPin")
	}

	got, ok := dragSelection(clickPin, dragPin, clickXPos, dragXPos, rect, geo)
	expectSel(t, got, ok, screen.NewSelection(startPin, endPin, rect))
}

func testDragSelectionIsNull(
	t *testing.T,
	clickX float64, clickY int,
	dragX float64, dragY int,
	rect bool,
) {
	t.Helper()
	geo := Geometry{
		Columns:     10,
		CellWidth:   10,
		PaddingLeft: 5,
		Height:      110,
	}
	zero := 0
	s := screen.New(screen.Options{Cols: 10, Rows: 5, MaxScrollbackBytes: &zero})

	clickPin, ok := s.Pages.Pin(point.Viewport.At(int(math.Floor(clickX)), clickY))
	if !ok {
		t.Fatal("missing clickPin")
	}
	dragPin, ok := s.Pages.Pin(point.Viewport.At(int(math.Floor(dragX)), dragY))
	if !ok {
		t.Fatal("missing dragPin")
	}

	cellW := float64(geo.CellWidth)
	clickXPos := uint32(math.Floor(clickX*cellW)) + geo.PaddingLeft
	dragXPos := uint32(math.Floor(dragX*cellW)) + geo.PaddingLeft

	got, ok := dragSelection(clickPin, dragPin, clickXPos, dragXPos, rect, geo)
	expectNoSel(t, got, ok)
}

// zig: terminal/SelectionGesture.zig: SelectionGesture drag selection logic
func TestDragSelectionLogic(t *testing.T) {
	// -- LTR
	// single cell selection
	testDragSelection(t, 3.0, 3, 3.9, 3, 3, 3, 3, 3, false)
	// including click and drag pin cells
	testDragSelection(t, 3.0, 3, 5.9, 3, 3, 3, 5, 3, false)
	// including click pin cell but not drag pin cell
	testDragSelection(t, 3.0, 3, 5.0, 3, 3, 3, 4, 3, false)
	// including drag pin cell but not click pin cell
	testDragSelection(t, 3.9, 3, 5.9, 3, 4, 3, 5, 3, false)
	// including neither click nor drag pin cells
	testDragSelection(t, 3.9, 3, 5.0, 3, 4, 3, 4, 3, false)
	// empty selection (single cell on only left half)
	testDragSelectionIsNull(t, 3.0, 3, 3.1, 3, false)
	// empty selection (single cell on only right half)
	testDragSelectionIsNull(t, 3.8, 3, 3.9, 3, false)
	// empty selection (between two cells, not crossing threshold)
	testDragSelectionIsNull(t, 3.9, 3, 4.0, 3, false)

	// -- RTL
	// single cell selection
	testDragSelection(t, 3.9, 3, 3.0, 3, 3, 3, 3, 3, false)
	// including click and drag pin cells
	testDragSelection(t, 5.9, 3, 3.0, 3, 5, 3, 3, 3, false)
	// including click pin cell but not drag pin cell
	testDragSelection(t, 5.9, 3, 3.9, 3, 5, 3, 4, 3, false)
	// including drag pin cell but not click pin cell
	testDragSelection(t, 5.0, 3, 3.0, 3, 4, 3, 3, 3, false)
	// including neither click nor drag pin cells
	testDragSelection(t, 5.0, 3, 3.9, 3, 4, 3, 4, 3, false)
	// empty selection (single cell on only left half)
	testDragSelectionIsNull(t, 3.1, 3, 3.0, 3, false)
	// empty selection (single cell on only right half)
	testDragSelectionIsNull(t, 3.9, 3, 3.8, 3, false)
	// empty selection (between two cells, not crossing threshold)
	testDragSelectionIsNull(t, 4.0, 3, 3.9, 3, false)

	// -- Wrapping
	// LTR, wrap excluded cells
	testDragSelection(t, 9.9, 2, 0.0, 4, 0, 3, 9, 3, false)
	// RTL, wrap excluded cells
	testDragSelection(t, 0.0, 4, 9.9, 2, 9, 3, 0, 3, false)
}

// zig: terminal/SelectionGesture.zig: SelectionGesture rectangle drag selection logic
func TestRectangleDragSelectionLogic(t *testing.T) {
	// -- LTR
	// single column selection
	testDragSelection(t, 3.0, 2, 3.9, 4, 3, 2, 3, 4, true)
	// including click and drag pin columns
	testDragSelection(t, 3.0, 2, 5.9, 4, 3, 2, 5, 4, true)
	// including click pin column but not drag pin column
	testDragSelection(t, 3.0, 2, 5.0, 4, 3, 2, 4, 4, true)
	// including drag pin column but not click pin column
	testDragSelection(t, 3.9, 2, 5.9, 4, 4, 2, 5, 4, true)
	// including neither click nor drag pin columns
	testDragSelection(t, 3.9, 2, 5.0, 4, 4, 2, 4, 4, true)
	// empty selection (single column on only left half)
	testDragSelectionIsNull(t, 3.0, 2, 3.1, 4, true)
	// empty selection (single column on only right half)
	testDragSelectionIsNull(t, 3.8, 2, 3.9, 4, true)
	// empty selection (between two columns, not crossing threshold)
	testDragSelectionIsNull(t, 3.9, 2, 4.0, 4, true)

	// -- RTL
	// single column selection
	testDragSelection(t, 3.9, 2, 3.0, 4, 3, 2, 3, 4, true)
	// including click and drag pin columns
	testDragSelection(t, 5.9, 2, 3.0, 4, 5, 2, 3, 4, true)
	// including click pin column but not drag pin column
	testDragSelection(t, 5.9, 2, 3.9, 4, 5, 2, 4, 4, true)
	// including drag pin column but not click pin column
	testDragSelection(t, 5.0, 2, 3.0, 4, 4, 2, 3, 4, true)
	// including neither click nor drag pin columns
	testDragSelection(t, 5.0, 2, 3.9, 4, 4, 2, 4, 4, true)
	// empty selection (single column on only left half)
	testDragSelectionIsNull(t, 3.1, 2, 3.0, 4, true)
	// empty selection (single column on only right half)
	testDragSelectionIsNull(t, 3.9, 2, 3.8, 4, true)
	// empty selection (between two columns, not crossing threshold)
	testDragSelectionIsNull(t, 4.0, 2, 3.9, 4, true)

	// -- Wrapping
	// LTR, do not wrap
	testDragSelection(t, 9.9, 2, 0.0, 4, 9, 2, 0, 4, true)
	// RTL, do not wrap
	testDragSelection(t, 0.0, 4, 9.9, 2, 0, 4, 9, 2, true)
}

// zig: terminal/SelectionGesture.zig: SelectionGesture press records initial click
func TestPressRecordsInitialClick(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	g.Press(tm, testPress(t, tm, 1, 2, ts))

	if g.Count() != 1 {
		t.Fatalf("count = %d, want 1", g.Count())
	}
	if !g.time.Equal(ts) {
		t.Fatalf("time = %v, want %v", g.time, ts)
	}
	if g.x != 1 || g.y != 2 {
		t.Fatalf("pos = (%v, %v), want (1, 2)", g.x, g.y)
	}
	if g.Dragged() {
		t.Fatal("dragged = true, want false")
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture press returns standard click selections
func TestPressReturnsStandardClickSelections(t *testing.T) {
	tm := newTerm(t, 20, 5)
	printStr(t, tm, "alpha beta\none two")

	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	ev := testPress(t, tm, 1, 0, ts)
	ev.WordBoundaries = []uint32{' '}

	sel, ok := g.Press(tm, ev)
	expectNoSel(t, sel, ok)

	sel, ok = g.Press(tm, ev)
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 4, 0), false))

	sel, ok = g.Press(tm, ev)
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 19, 0), false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture press behaviors choose press and drag behavior
func TestPressBehaviorsChoosePressAndDragBehavior(t *testing.T) {
	tm := newTerm(t, 20, 5)
	printStr(t, tm, "alpha beta\none two\nthree four")

	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	ev := testPress(t, tm, 1, 0, ts)
	ev.Behaviors = &[3]Behavior{Cell, Line, Word}
	ev.WordBoundaries = []uint32{' '}

	g.Press(tm, ev)
	if g.behavior != Cell {
		t.Fatalf("behavior = %v, want Cell", g.behavior)
	}

	sel, ok := g.Press(tm, ev)
	if g.behavior != Line {
		t.Fatalf("behavior = %v, want Line", g.behavior)
	}
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 19, 0), false))

	dragSel, ok := g.Drag(tm, testDrag(t, tm, 2, 2, 20, 50))
	expectSel(t, dragSel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 19, 2), false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture output behavior selects and drags semantic output
func TestOutputBehaviorSelectsAndDragsSemanticOutput(t *testing.T) {
	tm := newTerm(t, 10, 6)
	sc := tm.Screen()
	sc.CursorSetOutput()
	printStr(t, tm, "out1\n")
	sc.CursorSetPrompt(osc.PromptInitial)
	printStr(t, tm, "$ ")
	sc.CursorSetInput(false)
	printStr(t, tm, "cmd\n")
	sc.CursorSetOutput()
	printStr(t, tm, "out2")

	var g Selection
	defer g.Reset(tm)

	ev := testPress(t, tm, 1, 0, time.Now())
	ev.Behaviors = &[3]Behavior{Output, Word, Line}

	pressSel, ok := g.Press(tm, ev)
	if g.behavior != Output {
		t.Fatalf("behavior = %v, want Output", g.behavior)
	}
	expectSel(t, pressSel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 3, 0), false))

	dragSel, ok := g.Drag(tm, testDrag(t, tm, 1, 2, 10, 50))
	expectSel(t, dragSel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 3, 2), false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture drag returns selection and records autoscroll
func TestDragReturnsSelectionAndRecordsAutoscroll(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ev := testPress(t, tm, 1, 1, time.Now())
	ev.X = 10
	g.Press(tm, ev)

	sel, ok := g.Drag(tm, testDrag(t, tm, 3, 1, 39, 50))
	if g.Autoscroll() != AutoscrollNone {
		t.Fatalf("autoscroll = %v, want none", g.Autoscroll())
	}
	if !g.Dragged() {
		t.Fatal("dragged = false, want true")
	}
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 1, 1), testPin(t, tm, 3, 1), false))

	g.Drag(tm, testDrag(t, tm, 3, 1, 39, 1))
	if g.Autoscroll() != AutoscrollUp {
		t.Fatalf("autoscroll = %v, want up", g.Autoscroll())
	}

	g.Drag(tm, testDrag(t, tm, 3, 1, 39, 100))
	if g.Autoscroll() != AutoscrollDown {
		t.Fatalf("autoscroll = %v, want down", g.Autoscroll())
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture drag clamps unrepresentable positions
func TestDragClampsUnrepresentablePositions(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ev := testPress(t, tm, 1, 1, time.Now())
	ev.X = 10
	g.Press(tm, ev)

	pos, ok := g.Drag(tm, testDrag(t, tm, 1, 1, math.Inf(1), 50))
	if !ok {
		t.Fatal("expected selection for +Inf")
	}
	wantPin := testPin(t, tm, 1, 1)
	if !wantPin.Eql(pos.Start()) || !wantPin.Eql(pos.End()) {
		t.Fatalf("got (%+v..%+v), want (%+v..%+v)", pos.Start(), pos.End(), wantPin, wantPin)
	}

	sel, ok := g.Drag(tm, testDrag(t, tm, 1, 1, math.NaN(), 50))
	expectNoSel(t, sel, ok)
}

// zig: terminal/SelectionGesture.zig: SelectionGesture drag saturates overflowing geometry
func TestDragSaturatesOverflowingGeometry(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	g.Press(tm, testPress(t, tm, 1, 1, time.Now()))
	d := testDrag(t, tm, 1, 1, 10, 50)
	d.Geometry.Columns = math.MaxUint32
	d.Geometry.CellWidth = math.MaxUint32
	sel, ok := g.Drag(tm, d)
	expectNoSel(t, sel, ok)
}

// zig: terminal/SelectionGesture.zig: SelectionGesture drag rejects empty geometry
func TestDragRejectsEmptyGeometry(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	g.Press(tm, testPress(t, tm, 1, 1, time.Now()))
	d := testDrag(t, tm, 1, 1, 10, 50)
	d.Geometry.Columns = 0
	d.Geometry.CellWidth = 0
	sel, ok := g.Drag(tm, d)
	expectNoSel(t, sel, ok)
}

// zig: terminal/SelectionGesture.zig: SelectionGesture release clears autoscroll and records drag
func TestReleaseClearsAutoscrollAndRecordsDrag(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	g.Press(tm, testPress(t, tm, 1, 1, time.Now()))
	if g.Dragged() {
		t.Fatal("dragged = true, want false")
	}

	g.Drag(tm, testDrag(t, tm, 1, 1, 10, 1))
	if g.Autoscroll() != AutoscrollUp {
		t.Fatalf("autoscroll = %v, want up", g.Autoscroll())
	}
	if g.Dragged() {
		t.Fatal("dragged = true, want false")
	}

	p := testPin(t, tm, 2, 1)
	g.Release(tm, Release{Pin: &p})
	if g.Autoscroll() != AutoscrollNone {
		t.Fatalf("autoscroll = %v, want none", g.Autoscroll())
	}
	if !g.Dragged() {
		t.Fatal("dragged = false, want true")
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture release with invalidated click records drag
func TestReleaseWithInvalidatedClickRecordsDrag(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	g.Press(tm, testPress(t, tm, 1, 1, time.Now()))
	if g.Dragged() {
		t.Fatal("dragged = true, want false")
	}

	tm.Screens.GetInit(screen.Alternate, screen.Options{Cols: tm.Cols, Rows: tm.Rows})
	tm.Screens.Switch(screen.Alternate)

	p := testPin(t, tm, 1, 1)
	g.Release(tm, Release{Pin: &p})
	if !g.Dragged() {
		t.Fatal("dragged = false, want true")
	}
	if g.Autoscroll() != AutoscrollNone {
		t.Fatalf("autoscroll = %v, want none", g.Autoscroll())
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture same-cell threshold selection records drag
func TestSameCellThresholdSelectionRecordsDrag(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ev := testPress(t, tm, 1, 1, time.Now())
	ev.X = 10
	g.Press(tm, ev)
	if g.Dragged() {
		t.Fatal("dragged = true, want false")
	}

	sel, ok := g.Drag(tm, testDrag(t, tm, 1, 1, 19, 50))
	if !g.Dragged() {
		t.Fatal("dragged = false, want true")
	}
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 1, 1), testPin(t, tm, 1, 1), false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture drag without press returns null
func TestDragWithoutPressReturnsNull(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	sel, ok := g.Drag(tm, testDrag(t, tm, 1, 1, 10, 50))
	expectNoSel(t, sel, ok)
	if g.Autoscroll() != AutoscrollNone {
		t.Fatalf("autoscroll = %v, want none", g.Autoscroll())
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture drag autoscroll edge boundaries
func TestDragAutoscrollEdgeBoundaries(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ev := testPress(t, tm, 1, 1, time.Now())
	ev.X = 10
	g.Press(tm, ev)

	g.Drag(tm, testDrag(t, tm, 2, 1, 20, 1))
	if g.Autoscroll() != AutoscrollUp {
		t.Fatalf("autoscroll at y=1 = %v, want up", g.Autoscroll())
	}

	g.Drag(tm, testDrag(t, tm, 2, 1, 20, 1.1))
	if g.Autoscroll() != AutoscrollNone {
		t.Fatalf("autoscroll at y=1.1 = %v, want none", g.Autoscroll())
	}

	g.Drag(tm, testDrag(t, tm, 2, 1, 20, 99))
	if g.Autoscroll() != AutoscrollNone {
		t.Fatalf("autoscroll at y=99 = %v, want none", g.Autoscroll())
	}

	g.Drag(tm, testDrag(t, tm, 2, 1, 20, 99.1))
	if g.Autoscroll() != AutoscrollDown {
		t.Fatalf("autoscroll at y=99.1 = %v, want down", g.Autoscroll())
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture autoscroll tick scrolls and continues drag
func TestAutoscrollTickScrollsAndContinuesDrag(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ev := testPress(t, tm, 1, 1, time.Now())
	ev.X = 10
	g.Press(tm, ev)

	g.Drag(tm, testDrag(t, tm, 3, 1, 39, 100))
	if g.Autoscroll() != AutoscrollDown {
		t.Fatalf("autoscroll = %v, want down", g.Autoscroll())
	}

	sel, ok := g.AutoscrollTick(tm, testAutoscrollTick(point.Coordinate{X: 3, Y: 2}, 39, 100))
	if g.Autoscroll() != AutoscrollDown {
		t.Fatalf("autoscroll = %v, want down", g.Autoscroll())
	}
	if !g.Dragged() {
		t.Fatal("dragged = false, want true")
	}
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 1, 1), testPin(t, tm, 3, 2), false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture autoscroll tick resolves drag pin after scrolling
func TestAutoscrollTickResolvesDragPinAfterScrolling(t *testing.T) {
	tm := newTermScrollback(t, 5, 3, 10)
	printStr(t, tm, "1111\n2222\n3333\n4444\n5555")
	tm.ScrollDelta(-2)

	var g Selection
	defer g.Reset(tm)

	ev := testPress(t, tm, 1, 1, time.Now())
	ev.X = 10
	g.Press(tm, ev)

	g.Drag(tm, testDrag(t, tm, 3, 2, 39, 100))
	if g.Autoscroll() != AutoscrollDown {
		t.Fatalf("autoscroll = %v, want down", g.Autoscroll())
	}

	vp := point.Coordinate{X: 3, Y: 2}
	prePin, ok := tm.Screen().Pages.Pin(point.Point{Tag: point.Viewport, Coordinate: vp})
	if !ok {
		t.Fatal("missing prePin")
	}
	sel, ok := g.AutoscrollTick(tm, testAutoscrollTick(vp, 39, 100))
	postPin, ok2 := tm.Screen().Pages.Pin(point.Point{Tag: point.Viewport, Coordinate: vp})
	if !ok2 {
		t.Fatal("missing postPin")
	}

	if prePin.Eql(postPin) {
		t.Fatal("expected viewport pin to move after scrolling")
	}
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 1, 1), postPin, false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture autoscroll tick stops with invalidated click
func TestAutoscrollTickStopsWithInvalidatedClick(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ev := testPress(t, tm, 1, 1, time.Now())
	ev.X = 10
	g.Press(tm, ev)

	g.Drag(tm, testDrag(t, tm, 2, 1, 20, 1))
	if g.Autoscroll() != AutoscrollUp {
		t.Fatalf("autoscroll = %v, want up", g.Autoscroll())
	}

	tm.Screens.GetInit(screen.Alternate, screen.Options{Cols: tm.Cols, Rows: tm.Rows})
	tm.Screens.Switch(screen.Alternate)

	sel, ok := g.AutoscrollTick(tm, testAutoscrollTick(point.Coordinate{X: 2, Y: 1}, 20, 1))
	expectNoSel(t, sel, ok)
	if g.Autoscroll() != AutoscrollNone {
		t.Fatalf("autoscroll = %v, want none", g.Autoscroll())
	}
	if g.Count() != 0 {
		t.Fatalf("count = %d, want 0", g.Count())
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture deep press selects word and consumes drag
func TestDeepPressSelectsWordAndConsumesDrag(t *testing.T) {
	tm := newTerm(t, 20, 5)
	printStr(t, tm, "alpha beta")

	var g Selection
	defer g.Reset(tm)

	g.Press(tm, testPress(t, tm, 1, 0, time.Now()))
	g.Drag(tm, testDrag(t, tm, 1, 0, 10, 1))
	if g.Autoscroll() != AutoscrollUp {
		t.Fatalf("autoscroll = %v, want up", g.Autoscroll())
	}

	sel, ok := g.DeepPress(tm, DeepPress{WordBoundaries: []uint32{' '}})
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 4, 0), false))
	if g.Count() != 0 {
		t.Fatalf("count = %d, want 0", g.Count())
	}
	if !g.time.IsZero() {
		t.Fatalf("time = %v, want zero", g.time)
	}
	if !g.Dragged() {
		t.Fatal("dragged = false, want true")
	}
	if g.Autoscroll() != AutoscrollNone {
		t.Fatalf("autoscroll = %v, want none", g.Autoscroll())
	}
	if g.pin != nil {
		t.Fatal("pin != nil, want nil")
	}

	dragSel, ok := g.Drag(tm, testDrag(t, tm, 7, 0, 70, 50))
	expectNoSel(t, dragSel, ok)
	p := testPin(t, tm, 7, 0)
	g.Release(tm, Release{Pin: &p})
	if !g.Dragged() {
		t.Fatal("dragged = false, want true")
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture drag with invalidated click returns null
func TestDragWithInvalidatedClickReturnsNull(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ev := testPress(t, tm, 1, 1, time.Now())
	ev.X = 10
	g.Press(tm, ev)

	g.Drag(tm, testDrag(t, tm, 2, 1, 20, 1))
	if g.Autoscroll() != AutoscrollUp {
		t.Fatalf("autoscroll = %v, want up", g.Autoscroll())
	}

	tm.Screens.GetInit(screen.Alternate, screen.Options{Cols: tm.Cols, Rows: tm.Rows})
	tm.Screens.Switch(screen.Alternate)

	sel, ok := g.Drag(tm, testDrag(t, tm, 2, 1, 20, 50))
	expectNoSel(t, sel, ok)
	if g.Autoscroll() != AutoscrollUp {
		t.Fatalf("autoscroll = %v, want up", g.Autoscroll())
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture double-click drag selects by word
func TestDoubleClickDragSelectsByWord(t *testing.T) {
	tm := newTerm(t, 20, 5)
	printStr(t, tm, "alpha beta gamma")

	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	g.Press(tm, testPress(t, tm, 1, 0, ts))
	g.Press(tm, testPress(t, tm, 1, 0, ts))

	d := testDrag(t, tm, 7, 0, 70, 50)
	d.WordBoundaries = []uint32{' '}
	sel, ok := g.Drag(tm, d)
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 9, 0), false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture double-click drag selects by word backwards
func TestDoubleClickDragSelectsByWordBackwards(t *testing.T) {
	tm := newTerm(t, 20, 5)
	printStr(t, tm, "alpha beta gamma")

	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	g.Press(tm, testPress(t, tm, 7, 0, ts))
	g.Press(tm, testPress(t, tm, 7, 0, ts))

	d := testDrag(t, tm, 1, 0, 10, 50)
	d.WordBoundaries = []uint32{' '}
	sel, ok := g.Drag(tm, d)
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 9, 0), false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture double-click drag on empty cell selects nearest word
func TestDoubleClickDragOnEmptyCellSelectsNearestWord(t *testing.T) {
	tm := newTerm(t, 20, 5)
	printStr(t, tm, "alpha beta")

	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	g.Press(tm, testPress(t, tm, 1, 0, ts))
	g.Press(tm, testPress(t, tm, 1, 0, ts))

	d := testDrag(t, tm, 15, 0, 150, 50)
	d.WordBoundaries = []uint32{' '}
	sel, ok := g.Drag(tm, d)
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 9, 0), false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture triple-click drag selects by line
func TestTripleClickDragSelectsByLine(t *testing.T) {
	tm := newTerm(t, 20, 5)
	printStr(t, tm, "alpha beta\none two\nthree four")

	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	g.Press(tm, testPress(t, tm, 1, 0, ts))
	g.Press(tm, testPress(t, tm, 1, 0, ts))
	g.Press(tm, testPress(t, tm, 1, 0, ts))

	sel, ok := g.Drag(tm, testDrag(t, tm, 2, 2, 20, 50))
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 19, 2), false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture triple-click drag selects by line backwards
func TestTripleClickDragSelectsByLineBackwards(t *testing.T) {
	tm := newTerm(t, 20, 5)
	printStr(t, tm, "alpha beta\none two\nthree four")

	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	g.Press(tm, testPress(t, tm, 2, 2, ts))
	g.Press(tm, testPress(t, tm, 2, 2, ts))
	g.Press(tm, testPress(t, tm, 2, 2, ts))

	sel, ok := g.Drag(tm, testDrag(t, tm, 1, 0, 10, 50))
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 19, 2), false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture triple-click keeps indentation
func TestTripleClickKeepsIndentation(t *testing.T) {
	tm := newTerm(t, 20, 5)
	printStr(t, tm, "    let x = 1;\n        y();")

	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	g.Press(tm, testPress(t, tm, 6, 0, ts))
	g.Press(tm, testPress(t, tm, 6, 0, ts))
	sel, ok := g.Press(tm, testPress(t, tm, 6, 0, ts))
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 19, 0), false))

	sel, ok = g.Drag(tm, testDrag(t, tm, 2, 1, 20, 50))
	if !ok {
		t.Fatal("no selection")
	}
	if got := tm.Screen().SelectionString(sel, true, nil); got != "    let x = 1;\n        y();" {
		t.Fatalf("got %q", got)
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture triple-click drag extends selection through blank line
func TestTripleClickDragExtendsSelectionThroughBlankLine(t *testing.T) {
	tm := newTerm(t, 20, 5)
	printStr(t, tm, "alpha beta")

	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	g.Press(tm, testPress(t, tm, 1, 0, ts))
	g.Press(tm, testPress(t, tm, 1, 0, ts))
	g.Press(tm, testPress(t, tm, 1, 0, ts))

	sel, ok := g.Drag(tm, testDrag(t, tm, 2, 1, 20, 50))
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 19, 1), false))
}

// zig: terminal/SelectionGesture.zig: SelectionGesture repeat increments click count
func TestRepeatIncrementsClickCount(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	g.Press(tm, testPress(t, tm, 1, 1, ts))
	g.Press(tm, testPress(t, tm, 1, 1, ts))

	if g.Count() != 2 {
		t.Fatalf("count = %d, want 2", g.Count())
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture repeat clamps at triple click
func TestRepeatClampsAtTripleClick(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	for range 4 {
		g.Press(tm, testPress(t, tm, 1, 1, ts))
	}

	if g.Count() != 3 {
		t.Fatalf("count = %d, want 3", g.Count())
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture null initial time stays single click
func TestNullInitialTimeStaysSingleClick(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	g.Press(tm, testPress(t, tm, 1, 1, time.Time{}))
	g.Press(tm, testPress(t, tm, 1, 1, time.Now()))

	if g.Count() != 1 {
		t.Fatalf("count = %d, want 1", g.Count())
	}
	if g.time.IsZero() {
		t.Fatal("time is zero, want non-zero")
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture null repeat time stays single click
func TestNullRepeatTimeStaysSingleClick(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	g.Press(tm, testPress(t, tm, 1, 1, time.Now()))
	g.Press(tm, testPress(t, tm, 1, 1, time.Time{}))

	if g.Count() != 1 {
		t.Fatalf("count = %d, want 1", g.Count())
	}
	if !g.time.IsZero() {
		t.Fatalf("time = %v, want zero", g.time)
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture distant press resets click count
func TestDistantPressResetsClickCount(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	g.Press(tm, testPress(t, tm, 1, 1, ts))
	g.Press(tm, testPress(t, tm, 4, 1, ts))

	if g.Count() != 1 {
		t.Fatalf("count = %d, want 1", g.Count())
	}
	if g.x != 4 {
		t.Fatalf("x = %v, want 4", g.x)
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture expired repeat resets click count
func TestExpiredRepeatResetsClickCount(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	now := time.Now()
	ev := testPress(t, tm, 1, 1, now)
	ev.RepeatInterval = 0
	g.Press(tm, ev)

	ev.Time = now.Add(time.Millisecond)
	g.Press(tm, ev)

	if g.Count() != 1 {
		t.Fatalf("count = %d, want 1", g.Count())
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture backwards repeat time resets click count
func TestBackwardsRepeatTimeResetsClickCount(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	now := time.Now()
	earlier := now.Add(time.Second)
	later := now.Add(2 * time.Second)
	g.Press(tm, testPress(t, tm, 1, 1, later))
	g.Press(tm, testPress(t, tm, 1, 1, earlier))

	if g.Count() != 1 {
		t.Fatalf("count = %d, want 1", g.Count())
	}
	if !g.time.Equal(earlier) {
		t.Fatalf("time = %v, want %v", g.time, earlier)
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture screen switch resets click count
func TestScreenSwitchResetsClickCount(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	ts := time.Now()
	primaryTracked := len(tm.Screen().Pages.TrackedPins())
	g.Press(tm, testPress(t, tm, 1, 1, ts))

	tm.Screens.GetInit(screen.Alternate, screen.Options{Cols: tm.Cols, Rows: tm.Rows})
	tm.Screens.Switch(screen.Alternate)
	g.Press(tm, testPress(t, tm, 1, 1, ts))

	if g.Count() != 1 {
		t.Fatalf("count = %d, want 1", g.Count())
	}
	if g.screen != tm.Screens.Get(screen.Alternate) {
		t.Fatal("the press is not on the alternate screen")
	}
	if got := len(tm.Screens.Get(screen.Primary).Pages.TrackedPins()); got != primaryTracked {
		t.Fatalf("primary tracked pins = %d, want %d", got, primaryTracked)
	}
}

// zig: terminal/SelectionGesture.zig: SelectionGesture removed screen resets without untracking stale pin
func TestRemovedScreenResetsWithoutUntrackingStalePin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	tm.Screens.GetInit(screen.Alternate, screen.Options{Cols: tm.Cols, Rows: tm.Rows})
	tm.Screens.Switch(screen.Alternate)
	g.Press(tm, testPress(t, tm, 1, 1, time.Now()))

	tm.Screens.Switch(screen.Primary)
	tm.Screens.Remove(screen.Alternate)
	g.Press(tm, testPress(t, tm, 1, 1, time.Now()))

	if g.Count() != 1 {
		t.Fatalf("count = %d, want 1", g.Count())
	}
	if g.screen != tm.Screens.Get(screen.Primary) {
		t.Fatalf("screen = %v, want Primary", g.screen)
	}
}

// Go has no deinit: Reset releases the tracked pin before a gesture is dropped.
// zig: terminal/SelectionGesture.zig: SelectionGesture deinit untracks pin
func TestDeinitUntracksPin(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection

	tracked := len(tm.Screen().Pages.TrackedPins())
	g.Press(tm, testPress(t, tm, 1, 1, time.Now()))
	if got := len(tm.Screen().Pages.TrackedPins()); got != tracked+1 {
		t.Fatalf("tracked pins = %d, want %d", got, tracked+1)
	}

	g.Reset(tm)
	if got := len(tm.Screen().Pages.TrackedPins()); got != tracked {
		t.Fatalf("tracked pins after Reset = %d, want %d", got, tracked)
	}
}
