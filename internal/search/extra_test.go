package search

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/terminal"
)

func TestTerminalFeedAfterCompletePrependedPages(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	st := newStream(tm)
	list := tm.Screen().Pages

	feedStr(st, "needle\r\n")
	for totalPages(list) < 2 {
		feedStr(st, "needle\r\n")
	}
	for range list.Rows() {
		feedStr(st, "needle\r\n")
	}
	feedStr(st, "needle")

	s := NewTerminal("needle")
	defer s.Close(tm)
	pumpTerminalSearch(s, tm)

	partial := s.ActiveScreenSearch().MatchesLen()
	if partial == 0 {
		t.Fatal("expected initial matches")
	}
	if !s.Select(tm, SelectPrev, ScrollNone) {
		t.Fatal("expected SelectPrev true")
	}
	selectedIdx := s.ActiveScreenSearch().Selected().Index
	if selectedIdx != partial-1 {
		t.Fatalf("selectedIdx = %d, want %d", selectedIdx, partial-1)
	}
	selBeforeH, _ := s.ActiveScreenSearch().SelectedMatch()
	selBefore := selBeforeH.Highlight()

	// Prepend 2 historical pages, each with 2 matching rows.
	for range 2 {
		alloc := list.AllocatePage(page.NewCapacity(10, 2))
		pg := alloc.Page()
		pg.Size.Rows = 2
		for y := range 2 {
			for x, c := range "needle" {
				_, cell := pg.RowAndCell(x, y)
				*cell = page.NewCell(uint32(c))
			}
		}
		if err := alloc.Prepend(false); err != nil {
			t.Fatal(err)
		}
	}

	s.Feed(tm, true)
	pumpTerminalSearch(s, tm)

	scSearch := s.ActiveScreenSearch()
	wantTotal := partial + 4
	if scSearch.MatchesLen() != wantTotal {
		t.Fatalf("MatchesLen = %d, want %d", scSearch.MatchesLen(), wantTotal)
	}
	if scSearch.Selected().Index != selectedIdx {
		t.Fatalf("selectedIdx = %d, want %d", scSearch.Selected().Index, selectedIdx)
	}
	selAfterH, _ := scSearch.SelectedMatch()
	if !selBefore.Eql(selAfterH.Highlight()) {
		t.Fatal("expected selection target preserved")
	}

	matches := scSearch.Matches()
	prevY := -1
	for _, hl := range matches {
		pt, ok := list.PointFromPin(point.Screen, hl.StartPin())
		if !ok {
			t.Fatal("missing screen point")
		}
		if prevY >= 0 && pt.Y >= prevY {
			t.Fatalf("matches out of order: %d after %d", pt.Y, prevY)
		}
		prevY = pt.Y
	}
	if prevY != 0 {
		t.Fatalf("oldest match y = %d, want 0", prevY)
	}

	fresh := NewTerminal("needle")
	defer fresh.Close(tm)
	pumpTerminalSearch(fresh, tm)
	if fresh.ActiveScreenSearch().MatchesLen() != wantTotal {
		t.Fatalf("fresh MatchesLen = %d, want %d", fresh.ActiveScreenSearch().MatchesLen(), wantTotal)
	}
}

func TestSlidingWindowTrimsTrailingSpaces(t *testing.T) {
	tm := newTermScrollback(t, 20, 5, 0)
	st := newStream(tm)
	feedStr(st, "foo   \r\nbar")

	w := newSlidingWindow(dirForward, "foo\nbar")
	w.append(tm.Screen().Pages.First())

	h, ok := w.next()
	if !ok {
		t.Fatal("expected match across trimmed trailing spaces")
	}
	expectHighlight(t, tm.Screen().Pages, point.Active, h, 0, 0, 2, 1)
}

