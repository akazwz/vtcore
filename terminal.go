package vtcore

import (
	"github.com/akazwz/vtcore/internal/apc"
	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/report"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/stream"
	"github.com/akazwz/vtcore/internal/terminal"
)

// ErrInvalidSize means that a number of columns or rows is not from 1 to 65535.
var ErrInvalidSize = terminal.ErrInvalidSize

// Size is the size of a terminal.
type Size struct {
	// Cols and Rows must be from 1 to 65535.
	Cols, Rows int

	// CellWidth and CellHeight are the size of a cell in pixels, or 0 if it is
	// not known.
	CellWidth, CellHeight int
}

// Options are the options of a terminal. The zero value has no scrollback, see
// [DefaultOptions].
type Options struct {
	Size Size

	// ScrollbackBytes is the limit of memory for rows that scrolled out of the
	// screen. 0 disables the scrollback, and a negative number is no limit.
	// Other numbers are raised to a minimum of some pages.
	ScrollbackBytes int

	// ScrollbackLines is the limit of these rows, or a negative number. Only
	// whole pages are removed, so there can be more.
	ScrollbackLines int

	// ContinuationMaxBytes is the maximum number of bytes kept to capture an
	// incomplete escape sequence or UTF-8 character across [Terminal.EncodeSnapshot].
	// 0 disables continuation tracking.
	ContinuationMaxBytes int

	// KittyImageLimit is the maximum memory in bytes kept for Kitty graphics
	// images per screen. 0 disables Kitty graphics (the default). See
	// [DefaultKittyImageLimit].
	KittyImageLimit int

	// ImageLimits controls which Kitty graphics transmission mediums beyond
	// direct inline payloads are permitted. The zero value allows only direct
	// transmission.
	ImageLimits ImageLimits

	// DecodePNG decodes PNG payloads for Kitty graphics. If nil, PNG format
	// images are rejected as unsupported.
	DecodePNG PNGDecoder

	// EnableGlyphs enables the custom glyph APC protocol. By default it is
	// disabled so programs querying support get an unsupported response.
	EnableGlyphs bool

	// Name is the terminal's name and version, as it answers XTVERSION
	// (CSI > q), such as "ghostty 1.4.0": the application's, which programs
	// tell the terminal by. Empty is "vtcore".
	Name string

	// TerminfoName is the name of the terminal's terminfo entry ([Terminfo]),
	// which XTGETTCAP answers for TN: the TERM its programs are started with.
	// Empty, or longer than 128 bytes, answers nothing for TN.
	TerminfoName string

	// Attributes are the replies to the requests for the device attributes.
	// nil is [DefaultAttributes].
	Attributes *DeviceAttributes

	// Colors are the default colors. The zero value has no default
	// foreground, background, or cursor, and the xterm palette.
	Colors Colors

	// GraphemeClusters turns grapheme clustering (mode 2027) on, from the
	// start and after a full reset, as Ghostty's application does by default
	// (grapheme-width-method = unicode): code points that make one
	// character, such as emoji with joiners, take the cells of one. Programs
	// can still turn it off. A snapshot keeps it.
	GraphemeClusters bool

	// CursorBlink is whether the cursor blinks while the program has not
	// chosen (DECSCUSR 0, and after a reset), as xterm's blinking block and
	// Windows Terminal's cursor do. A program's choice, and DECSET 12, still
	// win. See [Cursor.Blinking].
	CursorBlink bool

	// CursorShape is the shape of the cursor while the program has not chosen
	// one, as a terminal's setting: Windows Terminal's is a bar. A program's
	// choice (DECSCUSR) still wins. See [Cursor.Shape].
	CursorShape CursorShape

	// ShellRedrawsPrompt is whether a shell that marks its prompt (OSC 133;A)
	// without saying if it draws it again after a resize is taken to do so, from
	// the start and after a full reset. Then [Terminal.Resize] clears the prompt.
	// Ghostty's application takes it so, and integrations written for it rely on
	// that: without it they leave parts of the old prompt. With it, shells that do
	// not draw the prompt again lose it. What the shell says (redraw=0, 1 or last)
	// wins.
	ShellRedrawsPrompt bool

	// Events are called by the terminal.
	Events Events
}

// DefaultOptions returns the default options for a number of columns and rows.
func DefaultOptions(cols, rows int) Options {
	return Options{
		Size:                 Size{Cols: cols, Rows: rows},
		ScrollbackBytes:      terminal.DefaultScrollbackBytes,
		ScrollbackLines:      -1,
		ContinuationMaxBytes: 64 * 1024,
	}
}

