// Ported from Ghostty src/terminal/charsets.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package charset

import "testing"

// zig: terminal/charsets.zig: (anonymous 1)
func TestTable(t *testing.T) {
	for _, c := range []Charset{ASCII, British, DECSpecial} {
		if n := len(c.Table()); n != 256 {
			t.Fatal(c, n)
		}
	}
}
