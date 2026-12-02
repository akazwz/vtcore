package input

import (
	"math"
	"testing"

	"github.com/akazwz/vtcore/internal/kitty"
	"github.com/akazwz/vtcore/internal/mouse"
)

// The tables of tab, enter and escape are built in a loop; the source lists
// the entries. Their sequences, in order, as listed in the source.
func TestFunctionKeysCSI27(t *testing.T) {
	for _, c := range []struct {
		k    Key
		want []string
	}{
		{KeyTab, []string{
			"\x1b[Z", "\x1b\t", "\x1b[27;2;9~", "\x1b[27;3;9~",
			"\x1b[27;4;9~", "\x1b[27;5;9~", "\x1b[27;6;9~", "\x1b[27;7;9~", "\x1b[27;8;9~",
			"\x1b[27;9;9~", "\x1b[27;10;9~", "\x1b[27;11;9~", "\x1b[27;12;9~",
			"\x1b[27;13;9~", "\x1b[27;14;9~", "\x1b[27;15;9~", "\x1b[27;16;9~", "\t",
		}},
		{KeyEnter, []string{
			"\x1b[27;2;13~", "\x1b\r", "\x1b[27;3;13~",
			"\x1b[27;4;13~", "\x1b[27;5;13~", "\x1b[27;6;13~", "\x1b[27;7;13~", "\x1b[27;8;13~",
			"\x1b[27;9;13~", "\x1b[27;10;13~", "\x1b[27;11;13~", "\x1b[27;12;13~",
			"\x1b[27;13;13~", "\x1b[27;14;13~", "\x1b[27;15;13~", "\x1b[27;16;13~", "\r",
		}},
		{KeyEscape, []string{
			"\x1b[27;2;27~", "\x1b\x1b", "\x1b[27;3;27~",
			"\x1b[27;4;27~", "\x1b[27;5;27~", "\x1b[27;6;27~", "\x1b[27;7;27~", "\x1b[27;8;27~",
			"\x1b[27;9;27~", "\x1b[27;10;27~", "\x1b[27;11;27~", "\x1b[27;12;27~",
			"\x1b[27;13;27~", "\x1b[27;14;27~", "\x1b[27;15;27~", "\x1b[27;16;27~", "\x1b",
		}},
	} {
		got := functionKeys[c.k]
		if len(got) != len(c.want) {
			t.Fatalf("%v: %d entries, want %d", c.k, len(got), len(c.want))
		}
		for i, e := range got {
			if e.sequence != c.want[i] {
				t.Errorf("%v %d: %q, want %q", c.k, i, e.sequence, c.want[i])
			}
		}
	}
	// The mods of the CSI 27 entries are their code.
	for i, e := range functionKeys[KeyTab][4:17] {
		if e.mods != modifyOtherKeysMods[i+2] {
			t.Errorf("tab %d: mods %b", i, e.mods)
		}
	}
}

// The source crashes when a number of cells or pixels does not fit its
// integer: a cell of 0, or a position far away. Here they are clamped, and
// a cell of 0 is 1 pixel.
func TestMouseClamp(t *testing.T) {
	o := MouseOptions{Event: mouse.EventAny, Format: mouse.FormatSGR, AnyButtonPressed: true}
	for _, c := range []struct {
		size   Size
		x, y   float32
		format mouse.Format
		want   string
	}{
		{Size{Screen: PixelSize{100, 100}}, 5, 5, mouse.FormatSGR, "\x1b[<0;6;6M"},
		{Size{Screen: PixelSize{1 << 20, 1 << 20}, Cell: PixelSize{1, 1}}, 1e9, 1e9, mouse.FormatSGR,
			"\x1b[<0;65535;65535M"},
		{testSize(), 1e12, -1e12, mouse.FormatSGRPixels, "\x1b[<0;2147483647;-2147483648M"},
		{testSize(), float32(math.NaN()), 3, mouse.FormatSGR, "\x1b[<0;1;4M"},
	} {
		o.Size, o.Format = c.size, c.format
		if got := string(AppendMouse(nil, MouseEvent{Button: ButtonLeft, X: c.x, Y: c.y}, o)); got != c.want {
			t.Errorf("%+v: got %q, want %q", c, got, c.want)
		}
	}
}

