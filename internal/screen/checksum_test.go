package screen

import (
	"testing"

	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/report"
)

// The source prints with a terminal. Here it is the interpreter of the tests.

func area(t *testing.T, s *Screen, r report.ChecksumRequest, o *point.Region, x0, y0, x1, y1 int) {
	t.Helper()
	sel, ok := s.ChecksumSelection(r, o)
	expect(t, ok)
	expect(t, sel.Rectangle)
	at := func(p pagelist.Pin) point.Point { return must(s.Pages.PointFromPin(point.Active, p)) }
	expectEq(t, at(sel.Start()), point.Active.At(x0, y0))
	expectEq(t, at(sel.End()), point.Active.At(x1, y1))
}

func sum(s *Screen, r report.ChecksumRequest, f report.ChecksumFlags) uint16 {
	sel, ok := s.ChecksumSelection(r, nil)
	if !ok {
		return s.Checksum(nil, f)
	}
	return s.Checksum(&sel, f)
}

// zig: terminal/xt_checksum.zig: xt_checksum: selection defaults and clamping
func TestChecksumSelection(t *testing.T) {
	s := newTerm(t, 10, 5, 0)
	area(t, s, report.ChecksumRequest{}, nil, 0, 0, 9, 4)
	area(t, s, report.ChecksumRequest{Top: 2, Left: 3, Bottom: 99, Right: 99}, nil, 2, 1, 9, 4)
	expect(t, !okOf(s.ChecksumSelection(report.ChecksumRequest{Top: 3, Bottom: 2}, nil)))
	expect(t, !okOf(s.ChecksumSelection(report.ChecksumRequest{Left: 3, Right: 2}, nil)))
}

// zig: terminal/xt_checksum.zig: xt_checksum: selection origin mode
func TestChecksumSelectionOrigin(t *testing.T) {
	s := newTerm(t, 10, 5, 0)
	r := &point.Region{Top: 1, Bottom: 3, Left: 2, Right: 8}
	area(t, s, report.ChecksumRequest{}, r, 2, 1, 9, 4)
	area(t, s, report.ChecksumRequest{Top: 1, Left: 1, Bottom: 1, Right: 1}, r, 2, 1, 2, 1)
}

var firstRow = report.ChecksumRequest{Top: 1, Bottom: 1}

// zig: terminal/xt_checksum.zig: xt_checksum: DEC trims blanks and skips undrawn cells
func TestChecksumTrim(t *testing.T) {
	s := newTerm(t, 10, 5, 0)
	s.feed("a b")
	var want uint16 = 'a' + 'b'
	expectEq(t, sum(s, firstRow, 0), -want)
	expectEq(t, sum(s, firstRow, report.ChecksumPositive), want)

	// Untrimmed counts the space and the undrawn cells as spaces.
	expectEq(t, sum(s, firstRow, report.ChecksumPositive|report.ChecksumNoTrim), want+' '*8)

	// Undrawn cells are spaces, which are then trimmed.
	expectEq(t, sum(s, firstRow, report.ChecksumPositive|report.ChecksumUndrawn), want)
}

// zig: terminal/xt_checksum.zig: xt_checksum: DEC counts a leading space
func TestChecksumLeadingSpace(t *testing.T) {
	s := newTerm(t, 10, 5, 0)
	s.feed(" a\r\n b")
	expectEq(t, sum(s, report.ChecksumRequest{}, report.ChecksumPositive), ' '+'a'+'b')
}

// zig: terminal/xt_checksum.zig: xt_checksum: empty rectangle
func TestChecksumEmpty(t *testing.T) {
	s := newTerm(t, 10, 5, 0)
	s.feed("abc")
	expectEq(t, sum(s, report.ChecksumRequest{Left: 3, Right: 2}, 0), 0)
}

// zig: terminal/xt_checksum.zig: xt_checksum: rectangle bounds
func TestChecksumBounds(t *testing.T) {
	s := newTerm(t, 10, 5, 0)
	s.feed("abc\r\ndef\r\nghi")
	expectEq(t, sum(s, report.ChecksumRequest{Top: 2, Left: 2, Bottom: 3, Right: 3},
		report.ChecksumPositive), 'e'+'f'+'h'+'i')
}

// zig: terminal/xt_checksum.zig: xt_checksum: attributes
func TestChecksumAttributes(t *testing.T) {
	s := newTerm(t, 10, 5, 0)
	s.feed("\x1b[1;4ma\x1b[0;7;5m \x1b[0;8m\x1b[1\"qb")
	expectEq(t, sum(s, firstRow, report.ChecksumPositive),
		'a'+0x80+0x10+' '+0x20+0x40+'b'+0x08+0x04)
	expectEq(t, sum(s, firstRow, report.ChecksumPositive|report.ChecksumNoAttributes), 'a'+'b')
}

