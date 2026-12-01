package graphics

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"slices"
	"testing"

	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/page"
)

// zig: terminal/kitty/graphics_unicode.zig: unicode diacritic sorted
func TestDiacriticsSorted(t *testing.T) { is(t, slices.IsSorted(diacritics[:]), true) }

func diacritic(cp uint32) int {
	i, ok := diacriticIndex(cp)
	if !ok {
		return -1
	}
	return int(i)
}

// zig: terminal/kitty/graphics_unicode.zig: unicode diacritic
func TestDiacritic(t *testing.T) {
	is(t, diacritic(0x483), 30)
	is(t, diacritic(0x1d242), 294)
}

// zig: terminal/kitty/graphics_unicode.zig: unicode diacritic lookup matches table
func TestDiacriticsAll(t *testing.T) {
	want := map[uint32]int{}
	for i, cp := range diacritics {
		want[cp] = i
	}
	for cp := range uint32(0x1E000) {
		w, ok := want[cp]
		if !ok {
			w = -1
		}
		is(t, diacritic(cp), w)
	}
}

// dog returns how the image of the tests in the source is drawn.
func dog(t *testing.T, cols, rows, row uint32) string {
	t.Helper()
	tm := newTerm(t, 100, 100)
	tm.add(Image{ID: 1, Width: 500, Height: 306})
	tm.place(1, 0, Placement{Columns: cols, Rows: rows})
	_, target, ok := tm.PlaceholderTarget(1, 0)
	is(t, ok, true)
	return rendered(t, VirtualRun{Pin: tm.CursorPin(), ImageID: 1, Row: row, Width: 4, Height: 1}, target, tm.images[1], 36, 80)
}

func rendered(t *testing.T, r VirtualRun, target Placement, img *Image, w, h uint32) string {
	t.Helper()
	p, err := r.Render(target, img, w, h)
	isErr(t, err, nil)
	is(t, p.TopLeft, r.Pin)
	return fmt.Sprint(p.OffsetX, p.OffsetY, p.Source, p.DestWidth, p.DestHeight)
}

// zig: terminal/kitty/graphics_unicode.zig: unicode render placement: dog 4x2
func TestRenderDog4x2(t *testing.T) {
	is(t, dog(t, 4, 2, 0), "0 36 {0 0 500 153} 144 44")
	is(t, dog(t, 4, 2, 1), "0 0 {0 153 500 153} 144 44")
}

// zig: terminal/kitty/graphics_unicode.zig: unicode render placement: dog 2x2 with blank cells
func TestRenderDog2x2(t *testing.T) {
	is(t, dog(t, 2, 2, 0), "0 58 {0 0 500 153} 72 22")
	is(t, dog(t, 2, 2, 1), "0 0 {0 153 500 153} 72 22")
}

// zig: terminal/kitty/graphics_unicode.zig: unicode render placement: dog 1x1
func TestRenderDog1x1(t *testing.T) { is(t, dog(t, 1, 1, 0), "0 29 {0 0 500 306} 36 22") }

// The rest is not from Ghostty.

// TestDiacriticsTable has the checksum of the table in the source.
func TestDiacriticsTable(t *testing.T) {
	var b []byte
	for _, cp := range diacritics {
		b = binary.LittleEndian.AppendUint32(b, cp)
	}
	is(t, crc32.ChecksumIEEE(b), 0xed7801b7)
}

