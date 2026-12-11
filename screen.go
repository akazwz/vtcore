package vtcore

import (
	"iter"
	"strings"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/sgr"
)

// Area is a part of the rows of the active screen.
type Area uint8

const (
	// Active are the rows that programs write to.
	Active Area = iota
	// Viewport are the rows that are visible. They are the same, unless the
	// viewport was scrolled.
	Viewport
	// All are all rows, with the scrollback.
	All
	// Scrollback are the rows above the active ones.
	Scrollback
)

var areas = [...]point.Tag{
	Active:     point.Active,
	Viewport:   point.Viewport,
	All:        point.Screen,
	Scrollback: point.History,
}

// Scrollbar is the state of a viewport scrollbar, in rows.
type Scrollbar = pagelist.Scrollbar

// Scrollbar returns the current scrollbar state of the active screen.
func (t *Terminal) Scrollbar() Scrollbar { return t.terminal.Screen().Pages.Scrollbar() }

// ScrollRow scrolls the viewport to row offset n from the top of scrollback.
func (t *Terminal) ScrollRow(n int) { t.terminal.ScrollRow(n) }

// ScrollPrompt scrolls the viewport by delta semantic prompts (up is negative).
func (t *Terminal) ScrollPrompt(delta int) { t.terminal.ScrollPrompt(delta) }

// Rows yields the rows of an area with their numbers, from 0. The terminal must
// not change meanwhile.
func (t *Terminal) Rows(a Area) iter.Seq2[int, Row] {
	return func(yield func(int, Row) bool) {
		l := t.terminal.Screen().Pages
		it := l.RowIterator(pagelist.RightDown, areas[a].At(0, 0), nil)
		for y := 0; ; y++ {
			p, ok := it.Next()
			if !ok || !yield(y, Row{p}) {
				return
			}
		}
	}
}

// Text returns the text of an area. Rows end with a newline, unless they are
// wrapped. Blank cells at their ends, and blank rows at the end, are left out.
func (t *Terminal) Text(a Area) string {
	// Each row is read from its page into line, and goes into s when it has
	// text: the newlines before it are only known then.
	var s strings.Builder
	var line []byte
	newlines := 0
	for _, r := range t.Rows(a) {
		pg := r.pin.Node.PagePreservingState()
		row := pg.Row(r.pin.Y)
		var end int
		line, end = appendRowText(line[:0], pg, row)
		if row.Wrap() {
			end = len(line)
		}
		if end > 0 {
			for range newlines {
				s.WriteByte('\n')
			}
			newlines = 0
			s.Write(line[:end])
		}
		if !row.Wrap() {
			newlines++
		}
	}
	return s.String()
}

// Row is a row. It is only valid until the terminal changes.
type Row struct{ pin pagelist.Pin }

// Wrapped reports whether the next row continues this one.
func (r Row) Wrapped() bool { return r.pin.ReadRow().Wrap() }

// Cells yields the cells with their columns, from 0. Cells after a wide
// character and before a wrapped one are included, with a width of 0.
func (r Row) Cells() iter.Seq2[int, Cell] {
	return func(yield func(int, Cell) bool) {
		n := r.pin.Node
		pg, generation := n.PagePreservingState(), n.ReadGeneration()
		for x := range n.Cols() {
			// A compressed page is a copy, which the caller can make the list
			// reuse by reading other pages meanwhile.
			if n.ReadGeneration() != generation {
				pg, generation = n.PagePreservingState(), n.ReadGeneration()
			}
			row := pg.Row(r.pin.Y)
			if !yield(x, newCell(pg, row, x, pg.Cells(row)[x])) {
				return
			}
		}
	}
}

// Text returns the text of the row. Blank cells at its end are left out, unless
// it is wrapped.
func (r Row) Text() string {
	pg := r.pin.Node.PagePreservingState()
	row := pg.Row(r.pin.Y)
	b, end := appendRowText(nil, pg, row)
	if row.Wrap() {
		end = len(b)
	}
	return string(b[:end])
}

