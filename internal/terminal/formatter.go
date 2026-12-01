// Ported from Ghostty src/terminal/formatter.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package terminal

import (
	"fmt"

	"github.com/akazwz/vtcore/internal/formatter"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

// Formatter formats the active screen of a terminal and state of the terminal.
type Formatter struct {
	Terminal *Terminal
	Options  formatter.Options

	// NoContent only formats the state.
	NoContent bool

	// Selection is what is formatted. nil is everything.
	Selection *screen.Selection

	// Extra is the state. It is only used for VT, except for the palette.
	Extra Extra

	// PinMap gets the pin of every byte, if it is not nil. The bytes of the
	// state before the contents have the first pin, others the last one.
	PinMap *formatter.PinMap
}

// Extra is state of a terminal that is formatted.
type Extra struct {
	Palette bool

	// Modes are the modes that are not the default, also those for the screen
	// and the mouse.
	Modes bool

	Region   bool
	Tabstops bool
	Pwd      bool
	Keyboard bool // modifyOtherKeys
	Screen   screen.Extra
}

// Sets of state.
var (
	ExtraStyles = Extra{Palette: true, Screen: screen.ExtraStyles}
	ExtraAll    = Extra{true, true, true, true, true, true, screen.ExtraAll}
)

// NewFormatter returns a formatter for the contents and the styles.
func NewFormatter(t *Terminal, o formatter.Options) Formatter {
	return Formatter{Terminal: t, Options: o, Extra: ExtraStyles}
}

// Append appends the formatted terminal to b.
func (f Formatter) Append(b []byte) []byte {
	t := f.Terminal
	s := t.Screen()
	vt := f.Options.Format == formatter.VT

	// What changes how the contents look, and what moves the cursor.
	start := len(b)
	b = f.appendBefore(b)
	if f.PinMap != nil {
		f.PinMap.Append(s.Pages.TopLeft(point.Screen), len(b)-start)
	}

	sf := screen.NewFormatter(s, f.Options)
	sf.PinMap = f.PinMap
	sf.NoContent = f.NoContent
	sf.Selection = f.Selection
	b = sf.Append(b)

	// What would change the contents.
	start = len(b)
	if vt {
		b = f.appendAfter(b)
	}
	if f.PinMap != nil {
		p, ok := f.PinMap.Last()
		if !ok {
			p = s.Pages.TopLeft(point.Screen)
		}
		f.PinMap.Append(p, len(b)-start)
	}

	// The screen is last, because the region moves the cursor. In origin mode
	// its position is relative to the region. At the right margin a wrap can be
	// pending.
	sf.NoContent, sf.Selection = true, nil
	sf.Extra = f.Extra.Screen
	if vt && f.Extra.Modes && f.Extra.Region {
		if t.Modes.Get(mode.Origin) {
			sf.CursorOrigin = point.Coordinate{X: t.Region.Left, Y: t.Region.Top}
		}
		if s.Cursor.X <= t.Region.Right {
			sf.WrapColumn = t.Region.Right
		}
	}
	return sf.Append(b)
}

func (f Formatter) appendBefore(b []byte) []byte {
	t := f.Terminal
	if f.Extra.Palette {
		switch f.Options.Format {
		case formatter.VT:
			for i, c := range t.Colors.Palette.Current {
				b = fmt.Appendf(b, "\x1b]4;%d;rgb:%02x/%02x/%02x\x1b\\", i, c.R, c.G, c.B)
			}
		case formatter.HTML:
			b = append(b, "<style>:root{"...)
			for i, c := range t.Colors.Palette.Current {
				b = fmt.Appendf(b, "--vt-palette-%d: #%02x%02x%02x;", i, c.R, c.G, c.B)
			}
			b = append(b, "}</style>"...)
		}
	}
	if f.Options.Format != formatter.VT {
		return b
	}

	if f.Extra.Modes {
		for m := range mode.All {
			v := t.Modes.Get(m)
			if v == t.Modes.GetDefault(m) {
				continue
			}
			prefix, suffix := "?", 'l'
			if m.ANSI() {
				prefix = ""
			}
			if v {
				suffix = 'h'
			}
			b = fmt.Appendf(b, "\x1b[%s%d%c", prefix, m.Value(), suffix)
		}
	}

	if f.Extra.Tabstops {
		b = append(b, "\x1b[3g"...)
		for x := range t.Cols {
			if t.Tabstops.Get(x) {
				b = fmt.Appendf(b, "\x1b[%dG\x1bH", x+1)
			}
		}
		b = append(b, "\x1b[H"...)
	}
	return b
}

func (f Formatter) appendAfter(b []byte) []byte {
	t := f.Terminal
	if f.Extra.Region {
		if t.Region.Top != 0 || t.Region.Bottom != t.Rows-1 {
			b = fmt.Appendf(b, "\x1b[%d;%dr", t.Region.Top+1, t.Region.Bottom+1)
		}
		if !t.fullWidth() {
			b = fmt.Appendf(b, "\x1b[%d;%ds", t.Region.Left+1, t.Region.Right+1)
		}
	}
	if f.Extra.Keyboard && t.Flags.ModifyOtherKeys2 {
		b = append(b, "\x1b[>4;2m"...)
	}
	if f.Extra.Pwd && t.Pwd != "" {
		b = append(b, "\x1b]7;"+t.Pwd+"\x1b\\"...)
	}
	return b
}
