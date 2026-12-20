package vtcore

import (
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/mouse"
)

// The numbers are the internal ones, which are those of Ghostty, and each name
// is the one OSC 22 takes for it.
func TestMouseShapeNames(t *testing.T) {
	for i := range len(mouseShapeNames) {
		s := MouseShape(i)
		got, ok := mouse.ParseShape(s.String())
		eq(t, ok, true)
		eq(t, got, mouse.Shape(i))
	}
	eq(t, len(mouseShapeNames), int(mouse.ZoomOut)+1)
	eq(t, MouseShape(len(mouseShapeNames)).String(), "")
	eq(t, MouseShapeText, MouseShape(8))
	eq(t, MouseShapeEWResize.String(), "ew-resize")
	eq(t, MouseShapeZoomOut, MouseShape(33))
}

// OSC 22 without a name and a full reset restore the shape as Ghostty's
// application does: the arrow while the program reports the mouse, else the
// text cursor; a reset is the text cursor.
func TestMouseShape(t *testing.T) {
	tm := open(t, 80, 24)
	eq(t, tm.MouseShape(), MouseShapeText)
	write(t, tm, "\x1b]22;pointer\x1b\\")
	eq(t, tm.MouseShape(), MouseShapePointer)
	write(t, tm, "\x1b]22;unknown\x07")
	eq(t, tm.MouseShape(), MouseShapePointer)
	write(t, tm, "\x1b]22;\x1b\\")
	eq(t, tm.MouseShape(), MouseShapeText)

	write(t, tm, "\x1b[?1000h\x1b]22;wait\x07")
	eq(t, tm.MouseShape(), MouseShapeWait)
	write(t, tm, "\x1b]22;\x07")
	eq(t, tm.MouseShape(), MouseShapeDefault)
	write(t, tm, "\x1b[?1000l\x1b]22;\x07")
	eq(t, tm.MouseShape(), MouseShapeText)

	write(t, tm, "\x1b]22;grab\x07\x1bc")
	eq(t, tm.MouseShape(), MouseShapeText)

	// A snapshot keeps it.
	write(t, tm, "\x1b]22;left_side\x07")
	eq(t, tm.MouseShape(), MouseShapeWResize)
	var snap strings.Builder
	eq(t, tm.EncodeSnapshot(&snap), nil)
	restored, err := DecodeSnapshot(strings.NewReader(snap.String()), DefaultSnapshotDecodeOptions())
	eq(t, err, nil)
	eq(t, restored.MouseShape(), MouseShapeWResize)
}