// zig: terminal/xt_checksum.zig: xt_checksum: extended attributes keep a space
func TestChecksumExtended(t *testing.T) {
	s := newTerm(t, 10, 5, 0)
	s.feed("a\x1b[3m ")
	expectEq(t, sum(s, firstRow, report.ChecksumPositive), 'a'+' ')
}

// zig: terminal/xt_checksum.zig: xt_checksum: DEC 8-bit values
func TestChecksum8Bit(t *testing.T) {
	s := newTerm(t, 10, 5, 0)
	s.feed("é€")
	expectEq(t, sum(s, firstRow, report.ChecksumPositive), 0x69+0x1B)
	expectEq(t, sum(s, firstRow, report.ChecksumPositive|report.ChecksumFull), 0xE9+0x20AC)
}

// zig: terminal/xt_checksum.zig: xt_checksum: wide characters
func TestChecksumWide(t *testing.T) {
	s := newTerm(t, 10, 5, 0)
	s.feed("橋")
	expectEq(t, sum(s, firstRow, report.ChecksumPositive), 0x1B+0x1B)
	expectEq(t, sum(s, firstRow, report.ChecksumPositive|report.ChecksumFull), 0x6A4B)
}

// zig: terminal/xt_checksum.zig: xt_checksum: combining marks
func TestChecksumCombining(t *testing.T) {
	s := newTerm(t, 10, 5, 0)
	s.feed("é")
	r := report.ChecksumRequest{Top: 1, Bottom: 1, Right: 1}
	expectEq(t, sum(s, r, report.ChecksumPositive), 'e')
	expectEq(t, sum(s, r, report.ChecksumPositive|report.ChecksumNoTrim), 'e'+0x301)
	expectEq(t, sum(s, r, report.ChecksumPositive|report.ChecksumNoTrim|report.ChecksumFull), 'e')
}

// The rest is not from Ghostty.

func TestChecksumAll8Bit(t *testing.T) {
	for cp := rune(0x20); cp < 0x120; cp++ {
		s := newTerm(t, 3, 2, 0)
		c := &s.Cursor
		cell := *c.Cell()
		cell.SetCodepoint(uint32(cp))
		*c.Cell() = cell
		want := uint16(0x1B)
		switch {
		case cp == 0x7F || cp == 0xFF:
			want = 0
		case cp < 0xFF && cp != 0xA0:
			want = uint16(cp) & 0x7F
		}
		expectEq(t, sum(s, firstRow, report.ChecksumPositive), want)
		expectEq(t, sum(s, firstRow, report.ChecksumPositive|report.ChecksumFull), uint16(cp))
	}
}

func TestChecksumOneCell(t *testing.T) {
	s := newTerm(t, 1, 1, 0)
	s.feed("x")
	expectEq(t, sum(s, report.ChecksumRequest{}, report.ChecksumPositive), 'x')
	area(t, s, report.ChecksumRequest{Top: 65535, Left: 65535}, &point.Region{Top: 9, Left: 9}, 0, 0, 0, 0)
}

func TestChecksumTrimRows(t *testing.T) {
	s := newTerm(t, 4, 3, 0)
	// The first cell is the first that is counted, also if it is not in the
	// first column, but only in the first row.
	s.feed("\x1b[2C \x1b[2;1H x\r\n ")
	expectEq(t, sum(s, report.ChecksumRequest{}, report.ChecksumPositive), ' '+'x')
	expectEq(t, sum(s, report.ChecksumRequest{Top: 2}, report.ChecksumPositive), ' '+'x')
	expectEq(t, sum(s, report.ChecksumRequest{Top: 3}, report.ChecksumPositive|report.ChecksumNoTrim), ' '*4)
	// Nothing is drawn in the first row.
	s = newTerm(t, 4, 3, 0)
	s.feed("\r\n x")
	expectEq(t, sum(s, report.ChecksumRequest{}, report.ChecksumPositive), 'x')
}

func TestChecksumExtendedAll(t *testing.T) {
	for a, kept := range map[string]bool{"2": true, "3": true, "9": true, "21": true, "53": false, "31": false} {
		s := newTerm(t, 4, 1, 0)
		s.feed("a\x1b[" + a + "m ")
		f := report.ChecksumPositive | report.ChecksumNoAttributes
		want := uint16('a')
		if kept {
			want += ' '
		}
		expectEq(t, sum(s, firstRow, f), want)
	}
}

func TestChecksumCombiningSecond(t *testing.T) {
	s := newTerm(t, 4, 1, 0)
	s.feed("xéy")
	r := report.ChecksumRequest{Left: 2, Right: 3}
	expectEq(t, sum(s, r, report.ChecksumPositive|report.ChecksumNoTrim), 'e'+0x301+'y')
}
