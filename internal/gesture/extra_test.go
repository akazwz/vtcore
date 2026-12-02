package gesture

import (
	"math"
	"testing"
	"time"

	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

func TestThresholdSixtyPercent(t *testing.T) {
	// Cell width is 10px -> threshold is round(10 * 0.6) = 6px.
	// LTR: 3.0 -> 3.5 does not cross 6px, 3.0 -> 3.6 does.
	testDragSelectionIsNull(t, 3.0, 3, 3.5, 3, false)
	testDragSelection(t, 3.0, 3, 3.6, 3, 3, 3, 3, 3, false)

	// RTL: 3.5 -> 3.0 does not include click cell (5 < 6), 3.6 -> 3.5 crosses 6px.
	testDragSelectionIsNull(t, 3.5, 3, 3.0, 3, false)
	testDragSelection(t, 3.6, 3, 3.5, 3, 3, 3, 3, 3, false)
}

func TestPaddingLeftSaturates(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	// Click in left padding (x=2 < PaddingLeft=10) -> clickFrac saturates to 0 (< threshold 6).
	ev := testPress(t, tm, 0, 0, time.Now())
	ev.X = 2
	g.Press(tm, ev)

	// Drag to x=18 with PaddingLeft=10 -> dragFrac = 8 (>= threshold 6), selects (0,0).
	d := testDrag(t, tm, 0, 0, 18, 50)
	d.Geometry.PaddingLeft = 10
	sel, ok := g.Drag(tm, d)
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 0, 0), false))

	// Drag also in left padding (x=0 < PaddingLeft=10) -> dragFrac saturates to 0, no selection.
	d.X = 0
	sel, ok = g.Drag(tm, d)
	expectNoSel(t, sel, ok)

	// Negative drag position clamps to 0 as well.
	d.X = -50
	sel, ok = g.Drag(tm, d)
	expectNoSel(t, sel, ok)
}

func TestPixelConversion(t *testing.T) {
	if got := pixel(-10); got != 0 {
		t.Fatalf("pixel(-10) = %d, want 0", got)
	}
	if got := pixel(math.Inf(-1)); got != 0 {
		t.Fatalf("pixel(-Inf) = %d, want 0", got)
	}
	if got := pixel(math.NaN()); got != 0 {
		t.Fatalf("pixel(NaN) = %d, want 0", got)
	}
	if got := pixel(float64(math.MaxUint32) + 1000); got != math.MaxUint32 {
		t.Fatalf("pixel(>MaxUint32) = %d, want MaxUint32", got)
	}
	if got := pixel(42.9); got != 42 {
		t.Fatalf("pixel(42.9) = %d, want 42", got)
	}
}

func TestRecycledAlternateGenerationInvalidates(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	tm.Screens.GetInit(screen.Alternate, screen.Options{Cols: tm.Cols, Rows: tm.Rows})
	tm.Screens.Switch(screen.Alternate)

	ts := time.Now()
	ev := testPress(t, tm, 1, 1, ts)
	ev.X = 10
	g.Press(tm, ev)

	// Recycle alternate screen so ActiveKey is still Alternate but generation incremented.
	tm.Screens.Switch(screen.Primary)
	tm.Screens.Remove(screen.Alternate)
	tm.Screens.GetInit(screen.Alternate, screen.Options{Cols: tm.Cols, Rows: tm.Rows})
	tm.Screens.Switch(screen.Alternate)

	// Drag sees stale generation and returns no selection.
	sel, ok := g.Drag(tm, testDrag(t, tm, 3, 1, 39, 50))
	expectNoSel(t, sel, ok)

	// DeepPress sees stale generation and returns no selection.
	sel, ok = g.DeepPress(tm, DeepPress{WordBoundaries: []uint32{' '}})
	expectNoSel(t, sel, ok)

	// Repeat press on the recycled screen must start a fresh single click.
	g.Press(tm, testPress(t, tm, 1, 1, ts))
	if g.Count() != 1 {
		t.Fatalf("count after recycled screen = %d, want 1", g.Count())
	}
}

func TestDragAcrossCellsWithoutSelectionRecordsDragged(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	// Click on right edge of cell (1,1) (x=19), drag to left edge of cell (2,1) (x=20).
	// Neither cell crosses threshold, so no selection is returned, yet the pointer moved cells.
	ev := testPress(t, tm, 1, 1, time.Now())
	ev.X = 19
	g.Press(tm, ev)

	sel, ok := g.Drag(tm, testDrag(t, tm, 2, 1, 20, 50))
	expectNoSel(t, sel, ok)
	if !g.Dragged() {
		t.Fatal("dragged = false, want true")
	}
}

