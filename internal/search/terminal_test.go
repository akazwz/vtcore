// Ported from Ghostty src/terminal/search/terminal.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

import (
	"bytes"
	"testing"

	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/snapshot"
	"github.com/akazwz/vtcore/internal/terminal"
)

func pumpTerminalSearch(s *Terminal, tm *terminal.Terminal) {
	for s.Status() != StatusComplete {
		switch s.Status() {
		case StatusFeedRequired:
			s.Feed(tm, true)
		case StatusRunning:
			s.Tick()
		case StatusComplete:
			panic("unreachable")
		}
	}
}

// zig: terminal/search/terminal.zig: starts feed required and runs to complete
func TestTerminalStartsFeedRequiredAndRunsToComplete(t *testing.T) {
	tm := newTerm(t, 10, 2)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")

	s := NewTerminal("Fizz")
	defer s.Close(tm)

	// Fresh search has never seen the terminal: Status is FeedRequired even
	// though IsComplete is trivially true.
	if !s.IsComplete() {
		t.Fatal("expected IsComplete true before first Feed")
	}
	if s.Status() != StatusFeedRequired {
		t.Fatalf("Status = %v, want StatusFeedRequired", s.Status())
	}

	pumpTerminalSearch(s, tm)

	scSearch := s.ActiveScreenSearch()
	if scSearch == nil {
		t.Fatal("expected ActiveScreenSearch non-nil")
	}
	if scSearch.MatchesLen() != 2 {
		t.Fatalf("MatchesLen = %d, want 2", scSearch.MatchesLen())
	}
}

// zig: terminal/search/terminal.zig: viewport matches are cached until the next feed
func TestTerminalViewportMatchesAreCachedUntilTheNextFeed(t *testing.T) {
	tm := newTerm(t, 10, 10)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")

	s := NewTerminal("Fizz")
	defer s.Close(tm)
	s.Feed(tm, true)

	if got := len(s.ViewportMatches()); got != 2 {
		t.Fatalf("first ViewportMatches = %d, want 2", got)
	}
	if got := len(s.ViewportMatches()); got != 2 {
		t.Fatalf("cached ViewportMatches = %d, want 2", got)
	}

	feedStr(st, "\r\nFizz")
	s.Feed(tm, true)
	if got := len(s.ViewportMatches()); got != 3 {
		t.Fatalf("refreshed ViewportMatches = %d, want 3", got)
	}
}

// zig: terminal/search/terminal.zig: select after active screen removal
func TestTerminalSelectAfterActiveScreenRemoval(t *testing.T) {
	tm := newTerm(t, 20, 2)
	tm.SwitchScreen(screen.Alternate)

	s := NewTerminal("needle")
	defer s.Close(tm)
	s.Feed(tm, false)
	if s.ActiveKey() != screen.Alternate {
		t.Fatalf("ActiveKey = %v, want Alternate", s.ActiveKey())
	}
	if s.screens[screen.Alternate] == nil {
		t.Fatal("expected alternate screen searcher")
	}

	tm.SwitchScreen(screen.Primary)
	tm.Screens.Remove(screen.Alternate)

	s.Select(tm, SelectNext, ScrollIfNeeded)
	if s.ActiveKey() != screen.Primary {
		t.Fatalf("ActiveKey = %v, want Primary", s.ActiveKey())
	}
	if s.screens[screen.Alternate] != nil {
		t.Fatal("expected alternate screen searcher removed")
	}
}

// zig: terminal/search/terminal.zig: select scrolls the viewport only when needed
func TestTerminalSelectScrollsTheViewportOnlyWhenNeeded(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	st := newStream(tm)
	feedStr(st, "Fizz\r\n")
	for range 30 {
		feedStr(st, "\r\n")
	}
	feedStr(st, "Fizz")

	s := NewTerminal("Fizz")
	defer s.Close(tm)
	pumpTerminalSearch(s, tm)

	visible := func() bool {
		h, ok := s.ActiveScreenSearch().SelectedMatch()
		if !ok {
			return false
		}
		pages := tm.Screen().Pages
		pt, ok := pages.PointFromPin(point.Viewport, h.StartPin())
		if !ok {
			return false
		}
		return pt.Y < pages.Rows()
	}

	// First match is at bottom (already visible): no scroll needed.
	if !s.Select(tm, SelectNext, ScrollIfNeeded) {
		t.Fatal("expected first Select true")
	}
	h, _ := s.ActiveScreenSearch().SelectedMatch()
	expectPoint(t, tm.Screen().Pages, point.Active, h.StartPin(), 0, 1)
	if !visible() {
		t.Fatal("expected first match visible")
	}

	// Second match is in scrollback: scrolls into view.
	if !s.Select(tm, SelectNext, ScrollIfNeeded) {
		t.Fatal("expected second Select true")
	}
	if !visible() {
		t.Fatal("expected second match visible after scroll")
	}

	// With ScrollNone, wrapping back to bottom does not scroll.
	if !s.Select(tm, SelectNext, ScrollNone) {
		t.Fatal("expected third Select true")
	}
	if visible() {
		t.Fatal("expected match not visible with ScrollNone")
	}
}

// zig: terminal/search/terminal.zig: deinit after the terminal is gone
func TestTerminalDeinitAfterTheTerminalIsGone(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz")

	s := NewTerminal("Fizz")
	pumpTerminalSearch(s, tm)
	if !s.Select(tm, SelectNext, ScrollNone) {
		t.Fatal("expected Select true")
	}

	// Simulate terminal already gone: Close(nil) must release state without
	// touching the terminal.
	s.Close(nil)
}