// Events are functions that a terminal calls. All can be nil, and then nothing
// happens.
//
// They are called during [Terminal.Write] and [Terminal.Resize], in the order of
// the output of the program. They can read the terminal, but must not call these
// two methods, which panic then.
type Events struct {
	// Reply gets what the terminal answers to the program, and must write it to
	// its input. The slice is only valid during the call. Without it programs
	// get no answers.
	Reply func([]byte)

	// Bell is called for BEL.
	Bell func()

	// Title and Pwd are called after the program changed them. The working
	// directory is usually a file URL.
	Title func(string)
	Pwd   func(string)

	// Notification is called if the program wants to show a notification.
	Notification func(title, body string)

	// Progress is called when a program reports how far it is (OSC 9;4), and
	// with ProgressNone when the report ends, also by a full reset.
	Progress func(Progress)

	// ProgramStatus is called for each valid report of the program status
	// protocol (OSC 7501), and with ProgramClear by a full reset. Once it is
	// set, programs that ask whether the protocol is supported are told it is.
	ProgramStatus func(ProgramStatus)

	// Command is called for the steps of a command that a shell reports
	// (OSC 133), after the terminal took them in: a prompt, its input, the
	// output, and the end with the exit code.
	Command func(CommandStep)

	// ResizeRequest is called if the program wants another size. 0 keeps a
	// dimension.
	ResizeRequest func(cols, rows int)

	// Hold is called with true if the screen should not be drawn until it is
	// called with false. The terminal has the last complete frame when it is
	// called with true. Use a time limit, because programs can fail to end it.
	Hold func(bool)

	// Reset is called after the program reset the terminal, also the title and
	// the working directory.
	Reset func()

	// ClipboardWrite is called when a program writes to a clipboard (OSC 52 or
	// Kitty clipboard protocol). If nil, writes are ignored.
	ClipboardWrite func(ClipboardWrite) ClipboardWriteResult

	// ClipboardRead is called when a program reads from a clipboard. If nil,
	// reads are denied, and programs are told that pastes can not be events
	// (mode 5522). It can answer later: with [ClipboardPending] now, and
	// [Terminal.AnswerClipboardRead] then.
	ClipboardRead func(ClipboardRead) ClipboardReadResult

	// Drop is called for changes of drops into the terminal. Without it
	// programs cannot accept drops.
	Drop func(DropEvent)

	// Drag is called for changes of drags out of the terminal. Without it
	// programs cannot offer drags.
	Drag func(DragEvent)

	// ImageEdit is called before a program works on the pixels or the frames
	// of a stored Kitty graphics image, whatever comes of it: a frame loaded
	// into it or edited (a=f), a composition (a=c), frames deleted (a=d with
	// d=f or F). What such a command does depends on the pixels: while they
	// are pending (a snapshot's that have not come, [SnapshotDecoder.Apply])
	// it fails and changes nothing. transmission tells the image apart from
	// others with its ID before or after it ([ImageFrame.Transmission]).
	ImageEdit func(altScreen bool, imageID uint32, transmission uint64)
}

// Terminal is a terminal: programs write to it, and it keeps the screen.
//
// It is not safe for concurrent use, also not for reading while it is written
// to. Programs with more goroutines need a mutex around all methods, and around
// the use of the values from [Terminal.Rows]. [Events] are called with that mutex
// held.
type Terminal struct {
	terminal *terminal.Terminal
	handler  *terminal.Handler
	stream   *stream.Stream
	size     Size
	busy     bool
	scheme   ColorScheme
}

// New returns a terminal. The error is [ErrInvalidSize].
func New(o Options) (*Terminal, error) {
	to := terminal.DefaultOptions(o.Size.Cols, o.Size.Rows)
	to.MaxScrollbackBytes, to.MaxScrollbackLines = limit(o.ScrollbackBytes), limit(o.ScrollbackLines)
	imgLimit := max(o.KittyImageLimit, 0)
	to.KittyImageLimit = &imgLimit
	to.KittyImageLimits = o.ImageLimits
	to.DecodePNG = o.DecodePNG
	to.DefaultCursorBlink = o.CursorBlink
	to.DefaultCursorShape = o.CursorShape.screen()
	if o.GraphemeClusters {
		m := mode.NewState()
		m.SetDefault(mode.GraphemeCluster, true)
		to.Modes = &m.Default
	}
	terminalColors(o.Colors, &to)
	inner, err := terminal.New(to)
	if err != nil {
		return nil, err
	}
	t := wrapTerminal(inner, o)
	inner.Flags.ShellRedrawsPrompt = inner.DefaultShellRedraw
	if err := t.Resize(o.Size); err != nil {
		return nil, err
	}
	return t, nil
}

