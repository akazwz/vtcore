// Ported from Ghostty src/terminal/selection_codepoints.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

// DefaultWordBoundaries are the codepoints that end words.
var DefaultWordBoundaries = []uint32{
	0, ' ', '\t', '\'', '"', '│', '`', '|', ':', ';', ',',
	'(', ')', '[', ']', '{', '}', '<', '>', '$',
}

// DefaultLineWhitespace are the codepoints that are removed from both ends of a
// selected line.
var DefaultLineWhitespace = []uint32{0, ' ', '\t'}
