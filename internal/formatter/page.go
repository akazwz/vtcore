// Ported from Ghostty src/terminal/formatter.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package formatter writes the contents of pages as text, control sequences,
// or HTML.
package formatter

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
)

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("formatter: assertion failed")
	}
}

// Format is an output format.
type Format uint8

const (
	// Plain is text.
	Plain Format = iota

	// VT has control sequences for colors, styles, and links. Palette colors
	// are written as indexes, unless there is a palette in the options. Lines
	// end with CR LF.
	VT

	// HTML has inline styles. Palette colors are CSS variables
	// (var(--vt-palette-N)), unless there is a palette in the options. Lines
	// end with LF, so CSS must preserve it.
	HTML
)

// Styled reports whether the format has styles.
func (f Format) Styled() bool { return f != Plain }

// CodepointMap is a replacement of codepoints.
type CodepointMap struct {
	First, Last uint32 // inclusive

	// Text replaces the codepoint. If it is empty, Codepoint does.
	Text      string
	Codepoint uint32
}

// Options are the options of all formatters.
type Options struct {
	Format Format

	// Unwrap joins soft-wrapped rows.
	Unwrap bool

	// Trim removes spaces at the end of rows with other text. Blank rows at
	// the end are always removed, except in VT without Trim, where they are
	// part of the layout.
	Trim bool

	// CodepointMap has replacements. The last one that matches is used.
	CodepointMap []CodepointMap

	// Background and Foreground are the colors of the screen, for formats with
	// styles.
	Background, Foreground *color.RGB

	// Palette is used to write palette colors as RGB.
	Palette *color.Palette
}

// Default returns the default options of a format.
func Default(f Format) Options { return Options{Format: f, Trim: true} }

// TrailingState is what is left at the end of a page, to continue with the next
// one.
type TrailingState struct {
	Rows  int // line ends that are not written yet
	Cells int // blank cells that are not written yet
}

// PageFormatter formats a page. Use [NewPage].
type PageFormatter struct {
	Page    *page.Page
	Options Options

	// The range, inclusive. StartX is the column in the first row, and EndX
	// the one in the last. If StartX is the second cell of a wide character,
	// the character is included.
	StartX, StartY int
	EndX, EndY     int

	// Rectangle uses StartX and EndX for every row.
	Rectangle bool

	// Points gets the coordinates in the page of every byte, if it is not nil.
	// The coordinates before Base are of something else.
	Points *[]point.Coordinate
	Base   int

	// Trailing is the state at the end of the previous page. It is only used
	// if the range starts at the top left.
	Trailing TrailingState
}

// NewPage returns a formatter for a whole page.
func NewPage(p *page.Page, o Options) PageFormatter {
	return PageFormatter{
		Page:    p,
		Options: o,
		EndX:    int(p.Size.Cols) - 1,
		EndY:    int(p.Size.Rows) - 1,
	}
}

// pageRun is the state of formatting a page.
type pageRun struct {
	*PageFormatter
	b []byte

	style page.Style
	// styleID is the ID of style, or noStyleID if it is not from an ID.
	styleID int

	link page.HyperlinkID // the open one, or 0
}

const noStyleID = -1

// at maps the bytes from start to a coordinate.
func (r *pageRun) at(start, x, y int) {
	if r.Points == nil {
		return
	}
	c := point.Coordinate{X: x, Y: y}
	n := len(r.b) - start
	pts := slices.Grow(*r.Points, n)
	for range n {
		pts = append(pts, c)
	}
	*r.Points = pts
}

// atLast maps the bytes from start to the same as the byte before.
func (r *pageRun) atLast(start int) {
	if r.Points == nil {
		return
	}
	assert(len(*r.Points) > 0)
	c := (*r.Points)[len(*r.Points)-1]
	r.at(start, c.X, c.Y)
}

