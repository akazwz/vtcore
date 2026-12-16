// Ported from Ghostty src/terminal/focus.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package report

// Focus is a change of the focus, reported in mode 1004.
type Focus uint8

// Changes.
const (
	FocusGained Focus = iota
	FocusLost
)

// Append appends the report.
func (f Focus) Append(b []byte) []byte {
	if f == FocusGained {
		return append(b, "\x1b[I"...)
	}
	return append(b, "\x1b[O"...)
}
