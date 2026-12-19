package screen

import (
	"testing"

	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// imageTerm runs commands of images on a screen.
type imageTerm struct{ *Screen }

func (t imageTerm) View() graphics.View {
	cols, rows := t.Pages.Cols(), t.Pages.Rows()
	return graphics.View{
		Pages: t.Pages, Geometry: graphics.Geometry{Cols: cols, Rows: rows},
		CursorX: t.Cursor.X, CursorY: t.Cursor.Y,
		Region: point.Region{Bottom: rows - 1, Right: cols - 1},
	}
}

func (t imageTerm) Images() *graphics.Storage { return t.KittyImages }
func (t imageTerm) CursorPin() pagelist.Pin   { return *t.Cursor.Pin }
func (t imageTerm) Index()                    { t.cursorDownOrScroll() }
func (t imageTerm) SetCursorX(x int)          { t.CursorHorizontalAbsolute(x) }
func (t imageTerm) ImageEdit(uint32)          {}

// The source resets a terminal. It resets its screen like here.
//
// zig: terminal/kitty/graphics_exec.zig: kittygfx placements created after a full reset are retained
func TestPlacementsAfterReset(t *testing.T) {
	s := newScreen(t, 80, 24, 0)
	s.Reset()
	for _, in := range []string{
		"a=t,f=24,s=1,v=1,i=1;AAAA", "a=p,i=1,p=1,C=1", "a=p,i=1,p=2,C=1", "a=p,i=1,p=3,P=1,Q=2",
	} {
		c, err := graphics.ParseCommand(in)
		noErr(t, err)
		r, ok := graphics.Execute(imageTerm{s}, c)
		expect(t, ok && r.OK())
	}
	expectEq(t, len(s.KittyImages.Placements()), 3)
}
