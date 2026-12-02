package input

import (
	"strconv"
	"testing"

	"github.com/akazwz/vtcore/internal/mouse"
)

func testSize() Size {
	return Size{Screen: PixelSize{1000, 1000}, Cell: PixelSize{1, 1}}
}

var mouseActions = []MouseAction{MousePress, MouseRelease, MouseMotion}

// zig: input/mouse_encode.zig: shouldReport: none mode never reports
// zig: input/mouse_encode.zig: shouldReport: x10 reports only left/middle/right press
// zig: input/mouse_encode.zig: shouldReport: normal reports press and release but not motion
// zig: input/mouse_encode.zig: shouldReport: button mode requires a button
// zig: input/mouse_encode.zig: shouldReport: any mode reports everything
func TestShouldReport(t *testing.T) {
	report := func(ev mouse.Event, b MouseButton, a MouseAction) bool {
		return shouldReport(MouseEvent{Button: b, Action: a}, MouseOptions{Event: ev, Size: testSize()})
	}
	for _, a := range mouseActions {
		if report(mouse.EventNone, ButtonLeft, a) {
			t.Errorf("none %d", a)
		}
	}

	for _, b := range []MouseButton{ButtonLeft, ButtonMiddle, ButtonRight} {
		if !report(mouse.EventX10, b, MousePress) {
			t.Errorf("x10 press %d", b)
		}
	}
	if report(mouse.EventX10, ButtonLeft, MouseRelease) || report(mouse.EventX10, ButtonLeft, MouseMotion) ||
		report(mouse.EventX10, ButtonFour, MousePress) || report(mouse.EventX10, ButtonNone, MousePress) {
		t.Error("x10")
	}

	if !report(mouse.EventNormal, ButtonLeft, MousePress) || !report(mouse.EventNormal, ButtonLeft, MouseRelease) ||
		report(mouse.EventNormal, ButtonLeft, MouseMotion) {
		t.Error("normal")
	}

	for _, a := range mouseActions {
		if !report(mouse.EventButton, ButtonLeft, a) || report(mouse.EventButton, ButtonNone, a) {
			t.Errorf("button %d", a)
		}
		if !report(mouse.EventAny, ButtonLeft, a) {
			t.Errorf("any %d", a)
		}
	}
	if !report(mouse.EventAny, ButtonNone, MouseMotion) {
		t.Error("any motion without button")
	}
}

