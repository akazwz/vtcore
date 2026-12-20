package vtcore

import (
	"github.com/akazwz/vtcore/internal/input"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/report"
	"github.com/akazwz/vtcore/internal/terminal"
)

// Key is a physical key. The constants are in the order of Ghostty, which is
// also its value in the C API of libghostty.
type Key = input.Key

// KeyFromW3C returns the key of a W3C code, such as "KeyA" or "Digit1".
func KeyFromW3C(code string) (Key, bool) { return input.KeyFromW3C(code) }

// Mods is a set of modifier keys.
type Mods = input.Mods

// Modifiers. The side bits say that the right key of a pressed modifier is
// down; they mean nothing without the modifier.
const (
	Shift      = input.Shift
	Ctrl       = input.Ctrl
	Alt        = input.Alt
	Super      = input.Super
	CapsLock   = input.CapsLock
	NumLock    = input.NumLock
	ShiftRight = input.ShiftRight
	CtrlRight  = input.CtrlRight
	AltRight   = input.AltRight
	SuperRight = input.SuperRight
)

// KeyAction is press, release or repeat.
type KeyAction = input.Action

// Key actions. The zero value is press.
const (
	Press   = input.Press
	Release = input.Release
	Repeat  = input.Repeat
)

// KeyEvent is a key event of the window: the physical key, the modifiers, and
// the text that the system made of it.
type KeyEvent = input.KeyEvent

// Win32Key is what Windows said about a key, the Win32 of a [KeyEvent].
type Win32Key = input.Win32Key

// OptionAsAlt is which option keys of a Mac are alt rather than keys that
// compose characters.
type OptionAsAlt = input.OptionAsAlt

// Option keys. The zero value is none: option composes characters.
const (
	OptionAsAltNone  = input.OptionAsAltNone
	OptionAsAltBoth  = input.OptionAsAltBoth
	OptionAsAltLeft  = input.OptionAsAltLeft
	OptionAsAltRight = input.OptionAsAltRight
)

// Keyboard is the keyboard that key events come from. The terminal does not
// assume that it runs on the same computer.
type Keyboard struct {
	// MacOS is set for the keyboard of a Mac, on macOS or iOS: option
	// composes characters unless OptionAsAlt says otherwise, and command
	// types no text.
	MacOS       bool
	OptionAsAlt OptionAsAlt

	// Win32Input sends every key as a record of win32-input-mode, also the
	// releases, unless the program asked for Kitty's protocol. Set it if the
	// terminal is a ConPTY, whose console host reads the records. The mode 9001
	// alone does not say that the program can.
	Win32Input bool
}

// AppendKey appends what a key event sends to the program, in the protocol
// that the program asked for: legacy, xterm's modifyOtherKeys, or Kitty's.
// Many events send nothing, such as releases in most protocols.
func (t *Terminal) AppendKey(b []byte, e KeyEvent, k Keyboard) []byte {
	o := input.KeyOptionsFrom(t.terminal)
	o.MacOS, o.OptionAsAlt, o.Win32Input = k.MacOS, k.OptionAsAlt, k.Win32Input
	return input.AppendKey(b, e, o)
}

// MouseAction is press, release or motion.
type MouseAction = input.MouseAction

// Mouse actions. The zero value is press.
const (
	MousePress   = input.MousePress
	MouseRelease = input.MouseRelease
	MouseMotion  = input.MouseMotion
)

// MouseButton is a mouse button.
type MouseButton = input.MouseButton

// Buttons. The zero value is none, for motion without a button down.
// Reports can tell up to the ninth.
const (
	ButtonNone    = input.ButtonNone
	ButtonLeft    = input.ButtonLeft
	ButtonRight   = input.ButtonRight
	ButtonMiddle  = input.ButtonMiddle
	ButtonFour    = input.ButtonFour
	ButtonFive    = input.ButtonFive
	ButtonSix     = input.ButtonSix
	ButtonSeven   = input.ButtonSeven
	ButtonEight   = input.ButtonEight
	ButtonNine    = input.ButtonNine
	ButtonTen     = input.ButtonTen
	ButtonEleven  = input.ButtonEleven
	ButtonUnknown = input.ButtonUnknown
)

// MouseEvent is a mouse event of the window. Wheels are presses of buttons
// four to seven.
type MouseEvent struct {
	Action MouseAction
	Button MouseButton
	Mods   Mods
	// X and Y are the position in pixels from the top left of the surface,
	// padding included. They may be outside of it.
	X, Y float32
}

// Mouse is the mouse of a window: where the grid is, and what was reported.
// The cells are [Size.CellWidth] and [Size.CellHeight]; without them a cell
// is a pixel. One Mouse is used for all events of a terminal.
type Mouse struct {
	// Width and Height are the surface in pixels, padding included.
	Width, Height int
	// Padding is the space around the grid.
	Padding Padding

	last    input.LastCell
	pressed uint16 // buttons down
}

