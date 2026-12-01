// Ported from Ghostty src/terminal/compress/Page.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import (
	"bytes"
	"math/rand/v2"
	"testing"

	"github.com/akazwz/vtcore/internal/lz4"
)

func (p *Page) raw() []byte { return p.appendRaw(nil) }

func (p *Page) discarded() bool { return p.rows == nil && p.cells == nil }

// zig: terminal/compress/Page.zig: compressed Page retained mapping round trip
func TestCompressedRoundTrip(t *testing.T) {
	// The source also checks that the memory stays at its address. Here the
	// Page does, and its slices are new.
	c := NewCapacity(12, 9)
	c.Styles, c.GraphemeBytes, c.StringBytes = 8, 128, 128
	p := New(c)
	p.Size = Size{10, 7}
	p.Dirty = true

	// Change both the slices and the Page itself, which has the counters of
	// the sets.
	row, cell := p.RowAndCell(2, 3)
	*cell = NewCell('A')
	noErr(t, p.AppendGrapheme(row, 2, 0x0301))
	style := must[StyleID](t)(p.Styles.Add(Style{Flags: Bold}))
	cell.SetStyleID(style)
	row.SetStyled(true)
	link := must[HyperlinkID](t)(p.InsertHyperlink(Hyperlink{
		Explicit: true, ID: "compressed-page", URI: "https://ghostty.org/docs",
	}))
	noErr(t, p.SetHyperlink(row, 2, link))
	noErr(t, p.VerifyIntegrity())

	expected := p.raw()
	encoded, compressed := p.Compress()
	ok(t, compressed)
	ok(t, len(encoded) < len(expected))
	expectedEncoded := bytes.Clone(encoded)
	ok(t, bytes.Equal(p.raw(), expected))

	p.Discard()
	ok(t, p.discarded())

	clone := must[*Page](t)(p.RestoreClone(encoded))
	ok(t, p.discarded())
	ok(t, bytes.Equal(encoded, expectedEncoded))
	ok(t, bytes.Equal(clone.raw(), expected))
	eq(t, clone.Size, p.Size)
	ok(t, clone.Dirty)
	noErr(t, clone.VerifyIntegrity())

	noErr(t, p.Restore(encoded))
	ok(t, bytes.Equal(p.raw(), expected))
	eq(t, p.Size, Size{10, 7})
	ok(t, p.Dirty)
	noErr(t, p.VerifyIntegrity())

	row, cell = p.RowAndCell(2, 3)
	slicesEq(t, p.LookupGrapheme(row, 2), 0x0301)
	eq(t, p.Styles.Get(cell.StyleID()).Flags, Bold)
	id, found := p.LookupHyperlink(row, 2)
	ok(t, found)
	eq(t, p.Hyperlink(id), Hyperlink{
		Explicit: true, ID: "compressed-page", URI: "https://ghostty.org/docs",
	})

	// The copy does not share memory.
	row.SetDirty(true)
	row, _ = clone.RowAndCell(2, 3)
	ok(t, !row.Dirty())
}

// zig: terminal/compress/Page.zig: compressed Page requires the maximum useful scratch
func TestCompressedRequiredScratch(t *testing.T) {
	raw := New(NewCapacity(4, 4)).raw()
	expected := bytes.Clone(raw)
	required := RequiredScratch(len(raw))
	eq(t, required, len(raw)-compressedOverhead-1)
	bound := must[int](t)(lz4.CompressBound(len(raw)))
	ok(t, required < bound)

	var table lz4.HashTable
	_, err := compressRaw(raw, make([]byte, required-1), &table)
	isErr(t, err, ErrScratchTooSmall)
	ok(t, bytes.Equal(raw, expected))
}

// zig: terminal/compress/Page.zig: compressed Page rejects a representation without savings
func TestCompressedRejectsNoSavings(t *testing.T) {
	p := New(Capacity{Cols: 4, Rows: 4})
	r := rand.New(rand.NewPCG(0x4C5A_3402, 0))
	for i := range p.rows {
		p.rows[i] = Row(r.Uint64())
	}
	for i := range p.cells {
		p.cells[i] = Cell(r.Uint64())
	}
	encoded, compressed := p.Compress()
	ok(t, !compressed)
	eq(t, len(encoded), 0)
}

// zig: terminal/compress/Page.zig: compressed Page can retry after malformed encoded data
func TestCompressedRetryAfterMalformed(t *testing.T) {
	p := New(NewCapacity(8, 8))
	expected := p.raw()
	encoded, compressed := p.Compress()
	ok(t, compressed)
	p.Discard()

	_, err := p.RestoreClone([]byte{0xF0})
	isErr(t, err, lz4.ErrTruncatedInput)
	isErr(t, p.Restore([]byte{0xF0}), lz4.ErrTruncatedInput)
	ok(t, p.discarded())

	noErr(t, p.Restore(encoded))
	ok(t, bytes.Equal(p.raw(), expected))
}
