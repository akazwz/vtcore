// Ported from Ghostty src/terminal/Terminal.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package terminal

import (
	"encoding/binary"
	"math/bits"

	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/charset"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/unicode"
	"github.com/akazwz/vtcore/internal/vec"
)

// PrintString prints text. Newlines also return to the first column.
func (t *Terminal) PrintString(s string) error {
	for _, r := range s {
		if r == '\n' {
			t.CarriageReturn()
			t.Linefeed()
		} else if err := t.Print(uint32(r)); err != nil {
			return err
		}
	}
	return nil
}

// PrintRepeat prints the last character again. 0 is the same as 1.
func (t *Terminal) PrintRepeat(n int) error {
	if t.PreviousChar == 0 {
		return nil
	}
	n = max(n, 1)
	cps := make([]uint32, min(n, 4096))
	for i := range cps {
		cps[i] = t.PreviousChar
	}
	for n > 0 {
		k := min(n, len(cps))
		if err := t.PrintSlice(cps[:k]); err != nil {
			return err
		}
		n -= k
	}
	return nil
}

// PrintSlice is the same as [Terminal.Print] for each codepoint, and faster.
// There must be no C0 control characters.
func (t *Terminal) PrintSlice(cps []uint32) error { return printSlice(t, cps) }

// PrintASCII is [Terminal.PrintSlice] for bytes from 0x20 to 0x7F.
func (t *Terminal) PrintASCII(b []byte) error {
	for {
		n, ok := t.printNarrow(b)
		if b = b[n:]; len(b) == 0 {
			return nil
		}
		if !ok {
			return printSlice(t, b)
		}
		// A cell to clean up, as printSlice does.
		if err := t.Print(uint32(b[0])); err != nil {
			return err
		}
		b = b[1:]
	}
}

// printNarrow prints a prefix of bytes from 0x20 to 0x7F where it only has to
// write cells, and returns how many. It is fill for them, without a batch to
// prepare for each call. If ok is false, the rest has to be printed by
// printSlice. Otherwise it stopped at a cell that Print has to clean up.
func (t *Terminal) printNarrow(b []byte) (printed int, ok bool) {
	s := t.Screen()
	c := &s.Cursor
	if t.StatusDisplay != ansi.StatusDisplayMain ||
		t.Modes.Get(mode.Insert) ||
		!t.Modes.Get(mode.Wraparound) ||
		s.Charset.HasSingleShift ||
		c.HyperlinkID != 0 {
		return 0, false
	}
	var table *[256]uint16
	if cs := s.Charset.Charsets[s.Charset.GL]; cs != charset.UTF8 && cs != charset.ASCII {
		table = cs.Table()
	}

	for printed < len(b) {
		if c.PendingWrap {
			t.printWrap()
		}

		pg := c.Page()
		row := pg.Row(c.Pin.Y)
		limit := pg.Cells(row)[c.X:t.right()]
		in := b[printed:]
		cells := limit[:min(len(limit), len(in))]
		in = in[:len(cells)]
		style := c.StyleID

		// The cells that only need a new codepoint. Their styles change.
		k := 0
		if row.Blank() {
			if style != 0 {
				pg.Styles.UseMultiple(style, uint16(len(cells)))
			}
			k = len(cells)
		}
		mask := page.MaskCellRun
		for k < len(cells) {
			// Cells of one style, as if text is drawn over.
			old := cells[k].StyleID()
			var other page.Cell
			other.SetStyleID(old)
			end := k + 1
			if mask.Pattern(cells[k]) == other {
				end = mask.EqlEnd(cells, end, other)
			} else if needsCleanup(cells[k : k+1]) {
				// Cells with a background color are written over. Others
				// need to be cleaned up.
				break
			}
			if old != style {
				if old != 0 {
					pg.Styles.ReleaseMultiple(old, uint16(end-k))
				}
				if style != 0 {
					pg.Styles.UseMultiple(style, uint16(end-k))
				}
			}
			k = end
		}
		if k == 0 {
			break
		}

		var template page.Cell
		template.SetStyleID(style)
		template.SetProtected(c.Protected)
		template.SetSemanticContent(c.SemanticContent)
		if vec.FastWiden && table == nil && k >= vec.MinLen {
			page.StoreBytes(cells[:k], in[:k], template)
		} else if table == nil && k >= 8 {
			storeBytes(cells[:k], in[:k], template)
		} else {
			store(cells[:k], in[:k], template, table)
		}
		row.MarkWritten()
		if style != 0 {
			row.SetStyled(true)
		}
		t.PreviousChar = uint32(in[k-1])
		printed += k

		// The cursor stays in the row, so its pin only moves right.
		done := k == len(cells)
		if k == len(limit) {
			k--
			c.PendingWrap = true
		}
		c.X += k
		c.Pin.X += k
		if !done {
			break
		}
	}
	s.AssertIntegrity()
	return printed, true
}

// printLines prints lines that end with CR LF and have only ASCII and characters
// of plainWide, from the start of the last row of the screen. It returns how
// many bytes that were, or -1 if the state of the terminal does not allow it. It
// stops at what is not such a line, where the cursor can be in any column, and
// at what needs more than writing to a new row. The state that no line changes
// is only checked once: to do it for each line takes longer than to write a
// short one.
func (t *Terminal) printLines(b []byte) int {
	s := t.Screen()
	c := &s.Cursor
	r := &t.Region
	if c.X != 0 || c.Y != t.Rows-1 || r.Top != 0 || r.Bottom != t.Rows-1 || !t.fullWidth() ||
		c.PendingWrap || c.HyperlinkID != 0 || c.SemanticContent != page.SemanticOutput ||
		t.StatusDisplay != ansi.StatusDisplayMain ||
		t.Modes.Get(mode.Insert) || t.Modes.Get(mode.Linefeed) || !t.Modes.Get(mode.Wraparound) ||
		s.Charset.HasSingleShift {
		return -1
	}
	if cs := s.Charset.Charsets[s.Charset.GL]; cs != charset.UTF8 && cs != charset.ASCII {
		return -1
	}

	done := 0
	last := t.PreviousChar
	for {
		pg := c.Page()
		row := pg.Row(c.Pin.Y)
		if !row.Blank() {
			break
		}
		// The style has another number in another page.
		style := c.StyleID
		var template page.Cell
		template.SetStyleID(style)
		template.SetProtected(c.Protected)
		template.SetSemanticContent(c.SemanticContent)
		cells := pg.Cells(row)
		n := storeLine(cells, b[done:], template)
		end := done + n
		if n > 0 {
			last = uint32(b[end-1])
		}
		if end < len(b) && b[end] >= 0x80 {
			k, m, cp := storeText(cells[n:], b[end:], template)
			if m > 0 {
				n += k
				end += m
				last = cp
			}
		}
		if n == 0 {
			break
		}
		row.MarkWritten()
		if style != 0 {
			pg.Styles.UseMultiple(style, uint16(n))
			row.SetStyled(true)
		}
		done = end

		if n == len(cells) || len(b)-done < 2 || b[done] != '\r' || b[done+1] != '\n' {
			// Not the end of the line, or a row that is full.
			if n == len(cells) {
				n--
				c.PendingWrap = true
			}
			c.X, c.Pin.X = n, n
			s.AssertIntegrity()
			break
		}
		done += 2
		// The cursor did not leave the first column.
		if !s.ScrollLastRow() {
			t.Index()
		}
	}
	t.PreviousChar = last
	return done
}

