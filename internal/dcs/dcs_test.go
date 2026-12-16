package dcs

import (
	"slices"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/parser"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/sgr"
)

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %q, want %q", any(got), any(want))
	}
}

func feed(h *Handler, inter, data string) Command {
	h.Hook(parser.DCS{Intermediates: []byte(inter), Final: 'q'})
	for _, c := range []byte(data) {
		h.Put(c)
	}
	return h.Unhook()
}

func keys(t *testing.T, data string, want ...string) {
	t.Helper()
	x, ok := feed(NewHandler(), "+", data).(XTGETTCAP)
	if got := slices.Collect(x.Keys()); !ok || !slices.Equal(got, want) {
		t.Fatalf("%q: got %q", data, got)
	}
}

// zig: terminal/dcs.zig: unknown DCS command
func TestUnknown(t *testing.T) {
	h := NewHandler()
	h.Hook(parser.DCS{Final: 'A'})
	eq(t, h.state, ignore)
	eq(t, h.Unhook(), nil)
	eq(t, h.state, inactive)
}

// zig: terminal/dcs.zig: XTGETTCAP command
func TestXTGETTCAP(t *testing.T) { keys(t, "536D756C78", "536D756C78") }

// zig: terminal/dcs.zig: XTGETTCAP mixed case
func TestXTGETTCAPMixedCase(t *testing.T) { keys(t, "536d756C78", "536D756C78") }

// zig: terminal/dcs.zig: XTGETTCAP command multiple keys
func TestXTGETTCAPKeys(t *testing.T) {
	keys(t, "536D756C78;536D756C78", "536D756C78", "536D756C78")
}

// zig: terminal/dcs.zig: XTGETTCAP command invalid data
func TestXTGETTCAPInvalid(t *testing.T) { keys(t, "who;536D756C78", "WHO", "536D756C78") }

// zig: terminal/dcs.zig: DECRQSS command
func TestDECRQSS(t *testing.T) { eq[Command](t, feed(NewHandler(), "$", "m"), RequestSGR) }

// The source expects no command after too many bytes.
//
// zig: terminal/dcs.zig: DECRQSS invalid command
func TestDECRQSSInvalid(t *testing.T) {
	h := NewHandler()
	eq[Command](t, feed(h, "$", "z"), RequestNone)
	// What does not fit is discarded.
	eq(t, feed(h, "$", "\" qq"), nil)
}

// zig: terminal/dcs.zig: DECRQSS XTQMODKEYS modifyOtherKeys
func TestDECRQSSModifyOtherKeys(t *testing.T) {
	h := NewHandler()
	eq[Command](t, feed(h, "$", ">4m"), RequestModifyOtherKeys)
	for _, v := range []string{">4;1m", ">4;2m"} {
		reply(t, RequestModifyOtherKeys, Settings{ModifyOtherKeys: v}, "\x1bP1$r"+v+"\x1b\\")
	}
}

// zig: terminal/dcs.zig: DECRQSS XTQMODKEYS unsupported resource
func TestDECRQSSModifyOtherResource(t *testing.T) {
	h := NewHandler()
	for _, v := range []string{">0m", ">1m", "?4m", ">4n"} {
		eq[Command](t, feed(h, "$", v), RequestNone)
	}
}

func style(attrs ...sgr.Attribute) (s page.Style) {
	for _, a := range attrs {
		s = s.WithAttribute(a)
	}
	return s
}

func reply(t *testing.T, r DECRQSS, s Settings, want string) {
	t.Helper()
	eq(t, string(r.Append(nil, s)), want)
}

// The source has the settings in a terminal.
//
// zig: terminal/dcs.zig: DECRQSS response encoding
func TestDECRQSSReply(t *testing.T) {
	s := Settings{Region: point.Region{Bottom: 23, Right: 79}}
	reply(t, RequestNone, s, "\x1bP0$r\x1b\\")
	reply(t, RequestSGR, s, "\x1bP1$r0m\x1b\\")

	s.Pen = style(sgr.Attribute{Kind: sgr.Bold}, sgr.Attribute{Kind: sgr.Underline, Underline: sgr.UnderlineCurly})
	reply(t, RequestSGR, s, "\x1bP1$r0;1;4:3m\x1b\\")

	s.CursorShape = screen.CursorUnderline
	reply(t, RequestDECSCUSR, s, "\x1bP1$r4 q\x1b\\")

	s.Region.Top, s.Region.Bottom = 4, 19
	reply(t, RequestDECSTBM, s, "\x1bP1$r5;20r\x1b\\")

	reply(t, RequestDECSLRM, s, "\x1bP0$r\x1b\\")
	s.LeftAndRightMargin = true
	s.Region.Left, s.Region.Right = 2, 69
	reply(t, RequestDECSLRM, s, "\x1bP1$r3;70s\x1b\\")
}

