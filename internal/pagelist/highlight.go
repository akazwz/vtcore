// Ported from Ghostty src/terminal/highlight.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

// Highlight is a range of cells. Start is not after End. It is only valid until
// the list changes. What the shape of the range is, such as a rectangle, is up
// to the user of it.
type Highlight struct{ Start, End Pin }

// Eql reports whether the ranges are equal.
func (h Highlight) Eql(o Highlight) bool { return h.Start.Eql(o.Start) && h.End.Eql(o.End) }

// Track returns a tracked highlight of the range.
func (h Highlight) Track(l *List) TrackedHighlight {
	return TrackedHighlight{l.TrackPin(h.Start), l.TrackPin(h.End)}
}

// TrackedHighlight is a range of cells with pins that stay valid when the list
// changes. A value with pins that are tracked by something else is valid too.
type TrackedHighlight struct{ Start, End *Pin }

// Untrack untracks the pins.
func (h TrackedHighlight) Untrack(l *List) {
	l.UntrackPin(h.Start)
	l.UntrackPin(h.End)
}

// FlatHighlight is a range of cells as a list of parts of pages. It can be
// traversed without using the nodes, which can be removed.
type FlatHighlight struct {
	// Chunks has the rows: the first is Start of the first chunk and the last
	// is before End of the last chunk.
	Chunks []FlatChunk

	// TopX is the column in the first row, and BottomX the one in the last.
	// BottomX can be lower.
	TopX, BottomX int
}

// FlatChunk is a [Chunk] with the generation of the page, so that it can be
// checked with [List.NodeIsValid].
type FlatChunk struct {
	Node       *Node
	Serial     uint64
	Start, End int
}

// Flatten returns the range as parts of pages.
func (h Highlight) Flatten() FlatHighlight {
	f := FlatHighlight{TopX: h.Start.X, BottomX: h.End.X}
	it := h.Start.PageIterator(RightDown, h.End)
	for c, ok := it.Next(); ok; c, ok = it.Next() {
		f.Chunks = append(f.Chunks, FlatChunk{c.Node, c.Node.serial, c.Start, c.End})
	}
	return f
}

// Clone returns a copy.
func (f FlatHighlight) Clone() FlatHighlight {
	f.Chunks = append([]FlatChunk(nil), f.Chunks...)
	return f
}

// StartPin returns the first cell. There must be chunks.
func (f FlatHighlight) StartPin() Pin {
	c := f.Chunks[0]
	return Pin{Node: c.Node, X: f.TopX, Y: c.Start}
}

// EndPin returns the last cell. There must be chunks.
func (f FlatHighlight) EndPin() Pin {
	c := f.Chunks[len(f.Chunks)-1]
	return Pin{Node: c.Node, X: f.BottomX, Y: c.End - 1}
}

// Highlight returns the range as pins. There must be chunks.
func (f FlatHighlight) Highlight() Highlight { return Highlight{f.StartPin(), f.EndPin()} }