// printMoreLines continues after printLines handled the first n bytes of b, if it
// stopped at another character, and returns how many bytes both handled. With
// the mode GraphemeCluster it does nothing. printLines must stay small: anything
// more in its loop makes the lines slower that do not need it.
func (t *Terminal) printMoreLines(b []byte, n int) int {
	if n < 0 || t.Modes.Get(mode.GraphemeCluster) {
		return max(n, 0)
	}
	i := n
	for n >= 0 && len(b)-i >= 4 && b[i] >= 0x80 {
		m := t.printOthers(b[i:], n > 0 && b[i-1] != '\n')
		if m == 0 {
			break
		}
		i += m
		n = t.printLines(b[i:])
		i += max(n, 0)
	}
	return i
}

// printOthers continues a line where printLines stopped, and handles its CR LF. b
// has at least 4 bytes. inLine is whether printLines wrote the cells before the
// cursor: then the cells after them are blank. It checked the state before.
func (t *Terminal) printOthers(b []byte, inLine bool) int {
	s := t.Screen()
	c := &s.Cursor
	pg := c.Page()
	row := pg.Row(c.Pin.Y)
	if c.PendingWrap || !inLine && (c.X != 0 || !row.Blank()) {
		return 0
	}
	style := c.StyleID
	var template page.Cell
	template.SetStyleID(style)
	template.SetProtected(c.Protected)
	template.SetSemanticContent(c.SemanticContent)
	n, end, last := storeOthers(pg, row, template, c.X, b, t.PreviousChar)
	if end == 0 {
		return 0
	}
	row.MarkWritten()
	if style != 0 && n > c.X {
		pg.Styles.UseMultiple(style, uint16(n-c.X))
		row.SetStyled(true)
	}
	t.PreviousChar = last

	if n < t.Cols && len(b)-end >= 2 && b[end] == '\r' && b[end+1] == '\n' {
		c.X, c.Pin.X = 0, 0
		if !s.ScrollLastRow() {
			t.Index()
		}
		return end + 2
	}
	if n == t.Cols {
		n--
		c.PendingWrap = true
	}
	c.X, c.Pin.X = n, n
	s.AssertIntegrity()
	return end
}

// storeText writes characters at the start of b, as many as fit: ASCII from 0x20
// and those of plainWide. It returns the number of cells and of bytes, and the
// last character.
func storeText(cells []page.Cell, b []byte, template page.Cell) (k, n int, last uint32) {
	wide, tail := template, template
	wide.SetWide(page.WideChar)
	tail.SetWide(page.SpacerTail)
	for {
		start := n
		for len(b)-n >= 4 && len(cells)-k >= 2 {
			x := binary.LittleEndian.Uint32(b[n:])
			if x&0xC0C0F0 != 0x8080E0 {
				break
			}
			// None of plainWide begins with E0 or ED, whose second byte has
			// another range.
			cp := x&0x0F<<12 | x>>8&0x3F<<6 | x>>16&0x3F
			if !plainWide(cp) {
				break
			}
			c := cells[k : k+2 : k+2]
			c[0] = wide | page.NewCell(cp)
			c[1] = tail
			k += 2
			n += 3
			last = cp
		}
		if n == start || n == len(b) || b[n] >= 0x80 {
			return k, n, last
		}
		m := storeLine(cells[k:], b[n:], template)
		if m == 0 {
			return k, n, last
		}
		k += m
		n += m
		last = uint32(b[n-1])
	}
}

// storeOthers continues a row after k cells with characters of any kind, as many
// as fit, if there are no clusters. last was the last character. It returns the
// number of all cells and of bytes, and the last character. It stops at what is
// not text or not valid.
func storeOthers(pg *page.Page, row *page.Row, template page.Cell, k int, b []byte, last uint32) (_, i int, _ uint32) {
	cells := pg.Cells(row)
	for len(b)-i >= 4 {
		if b[i] < 0x80 {
			m := storeLine(cells[k:], b[i:], template)
			if m == 0 {
				break
			}
			k += m
			i += m
			last = uint32(b[i-1])
			continue
		}
		cp, size := decodeOne(b[i:])
		if size == 0 || cp < 0xA0 || cp == page.KittyPlaceholder {
			break
		}
		w := 1
		if cp > 0xFF {
			w = int(unicode.Width(cp))
		}
		if k+w > len(cells) || w == 0 && k == 0 {
			break
		}
		switch w {
		case 0:
			x := k - 1
			if cells[x].Wide() == page.SpacerTail {
				x--
			}
			if !attach(pg, row, x, last, cp) {
				return k, i, last
			}
			i += size
			continue
		case 1:
			cells[k] = template | page.NewCell(cp)
		default:
			c := cells[k : k+2 : k+2]
			c[0], c[1] = template|page.NewCell(cp), template
			c[0].SetWide(page.WideChar)
			c[1].SetWide(page.SpacerTail)
		}
		k += w
		i += size
		last = cp
	}
	return k, i, last
}

// decodeOne decodes the character at the start of b, which has at least 4 bytes
// and begins with one above 0x7F. size is 0 if it is not valid.
func decodeOne(b []byte) (cp uint32, size int) {
	x := binary.LittleEndian.Uint32(b)
	switch {
	case x&0xC0E0 == 0x80C0:
		if cp = x&0x1F<<6 | x>>8&0x3F; cp >= 0x80 {
			return cp, 2
		}
	case x&0xC0C0F0 == 0x8080E0:
		cp = x&0x0F<<12 | x>>8&0x3F<<6 | x>>16&0x3F
		if cp >= 0x800 && cp&0xF800 != 0xD800 {
			return cp, 3
		}
	case x&0xC0C0C0F8 == 0x808080F0:
		cp = x&0x07<<18 | x>>8&0x3F<<12 | x>>16&0x3F<<6 | x>>24&0x3F
		if cp-0x10000 < 0x100000 {
			return cp, 4
		}
	}
	return 0, 0
}

