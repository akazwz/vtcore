// Ported from Ghostty src/terminal/search/terminal.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

import (
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/terminal"
)

// Status is the overall progress state of a [Terminal] search.
type Status uint8

const (
	// StatusRunning means Tick can make progress without terminal access.
	StatusRunning Status = iota
	// StatusFeedRequired means the search is blocked until the next Feed.
	StatusFeedRequired
	// StatusComplete means the search has caught up with the terminal as of the last Feed.
	StatusComplete
)

// Tick is the outcome of a single [Terminal.Tick] call.
type Tick uint8

const (
	// TickComplete means all per-screen searches are complete.
	TickComplete Tick = iota
	// TickProgress means at least one screen search made progress.
	TickProgress
	// TickBlocked means all incomplete searches are waiting for Feed.
	TickBlocked
)

// SelectScroll controls whether [Terminal.Select] scrolls the viewport.
type SelectScroll uint8

const (
	// ScrollIfNeeded scrolls the viewport only when the selected match is not visible.
	ScrollIfNeeded SelectScroll = iota
	// ScrollNone never scrolls the viewport.
	ScrollNone
)

var allScreenKeys = [...]screen.Key{screen.Primary, screen.Alternate}

// Terminal orchestrates per-screen searches plus a fast viewport search across
// a [terminal.Terminal]'s screens.
//
// Methods that do not take *terminal.Terminal (Tick, Status, IsComplete,
// ViewportMatches, ActiveScreenSearch, Needle) do not read terminal state.
// Methods that take *terminal.Terminal (Feed, Select, Close) require exclusive
// access to the terminal.
type Terminal struct {
	viewport             *Viewport
	screens              [2]*Screen
	screenGen            [2]uint
	activeKey            screen.Key
	staleViewportMatches bool
	viewportMatches      []pagelist.FlatHighlight
}

// NewTerminal initializes a terminal search for needle. It does not touch any
// terminal state until the first Feed.
func NewTerminal(needle string) *Terminal {
	vp := NewViewport(needle)
	vp.TrackActiveDirty = true
	vp.ActiveDirty = true
	return &Terminal{
		viewport:             vp,
		activeKey:            screen.Primary,
		staleViewportMatches: true,
	}
}

// Close releases all tracked pins held in tm. Pass nil if tm has already been
// discarded so no terminal structures are touched.
func (s *Terminal) Close(tm *terminal.Terminal) {
	s.viewportMatches = nil
	s.viewport.Reset()
	for _, k := range allScreenKeys {
		scSearch := s.screens[k]
		if scSearch == nil {
			continue
		}
		valid := tm != nil && s.screenIsValid(tm.Screens, k, scSearch)
		if valid {
			scSearch.Close()
		} else {
			scSearch.closeScreenInvalid()
		}
		s.screens[k] = nil
		s.screenGen[k] = 0
	}
}

func (s *Terminal) screenIsValid(screens *screen.Set, k screen.Key, scSearch *Screen) bool {
	if s.screens[k] == nil {
		return false
	}
	if s.screenGen[k] != screens.Generation(k) {
		return false
	}
	actual := screens.Get(k)
	return actual != nil && actual == scSearch.screen
}

// Needle returns the search needle.
func (s *Terminal) Needle() string { return s.viewport.Needle() }

// ActiveKey returns the active screen key as of the last Feed.
func (s *Terminal) ActiveKey() screen.Key { return s.activeKey }

// ActiveScreenSearch returns the searcher for the active screen as of the last
// Feed, or nil if never fed.
func (s *Terminal) ActiveScreenSearch() *Screen { return s.screens[s.activeKey] }

// IsComplete reports whether all tracked per-screen searches are complete.
// Before the first Feed, no screens exist yet so this returns true; use Status
// to distinguish an unfed search from a finished one.
func (s *Terminal) IsComplete() bool {
	for _, k := range allScreenKeys {
		if sc := s.screens[k]; sc != nil && !sc.IsComplete() {
			return false
		}
	}
	return true
}

