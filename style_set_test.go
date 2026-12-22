package vtcore

import (
	"math/rand/v2"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
)

// Style.set, which has no branches, gives what converting field by field
// does, for every flag and style of underline and colors of every kind, also
// a kind it does not know; and it writes every field over what was there.
func TestStyleSetIsTheStyleFieldByField(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 22))
	color := func() page.Color {
		return page.Color(rng.Uint32())&^0xFF | page.Color(rng.IntN(4))
	}
	for range 20000 {
		s := page.Style{Fg: color(), Bg: color(), Underline: color(), Flags: page.StyleFlags(rng.IntN(1 << 11))}
		f := s.Flags
		want := Style{
			Fg:             colorOf(s.Fg),
			Bg:             colorOf(s.Bg),
			Underline:      underlines[f.Underline()],
			UnderlineColor: colorOf(s.Underline),
			Bold:           f&page.Bold != 0,
			Faint:          f&page.Faint != 0,
			Italic:         f&page.Italic != 0,
			Blink:          f&page.Blink != 0,
			Inverse:        f&page.Inverse != 0,
			Invisible:      f&page.Invisible != 0,
			Strikethrough:  f&page.Strikethrough != 0,
			Overline:       f&page.Overline != 0,
		}
		full := Color{Kind: ColorRGB, Index: 7, RGB: RGB{9, 9, 9}}
		got := Style{Fg: full, Bg: full, Underline: UnderlineDashed, UnderlineColor: full,
			Bold: true, Faint: true, Italic: true, Blink: true, Inverse: true, Invisible: true, Strikethrough: true, Overline: true}
		got.set(&s)
		if got != want {
			t.Fatalf("set(%+v) = %+v, want %+v", s, got, want)
		}
	}
}

func colorOf(c page.Color) Color {
	switch c.Kind() {
	case page.ColorPalette:
		return Color{Kind: ColorPalette, Index: c.Palette()}
	case page.ColorRGB:
		return Color{Kind: ColorRGB, RGB: RGB(c.RGB())}
	}
	return Color{}
}
