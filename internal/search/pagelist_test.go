// Ported from Ghostty src/terminal/search/pagelist.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

import (
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

// zig: terminal/search/pagelist.zig: simple search
func TestPageListSimpleSearch(t *testing.T) {
	tm := newTerm(t, 10, 10)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewPageList("Fizz", pages, pages.Last())
	defer s.Close()

	h, ok := s.Next()
	if !ok {
		t.Fatal("expected first match")
	}
	expectHighlight(t, pages, point.Active, h, 0, 2, 3, 2)

	h, ok = s.Next()
	if !ok {
		t.Fatal("expected second match")
	}
	expectHighlight(t, pages, point.Active, h, 0, 0, 3, 0)

	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches")
	}
	if s.Feed() {
		t.Fatal("expected Feed false on single page")
	}
}

// zig: terminal/search/pagelist.zig: feed multiple pages with matches
func TestPageListFeedMultiplePagesWithMatches(t *testing.T) {
	tm := newTerm(t, 10, 10)
	st := newStream(tm)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		feedStr(st, "\r\n")
	}
	feedStr(st, "Fizz")
	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	feedStr(st, "\r\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	feedStr(st, "Buzz\r\nFizz")

	s := NewPageList("Fizz", pages, pages.Last())
	defer s.Close()

	if _, ok := s.Next(); !ok {
		t.Fatal("expected match on last page")
	}
	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches on last page")
	}
	if !s.Feed() {
		t.Fatal("expected Feed true")
	}
	if _, ok := s.Next(); !ok {
		t.Fatal("expected match on first page")
	}
	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches on first page")
	}
	if s.Feed() {
		t.Fatal("expected Feed false")
	}
}

// zig: terminal/search/pagelist.zig: feed multiple pages no matches
func TestPageListFeedMultiplePagesNoMatches(t *testing.T) {
	tm := newTerm(t, 10, 10)
	st := newStream(tm)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		feedStr(st, "\r\n")
	}
	feedStr(st, "Hello")
	feedStr(st, "\r\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	feedStr(st, "World")

	s := NewPageList("Nope", pages, pages.Last())
	defer s.Close()

	if _, ok := s.Next(); ok {
		t.Fatal("expected no match on last page")
	}
	if !s.Feed() {
		t.Fatal("expected Feed true")
	}
	if _, ok := s.Next(); ok {
		t.Fatal("expected no match on first page")
	}
	if s.Feed() {
		t.Fatal("expected Feed false")
	}
}

// zig: terminal/search/pagelist.zig: feed iteratively through multiple matches
func TestPageListFeedIterativelyThroughMultipleMatches(t *testing.T) {
	tm := newTerm(t, 80, 24)
	st := newStream(tm)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		feedStr(st, "\r\n")
	}
	feedStr(st, "Page1Test")
	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	feedStr(st, "\r\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	feedStr(st, "Page2Test")

	s := NewPageList("Test", pages, pages.Last())
	defer s.Close()

	if _, ok := s.Next(); !ok {
		t.Fatal("expected match on page 2")
	}
	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches on page 2")
	}
	if !s.Feed() {
		t.Fatal("expected Feed true")
	}
	if _, ok := s.Next(); !ok {
		t.Fatal("expected match on page 1")
	}
	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches on page 1")
	}
	if s.Feed() {
		t.Fatal("expected Feed false")
	}
}

// zig: terminal/search/pagelist.zig: feed with match spanning page boundary
func TestPageListFeedWithMatchSpanningPageBoundary(t *testing.T) {
	tm := newTerm(t, 80, 24)
	st := newStream(tm)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		feedStr(st, "\r\n")
	}
	feedStr(st, strings.Repeat("x", pages.Cols()-2))
	feedStr(st, "Te")
	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	feedStr(st, "st")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}

	s := NewPageList("Test", pages, pages.Last())
	defer s.Close()

	if _, ok := s.Next(); ok {
		t.Fatal("expected no match on last page alone")
	}
	if !s.Feed() {
		t.Fatal("expected Feed true")
	}

	h, ok := s.Next()
	if !ok {
		t.Fatal("expected spanning match")
	}
	u := h.Highlight()
	if u.Start.Node == u.End.Node {
		t.Fatal("expected match across two nodes")
	}
	str := tm.Screen().SelectionString(screen.NewSelection(u.Start, u.End, false), true, nil)
	if str != "Test" {
		t.Fatalf("got %q, want %q", str, "Test")
	}

	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches")
	}
	if s.Feed() {
		t.Fatal("expected Feed false")
	}
}