func TestReleaseNilPinRecordsDragged(t *testing.T) {
	tm := newTerm(t, 5, 5)
	var g Selection
	defer g.Reset(tm)

	g.Press(tm, testPress(t, tm, 1, 1, time.Now()))
	if g.Dragged() {
		t.Fatal("dragged = true, want false")
	}
	g.Release(tm, Release{Pin: nil})
	if !g.Dragged() {
		t.Fatal("dragged = false, want true")
	}
}

func TestRepeatExactIntervalAndDistanceBoundaries(t *testing.T) {
	tm := newTerm(t, 10, 6)
	var g Selection
	defer g.Reset(tm)

	now := time.Now()
	ev := testPress(t, tm, 1, 1, now)
	ev.RepeatInterval = 100 * time.Millisecond
	ev.MaxDistance = 5
	g.Press(tm, ev)

	// Exactly at RepeatInterval and MaxDistance (dx=3, dy=4 -> hypot=5) must still repeat.
	ev2 := testPress(t, tm, 4, 5, now.Add(100*time.Millisecond))
	ev2.X = 4
	ev2.Y = 5
	ev2.RepeatInterval = 100 * time.Millisecond
	ev2.MaxDistance = 5
	g.Press(tm, ev2)
	if g.Count() != 2 {
		t.Fatalf("count at exact interval/distance = %d, want 2", g.Count())
	}
}

func TestAutoscrollTickUpAndNone(t *testing.T) {
	tm := newTermScrollback(t, 5, 3, 10)
	printStr(t, tm, "1111\n2222\n3333\n4444\n5555")

	var g Selection
	defer g.Reset(tm)

	// No press yet: AutoscrollTick does nothing.
	sel, ok := g.AutoscrollTick(tm, testAutoscrollTick(point.Coordinate{X: 0, Y: 0}, 0, 0))
	expectNoSel(t, sel, ok)

	ev := testPress(t, tm, 3, 2, time.Now())
	ev.X = 39
	g.Press(tm, ev)

	// Drag inside surface -> AutoscrollNone -> AutoscrollTick does not scroll.
	g.Drag(tm, testDrag(t, tm, 2, 1, 20, 50))
	if g.Autoscroll() != AutoscrollNone {
		t.Fatalf("autoscroll = %v, want none", g.Autoscroll())
	}
	beforeNone, _ := tm.Screen().Pages.Pin(point.Viewport.At(0, 0))
	sel, ok = g.AutoscrollTick(tm, testAutoscrollTick(point.Coordinate{X: 2, Y: 1}, 20, 50))
	expectNoSel(t, sel, ok)
	afterNone, _ := tm.Screen().Pages.Pin(point.Viewport.At(0, 0))
	if !beforeNone.Eql(afterNone) {
		t.Fatal("viewport scrolled when autoscroll was none")
	}

	// Drag above top edge -> AutoscrollUp -> AutoscrollTick scrolls up 1 row (delta = -1).
	g.Drag(tm, testDrag(t, tm, 0, 0, 0, 0))
	if g.Autoscroll() != AutoscrollUp {
		t.Fatalf("autoscroll = %v, want up", g.Autoscroll())
	}
	preUp, _ := tm.Screen().Pages.Pin(point.Viewport.At(0, 0))
	sel, ok = g.AutoscrollTick(tm, testAutoscrollTick(point.Coordinate{X: 0, Y: 0}, 0, 0))
	postUp, _ := tm.Screen().Pages.Pin(point.Viewport.At(0, 0))
	if !ok {
		t.Fatal("expected selection after autoscroll up tick")
	}
	if !postUp.Before(preUp) {
		t.Fatalf("expected viewport to scroll up: pre=%+v post=%+v", preUp, postUp)
	}
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 3, 2), postUp, false))
}

func TestOutputBehaviorBackwardsAndOffOutput(t *testing.T) {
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

	// Start on second output ("out2" at row 2).
	ev := testPress(t, tm, 1, 2, time.Now())
	ev.Behaviors = &[3]Behavior{Output, Word, Line}
	sel, ok := g.Press(tm, ev)
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 2), testPin(t, tm, 3, 2), false))

	// Drag onto prompt/input row (row 1, not output): keeps original output selection.
	sel, ok = g.Drag(tm, testDrag(t, tm, 1, 1, 10, 50))
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 2), testPin(t, tm, 3, 2), false))

	// Drag backwards onto first output (row 0): extends start to (0,0).
	sel, ok = g.Drag(tm, testDrag(t, tm, 1, 0, 10, 50))
	expectSel(t, sel, ok, screen.NewSelection(testPin(t, tm, 0, 0), testPin(t, tm, 3, 2), false))
}