// TestRenderRuns has runs whose results can be computed by hand.
func TestRenderRuns(t *testing.T) {
	for _, c := range []struct {
		w, h       uint32 // image
		cols, rows uint32 // placement
		r          VirtualRun
		want       string
	}{
		// The image has the size of the grid.
		{40, 20, 4, 2, VirtualRun{Width: 1, Height: 1}, "0 0 {0 0 10 10} 10 10"},
		{40, 20, 4, 2, VirtualRun{Col: 1, Row: 1, Width: 2, Height: 1}, "0 0 {10 10 20 10} 20 10"},
		{40, 20, 4, 2, VirtualRun{Width: 4, Height: 2}, "0 0 {0 0 40 20} 40 20"},
		// Nothing of it is there.
		{40, 20, 4, 2, VirtualRun{Col: 4, Width: 1, Height: 1}, "0 0 {0 0 0 0} 0 0"},
		{40, 20, 4, 2, VirtualRun{Row: 2, Width: 1, Height: 1}, "0 0 {0 0 0 0} 0 0"},
		{40, 20, 4, 2, VirtualRun{Col: 9, Row: 9, Width: 1, Height: 1}, "0 0 {0 0 0 0} 0 0"},
		// It ends after the image.
		{40, 20, 4, 2, VirtualRun{Col: 3, Width: 3, Height: 1}, "0 0 {30 0 10 10} 10 10"},
		// The size of the grid is from the image.
		{41, 11, 0, 0, VirtualRun{Width: 5, Height: 2}, "0 3 {0 0 41 11} 50 13"},
		{40, 20, 0, 0, VirtualRun{Col: 3, Row: 1, Width: 1, Height: 1}, "0 0 {30 10 10 10} 10 10"},
		// Blank columns: 20 by 20 in 60 by 20.
		{20, 20, 6, 2, VirtualRun{Width: 6, Height: 2}, "20 0 {0 0 20 20} 20 20"},
		{20, 20, 6, 2, VirtualRun{Width: 2, Height: 1}, "0 0 {0 0 0 0} 0 0"},
		{20, 20, 6, 2, VirtualRun{Width: 3, Height: 1}, "20 0 {0 0 10 10} 10 10"},
		{20, 20, 6, 2, VirtualRun{Col: 2, Width: 1, Height: 1}, "0 0 {0 0 10 10} 10 10"},
		{20, 20, 6, 2, VirtualRun{Col: 3, Width: 3, Height: 1}, "0 0 {10 0 10 10} 10 10"},
		// Because of rounding, the size is not exactly 0.
		{20, 20, 6, 2, VirtualRun{Col: 4, Width: 1, Height: 1}, "0 0 {20 0 0 10} 0 10"},
		{20, 20, 6, 2, VirtualRun{Col: 5, Width: 1, Height: 1}, "0 0 {0 0 0 0} 0 0"},
		{20, 20, 6, 2, VirtualRun{Col: 1, Width: 3, Height: 1}, "10 0 {0 0 20 10} 20 10"},
		{20, 20, 6, 2, VirtualRun{Col: 1, Width: 2, Height: 1}, "10 0 {0 0 10 10} 10 10"},
		{1, 1, 2, 2, VirtualRun{Width: 2, Height: 2}, "0 0 {0 0 1 1} 20 20"},
		{1, 2, 4, 2, VirtualRun{Width: 4, Height: 2}, "15 0 {0 0 1 2} 10 20"},
		{2, 1, 2, 4, VirtualRun{Width: 2, Height: 4}, "0 15 {0 0 2 1} 20 10"},
		// Blank rows, scaled by 2.
		{10, 5, 2, 3, VirtualRun{Width: 2, Height: 3}, "0 10 {0 0 10 5} 20 10"},
		{10, 5, 2, 3, VirtualRun{Row: 1, Width: 1, Height: 1}, "0 0 {0 0 5 5} 10 10"},
		{10, 5, 2, 3, VirtualRun{Col: 1, Row: 1, Width: 1, Height: 2}, "0 0 {5 0 5 5} 10 10"},
		{10, 5, 2, 3, VirtualRun{Row: 2, Width: 2, Height: 1}, "0 0 {0 5 10 0} 20 0"},
		// No pixels.
		{0, 0, 2, 3, VirtualRun{Width: 2, Height: 3}, "0 0 {0 0 0 0} 0 0"},
		{0, 0, 0, 0, VirtualRun{Width: 2, Height: 3}, "0 0 {0 0 0 0} 0 0"},
	} {
		got := rendered(t, c.r, Placement{Columns: c.cols, Rows: c.rows}, &Image{Width: c.w, Height: c.h}, 10, 10)
		if got != c.want {
			t.Errorf("%v: got %s", c, got)
		}
	}
}

