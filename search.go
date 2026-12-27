package vtcore

import (
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/search"
)

// SearchStatus describes the next action needed to advance a [Search].
type SearchStatus = search.Status

// Search statuses.
const (
	SearchFeedRequired = search.StatusFeedRequired
	SearchRunning      = search.StatusRunning
	SearchComplete     = search.StatusComplete
)

// SearchDirection selects the next or previous search match.
type SearchDirection = search.SelectDirection

// Search selection directions.
const (
	SearchNext = search.SelectNext
	SearchPrev = search.SelectPrev
)

// SearchScroll controls whether selecting a match scrolls the viewport.
type SearchScroll = search.SelectScroll

// Search scroll policies.
const (
	SearchScrollNone     = search.ScrollNone
	SearchScrollIfNeeded = search.ScrollIfNeeded
)

// SearchMatch is an inclusive range of cells matched by a [Search].
type SearchMatch struct {
	Start, End Point
}

// Search searches a [Terminal] incrementally across its screens and scrollback.
//
// Methods that take a *Terminal read or mutate terminal state and require
// exclusive access to it. Call [Search.Close] when finished to release tracked
// pins.
type Search struct {
	inner *search.Terminal
}

// NewSearch creates a new case-insensitive (ASCII) search for needle.
func NewSearch(needle string) *Search {
	return &Search{inner: search.NewTerminal(needle)}
}

// Needle returns the search query.
func (s *Search) Needle() string { return s.inner.Needle() }

// Status reports whether the search needs [Search.Feed], [Search.Tick], or is
// complete.
func (s *Search) Status() SearchStatus { return s.inner.Status() }

// IsComplete reports whether all tracked screens have finished scanning.
func (s *Search) IsComplete() bool { return s.inner.IsComplete() }

// Feed reconciles screens, updates viewport matches, and feeds scrollback pages
// to the searcher. Pass activeDirty=true if the active area may have changed
// since the last Feed.
func (s *Search) Feed(t *Terminal, activeDirty bool) {
	s.inner.Feed(t.terminal, activeDirty)
}

// Tick advances background scrollback scanning by one step without reading the
// terminal. It reports whether the search made progress (true) or needs
// [Search.Feed] / is complete (false).
func (s *Search) Tick() bool {
	return s.inner.Tick() == search.TickProgress
}

// Run drives Feed and Tick synchronously until the search reaches
// [SearchComplete].
func (s *Search) Run(t *Terminal) {
	// The terminal does not change until this returns, so the active area is
	// searched once and not again for each page of the scrollback.
	activeDirty := true
	for s.inner.Status() != search.StatusComplete {
		switch s.inner.Status() {
		case search.StatusFeedRequired:
			s.inner.Feed(t.terminal, activeDirty)
			activeDirty = false
		case search.StatusRunning:
			s.inner.Tick()
		}
	}
}

// MatchesLen returns the total number of matches found on the active screen.
func (s *Search) MatchesLen() int {
	sc := s.inner.ActiveScreenSearch()
	if sc == nil {
		return 0
	}
	return sc.MatchesLen()
}

func matchFromHighlight(t *Terminal, a Area, hl pagelist.FlatHighlight) (SearchMatch, bool) {
	if int(a) >= len(areas) {
		return SearchMatch{}, false
	}
	pages := t.terminal.Screen().Pages
	tag := areas[a]
	st, ok := pages.PointFromPin(tag, hl.StartPin())
	if !ok {
		return SearchMatch{}, false
	}
	en, ok := pages.PointFromPin(tag, hl.EndPin())
	if !ok {
		return SearchMatch{}, false
	}
	return SearchMatch{
		Start: Point{Area: a, X: st.X, Y: st.Y},
		End:   Point{Area: a, X: en.X, Y: en.Y},
	}, true
}

// Matches returns all matches on the active screen that fall within area a,
// ordered newest to oldest.
func (s *Search) Matches(t *Terminal, a Area) []SearchMatch {
	sc := s.inner.ActiveScreenSearch()
	if sc == nil {
		return nil
	}
	raw := sc.Matches()
	out := make([]SearchMatch, 0, len(raw))
	for _, hl := range raw {
		if m, ok := matchFromHighlight(t, a, hl); ok {
			out = append(out, m)
		}
	}
	return out
}

// ViewportMatches returns the cached matches currently visible in the viewport.
func (s *Search) ViewportMatches(t *Terminal) []SearchMatch {
	raw := s.inner.ViewportMatches()
	out := make([]SearchMatch, 0, len(raw))
	for _, hl := range raw {
		if m, ok := matchFromHighlight(t, Viewport, hl); ok {
			out = append(out, m)
		}
	}
	return out
}

// SelectedIndex returns the index of the currently selected match (0 = newest),
// or ok=false if none is selected.
func (s *Search) SelectedIndex() (int, bool) {
	sc := s.inner.ActiveScreenSearch()
	if sc == nil {
		return 0, false
	}
	sel := sc.Selected()
	if sel == nil {
		return 0, false
	}
	return sel.Index, true
}

// SelectedMatch returns the currently selected match mapped into area a.
func (s *Search) SelectedMatch(t *Terminal, a Area) (SearchMatch, bool) {
	sc := s.inner.ActiveScreenSearch()
	if sc == nil {
		return SearchMatch{}, false
	}
	hl, ok := sc.SelectedMatch()
	if !ok {
		return SearchMatch{}, false
	}
	return matchFromHighlight(t, a, hl)
}

// Select moves the selected match in dir and optionally scrolls the viewport.
// It reports whether a match was selected.
func (s *Search) Select(t *Terminal, dir SearchDirection, scroll SearchScroll) bool {
	return s.inner.Select(t.terminal, dir, scroll)
}

// Close releases all tracked pins held by the search. t may be nil if the
// terminal has already been discarded.
func (s *Search) Close(t *Terminal) {
	if t == nil {
		s.inner.Close(nil)
		return
	}
	s.inner.Close(t.terminal)
}
