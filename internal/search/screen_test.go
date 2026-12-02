// Ported from Ghostty src/terminal/search/screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

import (
	"testing"

	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

// zig: terminal/search/screen.zig: simple search
func TestScreenSimpleSearch(t *testing.T) {
	tm := newTerm(t, 10, 2)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()
	if len(s.activeResults) != 2 {
		t.Fatalf("activeResults = %d, want 2", len(s.activeResults))
	}

	matches := s.Matches()
	if len(matches) != 2 {
		t.Fatalf("matches = %d, want 2", len(matches))
	}
	expectHighlight(t, pages, point.Screen, matches[0], 0, 2, 3, 2)
	expectHighlight(t, pages, point.Screen, matches[1], 0, 0, 3, 0)
}

// zig: terminal/search/screen.zig: simple search with history
func TestScreenSimpleSearchWithHistory(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	feedStr(st, "Fizz\r\n")
	for totalPages(list) < 3 {
		feedStr(st, "\r\n")
	}
	for range list.Rows() {
		feedStr(st, "\r\n")
	}
	feedStr(st, "hello.")

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()
	if len(s.activeResults) != 0 {
		t.Fatalf("activeResults = %d, want 0", len(s.activeResults))
	}

	matches := s.Matches()
	if len(matches) != 1 {
		t.Fatalf("matches = %d, want 1", len(matches))
	}
	expectHighlight(t, list, point.Screen, matches[0], 0, 0, 3, 0)
}

// zig: terminal/search/screen.zig: reload active with history change
func TestScreenReloadActiveWithHistoryChange(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)
	feedStr(st, "Fizz\r\n")

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()
	if len(s.Matches()) != 1 {
		t.Fatalf("matches = %d, want 1", len(s.Matches()))
	}

	for totalPages(list) < 2 {
		feedStr(st, "\r\n")
	}
	for range list.Rows() {
		feedStr(st, "\r\n")
	}
	feedStr(st, "2Fizz")

	s.ReloadActive()
	s.SearchAll()

	matches := s.Matches()
	if len(matches) != 2 {
		t.Fatalf("matches = %d, want 2", len(matches))
	}
	expectHighlight(t, list, point.Screen, matches[1], 0, 0, 3, 0)
	expectHighlight(t, list, point.Active, matches[0], 1, 1, 4, 1)

	tm.FullReset()
	feedStr(st, "WeFizzing")
	s.ReloadActive()
	s.SearchAll()

	matches = s.Matches()
	if len(matches) != 1 {
		t.Fatalf("matches after reset = %d, want 1", len(matches))
	}
	expectHighlight(t, list, point.Active, matches[0], 2, 0, 5, 0)
}