// storeLine writes the bytes from 0x20 to 0x7F at the start of b, as many as fit,
// and returns how many. It is [stream.Printable] and storeBytes in one loop.
func storeLine(cells []page.Cell, b []byte, template page.Cell) int {
	const below = 0x20 * 0x0101010101010101
	all := min(len(cells), len(b))
	cells, b = cells[:all], b[:all]
	for len(b) >= 8 && len(cells) >= 8 {
		x := binary.LittleEndian.Uint64(b)
		if (x-below|x)&0x8080808080808080 != 0 {
			break
		}
		c := (*[8]page.Cell)(cells)
		c[0] = template | page.NewCell(uint32(uint8(x)))
		c[1] = template | page.NewCell(uint32(uint8(x>>8)))
		c[2] = template | page.NewCell(uint32(uint8(x>>16)))
		c[3] = template | page.NewCell(uint32(uint8(x>>24)))
		c[4] = template | page.NewCell(uint32(uint8(x>>32)))
		c[5] = template | page.NewCell(uint32(uint8(x>>40)))
		c[6] = template | page.NewCell(uint32(uint8(x>>48)))
		c[7] = template | page.NewCell(uint32(x>>56))
		b, cells = b[8:], cells[8:]
	}
	for i, ch := range b {
		if ch-0x20 >= 0x60 || i >= len(cells) {
			return all - len(b) + i
		}
		cells[i] = template | page.NewCell(uint32(ch))
	}
	return all
}

func printSlice[C byte | uint32](t *Terminal, cps []C) error {
	s := t.Screen()
	if t.StatusDisplay != ansi.StatusDisplayMain ||
		t.Modes.Get(mode.Insert) ||
		!t.Modes.Get(mode.Wraparound) ||
		s.Charset.HasSingleShift {
		for _, cp := range cps {
			if err := t.Print(uint32(cp)); err != nil {
				return err
			}
		}
		return nil
	}

	b := newBatch(t)
	// A hyperlink can only end inside of the slice, if it does not fit.
	for len(cps) > 0 {
		n := printBatch(&b, cps)
		if n == 0 {
			if err := t.Print(uint32(cps[0])); err != nil {
				return err
			}
			cps = cps[1:]
			continue
		}

		if n == len(cps) {
			return nil
		}
		if wide, ok := any(cps).([]uint32); ok {
			m, err := b.follow(wide[n:], wide[n-1])
			if err != nil {
				return err
			}
			n += m
		}
		cps = cps[n:]
	}
	return nil
}

// follow continues after a batch that ended with prev with characters of another
// width, and returns how many it printed. In text with many widths a batch for
// each would be slow. It is a function of its own so that printSlice, which
// often gets a single character, stays small.
//
//go:noinline
func (b *batch) follow(cps []uint32, prev uint32) (n int, _ error) {
	if b.cluster && b.unicode && cps[0] > 0xFF {
		return b.followCluster(cps, prev)
	}
	if !b.zeroWidth(cps[0]) {
		if last, ok := b.transition(prev, cps[0]); ok {
			n = b.mixed(cps, last)
		}
		return n, nil
	}
	for n < len(cps) && b.zeroWidth(cps[n]) {
		if err := b.t.printZeroWidth(cps[n]); err != nil {
			return n, err
		}
		n++
	}
	// More of them may follow the next characters.
	return n + b.mixed(cps[n:], lastChar{cp: b.t.PreviousChar}), nil
}

// followCluster is follow with clusters, for a character above 0xFF. Those that
// belong to the cluster of prev are printed one by one, because its cell was
// written before.
func (b *batch) followCluster(cps []uint32, prev uint32) (n int, _ error) {
	last := lastChar{cp: prev, tail: prev, props: unicode.Lookup(prev)}
	for n < len(cps) && n < clusterMax && cps[n] > 0xFF && cps[n] != page.KittyPlaceholder {
		p, st := unicode.Lookup(cps[n]), last.state
		if unicode.IsGraphemeBreak(last.props.GraphemeBreak(), p.GraphemeBreak(), &st) {
			break
		}
		if unicode.GraphemeWidthEffect(last.tail, cps[n]) != unicode.WidthIgnore {
			last.tail, last.props, last.state = cps[n], p, st
		}
		if err := b.t.Print(cps[n]); err != nil {
			return n, err
		}
		n++
	}
	// mixed wraps before it looks at the character, so that must be sure to get
	// a cell of its own.
	if n == clusterMax || n < len(cps) && cps[n] > 0xFF &&
		(cps[n] == page.KittyPlaceholder || unicode.Width(cps[n]) == 0) {
		return n, nil
	}
	return n + b.mixed(cps[n:], last), nil
}

// batch prints many characters by writing cells directly.
type batch struct {
	t *Terminal
	s *screen.Screen

	cluster bool // the mode GraphemeCluster
	unicode bool // characters above 0xFF are possible
	table   *[256]uint16
}

func newBatch(t *Terminal) batch {
	s := t.Screen()
	b := batch{t: t, s: s, cluster: t.Modes.Get(mode.GraphemeCluster)}
	// A left margin is an obstacle for clusters, because print looks at the
	// cell to the left of it after wrapping. Other character sets are mapped
	// after the width is determined.
	switch cs := s.Charset.Charsets[s.Charset.GL]; cs {
	case charset.UTF8, charset.ASCII:
		b.unicode = !b.cluster || t.Region.Left == 0
	default:
		b.table = cs.Table()
	}
	return b
}