// A codepoint that can not be encoded is not sent with the alt prefix, as
// the source.
func TestAltPrefixInvalidCodepoint(t *testing.T) {
	o := KeyOptions{AltEscPrefix: true}
	for _, cp := range []uint32{0xd800, 0x110000} {
		expectKey(t, appendLegacy, KeyEvent{Key: KeyA, Mods: Alt, UnshiftedCodepoint: cp}, o, "")
	}
	expectKey(t, appendLegacy, KeyEvent{Key: KeyA, Mods: Alt, UnshiftedCodepoint: 'a'}, o, "\x1ba")
}

// The cases of "coordinate conversion" in renderer/size.zig, which is not
// part of the reconciliation.
func TestToGrid(t *testing.T) {
	s := Size{Screen: PixelSize{100, 100}, Cell: PixelSize{5, 10}}
	cols, rows := s.grid()
	for _, c := range []struct {
		x, y   float64
		cx, cy int
	}{
		{0, 0, 0, 0},
		{6, 0, 1, 0},
		{6, 10, 1, 1},
		{-10, -10, 0, 0},
		{100_000, 100_000, cols - 1, rows - 1},
	} {
		if got := s.toGrid(c.x, c.y); got.X != c.cx || got.Y != c.cy {
			t.Errorf("(%v, %v): got %+v", c.x, c.y, got)
		}
	}
}

// The whole C0 table of ctrlSeq, as listed in the source. 'i', 'm' and '['
// are left to CSI u.
func TestCtrlSeqTable(t *testing.T) {
	want := map[byte]byte{
		' ': 0, '/': 31, '0': 48, '1': 49, '2': 0, '3': 27, '4': 28, '5': 29, '6': 30,
		'7': 31, '8': 127, '9': 57, '?': 127, '@': 0, '\\': 28, ']': 29, '^': 30, '_': 31,
		'a': 1, 'b': 2, 'c': 3, 'd': 4, 'e': 5, 'f': 6, 'g': 7, 'h': 8, 'j': 10, 'k': 11,
		'l': 12, 'n': 14, 'o': 15, 'p': 16, 'q': 17, 'r': 18, 's': 19, 't': 20, 'u': 21,
		'v': 22, 'w': 23, 'x': 24, 'y': 25, 'z': 26, '~': 30,
	}
	for ch := 0; ch < 0x80; ch++ {
		got, ok := ctrlSeq(KeyUnidentified, string(rune(ch)), 0, Ctrl)
		w, wok := want[byte(ch)]
		if ok != wok || got != w {
			t.Errorf("%q: got %d %v, want %d %v", rune(ch), got, ok, w, wok)
		}
	}
}

// The base layout key is reported only if the text is one codepoint.
func TestKittyBaseKeyOneCodepoint(t *testing.T) {
	o := KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAll | kitty.ReportAlternates}
	e := KeyEvent{Key: KeyC, UTF8: "\u0441", UnshiftedCodepoint: 0x441}
	expectKeyAll(t, appendKitty, e, o, "\x1b[1089::99u")
	e.UTF8 = "\u0441\u0301"
	expectKeyAll(t, appendKitty, e, o, "\x1b[1089u")
}

// In modifyOtherKeys mode 2, shift alone is encoded for 0x40 to 0x7F.
func TestModifyOtherKeysShiftLetter(t *testing.T) {
	o := KeyOptions{ModifyOtherKeys2: true}
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyA, Mods: Shift, UTF8: "A", UnshiftedCodepoint: 'a'}, o, "\x1b[27;2;65~")
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyDigit1, Mods: Shift, UTF8: "!", UnshiftedCodepoint: '1'}, o, "!")
}

// The unmodified sequences of the function keys.
func TestFunctionKeysPlain(t *testing.T) {
	for k, want := range map[Key]string{
		KeyF1: "\x1bOP", KeyF2: "\x1bOQ", KeyF3: "\x1bOR", KeyF4: "\x1bOS", KeyF5: "\x1b[15~",
		KeyF12: "\x1b[24~", KeyF25: "\x1b[46~",
	} {
		expectKeyAll(t, appendLegacy, KeyEvent{Key: k}, KeyOptions{}, want)
	}
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyF3, Mods: Shift}, KeyOptions{}, "\x1b[13;2~")
}
