// Ported from Ghostty src/terminal/Terminal.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package terminal has the state of a terminal, the operations of control
// sequences on it, and the handler that connects them to a stream.
package terminal

import (
	"errors"
	"math"

	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/apc/glyph"
	"github.com/akazwz/vtcore/internal/charset"
	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/dcs"
	"github.com/akazwz/vtcore/internal/kitty/dnd"
	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/mouse"
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/report"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/sgr"
	"github.com/akazwz/vtcore/internal/tabstops"
)

// tabInterval is the distance between the default tab stops.
const tabInterval = 8

// ErrInvalidSize means that a number of columns or rows is not from 1 to 65535.
var ErrInvalidSize = errors.New("terminal: invalid size")

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("terminal: assertion failed")
	}
}

// must returns a result that must exist.
func must[T any](v T, ok bool) T {
	assert(ok)
	return v
}

// Terminal is the state of a terminal. Use [New]. It is not safe for concurrent
// use.
type Terminal struct {
	// Screens are the primary and the alternate screen.
	Screens *screen.Set

	// StatusDisplay is where text goes. There is no status line, so text for
	// it is discarded.
	StatusDisplay ansi.StatusDisplay

	Tabstops *tabstops.Stops

	Cols, Rows int

	// WidthPx and HeightPx are the size in pixels, or 0 if it is not known.
	WidthPx, HeightPx uint32

	// Region is the scrolling region. Top is less than Bottom and Left less
	// than Right, unless the screen has only one row or column.
	Region point.Region

	// Pwd and Title are what programs reported, as it is.
	Pwd, Title string

	Colors Colors

	// PreviousChar is the last character, for REP. It is 0 if there is none.
	PreviousChar uint32

	Modes mode.State

	Cursor Cursor

	// DefaultChecksum is the checksum after a reset.
	DefaultChecksum report.ChecksumFlags

	MouseShape mouse.Shape

	// Glyphs are the glyphs of the glyph protocol.
	Glyphs glyph.Glossary

	// Dnd is the state of drag and drop. It is nil unless a program accepts
	// drops or offers drags.
	Dnd *dnd.State

	// DndLimits are used from the next command on.
	DndLimits dnd.Limits

	Flags Flags
}

// Flags are more state of a terminal.
type Flags struct {
	// ShellRedrawsPrompt is how a resize clears the prompt.
	ShellRedrawsPrompt osc.Redraw

	// ModifyOtherKeys2 is set by CSI > 4 ; 2 m. All other formats are mode 1.
	ModifyOtherKeys2 bool

	// MouseEvent and MouseFormat are what was set last. The modes do not say
	// that if several are set.
	MouseEvent  mouse.Event
	MouseFormat mouse.Format

	MouseShiftCapture ShiftCapture

	// Checksum is what DECRQCRA computes.
	Checksum report.ChecksumFlags

	// Focused says that the window has the focus.
	Focused bool

	// Visible says that the terminal may be visible. It is true if that is not
	// known.
	Visible bool

	// KeepScrollback prevents that a resize moves rows from the scrollback back
	// into the active area, see [screen.Resize]. A reset does not change it.
	KeepScrollback bool

	// PasswordInput says that a password is entered.
	PasswordInput bool

	// SelectionScroll says that a selection scrolls.
	SelectionScroll bool

	// SearchViewportDirty is for a search, which clears it.
	SearchViewportDirty bool

	Dirty Dirty
}

// ShiftCapture says if a program gets mouse events with the shift key.
type ShiftCapture uint8

// Values for XTSHIFTESCAPE.
const (
	ShiftCaptureUnset ShiftCapture = iota
	ShiftCaptureFalse
	ShiftCaptureTrue
)

// Dirty are flags for a renderer, which clears them. Screens have their own.
type Dirty struct {
	Palette       bool // the palette changed
	ReverseColors bool // the mode changed
	Clear         bool // the screen was cleared, switched, or resized
	Preedit       bool // the text of an input method changed
	Glyphs        bool // glyphs changed, which can change any cell
}

// Colors are the colors. Programs can change them.
type Colors struct {
	Background, Foreground, Cursor color.DynamicRGB
	Palette                        *color.DynamicPalette
}

// Cursor is the state of the cursor that the screens share.
type Cursor struct {
	// IsDefault says that the appearance is the default one.
	IsDefault bool

	// DefaultShape and DefaultBlink are the default appearance.
	DefaultShape screen.CursorStyle
	DefaultBlink bool
}

