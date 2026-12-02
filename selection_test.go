package vtcore_test

import (
	"testing"
	"time"

	"github.com/akazwz/vtcore"
)

func TestSelectionAndSelectedRange(t *testing.T) {
	tm, err := vtcore.New(vtcore.DefaultOptions(20, 4))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm.Write([]byte("hello world\r\nfoo bar baz\r\n1234567890"))

	if tm.HasSelection() || tm.SelectedText(true) != "" {
		t.Fatal("expected no initial selection")
	}

	// Select "world" on row 0.
	if !tm.Select(vtcore.Point{Area: vtcore.Active, X: 6, Y: 0}, vtcore.Point{Area: vtcore.Active, X: 10, Y: 0}, false) {
		t.Fatal("Select failed")
	}
	if !tm.HasSelection() {
		t.Fatal("expected HasSelection true")
	}
	if got := tm.SelectedText(true); got != "world" {
		t.Fatalf("SelectedText = %q, want %q", got, "world")
	}
	sel, ok := tm.Selection(vtcore.Active)
	if !ok || sel.Start.X != 6 || sel.Start.Y != 0 || sel.End.X != 10 || sel.End.Y != 0 || sel.Rectangle {
		t.Fatalf("Selection = %+v (ok=%v)", sel, ok)
	}

	// Verify per-row SelectedRange.
	for y, row := range tm.Rows(vtcore.Active) {
		sc, ec, ok := tm.SelectedRange(row)
		if y == 0 {
			if !ok || sc != 6 || ec != 10 {
				t.Fatalf("row 0 range = (%d,%d,%v), want (6,10,true)", sc, ec, ok)
			}
		} else if ok {
			t.Fatalf("row %d unexpectedly selected: (%d,%d)", y, sc, ec)
		}
	}

	// SelectWord.
	if !tm.SelectWord(vtcore.Point{Area: vtcore.Active, X: 5, Y: 1}, []rune{' '}) {
		t.Fatal("SelectWord failed")
	}
	if got := tm.SelectedText(true); got != "bar" {
		t.Fatalf("SelectWord text = %q, want %q", got, "bar")
	}

	// SelectLine.
	if !tm.SelectLine(vtcore.Point{Area: vtcore.Active, X: 2, Y: 1}, vtcore.SelectLineOptions{}) {
		t.Fatal("SelectLine failed")
	}
	if got := tm.SelectedText(true); got != "foo bar baz" {
		t.Fatalf("SelectLine text = %q, want %q", got, "foo bar baz")
	}

	// SelectAll and ClearSelection.
	if !tm.SelectAll() {
		t.Fatal("SelectAll failed")
	}
	if got := tm.SelectedText(true); got != "hello world\nfoo bar baz\n1234567890" {
		t.Fatalf("SelectAll text = %q", got)
	}
	tm.ClearSelection()
	if tm.HasSelection() {
		t.Fatal("expected selection cleared")
	}
}

func TestSelectionGestureDoubleClickAndDrag(t *testing.T) {
	tm, err := vtcore.New(vtcore.DefaultOptions(20, 4))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm.Write([]byte("alpha beta gamma"))

	var g vtcore.SelectionGesture
	defer g.Reset(tm)

	t0 := time.Now()
	p := vtcore.Point{Area: vtcore.Viewport, X: 7, Y: 0}
	geom := vtcore.GestureGeometry{Columns: 20, CellWidth: 10, Height: 80}

	// First click: clears selection, count=1.
	if g.Press(tm, vtcore.GesturePress{
		Time: t0, Point: p, X: 75, Y: 5, MaxDistance: 10, RepeatInterval: 500 * time.Millisecond,
	}) {
		t.Fatal("single click should not select")
	}
	if g.Count() != 1 {
		t.Fatalf("count = %d, want 1", g.Count())
	}
	g.Release(tm, &p)

	// Second click within interval: word selection ("beta").
	if !g.Press(tm, vtcore.GesturePress{
		Time: t0.Add(100 * time.Millisecond), Point: p, X: 75, Y: 5,
		MaxDistance: 10, RepeatInterval: 500 * time.Millisecond, WordBoundaries: []rune{' '},
	}) {
		t.Fatal("double click should select word")
	}
	if g.Count() != 2 {
		t.Fatalf("count = %d, want 2", g.Count())
	}
	if got := tm.SelectedText(true); got != "beta" {
		t.Fatalf("double click text = %q, want %q", got, "beta")
	}

	// Drag to "gamma" extends word selection.
	p2 := vtcore.Point{Area: vtcore.Viewport, X: 13, Y: 0}
	if !g.Drag(tm, vtcore.GestureDrag{
		Point: p2, X: 135, Y: 5, WordBoundaries: []rune{' '}, Geometry: geom,
	}) {
		t.Fatal("drag should update selection")
	}
	if !g.Dragged() {
		t.Fatal("expected Dragged true")
	}
	if got := tm.SelectedText(true); got != "beta gamma" {
		t.Fatalf("dragged text = %q, want %q", got, "beta gamma")
	}
	g.Release(tm, &p2)
}
