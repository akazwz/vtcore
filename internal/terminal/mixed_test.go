package terminal

import (
	"math/rand/v2"
	"testing"

	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/unicode"
)

// Characters without a width are added within a batch, and wide characters
// replace wide ones there. That must leave what printing each character does,
// also the character that REP repeats, which is not one without a width.
func TestMixedMatchesPrint(t *testing.T) {
	alphabet := []uint32{'a', ' ', 'é', 0x4E00, 0x3042, 0x1F600, 0x2764, 0x301, 0x200D, 0xFE0F, 0xFE0E, 0x1F1E6,
		'1', 0x1F3FB, 0x1F44D, 0x1100, 0x1161, 0x11A8, 0xAC00, 0x915, 0x94D, 0x937, 0x903, 0x600, page.KittyPlaceholder}
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 3))
		cols, rows := 1+r.IntN(12), 1+r.IntN(4)
		one, batch := newTerm(t, cols, rows), newTerm(t, cols, rows)
		if seed%2 == 1 {
			one.Modes.Set(mode.GraphemeCluster, true)
			batch.Modes.Set(mode.GraphemeCluster, true)
		}
		for range 20 {
			cps := make([]uint32, 1+r.IntN(20))
			for i := range cps {
				cps[i] = alphabet[r.IntN(len(alphabet))]
			}
			one.put(cps...)
			noErr(t, batch.PrintSlice(cps))
			expectEq(t, batch.PreviousChar, one.PreviousChar)
			sameCursor(t, one, batch)
			sameRows(t, one, batch)
			expectEq(t, dump(batch, point.Screen, false), dump(one, point.Screen, false))
			noErr(t, batch.cursor().Page().VerifyIntegrity())
			if r.IntN(3) == 0 {
				row, col := 1+r.IntN(rows), 1+r.IntN(cols)
				one.SetCursorPos(row, col)
				batch.SetCursorPos(row, col)
			}
		}
	}
}

// A character that is ignored must not wrap: the next one can still belong to
// the cluster at the end of the row.
func TestIgnoredCharacterDoesNotWrap(t *testing.T) {
	for _, cps := range [][]uint32{
		{0x1F1E6, 0x11A8, 0x903},
		{0x1F1E6, 0x11A8, 0x11A8, 0x301},
		{0x600, page.KittyPlaceholder, 0x301},
	} {
		for cols := 1; cols <= 3; cols++ {
			one, batch := newTerm(t, cols, 3), newTerm(t, cols, 3)
			one.Modes.Set(mode.GraphemeCluster, true)
			batch.Modes.Set(mode.GraphemeCluster, true)
			one.put(cps...)
			noErr(t, batch.PrintSlice(cps))
			sameCursor(t, one, batch)
			sameRows(t, one, batch)
			expectEq(t, batch.PreviousChar, one.PreviousChar)
			expectEq(t, dump(batch, point.Screen, false), dump(one, point.Screen, false))
		}
	}
}

// A cluster can be longer than what a batch adds, and than what a cell stores.
func TestLongClusterMatchesPrint(t *testing.T) {
	for _, n := range []int{1, clusterMax - 1, clusterMax, clusterMax + 1, 2*clusterMax + 1, page.GraphemeMaxLen, page.GraphemeMaxLen + 5} {
		cps := []uint32{'x', 0x4E00, 'e'}
		for range n {
			cps = append(cps, 0x301)
		}
		cps = append(cps, 0x1F468)
		for range n {
			cps = append(cps, 0x200D, 0x1F468)
		}
		cps = append(cps, 'y', 0x4E00)
		for start := range 3 {
			one, batch := newTerm(t, 8, 3), newTerm(t, 8, 3)
			one.Modes.Set(mode.GraphemeCluster, true)
			batch.Modes.Set(mode.GraphemeCluster, true)
			one.put(cps[start:]...)
			noErr(t, batch.PrintSlice(cps[start:]))
			sameCursor(t, one, batch)
			sameRows(t, one, batch)
			expectEq(t, batch.PreviousChar, one.PreviousChar)
			expectEq(t, dump(batch, point.Screen, false), dump(one, point.Screen, false))
		}
	}
}

// Text with many graphemes needs pages above the standard size. With the
// scrollback full, a new one takes the memory of the oldest.
func TestScrollingGraphemesReusesPages(t *testing.T) {
	defer func(v bool) { page.SlowChecks = v }(page.SlowChecks)
	page.SlowChecks = false

	tm := newTerm(t, 80, 24)
	line := make([]uint32, 0, 80)
	for range 20 {
		line = append(line, 0x1F468, 0x200D, 0x1F469, ' ')
	}
	write := func() {
		for range 2000 {
			noErr(t, tm.PrintSlice(line))
			tm.CarriageReturn()
			tm.Linefeed()
		}
	}
	write()
	if n := testing.AllocsPerRun(3, write); n > 20 {
		t.Errorf("%v allocations for 2000 rows", n)
	}
}

// plainWide must only be true for what run would find with a lookup.
func TestPlainWideIsWideAndStartsAClusterAfterAnother(t *testing.T) {
	for cp := uint32(0); cp < 0x110000; cp++ {
		if !plainWide(cp) {
			continue
		}
		if unicode.Width(cp) != 2 || !isBreak(0x4E00, cp) || !isBreak(cp, 0x4E00) || !isBreak(cp, cp) {
			t.Fatalf("U+%04X", cp)
		}
	}
}
