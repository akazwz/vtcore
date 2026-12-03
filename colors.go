package vtcore

import (
	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/report"
	"github.com/akazwz/vtcore/internal/terminal"
)

// Colors are the default colors of a terminal, as an embedder's theme sets
// them. Programs can still override each one (OSC 4, 10, 11, 12) and reset it
// back to the default; queries are answered with the override, or else the
// default. A nil color is unset: queries for it get no answer.
type Colors struct {
	Foreground, Background, Cursor *RGB

	// Palette is the 256 color palette. nil is the xterm palette.
	Palette *[256]RGB
}

// SetColors changes the default colors and keeps what programs overrode, like
// a terminal whose theme changed. It must not be called from an event.
func (t *Terminal) SetColors(c Colors) {
	defer t.begin()()
	tc := &t.terminal.Colors
	setDefault(&tc.Foreground, c.Foreground)
	setDefault(&tc.Background, c.Background)
	setDefault(&tc.Cursor, c.Cursor)
	if c.Palette != nil {
		tc.Palette.ChangeDefault(color.Palette(rgbPalette(c.Palette)))
	} else {
		tc.Palette.ChangeDefault(*color.Default)
	}
	t.terminal.Flags.Dirty.Palette = true
}

// DefaultColors returns the default colors, without what programs overrode.
func (t *Terminal) DefaultColors() Colors {
	tc := &t.terminal.Colors
	var out Colors
	out.Foreground = defaultOf(&tc.Foreground)
	out.Background = defaultOf(&tc.Background)
	out.Cursor = defaultOf(&tc.Cursor)
	if orig := tc.Palette.Original(); orig != color.Default {
		p := new([256]RGB)
		for i, c := range orig {
			p[i] = RGB(c)
		}
		out.Palette = p
	}
	return out
}

func setDefault(d *color.DynamicRGB, c *RGB) {
	if c == nil {
		d.Default, d.HasDefault = color.RGB{}, false
		return
	}
	d.Default, d.HasDefault = color.RGB(*c), true
}

func defaultOf(d *color.DynamicRGB) *RGB {
	if !d.HasDefault {
		return nil
	}
	c := RGB(d.Default)
	return &c
}

func rgbPalette(p *[256]RGB) (out [256]color.RGB) {
	for i, c := range p {
		out[i] = color.RGB(c)
	}
	return out
}

func terminalColors(c Colors, o *terminal.Options) {
	setDefault(&o.Foreground, c.Foreground)
	setDefault(&o.Background, c.Background)
	setDefault(&o.CursorColor, c.Cursor)
	if c.Palette != nil {
		p := color.Palette(rgbPalette(c.Palette))
		o.Palette = &p
	}
}

// ColorScheme is whether the terminal is shown light or dark, which programs
// can ask with CSI ? 996 n and follow with mode 2031.
type ColorScheme uint8

// Color schemes. ColorSchemeUnknown answers no queries.
const (
	ColorSchemeUnknown ColorScheme = iota
	ColorSchemeLight
	ColorSchemeDark
)

// SetColorScheme sets the color scheme. If it changed and a program enabled
// mode 2031, the program is told through [Events.Reply]. It must not be called
// from an event.
func (t *Terminal) SetColorScheme(s ColorScheme) {
	defer t.begin()()
	if s == t.scheme {
		return
	}
	t.scheme = s
	if r, ok := t.colorScheme(); ok && t.terminal.Modes.Get(mode.ReportColorScheme) && t.handler.Effects.WritePTY != nil {
		t.handler.Effects.WritePTY(r.Append(nil))
	}
}

// ColorScheme returns the color scheme.
func (t *Terminal) ColorScheme() ColorScheme { return t.scheme }

func (t *Terminal) colorScheme() (report.ColorScheme, bool) {
	switch t.scheme {
	case ColorSchemeLight:
		return report.Light, true
	case ColorSchemeDark:
		return report.Dark, true
	}
	return 0, false
}

// GeneratePalette builds a 256 color palette from the 16 colors of a theme
// and its background and foreground: the 6x6x6 cube and the gray ramp are
// interpolated between them in CIELAB, so that programs using 256 colors fit
// the theme. On a light theme the cube still runs from dark to light.
func GeneratePalette(base [16]RGB, bg, fg RGB) [256]RGB {
	var p color.Palette
	copy(p[:], color.Default[:])
	for i, c := range base {
		p[i] = color.RGB(c)
	}
	out := color.Generate256(&p, color.PaletteMask{}, color.RGB(bg), color.RGB(fg), false)
	var res [256]RGB
	for i, c := range out {
		res[i] = RGB(c)
	}
	return res
}