// zig: input/mouse_encode.zig: x10 press left
// zig: input/mouse_encode.zig: x10 ignores release
// zig: input/mouse_encode.zig: normal ignores motion
// zig: input/mouse_encode.zig: button mode requires button
// zig: input/mouse_encode.zig: sgr release keeps button identity
// zig: input/mouse_encode.zig: sgr motion with no button
// zig: input/mouse_encode.zig: urxvt with modifiers
// zig: input/mouse_encode.zig: utf8 encodes extended mouse buttons
// zig: input/mouse_encode.zig: x10 coordinate limit
// zig: input/mouse_encode.zig: urxvt release uses legacy button 3 encoding
// zig: input/mouse_encode.zig: unsupported button is ignored
// zig: input/mouse_encode.zig: sgr pixels uses terminal-space cursor coordinates
// zig: input/mouse_encode.zig: sgr pixels release keeps button identity
// zig: input/mouse_encode.zig: position exactly at viewport boundary is encoded in final cell
// zig: input/mouse_encode.zig: outside viewport motion with no pressed button is ignored
// zig: input/mouse_encode.zig: outside viewport motion with pressed button is reported
func TestEncodeMouse(t *testing.T) {
	small := Size{Screen: PixelSize{10, 10}, Cell: PixelSize{2, 2}}
	for i, c := range []struct {
		e      MouseEvent
		o      MouseOptions
		noLast bool
		want   string
	}{
		{
			MouseEvent{Button: ButtonLeft, Action: MousePress, Mods: Shift | Alt | Ctrl},
			MouseOptions{Event: mouse.EventX10, Format: mouse.FormatX10}, false,
			"\x1b[M\x20\x21\x21",
		},
		{
			MouseEvent{Button: ButtonLeft, Action: MouseRelease},
			MouseOptions{Event: mouse.EventX10, Format: mouse.FormatX10}, false, "",
		},
		{
			MouseEvent{Button: ButtonLeft, Action: MouseMotion},
			MouseOptions{Event: mouse.EventNormal, Format: mouse.FormatSGR}, false, "",
		},
		{
			MouseEvent{Button: ButtonNone, Action: MouseMotion},
			MouseOptions{Event: mouse.EventButton, Format: mouse.FormatSGR}, false, "",
		},
		{
			MouseEvent{Button: ButtonRight, Action: MouseRelease, X: 4, Y: 5},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatSGR}, false, "\x1b[<2;5;6m",
		},
		{
			MouseEvent{Button: ButtonNone, Action: MouseMotion, X: 1, Y: 2},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatSGR}, false, "\x1b[<35;2;3M",
		},
		{
			MouseEvent{Button: ButtonLeft, Action: MousePress, Mods: Shift | Alt | Ctrl, X: 2, Y: 3},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatURXVT}, false, "\x1b[60;3;4M",
		},
		{
			MouseEvent{Button: ButtonEight, Action: MousePress, X: 2, Y: 3},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatUTF8}, true, "\x1b[M #$",
		},
		{
			MouseEvent{Button: ButtonLeft, Action: MousePress, X: 223},
			MouseOptions{Event: mouse.EventX10, Format: mouse.FormatX10}, false, "",
		},
		{
			MouseEvent{Button: ButtonRight, Action: MouseRelease, X: 2, Y: 3},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatURXVT}, false, "\x1b[35;3;4M",
		},
		{
			MouseEvent{Button: ButtonTen, Action: MousePress, X: 1, Y: 1},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatSGR}, false, "",
		},
		{
			MouseEvent{Button: ButtonLeft, Action: MousePress, X: 10, Y: 20},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatSGRPixels}, false, "\x1b[<0;10;20M",
		},
		{
			MouseEvent{Button: ButtonRight, Action: MouseRelease, X: 10, Y: 20},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatSGRPixels}, false, "\x1b[<2;10;20m",
		},
		{
			MouseEvent{Button: ButtonLeft, Action: MousePress, X: 10, Y: 10},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatSGR, Size: small}, false, "\x1b[<0;5;5M",
		},
		{
			MouseEvent{Button: ButtonLeft, Action: MouseMotion, X: -1, Y: -1},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatSGR}, false, "",
		},
		{
			MouseEvent{Button: ButtonLeft, Action: MouseMotion, X: -1, Y: -1},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatSGR, AnyButtonPressed: true}, false,
			"\x1b[<32;1;1M",
		},
	} {
		if c.o.Size == (Size{}) {
			c.o.Size = testSize()
		}
		if !c.noLast {
			c.o.LastCell = new(LastCell)
		}
		if got := string(AppendMouse(nil, c.e, c.o)); got != c.want {
			t.Errorf("%d: got %q, want %q", i, got, c.want)
		}
	}
}

// zig: input/mouse_encode.zig: utf8 encodes large coordinates
func TestEncodeMouseUTF8Large(t *testing.T) {
	got := AppendMouse(nil, MouseEvent{Button: ButtonLeft, Action: MousePress, X: 300, Y: 400},
		MouseOptions{Event: mouse.EventAny, Format: mouse.FormatUTF8, Size: testSize(), LastCell: new(LastCell)})
	if want := "\x1b[M\x20" + string(rune(333)) + string(rune(433)); string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// zig: input/mouse_encode.zig: sgr wheel button mappings
func TestEncodeMouseWheel(t *testing.T) {
	for _, c := range []struct {
		b    MouseButton
		code int
	}{{ButtonFour, 64}, {ButtonFive, 65}, {ButtonSix, 66}, {ButtonSeven, 67}} {
		got := AppendMouse(nil, MouseEvent{Button: c.b, Action: MousePress},
			MouseOptions{Event: mouse.EventAny, Format: mouse.FormatSGR, Size: testSize(), LastCell: new(LastCell)})
		if want := "\x1b[<" + strconv.Itoa(c.code) + ";1;1M"; string(got) != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// zig: input/mouse_encode.zig: motion is deduped by last cell except sgr pixels
func TestEncodeMouseDedup(t *testing.T) {
	var last LastCell
	e := MouseEvent{Button: ButtonLeft, Action: MouseMotion, X: 5, Y: 6}
	o := MouseOptions{Event: mouse.EventAny, Format: mouse.FormatSGR, Size: testSize(), LastCell: &last}
	if len(AppendMouse(nil, e, o)) == 0 {
		t.Error("first motion")
	}
	if got := AppendMouse(nil, e, o); len(got) != 0 {
		t.Errorf("same cell: %q", got)
	}
	o.Format = mouse.FormatSGRPixels
	if len(AppendMouse(nil, e, o)) == 0 {
		t.Error("pixels")
	}
}