// zig: terminal/search/pagelist.zig: compressed history match spanning page boundary remains compressed
func TestPageListCompressedHistoryMatchSpanningPageBoundaryRemainsCompressed(t *testing.T) {
	tm := newTermScrollback(t, 80, 24, 10*1024*1024)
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
	if second != pages.Last() {
		t.Fatal("expected second to be last")
	}

	for pages.Last() == second {
		feedStr(st, "\r\n")
	}
	for range pages.Rows() {
		feedStr(st, "\r\n")
	}
	if pages.TopLeft(point.Active).Node == second {
		t.Fatal("expected active area past second page")
	}

	pages.CompressAll()
	if !first.Compressed() || !second.Compressed() {
		t.Fatal("expected first and second pages compressed")
	}
	compressed := pages.MemoryStats()
	if compressed.CompressedPages < 2 {
		t.Fatalf("CompressedPages = %d, want >= 2", compressed.CompressedPages)
	}

	s := NewPageList("Test", pages, pages.Last())
	defer s.Close()

	var found pagelist.FlatHighlight
	var ok bool
	for range totalPages(pages) + 1 {
		if found, ok = s.Next(); ok {
			break
		}
		if !s.Feed() {
			break
		}
	}
	if !ok {
		t.Fatal("expected spanning match in compressed history")
	}

	u := found.Highlight()
	if u.Start.Node != first || u.End.Node != second {
		t.Fatalf("nodes = (%p, %p), want (%p, %p)", u.Start.Node, u.End.Node, first, second)
	}
	if u.Start.X != pages.Cols()-2 || u.End.X != 1 {
		t.Fatalf("x = (%d, %d), want (%d, 1)", u.Start.X, u.End.X, pages.Cols()-2)
	}

	if got := pages.MemoryStats(); got != compressed {
		t.Fatalf("MemoryStats changed: got %+v, want %+v", got, compressed)
	}
	if !first.Compressed() || !second.Compressed() {
		t.Fatal("expected first and second pages to remain compressed")
	}
}

// zig: terminal/search/pagelist.zig: feed with match spanning page boundary with newline
func TestPageListFeedWithMatchSpanningPageBoundaryWithNewline(t *testing.T) {
	tm := newTerm(t, 80, 24)
	st := newStream(tm)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		feedStr(st, "\r\n")
	}
	feedStr(st, strings.Repeat("x", pages.Cols()-2))
	feedStr(st, "Te")
	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	feedStr(st, "\r\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	feedStr(st, "st")

	s := NewPageList("Test", pages, pages.Last())
	defer s.Close()

	if _, ok := s.Next(); ok {
		t.Fatal("expected no match")
	}
	if !s.Feed() {
		t.Fatal("expected Feed true")
	}
	if _, ok := s.Next(); ok {
		t.Fatal("expected no match across newline")
	}
	if s.Feed() {
		t.Fatal("expected Feed false")
	}
}

// zig: terminal/search/pagelist.zig: feed with pruned page
func TestPageListFeedWithPrunedPage(t *testing.T) {
	zero := 0
	p := pagelist.New(pagelist.Options{Cols: 80, Rows: 24, MaxSize: &zero})

	page1Node := p.Last()
	page1 := page1Node.Page()
	for range int(page1.Capacity().Rows) - int(page1.Size.Rows) {
		if p.Grow() != nil {
			t.Fatal("expected nil grow within page1")
		}
	}

	page2Node := p.Grow()
	if page2Node == nil {
		t.Fatal("expected second page")
	}
	page2 := page2Node.Page()
	for range int(page2.Capacity().Rows) - int(page2.Size.Rows) {
		if p.Grow() != nil {
			t.Fatal("expected nil grow within page2")
		}
	}

	s := NewPageList("Test", p, p.Last())
	defer s.Close()
	if !s.Feed() {
		t.Fatal("expected Feed true")
	}
	if s.Feed() {
		t.Fatal("expected Feed false")
	}

	n := p.Grow()
	if n == nil || p.Last() != n {
		t.Fatal("expected recycled page at last")
	}
	if p.First() != page2Node || p.Last() != page1Node {
		t.Fatal("expected page1 recycled to last")
	}
	if s.Feed() {
		t.Fatal("expected Feed false after prune")
	}
}