// Options are the options of a terminal.
type Options struct {
	// Cols and Rows must be from 1 to 65535.
	Cols, Rows int

	// MaxScrollbackBytes and MaxScrollbackLines are limits of the primary
	// screen, see [screen.Options].
	MaxScrollbackBytes, MaxScrollbackLines *int

	// Background, Foreground, Cursor are the default colors, if they are set.
	Background, Foreground, CursorColor color.DynamicRGB

	// Palette is the default palette. nil is [color.Default].
	Palette *color.Palette

	// Modes are the default modes. nil is what [mode.NewState] has.
	Modes *mode.Set

	DefaultCursorShape screen.CursorStyle
	DefaultCursorBlink bool

	DefaultChecksum report.ChecksumFlags

	// KittyImageLimit, KittyImageLimits, and DecodePNG are for images, see
	// [screen.Options].
	KittyImageLimit  *int
	KittyImageLimits graphics.Limits
	DecodePNG        graphics.PNGDecoder
}

// DefaultScrollbackBytes is the limit in [DefaultOptions].
const DefaultScrollbackBytes = 10_000

// DefaultOptions returns the default options for a size.
func DefaultOptions(cols, rows int) Options {
	n := DefaultScrollbackBytes
	return Options{
		Cols:               cols,
		Rows:               rows,
		MaxScrollbackBytes: &n,
		DefaultCursorShape: screen.CursorBlock,
	}
}

func validSize(cols, rows int) bool {
	return cols >= 1 && cols <= math.MaxUint16 && rows >= 1 && rows <= math.MaxUint16
}

// New returns a terminal.
func New(o Options) (*Terminal, error) {
	if !validSize(o.Cols, o.Rows) {
		return nil, ErrInvalidSize
	}
	palette := o.Palette
	if palette == nil {
		palette = color.Default
	}
	t := &Terminal{
		Cols: o.Cols,
		Rows: o.Rows,
		Screens: screen.NewSet(screen.Options{
			Cols:               o.Cols,
			Rows:               o.Rows,
			MaxScrollbackBytes: o.MaxScrollbackBytes,
			MaxScrollbackLines: o.MaxScrollbackLines,
			KittyImageLimit:    o.KittyImageLimit,
			KittyImageLimits:   o.KittyImageLimits,
			DecodePNG:          o.DecodePNG,
		}),
		Tabstops: tabstops.New(o.Cols, tabInterval),
		Colors: Colors{
			Background: o.Background,
			Foreground: o.Foreground,
			Cursor:     o.CursorColor,
			Palette:    color.NewDynamicPalette(palette),
		},
		Modes: mode.NewState(),
		Cursor: Cursor{
			DefaultShape: o.DefaultCursorShape,
			DefaultBlink: o.DefaultCursorBlink,
		},
		DefaultChecksum: o.DefaultChecksum,
		MouseShape:      mouse.Text,
		DndLimits:       dnd.DefaultLimits,
		Flags:           Flags{Focused: true, Visible: true, Checksum: o.DefaultChecksum},
	}
	if o.Modes != nil {
		t.Modes.Values, t.Modes.Default = *o.Modes, *o.Modes
	}
	t.resetRegion()
	t.SetCursorStyle(ansi.CursorDefault)
	return t, nil
}

// Screen returns the active screen.
func (t *Terminal) Screen() *screen.Screen { return t.Screens.Active() }

// primary returns the primary screen.
func (t *Terminal) primary() *screen.Screen { return t.Screens.Get(screen.Primary) }

// cursor returns the cursor of the active screen.
func (t *Terminal) cursor() *screen.Cursor { return &t.Screens.Active().Cursor }

func (t *Terminal) resetRegion() {
	t.Region = point.Region{Bottom: t.Rows - 1, Right: t.Cols - 1}
}

// fullWidth reports whether the region has all columns.
func (t *Terminal) fullWidth() bool { return t.Region.Left == 0 && t.Region.Right == t.Cols-1 }

// ColorForXterm returns the color of a target. ok is false if it has none. The
// cursor has the color of the foreground if it has none of its own.
func (t *Terminal) ColorForXterm(target osc.ColorTarget) (_ color.RGB, ok bool) {
	switch target.Kind {
	case osc.TargetPalette:
		return t.Colors.Palette.Current[target.Index], true
	case osc.TargetDynamic:
		switch color.Dynamic(target.Index) {
		case color.DynamicForeground:
			return t.Colors.Foreground.Get()
		case color.DynamicBackground:
			return t.Colors.Background.Get()
		case color.DynamicCursor:
			if c, ok := t.Colors.Cursor.Get(); ok {
				return c, true
			}
			return t.Colors.Foreground.Get()
		}
	}
	return color.RGB{}, false
}

// ColorForKitty returns the color of a key. ok is false if it has none.
func (t *Terminal) ColorForKitty(k osc.KittyColorKey) (_ color.RGB, ok bool) {
	if !k.IsSpecial {
		return t.Colors.Palette.Current[k.Palette], true
	}
	if c := t.dynamicKitty(k.Special); c != nil {
		return c.Get()
	}
	return color.RGB{}, false
}