func TestSlidingWindowReverseCrossPageChunkBounds(t *testing.T) {
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages
	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "hell")
	printStr(t, tm, "o, world!")

	first := pages.First()
	second := first.Next()
	w := newSlidingWindow(dirReverse, "hello, world")
	w.append(second)
	w.append(first)

	h, ok := w.next()
	if !ok {
		t.Fatal("expected reverse cross-page match")
	}
	if len(h.Chunks) != 2 {
		t.Fatalf("len(Chunks) = %d, want 2", len(h.Chunks))
	}
	if h.Chunks[0].Start != first.Rows()-1 || h.Chunks[0].End != first.Rows() {
		t.Fatalf("chunk[0] = [%d, %d), want [%d, %d)", h.Chunks[0].Start, h.Chunks[0].End, first.Rows()-1, first.Rows())
	}
	if h.Chunks[1].Start != 0 || h.Chunks[1].End != 1 {
		t.Fatalf("chunk[1] = [%d, %d), want [0, 1)", h.Chunks[1].Start, h.Chunks[1].End)
	}
}

func TestActiveEmptyNeedle(t *testing.T) {
	tm := newTerm(t, 10, 5)
	printStr(t, tm, "hello")
	s := NewActive("")
	if got := s.Update(tm.Screen().Pages); got != nil {
		t.Fatalf("Update with empty needle = %p, want nil", got)
	}
	if _, ok := s.Next(); ok {
		t.Fatal("expected no match for empty needle")
	}
}

func TestPageListFeedGarbagePinAndPinPosition(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	st := newStream(tm)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows {
		feedStr(st, "\r\n")
	}
	if totalPages(pages) < 2 {
		t.Fatal("expected at least 2 pages")
	}

	// Verify Feed positions pin at bottom-right of previous node.
	s := NewPageList("Test", pages, pages.Last())
	defer s.Close()
	prev := pages.Last().Prev()
	if !s.Feed() {
		t.Fatal("expected Feed true")
	}
	if s.pin.Node != prev || s.pin.Y != prev.Rows()-1 || s.pin.X != prev.Cols()-1 {
		t.Fatalf("pin = (%p, x=%d, y=%d), want (%p, x=%d, y=%d)",
			s.pin.Node, s.pin.X, s.pin.Y, prev, prev.Cols()-1, prev.Rows()-1)
	}

	// Garbage pin stops Feed even when node still has a Prev.
	s2 := NewPageList("Test", pages, pages.Last())
	defer s2.Close()
	s2.pin.Garbage = true
	if s2.Feed() {
		t.Fatal("expected Feed false when pin is garbage")
	}
}

func TestViewportLeadingAndTrailingSoftWrapOverlap(t *testing.T) {
	tm := newTermScrollback(t, 10, 2, -1)
	st := newStream(tm)
	pages := tm.Screen().Pages

	first := pages.First()
	firstPageRows := int(first.Capacity().Rows)
	for range firstPageRows - 1 {
		feedStr(st, "\r\n")
	}
	feedStr(st, strings.Repeat("x", pages.Cols()-2))
	feedStr(st, "Test")
	second := first.Next()
	if second == nil {
		t.Fatal("expected second page")
	}
	// Add extra rows on second page so scrolling to row 0 of second keeps only second in viewport.
	feedStr(st, "\r\nline2\r\nline3")

	// Viewport starts at second page row 0: leading overlap from first page must find "Test".
	tm.Screen().ScrollPin(pagelist.Pin{Node: second, Y: 0, X: 0})
	vp := NewViewport("Test")
	if !vp.Update(pages) {
		t.Fatal("expected Update true")
	}
	h, ok := vp.Next()
	if !ok {
		t.Fatal("expected match spanning leading page overlap")
	}
	u := h.Highlight()
	if u.Start.Node != first || u.End.Node != second {
		t.Fatalf("nodes = (%p, %p), want (%p, %p)", u.Start.Node, u.End.Node, first, second)
	}
}