func wrapTerminal(inner *terminal.Terminal, o Options) *Terminal {
	t := &Terminal{
		terminal: inner,
		handler:  terminal.NewHandler(inner),
		size: Size{
			Cols:       inner.Cols,
			Rows:       inner.Rows,
			CellWidth:  o.Size.CellWidth,
			CellHeight: o.Size.CellHeight,
		},
	}

	// Shells need not have an integration that draws the prompt again after a
	// resize, so by default it is only cleared if they ask for it (OSC
	// 133;A;redraw=1).
	inner.DefaultShellRedraw = osc.RedrawFalse
	if o.ShellRedrawsPrompt {
		inner.DefaultShellRedraw = osc.RedrawTrue
	}

	t.handler.APC.Disabled[apc.Glyph] = !o.EnableGlyphs
	e := &t.handler.Effects
	name := o.Name
	if name == "" {
		name = "vtcore"
	}
	e.XTVersion = func() string { return name }
	e.WritePTY = o.Events.Reply
	e.Bell = o.Events.Bell
	e.DesktopNotification = o.Events.Notification
	e.RenderHold = o.Events.Hold
	e.Reset = o.Events.Reset
	e.ClipboardWrite = o.Events.ClipboardWrite
	e.ClipboardRead = o.Events.ClipboardRead
	e.Drop = o.Events.Drop
	e.Drag = o.Events.Drag
	e.DeviceAttributes = report.DefaultAttributes
	if a := o.Attributes; a != nil {
		r := a.report()
		e.DeviceAttributes = func() report.Attributes { return r }
	}
	t.handler.TerminfoName = o.TerminfoName
	e.Size = t.reportedSize
	e.ColorScheme = t.colorScheme
	if f := o.Events.Title; f != nil {
		e.TitleChanged = func() { f(inner.Title) }
	}
	if f := o.Events.Pwd; f != nil {
		e.PwdChanged = func() { f(inner.Pwd) }
	}
	if f := o.Events.Progress; f != nil {
		e.ProgressReport = func(r osc.ConEmuProgressReport) { f(progressOf(r)) }
	}
	if f := o.Events.ProgramStatus; f != nil {
		e.ProgramStatus = func(r osc.ProgramStatusReport) { f(programStatusOf(r)) }
	}
	if f := o.Events.Command; f != nil {
		e.SemanticPrompt = func(p terminal.SemanticPrompt) {
			if step, ok := commandStepOf(p); ok {
				f(step)
			}
		}
	}
	if f := o.Events.ImageEdit; f != nil {
		e.KittyImageEdit = func(k screen.Key, id uint32, transmission uint64) { f(k == screen.Alternate, id, transmission) }
	}
	if f := o.Events.ResizeRequest; f != nil {
		e.ResizeWindow = func(rows, cols uint16) { f(int(cols), int(rows)) }
	}
	t.stream = stream.New(t.handler, stream.Options{
		ContinuationMaxBytes: o.ContinuationMaxBytes,
	})
	return t
}

func limit(n int) *int {
	if n < 0 {
		return nil
	}
	return &n
}

// reportedSize has no pixels if the size of a cell is not known.
func (t *Terminal) reportedSize() (report.Size, bool) {
	s := t.Size()
	return report.Size{
		Columns:    uint16(s.Cols),
		Rows:       uint16(s.Rows),
		CellWidth:  uint32(s.CellWidth),
		CellHeight: uint32(s.CellHeight),
	}, true
}

// begin is called by methods that call events. It returns a function for the end.
func (t *Terminal) begin() func() {
	if t.busy {
		panic("vtcore: terminal changed by an event")
	}
	t.busy = true
	return func() { t.busy = false }
}

// SetCursorBlink is [Options.CursorBlink] for a terminal made already, such as
// one decoded from a snapshot (which keeps the value it was encoded with). A
// cursor with its default appearance takes it at once.
func (t *Terminal) SetCursorBlink(v bool) { t.terminal.SetDefaultCursorBlink(v) }

// SetCursorShape is [Options.CursorShape] for a terminal made already, such as
// one decoded from a snapshot (which keeps the shape it was encoded with). A
// cursor with its default appearance takes it at once.
func (t *Terminal) SetCursorShape(s CursorShape) { t.terminal.SetDefaultCursorShape(s.screen()) }

// Write handles output of a program. It can be split anywhere. It always handles
// all of it, and returns no error.
func (t *Terminal) Write(p []byte) (int, error) {
	defer t.begin()()
	t.stream.NextSlice(p)
	return len(p), nil
}

// Resize changes the size. Wrapped lines are wrapped again, except on the
// alternate screen. A program that wants it gets the new size as a reply, if the
// size of a cell is known. The error is [ErrInvalidSize], and then nothing
// changes.
func (t *Terminal) Resize(s Size) error {
	defer t.begin()()
	if s.CellWidth < 0 || s.CellHeight < 0 {
		return ErrInvalidSize
	}
	r := terminal.Resize{Cols: s.Cols, Rows: s.Rows}
	if s.CellWidth > 0 && s.CellHeight > 0 {
		r.Cell = &terminal.CellSize{Width: uint32(s.CellWidth), Height: uint32(s.CellHeight)}
	}
	old := t.size
	t.size = s
	if err := t.handler.Resize(r); err != nil {
		t.size = old
		return err
	}
	return nil
}