// zig: terminal/search/pagelist.zig: feed keeps its tracked pin within a shorter page
func TestPageListFeedKeepsItsTrackedPinWithinAShorterPage(t *testing.T) {
	pages := pagelist.New(pagelist.Options{Cols: 10, Rows: 2})

	first := pages.First()
	for first.Rows() < int(first.Capacity().Rows) {
		pages.Grow()
	}
	second := pages.Grow()
	if second == nil {
		t.Fatal("expected second page")
	}
	for second.Rows() < int(second.Capacity().Rows) {
		pages.Grow()
	}

	if err := pages.Split(pagelist.Pin{Node: first, Y: 1, X: 0}); err != nil {
		t.Fatal(err)
	}
	shorter := first.Next()
	if shorter.Rows() >= second.Rows() {
		t.Fatalf("expected shorter.Rows (%d) < second.Rows (%d)", shorter.Rows(), second.Rows())
	}

	s := NewPageList("x", pages, second)
	defer s.Close()

	if !s.Feed() {
		t.Fatal("expected Feed true")
	}
	if s.pin.Node != shorter {
		t.Fatalf("pin.Node = %p, want %p", s.pin.Node, shorter)
	}
	if !pages.PinIsValid(*s.pin) {
		t.Fatal("expected tracked pin to remain valid")
	}
}

// zig: terminal/search/pagelist.zig: feed discovers pages prepended after exhaustion
func TestPageListFeedDiscoversPagesPrependedAfterExhaustion(t *testing.T) {
	tm := newTermScrollback(t, 10, 10, -1)
	st := newStream(tm)
	feedStr(st, "Fizz")
	pages := tm.Screen().Pages

	s := NewPageList("Fizz", pages, pages.Last())
	defer s.Close()
	if _, ok := s.Next(); !ok {
		t.Fatal("expected match")
	}
	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches")
	}
	if s.Feed() {
		t.Fatal("expected Feed false")
	}

	oldFirst := pages.First()
	alloc := pages.AllocatePage(page.NewCapacity(10, 2))
	pg := alloc.Page()
	pg.Size.Rows = 2
	for x, c := range "Fizz" {
		_, cell := pg.RowAndCell(x, 1)
		*cell = page.NewCell(uint32(c))
	}
	if err := alloc.Prepend(false); err != nil {
		t.Fatal(err)
	}

	prepended := pages.First()
	if prepended == oldFirst {
		t.Fatal("expected new first page")
	}
	if s.pin.Node != oldFirst {
		t.Fatalf("pin.Node = %p, want oldFirst %p", s.pin.Node, oldFirst)
	}

	if !s.Feed() {
		t.Fatal("expected Feed true after prepend")
	}
	if s.pin.Node != prepended {
		t.Fatalf("pin.Node = %p, want prepended %p", s.pin.Node, prepended)
	}
	h, ok := s.Next()
	if !ok {
		t.Fatal("expected match in prepended page")
	}
	u := h.Highlight()
	if u.Start.Node != prepended || u.End.Node != prepended {
		t.Fatal("expected match on prepended page")
	}
	if u.Start.Y != 1 || u.Start.X != 0 || u.End.X != 3 {
		t.Fatalf("got (%d,%d)..(%d,%d), want (0,1)..(3,1)", u.Start.X, u.Start.Y, u.End.X, u.End.Y)
	}
	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches")
	}
	if s.Feed() {
		t.Fatal("expected Feed false")
	}
}
