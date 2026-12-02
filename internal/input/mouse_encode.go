// Ported from Ghostty src/input/mouse_encode.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package input

import (
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/akazwz/vtcore/internal/mouse"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/terminal"
)

// MouseOptions are the state of the terminal and of the window that change
// how mouse events are encoded.
type MouseOptions struct {
	Event  mouse.Event  // which events are reported
	Format mouse.Format // how they are reported

	// Size converts positions on the surface to cells, and to pixels of
	// the terminal for SGR pixels, and tells whether a position is outside.
	Size Size

	// AnyButtonPressed is set if a button is down, counting the event being
	// encoded. Motion outside of the surface is only reported then, if the
	// mode reports motion.
	AnyButtonPressed bool

	// LastCell is the cell of the last report, so that motion is reported
	// only when the cell changes. nil does not track it.
	LastCell *LastCell
}

// LastCell is the last reported cell. The zero value is none yet.
type LastCell struct {
	Cell point.Coordinate
	Set  bool
}

// MouseOptionsFrom are the options of the state of t and of the size.
// AnyButtonPressed and LastCell are left to the caller.
func MouseOptionsFrom(t *terminal.Terminal, size Size) MouseOptions {
	return MouseOptions{Event: t.Flags.MouseEvent, Format: t.Flags.MouseFormat, Size: size}
}

// MouseEvent is a mouse event to encode.
type MouseEvent struct {
	Action MouseAction
	// Button is the button of the event. It is ButtonNone for motion with
	// no button down.
	Button MouseButton
	Mods   Mods
	// X and Y are the position on the surface in pixels, (0, 0) at the top
	// left, padding included. They may be negative or beyond the surface.
	X, Y float32
}

// AppendMouse appends the report of the event to the program, if it is
// reported.
func AppendMouse(b []byte, e MouseEvent, o MouseOptions) []byte {
	if !shouldReport(e, o) {
		return b
	}

	// Outside of the surface, only releases are always reported. Others only
	// in a mode with motion and with a button down, so that a program sees
	// a click dragged out of the surface.
	if e.Action != MouseRelease && outside(e, o.Size) &&
		(!o.Event.SendsMotion() || !o.AnyButtonPressed) {
		return b
	}

	cell := o.Size.toGrid(float64(e.X), float64(e.Y))

	// Motion is reported only when the cell changes, unless in pixels.
	if e.Action == MouseMotion && o.Format != mouse.FormatSGRPixels &&
		o.LastCell != nil && o.LastCell.Set && o.LastCell.Cell == cell {
		return b
	}
	if o.LastCell != nil {
		*o.LastCell = LastCell{Cell: cell, Set: true}
	}

	code, ok := buttonCode(e, o)
	if !ok {
		return b
	}

	// The protocols count from 1.
	switch o.Format {
	case mouse.FormatX10:
		// X10 can only encode up to 223.
		if cell.X > 222 || cell.Y > 222 {
			return b
		}
		return append(b, '\x1b', '[', 'M', 32+code, byte(32+cell.X+1), byte(32+cell.Y+1))
	case mouse.FormatUTF8:
		b = append(b, "\x1b[M"...)
		b = utf8.AppendRune(b, rune(32+int(code)))
		b = utf8.AppendRune(b, rune(cell.X+33))
		return utf8.AppendRune(b, rune(cell.Y+33))
	case mouse.FormatSGR:
		return appendSGRMouse(b, code, cell.X+1, cell.Y+1, e.Action)
	case mouse.FormatURXVT:
		b = append(b, "\x1b["...)
		b = strconv.AppendInt(b, 32+int64(code), 10)
		b = append(b, ';')
		b = strconv.AppendInt(b, int64(cell.X+1), 10)
		b = append(b, ';')
		b = strconv.AppendInt(b, int64(cell.Y+1), 10)
		return append(b, 'M')
	case mouse.FormatSGRPixels:
		x, y := o.Size.toTerminal(float64(e.X), float64(e.Y))
		return appendSGRMouse(b, code, roundPixel(x), roundPixel(y), e.Action)
	}
	return b
}

func appendSGRMouse(b []byte, code byte, x, y int, a MouseAction) []byte {
	b = append(b, "\x1b[<"...)
	b = strconv.AppendInt(b, int64(code), 10)
	b = append(b, ';')
	b = strconv.AppendInt(b, int64(x), 10)
	b = append(b, ';')
	b = strconv.AppendInt(b, int64(y), 10)
	if a == MouseRelease {
		return append(b, 'm')
	}
	return append(b, 'M')
}

// roundPixel rounds half away from zero to a 32-bit integer. The source
// crashes outside of 32 bits; here it is clamped.
func roundPixel(v float64) int {
	v = math.Round(v)
	switch {
	case v != v:
		return 0
	case v <= math.MinInt32:
		return math.MinInt32
	case v >= math.MaxInt32:
		return math.MaxInt32
	}
	return int(v)
}

// shouldReport reports whether the mode reports the event.
func shouldReport(e MouseEvent, o MouseOptions) bool {
	switch o.Event {
	case mouse.EventX10:
		// Presses of left, middle and right.
		return e.Action == MousePress &&
			(e.Button == ButtonLeft || e.Button == ButtonMiddle || e.Button == ButtonRight)
	case mouse.EventNormal:
		return e.Action != MouseMotion
	case mouse.EventButton:
		// Motion needs a button.
		return e.Button != ButtonNone
	case mouse.EventAny:
		return true
	}
	return false
}

// buttonCode is the button parameter of the report; false if the button can
// not be reported.
func buttonCode(e MouseEvent, o MouseOptions) (byte, bool) {
	var code byte
	switch {
	case e.Button == ButtonNone:
		// Motion with no button.
		code = 3
	case e.Action == MouseRelease && o.Format != mouse.FormatSGR && o.Format != mouse.FormatSGRPixels:
		// Legacy formats report every release as button 3.
		code = 3
	default:
		switch e.Button {
		case ButtonLeft:
			code = 0
		case ButtonMiddle:
			code = 1
		case ButtonRight:
			code = 2
		case ButtonFour:
			code = 64
		case ButtonFive:
			code = 65
		case ButtonSix:
			code = 66
		case ButtonSeven:
			code = 67
		case ButtonEight:
			code = 128
		case ButtonNine:
			code = 129
		default:
			return 0, false
		}
	}

	// X10 has no modifiers.
	if o.Event != mouse.EventX10 {
		if e.Mods&Shift != 0 {
			code += 4
		}
		if e.Mods&Alt != 0 {
			code += 8
		}
		if e.Mods&Ctrl != 0 {
			code += 16
		}
	}
	if e.Action == MouseMotion {
		code += 32
	}
	return code, true
}

// outside reports whether the position is outside of the surface.
func outside(e MouseEvent, s Size) bool {
	return e.X < 0 || e.Y < 0 || e.X > float32(s.Screen.Width) || e.Y > float32(s.Screen.Height)
}