func TestTerminalSelectDoesNotScrollWhenAlreadyVisible(t *testing.T) {
	tm := newTermScrollback(t, 10, 4, -1)
	st := newStream(tm)
	// Put match on row 1 (second visible row when scrolled to top), with extra scrollback below.
	feedStr(st, "line0\r\nFizz\r\n")
	for range 10 {
		feedStr(st, "other\r\n")
	}

	s := NewTerminal("Fizz")
	defer s.Close(tm)
	pumpTerminalSearch(s, tm)

	// Scroll to top so row 0 is viewport top and row 1 ("Fizz") is already visible inside viewport.
	tm.ScrollTop()
	vpBefore := tm.Screen().Pages.TopLeft(point.Viewport)

	if !s.Select(tm, SelectNext, ScrollIfNeeded) {
		t.Fatal("expected Select true")
	}
	vpAfter := tm.Screen().Pages.TopLeft(point.Viewport)
	if !vpBefore.Eql(vpAfter) {
		t.Fatalf("viewport scrolled unnecessarily: before=%+v after=%+v", vpBefore, vpAfter)
	}
}

func TestTerminalScreenGenerationCheck(t *testing.T) {
	tm := newTerm(t, 10, 2)
	s := NewTerminal("Fizz")
	defer s.Close(tm)
	s.Feed(tm, true)

	primary := s.screens[screen.Primary]
	if !s.screenIsValid(tm.Screens, screen.Primary, primary) {
		t.Fatal("expected primary valid")
	}
	s.screenGen[screen.Primary]++
	if s.screenIsValid(tm.Screens, screen.Primary, primary) {
		t.Fatal("expected mismatched generation invalid")
	}
	// Restore generation so deferred Close untracks cleanly.
	s.screenGen[screen.Primary]--
}

// newTwoPageActive returns a terminal of 80×5 whose first page ends at row p-1
// of the screen, and that row and the rows after it written with text.
func newTwoPageActive(t *testing.T, text string) (tm *terminal.Terminal, p int) {
	t.Helper()
	tm = newTermScrollback(t, 80, 5, -1)
	list := tm.Screen().Pages
	p = int(list.First().Capacity().Rows)
	feedStr(newStream(tm), strings.Repeat("\r\n", p-1)+text)
	if totalPages(list) != 2 {
		t.Fatalf("pages = %d, want 2", totalPages(list))
	}
	return tm, p
}

// A match that goes from the first page of the active area into the next is
// in the active area. When output moves the first page into the history, it
// is in the history, still once.
func TestActiveMatchAcrossItsPages(t *testing.T) {
	tm, p := newTwoPageActive(t, "a\r\nb")
	list := tm.Screen().Pages

	s := NewScreen(tm.Screen(), "a\nb")
	defer s.Close()
	s.SearchAll()
	matches := s.Matches()
	if len(matches) != 1 {
		t.Fatalf("matches = %d, want 1", len(matches))
	}
	expectHighlight(t, list, point.Screen, matches[0], 0, p-1, 0, p)

	feedStr(newStream(tm), strings.Repeat("\r\n", 2*list.Rows()))
	s.ReloadActive()
	s.SearchAll()
	matches = s.Matches()
	if len(matches) != 1 {
		t.Fatalf("matches after output = %d, want 1", len(matches))
	}
	expectHighlight(t, list, point.Screen, matches[0], 0, p-1, 0, p)
}

// Matches of the active area are in the order of all matches, the last first,
// when it is on two pages.
func TestActiveMatchesOnTwoPagesAreInOrder(t *testing.T) {
	tm, p := newTwoPageActive(t, "Fizz\r\nX\r\nFizz")
	list := tm.Screen().Pages

	s := NewScreen(tm.Screen(), "Fizz")
	defer s.Close()
	s.SearchAll()
	matches := s.Matches()
	if len(matches) != 2 {
		t.Fatalf("matches = %d, want 2", len(matches))
	}
	expectHighlight(t, list, point.Screen, matches[0], 0, p+1, 3, p+1)
	expectHighlight(t, list, point.Screen, matches[1], 0, p-1, 3, p-1)
}