// SetDefaultChecksum sets the checksum after a reset, and the current one.
func (t *Terminal) SetDefaultChecksum(f report.ChecksumFlags) {
	t.DefaultChecksum = f
	t.Flags.Checksum = f
}

// Checksum returns the checksum of a rectangle of the active area.
func (t *Terminal) Checksum(r report.ChecksumRequest) uint16 {
	var origin *point.Region
	if t.Modes.Get(mode.Origin) {
		origin = &t.Region
	}
	s := t.Screen()
	var sel *screen.Selection
	if v, ok := s.ChecksumSelection(r, origin); ok {
		sel = &v
	}
	return s.Checksum(sel, t.Flags.Checksum)
}

// SetCursorStyle sets the appearance of the cursor. [ansi.CursorDefault] is the
// default one.
func (t *Terminal) SetCursorStyle(s ansi.CursorStyle) {
	t.Cursor.IsDefault = s == ansi.CursorDefault

	blink, shape := false, screen.CursorBlock
	switch s {
	case ansi.CursorDefault:
		blink, shape = t.Cursor.DefaultBlink, t.Cursor.DefaultShape
	case ansi.CursorBlinkingBlock:
		blink = true
	case ansi.CursorBlinkingBar:
		blink, shape = true, screen.CursorBar
	case ansi.CursorSteadyBar:
		shape = screen.CursorBar
	case ansi.CursorBlinkingUnderline:
		blink, shape = true, screen.CursorUnderline
	case ansi.CursorSteadyUnderline:
		shape = screen.CursorUnderline
	}
	t.Modes.Set(mode.CursorBlinking, blink)
	t.cursor().Shape = shape
}

// SetDefaultCursorShape sets the default shape. It is used at once if the cursor
// has its default appearance.
func (t *Terminal) SetDefaultCursorShape(s screen.CursorStyle) {
	t.Cursor.DefaultShape = s
	if t.Cursor.IsDefault {
		t.SetCursorStyle(ansi.CursorDefault)
	}
}

// SetDefaultCursorBlink sets whether the cursor blinks by default. It is used at
// once if the cursor has its default appearance.
func (t *Terminal) SetDefaultCursorBlink(v bool) {
	t.Cursor.DefaultBlink = v
	if t.Cursor.IsDefault {
		t.SetCursorStyle(ansi.CursorDefault)
	}
}

// SetScrollbackMaxBytes sets the limit of the scrollback of the primary screen.
// nil is unlimited. 0 disables it and erases the history. The alternate screen
// never has any.
func (t *Terminal) SetScrollbackMaxBytes(v *int) {
	p := t.primary()
	p.Pages.SetMaxBytes(v)
	p.SetNoScrollback(v != nil && *v == 0)

	// History can be lost, with images in it.
	p.KittyImages.MarkDirty()
	if p.NoScrollback() {
		p.EraseHistory(nil)
	}
}

// SetScrollbackMaxLines sets the limit of rows of the scrollback of the primary
// screen. nil is unlimited.
func (t *Terminal) SetScrollbackMaxLines(v *int) {
	p := t.primary()
	p.Pages.SetMaxLines(v)
	p.KittyImages.MarkDirty()
}

// ConfigureCharset sets the character set of a slot.
func (t *Terminal) ConfigureCharset(s charset.Slot, c charset.Charset) {
	t.Screen().Charset.Charsets[s] = c
}

// InvokeCharset makes a slot active, or only for the next character.
func (t *Terminal) InvokeCharset(a charset.ActiveSlot, s charset.Slot, single bool) {
	c := &t.Screen().Charset
	switch {
	case single:
		assert(a == charset.GL)
		c.SingleShift, c.HasSingleShift = s, true
	case a == charset.GL:
		c.GL = s
	default:
		c.GR = s
	}
}

// ScrollTop scrolls the viewport to the top of the scrollback.
func (t *Terminal) ScrollTop() { t.Screen().ScrollTop() }

// ScrollBottom scrolls the viewport to the active area.
func (t *Terminal) ScrollBottom() { t.Screen().ScrollActive() }

// ScrollDelta scrolls the viewport by a number of rows. Up is negative.
func (t *Terminal) ScrollDelta(n int) { t.Screen().ScrollDeltaRow(n) }

// ScrollRow scrolls the viewport so that it starts with a row of the scrollable
// area, but not below the active area.
func (t *Terminal) ScrollRow(n int) { t.Screen().ScrollRow(n) }

// ScrollPrompt scrolls the viewport by a number of prompts. Up is negative.
func (t *Terminal) ScrollPrompt(n int) { t.Screen().ScrollDeltaPrompt(n) }