// zig: terminal/search/terminal.zig: no matches selects nothing
func TestTerminalNoMatchesSelectsNothing(t *testing.T) {
	tm := newTerm(t, 10, 2)
	s := NewTerminal("Fizz")
	defer s.Close(tm)
	s.Feed(tm, true)

	if s.Select(tm, SelectNext, ScrollIfNeeded) {
		t.Fatal("expected SelectNext false")
	}
	if s.Select(tm, SelectPrev, ScrollIfNeeded) {
		t.Fatal("expected SelectPrev false")
	}
}

// zig: terminal/search/terminal.zig: feed after complete discovers prepended snapshot history
func TestTerminalFeedAfterCompleteDiscoversPrependedSnapshotHistory(t *testing.T) {
	source := newTermScrollback(t, 10, 2, -1)
	needleCount := 0
	st := newStream(source)
	for source.Screen().Pages.MemoryUsage().Pages < 4 {
		feedStr(st, "needle\r\n")
		needleCount++
	}

	var encoded bytes.Buffer
	if err := snapshot.Encode(&encoded, source, snapshot.EncodeOptions{
		Continuation: snapshot.Continuation{},
	}); err != nil {
		t.Fatal(err)
	}

	// Restore only through READY. The terminal is usable while its history
	// pages are still in flight.
	dec := snapshot.NewDecoder(bytes.NewReader(encoded.Bytes()))
	decoded, err := dec.Ready(snapshot.DecodeOptions{MaxContinuationBytes: 0})
	if err != nil {
		t.Fatal(err)
	}
	tm := decoded.Terminal
	pagesAtReady := tm.Screen().Pages.MemoryUsage().Pages

	// Search the READY state to completion and select the oldest match.
	s := NewTerminal("needle")
	defer s.Close(tm)
	pumpTerminalSearch(s, tm)
	partial := s.ActiveScreenSearch().MatchesLen()
	if partial <= 0 || partial >= needleCount {
		t.Fatalf("partial = %d, needleCount = %d", partial, needleCount)
	}
	if !s.Select(tm, SelectPrev, ScrollNone) {
		t.Fatal("expected SelectPrev true")
	}
	selectedIdx := s.ActiveScreenSearch().Selected().Index
	if selectedIdx != partial-1 {
		t.Fatalf("selectedIdx = %d, want %d", selectedIdx, partial-1)
	}
	selBefore, ok := s.ActiveScreenSearch().SelectedMatch()
	if !ok {
		t.Fatal("expected SelectedMatch before restore")
	}

	// Restore every history page below the live terminal.
	restoredPages := 0
	for {
		prog, err := dec.Next(tm)
		if err != nil {
			t.Fatal(err)
		}
		if prog == nil {
			break
		}
		if prog.Page.Rows <= 0 {
			t.Fatalf("expected restored history page rows > 0, got %+v", prog)
		}
		restoredPages++
	}
	if restoredPages <= 0 {
		t.Fatal("expected restoredPages > 0")
	}
	if got := tm.Screen().Pages.MemoryUsage().Pages; got != pagesAtReady+restoredPages {
		t.Fatalf("pages = %d, want %d", got, pagesAtReady+restoredPages)
	}

	// Refresh the existing search: feed, then tick to completion.
	s.Feed(tm, true)
	pumpTerminalSearch(s, tm)
	scSearch := s.ActiveScreenSearch()
	if got := scSearch.MatchesLen(); got != needleCount {
		t.Fatalf("MatchesLen = %d, want %d", got, needleCount)
	}

	// Restored results are older than everything already cached, so the
	// selection keeps both its index and its target.
	if got := scSearch.Selected().Index; got != selectedIdx {
		t.Fatalf("selected index = %d, want %d", got, selectedIdx)
	}
	selAfter, ok := scSearch.SelectedMatch()
	if !ok {
		t.Fatal("expected SelectedMatch after restore")
	}
	if selBefore.StartPin() != selAfter.StartPin() || selBefore.EndPin() != selAfter.EndPin() {
		t.Fatalf("selected target changed: before=%+v after=%+v", selBefore, selAfter)
	}

	// Results stay ordered newest to oldest, ending at the very first line.
	matches := scSearch.Matches()
	pages := tm.Screen().Pages
	hasPrevY := false
	prevY := 0
	for _, hl := range matches {
		pt, ok := pages.PointFromPin(point.Screen, hl.StartPin())
		if !ok {
			t.Fatal("expected PointFromPin ok")
		}
		if hasPrevY && pt.Y >= prevY {
			t.Fatalf("matches not strictly newest-to-oldest: prevY=%d curY=%d", prevY, pt.Y)
		}
		prevY = pt.Y
		hasPrevY = true
	}
	if !hasPrevY || prevY != 0 {
		t.Fatalf("oldest match y = %d (has=%v), want 0", prevY, hasPrevY)
	}

	// A search created after the restore agrees with the refreshed one.
	fresh := NewTerminal("needle")
	defer fresh.Close(tm)
	pumpTerminalSearch(fresh, tm)
	if got := fresh.ActiveScreenSearch().MatchesLen(); got != needleCount {
		t.Fatalf("fresh MatchesLen = %d, want %d", got, needleCount)
	}
}