// Padding is space in pixels.
type Padding struct{ Top, Bottom, Left, Right int }

// AppendMouse appends what a mouse event sends to the program, in the mode
// and format that the program asked for. Most programs ask for none, and then
// nothing is sent. Motion is sent only when it moves to another cell, except
// in the pixel format. Outside of the surface only releases are sent, and
// motion while a button is down, so that dragging out of the window works.
func (t *Terminal) AppendMouse(b []byte, e MouseEvent, m *Mouse) []byte {
	if e.Button > ButtonNone && e.Button < ButtonUnknown {
		bit := uint16(1) << e.Button
		switch e.Action {
		case MousePress:
			m.pressed |= bit
		case MouseRelease:
			m.pressed &^= bit
		}
	}
	s := t.Size()
	o := input.MouseOptionsFrom(t.terminal, input.Size{
		Screen: input.PixelSize{Width: pixels(m.Width), Height: pixels(m.Height)},
		Cell:   input.PixelSize{Width: pixels(s.CellWidth), Height: pixels(s.CellHeight)},
		Padding: input.Padding{
			Top: pixels(m.Padding.Top), Bottom: pixels(m.Padding.Bottom),
			Left: pixels(m.Padding.Left), Right: pixels(m.Padding.Right),
		},
	})
	o.AnyButtonPressed = m.pressed != 0
	o.LastCell = &m.last
	return input.AppendMouse(b, input.MouseEvent{
		Action: e.Action, Button: e.Button, Mods: e.Mods, X: e.X, Y: e.Y,
	}, o)
}

// pixels is a number of pixels, negative ones 0.
func pixels(n int) uint32 { return uint32(min(max(n, 0), 1<<32-1)) }

// PasteEvent is a paste by the user from the clipboard at location when the
// program asked for paste events (mode 5522) and the clipboard can be read
// ([Events.ClipboardRead]): the program is sent, with [Events.Reply], the
// types the clipboard has (mimes, the best first) and a one-time password
// that lets it read them without the user being asked, and it reports true,
// as Ghostty's application does. Otherwise nothing is sent and it reports
// false: the text is pasted, with [Terminal.Paste].
func (t *Terminal) PasteEvent(location ClipboardLocation, mimes []string) bool {
	defer t.begin()()
	if t.handler.Effects.WritePTY == nil || t.handler.Effects.ClipboardRead == nil || !t.terminal.Modes.Get(mode.KittyPasteEvents) {
		return false
	}
	written, _ := t.handler.Paste(terminal.Paste{Location: location, MIMEs: mimes})
	return written
}

// ErrUnsafePaste means that pasted text could run commands: it has newlines
// and the program did not ask for bracketed paste, or it has the end of a
// bracketed paste. Ask the user, and paste again with allowUnsafe.
var ErrUnsafePaste = terminal.ErrUnsafePaste

// Paste sends pasted text to the program with [Events.Reply]: bracketed if the
// program asked for it, with control characters that could act replaced by
// spaces. If the error is [ErrUnsafePaste], nothing was sent. Without Reply
// nothing is sent either.
func (t *Terminal) Paste(text string, allowUnsafe bool) error {
	defer t.begin()()
	if t.handler.Effects.WritePTY == nil || text == "" {
		return nil
	}
	p := terminal.PasteText(text)
	p.AllowUnsafe = allowUnsafe
	_, err := t.handler.Paste(p)
	return err
}

// Focus tells the terminal whether the window has the focus. If it changed and
// the program asked for it, it is told with [Events.Reply].
func (t *Terminal) Focus(focused bool) {
	defer t.begin()()
	f := &t.terminal.Flags.Focused
	if *f == focused {
		return
	}
	*f = focused
	if t.handler.Effects.WritePTY == nil || !t.terminal.Modes.Get(mode.FocusEvent) {
		return
	}
	r := report.FocusLost
	if focused {
		r = report.FocusGained
	}
	t.handler.Effects.WritePTY(r.Append(nil))
}

// SetVisible tells the terminal whether it may be seen: false while its window
// is hidden, minimized or covered, as Ghostty's application does when it is
// occluded. If it changed and the program asked for it (mode 2033), it is told
// with [Events.Reply]; it can also ask (CSI ? 998 n). A terminal starts
// visible, also one decoded from a snapshot, which does not keep it.
func (t *Terminal) SetVisible(visible bool) {
	defer t.begin()()
	v := &t.terminal.Flags.Visible
	if *v == visible {
		return
	}
	*v = visible
	if t.handler.Effects.WritePTY == nil || !t.terminal.Modes.Get(mode.ReportVisibility) {
		return
	}
	r := report.NotVisible
	if visible {
		r = report.PotentiallyVisible
	}
	t.handler.Effects.WritePTY(r.Append(nil))
}
