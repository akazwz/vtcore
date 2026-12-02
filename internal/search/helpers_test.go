package search

import (
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/stream"
	"github.com/akazwz/vtcore/internal/terminal"
)

func init() {
	page.SlowChecks = true
}

func newTerm(t *testing.T, cols, rows int) *terminal.Terminal {
	t.Helper()
	return newTermOpts(t, terminal.DefaultOptions(cols, rows))
}

// newTermScrollback creates a terminal with a byte scrollback limit, or unlimited if bytes < 0.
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

func printStr(t *testing.T, tm *terminal.Terminal, s string) {
	t.Helper()
	if err := tm.PrintString(s); err != nil {
		t.Fatal(err)
	}
}

func totalPages(l *pagelist.List) int {
	n := 0
	for cur := l.First(); cur != nil; cur = cur.Next() {
		n++
	}
	return n
}

func expectPoint(t *testing.T, l *pagelist.List, tag point.Tag, pin pagelist.Pin, wantX, wantY int) {
	t.Helper()
	got, ok := l.PointFromPin(tag, pin)
	if !ok {
		t.Fatalf("PointFromPin(%v, %+v) returned false, want (%d, %d)", tag, pin, wantX, wantY)
	}
	want := tag.At(wantX, wantY)
	if got != want {
		t.Fatalf("got point %+v, want %+v", got, want)
	}
}

func expectHighlight(t *testing.T, l *pagelist.List, tag point.Tag, h pagelist.FlatHighlight, sx, sy, ex, ey int) {
	t.Helper()
	u := h.Highlight()
	expectPoint(t, l, tag, u.Start, sx, sy)
	expectPoint(t, l, tag, u.End, ex, ey)
}