// printBatch prints a prefix of the codepoints. It returns how many. If there
// are none, the first one must be printed with [Terminal.Print]: it has no
// width, belongs to a cluster, or has to clean up cells.
func printBatch[C byte | uint32](b *batch, cps []C) int {
	// Characters up to 0xFF are narrow and never belong to a cluster.
	cp := uint32(cps[0])
	if cp <= 0xFF {
		if cp < 0x10 {
			return 0
		}
		return fill(b, cps, 1)
	}
	if !b.unicode || cp == page.KittyPlaceholder {
		return 0
	}

	// The first one can belong to the cell before it. Others are after one
	// that was just printed.
	if c := &b.s.Cursor; b.cluster && c.PendingWrap {
		return 0
	} else if b.cluster && c.X != 0 {
		prev := b.s.CursorCellLeft(1)
		if prev.Wide() == page.SpacerTail {
			prev = b.s.CursorCellLeft(2)
		}
		if prev.Codepoint() != 0 {
			if prev.HasGrapheme() || !isBreak(prev.Codepoint(), cp) {
				return 0
			}
		}
	}

	if w := int(unicode.Width(cp)); w > 0 {
		return fill(b, cps, w)
	}
	return 0
}

// isBreak reports whether two characters are in different clusters, if the first
// one is the start of a cluster.
func isBreak(a, b uint32) bool {
	var st unicode.BreakState
	return unicode.IsGraphemeBreak(unicode.Lookup(a).GraphemeBreak(), unicode.Lookup(b).GraphemeBreak(), &st)
}

// run returns how many of the first codepoints have the width. The first one
// does.
func run[C byte | uint32](b *batch, cps []C, width int) int {
	// Bytes are at most 0xFF, so only one below 0x10 ends their run.
	if bs, ok := any(cps).([]byte); ok && width == 1 {
		return 1 + bytesFrom(bs[1:], 0x10)
	}
	for i := 1; i < len(cps); i++ {
		cp := uint32(cps[i])
		if width == 2 && b.unicode && plainWide(cp) && plainWide(uint32(cps[i-1])) {
			// Most of the text in Chinese and Japanese, without a lookup.
			for i++; i < len(cps) && plainWide(uint32(cps[i])); i++ {
			}
			i--
			continue
		}
		switch {
		case cp >= 0x10 && cp <= 0xFF && width == 1:
		case cp > 0xFF && b.unicode && cp != page.KittyPlaceholder && int(unicode.Width(cp)) == width &&
			(!b.cluster || isBreak(uint32(cps[i-1]), cp)):
		default:
			return i
		}
	}
	return len(cps)
}

// bytesFrom returns how many of the first bytes are at least min, which must
// be at most 0x80. It looks at eight at a time.
func bytesFrom(b []byte, min byte) int {
	low := uint64(min) * 0x0101010101010101
	n := 0
	for len(b) >= 8 {
		x := binary.LittleEndian.Uint64(b)
		// The high bit of each byte below min. A borrow can only mark bytes
		// after the first such byte, which is the lowest.
		if m := (x - low) &^ x & 0x8080808080808080; m != 0 {
			return n + bits.TrailingZeros64(m)/8
		}
		n += 8
		b = b[8:]
	}
	for _, c := range b {
		if c < min {
			break
		}
		n++
	}
	return n
}

// row is the part of a row from the cursor to the limit.
type row struct {
	pg    *page.Page
	row   *page.Row
	left  int // the column of the cursor
	cells []page.Cell

	style    page.StyleID
	link     page.HyperlinkID
	template page.Cell // a cell without a codepoint
}

// right returns the column after the last one for the cursor. The cursor can be
// to the right of the region.
func (t *Terminal) right() int {
	if t.cursor().X > t.Region.Right {
		return t.Cols
	}
	return t.Region.Right + 1
}

// begin sets r to the row of the cursor. It is valid until the cursor moves to
// another row. The style and the link have other numbers in other pages. r is
// set in place: a row is too large to be returned in registers.
func (b *batch) begin(r *row) {
	c := &b.s.Cursor
	pg := c.Page()
	// Each field on its own: a composite literal is built on the stack and
	// copied with a write barrier.
	r.pg = pg
	r.row = pg.Row(c.Pin.Y)
	r.left = c.X
	r.cells = pg.Cells(r.row)[c.X:b.t.right()]
	r.style = c.StyleID
	r.link = c.HyperlinkID
	var template page.Cell
	template.SetStyleID(r.style)
	template.SetProtected(c.Protected)
	template.SetHyperlink(r.link != 0)
	template.SetSemanticContent(c.SemanticContent)
	r.template = template
}

// simple is the pattern of cells that only need a new codepoint: they have our
// style, and no graphemes, links, or wide characters.
func (r *row) simple() page.Cell {
	var c page.Cell
	c.SetStyleID(r.style)
	return c
}

func (r *row) written() {
	r.row.MarkWritten()
	if r.style != 0 {
		r.row.SetStyled(true)
	}
}

// addLinks adds the links of cells. The flag is in the template.
func (r *row) addLinks(n int) {
	if r.link != 0 {
		r.pg.SetHyperlinkRun(r.row, r.left, r.left+n, r.link)
	}
}

// swapStyle moves the references of n cells from an old style.
func (r *row) swapStyle(old page.StyleID, n int) {
	if old == r.style {
		return
	}
	if old != 0 {
		r.pg.Styles.ReleaseMultiple(old, uint16(n))
	}
	if r.style != 0 {
		r.pg.Styles.UseMultiple(r.style, uint16(n))
	}
}

// edge writes the cell at the end of a row that is too short for a wide
// character, and wraps. The style of the cell already has its reference.
func (b *batch) edge(r *row) {
	c := r.template
	if r.left+len(r.cells) == b.t.Cols {
		r.row.SetWrap(true)
		c.SetWide(page.SpacerHead)
	}
	r.written()
	r.cells[0] = c
	r.addLinks(1)
	b.t.printWrap()
}

// advance moves the cursor after n cells were written.
func (b *batch) advance(r *row, n int) {
	if n == len(r.cells) {
		b.s.CursorRight(n - 1)
		b.s.Cursor.PendingWrap = true
	} else {
		b.s.CursorRight(n)
	}
}

// store writes narrow cells.
func store[C byte | uint32](cells []page.Cell, cps []C, template page.Cell, table *[256]uint16) {
	cps = cps[:len(cells)]
	if table != nil {
		for i := range cells {
			cells[i] = template | page.NewCell(uint32(table[cps[i]]))
		}
		return
	}
	for i := range cells {
		cells[i] = template | page.NewCell(uint32(cps[i]))
	}
}

