// Ported from Ghostty src/terminal/selection_codepoints.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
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
