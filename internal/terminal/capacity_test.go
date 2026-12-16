// Ported from Ghostty src/terminal/Terminal.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package terminal

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// A program that prints many links and moves rows over the border of two pages
// made it panic.
//
// zig: terminal/Terminal.zig: Terminal: row shift into a page with a full hyperlink set
func TestRowShiftIntoAPageWithAFullHyperlinkSet(t *testing.T) {
	for _, c := range []struct {
		name, seq string
		below     bool // the full page is below the border
		tall      bool // no scrollback, and more rows than a page
		move      int  // rows that the row with new links moves
		discard   int  // the active row that is lost, or -1
	}{
		{"delete line", "\x1b[1;1H\x1b[M", false, false, -1, -1},
		{"scroll a region", "\x1b[2;24r\x1b[24;1H\n", false, false, -1, -1},
		{"scroll without scrollback", "\x1b[S", false, true, -1, -1},
		{"insert line", "\x1b[1;1H\x1b[L", true, false, 1, 23},
		{"scroll a region at the top", "\x1b[1;2r\x1b[2;1H\n", true, false, 0, -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := DefaultOptions(80, 24)
			capacity, _ := page.StdCapacity.AdjustCols(80)
			if c.tall {
				o = DefaultOptions(80, int(capacity.Rows)+10)
				o.MaxScrollbackBytes = new(0)
			}
			tm, err := New(o)
			noErr(t, err)
			pages := tm.Screen().Pages

			// The checks of a whole page after each write take too long.
			slow := page.SlowChecks
			page.SlowChecks = false
			defer func() { page.SlowChecks = slow }()

			fill := func() {
				if c.tall {
					feed(tm, "\x1b[2;1H") // the first row is lost
				}
				for n := 0; ; n++ {
					pg := tm.cursor().Page()
					if pg.Capacity().HyperlinkBytes == math.MaxUint16 && fullLinkSet(pg) {
						break
					}
					expect(t, n < int(capacity.Rows)*80)
					feed(tm, fmt.Sprintf("\x1b]8;;http://old/%d\x1b\\o\x1b]8;;\x1b\\", n))
				}
				if !c.below {
					feed(tm, "\r\n")
				}
			}
			add := func() {
				if c.tall {
					feed(tm, fmt.Sprintf("\x1b[%d;1H", pages.First().Rows()+1))
				} else {
					for pages.First().Next() == nil {
						feed(tm, "\r\n")
					}
					if c.below {
						feed(tm, "\x1b[1A")
					}
				}
				var b strings.Builder
				for x := range 80 {
					fmt.Fprintf(&b, "\x1b]8;;http://new/%d\x1b\\n", x)
				}
				feed(tm, b.String()+"\x1b]8;;\x1b\\\r\n")
			}
			src := func() pagelist.Pin { return pagelist.Pin{Node: pages.Last()} }
			if c.below {
				add()
				fill()
				src = func() pagelist.Pin { return pagelist.Pin{Node: pages.First(), Y: pages.First().Rows() - 1} }
			} else {
				fill()
				add()
			}
			expectEq(t, countNodes(pages), 2)
			from := src()
			at, ok := pages.PointFromPin(point.Active, from)
			expect(t, ok && at.Y >= 2)
			before := countLinks(pages)
			if c.discard >= 0 {
				for x := range 80 {
					if cellAt(tm, point.Active.At(x, c.discard)).Cell.Hyperlink() {
						before--
					}
				}
			}

			// The style of the cursor has to follow it to another page.
			feed(tm, "\x1b[1m"+c.seq)
			page.SlowChecks = true
			tm.Screen().AssertIntegrity()
			expect(t, tm.cursor().Style.Flags&page.Bold != 0)
			expect(t, tm.cursor().StyleID != 0)

			// The full page was split, and no link is lost.
			expectEq(t, countNodes(pages), 3)
			for x := range 80 {
				p := must(pages.Pin(point.Active.At(x, at.Y+c.move)))
				expect(t, p.Node != from.Node)
				expectEq(t, p.Cell().Codepoint(), 'n')
				pg := p.Node.Page()
				id := must(pg.LookupHyperlink(p.Row(), x))
				expectEq(t, pg.Hyperlink(id).URI, fmt.Sprintf("http://new/%d", x))
			}
			for n := pages.First(); n != nil; n = n.Next() {
				noErr(t, n.Page().VerifyIntegrity())
			}
			expectEq(t, countLinks(pages), before)
		})
	}
}

// fullLinkSet reports whether a page has no room for one more link.
func fullLinkSet(pg *page.Page) bool {
	id, err := pg.InsertHyperlink(page.Hyperlink{Implicit: math.MaxUint32, URI: "x"})
	if err == nil {
		pg.Hyperlinks.Release(id)
	}
	return err == page.ErrHyperlinkSetOutOfMemory
}

func countNodes(l *pagelist.List) (n int) {
	for p := l.First(); p != nil; p = p.Next() {
		n++
	}
	return n
}

func countLinks(l *pagelist.List) (n int) {
	for p := l.First(); p != nil; p = p.Next() {
		n += p.Page().HyperlinkCount()
	}
	return n
}

// zig: terminal/Terminal.zig: Terminal: OSC133A at x=0 ends a wide char wrap above it
func TestPromptAtTheLeftEdgeEndsAWideCharWrapAboveIt(t *testing.T) {
	tm := newTerm(t, 12, 5)
	feed(tm, "0123456789a中\r\x1b]133;A\x07")
	above, row := must(tm.Screen().Pages.Pin(point.Active.At(11, 0))), tm.cursor().Row()
	expect(t, !above.Row().Wrap())
	expect(t, !row.WrapContinuation())
	expectEq(t, above.Cell().Wide(), page.Narrow)
}

// zig: terminal/Terminal.zig: Terminal: OSC133P at x=0 keeps a wrapped prompt's wrap
func TestPromptPartAtTheLeftEdgeKeepsTheWrap(t *testing.T) {
	tm := newTerm(t, 12, 5)
	feed(tm, "\x1b]133;A;redraw=0\x070123456789abcdef\r\x1b]133;P;k=i\x07cdef")
	noErr(t, tm.Resize(Resize{Cols: 20, Rows: 5}))
	expectEq(t, tm.PlainString(), "0123456789abcdef")
}

// zig: terminal/Terminal.zig: Terminal: resize reflow doesn't join a prompt onto the row above
func TestResizeReflowDoesntJoinAPromptOntoTheRowAbove(t *testing.T) {
	// The shell clears a row that output wrapped onto and starts its prompt there.
	tm := newTerm(t, 12, 5)
	feed(tm, "0123456789abcdef\r\x1b[K\x1b]133;A;redraw=0\x07$ \x1b]133;B\x07ls")
	noErr(t, tm.Resize(Resize{Cols: 20, Rows: 5}))
	expectEq(t, tm.PlainString(), "0123456789ab\n$ ls")
}