// Append appends the formatted page to b.
//
// The source has a second, faster path for runs of cells with the same style.
// It saves calls of the writer, which do not exist here, and has the same
// result.
func (f PageFormatter) Append(b []byte) ([]byte, TrailingState) {
	var blankRows, blankCells int
	if f.StartX == 0 && f.StartY == 0 {
		blankRows, blankCells = f.Trailing.Rows, f.Trailing.Cells
	}

	cols, rows := int(f.Page.Size.Cols), int(f.Page.Size.Rows)
	endX, endY := min(f.EndX, cols-1), min(f.EndY, rows-1)
	if f.StartX >= cols || f.StartY >= rows || f.StartY > f.EndY ||
		f.StartY == endY && f.StartX > endX {
		return b, TrailingState{blankRows, blankCells}
	}

	r := &pageRun{PageFormatter: &f, b: b}
	r.header()

	format := f.Options.Format
	styled := format.Styled()
	newline := "\n"
	if format == VT {
		// LF alone does not return to the first column on a PTY in raw mode.
		newline = "\r\n"
	}

	// Most pages have no hyperlinks.
	links := f.Page.HyperlinkCount() > 0

	// Plain text without replacements, as search formats every page.
	plainRuns := format == Plain && len(f.Options.CodepointMap) == 0

	for y := f.StartY; y <= endY; y++ {
		row := f.Page.Row(y)
		cells := f.Page.Cells(row)

		rowEnd := cols
		if f.Rectangle || y == endY {
			rowEnd = endX + 1
		}
		rowStart := 0
		if f.StartX > 0 && (f.Rectangle || y == f.StartY) {
			rowStart = f.StartX
			switch cells[f.StartX].Wide() {
			case page.SpacerTail:
				rowStart--
			case page.SpacerHead:
				continue
			}
		}
		cells = cells[rowStart:rowEnd]

		// In VT, cells with only a background are not blank, because the color
		// would be lost.
		if !page.HasTextAny(cells) && !(format == VT && hasBackground(cells)) {
			blankRows++
			continue
		}

		if blankRows > 0 {
			// Otherwise the background would continue on the next row.
			if !r.style.IsDefault() {
				r.resetStyle()
			}

			start := len(r.b)
			for range blankRows {
				r.b = append(r.b, newline...)
			}
			if f.Points != nil {
				// A line end belongs to the row that it ends. For rows of the
				// previous page it is the first row of this one.
				var c point.Coordinate
				if len(*f.Points) > f.Base {
					c = (*f.Points)[len(*f.Points)-1]
				}
				for i := range blankRows {
					if i > 0 {
						c.X = 0
					}
					for range newline {
						*f.Points = append(*f.Points, point.Coordinate{X: c.X, Y: c.Y + i})
					}
				}
				assert(len(r.b)-start == blankRows*len(newline))
			}
			blankRows = 0
		}

		if !row.Wrap() || !f.Options.Unwrap {
			blankRows++
		}
		if !row.WrapContinuation() || !f.Options.Unwrap {
			blankCells = 0
		}

		// In plain text, empty cells at the end are blanks, as the loop below
		// counts them, and nothing else. Rows mostly end with many.
		emptyEnd := 0
		if plainRuns {
			emptyEnd = len(cells) - page.LastNonZero(cells)
			cells = cells[:len(cells)-emptyEnd]
		}

		for i := 0; i < len(cells); i++ {
			// Runs of visible ASCII in plain text are copied as they are, which
			// is what the general path below does with them, cell by cell.
			if plainRuns && blankCells == 0 {
				if n := r.plainASCII(cells[i:], rowStart+i, y); n > 0 {
					i += n - 1
					continue
				}
			}

			cell := cells[i]
			x := rowStart + i
			if w := cell.Wide(); w == page.SpacerTail || w == page.SpacerHead {
				continue
			}

			// Blanks only become spaces if there is something after them.
			if !styled || cell.IsEmpty() && !cell.HasStyling() {
				if cp := cell.Codepoint(); cp == 0 || cp == ' ' && f.Options.Trim {
					blankCells++
					continue
				}
			}

			if format == VT && blankCells > 0 {
				if blankCells <= i {
					// Blanks of this row are stepped over. Spaces would turn
					// them into text with the current style.
					start := len(r.b)
					r.b = fmt.Appendf(r.b, "\x1b[%dC", blankCells)
					r.at(start, x-blankCells, y)
					blankCells = 0
				} else if !r.style.IsDefault() {
					// Blanks of the previous row can not be stepped over.
					// They become spaces without the current style.
					r.resetStyle()
				}
			}
			if blankCells > 0 {
				// Blanks have no link, and an open one would apply in VT.
				if format == VT && r.link != 0 {
					r.closeLink()
				}
				for range blankCells {
					r.b = append(r.b, ' ')
				}
				r.blankPoints(blankCells, x, y)
				blankCells = 0
			}

			if styled {
				r.setStyle(cell, x, y)
				if links {
					r.setLink(row, cell, x, y)
				}
			}

			switch cell.ContentTag() {
			case page.ContentCodepoint, page.ContentGrapheme:
				start := len(r.b)
				r.cell(row, cell, x)
				r.at(start, x, y)

			default:
				// VT restores cells with only a background as they are made:
				// erased with the background, which is already the current
				// style.
				start := len(r.b)
				if format != VT {
					r.b = append(r.b, ' ')
					r.at(start, x, y)
					continue
				}
				n := 1
				for i+n < len(cells) && sameBackground(cell, cells[i+n]) {
					n++
				}
				r.b = fmt.Appendf(r.b, "\x1b[%dX\x1b[%dC", n, n)
				r.at(start, x, y)
				i += n - 1
			}
		}
		blankCells += emptyEnd
	}

	if !r.style.IsDefault() {
		r.closeStyle()
	}
	if r.link != 0 {
		r.closeLink()
	}
	if format == HTML {
		start := len(r.b)
		r.b = append(r.b, "</div>"...)
		r.atLast(start)

		// The end of the div is a line end.
		if blankRows >= 1 {
			blankRows--
		}
	}
	return r.b, TrailingState{blankRows, blankCells}
}