// The source also checks that it fits in a buffer of 256 bytes.
//
// zig: terminal/dcs.zig: DECRQSS largest response fits fixed buffer
func TestDECRQSSLargest(t *testing.T) {
	white := color.RGB{R: 255, G: 255, B: 255}
	s := page.Style{
		Fg: page.RGBColor(white), Bg: page.RGBColor(white),
		Flags: page.Bold | page.Faint | page.Italic | page.UnderlineFlags(sgr.UnderlineDashed) |
			page.Blink | page.Inverse | page.Invisible | page.Strikethrough | page.Overline,
	}
	reply(t, RequestSGR, Settings{Pen: s}, "\x1bP1$r0;1;2;3;4:5;53;5;7;8;9"+
		";38:2::255:255:255;48:2::255:255:255m\x1b\\")
}

// The rest is not from Ghostty.

func TestKeys(t *testing.T) {
	keys(t, "")
	keys(t, ";", "")
	keys(t, "a;", "A")
	keys(t, ";a", "", "A")
	keys(t, "a;;b", "A", "", "B")
	keys(t, "{z\xe9", "{Z\xe9")
}

func TestHook(t *testing.T) {
	for _, d := range []parser.DCS{
		{Intermediates: []byte("+"), Final: 'p'}, {Intermediates: []byte("$"), Final: 'r'},
		{Intermediates: []byte("!"), Final: 'q'}, {Intermediates: []byte("++"), Final: 'q'},
		{Final: 'q'},
		// The control mode of tmux is not supported.
		{Params: []uint16{1000}, Final: 'p'},
	} {
		h := NewHandler()
		h.Hook(d)
		h.Put('m')
		eq(t, h.Unhook(), nil)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	h := NewHandler()
	h.Hook(parser.DCS{Final: 'q'})
	h.Hook(parser.DCS{Final: 'q'})
}

func TestRequests(t *testing.T) {
	for in, want := range map[string]DECRQSS{
		"": RequestNone, "m": RequestSGR, "r": RequestDECSTBM, "s": RequestDECSLRM,
		" q": RequestDECSCUSR, "q": RequestNone, " r": RequestNone, "mm": RequestNone, "\"p": RequestNone,
	} {
		eq[Command](t, feed(NewHandler(), "$", in), want)
	}
}

func TestMaxBytes(t *testing.T) {
	h := NewHandler()
	eq(t, h.MaxBytes, 1<<20)
	h.MaxBytes = 4
	eq[Command](t, feed(h, "+", "abcd"), XTGETTCAP("ABCD"))
	eq(t, feed(h, "+", "abcde"), nil)
	eq(t, feed(h, "+", "abcdefgh"), nil)
	eq[Command](t, feed(h, "+", strings.Repeat("a", 3)), XTGETTCAP("AAA"))
	// Put and Unhook do nothing outside.
	h.Put('x')
	eq(t, h.Unhook(), nil)
	eq[Command](t, feed(h, "+", "a"), XTGETTCAP("A"))
}

func TestCursorReply(t *testing.T) {
	for shape, n := range map[screen.CursorStyle]byte{
		screen.CursorBlock: '1', screen.CursorBlockHollow: '1', screen.CursorUnderline: '3', screen.CursorBar: '5',
	} {
		reply(t, RequestDECSCUSR, Settings{CursorShape: shape, CursorBlink: true}, "\x1bP1$r"+string(n)+" q\x1b\\")
		reply(t, RequestDECSCUSR, Settings{CursorShape: shape}, "\x1bP1$r"+string(n+1)+" q\x1b\\")
	}
}

// TestAttributes has the cases of a test of Terminal, and colors of the palette.
func TestAttributes(t *testing.T) {
	for want, s := range map[string]page.Style{
		"0":                  {},
		"0;38:2::1:2:3":      {Fg: page.RGBColor(color.RGB{R: 1, G: 2, B: 3})},
		"0;1;48:2::1:2:3":    {Flags: page.Bold, Bg: page.RGBColor(color.RGB{R: 1, G: 2, B: 3})},
		"0;4":                {Flags: page.UnderlineFlags(sgr.UnderlineSingle)},
		"0;4:2":              {Flags: page.UnderlineFlags(sgr.UnderlineDouble)},
		"0;4:3":              {Flags: page.UnderlineFlags(sgr.UnderlineCurly)},
		"0;4:4":              {Flags: page.UnderlineFlags(sgr.UnderlineDotted)},
		"0;4:5":              {Flags: page.UnderlineFlags(sgr.UnderlineDashed)},
		"0;2;53":             {Flags: page.Faint | page.Overline},
		"0;3;5;7":            {Flags: page.Italic | page.Blink | page.Inverse},
		"0;8;9":              {Flags: page.Invisible | page.Strikethrough},
		"0;30;40":            {Fg: page.PaletteColor(0), Bg: page.PaletteColor(0)},
		"0;37;47":            {Fg: page.PaletteColor(7), Bg: page.PaletteColor(7)},
		"0;90;100":           {Fg: page.PaletteColor(8), Bg: page.PaletteColor(8)},
		"0;97;107":           {Fg: page.PaletteColor(15), Bg: page.PaletteColor(15)},
		"0;38:5:16;48:5:255": {Fg: page.PaletteColor(16), Bg: page.PaletteColor(255)},
	} {
		eq(t, string(AppendAttributes(nil, s)), want)
	}
}