// storeBytes is store without a table, eight bytes at a time. It is not worth
// the call for fewer than that.
func storeBytes(cells []page.Cell, b []byte, template page.Cell) {
	b = b[:len(cells)]
	for len(b) >= 8 && len(cells) >= 8 {
		x := binary.LittleEndian.Uint64(b)
		c := (*[8]page.Cell)(cells)
		c[0] = template | page.NewCell(uint32(uint8(x)))
		c[1] = template | page.NewCell(uint32(uint8(x>>8)))
		c[2] = template | page.NewCell(uint32(uint8(x>>16)))
		c[3] = template | page.NewCell(uint32(uint8(x>>24)))
		c[4] = template | page.NewCell(uint32(uint8(x>>32)))
		c[5] = template | page.NewCell(uint32(uint8(x>>40)))
		c[6] = template | page.NewCell(uint32(uint8(x>>48)))
		c[7] = template | page.NewCell(uint32(x>>56))
		b, cells = b[8:], cells[8:]
	}
	for i, c := range b {
		cells[i] = template | page.NewCell(uint32(c))
	}
}

// fill prints codepoints of one width. The first one has to be checked.
func fill[C byte | uint32](b *batch, cps []C, width int) int {
	t, s := b.t, b.s
	total := run(b, cps, width)

	linked := s.Cursor.HyperlinkID != 0
	printed := 0
	// The width is 1 or 2: dividing by it is a shift, which is much faster
	// than a division by a variable.
	shift := uint(width >> 1)
	for printed < total {
		if s.Cursor.PendingWrap {
			t.printWrap()
		}

		// Print has a special case for a region with one column.
		if width == 2 && t.right()-t.Region.Left <= 1 {
			break
		}

		var r row
		b.begin(&r)
		if linked && r.link == 0 {
			break // it did not fit into the next page
		}
		simple := r.simple()
		mask := page.MaskCellRun

		if width == 2 && len(r.cells) == 1 {
			if mask.Pattern(r.cells[0]) != simple || linked && r.pg.HyperlinkCellsFree() == 0 {
				break
			}
			b.edge(&r)
			continue
		}

		// Links have a limited capacity. Print increases it.
		count := min(len(r.cells)>>shift, total-printed)
		if linked {
			count = min(count, r.pg.HyperlinkCellsFree()>>shift)
			if count == 0 {
				break
			}
		}
		n := count * width
		cells := r.cells[:n]
		in := cps[printed : printed+count]

		k := 0
		for k < n {
			// Simple cells.
			end := n
			if k == 0 && r.row.Blank() {
				r.swapStyle(0, n)
			} else {
				end = mask.EqlEnd(cells, k, simple)
			}
			if width == 1 {
				store(cells[k:end], in[k:end], r.template, b.table)
				k = end
			} else {
				m := (end - k) / 2
				storeWides(cells[k:k+2*m], in[k/2:k/2+m], r.template)
				k += 2 * m
			}
			if k >= n {
				break
			}

			// Cells with another style, as if text is drawn over.
			old := cells[k].StyleID()
			if width == 1 {
				var other page.Cell
				other.SetStyleID(old)
				if mask.Pattern(cells[k]) == other {
					end := mask.EqlEnd(cells, k+1, other)
					r.swapStyle(old, end-k)
					store(cells[k:end], in[k:end], r.template, b.table)
					k = end
					continue
				}
			}

			// Cells with a background color, or a wide character under a wide
			// one. Others need to be cleaned up.
			if needsCleanup(cells[k:k+width]) && !(width == 2 && plainPair(cells[k:k+2])) {
				break
			}
			for _, c := range cells[k : k+width] {
				r.swapStyle(c.StyleID(), 1)
			}
			if width == 1 {
				store(cells[k:k+1], in[k:k+1], r.template, b.table)
			} else {
				storeWide(cells[k:k+2], uint32(in[k/2]), r.template)
			}
			k += width
		}

		if k > 0 {
			r.written()
			r.addLinks(k)
			t.PreviousChar = uint32(in[k>>shift-1])
			printed += k >> shift
			b.advance(&r, k)
		}
		if k < n {
			break
		}
	}
	s.AssertIntegrity()
	return printed
}

// storeWides writes wide characters.
func storeWides[C byte | uint32](cells []page.Cell, cps []C, template page.Cell) {
	wide, tail := template, template
	wide.SetWide(page.WideChar)
	tail.SetWide(page.SpacerTail)
	if in, ok := any(cps).([]uint32); ok && vec.FastWide && len(in) >= vec.MinWide {
		n := page.StoreWide(cells, in, wide, tail)
		cells, cps = cells[2*n:], cps[n:]
	}
	for _, cp := range cps {
		if len(cells) < 2 {
			break
		}
		cells[0] = wide | page.NewCell(uint32(cp))
		cells[1] = tail
		cells = cells[2:]
	}
}

// plainWide reports whether a codepoint is wide and starts a cluster after
// another one, for most of the text in Chinese and Japanese. Many others are
// and do too.
func plainWide(cp uint32) bool {
	return cp-0x4E00 < 0x5200 || cp > 0x3000 &&
		(cp-0x3041 < 0x56 || cp-0x30A1 < 0x5F || cp < 0x302A || cp-0xFF01 < 0x60)
}

func storeWide(cells []page.Cell, cp uint32, template page.Cell) {
	cells[0] = template | page.NewCell(cp)
	cells[0].SetWide(page.WideChar)
	cells[1] = template
	cells[1].SetWide(page.SpacerTail)
}

func needsCleanup(cells []page.Cell) bool {
	for _, c := range cells {
		if c.Wide() != page.Narrow || c.HasGrapheme() || c.Hyperlink() {
			return true
		}
	}
	return false
}

// props returns the width and the grapheme break property of a codepoint. Up to
// 0xFF all are narrow.
func props(cp uint32) (width int, p unicode.Properties) {
	p = unicode.Lookup(cp)
	if cp <= 0xFF {
		return 1, p
	}
	return int(p.Width()), p
}

// zeroWidth reports whether a codepoint is added to the cell before it because
// it has no width, and not because of a cluster.
func (b *batch) zeroWidth(cp uint32) bool {
	return cp > 0xFF && !b.cluster && b.unicode && unicode.Width(cp) == 0
}

// transition reports whether [batch.mixed] can continue with a codepoint after a
// batch that ended with prev. The batch ended because the codepoint has another
// width, so prev was written as one codepoint to a new cell.
func (b *batch) transition(prev, cp uint32) (_ lastChar, ok bool) {
	if !b.unicode || cp < 0x10 || cp == page.KittyPlaceholder {
		return lastChar{}, false
	}
	pw, pp := props(prev)
	w, _ := props(cp)
	if w == 0 || w == pw || b.cluster && cp > 0xFF && !isBreak(prev, cp) {
		return lastChar{}, false
	}
	return lastChar{cp: prev, tail: prev, width: pw, props: pp}, true
}