// Size returns the size. Programs can change the number of columns, if they
// allow it themselves.
func (t *Terminal) Size() Size {
	s := t.size
	s.Cols, s.Rows = t.terminal.Cols, t.terminal.Rows
	return s
}

// Title returns the title that the program set.
func (t *Terminal) Title() string { return t.terminal.Title }

// Pwd returns the working directory that the program reported, usually as a file
// URL.
func (t *Terminal) Pwd() string { return t.terminal.Pwd }

// AltScreen reports whether the alternate screen is active.
func (t *Terminal) AltScreen() bool { return t.terminal.Screens.ActiveKey() == screen.Alternate }

// Mode reports whether a mode is set. ansi is true for modes without a question
// mark. ok is false if the mode is not known.
func (t *Terminal) Mode(number int, ansi bool) (set, ok bool) {
	if number < 0 || number > 0xFFFF {
		return false, false
	}
	m, ok := mode.FromInt(uint16(number), ansi)
	return ok && t.terminal.Modes.Get(m), ok
}

// CursorShape is the shape of a cursor.
type CursorShape uint8

// Shapes.
const (
	CursorBlock CursorShape = iota
	CursorBar
	CursorUnderline
)

func (s CursorShape) screen() screen.CursorStyle {
	switch s {
	case CursorBar:
		return screen.CursorBar
	case CursorUnderline:
		return screen.CursorUnderline
	}
	return screen.CursorBlock
}

// Cursor is the state of the cursor.
type Cursor struct {
	// X and Y are the position in the active area.
	X, Y int

	// PendingWrap is set after the last column was written. The next character
	// is in the next row.
	PendingWrap bool

	Visible, Blinking bool
	Shape             CursorShape

	// Style is the style of the next character.
	Style Style
}

// Cursor returns the cursor of the active screen.
func (t *Terminal) Cursor() Cursor {
	c := &t.terminal.Screen().Cursor
	shape := CursorBlock
	switch c.Shape {
	case screen.CursorBar:
		shape = CursorBar
	case screen.CursorUnderline:
		shape = CursorUnderline
	}
	return Cursor{
		X:           c.X,
		Y:           c.Y,
		PendingWrap: c.PendingWrap,
		Visible:     t.terminal.Modes.Get(mode.CursorVisible),
		Blinking:    t.terminal.Modes.Get(mode.CursorBlinking),
		Shape:       shape,
		Style:       styleOf(c.Style),
	}
}

// RGB is a color.
type RGB struct{ R, G, B uint8 }

// Palette returns the palette.
func (t *Terminal) Palette() (p [256]RGB) {
	for i, c := range t.terminal.Colors.Palette.Current {
		p[i] = RGB(c)
	}
	return p
}

// Foreground, Background, and CursorColor return a color that the program set.
// ok is false if there is none.
func (t *Terminal) Foreground() (_ RGB, ok bool) { return dynamic(&t.terminal.Colors.Foreground) }

// Background is like [Terminal.Foreground].
func (t *Terminal) Background() (_ RGB, ok bool) { return dynamic(&t.terminal.Colors.Background) }

// CursorColor is like [Terminal.Foreground].
func (t *Terminal) CursorColor() (_ RGB, ok bool) { return dynamic(&t.terminal.Colors.Cursor) }

func dynamic(d *color.DynamicRGB) (RGB, bool) {
	c, ok := d.Get()
	return RGB(c), ok
}

// ScrollTop scrolls the viewport to the oldest row.
func (t *Terminal) ScrollTop() { t.terminal.ScrollTop() }

// ScrollBottom scrolls the viewport to the active area.
func (t *Terminal) ScrollBottom() { t.terminal.ScrollBottom() }

// Scroll scrolls the viewport by a number of rows. Up is negative.
func (t *Terminal) Scroll(rows int) { t.terminal.ScrollDelta(rows) }

// CompressStep compresses a page of the scrollback that is neither visible nor
// written to, which then takes a fraction of the memory; reading or changing it
// later restores it. It reports whether there may be more to compress.
// Compression takes time, so it is done while the terminal is idle, a step at
// a time until there is no more; then again once [Terminal.CompressionActivity]
// has changed, since a step after the last starts over and looks again.
// Compressed pages count against the scrollback limit as if they were not.
func (t *Terminal) CompressStep() (more bool) { return t.terminal.CompressStep() }

// CompressionActivity returns a value that changes when [Terminal.CompressStep]
// may have work again: when a page leaves the active area or the viewport, or
// one was restored.
func (t *Terminal) CompressionActivity() uint64 { return t.terminal.CompressionActivity() }
