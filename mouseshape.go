package vtcore

import "github.com/akazwz/vtcore/internal/mouse"

// MouseShape is a shape of the mouse pointer over the terminal, which programs
// choose with OSC 22. The numbers are stable: they are Ghostty's, also in its
// C APIs (ghostty_action_mouse_shape_e, GhosttyMouseShape), and a client may
// render a shape by its number.
type MouseShape uint8

// Shapes, the ones of CSS.
const (
	MouseShapeDefault      = MouseShape(mouse.Default)
	MouseShapeContextMenu  = MouseShape(mouse.ContextMenu)
	MouseShapeHelp         = MouseShape(mouse.Help)
	MouseShapePointer      = MouseShape(mouse.Pointer)
	MouseShapeProgress     = MouseShape(mouse.Progress)
	MouseShapeWait         = MouseShape(mouse.Wait)
	MouseShapeCell         = MouseShape(mouse.Cell)
	MouseShapeCrosshair    = MouseShape(mouse.Crosshair)
	MouseShapeText         = MouseShape(mouse.Text)
	MouseShapeVerticalText = MouseShape(mouse.VerticalText)
	MouseShapeAlias        = MouseShape(mouse.Alias)
	MouseShapeCopy         = MouseShape(mouse.Copy)
	MouseShapeMove         = MouseShape(mouse.Move)
	MouseShapeNoDrop       = MouseShape(mouse.NoDrop)
	MouseShapeNotAllowed   = MouseShape(mouse.NotAllowed)
	MouseShapeGrab         = MouseShape(mouse.Grab)
	MouseShapeGrabbing     = MouseShape(mouse.Grabbing)
	MouseShapeAllScroll    = MouseShape(mouse.AllScroll)
	MouseShapeColResize    = MouseShape(mouse.ColResize)
	MouseShapeRowResize    = MouseShape(mouse.RowResize)
	MouseShapeNResize      = MouseShape(mouse.NResize)
	MouseShapeEResize      = MouseShape(mouse.EResize)
	MouseShapeSResize      = MouseShape(mouse.SResize)
	MouseShapeWResize      = MouseShape(mouse.WResize)
	MouseShapeNEResize     = MouseShape(mouse.NEResize)
	MouseShapeNWResize     = MouseShape(mouse.NWResize)
	MouseShapeSEResize     = MouseShape(mouse.SEResize)
	MouseShapeSWResize     = MouseShape(mouse.SWResize)
	MouseShapeEWResize     = MouseShape(mouse.EWResize)
	MouseShapeNSResize     = MouseShape(mouse.NSResize)
	MouseShapeNESWResize   = MouseShape(mouse.NESWResize)
	MouseShapeNWSEResize   = MouseShape(mouse.NWSEResize)
	MouseShapeZoomIn       = MouseShape(mouse.ZoomIn)
	MouseShapeZoomOut      = MouseShape(mouse.ZoomOut)
)

var mouseShapeNames = [...]string{
	"default", "context-menu", "help", "pointer", "progress", "wait", "cell",
	"crosshair", "text", "vertical-text", "alias", "copy", "move", "no-drop",
	"not-allowed", "grab", "grabbing", "all-scroll", "col-resize", "row-resize",
	"n-resize", "e-resize", "s-resize", "w-resize", "ne-resize", "nw-resize",
	"se-resize", "sw-resize", "ew-resize", "ns-resize", "nesw-resize",
	"nwse-resize", "zoom-in", "zoom-out",
}

// String returns the name of the shape in CSS, which is also its name in
// OSC 22, such as "default", "text" or "ew-resize". It is empty for a number
// that is no shape.
func (s MouseShape) String() string {
	if int(s) < len(mouseShapeNames) {
		return mouseShapeNames[s]
	}
	return ""
}

// MouseShape returns the shape of the mouse pointer that the program chose,
// the text cursor if it chose none. As in Ghostty's application, OSC 22
// without a name is the arrow while the program reports the mouse and the
// text cursor otherwise, and a full reset is the text cursor. A snapshot keeps
// it.
func (t *Terminal) MouseShape() MouseShape { return MouseShape(t.terminal.MouseShape) }