// CompressionActivity returns a value that changes when [Terminal.CompressStep]
// may have work.
func (t *Terminal) CompressionActivity() uint64 { return t.primary().Pages.CompressionActivity() }

// CompressStep compresses some of the scrollback that is not in use. It reports
// whether there is more.
func (t *Terminal) CompressStep() (more bool) { return t.primary().Pages.CompressStep() }

// CompressAll compresses all of the scrollback that is not in use, which is slow.
func (t *Terminal) CompressAll() { t.primary().Pages.CompressAll() }

// kittyView is what images need of the terminal.
func (t *Terminal) kittyView() graphics.View {
	s := t.Screen()
	return graphics.View{
		Pages:    s.Pages,
		Geometry: graphics.Geometry{Cols: t.Cols, Rows: t.Rows, Width: t.WidthPx, Height: t.HeightPx},
		CursorX:  s.Cursor.X,
		CursorY:  s.Cursor.Y,
		Region:   t.Region,
	}
}

// kittyTerminal is the terminal of the graphics protocol.
type kittyTerminal struct {
	*Terminal
	edit func(key screen.Key, id uint32, transmission uint64)
}

func (t kittyTerminal) View() graphics.View       { return t.kittyView() }
func (t kittyTerminal) Images() *graphics.Storage { return t.Screen().KittyImages }
func (t kittyTerminal) CursorPin() pagelist.Pin   { return *t.cursor().Pin }

func (t kittyTerminal) SetCursorX(x int) {
	t.cursor().PendingWrap = false
	t.Screen().CursorHorizontalAbsolute(x)
}

func (t kittyTerminal) ImageEdit(id uint32, transmission uint64) {
	if t.edit != nil {
		t.edit(t.Screens.ActiveKey(), id, transmission)
	}
}

// KittyGraphics runs a command of the graphics protocol. ok is false if there is
// no response. edit, if not nil, is called before the command works on the
// pixels or the frames of a stored image (graphics.Terminal.ImageEdit).
func (t *Terminal) KittyGraphics(c graphics.Command, edit func(key screen.Key, id uint32, transmission uint64)) (_ graphics.Response, ok bool) {
	return graphics.Execute(kittyTerminal{t, edit}, c)
}

// GlyphProtocol runs a request of the glyph protocol. The response can be nil.
func (t *Terminal) GlyphProtocol(r glyph.Request) glyph.Response {
	resp := glyph.Execute(&t.Glyphs, r)
	switch r.(type) {
	case glyph.Register, glyph.Clear:
		t.Flags.Dirty.Glyphs = true
	}
	return resp
}

// eachScreen calls a function with the screens that exist.
func (t *Terminal) eachScreen(f func(*screen.Screen)) {
	for _, k := range []screen.Key{screen.Primary, screen.Alternate} {
		if s := t.Screens.Get(k); s != nil {
			f(s)
		}
	}
}

// SetKittyImageLimit sets the limit of image data of each screen.
func (t *Terminal) SetKittyImageLimit(n int) {
	t.eachScreen(func(s *screen.Screen) { s.KittyImages.SetLimit(s.Pages, n) })
}

// SetKittyImageLimits sets in which ways images can be sent.
func (t *Terminal) SetKittyImageLimits(l graphics.Limits) {
	t.eachScreen(func(s *screen.Screen) { s.KittyImages.Limits = l })
}

// SetAttribute sets an attribute for new characters.
func (t *Terminal) SetAttribute(a sgr.Attribute) error { return t.Screen().SetAttribute(a) }

// SetAttributes sets the attributes of a sequence.
func (t *Terminal) SetAttributes(p sgr.Parser) error { return t.Screen().SetAttributes(p) }

// modifyOtherKeysReport is the reply to XTQMODKEYS for modifyOtherKeys, as an
// XTMODKEYS without CSI. Keys that are ambiguous are always encoded as with the
// value 1, so it is never less.
func (t *Terminal) modifyOtherKeysReport() string {
	if t.Flags.ModifyOtherKeys2 {
		return ">4;2m"
	}
	return ">4;1m"
}

// AppendAttributes appends the current attributes as parameters of SGR.
func (t *Terminal) AppendAttributes(b []byte) []byte {
	return dcs.AppendAttributes(b, t.cursor().Style)
}

// PlainString returns the text of the viewport.
func (t *Terminal) PlainString() string { return t.dump(false) }

// PlainStringUnwrapped returns the text of the viewport without the newlines of
// wrapped rows.
func (t *Terminal) PlainStringUnwrapped() string { return t.dump(true) }

func (t *Terminal) dump(unwrap bool) string {
	s := t.Screen()
	return s.DumpString(s.Pages.TopLeft(point.Viewport), must(s.Pages.BottomRight(point.Viewport)), unwrap)
}