// lastChar is the last character that was written.
type lastChar struct {
	cp    uint32 // the first codepoint
	width int

	// tail is the last codepoint of the cluster. The others are its
	// properties, and the state of the segmentation after it.
	tail  uint32
	props unicode.Properties
	state unicode.BreakState
}

// clusterMax is how many codepoints after the first one a batch adds to a
// cluster. It is less than [page.GraphemeMaxLen], after which [Terminal.Print]
// ignores some.
const clusterMax = 15

// mixed prints codepoints of both widths, and those without a width after
// them. It stops at what [Terminal.Print] has to print, and after many of the
// same width, which fill prints faster. It returns how many it printed. With
// clusters, the first one has to be checked by [batch.transition].
func (b *batch) mixed(cps []uint32, prev lastChar) int {
	t, s := b.t, b.s
	assert(b.table == nil)

	linked := s.Cursor.HyperlinkID != 0
	p, same := 0, 0
	for p < len(cps) {
		// Rows end after the next codepoint was checked, so it wraps.
		if s.Cursor.PendingWrap {
			t.printWrap()
		}
		if t.right()-t.Region.Left <= 1 {
			break
		}
		var r row
		b.begin(&r)
		if linked && r.link == 0 || linked && r.pg.HyperlinkCellsFree() < len(r.cells) {
			break
		}

		var stop mixedStop
		start, k := p, 0
		p, k, stop = b.mixedRow(&r, cps, p, &prev, &same)
		if p > start {
			r.written()
			r.addLinks(k)
			t.PreviousChar = prev.cp
			b.advance(&r, k)
		}
		switch stop {
		case mixedEdge:
			// It is the cell of the cursor.
			b.begin(&r)
			r.swapStyle(r.cells[0].StyleID(), 1)
			b.edge(&r)
		case mixedDone:
			s.AssertIntegrity()
			return p
		}
	}
	s.AssertIntegrity()
	return p
}

type mixedStop uint8

const (
	mixedRowFull mixedStop = iota
	mixedEdge              // a wide character and one simple cell is left
	mixedDone
)

// mixedMax is the number of characters of the same width after which mixed
// stops.
const mixedMax = 32

// mixedRow writes to a row. It returns the index of the next codepoint and the
// number of cells.
func (b *batch) mixedRow(r *row, cps []uint32, p int, prev *lastChar, same *int) (_, k int, stop mixedStop) {
	mask := page.MaskCellRun
	cells, simple := r.cells, r.simple()
	narrow, wide, tail := r.template, r.template, r.template
	wide.SetWide(page.WideChar)
	tail.SetWide(page.SpacerTail)
	// The cells of a blank row are zero: there is nothing to check, and the
	// references of the style are added at once.
	blank := r.row.Blank()
	last, n := *prev, *same

	stop = mixedDone
loop:
	for p < len(cps) {
		cp := cps[p]
		// Check it before the end of the row: only then a wrap is certain.
		if cp < 0x10 || cp == page.KittyPlaceholder {
			break
		}
		w := 1
		var pr unicode.Properties
		if cp > 0xFF {
			pr = unicode.Lookup(cp)
			w = int(pr.Width())
			if b.cluster {
				st := last.state
				if !unicode.IsGraphemeBreak(last.props.GraphemeBreak(), pr.GraphemeBreak(), &st) {
					if k == 0 {
						break
					}
					n, width, ok := r.join(k, &last, cps[p:], blank)
					p += n
					k += width
					if !ok {
						break
					}
					continue
				}
				if w == 0 {
					break
				}
			} else if w == 0 {
				if k == 0 || !r.attach(k-max(last.width, 1), last.cp, cp) {
					break
				}
				p++
				continue
			}
		} else if b.cluster {
			pr = unicode.Lookup(cp)
		}

		if k+w > len(cells) {
			switch {
			case k == len(cells):
				stop = mixedRowFull
			case blank || mask.Pattern(cells[k]) == 0 || mask.Pattern(cells[k]) == simple:
				stop = mixedEdge
			}
			break
		}

		// The cells can have any style, but otherwise they must be simple, or
		// a wide character under a wide one. Mostly they have the same style.
		if w == 1 {
			c := &cells[k]
			if !blank && mask.Pattern(*c) != simple {
				if !plain(*c, page.Narrow) {
					break loop
				}
				r.swapStyle(c.StyleID(), 1)
			}
			*c = narrow | page.NewCell(cp)
		} else {
			c := cells[k : k+2 : k+2]
			if !blank && (mask.Pattern(c[0]) != simple || mask.Pattern(c[1]) != simple) {
				if !plainPair(c) {
					break loop
				}
				r.swapStyle(c[0].StyleID(), 1)
				r.swapStyle(c[1].StyleID(), 1)
			}
			c[0] = wide | page.NewCell(cp)
			c[1] = tail
		}
		k += w
		p++

		if w == last.width {
			n++
		} else {
			n = 0
		}
		last = lastChar{cp: cp, tail: cp, width: w, props: pr}
		if n >= mixedMax {
			break
		}
	}
	if blank {
		r.swapStyle(0, k)
	}
	*prev, *same = last, n
	return p, k, stop
}

// attach adds a codepoint without a width to a cell of the row that was just
// written with base, as [Terminal.printZeroWidth] does. If it returns false
// nothing changed, and that has to do it.
func (r *row) attach(i int, base, cp uint32) bool {
	// The references of links are added after the cells.
	return r.link == 0 && attach(r.pg, r.row, r.left+i, base, cp)
}

// attach is [row.attach] for a cell of a row without links.
func attach(pg *page.Page, row *page.Row, x int, base, cp uint32) bool {
	if (cp == 0xFE0F || cp == 0xFE0E) &&
		unicode.Lookup(base).GraphemeBreak() != unicode.ExtendedPictographic {
		return true
	}
	// So may be the ones of the style.
	pg.PauseIntegrityChecks(true)
	err := pg.AppendGrapheme(row, x, cp)
	pg.PauseIntegrityChecks(false)
	return err == nil
}