// zig: terminal/search/screen.zig: active change contents
func TestScreenActiveChangeContents(t *testing.T) {
	tm := newTerm(t, 10, 5)
	st := newStream(tm)
	feedStr(st, "Fuzz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()
	if len(s.activeResults) != 1 {
		t.Fatalf("activeResults = %d, want 1", len(s.activeResults))
	}

	feedStr(st, "\x1b[2J\x1b[H")
	feedStr(st, "Bang\r\nFizz\r\nHello!")

	s.ReloadActive()
	s.SearchAll()
	if len(s.activeResults) != 1 {
		t.Fatalf("activeResults = %d, want 1", len(s.activeResults))
	}
	matches := s.Matches()
	if len(matches) != 1 {
		t.Fatalf("matches = %d, want 1", len(matches))
	}
	expectHighlight(t, pages, point.Screen, matches[0], 0, 1, 3, 1)
}

// zig: terminal/search/screen.zig: select next
func TestScreenSelectNext(t *testing.T) {
	tm := newTerm(t, 10, 2)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()

	if _, ok := s.SelectedMatch(); ok {
		t.Fatal("expected initially no selection")
	}

	s.SearchAll()
	s.Select(SelectNext)
	h, ok := s.SelectedMatch()
	if !ok {
		t.Fatal("expected selection")
	}
	expectHighlight(t, pages, point.Screen, h, 0, 2, 3, 2)

	s.Select(SelectNext)
	h, ok = s.SelectedMatch()
	if !ok {
		t.Fatal("expected second selection")
	}
	expectHighlight(t, pages, point.Screen, h, 0, 0, 3, 0)

	// Wrap around.
	s.Select(SelectNext)
	h, ok = s.SelectedMatch()
	if !ok {
		t.Fatal("expected wrapped selection")
	}
	expectHighlight(t, pages, point.Screen, h, 0, 2, 3, 2)
}

// zig: terminal/search/screen.zig: select after resize resets stale flattened results
func TestScreenSelectAfterResizeResetsStaleFlattenedResults(t *testing.T) {
	tm := newTermScrollback(t, 10, 3, -1)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz")

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()
	if !s.Select(SelectNext) {
		t.Fatal("expected Select true")
	}
	if _, ok := s.SelectedMatch(); !ok {
		t.Fatal("expected SelectedMatch")
	}
	if s.cols != 10 {
		t.Fatalf("cols = %d, want 10", s.cols)
	}

	tm.Screen().Pages.Resize(pagelist.Resize{Cols: 5})
	if s.cols != 10 {
		t.Fatalf("cols = %d, want 10 before select", s.cols)
	}

	if !s.Select(SelectNext) {
		t.Fatal("expected Select true after resize")
	}
	if s.cols != 5 {
		t.Fatalf("cols = %d, want 5 after resize", s.cols)
	}

	h, ok := s.SelectedMatch()
	if !ok {
		t.Fatal("expected SelectedMatch after resize")
	}
	u := h.Highlight()
	if u.Start.Node.Cols() != 5 || u.End.Node.Cols() != 5 {
		t.Fatalf("node cols = (%d, %d), want (5, 5)", u.Start.Node.Cols(), u.End.Node.Cols())
	}
}

// zig: terminal/search/screen.zig: select in active changes contents completely
func TestScreenSelectInActiveChangesContentsCompletely(t *testing.T) {
	tm := newTerm(t, 10, 5)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()
	s.Select(SelectNext)
	s.Select(SelectNext)
	h, ok := s.SelectedMatch()
	if !ok {
		t.Fatal("expected selection")
	}
	expectHighlight(t, pages, point.Screen, h, 0, 0, 3, 0)

	feedStr(st, "\x1b[2J\x1b[H")
	feedStr(st, "Fuzz\r\nFizz\r\nHello!")
	s.ReloadActive()
	h, ok = s.SelectedMatch()
	if !ok {
		t.Fatal("expected selection after reload")
	}
	expectHighlight(t, pages, point.Screen, h, 0, 1, 3, 1)

	feedStr(st, "\x1b[2J\x1b[H")
	feedStr(st, "Fuzz\r\nFizz\r\nFizz")
	s.ReloadActive()
	h, ok = s.SelectedMatch()
	if !ok {
		t.Fatal("expected selection kept")
	}
	expectHighlight(t, pages, point.Screen, h, 0, 1, 3, 1)
}

// zig: terminal/search/screen.zig: select into history
func TestScreenSelectIntoHistory(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	feedStr(st, "Fizz\r\n")
	for totalPages(list) < 3 {
		feedStr(st, "\r\n")
	}
	for range list.Rows() {
		feedStr(st, "\r\n")
	}
	feedStr(st, "hello.")

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()

	s.Select(SelectNext)
	h, ok := s.SelectedMatch()
	if !ok {
		t.Fatal("expected selection")
	}
	expectHighlight(t, list, point.Screen, h, 0, 0, 3, 0)

	feedStr(st, "\x1b[2J\x1b[H")
	feedStr(st, "yo yo")
	s.ReloadActive()
	h, ok = s.SelectedMatch()
	if !ok {
		t.Fatal("expected selection preserved")
	}
	expectHighlight(t, list, point.Screen, h, 0, 0, 3, 0)

	feedStr(st, "\r\nfizz\r\nfizz\r\nfizz")
	s.ReloadActive()
	h, ok = s.SelectedMatch()
	if !ok {
		t.Fatal("expected selection preserved after more output")
	}
	expectHighlight(t, list, point.Screen, h, 0, 0, 3, 0)
}

// zig: terminal/search/screen.zig: select prev
func TestScreenSelectPrev(t *testing.T) {
	tm := newTerm(t, 10, 2)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()

	if _, ok := s.SelectedMatch(); ok {
		t.Fatal("expected initially no selection")
	}

	s.SearchAll()
	s.Select(SelectPrev)
	h, ok := s.SelectedMatch()
	if !ok {
		t.Fatal("expected oldest selection")
	}
	expectHighlight(t, pages, point.Screen, h, 0, 0, 3, 0)

	s.Select(SelectPrev)
	h, ok = s.SelectedMatch()
	if !ok {
		t.Fatal("expected newer selection")
	}
	expectHighlight(t, pages, point.Screen, h, 0, 2, 3, 2)

	// Wrap around.
	s.Select(SelectPrev)
	h, ok = s.SelectedMatch()
	if !ok {
		t.Fatal("expected wrapped selection")
	}
	expectHighlight(t, pages, point.Screen, h, 0, 0, 3, 0)
}

// zig: terminal/search/screen.zig: select prev then next
func TestScreenSelectPrevThenNext(t *testing.T) {
	tm := newTerm(t, 10, 2)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()

	s.Select(SelectNext)
	h, _ := s.SelectedMatch()
	expectPoint(t, pages, point.Screen, h.StartPin(), 0, 2)

	s.Select(SelectNext)
	h, _ = s.SelectedMatch()
	expectPoint(t, pages, point.Screen, h.StartPin(), 0, 0)

	s.Select(SelectPrev)
	h, _ = s.SelectedMatch()
	expectPoint(t, pages, point.Screen, h.StartPin(), 0, 2)
}

// zig: terminal/search/screen.zig: select prev with history
func TestScreenSelectPrevWithHistory(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	feedStr(st, "Fizz\r\n")
	for totalPages(list) < 3 {
		feedStr(st, "\r\n")
	}
	for range list.Rows() {
		feedStr(st, "\r\n")
	}
	feedStr(st, "Fizz.")

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()

	s.Select(SelectPrev)
	h, ok := s.SelectedMatch()
	if !ok {
		t.Fatal("expected oldest selection in history")
	}
	expectHighlight(t, list, point.Screen, h, 0, 0, 3, 0)

	s.Select(SelectPrev)
	h, ok = s.SelectedMatch()
	if !ok {
		t.Fatal("expected selection in active")
	}
	expectHighlight(t, list, point.Active, h, 0, 1, 3, 1)
}

// zig: terminal/search/screen.zig: select prev wraps when all matches are in history
func TestScreenSelectPrevWrapsWhenAllMatchesAreInHistory(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	feedStr(st, "Fizz\r\n")
	for totalPages(list) < 3 {
		feedStr(st, "\r\n")
	}
	for range list.Rows() {
		feedStr(st, "\r\n")
	}

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()
	if len(s.activeResults) != 0 {
		t.Fatalf("activeResults = %d, want 0", len(s.activeResults))
	}

	s.Select(SelectNext)
	s.Select(SelectPrev)
	if _, ok := s.SelectedMatch(); !ok {
		t.Fatal("expected valid selection after wrap")
	}
}

// zig: terminal/search/screen.zig: select after all matches disappear drops the selection
func TestScreenSelectAfterAllMatchesDisappearDropsTheSelection(t *testing.T) {
	tm := newTerm(t, 10, 2)
	st := newStream(tm)
	feedStr(st, "Fizz")

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()
	if len(s.activeResults) != 1 {
		t.Fatalf("activeResults = %d, want 1", len(s.activeResults))
	}

	s.Select(SelectNext)
	if _, ok := s.SelectedMatch(); !ok {
		t.Fatal("expected selection")
	}
	feedStr(st, "\x1b[1;1H    ")

	s.Select(SelectPrev)
	if _, ok := s.SelectedMatch(); ok {
		t.Fatal("expected selection dropped")
	}
	if len(s.activeResults) != 0 || len(s.historyResults) != 0 {
		t.Fatalf("results = (%d, %d), want (0, 0)", len(s.activeResults), len(s.historyResults))
	}
}

// zig: terminal/search/screen.zig: select after partial history erase drops a pruned selection
func TestScreenSelectAfterPartialHistoryEraseDropsAPrunedSelection(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	feedStr(st, "error\r\n")
	first := list.First()
	for totalPages(list) < 3 {
		feedStr(st, "\r\n")
	}
	firstRows := first.Rows()

	s := NewScreen(tm.Screen(), "error")
	defer s.Close()
	s.SearchAll()
	if len(s.activeResults) != 0 || len(s.historyResults) != 1 {
		t.Fatalf("results = (%d, %d), want (0, 1)", len(s.activeResults), len(s.historyResults))
	}
	if !s.Select(SelectNext) {
		t.Fatal("expected Select true")
	}

	bottom := point.History.At(0, firstRows-1)
	list.EraseHistory(&bottom)
	if !s.selected.Highlight.Start.Garbage {
		t.Fatal("expected selected start pin garbage")
	}

	if s.Select(SelectNext) {
		t.Fatal("expected Select false after history erase")
	}
	if s.selected != nil {
		t.Fatal("expected selected nil")
	}
}

// zig: terminal/search/screen.zig: select after history compaction ignores replaced results
func TestScreenSelectAfterHistoryCompactionIgnoresReplacedResults(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	feedStr(st, "error\r\n")
	first := list.First()
	for totalPages(list) < 3 {
		feedStr(st, "\r\n")
	}
	if err := list.Split(pagelist.Pin{Node: first, Y: first.Rows() / 2, X: 0}); err != nil {
		t.Fatal(err)
	}

	s := NewScreen(tm.Screen(), "error")
	defer s.Close()
	s.SearchAll()
	if len(s.historyResults) != 1 {
		t.Fatalf("historyResults = %d, want 1", len(s.historyResults))
	}

	replacement := list.Compact(first)
	if replacement == nil || replacement == first {
		t.Fatal("expected compacted replacement node")
	}

	if s.Select(SelectNext) {
		t.Fatal("expected Select false after compaction")
	}
	if s.selected != nil {
		t.Fatal("expected selected nil")
	}
}

// zig: terminal/search/screen.zig: select after partial history page erase ignores shifted results
func TestScreenSelectAfterPartialHistoryPageEraseIgnoresShiftedResults(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	first := list.First()
	for first.Rows() < int(first.Capacity().Rows) {
		feedStr(st, "\r\n")
	}
	feedStr(st, "error")
	for range list.Rows() + 1 {
		feedStr(st, "\r\n")
	}
	if first == list.Last() {
		t.Fatal("expected multiple pages")
	}

	s := NewScreen(tm.Screen(), "error")
	defer s.Close()
	s.SearchAll()
	if len(s.activeResults) != 0 || len(s.historyResults) != 1 {
		t.Fatalf("results = (%d, %d), want (0, 1)", len(s.activeResults), len(s.historyResults))
	}

	oldRows := first.Rows()
	bottom := point.History.At(0, 0)
	list.EraseHistory(&bottom)
	if first.Rows() != oldRows-1 {
		t.Fatalf("first.Rows = %d, want %d", first.Rows(), oldRows-1)
	}

	if s.Select(SelectNext) {
		t.Fatal("expected Select false")
	}
	if s.selected != nil {
		t.Fatal("expected selected nil")
	}
}

// zig: terminal/search/screen.zig: reload defers pruning unselected history results
func TestScreenReloadDefersPruningUnselectedHistoryResults(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	first := list.First()
	for first.Rows() < int(first.Capacity().Rows) {
		feedStr(st, "\r\n")
	}
	feedStr(st, "error")
	for range list.Rows() + 1 {
		feedStr(st, "\r\n")
	}

	s := NewScreen(tm.Screen(), "error")
	defer s.Close()
	s.SearchAll()
	if len(s.historyResults) != 1 {
		t.Fatalf("historyResults = %d, want 1", len(s.historyResults))
	}

	bottom := point.History.At(0, 0)
	list.EraseHistory(&bottom)

	s.ReloadActive()
	if len(s.historyResults) != 1 {
		t.Fatalf("historyResults after ReloadActive = %d, want 1", len(s.historyResults))
	}

	if s.Select(SelectNext) {
		t.Fatal("expected Select false")
	}
	if len(s.historyResults) != 0 {
		t.Fatalf("historyResults after Select = %d, want 0", len(s.historyResults))
	}
}

// zig: terminal/search/screen.zig: reload after partial history page erase drops shifted selection first
func TestScreenReloadAfterPartialHistoryPageEraseDropsShiftedSelectionFirst(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	first := list.First()
	for first.Rows() < int(first.Capacity().Rows) {
		feedStr(st, "\r\n")
	}
	feedStr(st, "error")
	for range list.Rows() + 1 {
		feedStr(st, "\r\n")
	}

	s := NewScreen(tm.Screen(), "error")
	defer s.Close()
	s.SearchAll()
	if !s.Select(SelectNext) {
		t.Fatal("expected Select true")
	}
	if s.selected == nil {
		t.Fatal("expected selected non-nil")
	}

	bottom := point.History.At(0, 0)
	list.EraseHistory(&bottom)

	activeNode := list.TopLeft(point.Active).Node
	for list.TopLeft(point.Active).Node == activeNode {
		feedStr(st, "error\r\n")
	}

	s.ReloadActive()
	if s.selected != nil {
		t.Fatal("expected shifted selection dropped")
	}
}

// zig: terminal/search/screen.zig: select after history page split ignores moved results
func TestScreenSelectAfterHistoryPageSplitIgnoresMovedResults(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	first := list.First()
	for first.Rows() < int(first.Capacity().Rows) {
		feedStr(st, "\r\n")
	}
	feedStr(st, "error")
	for range list.Rows() + 1 {
		feedStr(st, "\r\n")
	}

	s := NewScreen(tm.Screen(), "error")
	defer s.Close()
	s.SearchAll()
	if len(s.historyResults) != 1 {
		t.Fatalf("historyResults = %d, want 1", len(s.historyResults))
	}

	if err := list.Split(pagelist.Pin{Node: first, Y: first.Rows() / 2, X: 0}); err != nil {
		t.Fatal(err)
	}

	if s.Select(SelectNext) {
		t.Fatal("expected Select false after split")
	}
	if s.selected != nil {
		t.Fatal("expected selected nil")
	}
}

// zig: terminal/search/screen.zig: screen search no scrollback has no history
func TestScreenNoScrollbackHasNoHistory(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, 0)
	tm.SwitchScreen(screen.Alternate)

	st := newStream(tm)
	feedStr(st, "Fizz\r\n")
	feedStr(st, "\x1b[22J")
	feedStr(st, "hello.")

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()
	if len(s.activeResults) != 0 {
		t.Fatalf("activeResults = %d, want 0", len(s.activeResults))
	}
	if len(s.Matches()) != 0 {
		t.Fatalf("matches = %d, want 0", len(s.Matches()))
	}
}