// appendRowText appends the text of a row to b, as the cells give it: a cell
// without text is a space, and the cells that a wide character uses are left
// out. end is the length of b after its last cell with text. It reads the page
// directly, without making a [Cell] of each.
func appendRowText(b []byte, pg *page.Page, row *page.Row) (_ []byte, end int) {
	end = len(b)
	cells := pg.Cells(row)
	// Empty cells at the end are spaces, which are cut off unless the row is
	// wrapped. Rows mostly end with many.
	n := page.LastNonZero(cells)
	for x, c := range cells[:n] {
		if ch, ok := c.ASCII(); ok {
			if ch == 0 {
				b = append(b, ' ')
			} else {
				b = append(b, ch)
				end = len(b)
			}
			continue
		}
		if w := c.Wide(); w == page.SpacerTail || w == page.SpacerHead {
			continue
		}
		cp := c.Codepoint()
		if cp == 0 {
			b = append(b, ' ')
			continue
		}
		b = utf8.AppendRune(b, rune(cp))
		if c.HasGrapheme() {
			for _, cp := range pg.LookupGrapheme(row, x) {
				b = utf8.AppendRune(b, rune(cp))
			}
		}
		end = len(b)
	}
	if row.Wrap() {
		for range len(cells) - n {
			b = append(b, ' ')
		}
	}
	return b, end
}

// Cell is a cell.
type Cell struct {
	// Text is a character with what is combined with it. It is empty if there
	// is none.
	Text string

	// Width is the number of columns. It is 0 for cells that a wide character
	// uses, and 1 for empty ones.
	Width int

	Style Style

	// Link is the URI of a link, and LinkID its ID, if it has one. Cells of one
	// link can be in many rows.
	Link, LinkID string
}

// Style is how a cell looks. The zero value is the default.
type Style struct {
	Fg, Bg         Color
	Underline      Underline
	UnderlineColor Color

	Bold, Faint, Italic, Blink, Inverse, Invisible, Strikethrough, Overline bool
}

// Underline is a kind of underline.
type Underline uint8

