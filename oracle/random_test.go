package oracle

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/akazwz/vtcore"
)

// randomTokens are what TestRandom writes: every kind of character and most
// control sequences, also incomplete and invalid ones. The ones that ask for
// the size in pixels are missing, because the official library has no callback
// for it here.
var randomTokens = []string{
	"a", "Z9", " ", "hello world ", "中", "日本", "🙂", "👨‍👩‍👧", "e\u0301", "❤\ufe0f", "❤\ufe0e", "🇺🇸", "\u200d", "한", "\u0600",
	"\r\n", "\r\n", "\n", "\r", "\t", "\b", "\x0b", "\x0c", "\x0e", "\x0f", "\x1b(0", "\x1b(B", "\x1b)0", "\x1bn", "\x1bN",
	"\x1bM", "\x1bD", "\x1bE", "\x1b[A", "\x1b[3B", "\x1b[C", "\x1b[2D", "\x1b[E", "\x1b[F", "\x1b[3G", "\x1b[2d", "\x1b[2a", "\x1b[2e",
	"\x1b[H", "\x1b[3;5H", "\x1b[99;99H", "\x1b[J", "\x1b[1J", "\x1b[2J", "\x1b[3J", "\x1b[22J", "\x1b[?J", "\x1b[?2J", "\x1b[K", "\x1b[1K", "\x1b[2K", "\x1b[?K",
	"\x1b[3X", "\x1b[3b", "\x1b[L", "\x1b[2M", "\x1b[2@", "\x1b[2P", "\x1b[S", "\x1b[2T", "\x1b[I", "\x1b[Z", "\x1bH", "\x1b[g", "\x1b[3g", "\x1b[?5W",
	"\x1b[m", "\x1b[1;31m", "\x1b[3;38;5;200;48;2;12;34;56m", "\x1b[4:3m", "\x1b[58:5:42m", "\x1b[7;9;53m", "\x1b[44m", "\x1b[8m", "\x1b[1\"q", "\x1b[0\"q", "\x1bV", "\x1bW",
	"\x1b[2;5r", "\x1b[r", "\x1b[?69h\x1b[2;10s", "\x1b[?69l", "\x1b[?6h", "\x1b[?6l", "\x1b[?5h", "\x1b[?5l", "\x1b[?45h", "\x1b[?45l", "\x1b[?1045h",
	"\x1b[2 q", "\x1b[5 q", "\x1b[0 q", "\x1b7", "\x1b8", "\x1b[s", "\x1b[u", "\x1b[!p", "\x1b#8", "\x1b[?7l", "\x1b[?7h", "\x1b[?7h", "\x1b[4h", "\x1b[4l", "\x1b[20h", "\x1b[20l",
	"\x1b[?47h", "\x1b[?47l", "\x1b[?1047h", "\x1b[?1047l", "\x1b[?1049h", "\x1b[?1049l", "\x1b[?1049l", "\x1b[?2027h", "\x1b[?2027l", "\x1b[?1000h", "\x1b[?1006h", "\x1b[?66h",
	"\x1b[?6s", "\x1b[?6r", "\x1b[?2004h", "\x1b[?25l", "\x1b[?25h", "\x1b[?40h\x1b[?3h", "\x1b[?3l",
	"\x1b]2;t\x07", "\x1b]8;id=x;https://example.com\x1b\\li", "\x1b]8;;http://b\x07nk", "\x1b]8;;\x1b\\", "\x1b]4;1;#102030\x07", "\x1b]104\x07", "\x1b]10;?\x07", "\x1b]4;1;?\x07",
	"\x1b[6n", "\x1b[c", "\x1b[?u", "\x1b[>5u", "\x1b[<u", "\x1b[=3;1u", "\x1b[>4;2m", "\x1bP$qm\x1b\\", "\x1bP$qr\x1b\\", "\x1bP+q544e\x1b\\", "\x1b[?7$p", "\x1b[1;1;1;1;5;5*y", "\x1b[21t", "\x1b[22t", "\x1b[23t",
	"\x1b]133;A;redraw=0\x07", "\x1b]133;B\x07", "\x1b]133;C\x07", "\x1b]133;D;1\x07", "\xc2", "\xf0\x9f", "\x18", "\x1b[1;2", "\x9b", "\x1b]", "\x1bc\x1b]133;A;redraw=0\x07",
}

// protections start and end protected cells. With clusters the official library
// can erase half of a wide character, see TestSelectiveEraseOfWideCluster.
var protections = []string{"\x1b[1\"q", "\x1bV"}

const clusters = "\x1b[?2027h"

