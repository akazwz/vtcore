// Ported from Ghostty src/terminal/search/sliding_window.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

import (
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/point"
)

// zig: terminal/search/sliding_window.zig: SlidingWindow empty on init
func TestSlidingWindowEmptyOnInit(t *testing.T) {
	w := newSlidingWindow(dirForward, "boo!")
	if w.data.len() != 0 {
		t.Fatalf("data.len = %d, want 0", w.data.len())
	}
	if w.meta.len() != 0 {
		t.Fatalf("meta.len = %d, want 0", w.meta.len())
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow empty needle has no matches
func TestSlidingWindowEmptyNeedleHasNoMatches(t *testing.T) {
	w := newSlidingWindow(dirForward, "")
	tm := newTermScrollback(t, 80, 24, 0)
	printStr(t, tm, "hello")

	w.append(tm.Screen().Pages.First())
	if _, ok := w.next(); ok {
		t.Fatal("expected no matches for empty needle")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append
func TestSlidingWindowSingleAppend(t *testing.T) {
	w := newSlidingWindow(dirForward, "boo!")
	tm := newTermScrollback(t, 80, 24, 0)
	printStr(t, tm, "hello. boo! hello. boo!")
	pages := tm.Screen().Pages

	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	w.append(pages.First())

	h, ok := w.next()
	if !ok {
		t.Fatal("expected first match")
	}
	expectHighlight(t, pages, point.Active, h, 7, 0, 10, 0)

	h, ok = w.next()
	if !ok {
		t.Fatal("expected second match")
	}
	expectHighlight(t, pages, point.Active, h, 19, 0, 22, 0)

	if _, ok := w.next(); ok {
		t.Fatal("expected no third match")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no match on repeated next")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append case insensitive ASCII
func TestSlidingWindowSingleAppendCaseInsensitiveASCII(t *testing.T) {
	w := newSlidingWindow(dirForward, "Boo!")
	tm := newTermScrollback(t, 80, 24, 0)
	printStr(t, tm, "hello. boo! hello. boo!")
	pages := tm.Screen().Pages

	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	w.append(pages.First())

	h, ok := w.next()
	if !ok {
		t.Fatal("expected first match")
	}
	expectHighlight(t, pages, point.Active, h, 7, 0, 10, 0)

	h, ok = w.next()
	if !ok {
		t.Fatal("expected second match")
	}
	expectHighlight(t, pages, point.Active, h, 19, 0, 22, 0)

	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append single char
func TestSlidingWindowSingleAppendSingleChar(t *testing.T) {
	w := newSlidingWindow(dirForward, "b")
	tm := newTermScrollback(t, 80, 24, 0)
	printStr(t, tm, "hello. boo! hello. boo!")
	pages := tm.Screen().Pages

	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	w.append(pages.First())

	h, ok := w.next()
	if !ok {
		t.Fatal("expected first match")
	}
	expectHighlight(t, pages, point.Active, h, 7, 0, 7, 0)

	h, ok = w.next()
	if !ok {
		t.Fatal("expected second match")
	}
	expectHighlight(t, pages, point.Active, h, 19, 0, 19, 0)

	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append no match
func TestSlidingWindowSingleAppendNoMatch(t *testing.T) {
	w := newSlidingWindow(dirForward, "nope!")
	tm := newTermScrollback(t, 80, 24, 0)
	printStr(t, tm, "hello. boo! hello. boo!")
	pages := tm.Screen().Pages

	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	w.append(pages.First())

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if w.meta.len() != 1 {
		t.Fatalf("meta.len = %d, want 1", w.meta.len())
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow two pages
func TestSlidingWindowTwoPages(t *testing.T) {
	w := newSlidingWindow(dirForward, "boo!")
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "boo!")
	if pages.First() != pages.Last() {
		t.Fatal("expected still on first page")
	}
	printStr(t, tm, "\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	printStr(t, tm, "hello. boo!")

	node := pages.First()
	w.append(node)
	w.append(node.Next())

	h, ok := w.next()
	if !ok {
		t.Fatal("expected first match")
	}
	expectHighlight(t, pages, point.Active, h, 76, 22, 79, 22)

	h, ok = w.next()
	if !ok {
		t.Fatal("expected second match")
	}
	expectHighlight(t, pages, point.Active, h, 7, 23, 10, 23)

	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow two pages single char
func TestSlidingWindowTwoPagesSingleChar(t *testing.T) {
	w := newSlidingWindow(dirForward, "b")
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "boo!")
	if pages.First() != pages.Last() {
		t.Fatal("expected still on first page")
	}
	printStr(t, tm, "\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	printStr(t, tm, "hello. boo!")

	node := pages.First()
	w.append(node)
	w.append(node.Next())

	h, ok := w.next()
	if !ok {
		t.Fatal("expected first match")
	}
	expectHighlight(t, pages, point.Active, h, 76, 22, 76, 22)

	h, ok = w.next()
	if !ok {
		t.Fatal("expected second match")
	}
	expectHighlight(t, pages, point.Active, h, 7, 23, 7, 23)

	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow two pages match across boundary
func TestSlidingWindowTwoPagesMatchAcrossBoundary(t *testing.T) {
	w := newSlidingWindow(dirForward, "hello, world")
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "hell")
	if pages.First() != pages.Last() {
		t.Fatal("expected still on first page")
	}
	printStr(t, tm, "o, world!")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}

	node := pages.First()
	w.append(node)
	w.append(node.Next())

	h, ok := w.next()
	if !ok {
		t.Fatal("expected match across boundary")
	}
	expectHighlight(t, pages, point.Active, h, 76, 22, 7, 23)

	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if w.meta.len() != 2 {
		t.Fatalf("meta.len = %d, want 2", w.meta.len())
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow two pages no match across boundary with newline
func TestSlidingWindowTwoPagesNoMatchAcrossBoundaryWithNewline(t *testing.T) {
	w := newSlidingWindow(dirForward, "hello, world")
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "hell")
	if pages.First() != pages.Last() {
		t.Fatal("expected still on first page")
	}
	printStr(t, tm, "\no, world!")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}

	node := pages.First()
	w.append(node)
	w.append(node.Next())

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if w.meta.len() != 2 {
		t.Fatalf("meta.len = %d, want 2", w.meta.len())
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow two pages no match across boundary with newline reverse
func TestSlidingWindowTwoPagesNoMatchAcrossBoundaryWithNewlineReverse(t *testing.T) {
	w := newSlidingWindow(dirReverse, "hello, world")
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "hell")
	if pages.First() != pages.Last() {
		t.Fatal("expected still on first page")
	}
	printStr(t, tm, "\no, world!")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}

	node := pages.First()
	w.append(node.Next())
	w.append(node)

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow two pages no match prunes first page
func TestSlidingWindowTwoPagesNoMatchPrunesFirstPage(t *testing.T) {
	w := newSlidingWindow(dirForward, "nope!")
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "boo!")
	if pages.First() != pages.Last() {
		t.Fatal("expected still on first page")
	}
	printStr(t, tm, "\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	printStr(t, tm, "hello. boo!")

	node := pages.First()
	w.append(node)
	w.append(node.Next())

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if w.meta.len() != 1 {
		t.Fatalf("meta.len = %d, want 1", w.meta.len())
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow two pages no match keeps both pages
func TestSlidingWindowTwoPagesNoMatchKeepsBothPages(t *testing.T) {
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "boo!")
	if pages.First() != pages.Last() {
		t.Fatal("expected still on first page")
	}
	printStr(t, tm, "\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	printStr(t, tm, "hello. boo!")

	needle := strings.Repeat("x", firstPageRows*pages.Cols())
	w := newSlidingWindow(dirForward, needle)

	node := pages.First()
	w.append(node)
	w.append(node.Next())

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if w.meta.len() != 2 {
		t.Fatalf("meta.len = %d, want 2", w.meta.len())
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append across circular buffer boundary
func TestSlidingWindowSingleAppendAcrossCircularBufferBoundary(t *testing.T) {
	w := newSlidingWindow(dirForward, "abc")
	tm := newTermScrollback(t, 80, 24, 0)
	printStr(t, tm, "XXXXXXXXXXXXXXXXXXXboo!XXXXX")
	pages := tm.Screen().Pages

	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	node := pages.First()
	w.append(node)
	w.append(node)
	if s := w.data.slices(0, w.data.len()); len(s[0]) == 0 || len(s[1]) != 0 {
		t.Fatalf("expected no wrap yet: s0=%d s1=%d", len(s[0]), len(s[1]))
	}

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if w.meta.len() != 1 {
		t.Fatalf("meta.len = %d, want 1", w.meta.len())
	}

	w.testChangeNeedle("boo")
	w.append(node)
	if s := w.data.slices(0, w.data.len()); len(s[0]) == 0 || len(s[1]) == 0 {
		t.Fatalf("expected wrap around: s0=%d s1=%d", len(s[0]), len(s[1]))
	}

	h, ok := w.next()
	if !ok {
		t.Fatal("expected match")
	}
	expectHighlight(t, pages, point.Active, h, 19, 0, 21, 0)
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append match on boundary
func TestSlidingWindowSingleAppendMatchOnBoundary(t *testing.T) {
	w := newSlidingWindow(dirForward, "abcd")
	tm := newTermScrollback(t, 80, 24, 0)
	printStr(t, tm, "o!XXXXXXXXXXXXXXXXXXXbo")
	pages := tm.Screen().Pages

	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	node := pages.First()
	node.Page().Row(node.Rows() - 1).SetWrap(true)

	w.append(node)
	w.append(node)
	if s := w.data.slices(0, w.data.len()); len(s[0]) == 0 || len(s[1]) != 0 {
		t.Fatalf("expected no wrap yet: s0=%d s1=%d", len(s[0]), len(s[1]))
	}

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if w.meta.len() != 1 {
		t.Fatalf("meta.len = %d, want 1", w.meta.len())
	}

	w.testChangeNeedle("boo!")
	w.append(node)
	if s := w.data.slices(0, w.data.len()); len(s[0]) == 0 || len(s[1]) == 0 {
		t.Fatalf("expected wrap around: s0=%d s1=%d", len(s[0]), len(s[1]))
	}

	h, ok := w.next()
	if !ok {
		t.Fatal("expected match on circular buffer boundary")
	}
	expectHighlight(t, pages, point.Active, h, 21, 0, 1, 0)
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append reversed
func TestSlidingWindowSingleAppendReversed(t *testing.T) {
	w := newSlidingWindow(dirReverse, "boo!")
	tm := newTermScrollback(t, 80, 24, 0)
	printStr(t, tm, "hello. boo! hello. boo!")
	pages := tm.Screen().Pages

	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	w.append(pages.First())

	h, ok := w.next()
	if !ok {
		t.Fatal("expected first match")
	}
	expectHighlight(t, pages, point.Active, h, 19, 0, 22, 0)

	h, ok = w.next()
	if !ok {
		t.Fatal("expected second match")
	}
	expectHighlight(t, pages, point.Active, h, 7, 0, 10, 0)

	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append no match reversed
func TestSlidingWindowSingleAppendNoMatchReversed(t *testing.T) {
	w := newSlidingWindow(dirReverse, "nope!")
	tm := newTermScrollback(t, 80, 24, 0)
	printStr(t, tm, "hello. boo! hello. boo!")
	pages := tm.Screen().Pages

	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	w.append(pages.First())

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if w.meta.len() != 1 {
		t.Fatalf("meta.len = %d, want 1", w.meta.len())
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow two pages reversed
func TestSlidingWindowTwoPagesReversed(t *testing.T) {
	w := newSlidingWindow(dirReverse, "boo!")
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "boo!")
	if pages.First() != pages.Last() {
		t.Fatal("expected still on first page")
	}
	printStr(t, tm, "\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	printStr(t, tm, "hello. boo!")

	node := pages.First()
	w.append(node.Next())
	w.append(node)

	h, ok := w.next()
	if !ok {
		t.Fatal("expected first match")
	}
	expectHighlight(t, pages, point.Active, h, 7, 23, 10, 23)

	h, ok = w.next()
	if !ok {
		t.Fatal("expected second match")
	}
	expectHighlight(t, pages, point.Active, h, 76, 22, 79, 22)

	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow two pages match across boundary reversed
func TestSlidingWindowTwoPagesMatchAcrossBoundaryReversed(t *testing.T) {
	w := newSlidingWindow(dirReverse, "hello, world")
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "hell")
	if pages.First() != pages.Last() {
		t.Fatal("expected still on first page")
	}
	printStr(t, tm, "o, world!")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}

	node := pages.First()
	w.append(node.Next())
	w.append(node)

	h, ok := w.next()
	if !ok {
		t.Fatal("expected match across boundary")
	}
	if len(h.Chunks) != 2 {
		t.Fatalf("len(Chunks) = %d, want 2", len(h.Chunks))
	}
	if h.Chunks[0].Node != node || h.Chunks[0].Serial != node.Serial() {
		t.Fatalf("chunk 0 = %+v, want node=%p serial=%d", h.Chunks[0], node, node.Serial())
	}
	if h.Chunks[1].Node != node.Next() || h.Chunks[1].Serial != node.Next().Serial() {
		t.Fatalf("chunk 1 = %+v, want node=%p serial=%d", h.Chunks[1], node.Next(), node.Next().Serial())
	}
	expectHighlight(t, pages, point.Active, h, 76, 22, 7, 23)

	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if w.meta.len() != 1 {
		t.Fatalf("meta.len = %d, want 1", w.meta.len())
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow two pages no match prunes first page reversed
func TestSlidingWindowTwoPagesNoMatchPrunesFirstPageReversed(t *testing.T) {
	w := newSlidingWindow(dirReverse, "nope!")
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "boo!")
	if pages.First() != pages.Last() {
		t.Fatal("expected still on first page")
	}
	printStr(t, tm, "\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	printStr(t, tm, "hello. boo!")

	node := pages.First()
	w.append(node.Next())
	w.append(node)

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if w.meta.len() != 1 {
		t.Fatalf("meta.len = %d, want 1", w.meta.len())
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow two pages no match keeps both pages reversed
func TestSlidingWindowTwoPagesNoMatchKeepsBothPagesReversed(t *testing.T) {
	tm := newTermScrollback(t, 80, 24, 1000)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	for range firstPageRows - 1 {
		printStr(t, tm, "\n")
	}
	printStr(t, tm, strings.Repeat("x", pages.Cols()-4))
	printStr(t, tm, "boo!")
	if pages.First() != pages.Last() {
		t.Fatal("expected still on first page")
	}
	printStr(t, tm, "\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	printStr(t, tm, "hello. boo!")

	needle := strings.Repeat("x", firstPageRows*pages.Cols())
	w := newSlidingWindow(dirReverse, needle)

	node := pages.First()
	w.append(node.Next())
	w.append(node)

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if w.meta.len() != 2 {
		t.Fatalf("meta.len = %d, want 2", w.meta.len())
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append across circular buffer boundary reversed
func TestSlidingWindowSingleAppendAcrossCircularBufferBoundaryReversed(t *testing.T) {
	w := newSlidingWindow(dirReverse, "abc")
	tm := newTermScrollback(t, 80, 24, 0)
	printStr(t, tm, "XXXXXXXXXXXXXXXXXXXboo!XXXXX")
	pages := tm.Screen().Pages

	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	node := pages.First()
	w.append(node)
	w.append(node)
	if s := w.data.slices(0, w.data.len()); len(s[0]) == 0 || len(s[1]) != 0 {
		t.Fatalf("expected no wrap yet: s0=%d s1=%d", len(s[0]), len(s[1]))
	}

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if w.meta.len() != 1 {
		t.Fatalf("meta.len = %d, want 1", w.meta.len())
	}

	w.testChangeNeedle("oob")
	w.append(node)
	if s := w.data.slices(0, w.data.len()); len(s[0]) == 0 || len(s[1]) == 0 {
		t.Fatalf("expected wrap around: s0=%d s1=%d", len(s[0]), len(s[1]))
	}

	h, ok := w.next()
	if !ok {
		t.Fatal("expected match")
	}
	expectHighlight(t, pages, point.Active, h, 19, 0, 21, 0)
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append match on boundary reversed
func TestSlidingWindowSingleAppendMatchOnBoundaryReversed(t *testing.T) {
	w := newSlidingWindow(dirReverse, "abcd")
	tm := newTermScrollback(t, 80, 24, 0)
	printStr(t, tm, "o!XXXXXXXXXXXXXXXXXXXbo")
	pages := tm.Screen().Pages

	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	node := pages.First()
	node.Page().Row(node.Rows() - 1).SetWrap(true)

	w.append(node)
	w.append(node)
	if s := w.data.slices(0, w.data.len()); len(s[0]) == 0 || len(s[1]) != 0 {
		t.Fatalf("expected no wrap yet: s0=%d s1=%d", len(s[0]), len(s[1]))
	}

	if _, ok := w.next(); ok {
		t.Fatal("expected no match")
	}
	if w.meta.len() != 1 {
		t.Fatalf("meta.len = %d, want 1", w.meta.len())
	}

	w.testChangeNeedle("!oob")
	w.append(node)
	if s := w.data.slices(0, w.data.len()); len(s[0]) == 0 || len(s[1]) == 0 {
		t.Fatalf("expected wrap around: s0=%d s1=%d", len(s[0]), len(s[1]))
	}

	h, ok := w.next()
	if !ok {
		t.Fatal("expected match on circular buffer boundary")
	}
	expectHighlight(t, pages, point.Active, h, 21, 0, 1, 0)
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append soft wrapped
func TestSlidingWindowSingleAppendSoftWrapped(t *testing.T) {
	w := newSlidingWindow(dirForward, "boo!")
	tm := newTerm(t, 4, 5)
	st := newStream(tm)
	feedStr(st, "A\r\nxxboo!\r\nC")

	pages := tm.Screen().Pages
	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	w.append(pages.First())

	h, ok := w.next()
	if !ok {
		t.Fatal("expected match")
	}
	expectHighlight(t, pages, point.Active, h, 2, 1, 1, 2)

	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow single append reversed soft wrapped
func TestSlidingWindowSingleAppendReversedSoftWrapped(t *testing.T) {
	w := newSlidingWindow(dirReverse, "boo!")
	tm := newTerm(t, 4, 5)
	st := newStream(tm)
	feedStr(st, "A\r\nxxboo!\r\nC")

	pages := tm.Screen().Pages
	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	w.append(pages.First())

	h, ok := w.next()
	if !ok {
		t.Fatal("expected match")
	}
	expectHighlight(t, pages, point.Active, h, 2, 1, 1, 2)

	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
	if _, ok := w.next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/sliding_window.zig: SlidingWindow append whitespace only node
func TestSlidingWindowAppendWhitespaceOnlyNode(t *testing.T) {
	w := newSlidingWindow(dirForward, "x")
	tm := newTermScrollback(t, 80, 24, 0)
	pages := tm.Screen().Pages

	node := pages.First()
	node.Page().Row(node.Rows() - 1).SetWrap(true)

	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	w.append(node)

	if _, ok := w.next(); ok {
		t.Fatal("expected no matches")
	}
}

// testChangeNeedle replaces the needle with another of the exact same length.
func (w *slidingWindow) testChangeNeedle(needle string) {
	assert(len(needle) == len(w.needle))
	copy(w.needle, needle)
}
