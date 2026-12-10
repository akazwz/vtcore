// Ported from Ghostty src/terminal/search/screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

import (
	"slices"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

// SelectDirection is the direction in which to move the selected search match.
type SelectDirection uint8

const (
	// SelectNext moves toward older matches (newest to oldest), wrapping around.
	SelectNext SelectDirection = iota
	// SelectPrev moves toward newer matches (oldest to newest), wrapping around.
	SelectPrev
)

// ScreenTick is the outcome of a single incremental tick of a [Screen] search.
type ScreenTick uint8

const (
	// ScreenTickProgress means progress was made without touching the screen.
	ScreenTickProgress ScreenTick = iota
	// ScreenTickFeedRequired means Feed must be called before further progress.
	ScreenTickFeedRequired
	// ScreenTickComplete means the search has caught up with the screen state.
	ScreenTickComplete
)

// SelectedMatch is the currently selected match in a [Screen] search.
type SelectedMatch struct {
	// Index from the end of the match list (0 = most recent match).
	Index int

	// Highlight tracks the match position as the page list mutates.
	Highlight pagelist.TrackedHighlight
}

type historySearch struct {
	searcher *PageList
	startPin *pagelist.Pin
	// startNode is the node of startPin as of the last call that had the
	// screen, for Tick, which works on the screen as of then. The list moves
	// startPin itself, as when a resize reflows the pages, and the pages
	// that the searcher has are those from before.
	startNode *pagelist.Node
}

func (h *historySearch) close(sc *screen.Screen) {
	h.searcher.Close()
	if h.startPin != nil {
		sc.Pages.UntrackPin(h.startPin)
		h.startPin = nil
	}
}

func (h *historySearch) closeScreenInvalid() {
	h.searcher.closeListInvalid()
	h.startPin = nil
}

type screenState uint8

const (
	stateActive screenState = iota
	stateHistory
	stateHistoryFeed
	stateComplete
)

func (st screenState) isComplete() bool { return st == stateComplete }

func (st screenState) needsFeed() bool {
	return st == stateHistoryFeed || st == stateComplete
}

// Screen searches for a needle within a single [screen.Screen], caching
// active-area and scrollback results and tracking the selected match across
// mutations, resizes, and scrollback pruning.
type Screen struct {
	screen         *screen.Screen
	active         *Active
	history        *historySearch
	state          screenState
	selected       *SelectedMatch
	historyResults []pagelist.FlatHighlight
	activeResults  []pagelist.FlatHighlight
	rows, cols     int
}

// NewScreen initializes a screen search and loads the initial active area.
// Call Close before discarding to untrack pins held in sc.
func NewScreen(sc *screen.Screen, needle string) *Screen {
	s := &Screen{
		screen: sc,
		rows:   sc.Pages.Rows(),
		cols:   sc.Pages.Cols(),
		active: NewActive(needle),
		state:  stateActive,
	}
	s.ReloadActive()
	return s
}

// Close releases all tracked pins held in the screen (corresponds to deinit).
func (s *Screen) Close() {
	s.closeInternal(true)
}

// closeScreenInvalid drops references without touching a destroyed Screen.
func (s *Screen) closeScreenInvalid() {
	s.closeInternal(false)
}

func (s *Screen) closeInternal(screenValid bool) {
	if s.history != nil {
		if screenValid {
			s.history.close(s.screen)
		} else {
			s.history.closeScreenInvalid()
		}
		s.history = nil
	}
	if s.selected != nil {
		if screenValid {
			s.selected.Highlight.Untrack(s.screen.Pages)
		}
		s.selected = nil
	}
	s.activeResults = nil
	s.historyResults = nil
}

// Needle returns the needle this search is using.
func (s *Screen) Needle() string {
	assert(s.active.window.direction == dirForward)
	return string(s.active.window.needle)
}

// MatchesLen returns the total number of matches found so far.
func (s *Screen) MatchesLen() int {
	return len(s.activeResults) + len(s.historyResults)
}

// Selected returns the current selected match metadata, or nil if none.
func (s *Screen) Selected() *SelectedMatch { return s.selected }

// IsComplete reports whether the search has caught up with the screen state.
func (s *Screen) IsComplete() bool { return s.state.isComplete() }

func (s *Screen) resetIfDimensionsChanged() bool {
	if s.screen.Pages.Rows() == s.rows && s.screen.Pages.Cols() == s.cols {
		return false
	}
	next := NewScreen(s.screen, s.Needle())
	s.Close()
	*s = *next
	assert(s.screen.Pages.Rows() == s.rows && s.screen.Pages.Cols() == s.cols)
	return true
}

// Matches returns all matches ordered from most recent to oldest (bottom to top).
func (s *Screen) Matches() []pagelist.FlatHighlight {
	results := make([]pagelist.FlatHighlight, len(s.activeResults)+len(s.historyResults))
	assert(s.active.window.direction == dirForward)
	copy(results[:len(s.activeResults)], s.activeResults)
	slices.Reverse(results[:len(s.activeResults)])
	copy(results[len(s.activeResults):], s.historyResults)
	return results
}

// SearchAll pumps Tick and Feed synchronously until the full screen is searched.
func (s *Screen) SearchAll() {
	for {
		switch s.Tick() {
		case ScreenTickProgress:
		case ScreenTickFeedRequired:
			s.Feed()
		case ScreenTickComplete:
			return
		}
	}
}

// Tick makes incremental progress without accessing screen state.
func (s *Screen) Tick() ScreenTick {
	switch s.state {
	case stateActive:
		s.tickActive()
		return ScreenTickProgress
	case stateHistory:
		s.tickHistory()
		return ScreenTickProgress
	case stateHistoryFeed:
		return ScreenTickFeedRequired
	case stateComplete:
		return ScreenTickComplete
	default:
		panic("search: invalid screenState")
	}
}

// Feed loads more scrollback pages from the screen, prunes stale history
// results when exhausted, and picks up newly prepended history pages.
func (s *Screen) Feed() {
	defer s.noteStartNode()
	s.resetIfDimensionsChanged()

	if s.history == nil {
		s.state = stateComplete
		return
	}

	if !s.history.searcher.Feed() {
		s.state = stateComplete
		s.pruneHistory()
		return
	}

	switch s.state {
	case stateActive, stateHistory:
	case stateHistoryFeed, stateComplete:
		s.state = stateHistory
	}
}

func (s *Screen) historyResultIsValid(hl pagelist.FlatHighlight) bool {
	for _, c := range hl.Chunks {
		if !s.screen.Pages.NodeIsValid(c.Node, c.Serial) {
			return false
		}
	}
	return true
}

func (s *Screen) validateSelectedHistory() {
	if s.selected == nil {
		return
	}
	activeLen := len(s.activeResults)
	if s.selected.Index < activeLen {
		return
	}
	historyIdx := s.selected.Index - activeLen
	if historyIdx < len(s.historyResults) && s.historyResultIsValid(s.historyResults[historyIdx]) {
		return
	}
	s.selected.Highlight.Untrack(s.screen.Pages)
	s.selected = nil
}

func (s *Screen) pruneHistory() {
	epoch := s.screen.Pages.PageSerialEpoch()
	for i := 0; i < len(s.historyResults); {
		hl := s.historyResults[i]
		if hl.Chunks[0].Serial < epoch {
			if s.selected != nil {
				firstPruned := len(s.activeResults) + i
				if s.selected.Index >= firstPruned {
					s.selected.Highlight.Untrack(s.screen.Pages)
					s.selected = nil
				}
			}
			clear(s.historyResults[i:])
			s.historyResults = s.historyResults[:i]
			return
		}

		if s.historyResultIsValid(hl) {
			i++
			continue
		}

		resultIdx := len(s.activeResults) + i
		if s.selected != nil {
			if s.selected.Index == resultIdx {
				s.selected.Highlight.Untrack(s.screen.Pages)
				s.selected = nil
			} else if s.selected.Index > resultIdx {
				s.selected.Index--
			}
		}

		s.historyResults = slices.Delete(s.historyResults, i, i+1)
	}
}

func (s *Screen) tickActive() {
	for hl, ok := s.active.Next(); ok; hl, ok = s.active.Next() {
		s.activeResults = append(s.activeResults, hl.Clone())
	}
	s.state = stateHistory
}

func (s *Screen) tickHistory() {
	if s.history == nil {
		s.state = stateComplete
		return
	}
	for hl, ok := s.history.searcher.Next(); ok; hl, ok = s.history.searcher.Next() {
		if hl.Chunks[0].Node == s.history.startNode {
			continue
		}
		s.historyResults = append(s.historyResults, hl.Clone())
	}
	s.state = stateHistoryFeed
}

// noteStartNode takes the node of the start pin for Tick.
func (s *Screen) noteStartNode() {
	if s.history != nil {
		s.history.startNode = s.history.startPin.Node
	}
}

// ReloadActive refreshes and re-searches the active area and updates any
// newly promoted history pages and selection offsets.
func (s *Screen) ReloadActive() {
	if s.resetIfDimensionsChanged() {
		return
	}
	defer s.noteStartNode()

	s.validateSelectedHistory()

	selectPrev := false
	if s.selected != nil && (s.selected.Highlight.Start.Garbage || s.selected.Highlight.End.Garbage) {
		s.selected.Highlight.Untrack(s.screen.Pages)
		s.selected = nil
		selectPrev = true
	}
	defer func() {
		if selectPrev {
			s.Select(SelectPrev)
		}
	}()

	list := s.screen.Pages
	if historyNode := s.active.Update(list); historyNode != nil {
		if s.screen.NoScrollback() {
			assert(s.history == nil)
		} else {
			if s.history != nil && s.history.startPin.Garbage {
				s.history.close(s.screen)
				s.history = nil
				s.historyResults = s.historyResults[:0]
			}

			if s.history == nil {
				searcher := NewPageList(s.Needle(), list, historyNode)
				startPin := list.TrackPin(pagelist.Pin{Node: historyNode})
				s.history = &historySearch{
					searcher:  searcher,
					startPin:  startPin,
					startNode: historyNode,
				}
			} else if s.history.startPin.Node != historyNode {
				w := newSlidingWindow(dirForward, s.Needle())
				for {
					w.append(s.history.startPin.Node)
					if s.history.startPin.Node == historyNode {
						break
					}
					next := s.history.startPin.Node.Next()
					if next == nil {
						break
					}
					s.history.startPin.Node = next
				}
				assert(s.history.startPin.Node == historyNode)

				var results []pagelist.FlatHighlight
				for hl, ok := w.next(); ok; hl, ok = w.next() {
					if hl.Chunks[0].Node == historyNode {
						continue
					}
					results = append(results, hl.Clone())
				}

				if len(results) > 0 {
					addedLen := len(results)
					slices.Reverse(results)
					results = append(results, s.historyResults...)
					s.historyResults = results

					if s.selected != nil {
						activeLen := len(s.activeResults)
						if s.selected.Index >= activeLen {
							s.selected.Index += addedLen
							if page.SlowChecks {
								hl := s.historyResults[s.selected.Index-activeLen]
								assert(s.selected.Highlight.Start.Eql(hl.StartPin()))
							}
						}
					}
				}
			}
		}
	} else {
		if s.history != nil {
			s.history.close(s.screen)
			s.history = nil
			s.historyResults = s.historyResults[:0]
		}
		if s.selected != nil && s.selected.Index >= len(s.activeResults) {
			s.selected.Highlight.Untrack(s.screen.Pages)
			s.selected = nil
			s.Select(SelectPrev)
		}
	}

	oldActiveLen := len(s.activeResults)
	hasOldSel := s.selected != nil
	oldSelIdx := 0
	if hasOldSel {
		oldSelIdx = s.selected.Index
	}

	clear(s.activeResults)
	s.activeResults = s.activeResults[:0]
	if s.state == stateActive {
		s.tickActive()
	} else {
		oldState := s.state
		s.tickActive()
		s.state = oldState
	}

	if s.screen.NoScrollback() && len(s.activeResults) > 0 {
		tl := s.screen.Pages.TopLeft(point.Active)
		keepFrom := len(s.activeResults)
		for i, hl := range s.activeResults {
			if tl.Before(hl.EndPin()) {
				keepFrom = i
				break
			}
		}
		if keepFrom == len(s.activeResults) {
			clear(s.activeResults)
			s.activeResults = s.activeResults[:0]
		} else if keepFrom > 0 {
			s.activeResults = slices.Delete(s.activeResults, 0, keepFrom)
		}
	}

	if hasOldSel && s.selected != nil {
		if oldSelIdx >= oldActiveLen {
			s.selected.Index = s.selected.Index - oldActiveLen + len(s.activeResults)
			return
		}

		for i, hl := range s.activeResults {
			u := hl.Highlight()
			if s.selected.Highlight.Start.Eql(u.Start) && s.selected.Highlight.End.Eql(u.End) {
				s.selected.Index = len(s.activeResults) - 1 - i
				return
			}
		}

		s.selected.Highlight.Untrack(s.screen.Pages)
		s.selected = nil
		s.Select(SelectNext)
	}
}

// MatchAt returns the match at idx in newest-to-oldest order (0 = most recent).
func (s *Screen) MatchAt(idx int) (pagelist.FlatHighlight, bool) {
	if idx < 0 {
		return pagelist.FlatHighlight{}, false
	}
	activeLen := len(s.activeResults)
	if idx < activeLen {
		return s.activeResults[activeLen-1-idx], true
	}
	historyLen := len(s.historyResults)
	if idx < activeLen+historyLen {
		return s.historyResults[idx-activeLen], true
	}
	return pagelist.FlatHighlight{}, false
}

// SelectedMatch returns the currently selected match without touching screen state.
func (s *Screen) SelectedMatch() (pagelist.FlatHighlight, bool) {
	if s.selected == nil {
		return pagelist.FlatHighlight{}, false
	}
	return s.MatchAt(s.selected.Index)
}

// Select moves the selected match in the given direction, reloading active
// matches and pruning stale history matches first.
func (s *Screen) Select(to SelectDirection) bool {
	s.resetIfDimensionsChanged()
	s.ReloadActive()
	s.pruneHistory()

	switch to {
	case SelectNext:
		return s.selectNext()
	case SelectPrev:
		return s.selectPrev()
	default:
		panic("search: invalid SelectDirection")
	}
}

func (s *Screen) selectNext() bool {
	if s.selected == nil {
		var hl pagelist.FlatHighlight
		switch {
		case len(s.activeResults) > 0:
			hl = s.activeResults[len(s.activeResults)-1]
		case len(s.historyResults) > 0:
			hl = s.historyResults[0]
		default:
			return false
		}
		tracked := hl.Highlight().Track(s.screen.Pages)
		s.selected = &SelectedMatch{
			Index:     0,
			Highlight: tracked,
		}
		return true
	}

	activeLen := len(s.activeResults)
	historyLen := len(s.historyResults)
	nextIdx := s.selected.Index + 1
	if nextIdx >= activeLen+historyLen {
		nextIdx = 0
	}
	var hl pagelist.FlatHighlight
	if nextIdx < activeLen {
		hl = s.activeResults[activeLen-1-nextIdx]
	} else {
		hl = s.historyResults[nextIdx-activeLen]
	}

	tracked := hl.Highlight().Track(s.screen.Pages)
	s.selected.Highlight.Untrack(s.screen.Pages)
	s.selected = &SelectedMatch{
		Index:     nextIdx,
		Highlight: tracked,
	}
	return true
}

func (s *Screen) selectPrev() bool {
	if s.selected == nil {
		var hl pagelist.FlatHighlight
		switch {
		case len(s.historyResults) > 0:
			hl = s.historyResults[len(s.historyResults)-1]
		case len(s.activeResults) > 0:
			hl = s.activeResults[0]
		default:
			return false
		}
		tracked := hl.Highlight().Track(s.screen.Pages)
		s.selected = &SelectedMatch{
			Index:     len(s.activeResults) + len(s.historyResults) - 1,
			Highlight: tracked,
		}
		return true
	}

	activeLen := len(s.activeResults)
	historyLen := len(s.historyResults)
	var nextIdx int
	if s.selected.Index != 0 {
		nextIdx = s.selected.Index - 1
	} else {
		nextIdx = activeLen + historyLen - 1
	}
	var hl pagelist.FlatHighlight
	if nextIdx < activeLen {
		hl = s.activeResults[activeLen-1-nextIdx]
	} else {
		hl = s.historyResults[nextIdx-activeLen]
	}

	tracked := hl.Highlight().Track(s.screen.Pages)
	s.selected.Highlight.Untrack(s.screen.Pages)
	s.selected = &SelectedMatch{
		Index:     nextIdx,
		Highlight: tracked,
	}
	return true
}
