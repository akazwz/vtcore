package graphics

import (
	"bytes"
	"testing"

	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// term is a terminal without text.
type term struct {
	storageTest
	size   Geometry
	x, y   int
	region point.Region
}

// newTerm returns a terminal. The size in pixels is 0.
func newTerm(t *testing.T, cols, rows int) *term {
	return &term{
		storageTest: storageTest{NewStorage(), t, pagelist.New(pagelist.Options{Cols: cols, Rows: rows})},
		size:        Geometry{Cols: cols, Rows: rows},
		region:      point.Region{Bottom: rows - 1, Right: cols - 1},
	}
}

func newTermPx(t *testing.T, cols, rows int, width, height uint32) *term {
	tm := newTerm(t, cols, rows)
	tm.size.Width, tm.size.Height = width, height
	return tm
}

func (t *term) View() View {
	return View{Pages: t.l, Geometry: t.size, CursorX: t.x, CursorY: t.y, Region: t.region}
}

func (t *term) Images() *Storage { return t.Storage }

func (t *term) CursorPin() pagelist.Pin { return must(t.l.Pin(point.Active.At(t.x, t.y))) }

func (t *term) SetCursorX(x int) { t.x = x }

func (t *term) Index() {
	switch {
	case t.y == t.region.Bottom:
		t.scrollUp(1)
	case t.y < t.size.Rows-1:
		t.y++
	}
}

// scrollUp scrolls the region. What happens to the pins is not always the same
// as in a terminal, but ScrollMargins restores them.
func (t *term) scrollUp(n int) {
	if t.region == (point.Region{Bottom: t.size.Rows - 1, Right: t.size.Cols - 1}) {
		for range n {
			t.l.Grow()
		}
		return
	}
	shift := t.region.Top == 0 && t.region.Left == 0 && t.region.Right == t.size.Cols-1
	m := t.ScrollMarginsBegin(t.View(), -n, shift)
	defer m.End()
	for range min(n, t.region.Bottom-t.region.Top+1) {
		if shift {
			t.l.Grow()
		} else {
			t.l.EraseRowBounded(point.Active.At(0, t.region.Top), t.region.Bottom-t.region.Top)
		}
	}
}

func (t *term) reverseIndex() {
	if t.y == t.region.Top {
		m := t.ScrollMarginsBegin(t.View(), 1, false)
		defer m.End()
	}
}

// margins sets the top and bottom margins, from 1.
func (t *term) margins(top, bottom int) { t.region.Top, t.region.Bottom = top-1, bottom-1 }

// run runs a command.
func (t *term) run(s string) (Response, bool) {
	t.t.Helper()
	c, err := ParseCommand(s)
	noErr(t.t, err)
	return Execute(t, c)
}

// ok runs commands that respond with a success, and returns the last response.
func (t *term) ok(cmds ...string) (r Response) {
	t.t.Helper()
	for _, s := range cmds {
		var ok bool
		if r, ok = t.run(s); !ok || !r.OK() {
			t.t.Fatalf("%s: %v %v", s, r, ok)
		}
	}
	return r
}

// none runs commands without a response.
func (t *term) none(cmds ...string) {
	t.t.Helper()
	for _, s := range cmds {
		if r, ok := t.run(s); ok {
			t.t.Fatalf("%s: %v", s, r)
		}
	}
}

// fails runs a command with an error.
func (t *term) fails(s, message string) Response {
	t.t.Helper()
	r, ok := t.run(s)
	if !ok || r.Message != message {
		t.t.Fatalf("%s: %v %v", s, r, ok)
	}
	return r
}

func (t *term) counts(images, placements int) {
	t.t.Helper()
	expectEq(t.t, len(t.images), images)
	expectEq(t.t, len(t.placements), placements)
}

func (t *term) placed(image, id uint32) Placement {
	t.t.Helper()
	p, ok := t.placements[external(image, id)]
	expect(t.t, ok)
	return p
}

func (t *term) where(tag point.Tag, image, id uint32) point.Point {
	t.t.Helper()
	return must(t.l.PointFromPin(tag, *t.placed(image, id).Pin))
}

func (t *term) isAt(image, id uint32, x, y int) {
	t.t.Helper()
	expectEq(t.t, t.where(point.Active, image, id), point.Active.At(x, y))
}

func (t *term) data(image uint32, want ...byte) {
	t.t.Helper()
	b, ok := t.images[image].Data.Bytes()
	expect(t.t, ok)
	if !bytes.Equal(b, want) {
		t.t.Fatalf("got %v, want %v", b, want)
	}
}

func (t *term) frame(i int, want ...byte) {
	t.t.Helper()
	pixels(t.t, t.images[1].Animation.Frames[i].Data, want...)
}

func (t *term) gap(i int, want uint32) {
	t.t.Helper()
	expectEq(t.t, t.images[1].Animation.Frames[i].Gap, want)
}

// changes runs f and reports whether it changed the storage.
func (t *term) changes(f func()) bool {
	dirty, generation := t.dirty, t.generation
	f()
	expectEq(t.t, t.dirty != dirty, t.generation != generation)
	return t.dirty != dirty
}

func (t *term) del(d Delete) bool {
	return t.changes(func() { t.Delete(t.View(), d) })
}
