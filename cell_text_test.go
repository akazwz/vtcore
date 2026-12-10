package vtcore

import (
	"testing"
	"unicode/utf8"
)

// TestCellTextIsTheCodepoints checks the text of a cell for every codepoint,
// alone and with a grapheme, against the plain conversion.
func TestCellTextIsTheCodepoints(t *testing.T) {
	for cp := uint32(1); cp <= utf8.MaxRune; cp++ {
		if cp >= 0xD800 && cp <= 0xDFFF {
			continue
		}
		if got, want := cellText(cp, nil), string(rune(cp)); got != want {
			t.Fatalf("cellText(%#x) = %q, want %q", cp, got, want)
		}
		if cp%97 == 0 {
			g := []uint32{0x301, cp}
			if got, want := cellText(cp, g), string([]rune{rune(cp), 0x301, rune(cp)}); got != want {
				t.Fatalf("cellText(%#x, %x) = %q, want %q", cp, g, got, want)
			}
		}
	}
}
