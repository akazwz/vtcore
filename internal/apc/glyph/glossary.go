// Ported from Ghostty src/terminal/apc/glyph/Glossary.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package glyph

import (
	"errors"
	"slices"
)

// MaxEntries is the limit of entries in the specification.
const MaxEntries = 1024

// maxGlyfAllocation is the limit of each slice of an outline.
const maxGlyfAllocation = 64 * 1024

// Errors of [Glossary] and [NewEntry].
var (
	ErrOutOfNamespace    = errors.New("glyph: codepoint is not in a private use area")
	ErrInvalidOptions    = errors.New("glyph: invalid options")
	ErrUnsupportedFormat = errors.New("glyph: unsupported format")
)

// Glossary has the glyphs of a terminal by their codepoints. The zero value is
// empty. If there are too many, the oldest is removed.
type Glossary struct {
	entries map[uint32]Entry
	order   []uint32 // the newest is last
}

// Register adds a glyph, which is the newest then.
func (g *Glossary) Register(cp uint32, e Entry) error {
	if !isPrivateUse(cp) {
		return ErrOutOfNamespace
	}
	g.remove(cp)
	if g.entries == nil {
		g.entries = map[uint32]Entry{}
	}
	g.entries[cp] = e
	g.order = append(g.order, cp)
	if len(g.order) > MaxEntries {
		g.remove(g.order[0])
	}
	return nil
}

// Delete removes a glyph. It is not an error if it is not there.
func (g *Glossary) Delete(cp uint32) error {
	if !isPrivateUse(cp) {
		return ErrOutOfNamespace
	}
	g.remove(cp)
	return nil
}

func (g *Glossary) remove(cp uint32) {
	if _, ok := g.entries[cp]; ok {
		delete(g.entries, cp)
		i := slices.Index(g.order, cp)
		g.order = slices.Delete(g.order, i, i+1)
	}
}

// Clear removes all glyphs.
func (g *Glossary) Clear() { *g = Glossary{} }

// Get returns a glyph.
func (g *Glossary) Get(cp uint32) (e Entry, ok bool) {
	e, ok = g.entries[cp]
	return e, ok
}

// Codepoints returns the codepoints from the oldest. It must not be changed.
func (g *Glossary) Codepoints() []uint32 { return g.order }

// Entry is a registered glyph.
type Entry struct {
	Outline Outline

	// The size of the glyph in units.
	UnitsPerEm, AdvanceWidth, LineHeight uint32

	// Width is the number of cells.
	Width uint8

	Constraint Constraint
}

// Constraint is how a renderer places a glyph.
type Constraint struct {
	Size                           ConstraintSize
	AlignHorizontal, AlignVertical Align // never AlignBaseline
	Pad                            Pad
}

// ConstraintSize is how a renderer scales a glyph.
type ConstraintSize uint8

const (
	// ConstraintNone scales the em to the height of the cell.
	ConstraintNone ConstraintSize = iota
	// ConstraintCover scales to the bounds, and keeps the aspect ratio.
	ConstraintCover
	// ConstraintStretch scales to the bounds.
	ConstraintStretch
)

// NewEntry returns the entry for a request.
func NewEntry(r Register) (Entry, error) {
	format, ok1 := r.Format()
	upm, ok2 := r.UnitsPerEm()
	aw, ok3 := r.AdvanceWidth()
	lh, ok4 := r.LineHeight()
	width, ok5 := r.Width()
	size, ok6 := r.Size()
	h, v, ok7 := r.Align()
	pad, ok8 := r.Pad()
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 || !ok8 ||
		upm == 0 || aw == 0 || lh == 0 {
		return Entry{}, ErrInvalidOptions
	}
	if format != FormatGlyf {
		return Entry{}, ErrUnsupportedFormat
	}

	c := Constraint{AlignHorizontal: h, AlignVertical: v, Pad: pad}
	switch size {
	case SizeContain, SizeCover:
		// This is the closest to both.
		c.Size = ConstraintCover
	case SizeStretch:
		c.Size = ConstraintStretch
	}
	if v == AlignBaseline {
		// Renderers have the baseline at the bottom.
		c.AlignVertical = AlignStart
	}

	o, err := r.Outline(maxGlyfAllocation)
	if err != nil {
		return Entry{}, err
	}
	return Entry{o, upm, aw, lh, width, c}, nil
}

func isPrivateUse(cp uint32) bool {
	return cp >= 0xE000 && cp <= 0xF8FF ||
		cp >= 0xF0000 && cp <= 0xFFFFD ||
		cp >= 0x100000 && cp <= 0x10FFFD
}
