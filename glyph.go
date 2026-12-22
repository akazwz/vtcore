package vtcore

import "github.com/akazwz/vtcore/internal/apc/glyph"

// Custom glyph protocol types.
type (
	GlyphEntry      = glyph.Entry
	GlyphOutline    = glyph.Outline
	GlyphPoint      = glyph.Point
	GlyphConstraint = glyph.Constraint
	GlyphAlign      = glyph.Align
	GlyphPad        = glyph.Pad
)

// Glyph returns the custom glyph registered for private-use rune r.
func (t *Terminal) Glyph(r rune) (GlyphEntry, bool) {
	if r < 0 {
		return GlyphEntry{}, false
	}
	return t.terminal.Glyphs.Get(uint32(r))
}

// GlyphCodepoints returns all registered custom glyph codepoints from oldest to newest.
func (t *Terminal) GlyphCodepoints() []rune {
	raw := t.terminal.Glyphs.Codepoints()
	out := make([]rune, len(raw))
	for i, cp := range raw {
		out[i] = rune(cp)
	}
	return out
}

// ClearGlyphs removes all registered custom glyphs.
func (t *Terminal) ClearGlyphs() {
	t.terminal.Glyphs.Clear()
}
