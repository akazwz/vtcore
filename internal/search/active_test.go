// Ported from Ghostty src/terminal/search/active.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

import (
	"testing"

	"github.com/akazwz/vtcore/internal/point"
)

// zig: terminal/search/active.zig: simple search
func TestActiveSimpleSearch(t *testing.T) {
	tm := newTerm(t, 10, 10)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewActive("Fizz")
	s.Update(pages)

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

// zig: terminal/search/active.zig: clear screen and search
func TestActiveClearScreenAndSearch(t *testing.T) {
	tm := newTerm(t, 10, 10)
	st := newStream(tm)
	feedStr(st, "Fizz\r\nBuzz\r\nFizz\r\nBang")
	pages := tm.Screen().Pages

	s := NewActive("Fizz")
	s.Update(pages)

	feedStr(st, "\x1b[2J")
	feedStr(st, "\x1b[H")
	feedStr(st, "Buzz\r\nFizz\r\nBuzz")
	s.Update(pages)

	h, ok := s.Next()
	if !ok {
		t.Fatal("expected match")
	}
	expectHighlight(t, pages, point.Active, h, 0, 1, 3, 1)

	if _, ok := s.Next(); ok {
		t.Fatal("expected no more matches")
	}
}