// plainASCII writes the first cells while they are narrow, of a single visible
// ASCII codepoint (not a space, which can be trimmed), or a single blank between
// two of them: an empty cell or a space, which the general path writes as a
// space for the cell, as the next is not blank. The cells start at x in row y.
// Each is a byte and a point. It returns how many it wrote.
//
// It is not inlined. Append has some twenty values in registers where it calls
// this, and the register allocator does not move them out of the way of a
// loop: inlined (profile-guided optimization does, with a host program's profile), the
// values that the loop's registers held are loaded again at the head of the
// loop on every turn, three loads a cell on arm64, five with the growslice of
// an append in the loop. BenchmarkSearchOutput was 5% slower on arm64; a call
// spills them once a run. Room is made first so that the loops call nothing,
// which spares a store a cell here too.
//
//go:noinline
func (r *pageRun) plainASCII(cells []page.Cell, x, y int) int {
	b := slices.Grow(r.b, len(cells))
	text := b[len(b):][:len(cells)]
	n := 0
	for ; n < len(cells); n++ {
		ch, ok := cells[n].ASCII()
		if !ok || ch <= ' ' {
			if !ok || ch != 0 && ch != ' ' || n == 0 || n+1 == len(cells) || !visibleASCII(cells[n+1]) {
				break
			}
			ch = ' '
		}
		text[n] = ch
	}
	r.b = b[:len(b)+n]
	if r.Points == nil || n == 0 {
		return n
	}
	pts := slices.Grow(*r.Points, n)
	at := pts[len(pts):][:n]
	for i := range at {
		at[i] = point.Coordinate{X: x + i, Y: y}
	}
	*r.Points = pts[:len(pts)+n]
	return n
}

func visibleASCII(c page.Cell) bool {
	ch, ok := c.ASCII()
	return ok && ch > ' '
}

