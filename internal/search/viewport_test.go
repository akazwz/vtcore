// Ported from Ghostty src/terminal/search/viewport.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

import (
	"testing"

	"github.com/akazwz/vtcore/internal/point"
)

// zig: terminal/search/viewport.zig: simple search
func TestViewportSimpleSearch(t *testing.T) {
	tm := newTerm(t, 10, 10)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewViewport("Fizz")
	if !s.Update(pages) {
		t.Fatal("expected initial Update true")
	}
	// Viewport contains active so Update should always re-search.
	if !s.Update(pages) {
		t.Fatal("expected second Update true")
	}

	h, ok := s.Next()
	if !ok {
		t.Fatal("expected first match")
	}
	expectHighlight(t, pages, point.Active, h, 0, 0, 3, 0)

	h, ok = s.Next()
	if !ok {
		t.Fatal("expected second match")
	}
	expectHighlight(t, pages, point.Active, h, 0, 2, 3, 2)

	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/viewport.zig: fingerprint detects node generation changes
func TestViewportFingerprintDetectsNodeGenerationChanges(t *testing.T) {
	tm := newTerm(t, 10, 10)
	pages := tm.Screen().Pages

	s := NewViewport("needle")
	s.TrackActiveDirty = true
	s.ActiveDirty = false

	if !s.Update(pages) {
		t.Fatal("expected initial Update true")
	}
	if s.Update(pages) {
		t.Fatal("expected unchanged Update false")
	}

	oldEntry := s.fingerprint.entries[0]
	node := pages.First()
	if node != oldEntry.node {
		t.Fatal("expected first node in fingerprint")
	}
	pages.InvalidateNodeLayout(node)

	if !s.Update(pages) {
		t.Fatal("expected Update true after serial change")
	}
	newEntry := s.fingerprint.entries[0]
	if oldEntry.node != newEntry.node {
		t.Fatal("expected same node pointer")
	}
	if oldEntry.serial == newEntry.serial {
		t.Fatal("expected updated serial")
	}
}

// zig: terminal/search/viewport.zig: fingerprint only allocates on changes
func TestViewportFingerprintOnlyAllocatesOnChanges(t *testing.T) {
	tm := newTerm(t, 10, 10)
	pages := tm.Screen().Pages

	s := NewViewport("needle")
	s.TrackActiveDirty = true
	s.ActiveDirty = false

	if !s.Update(pages) {
		t.Fatal("expected initial Update true")
	}

	allocs := testing.AllocsPerRun(10, func() {
		if s.Update(pages) {
			t.Fatal("expected unchanged Update false")
		}
	})
	if allocs != 0 {
		t.Fatalf("allocs on unchanged viewport = %v, want 0", allocs)
	}
}

// zig: terminal/search/viewport.zig: clear screen and search
func TestViewportClearScreenAndSearch(t *testing.T) {
	tm := newTerm(t, 10, 10)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewViewport("Fizz")
	if !s.Update(pages) {
		t.Fatal("expected initial Update true")
	}

	feedStr(st, "\x1b[2J")
	feedStr(st, "\x1b[H")
	feedStr(st, "Buzz\r\nFizz\r\nBuzz")
	if !s.Update(pages) {
		t.Fatal("expected Update true after clear")
	}

	h, ok := s.Next()
	if !ok {
		t.Fatal("expected match")
	}
	expectHighlight(t, pages, point.Active, h, 0, 1, 3, 1)

	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/viewport.zig: clear screen and search dirty tracking
func TestViewportClearScreenAndSearchDirtyTracking(t *testing.T) {
	tm := newTerm(t, 10, 10)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewViewport("Fizz")
	s.TrackActiveDirty = true
	s.ActiveDirty = false

	if !s.Update(pages) {
		t.Fatal("expected initial Update true")
	}
	if s.Update(pages) {
		t.Fatal("expected unchanged Update false")
	}

	feedStr(st, "\x1b[2J")
	feedStr(st, "\x1b[H")
	feedStr(st, "Buzz\r\nFizz\r\nBuzz")

	if s.Update(pages) {
		t.Fatal("expected Update false when active not marked dirty")
	}

	s.ActiveDirty = true
	if !s.Update(pages) {
		t.Fatal("expected Update true when active marked dirty")
	}

	h, ok := s.Next()
	if !ok {
		t.Fatal("expected match")
	}
	expectHighlight(t, pages, point.Active, h, 0, 1, 3, 1)

	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches")
	}
}

// zig: terminal/search/viewport.zig: history search, no active area
func TestViewportHistorySearchNoActiveArea(t *testing.T) {
	tm := newTerm(t, 10, 2)
	st := newStream(tm)
	pages := tm.Screen().Pages

	firstPageRows := int(pages.First().Capacity().Rows)
	feedStr(st, "Fizz\r\n")
	for range firstPageRows - 2 {
		feedStr(st, "\r\n")
	}
	if pages.First() != pages.Last() {
		t.Fatal("expected single page")
	}
	feedStr(st, "\r\n")
	if pages.First() == pages.Last() {
		t.Fatal("expected second page")
	}
	feedStr(st, "Buzz\r\nFizz")

	tm.ScrollTop()

	s := NewViewport("Fizz")
	if !s.Update(pages) {
		t.Fatal("expected initial Update true")
	}

	h, ok := s.Next()
	if !ok {
		t.Fatal("expected match")
	}
	expectHighlight(t, pages, point.Screen, h, 0, 0, 3, 0)

	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches")
	}
	// Viewport doesn't contain active.
	if s.Update(pages) {
		t.Fatal("expected Update false when viewport outside active")
	}
	if _, ok := s.Next(); ok {
		t.Fatal("expected no matches")
	}
}
