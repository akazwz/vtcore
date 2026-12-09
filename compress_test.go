package vtcore

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/point"
)

func allText(t *Terminal) string {
	var b strings.Builder
	for _, row := range t.Rows(All) {
		for _, c := range row.Cells() {
			b.WriteString(c.Text)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// Compressing the scrollback keeps what it says, and the terminal goes on as
// before; new history gives compression work again.
func TestCompressKeepsScrollback(t *testing.T) {
	o := DefaultOptions(40, 5)
	o.ScrollbackLines = -1
	vt, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3000 {
		fmt.Fprintf(vt, "\x1b[3%dmline %d\x1b[0m\r\n", i%8, i)
	}
	before := allText(vt)
	activity := vt.CompressionActivity()
	steps := 0
	for vt.CompressStep() {
		steps++
	}
	if steps == 0 {
		t.Fatal("nothing to compress in 3000 lines")
	}
	if got := allText(vt); got != before {
		t.Fatal("compressing changed the scrollback")
	}
	// Done, it stays done until there is new activity.
	done := vt.CompressionActivity()
	for vt.CompressStep() {
	}
	if vt.CompressionActivity() != done {
		t.Fatal("compressing again with nothing new changed the activity")
	}

	for i := 3000; i < 3500; i++ {
		fmt.Fprintf(vt, "line %d\r\n", i)
	}
	if vt.CompressionActivity() == activity {
		t.Fatal("new history left the activity as it was")
	}
	text := allText(vt)
	if !strings.Contains(text, "line 2999\n") || !strings.Contains(text, "line 3499\n") {
		t.Fatal("the terminal lost lines after compressing")
	}
}

// compressedHistory returns the number of compressed pages of the scrollback,
// and of all of its pages.
func compressedHistory(vt *Terminal) (compressed, pages int) {
	l := vt.terminal.Screen().Pages
	active := l.TopLeft(point.Active).Node
	for n := l.First(); n != active; n = n.Next() {
		pages++
		if n.Compressed() {
			compressed++
		}
	}
	return compressed, pages
}

// Reading the scrollback does not decompress it, and reads the same as when it
// is not compressed.
func TestReadingKeepsScrollbackCompressed(t *testing.T) {
	terminal := func() *Terminal {
		o := DefaultOptions(200, 24)
		o.ScrollbackBytes = 16 << 20
		vt, err := New(o)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 120 {
			fmt.Fprintf(vt, "\x1b]133;A\x07$ \x1b]133;B\x07ls %d\r\n\x1b]133;C\x07", i)
			fmt.Fprintf(vt, "终端 e\u0301 \x1b]8;;https://example.com/%d\x07link\x1b]8;;\x07\r\n", i)
			for j := range 8 {
				fmt.Fprintf(vt, "\x1b[3%dmline %d.%d\x1b[0m\r\n", j, i, j)
			}
			fmt.Fprintf(vt, "\x1b]133;D;0\x07")
		}
		return vt
	}
	plain, packed := terminal(), terminal()
	for packed.CompressStep() {
	}
	if compressed, pages := compressedHistory(packed); pages < 4 || compressed != pages {
		t.Fatalf("%d of %d pages of scrollback compressed", compressed, pages)
	}

	// A point in the middle of the scrollback, in the output of a command.
	middle := Point{Area: All, X: 2, Y: packed.Scrollbar().Total / 2}
	reads := []struct {
		name string
		read func(*Terminal) []byte
	}{
		{"snapshot", func(vt *Terminal) []byte {
			var b bytes.Buffer
			if err := vt.EncodeSnapshot(&b); err != nil {
				t.Fatal(err)
			}
			return b.Bytes()
		}},
		{"text", func(vt *Terminal) []byte { return []byte(vt.Text(All)) }},
		{"rows", func(vt *Terminal) []byte { return []byte(allText(vt)) }},
		{"rows read meanwhile", func(vt *Terminal) []byte {
			// While the cells of a row are read, rows of two other pages.
			var rows []Row
			for _, r := range vt.Rows(All) {
				rows = append(rows, r)
			}
			var b []byte
			for _, y := range []int{1, len(rows) / 3, len(rows) * 2 / 3} {
				for _, c := range rows[y].Cells() {
					b = append(b, rows[len(rows)/2].Text()...)
					b = append(b, rows[len(rows)/6].Text()...)
					b = append(b, c.Text...)
				}
			}
			return b
		}},
		{"selected text", func(vt *Terminal) []byte {
			vt.SelectAll()
			return []byte(vt.SelectedText(false) + vt.SelectedText(true))
		}},
		{"word", func(vt *Terminal) []byte {
			vt.SelectWord(middle, nil)
			return []byte(vt.SelectedText(false))
		}},
		{"line", func(vt *Terminal) []byte {
			vt.SelectLine(middle, SelectLineOptions{SemanticBoundary: true})
			return []byte(vt.SelectedText(false))
		}},
		{"output", func(vt *Terminal) []byte {
			vt.SelectOutput(middle)
			return []byte(vt.SelectedText(false))
		}},
		{"search", func(vt *Terminal) []byte {
			s := NewSearch("line 7.3")
			defer s.Close(vt)
			s.Run(vt)
			return fmt.Appendf(nil, "%v", s.Matches(vt, All))
		}},
		{"prompts", func(vt *Terminal) []byte {
			vt.ScrollPrompt(-100)
			defer vt.ScrollRow(vt.Scrollbar().Total)
			return fmt.Appendf(nil, "%v", vt.Scrollbar())
		}},
	}
	for _, r := range reads {
		// Each read on its own, in case one before decompressed pages.
		for packed.CompressStep() {
		}
		want, got := r.read(plain), r.read(packed)
		if !bytes.Equal(got, want) {
			t.Errorf("%s: compressed scrollback reads differently", r.name)
		}
		if compressed, pages := compressedHistory(packed); compressed != pages {
			t.Errorf("%s: decompressed %d of %d pages of scrollback", r.name, pages-compressed, pages)
		}
	}
}