func TestRenderBounds(t *testing.T) {
	for _, p := range []Placement{{Columns: 65536, Rows: 1}, {Columns: 1, Rows: 65536}} {
		_, err := VirtualRun{Width: 1, Height: 1}.Render(p, &Image{Width: 1, Height: 1}, 1, 1)
		if !errors.Is(err, ErrPlacementGridOutOfBounds) {
			t.Error(p, err)
		}
	}
	_, err := VirtualRun{Width: 1, Height: 1}.Render(Placement{Columns: 65535, Rows: 65535}, &Image{Width: 1, Height: 1}, 1<<31, 1<<31)
	isErr(t, err, nil)
}

func run(fg, ul page.Color, cps ...uint32) IncompleteRun {
	return NewIncompleteRun(page.Style{Fg: fg, Underline: ul}, cps)
}

func TestIncompleteRun(t *testing.T) {
	d := diacritics[:]
	pal := page.PaletteColor
	rgbColor := page.RGBColor(color.RGB{R: 1, G: 2, B: 3})

	r := run(rgbColor, pal(7), d[4], d[5], d[6], d[7])
	is(t, r.ImageID(), 0x06010203)
	is(t, r.PlacementID(), 7)
	is(t, r.Row(), 4)
	is(t, r.Col(), 5)
	is(t, r.Width, 1)
	r = run(pal(9), page.Color(0))
	is(t, r.ImageID(), 9)
	is(t, r.PlacementID(), 0)
	is(t, run(pal(9), rgbColor).PlacementID(), 0x010203)
	is(t, run(pal(9), pal(1)).PlacementID(), 1)
	// The third one has only 8 bits, and invalid ones are missing.
	is(t, run(pal(9), 0, d[0], d[0], d[255]).ImageID(), 0xFF000009)
	is(t, run(pal(9), 0, d[0], d[0], d[256]).ImageID(), 9)
	is(t, run(pal(9), 0, d[256], d[257]).Row(), 256)
	is(t, run(pal(9), 0, 'x', d[3]).row.ok, false)
	is(t, run(pal(9), 0, 'x', d[3]).Col(), 3)

	appends := func(a, b IncompleteRun, want bool) {
		t.Helper()
		w := a.Width
		is(t, a.Append(b), want)
		if want {
			w++
		}
		is(t, a.Width, w)
	}
	base := run(pal(9), pal(1), d[2], d[3], d[4])
	appends(base, run(pal(9), pal(1)), true)
	appends(base, run(pal(9), pal(1), d[2]), true)
	appends(base, run(pal(9), pal(1), d[2], d[4]), true)
	appends(base, run(pal(9), pal(1), d[2], d[4], d[4]), true)
	appends(run(pal(9), pal(1), d[2], d[3]), run(pal(9), pal(1), d[2], d[4], d[256]), true)
	appends(base, run(pal(8), pal(1)), false)
	appends(base, run(pal(9), pal(2)), false)
	appends(base, run(pal(9), 0), false)
	appends(base, run(pal(9), pal(1), d[1]), false)
	appends(base, run(pal(9), pal(1), d[2], d[3]), false)
	appends(base, run(pal(9), pal(1), d[2], d[4], d[5]), false)
	appends(run(pal(9), pal(1), d[2], d[3]), run(pal(9), pal(1), d[2], d[4], d[0]), false)

	// Without a start, the row is missing.
	s := run(pal(9), 0)
	appends(s, run(pal(9), 0, d[0]), false)
	appends(s.Start(), run(pal(9), 0, d[0], d[1]), true)
	appends(s.Start(), run(pal(9), 0, d[1]), false)
	is(t, run(pal(9), 0, d[5], d[6]).Start(), run(pal(9), 0, d[5], d[6]))

	// Columns continue.
	a := base
	for i := range uint32(3) {
		appends(a, run(pal(9), pal(1), d[2], d[4+i]), true)
		a.Append(run(pal(9), pal(1)))
	}
}