// zig: terminal/search/screen.zig: select after clearing scrollback
func TestScreenSelectAfterClearingScrollback(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	feedStr(st, "error\r\n")
	for totalPages(list) < 3 {
		feedStr(st, "error\r\n")
	}
	for range list.Rows() {
		feedStr(st, "\r\n")
	}
	feedStr(st, "error.")

	s := NewScreen(tm.Screen(), "error")
	defer s.Close()
	s.SearchAll()
	if len(s.historyResults) == 0 || len(s.activeResults) == 0 {
		t.Fatalf("expected matches in both history (%d) and active (%d)", len(s.historyResults), len(s.activeResults))
	}

	s.Select(SelectNext)
	if s.selected == nil {
		t.Fatal("expected selection")
	}

	tm.EraseDisplay(ansi.EraseDisplayScrollback, false)
	s.Select(SelectNext)
	s.Select(SelectPrev)
}

// zig: terminal/search/screen.zig: feed after complete discovers prepended history pages
func TestScreenFeedAfterCompleteDiscoversPrependedHistoryPages(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	list := tm.Screen().Pages
	st := newStream(tm)

	feedStr(st, "st\r\nTest\r\n")
	for totalPages(list) < 2 {
		feedStr(st, "\r\n")
	}
	for range list.Rows() {
		feedStr(st, "\r\n")
	}
	feedStr(st, "Test")
	oldFirst := list.First()

	s := NewScreen(tm.Screen(), "Test")
	defer s.Close()
	s.SearchAll()
	if !s.IsComplete() {
		t.Fatal("expected complete")
	}
	if len(s.activeResults) != 1 || len(s.historyResults) != 1 {
		t.Fatalf("results = (%d, %d), want (1, 1)", len(s.activeResults), len(s.historyResults))
	}
	if !s.Select(SelectPrev) {
		t.Fatal("expected SelectPrev true")
	}
	selectedIdx := s.selected.Index
	if selectedIdx != 1 {
		t.Fatalf("selectedIdx = %d, want 1", selectedIdx)
	}
	selBeforeH, _ := s.SelectedMatch()
	selBefore := selBeforeH.Highlight()
	if selBefore.Start.Node != oldFirst {
		t.Fatal("expected selected match on oldFirst")
	}

	// Prepend newest history page with soft-wrapped last row "xxxxxxxxTe".
	alloc := list.AllocatePage(page.NewCapacity(10, 2))
	pg := alloc.Page()
	pg.Size.Rows = 2
	for x, c := range "Test" {
		_, cell := pg.RowAndCell(x, 0)
		*cell = page.NewCell(uint32(c))
	}
	for x, c := range "xxxxxxxxTe" {
		_, cell := pg.RowAndCell(x, 1)
		*cell = page.NewCell(uint32(c))
	}
	pg.Row(1).SetWrap(true)
	oldFirst.Page().Row(0).SetWrapContinuation(true)
	if err := alloc.Prepend(false); err != nil {
		t.Fatal(err)
	}
	newest := list.First()

	s.Feed()
	if s.IsComplete() {
		t.Fatal("expected incomplete after Feed")
	}
	s.SearchAll()
	if len(s.activeResults) != 1 || len(s.historyResults) != 3 {
		t.Fatalf("results = (%d, %d), want (1, 3)", len(s.activeResults), len(s.historyResults))
	}

	boundary := s.historyResults[1].Highlight()
	if boundary.Start.Node != newest || boundary.End.Node != oldFirst {
		t.Fatal("expected boundary match across newest -> oldFirst")
	}
	if boundary.Start.Y != 1 || boundary.Start.X != 8 || boundary.End.Y != 0 || boundary.End.X != 1 {
		t.Fatalf("boundary = (%d,%d)..(%d,%d), want (8,1)..(1,0)",
			boundary.Start.X, boundary.Start.Y, boundary.End.X, boundary.End.Y)
	}
	gotStr := tm.Screen().SelectionString(screen.NewSelection(boundary.Start, boundary.End, false), true, nil)
	if gotStr != "Test" {
		t.Fatalf("boundary string = %q, want %q", gotStr, "Test")
	}

	oldest := s.historyResults[2].Highlight()
	if oldest.Start.Node != newest || oldest.Start.Y != 0 || oldest.Start.X != 0 {
		t.Fatalf("oldest = (%p, %d, %d), want (%p, 0, 0)", oldest.Start.Node, oldest.Start.X, oldest.Start.Y, newest)
	}

	if s.selected.Index != selectedIdx {
		t.Fatalf("selectedIdx = %d, want %d", s.selected.Index, selectedIdx)
	}
	selAfterH, _ := s.SelectedMatch()
	if !selBefore.Eql(selAfterH.Highlight()) {
		t.Fatal("expected selection target unchanged")
	}

	// Prepend an even older page.
	alloc2 := list.AllocatePage(page.NewCapacity(10, 2))
	pg2 := alloc2.Page()
	pg2.Size.Rows = 2
	for x, c := range "Test" {
		_, cell := pg2.RowAndCell(x, 0)
		*cell = page.NewCell(uint32(c))
	}
	if err := alloc2.Prepend(false); err != nil {
		t.Fatal(err)
	}
	oldestNode := list.First()

	s.Feed()
	s.SearchAll()
	if len(s.historyResults) != 4 {
		t.Fatalf("historyResults = %d, want 4", len(s.historyResults))
	}
	if s.historyResults[3].Highlight().Start.Node != oldestNode {
		t.Fatal("expected oldest result on oldestNode")
	}
	if s.selected.Index != selectedIdx {
		t.Fatalf("selectedIdx = %d, want %d", s.selected.Index, selectedIdx)
	}
	selAfterH2, _ := s.SelectedMatch()
	if !selBefore.Eql(selAfterH2.Highlight()) {
		t.Fatal("expected selection target still unchanged")
	}

	// Nothing new: Feed stays complete.
	s.Feed()
	if !s.IsComplete() {
		t.Fatal("expected complete")
	}
	if s.MatchesLen() != 5 {
		t.Fatalf("MatchesLen = %d, want 5", s.MatchesLen())
	}
}
