// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
)

// Highlight is a range of cells. Start is not after End.
type Highlight struct{ Start, End Pin }

// SemanticHighlight returns the range of a type of content for the prompt that
// starts at the row of a pin. The range of input can include prompts of its
// continuation lines. ok is false if there is none.
//
// This uses the semantic content of the cells, so it finds nothing if programs
// do not use OSC 133.
func (l *List) SemanticHighlight(at Pin, content page.SemanticContent) (_ Highlight, ok bool) {
	// Up to the row before the next prompt.
	prompts := at.PromptIterator(RightDown, Pin{})
	p, ok := prompts.Next()
	assert(ok && p.Y == at.Y)
	end, _ := l.BottomRight(point.Screen)
	if next, ok := prompts.Next(); ok {
		if prev, ok := next.Up(1); ok {
			prev.X = prev.Node.Cols() - 1
			end = prev
		}
	}

	it := at.CellIterator(RightDown, end)
	if content == page.SemanticPromptContent {
		// All input lines are included.
		h := Highlight{at.Left(at.X), at}
		for p, ok := it.Next(); ok && p.Cell().SemanticContent() != page.SemanticOutput; p, ok = it.Next() {
			h.End = p
		}
		return h, true
	}

	// Cells are output by default, so only the ones with text count.
	var h Highlight
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		c := *p.Cell()
		s := c.SemanticContent()
		if content == page.SemanticOutput {
			if s == page.SemanticOutput {
				if c.HasText() {
					if h.Start.Node == nil {
						h.Start = p
					}
					h.End = p
				}
			} else if h.Start.Node != nil {
				break
			}
			continue
		}
		if s == page.SemanticOutput {
			break
		}
		if s == page.SemanticInput {
			if h.Start.Node == nil {
				h.Start = p
			}
			h.End = p
		}
	}
	return h, h.Start.Node != nil
}