// The history search has the matches that start before the page where the
// active area starts, also if a soft-wrapped line goes from that page into the
// active area. The active area search does not have them again.
func TestActiveLeavesTheHistoryItsMatches(t *testing.T) {
	tm := newTermScrollback(t, 80, 5, -1)
	list := tm.Screen().Pages
	p := int(list.First().Capacity().Rows)
	feedStr(newStream(tm), "bc"+strings.Repeat("\r\n", p-1)+strings.Repeat("x", 78)+"abcd"+strings.Repeat("\r\n", 4))
	if top, _ := list.PointFromPin(point.Screen, list.TopLeft(point.Active)); top.Y != p {
		t.Fatalf("active area starts at row %d, want %d", top.Y, p)
	}

	s := NewScreen(tm.Screen(), "bc")
	defer s.Close()
	s.SearchAll()
	matches := s.Matches()
	if len(matches) != 2 {
		t.Fatalf("matches = %d, want 2", len(matches))
	}
	expectHighlight(t, list, point.Screen, matches[0], 79, p-1, 0, p)
	expectHighlight(t, list, point.Screen, matches[1], 0, 0, 1, 0)
}

// A tick after a resize, before the next feed, works on the pages as of the
// last feed: the history search still skips the matches of the page where the
// active area started, which the active area has. The resize moves the start
// pin of the history search to the pages it reflows into, and the history
// search took the matches of the old page a second time.
func TestTickAfterAResizeCountsNoMatchTwice(t *testing.T) {
	tm := newTermScrollback(t, 32, 1, -1)
	feedStr(newStream(tm), "a\r\nxa\r\nxxa")
	s := NewTerminal("a")
	defer s.Close(tm)
	if !s.Select(tm, SelectPrev, ScrollIfNeeded) {
		t.Fatal("no match selected")
	}
	if n := s.ActiveScreenSearch().MatchesLen(); n != 3 {
		t.Fatalf("matches = %d, want 3", n)
	}
	if err := tm.Resize(terminal.Resize{Cols: 24, Rows: 6}); err != nil {
		t.Fatal(err)
	}
	s.Tick()
	if n := s.ActiveScreenSearch().MatchesLen(); n != 3 {
		t.Fatalf("matches after a tick = %d, want 3", n)
	}
	pumpTerminalSearch(s, tm)
	if n := s.ActiveScreenSearch().MatchesLen(); n != 3 {
		t.Fatalf("matches after the search = %d, want 3", n)
	}
}

// indexIgnoreCaseASCII is the first start where the needle is equal under
// ASCII case folding, as found one start at a time.
func TestIndexIgnoreCaseASCIIIsTheFirstMatch(t *testing.T) {
	naive := func(h, n []byte) int {
		lower := func(c byte) byte {
			if 'A' <= c && c <= 'Z' {
				return c + 'a' - 'A'
			}
			return c
		}
	starts:
		for i := 0; i+len(n) <= len(h); i++ {
			for j := range n {
				if lower(h[i+j]) != lower(n[j]) {
					continue starts
				}
			}
			return i
		}
		return -1
	}
	// Few distinct bytes, so that there are many candidates, and the bytes
	// that differ only in bit 5 or are next to a letter.
	alphabet := []byte("aAbB`@{[zZ \x00\x01\x80\xc1\xe1")
	rng := rand.New(rand.NewPCG(1, 2))
	for trial := range 40000 {
		// Also long ones with few candidates, which SIMD skips many at a
		// time.
		h := make([]byte, rng.IntN(40))
		if trial%2 == 1 {
			h = make([]byte, rng.IntN(300))
		}
		for i := range h {
			h[i] = alphabet[rng.IntN(len(alphabet))]
			if trial%2 == 1 && rng.IntN(16) != 0 {
				h[i] = 'q'
			}
		}
		n := make([]byte, rng.IntN(4))
		for i := range n {
			n[i] = alphabet[rng.IntN(len(alphabet))]
		}
		if got, want := indexIgnoreCaseASCII(h, n), naive(h, n); got != want {
			t.Fatalf("indexIgnoreCaseASCII(%q, %q) = %d, want %d", h, n, got, want)
		}
	}
}
