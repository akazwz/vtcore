package vtcore_test

import (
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
