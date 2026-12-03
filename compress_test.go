package vtcore

import (
	"fmt"
	"strings"
	"testing"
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