// TestRandom writes random input to both libraries and compares them after each
// step, and at the end the history with its styles and links.
//
// It uses the same seeds each time. VTCORE_RANDOM_SECONDS runs it for a time
// instead, from the seed VTCORE_RANDOM_SEED.
func TestRandom(t *testing.T) {
	seed, _ := strconv.ParseUint(os.Getenv("VTCORE_RANDOM_SEED"), 10, 64)
	seconds, _ := strconv.Atoi(os.Getenv("VTCORE_RANDOM_SECONDS"))
	start, n := time.Now(), 0
	for ; n < 300 || time.Since(start) < time.Duration(seconds)*time.Second; n++ {
		if !t.Run(fmt.Sprint(seed), func(t *testing.T) { testRandom(t, seed) }) {
			break
		}
		seed++
	}
	t.Logf("%d seeds", n)
}

func testRandom(t *testing.T, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 99))
	without := protections
	if rng.IntN(2) == 0 {
		without = []string{clusters}
	}
	size := func() (int, int) { return 2 + rng.IntN(60), 1 + rng.IntN(20) }
	p := newPair(t, 80, 24)
	p.resize(size())

	var log bytes.Buffer
	defer func() {
		if t.Failed() {
			t.Logf("input:%s", log.String())
		}
	}()
	compare := func(label string) {
		// Pages have another size there, so history is removed at other times.
		if p.goTerm.Scrollbar() != p.cTerm.Scrollbar() && runtime.GOOS == "darwin" {
			t.Skip("the libraries kept another number of rows")
		}
		p.assertEqual(label, true)
	}
	for step := range 12 {
		var b bytes.Buffer
		for range 1 + rng.IntN(60) {
			if tok := randomTokens[rng.IntN(len(randomTokens))]; !slices.Contains(without, tok) {
				b.WriteString(tok)
			}
		}
		fmt.Fprintf(&log, "\n%q", b.String())
		p.writeChunked(b.Bytes(), rng)
		compare(fmt.Sprintf("step %d", step))
		if rng.IntN(3) == 0 {
			c, r := size()
			fmt.Fprintf(&log, "\nresize %d %d", c, r)
			p.resize(c, r)
			compare(fmt.Sprintf("step %d, resize", step))
		}
	}

	// End an incomplete sequence, and compare the snapshots. Restoring one
	// drops the pages above the limit, so only the rows from the end can be
	// compared if the pages have another size.
	p.write([]byte("\x18"))
	var gs bytes.Buffer
	if err := p.goTerm.EncodeSnapshot(&gs); err != nil {
		t.Fatal(err)
	}
	cs, err := p.cTerm.EncodeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	got, want := snapshotCells(t, gs.Bytes()), snapshotCells(t, cs)
	if len(got) != len(want) && runtime.GOOS != "darwin" {
		t.Fatalf("%d rows, official %d", len(got), len(want))
	}
	for i := 1; i <= min(len(got), len(want)); i++ {
		if g, w := got[len(got)-i], want[len(want)-i]; !slices.Equal(g, w) {
			t.Fatalf("row %d from the end:\n%+v\nofficial\n%+v", i, g, w)
		}
	}
}

func snapshotCells(t *testing.T, b []byte) [][]vtcore.Cell {
	t.Helper()
	tm, err := vtcore.DecodeSnapshot(bytes.NewReader(b), vtcore.DefaultSnapshotDecodeOptions())
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]vtcore.Cell
	for _, r := range tm.Rows(vtcore.All) {
		var cells []vtcore.Cell
		for _, c := range r.Cells() {
			cells = append(cells, c)
		}
		rows = append(rows, cells)
	}
	return rows
}

// A cluster can make a character wide after the protection changed. The
// official library erases only one of its cells then. If this fails, that was
// fixed: remove the difference.
func TestSelectiveEraseOfWideCluster(t *testing.T) {
	for _, in := range []string{
		"\x1b[?2027h\u0600\x1bV❤\ufe0f\x1b[?J",
		"\x1b[?2027h\u0600\x1bV日本\x1b[?2J",
		"\x1b[?2027h\x1bV\u0600\x1bW한\x1b[J",
	} {
		p := newPair(t, 2, 2)
		p.write([]byte(in))
		if err := p.goTerm.EncodeSnapshot(&bytes.Buffer{}); err != nil {
			t.Errorf("%q: %v", in, err)
		}
		if _, err := p.cTerm.EncodeSnapshot(); err == nil {
			t.Errorf("%q: the official library has a valid screen", in)
		}
	}
}
