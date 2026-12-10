package vtcore

import (
	"fmt"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
)

// cellsText is the text of a row made of its cells, as Row.Text says.
func cellsText(r Row) string {
	var b []byte
	end := 0
	for _, c := range r.Cells() {
		if c.Width == 0 {
			continue
		}
		if c.Text == "" {
			b = append(b, ' ')
		} else {
			b = append(b, c.Text...)
			end = len(b)
		}
	}
	if r.Wrapped() {
		end = len(b)
	}
	return string(b[:end])
}

// cellsAreaText is the text of an area made of the text of its rows, as
// Terminal.Text says.
func cellsAreaText(t *Terminal, a Area) string {
	var s strings.Builder
	newlines := 0
	for _, r := range t.Rows(a) {
		if text := cellsText(r); text != "" {
			s.WriteString(strings.Repeat("\n", newlines))
			newlines = 0
			s.WriteString(text)
		}
		if !r.Wrapped() {
			newlines++
		}
	}
	return s.String()
}

// The text of rows and areas is the text of their cells, also of compressed
// scrollback: wide characters with their spacers, combining marks, blank and
// colored cells, wrapped rows with blanks at their ends, and blank rows.
func TestTextIsTheTextOfTheCells(t *testing.T) {
	o := DefaultOptions(12, 6)
	o.ScrollbackLines = -1
	vt, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = vt.Write([]byte("\x1b[?2027h"))
	lines := []string{
		"plain ascii",
		"中文宽字符测试 Hello 世界",
		"é café \U0001F469‍\U0001F4BB",
		"",
		"\x1b[41m   \x1b[0m",
		"\x1b[44m\x1b[K\x1b[0mbg erased",
		"abcdefghijk中",
		"wrapped then blanks          ",
		"\x1b[31mred\x1b[0m   \x1b[32mgreen\x1b[0m",
		"   ",
		"\x00\x01tabs\there",
		"\U0010EEEE invalid? \xff\xfe",
		"",
		"",
		"0123456789ABCDEF\x1b[A\x1b[5G\x1b[K\x1b[B",
	}
	for i := range 400 {
		fmt.Fprintf(vt, "%s\r\n", lines[i%len(lines)])
	}
	_, _ = vt.Write([]byte("last 漢字 row"))

	check := func(when string) {
		t.Helper()
		for _, a := range []Area{Active, Viewport, All, Scrollback} {
			if got, want := vt.Text(a), cellsAreaText(vt, a); got != want {
				t.Fatalf("%s: Text(%d) = %q, want %q", when, a, got, want)
			}
		}
		for y, r := range vt.Rows(All) {
			if got, want := r.Text(), cellsText(r); got != want {
				t.Fatalf("%s: row %d: Text() = %q, want %q", when, y, got, want)
			}
		}
	}
	check("resident")
	for vt.CompressStep() {
	}
	check("compressed")
}

// A row read from its page has the text of its cells, as newCell makes them,
// also a wrapped row that ends with empty cells, which the terminal does not
// make itself but a snapshot can have.
func TestRowTextOfAPage(t *testing.T) {
	pg := page.New(page.Capacity{Cols: 12, Rows: 4})
	pg.Size.Rows = 4
	for y, text := range []string{"abcd", "ab  d", "", "x"} {
		row := pg.Row(y)
		row.SetWrap(y != 3)
		cells := pg.Cells(row)
		for x, r := range text {
			cells[x] = page.NewCell(uint32(r))
		}
	}
	for y := range 4 {
		row := pg.Row(y)
		var want []byte
		end := 0
		for x, c := range pg.Cells(row) {
			cell := newCell(pg, row, x, c)
			if cell.Width == 0 {
				continue
			}
			if cell.Text == "" {
				want = append(want, ' ')
			} else {
				want = append(want, cell.Text...)
				end = len(want)
			}
		}
		got, gotEnd := appendRowText(nil, pg, row)
		if string(got[:gotEnd]) != string(want[:end]) {
			t.Errorf("row %d: text %q, want %q", y, got[:gotEnd], want[:end])
		}
		if row.Wrap() && string(got) != string(want) {
			t.Errorf("row %d is wrapped: all %q, want %q", y, got, want)
		}
	}
}

// A cell of a render state is the cell of the screen: its text, width, and
// style, also with a background without a style. AppendCell gives the same.
func TestRenderCellsAreTheCellsOfTheScreen(t *testing.T) {
	vt, err := New(DefaultOptions(16, 5))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = vt.Write([]byte("\x1b[?2027h" +
		"a\x1b[1;3;4:3mb\x1b[38;5;200;48;2;1;2;3mc\x1b[0m终é\r\n" +
		"\x1b[44m\x1b[K\x1b[0mx\x1b[48;2;9;8;7m\x1b[3X\x1b[0m\r\n" +
		"\U0001F469‍\U0001F4BB\x1b[7;9;53;58:2::5:6:7mz\x1b[0m\r\n" +
		"\x1b[2;5;8mfaint\x1b[0m"))
	rs := NewRenderState()
	rs.Update(vt)
	y := 0
	for _, row := range vt.Rows(Viewport) {
		rr := rs.Row(y)
		var buf []byte
		x := 0
		for _, want := range row.Cells() {
			want.Link, want.LinkID = "", ""
			if got := rr.Cell(x); got != want {
				t.Errorf("row %d cell %d = %+v, want %+v", y, x, got, want)
			}
			var got Cell
			start := len(buf)
			buf = rr.AppendCell(buf, x, &got)
			got.Text = string(buf[start:])
			if got != want {
				t.Errorf("row %d cell %d appended %+v, want %+v", y, x, got, want)
			}
			x++
		}
		y++
	}
	if y != 5 {
		t.Fatalf("%d rows, want 5", y)
	}
}
