package screen

import (
	"testing"

	"github.com/akazwz/vtcore/internal/sgr"
)

// ScrollLastRow does what CursorScrollAbove does, or nothing, also across pages
// and when history has to be removed.
func TestScrollLastRowMatchesCursorScrollAbove(t *testing.T) {
	limit := 300
	for _, o := range []Options{
		{Cols: 10, Rows: 3},
		{Cols: 10, Rows: 1},
		{Cols: 10, Rows: 3, MaxScrollbackLines: &limit},
	} {
		a, b := New(o), New(o)
		fast := 0
		for i := range 5000 {
			for _, s := range []*Screen{a, b} {
				s.CursorAbsolute(i%o.Cols, o.Rows-1)
				if i%7 == 0 {
					attr := sgr.Attribute{Kind: sgr.Unset}
					if i%2 == 0 {
						attr = sgr.Attribute{Kind: sgr.Bg8, Index: uint8(i / 7 % 8)}
					}
					if err := s.SetAttribute(attr); err != nil {
						t.Fatal(err)
					}
				}
				s.Cursor.Row().SetDirty(false)
			}
			old := *b.Cursor.Pin
			if b.ScrollLastRow() {
				fast++
				if !old.Row().Dirty() {
					t.Fatalf("%d: the old row is not dirty", i)
				}
			} else {
				if *b.Cursor.Pin != old {
					t.Fatalf("%d: the pin moved", i)
				}
				b.CursorScrollAbove()
			}
			a.CursorScrollAbove()

			if x, y := a.Cursor.Pin, b.Cursor.Pin; x.X != y.X || x.Y != y.Y || *x.Row() != *y.Row() {
				t.Fatalf("%d: pin %d,%d and %d,%d", i, x.X, x.Y, y.X, y.Y)
			}
			if x, y := a.Pages.TotalRows(), b.Pages.TotalRows(); x != y {
				t.Fatalf("%d: %d and %d rows", i, x, y)
			}
			for x := range o.Cols {
				if *a.Cursor.Page().Cell(a.Cursor.Row(), x) != *b.Cursor.Page().Cell(b.Cursor.Row(), x) {
					t.Fatalf("%d: cell %d", i, x)
				}
			}
			if a.Pages.CompressionActivity() != b.Pages.CompressionActivity() {
				t.Fatalf("%d: activity", i)
			}
		}
		if fast < 4000 {
			t.Errorf("only %d of 5000 were fast", fast)
		}
		if err := b.Cursor.Page().VerifyIntegrity(); err != nil {
			t.Error(err)
		}
	}
}