// Status returns the overall status derived from per-screen search states.
func (s *Terminal) Status() Status {
	sawAny := false
	result := StatusComplete
	for _, k := range allScreenKeys {
		sc := s.screens[k]
		if sc == nil {
			continue
		}
		sawAny = true
		switch sc.state {
		case stateActive, stateHistory:
			return StatusRunning
		case stateHistoryFeed:
			result = StatusFeedRequired
		case stateComplete:
		}
	}
	if !sawAny {
		return StatusFeedRequired
	}
	return result
}

// Tick advances all per-screen searches without reading terminal state.
func (s *Terminal) Tick() Tick {
	result := TickComplete
	for _, k := range allScreenKeys {
		sc := s.screens[k]
		if sc == nil {
			continue
		}
		switch sc.Tick() {
		case ScreenTickProgress:
			result = TickProgress
		case ScreenTickComplete:
		case ScreenTickFeedRequired:
			if result == TickComplete {
				result = TickBlocked
			}
		}
	}
	return result
}

// Feed reconciles screens with tm, refreshes the active area if activeDirty is
// true, checks viewport changes, and feeds history searchers that need data.
func (s *Terminal) Feed(tm *terminal.Terminal, activeDirty bool) {
	if tm.Screens.ActiveKey() != s.activeKey {
		s.activeKey = tm.Screens.ActiveKey()
	}

	// Remove searchers for removed or recycled screens.
	for _, k := range allScreenKeys {
		scSearch := s.screens[k]
		if scSearch == nil {
			continue
		}
		if !s.screenIsValid(tm.Screens, k, scSearch) {
			scSearch.closeScreenInvalid()
			s.screens[k] = nil
			s.screenGen[k] = 0
		}
	}

	// Add searchers for newly created screens.
	for _, k := range allScreenKeys {
		if s.screens[k] != nil {
			continue
		}
		sc := tm.Screens.Get(k)
		if sc == nil {
			continue
		}
		s.screens[k] = NewScreen(sc, s.viewport.Needle())
		s.screenGen[k] = tm.Screens.Generation(k)
	}

	if activeDirty {
		s.viewport.ActiveDirty = true
		if scSearch := s.screens[tm.Screens.ActiveKey()]; scSearch != nil {
			scSearch.ReloadActive()
		}
	}

	if s.viewport.Update(tm.Screens.Active().Pages) {
		s.staleViewportMatches = true
	}

	for _, k := range allScreenKeys {
		sc := s.screens[k]
		switch {
		case sc == nil:
		case sc.state.needsFeed():
			sc.Feed()
		default:
			// The pages of a screen that is not fed can still have
			// changed, as by a resize; see historySearch.startNode.
			sc.noteStartNode()
		}
	}
}

// ViewportMatches returns cached matches on the pages covering the viewport as
// of the last Feed without accessing terminal state.
func (s *Terminal) ViewportMatches() []pagelist.FlatHighlight {
	if !s.staleViewportMatches {
		return s.viewportMatches
	}
	s.staleViewportMatches = false
	s.viewportMatches = s.viewportMatches[:0]
	for hl, ok := s.viewport.Next(); ok; hl, ok = s.viewport.Next() {
		s.viewportMatches = append(s.viewportMatches, hl.Clone())
	}
	return s.viewportMatches
}

// Select reconciles with tm, moves the active screen's selected match, and
// optionally scrolls the viewport so the selected match is visible.
func (s *Terminal) Select(tm *terminal.Terminal, to SelectDirection, scroll SelectScroll) bool {
	s.Feed(tm, false)
	scSearch := s.screens[s.activeKey]
	if scSearch == nil {
		return false
	}

	scSearch.Select(to)

	flattened, ok := scSearch.SelectedMatch()
	if !ok {
		return false
	}
	if scroll == ScrollNone {
		return true
	}

	sc := tm.Screens.Get(s.activeKey)
	if sc == nil {
		return true
	}

	it := sc.Pages.PageIterator(pagelist.RightDown, point.Point{Tag: point.Viewport}, nil)
	for chunk, ok := it.Next(); ok; chunk, ok = it.Next() {
		for _, hc := range flattened.Chunks {
			if chunk.Overlaps(pagelist.Chunk{
				Node:  hc.Node,
				Start: hc.Start,
				End:   hc.End,
			}) {
				return true
			}
		}
	}

	sc.ScrollPin(flattened.StartPin())
	return true
}
