package render

import (
	"fmt"
	"slices"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/stream"
	"github.com/akazwz/vtcore/internal/terminal"
)

func init() {
	page.SlowChecks = true
}

var allScreenKeys = []screen.Key{screen.Primary, screen.Alternate}

func newTerm(t *testing.T, cols, rows int) *terminal.Terminal {
	t.Helper()
	return newTermOpts(t, terminal.DefaultOptions(cols, rows))
}

func newTermScrollback(t *testing.T, cols, rows, bytes int) *terminal.Terminal {
	t.Helper()
	o := terminal.DefaultOptions(cols, rows)
	if bytes < 0 {
		o.MaxScrollbackBytes = nil
	} else {
		o.MaxScrollbackBytes = &bytes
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
	for _, k := range allScreenKeys {
		sc := tm.Screens.Get(k)
		if sc == nil {
			continue
		}
		sc.AssertIntegrity()
		sc.Pages.AssertIntegrity()
		for n := sc.Pages.First(); n != nil; n = n.Next() {
			n.PagePreservingState().AssertIntegrity()
		}
	}
}

func newStream(tm *terminal.Terminal) *stream.Stream {
	return stream.New(terminal.NewHandler(tm), stream.Options{})
}

func feedStr(st *stream.Stream, s string) {
	st.NextSlice([]byte(s))
}

// stripStaleOk masks out non-visual row metadata that incremental updates are
// allowed to leave stale (mirrors StaleOkMask in render.zig).
func stripStaleOk(r page.Row) page.Row {
	r.SetWrap(false)
	r.SetWrapContinuation(false)
	r.SetSemanticPrompt(page.PromptNone)
	r.SetDirty(false)
	return r
}

// compareStates verifies that an incrementally updated State matches a fresh
// rebuild from scratch across all populated rows (mirrors testCompareStates).
func compareStates(t *testing.T, incremental, fresh *State) {
	t.Helper()

	if incremental.Rows != fresh.Rows {
		t.Fatalf("Rows = %d, want %d", incremental.Rows, fresh.Rows)
	}
	if incremental.Cols != fresh.Cols {
		t.Fatalf("Cols = %d, want %d", incremental.Cols, fresh.Cols)
	}
	if incremental.Cursor.Active != fresh.Cursor.Active {
		t.Fatalf("Cursor.Active = %+v, want %+v", incremental.Cursor.Active, fresh.Cursor.Active)
	}
	if (incremental.Cursor.Viewport == nil) != (fresh.Cursor.Viewport == nil) {
		t.Fatalf("Cursor.Viewport nil mismatch: inc=%v, fresh=%v", incremental.Cursor.Viewport, fresh.Cursor.Viewport)
	}
	if incremental.Cursor.Viewport != nil && *incremental.Cursor.Viewport != *fresh.Cursor.Viewport {
		t.Fatalf("Cursor.Viewport = %+v, want %+v", *incremental.Cursor.Viewport, *fresh.Cursor.Viewport)
	}
	if incremental.Cursor.Cell != fresh.Cursor.Cell {
		t.Fatalf("Cursor.Cell = %#x, want %#x", uint64(incremental.Cursor.Cell), uint64(fresh.Cursor.Cell))
	}

	if incremental.Overscan != fresh.Overscan {
		t.Fatalf("Overscan = %+v, want %+v", incremental.Overscan, fresh.Overscan)
	}
	if incremental.RowDataRange() != fresh.RowDataRange() {
		t.Fatalf("RowDataRange = %+v, want %+v", incremental.RowDataRange(), fresh.RowDataRange())
	}
	if len(incremental.RowData) != len(fresh.RowData) {
		t.Fatalf("len(RowData) = %d, want %d", len(incremental.RowData), len(fresh.RowData))
	}

	rng := fresh.RowDataRange()
	for y := rng.Start; y < rng.End; y++ {
		incRow := &incremental.RowData[y]
		newRow := &fresh.RowData[y]

		if incRow.Pin.Node != newRow.Pin.Node || incRow.Pin.Y != newRow.Pin.Y {
			t.Fatalf("row %d pin = (%p,%d), want (%p,%d)", y, incRow.Pin.Node, incRow.Pin.Y, newRow.Pin.Node, newRow.Pin.Y)
		}
		if stripStaleOk(incRow.Raw) != stripStaleOk(newRow.Raw) {
			t.Fatalf("row %d raw (stripped) = %#x, want %#x", y, uint64(stripStaleOk(incRow.Raw)), uint64(stripStaleOk(newRow.Raw)))
		}
		if len(incRow.RawCells) != len(newRow.RawCells) {
			t.Fatalf("row %d len(RawCells) = %d, want %d", y, len(incRow.RawCells), len(newRow.RawCells))
		}
		for x := range newRow.RawCells {
			incCell := incRow.RawCells[x]
			newCell := newRow.RawCells[x]
			if incCell != newCell {
				t.Fatalf("row %d cell %d raw = %#x, want %#x", y, x, uint64(incCell), uint64(newCell))
			}
			if newCell.StyleID() != 0 && incRow.Styles[x] != newRow.Styles[x] {
				t.Fatalf("row %d cell %d style = %+v, want %+v", y, x, incRow.Styles[x], newRow.Styles[x])
			}
			if newCell.ContentTag() == page.ContentGrapheme && !slices.Equal(incRow.Graphemes[x], newRow.Graphemes[x]) {
				t.Fatalf("row %d cell %d grapheme = %v, want %v", y, x, incRow.Graphemes[x], newRow.Graphemes[x])
			}
		}
	}
}

// writeNumberedLines writes "0\r\n" .. "{n-1}\r\n" into tm.
func writeNumberedLines(tm *terminal.Terminal, n int) {
	st := newStream(tm)
	for i := range n {
		feedStr(st, fmt.Sprintf("%d\r\n", i))
	}
}

// rowNumber parses the leading decimal number on RowData[idx], or returns false
// if the row does not start with a digit.
func rowNumber(s *State, idx int) (int, bool) {
	var res int
	var ok bool
	for _, c := range s.RowData[idx].RawCells {
		cp := c.Codepoint()
		if cp < '0' || cp > '9' {
			break
		}
		res = res*10 + int(cp-'0')
		ok = true
	}
	return res, ok
}