// Kinds of underline.
const (
	UnderlineNone Underline = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

// ColorKind is the kind of a [Color].
type ColorKind uint8

const (
	// ColorDefault is the foreground or background of the terminal.
	ColorDefault ColorKind = iota
	// ColorPalette is a color of the palette.
	ColorPalette
	// ColorRGB is a color of its own.
	ColorRGB
)

// Color is a color of a cell.
type Color struct {
	Kind  ColorKind
	Index uint8 // for ColorPalette
	RGB   RGB   // for ColorRGB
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

var underlines = [8]Underline{
	sgr.UnderlineNone:   UnderlineNone,
	sgr.UnderlineSingle: UnderlineSingle,
	sgr.UnderlineDouble: UnderlineDouble,
	sgr.UnderlineCurly:  UnderlineCurly,
	sgr.UnderlineDotted: UnderlineDotted,
	sgr.UnderlineDashed: UnderlineDashed,
}

func styleOf(s page.Style) (out Style) {
	out.set(&s)
	return out
}

// set makes st the style s. It has no branches: the colors of a frame change
// kind from cell to cell, which a branch a color does not predict. Each color
// is made as a word of its five bytes and stored a field at a time from it,
// which the compiler makes one store of the bytes that are side by side; the
// eight flags are a word of a table, likewise.
//
// It writes the fields where they are: a Style is returned in memory, not
// registers, and stored a byte at a time, and a copy of it right after loads it
// in wider parts, which wait for those stores to reach the cache (on a Xeon
// three such loads were three quarters of the time of reading a cell with a
// style, which a renderer does for each).
func (st *Style) set(s *page.Style) {
	f := s.Flags
	fg, bg, uc := colorWord(s.Fg), colorWord(s.Bg), colorWord(s.Underline)
	st.Fg = Color{Kind: ColorKind(fg), Index: uint8(fg >> 8), RGB: RGB{uint8(fg >> 16), uint8(fg >> 24), uint8(fg >> 32)}}
	st.Bg = Color{Kind: ColorKind(bg), Index: uint8(bg >> 8), RGB: RGB{uint8(bg >> 16), uint8(bg >> 24), uint8(bg >> 32)}}
	st.Underline = underlines[f>>8&7]
	st.UnderlineColor = Color{Kind: ColorKind(uc), Index: uint8(uc >> 8), RGB: RGB{uint8(uc >> 16), uint8(uc >> 24), uint8(uc >> 32)}}
	b := flagBools[byte(f)]
	st.Bold = b&1 != 0
	st.Faint = b&(1<<8) != 0
	st.Italic = b&(1<<16) != 0
	st.Blink = b&(1<<24) != 0
	st.Inverse = b&(1<<32) != 0
	st.Invisible = b&(1<<40) != 0
	st.Strikethrough = b&(1<<48) != 0
	st.Overline = b&(1<<56) != 0
}

// colorWord returns the bytes of the Color of c, from the low ones: its kind,
// palette index, red, green and blue. A kind it does not know is no color.
func colorWord(c page.Color) uint64 {
	k := uint64(c & 0xFF)
	v := uint64(c >> 8)
	var idx, rgb uint64
	if k == uint64(page.ColorPalette) {
		idx = v & 0xFF
	}
	if k == uint64(page.ColorRGB) {
		rgb = v
	}
	if k > uint64(page.ColorRGB) {
		k = 0
	}
	return k | idx<<8 | rgb<<16
}

// flagBools[f] has a byte 0 or 1 for each of the eight flags in f, in the
// order of the fields of Style.
var flagBools = func() (t [256]uint64) {
	order := [8]page.StyleFlags{page.Bold, page.Faint, page.Italic, page.Blink, page.Inverse, page.Invisible, page.Strikethrough, page.Overline}
	for f := range t {
		for i, flag := range order {
			if page.StyleFlags(f)&flag != 0 {
				t[f] |= 1 << (8 * i)
			}
		}
	}
	return t
}()

// asciiText has the ASCII characters in order. asciiText[c:c+1] is the string
// of c without an allocation, which string(rune(c)) makes when the string
// outlives the call.
var asciiText = func() string {
	var b [utf8.RuneSelf]byte
	for i := range b {
		b[i] = byte(i)
	}
	return string(b[:])
}()

// bmpText has the UTF-8 of each codepoint below 0x10000 that is not a
// surrogate, three bytes apart, so that the text of a cell with one such
// character is a slice of it, not an allocation (RenderRow.Cell is called for
// every cell of a frame). It is made when first needed: 192 KiB, read only.
var bmpText = sync.OnceValue(func() string {
	b := make([]byte, 3*0x10000)
	for cp := utf8.RuneSelf; cp < 0x10000; cp++ {
		if cp < 0xD800 || cp > 0xDFFF {
			utf8.EncodeRune(b[3*cp:], rune(cp))
		}
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
})

// cellText returns the text of a cell: its codepoint and those of its
// grapheme, as one string.
func cellText(cp uint32, grapheme []uint32) string {
	if len(grapheme) == 0 {
		if cp < utf8.RuneSelf {
			return asciiText[cp : cp+1]
		}
		if cp < 0x10000 && (cp < 0xD800 || cp > 0xDFFF) {
			// Three bytes a codepoint, of which the first one to three are
			// its UTF-8.
			i := 3 * int(cp)
			return bmpText()[i : i+utf8.RuneLen(rune(cp))]
		}
	}
	var buf [32]byte
	b := utf8.AppendRune(buf[:0], rune(cp))
	for _, g := range grapheme {
		b = utf8.AppendRune(b, rune(g))
	}
	return string(b)
}

func newCell(pg *page.Page, row *page.Row, x int, c page.Cell) (out Cell) {
	switch c.Wide() {
	case page.Narrow:
		out.Width = 1
	case page.WideChar:
		out.Width = 2
	}
	if cp := c.Codepoint(); cp != 0 {
		var grapheme []uint32
		if c.HasGrapheme() {
			grapheme = pg.LookupGrapheme(row, x)
		}
		out.Text = cellText(cp, grapheme)
	}

	if id := c.StyleID(); id != 0 {
		out.Style.set(pg.Styles.Get(id))
	}
	// A cell without text can have a background without a style.
	switch c.ContentTag() {
	case page.ContentBgPalette:
		out.Style.Bg = Color{Kind: ColorPalette, Index: c.BgPalette()}
	case page.ContentBgRGB:
		r, g, b := c.BgRGB()
		out.Style.Bg = Color{Kind: ColorRGB, RGB: RGB{r, g, b}}
	}

	if c.Hyperlink() {
		if id, ok := pg.LookupHyperlink(row, x); ok {
			l := pg.Hyperlink(id)
			out.Link, out.LinkID = l.URI, l.ID
		}
	}
	return out
}