// header writes the colors of the screen, and for HTML the start of the block.
func (r *pageRun) header() {
	start := len(r.b)
	fg, bg := r.Options.Foreground, r.Options.Background
	switch r.Options.Format {
	case HTML:
		r.b = append(r.b, `<div style="font-family: monospace; white-space: pre;`...)
		if bg != nil {
			r.b = fmt.Appendf(r.b, "background-color: #%02x%02x%02x;", bg.R, bg.G, bg.B)
		}
		if fg != nil {
			r.b = fmt.Appendf(r.b, "color: #%02x%02x%02x;", fg.R, fg.G, fg.B)
		}
		r.b = append(r.b, `">`...)
	case VT:
		if fg != nil {
			r.b = fmt.Appendf(r.b, "\x1b]10;rgb:%02x/%02x/%02x\x1b\\", fg.R, fg.G, fg.B)
		}
		if bg != nil {
			r.b = fmt.Appendf(r.b, "\x1b]11;rgb:%02x/%02x/%02x\x1b\\", bg.R, bg.G, bg.B)
		}
	}
	r.at(start, 0, 0)
}

func hasBackground(cells []page.Cell) bool {
	for _, c := range cells {
		if isBackground(c) {
			return true
		}
	}
	return false
}

func isBackground(c page.Cell) bool {
	t := c.ContentTag()
	return t == page.ContentBgPalette || t == page.ContentBgRGB
}

// sameBackground reports whether both cells have only the same background.
func sameBackground(a, b page.Cell) bool {
	if a.ContentTag() != b.ContentTag() {
		return false
	}
	switch a.ContentTag() {
	case page.ContentBgPalette:
		return a.BgPalette() == b.BgPalette()
	case page.ContentBgRGB:
		ar, ag, ab := a.BgRGB()
		br, bg, bb := b.BgRGB()
		return ar == br && ag == bg && ab == bb
	}
	return false
}

// blankPoints maps n spaces before a cell to the cells before it. They can be
// in previous rows that are wrapped.
func (r *pageRun) blankPoints(n, x, y int) {
	if r.Points == nil {
		return
	}
	for range n {
		switch {
		case x > 0:
			x--
		case y > 0:
			y--
			x = int(r.Page.Size.Cols) - 1
		}
		*r.Points = append(*r.Points, point.Coordinate{X: x, Y: y})
	}
}

// setStyle makes the style of a cell the current one.
func (r *pageRun) setStyle(cell page.Cell, x, y int) {
	id := noStyleID
	if !isBackground(cell) {
		id = int(cell.StyleID())
		if id == r.styleID {
			return
		}
	}

	s := r.cellStyle(cell)
	if s == r.style {
		r.styleID = id
		return
	}

	// An opening sequence in VT resets the style.
	if !r.style.IsDefault() && (r.Options.Format == HTML || s.IsDefault()) {
		r.closeStyle()
	}
	r.style, r.styleID = s, id
	if s.IsDefault() {
		return
	}

	start := len(r.b)
	if r.Options.Format == VT {
		r.b = s.AppendVT(r.b, r.Options.Palette)
	} else {
		r.b = append(r.b, `<div style="display: inline;`...)
		r.b = s.AppendHTML(r.b, r.Options.Palette)
		r.b = append(r.b, `">`...)
	}
	r.at(start, x, y)
}

func (r *pageRun) cellStyle(c page.Cell) page.Style {
	switch c.ContentTag() {
	case page.ContentBgPalette:
		return page.Style{Bg: page.PaletteColor(c.BgPalette())}
	case page.ContentBgRGB:
		cr, cg, cb := c.BgRGB()
		return page.Style{Bg: page.RGBColor(color.RGB{R: cr, G: cg, B: cb})}
	}
	if !c.HasStyling() {
		return page.Style{}
	}
	return *r.Page.Styles.Get(c.StyleID())
}

func (r *pageRun) closeStyle() {
	start := len(r.b)
	switch r.Options.Format {
	case VT:
		r.b = append(r.b, "\x1b[0m"...)
	case HTML:
		r.b = append(r.b, "</div>"...)
	}
	r.atLast(start)
}

func (r *pageRun) resetStyle() {
	r.closeStyle()
	r.style, r.styleID = page.Style{}, 0
}

