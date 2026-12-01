package graphics_test

import (
	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/terminal"
)

type real struct{ *terminal.Terminal }

func init() {
	graphics.NewReal = func(cols, rows int) graphics.Real {
		o := terminal.DefaultOptions(cols, rows)
		o.MaxScrollbackBytes = nil
		limit := graphics.NewStorage().Limit()
		o.KittyImageLimit = &limit
		t, err := terminal.New(o)
		if err != nil {
			panic(err)
		}
		return real{t}
	}
}

func (r real) Pages() *pagelist.List      { return r.Screen().Pages }
func (r real) Storage() *graphics.Storage { return r.Screen().KittyImages }

func (r real) EraseHistory(bottom *point.Point) { r.Screen().EraseHistory(bottom) }

func (r real) Run(v graphics.View, op graphics.Op, n int) (x, y int) {
	r.WidthPx, r.HeightPx = v.Width, v.Height
	r.Region = v.Region
	s := r.Screen()
	s.CursorAbsolute(v.CursorX, v.CursorY)
	switch op {
	case graphics.OpIndex:
		r.Index()
	case graphics.OpReverseIndex:
		r.ReverseIndex()
	case graphics.OpScrollUp:
		r.ScrollUp(n)
	case graphics.OpClear:
		r.EraseDisplay(ansi.EraseDisplayComplete, false)
	case graphics.OpInsertLines:
		r.InsertLines(n)
	case graphics.OpDeleteLines:
		r.DeleteLines(n)
	}
	return s.Cursor.X, s.Cursor.Y
}
