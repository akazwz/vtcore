package graphics

import (
	"bytes"
	"testing"

	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// Real is a terminal of the package terminal, which the tests of this package can
// not import.
type Real interface {
	Pages() *pagelist.List
	Storage() *Storage

	// Run sets the state, runs an operation, and returns the cursor.
	Run(v View, op Op, n int) (x, y int)
	EraseHistory(bottom *point.Point)
}

// Op is an operation.
type Op uint8

const (
	OpIndex Op = iota
	OpReverseIndex
	OpScrollUp
	OpClear
	OpInsertLines
	OpDeleteLines
)

// NewReal is set by the tests of another package.
var NewReal func(cols, rows int) Real

// term is a terminal. Its state is in the fields, and it uses a real one for
// operations.
type term struct {
	storageTest
	real   Real
	size   Geometry
	x, y   int
	region point.Region
}

// newTerm returns a terminal. The size in pixels is 0.
func newTerm(t *testing.T, cols, rows int) *term {
	r := NewReal(cols, rows)
	return &term{
		storageTest: storageTest{r.Storage(), t, r.Pages()},
		real:        r,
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

func (t *term) ImageEdit(uint32, uint64) {}

func (t *term) op(op Op, n int) { t.x, t.y = t.real.Run(t.View(), op, n) }

func (t *term) Index()         { t.op(OpIndex, 0) }
func (t *term) reverseIndex()  { t.op(OpReverseIndex, 0) }
func (t *term) scrollUp(n int) { t.op(OpScrollUp, n) }
func (t *term) clear()         { t.op(OpClear, 0) }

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

// changes runs f and reports whether it changed the storage. Scrolling also makes
// it dirty.
func (t *term) changes(f func()) bool {
	dirty, generation := t.dirty, t.generation
	f()
	expect(t.t, t.dirty != dirty || t.generation == generation)
	return t.generation != generation
}

func (t *term) del(d Delete) bool {
	return t.changes(func() { t.Delete(t.View(), d) })
}