// setLink makes the link of a cell the open one.
func (r *pageRun) setLink(row *page.Row, cell page.Cell, x, y int) {
	var id page.HyperlinkID
	if cell.Hyperlink() {
		id, _ = r.Page.LookupHyperlink(row, x)
	}
	if id == r.link {
		return
	}

	// In VT, opening a link replaces the open one.
	if r.link != 0 && (r.Options.Format == HTML || id == 0) {
		r.closeLink()
	}
	r.link = id
	if id == 0 {
		return
	}

	start := len(r.b)
	l := r.Page.Hyperlink(id)
	if r.Options.Format == VT {
		r.b = AppendHyperlink(r.b, l)
	} else {
		r.b = appendHTMLLink(r.b, l.URI)
	}
	r.at(start, x, y)
}

// AppendHyperlink appends an OSC 8 sequence that starts a link.
func AppendHyperlink(b []byte, l page.Hyperlink) []byte {
	b = append(b, "\x1b]8;"...)
	if l.Explicit {
		b = append(b, "id="...)
		b = append(b, l.ID...)
	}
	b = append(b, ';')
	b = append(b, l.URI...)
	return append(b, "\x1b\\"...)
}

// appendHTMLLink appends the start of a link. The URI is untrusted, so it is
// only used if [hrefAllowed] reports true.
func appendHTMLLink(b []byte, uri string) []byte {
	if !hrefAllowed(uri) {
		return append(b, `<a href="#">`...)
	}
	b = append(b, `<a href="`...)
	for _, c := range []byte(uri) {
		// The URI may not be UTF-8.
		if c <= ' ' || c >= 0x7F {
			b = fmt.Appendf(b, "%%%02X", c)
		} else {
			b = appendHTMLCodepoint(b, uint32(c))
		}
	}
	return append(b, `">`...)
}

// hrefAllowed reports whether a URI has one of the schemes that are allowed in
// HTML. Others can run scripts or start programs. The match is exact: browsers
// skip spaces and control characters at the start, so a URI with them has no
// allowed scheme.
func hrefAllowed(uri string) bool {
	for _, p := range [...]string{"http://", "https://", "mailto:", "file://"} {
		if len(uri) >= len(p) && strings.EqualFold(uri[:len(p)], p) {
			return true
		}
	}
	return false
}

func (r *pageRun) closeLink() {
	start := len(r.b)
	if r.Options.Format == VT {
		r.b = append(r.b, "\x1b]8;;\x1b\\"...)
	} else {
		r.b = append(r.b, "</a>"...)
	}
	r.link = 0
	r.atLast(start)
}

// cell writes the text of a cell. A cell without text is a space, which is not
// replaced.
func (r *pageRun) cell(row *page.Row, c page.Cell, x int) {
	cp := c.Codepoint()
	if cp == 0 {
		r.b = append(r.b, ' ')
		return
	}
	r.codepoint(cp)
	if c.HasGrapheme() {
		for _, cp := range r.Page.LookupGrapheme(row, x) {
			r.codepoint(cp)
		}
	}
}

// codepoint writes a codepoint or its replacement.
func (r *pageRun) codepoint(cp uint32) {
	m := r.Options.CodepointMap
	for i := len(m) - 1; i >= 0; i-- {
		if m[i].First > cp || cp > m[i].Last {
			continue
		}
		if m[i].Text == "" {
			cp = m[i].Codepoint
			break
		}
		for _, v := range m[i].Text {
			r.write(uint32(v))
		}
		return
	}
	r.write(cp)
}

func (r *pageRun) write(cp uint32) {
	if r.Options.Format == HTML {
		r.b = appendHTMLCodepoint(r.b, cp)
	} else {
		r.b = utf8.AppendRune(r.b, rune(cp))
	}
}

// appendHTMLCodepoint appends a codepoint. All that are not ASCII are numeric
// entities, because the output is a part of a document with unknown encoding.
func appendHTMLCodepoint(b []byte, cp uint32) []byte {
	switch cp {
	case '<':
		return append(b, "&lt;"...)
	case '>':
		return append(b, "&gt;"...)
	case '&':
		return append(b, "&amp;"...)
	case '"':
		return append(b, "&quot;"...)
	case '\'':
		return append(b, "&#39;"...)
	}
	if cp < 0x80 {
		return append(b, byte(cp))
	}
	b = append(b, "&#"...)
	b = strconv.AppendUint(b, uint64(cp), 10)
	return append(b, ';')
}
