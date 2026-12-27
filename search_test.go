package vtcore_test

import (
	"slices"
	"testing"

	"github.com/akazwz/vtcore"
)

func TestSearchAcrossScrollbackAndViewport(t *testing.T) {
	o := vtcore.DefaultOptions(20, 3)
	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm.Write([]byte("Fizz one\r\nline two\r\nline three\r\nline four\r\nfizz five"))

	s := vtcore.NewSearch("Fizz")
	defer s.Close(tm)

	if s.Needle() != "Fizz" {
		t.Fatalf("Needle = %q", s.Needle())
	}
	if s.Status() != vtcore.SearchFeedRequired {
		t.Fatalf("initial status = %v", s.Status())
	}

	s.Run(tm)
	if !s.IsComplete() || s.Status() != vtcore.SearchComplete {
		t.Fatalf("expected complete, got status=%v", s.Status())
	}
	if s.MatchesLen() != 2 {
		t.Fatalf("MatchesLen = %d, want 2", s.MatchesLen())
	}

	// Only "fizz five" is in the 3-row viewport initially.
	vp := s.ViewportMatches(tm)
	if len(vp) != 1 || vp[0].Start.X != 0 || vp[0].End.X != 3 {
		t.Fatalf("ViewportMatches = %+v", vp)
	}

	// Select newest match (in viewport), then next (in scrollback, scrolls up).
	if !s.Select(tm, vtcore.SearchNext, vtcore.SearchScrollIfNeeded) {
		t.Fatal("first Select failed")
	}
	if idx, ok := s.SelectedIndex(); !ok || idx != 0 {
		t.Fatalf("SelectedIndex = (%d,%v), want (0,true)", idx, ok)
	}
	if !s.Select(tm, vtcore.SearchNext, vtcore.SearchScrollIfNeeded) {
		t.Fatal("second Select failed")
	}
	if idx, ok := s.SelectedIndex(); !ok || idx != 1 {
		t.Fatalf("SelectedIndex = (%d,%v), want (1,true)", idx, ok)
	}
	m, ok := s.SelectedMatch(tm, vtcore.All)
	if !ok || m.Start.Y != 0 || m.Start.X != 0 || m.End.X != 3 {
		t.Fatalf("SelectedMatch = %+v (ok=%v)", m, ok)
	}

	all := s.Matches(tm, vtcore.All)
	if len(all) != 2 || all[0].Start.Y <= all[1].Start.Y {
		t.Fatalf("Matches order = %+v", all)
	}
}

// The highlights of a tag are those of the last search: they do not add up,
// and are gone when it has no matches or is nil.
func TestSearchHighlightsAreReplaced(t *testing.T) {
	tm, err := vtcore.New(vtcore.DefaultOptions(20, 3))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm.Write([]byte("foo bar foo\r\nbar"))
	rs := vtcore.NewRenderState()
	rs.Update(tm)
	foo, bar := vtcore.NewSearch("foo"), vtcore.NewSearch("bar")
	defer foo.Close(tm)
	defer bar.Close(tm)
	foo.Run(tm)
	bar.Run(tm)
	check := func(step string, y int, want ...[2]int) {
		t.Helper()
		var got [][2]int
		for _, h := range rs.Row(y).Highlights() {
			got = append(got, [2]int{int(h.Tag), h.Range[0]})
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: row %d: tags and columns %v, want %v", step, y, got, want)
		}
	}

	rs.Clean()
	rs.UpdateSearchHighlights(1, foo)
	check("first", 0, [2]int{1, 0}, [2]int{1, 8})
	if rs.Dirty() != vtcore.RenderDirtyPartial || !rs.Row(0).Dirty() || rs.Row(1).Dirty() {
		t.Error("not the changed row is dirty")
	}

	// The same again changes nothing.
	rs.Clean()
	rs.UpdateSearchHighlights(1, foo)
	check("again", 0, [2]int{1, 0}, [2]int{1, 8})
	if rs.Dirty() != vtcore.RenderDirtyNone {
		t.Error("dirty without a change")
	}

	// Other tags stay, in the order of the tags.
	rs.UpdateSearchHighlights(0, bar)
	check("other tag", 0, [2]int{0, 4}, [2]int{1, 0}, [2]int{1, 8})
	rs.UpdateSearchHighlights(1, bar)
	check("other search", 0, [2]int{0, 4}, [2]int{1, 4})
	check("other search", 1, [2]int{0, 0}, [2]int{1, 0})

	rs.Clean()
	rs.UpdateSearchHighlights(1, nil)
	check("removed", 0, [2]int{0, 4})
	check("removed", 1, [2]int{0, 0})
	if !rs.Row(0).Dirty() {
		t.Error("not dirty after a removal")
	}
}