// join adds the codepoints that belong to the cluster of last, which was just
// written as one codepoint before the cell k, as [Terminal.printCluster] does.
// It returns how many it used, and 1 if the character became wide and has the
// cell k too. If ok is false, the next codepoint must be printed with
// [Terminal.Print].
func (r *row) join(k int, last *lastChar, cps []uint32, blank bool) (n, grown int, ok bool) {
	// See attach.
	if r.link != 0 {
		return 0, 0, false
	}
	var buf [clusterMax]uint32
	m, l := 0, *last
	ok = true
loop:
	for n < len(cps) && cps[n] > 0xFF {
		cp := cps[n]
		p, st := unicode.Lookup(cp), l.state
		if unicode.IsGraphemeBreak(l.props.GraphemeBreak(), p.GraphemeBreak(), &st) {
			break
		}
		effect := unicode.GraphemeWidthEffect(l.tail, cp)
		if effect == unicode.WidthIgnore {
			n++
			continue
		}
		if m == len(buf) || cp == page.KittyPlaceholder {
			ok = false
			break
		}
		switch {
		case effect == unicode.WidthWide && l.width == 1:
			// At the end of the row it moves to the next one.
			if k == len(r.cells) || !blank && !plain(r.cells[k], page.Narrow) {
				ok = false
				break loop
			}
			l.width, grown = 2, 1
		case effect == unicode.WidthNarrow && l.width == 2:
			ok = false
			break loop
		}
		buf[m] = cp
		m++
		n++
		l.tail, l.props, l.state = cp, p, st
	}
	if m == 0 {
		return n, 0, ok
	}

	i := k - last.width
	r.pg.PauseIntegrityChecks(true)
	err := r.pg.SetGraphemes(r.row, r.left+i, buf[:m])
	r.pg.PauseIntegrityChecks(false)
	if err != nil {
		return 0, 0, false
	}
	if grown > 0 {
		if !blank {
			r.swapStyle(r.cells[k].StyleID(), 1)
		}
		r.cells[i].SetWide(page.WideChar)
		r.cells[k] = r.template
		r.cells[k].SetWide(page.SpacerTail)
	}
	*last = l
	return n, grown, ok
}

// plain reports whether a cell has nothing that has to be cleaned up before a
// character with the same role is written over it: only a codepoint and a style.
func plain(c page.Cell, w page.Wide) bool {
	var want page.Cell
	want.SetStyleID(c.StyleID())
	want.SetWide(w)
	return page.MaskCellRun.Pattern(c) == want
}

// plainPair is plain for the two cells of a wide character: they are two narrow
// ones, or a wide one, which is replaced as a whole.
func plainPair(c []page.Cell) bool {
	return plain(c[0], page.Narrow) && plain(c[1], page.Narrow) ||
		plain(c[0], page.WideChar) && plain(c[1], page.SpacerTail)
}

// Print prints a codepoint, which must not be a C0 control character.
func (t *Terminal) Print(c uint32) error {
	if t.StatusDisplay != ansi.StatusDisplayMain {
		return nil
	}
	s := t.Screen()
	cur := &s.Cursor
	defer func() { t.Screen().AssertIntegrity() }()

	// A single shift is for this character, even if it attaches to another one.
	slot := s.Charset.GL
	if s.Charset.HasSingleShift {
		slot = s.Charset.SingleShift
		s.Charset.HasSingleShift = false
	}
	set := s.Charset.Charsets[slot]

	if c > 255 && t.Modes.Get(mode.GraphemeCluster) && cur.X > 0 {
		if done, err := t.printCluster(c); done {
			return err
		}
	}

	width := 1
	if c > 0xFF {
		width = int(unicode.Width(c))
	}
	assert(width <= 2)
	if width == 0 {
		return t.printZeroWidth(c)
	}
	t.PreviousChar = c

	// Wrapping moves the cursor into the margins.
	right := t.right()
	wrap := func() {
		t.printWrap()
		right = t.Region.Right + 1
	}
	if cur.PendingWrap {
		if t.Modes.Get(mode.Wraparound) {
			wrap()
		} else {
			cur.PendingWrap = false // as xterm
		}
	}

	if t.Modes.Get(mode.Insert) && cur.X+width < t.Cols {
		t.InsertBlanks(width)
	}

	switch {
	case width == 1:
		t.printCell(c, page.Narrow, set)
	case right-t.Region.Left > 1:
		if cur.X == right-1 {
			// Like xterm, print nothing without wrapping.
			if !t.Modes.Get(mode.Wraparound) {
				return nil
			}
			t.writeEdge(right)
			wrap()
		}
		t.printCell(c, page.WideChar, set)
		s.CursorRight(1)
		t.writeCell(0, page.SpacerTail)
	default:
		// There is no room for a wide character.
		t.writeCell(0, page.Narrow)
	}

	if cur.X == right-1 {
		cur.PendingWrap = true
		return nil
	}
	s.CursorRight(1)
	return nil
}

// writeEdge writes the last cell before the limit, if the next character is too
// wide for it. A spacer head is only for the edge of the screen.
func (t *Terminal) writeEdge(right int) {
	if right < t.Cols {
		t.writeCell(0, page.Narrow)
		return
	}
	// A spacer head is only valid in a wrapped row.
	t.cursor().Row().SetWrap(true)
	t.writeCell(0, page.SpacerHead)
}

