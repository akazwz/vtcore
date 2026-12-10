package terminal

import (
	"math/rand/v2"
	"testing"

	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/charset"
	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/sgr"
)

// narrowAlphabet is ASCII, with characters that other paths print between the
// runs: wide ones, ones that join a cluster, and ones without a width.
var narrowAlphabet = []uint32{0x4E00, 0x1F600, 0x301, 0x200D, 0xFE0F, 'é', 0x3042, 0x1F1E6}

// testNarrow compares PrintASCII with printing each character and with the
// batches of PrintSlice, which it was before printNarrow, after random changes
// of the terminal.
func testNarrow(t *testing.T, r *rand.Rand, ops, cols, rows int) {
	t.Helper()
	// one prints each character, slice with PrintSlice, ascii with PrintASCII.
	one, slice, ascii := newTerm(t, cols, rows), newTerm(t, cols, rows), newTerm(t, cols, rows)
	all := func(f func(*Terminal)) {
		f(one)
		f(slice)
		f(ascii)
	}
	between := func(a, b int) int { return a + r.IntN(b-a+1) }
	flag := func() bool { return r.IntN(2) == 0 }

	for range ops {
		switch op := r.IntN(31); op {
		default:
			b := make([]byte, between(1, 3*cols))
			cps := make([]uint32, len(b))
			for i := range b {
				b[i] = byte(between(0x20, 0x7F))
				cps[i] = uint32(b[i])
			}
			one.put(cps...)
			for len(b) > 0 {
				n := between(1, len(b))
				noErr(t, slice.PrintSlice(cps[:n]))
				noErr(t, ascii.PrintASCII(b[:n]))
				b, cps = b[n:], cps[n:]
			}
		case 8, 9:
			cps := make([]uint32, between(1, 4))
			for i := range cps {
				cps[i] = narrowAlphabet[r.IntN(len(narrowAlphabet))]
			}
			all(func(tm *Terminal) { tm.put(cps...) })
		case 10:
			all(func(tm *Terminal) {
				tm.CarriageReturn()
				tm.Linefeed()
			})
		case 11:
			row, col := between(1, rows), between(1, cols)
			all(func(tm *Terminal) { tm.SetCursorPos(row, col) })
		case 12:
			a := []sgr.Attribute{
				{Kind: sgr.Unset},
				{Kind: sgr.Bold},
				{Kind: sgr.DirectColorFg, RGB: color.RGB{R: uint8(r.Uint32()), G: 1, B: 2}},
				{Kind: sgr.Fg8, Index: uint8(color.Red)},
				{Kind: sgr.Bg8, Index: uint8(color.Blue)},
				{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 3, G: uint8(r.Uint32()), B: 4}},
			}[r.IntN(6)]
			all(func(tm *Terminal) { noErr(t, tm.SetAttribute(a)) })
		case 13, 14, 15:
			v := flag()
			m := []mode.Mode{mode.Insert, mode.Wraparound, mode.GraphemeCluster}[op-13]
			all(func(tm *Terminal) { tm.Modes.Set(m, v) })
		case 16:
			if cols < 2 {
				continue
			}
			left := between(1, cols/2)
			right := between(left, cols)
			all(func(tm *Terminal) {
				tm.Modes.Set(mode.EnableLeftAndRightMargin, true)
				tm.SetLeftAndRightMargin(left, right)
			})
		case 17:
			all(func(tm *Terminal) { tm.SetLeftAndRightMargin(0, 0) })
		case 18:
			uri := []string{"http://example.com", "http://example.org/a/much/longer/path?with=a&query"}[r.IntN(2)]
			all(func(tm *Terminal) { noErr(t, tm.Screen().StartHyperlink(uri, "", false)) })
		case 19:
			all(func(tm *Terminal) { tm.Screen().EndHyperlink() })
		case 20:
			set := charset.Charset(r.IntN(int(charset.DECSpecial) + 1))
			all(func(tm *Terminal) { tm.ConfigureCharset(charset.G0, set) })
		case 21:
			// Outside of the margins.
			left, right := one.Region.Left+1, one.Region.Right+1
			row, col := between(1, rows), between(1, cols)
			if right < cols && (left == 1 || flag()) {
				col = between(right+1, cols)
			} else if left > 1 {
				col = between(1, left-1)
			}
			all(func(tm *Terminal) { tm.SetCursorPos(row, col) })
		case 22:
			// Cells with a background color, and blank cells with a style.
			e := []ansi.EraseLine{ansi.EraseLineRight, ansi.EraseLineLeft, ansi.EraseLineComplete}[r.IntN(3)]
			all(func(tm *Terminal) { tm.EraseLine(e, false) })
		case 23:
			m := []ansi.ProtectedMode{ansi.ProtectedOff, ansi.ProtectedISO, ansi.ProtectedDEC}[r.IntN(3)]
			all(func(tm *Terminal) { tm.SetProtectedMode(m) })
		case 24:
			top := between(1, rows)
			bottom := between(top, rows)
			if flag() {
				top, bottom = 0, 0
			}
			all(func(tm *Terminal) { tm.SetTopAndBottomMargin(top, bottom) })
		case 25:
			n := between(1, cols)
			if flag() {
				all(func(tm *Terminal) { tm.InsertBlanks(n) })
			} else {
				all(func(tm *Terminal) { tm.DeleteChars(n) })
			}
		case 26:
			single := flag()
			all(func(tm *Terminal) {
				if single {
					tm.ConfigureCharset(charset.G2, charset.DECSpecial)
					tm.InvokeCharset(charset.GL, charset.G2, true)
				} else {
					tm.InvokeCharset(charset.GL, charset.G0, false)
				}
			})
		case 27:
			all(func(tm *Terminal) { tm.ReverseIndex() })
		case 28:
			d := []ansi.StatusDisplay{ansi.StatusDisplayMain, ansi.StatusDisplayMain, ansi.StatusDisplayStatusLine}[r.IntN(3)]
			all(func(tm *Terminal) { tm.StatusDisplay = d })
		case 29:
			// The scrollback with pages of their own.
			all(func(tm *Terminal) { tm.EraseDisplay(ansi.EraseDisplayComplete, false) })
		case 30:
			sc := page.SemanticContent(r.IntN(3))
			all(func(tm *Terminal) { tm.cursor().SemanticContent = sc })
		}

		for _, other := range []*Terminal{one, slice} {
			expectEq(t, ascii.cursor().X, other.cursor().X)
			expectEq(t, ascii.cursor().Y, other.cursor().Y)
			expectEq(t, ascii.cursor().PendingWrap, other.cursor().PendingWrap)
			expectEq(t, ascii.PreviousChar, other.PreviousChar)
			sameRows(t, other, ascii)
			expectEq(t, dump(ascii, point.Screen, false), dump(other, point.Screen, false))
		}
		// The flags of the rows and the references of the styles are the ones
		// of the batches.
		sameLinks(t, slice, ascii)
		sameStyleRefs(t, slice, ascii)
		for y := range rows {
			expectEq(t, *activeRow(ascii, y), *activeRow(slice, y))
		}
	}
	for _, tm := range []*Terminal{one, slice, ascii} {
		noErr(t, tm.cursor().Page().VerifyIntegrity())
	}
}

func TestPrintASCIIMatchesPrintAndPrintSlice(t *testing.T) {
	r := rand.New(rand.NewPCG(0xA5C11, 7))
	for _, size := range [][2]int{{80, 24}, {10, 4}, {5, 2}, {2, 2}, {1, 3}} {
		for range 4 {
			testNarrow(t, r, 300, size[0], size[1])
		}
	}
}

// sameStyleRefs compares the reference counts of all styles in all pages.
func sameStyleRefs(t *testing.T, a, b *Terminal) {
	t.Helper()
	n2 := b.Screen().Pages.First()
	for n1 := a.Screen().Pages.First(); n1 != nil; n1 = n1.Next() {
		s1, s2 := &n1.Page().Styles, &n2.Page().Styles
		expectEq(t, s2.Count(), s1.Count())
		for id := 1; id < s1.Cap(); id++ {
			expectEq(t, s2.RefCount(page.StyleID(id)), s1.RefCount(page.StyleID(id)))
		}
		n2 = n2.Next()
	}
}