// printCluster adds a character to the cluster before it. done is false if it is
// not a part of it.
func (t *Terminal) printCluster(c uint32) (done bool, _ error) {
	s := t.Screen()
	cur := &s.Cursor
	right := t.right()

	// left is the distance to the cell of the cluster. With a pending wrap it
	// is the cell of the cursor. Without wrapping there is no pending wrap, and
	// the cursor can be before or after the last cell.
	left := 1
	if t.Modes.Get(mode.Wraparound) {
		if cur.PendingWrap {
			left = 0
		}
	} else if cur.X == right-1 && cur.Cell().Codepoint() != 0 {
		left = 0
	}
	if s.CursorCellLeft(left).Wide() == page.SpacerTail {
		left++
	}

	prev := s.CursorCellLeft(left)
	if prev.Codepoint() == 0 {
		return false, nil
	}

	// Characters without a width are added to cells without the mode, so there
	// can be more than one cluster in a cell.
	last := prev.Codepoint()
	var st unicode.BreakState
	if prev.HasGrapheme() {
		for _, cp := range cur.Page().LookupGrapheme(cur.Row(), cur.X-left) {
			unicode.IsGraphemeBreak(unicode.Lookup(last).GraphemeBreak(), unicode.Lookup(cp).GraphemeBreak(), &st)
			last = cp
		}
	}
	if unicode.IsGraphemeBreak(unicode.Lookup(last).GraphemeBreak(), unicode.Lookup(c).GraphemeBreak(), &st) {
		return false, nil
	}

	// x is the column of the cell in the row of the cursor.
	x := cur.X - left
	switch unicode.GraphemeWidthEffect(last, c) {
	case unicode.WidthIgnore:
		return true, nil

	case unicode.WidthWide:
		if prev.Wide() == page.WideChar {
			break
		}
		s.CursorLeft(left)
		if cur.X == right-1 {
			// Move it to the next row.
			if !t.Modes.Get(mode.Wraparound) {
				return true, nil
			}
			cp := prev.Codepoint()
			var cps []uint32
			if prev.HasGrapheme() {
				cps = append(cps, cur.Page().LookupGrapheme(cur.Row(), x)...)
			}
			t.writeEdge(right)
			t.printWrap()
			right = t.Region.Right + 1
			t.writeCell(cp, page.WideChar)
			if len(cps) > 0 {
				if err := s.SetGraphemes(cur.X, cps); err != nil {
					return true, err
				}
			}
			x = cur.X
		} else {
			prev.SetWide(page.WideChar)
		}

		s.CursorRight(1)
		t.writeCell(0, page.SpacerTail)
		if cur.X == right-1 {
			cur.PendingWrap = true
		} else {
			s.CursorRight(1)
		}

	case unicode.WidthNarrow:
		if prev.Wide() != page.WideChar {
			break
		}
		prev.SetWide(page.Narrow)
		if x < t.Cols-1 {
			cur.Page().Cell(cur.Row(), x+1).SetWide(page.Narrow)
		}
		// Usually this moves the cursor back. But after the cursor was restored
		// or the margins changed, it can be at the cell itself.
		cur.PendingWrap = false
		s.CursorHorizontalAbsolute(min(x+1, right-1))
	}

	s.CursorMarkDirty()
	return true, s.AppendGrapheme(x, c)
}

// printZeroWidth adds a character without a width to the cell before it.
func (t *Terminal) printZeroWidth(c uint32) error {
	if t.Modes.Get(mode.GraphemeCluster) {
		return nil
	}
	s := t.Screen()
	left := 1
	if t.Modes.Get(mode.Wraparound) && s.Cursor.PendingWrap {
		left = 0
	}
	if s.Cursor.X == 0 && left == 1 {
		return nil
	}
	if s.CursorCellLeft(left).Wide() == page.SpacerTail {
		left++
	}
	prev := s.CursorCellLeft(left)
	if !prev.HasText() {
		return nil
	}
	if (c == 0xFE0F || c == 0xFE0E) &&
		unicode.Lookup(prev.Codepoint()).GraphemeBreak() != unicode.ExtendedPictographic {
		return nil
	}
	// The source does not mark the row.
	s.CursorMarkDirty()
	return s.AppendGrapheme(s.Cursor.X-left, c)
}

// printCell writes a character of a character set to the cell of the cursor.
func (t *Terminal) printCell(c uint32, w page.Wide, set charset.Charset) {
	// Like xterm, characters above 255 are not mapped.
	if set != charset.UTF8 && set != charset.ASCII && c <= 0xFF {
		c = uint32(set.Table()[c])
	}
	t.writeCell(c, w)
}

// writeCell writes the cell of the cursor.
func (t *Terminal) writeCell(c uint32, w page.Wide) {
	s := t.Screen()
	cur := &s.Cursor
	defer s.AssertIntegrity()

	pg := cur.Page()
	row := pg.Row(cur.Pin.Y)
	row.MarkWritten()
	cell := pg.Cell(row, cur.X)

	// Characters must not be split.
	if cell.Wide() != w {
		switch cell.Wide() {
		case page.WideChar:
			if cur.X >= t.Cols-1 {
				break
			}
			s.ClearCells(pg, row, cur.X+1, cur.X+2)
			t.clearSpacerHead()
		case page.SpacerTail:
			assert(cur.X > 0)
			cell.SetWide(page.Narrow) // so that integrity checks pass
			s.ClearCells(pg, row, cur.X-1, cur.X)
			t.clearSpacerHead()
		}
	}

	if cell.HasGrapheme() {
		pg.ClearGrapheme(row, cur.X)
		pg.UpdateRowGraphemeFlag(row)
	}

	old, linked := cell.StyleID(), cell.Hyperlink()
	if old != cur.StyleID && old != 0 {
		assert(row.Styled())
		pg.Styles.Release(old)
	}
	n := page.NewCell(c)
	n.SetStyleID(cur.StyleID)
	n.SetWide(w)
	n.SetProtected(cur.Protected)
	n.SetSemanticContent(cur.SemanticContent)
	*cell = n
	if old != cur.StyleID && cur.StyleID != 0 {
		pg.Styles.Use(cur.StyleID)
		row.SetStyled(true)
	}

	if c == page.KittyPlaceholder {
		row.SetKittyVirtualPlaceholder(true)
	}

	// Setting a link also removes the old one.
	if cur.HyperlinkID > 0 {
		if err := s.CursorSetHyperlink(); err != nil {
			// The page can have been replaced.
			assert(!cur.Cell().Hyperlink())
		}
	} else if linked {
		pg.ClearHyperlink(row, cur.X)
		pg.UpdateRowHyperlinkFlag(row)
	}
}

// clearSpacerHead removes the spacer head in the row before, if the wide
// character at the start of the row of the cursor is overwritten.
func (t *Terminal) clearSpacerHead() {
	s := t.Screen()
	if s.Cursor.Y > 0 && s.Cursor.X <= 1 {
		if c := s.CursorCellEndOfPrev(); c.Wide() == page.SpacerHead {
			c.SetWide(page.Narrow)
			// Callers only mark the row of the cursor.
			if prev, ok := s.Cursor.Pin.Up(1); ok {
				prev.MarkDirty()
			}
		}
	}
}

// printWrap moves the cursor to the next row.
func (t *Terminal) printWrap() {
	s := t.Screen()
	cur := &s.Cursor

	// Only at the edge of the screen, and not at the right margin.
	wrap := cur.X == t.Cols-1
	if wrap {
		cur.Row().SetWrap(true)
	}

	// The prompt continues in the next row.
	content, clearEOL := cur.SemanticContent, cur.SemanticContentClearEOL
	t.Index()
	s.CursorHorizontalAbsolute(t.Region.Left)
	cur.SemanticContent, cur.SemanticContentClearEOL = content, clearEOL
	if content == page.SemanticPromptContent {
		cur.Row().SetSemanticPrompt(page.PromptContinuation)
	}
	if wrap {
		cur.Row().SetWrapContinuation(true)
	}
	s.AssertIntegrity()
}
