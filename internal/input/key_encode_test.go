package input

import (
	"testing"

	"github.com/akazwz/vtcore/internal/kitty"
)

// allKittyFlags are all the flags of the Kitty protocol.
const allKittyFlags = kitty.Disambiguate | kitty.ReportEvents | kitty.ReportAlternates |
	kitty.ReportAll | kitty.ReportAssociated

// expectKeyTail is expectKeyAll for tests that compare the output without
// its first byte, as the source does with actual[1..].
func expectKeyTail(t *testing.T, f keyEncoder, e KeyEvent, o KeyOptions, want string) {
	t.Helper()
	for _, mac := range []bool{false, true} {
		o.MacOS = mac
		got := string(f(nil, e, o))
		if len(got) == 0 || got[1:] != want {
			t.Errorf("MacOS=%v: got %q, want %q after the first byte", mac, got, want)
		}
	}
}

// zig: input/key_encode.zig: modifier sequence values
// Both tests of this name, the one of CsiUMods and the one of KittyMods.
func TestModifierSequenceValues(t *testing.T) {
	csi := []struct {
		mods Mods
		want int
	}{
		{0, 1},
		{Shift, 2},
		{Alt, 3},
		{Ctrl, 5},
		{Alt | Shift, 4},
		{Ctrl | Shift, 6},
		{Alt | Ctrl, 7},
		{Alt | Ctrl | Shift, 8},
	}
	for _, c := range csi {
		if got := csiUMods(c.mods); got != c.want {
			t.Errorf("csiUMods(%v) = %d, want %d", c.mods, got, c.want)
		}
	}
	kit := []struct {
		mods kittyMods
		want int
	}{
		{0, 1},
		{kittyShift, 2},
		{kittyAlt, 3},
		{kittyCtrl, 5},
		{kittyAlt | kittyShift, 4},
		{kittyCtrl | kittyShift, 6},
		{kittyAlt | kittyCtrl, 7},
		{kittyAlt | kittyCtrl | kittyShift, 8},
	}
	for _, c := range kit {
		if got := c.mods.seq(); got != c.want {
			t.Errorf("kittyMods(%v).seq() = %d, want %d", c.mods, got, c.want)
		}
	}
}

func expectSeq(t *testing.T, s kittySequence, want string) {
	t.Helper()
	if got := string(s.append(nil)); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// zig: input/key_encode.zig: KittySequence: backspace
func TestKittySequenceBackspace(t *testing.T) {
	expectSeq(t, kittySequence{key: 127, final: 'u'}, "\x1B[127u")
	expectSeq(t, kittySequence{key: 127, final: 'u', event: kittyRelease}, "\x1B[127;1:3u")
	expectSeq(t, kittySequence{key: 127, final: 'u', mods: kittyShift}, "\x1B[127;2u")
}

// zig: input/key_encode.zig: KittySequence: text
func TestKittySequenceText(t *testing.T) {
	expectSeq(t, kittySequence{key: 127, final: 'u', text: "A"}, "\x1B[127;;65u")
	expectSeq(t, kittySequence{key: 127, final: 'u', event: kittyRelease, text: "A"}, "\x1B[127;1:3;65u")
	expectSeq(t, kittySequence{key: 127, final: 'u', mods: kittyShift, text: "A"}, "\x1B[127;2;65u")
}

// zig: input/key_encode.zig: KittySequence: text with control characters
func TestKittySequenceTextWithControlCharacters(t *testing.T) {
	expectSeq(t, kittySequence{key: 127, final: 'u', text: "\n"}, "\x1b[127u")
	expectSeq(t, kittySequence{key: 127, final: 'u', text: "A\n"}, "\x1b[127;;65u")
}

// zig: input/key_encode.zig: KittySequence: special no mods
func TestKittySequenceSpecialNoMods(t *testing.T) {
	expectSeq(t, kittySequence{key: 1, final: 'A'}, "\x1B[A")
}

// zig: input/key_encode.zig: KittySequence: special mods only
func TestKittySequenceSpecialModsOnly(t *testing.T) {
	expectSeq(t, kittySequence{key: 1, final: 'A', mods: kittyShift}, "\x1B[1;2A")
}

// zig: input/key_encode.zig: KittySequence: special mods and event
func TestKittySequenceSpecialModsAndEvent(t *testing.T) {
	expectSeq(t, kittySequence{key: 1, final: 'A', event: kittyRelease, mods: kittyShift}, "\x1B[1;2:3A")
}

// zig: input/key_encode.zig: kitty: plain text
func TestKittyPlainText(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyA, UTF8: "abcd"},
		KeyOptions{KittyFlags: kitty.Disambiguate}, "abcd")
}

// zig: input/key_encode.zig: kitty: repeat with just disambiguate
func TestKittyRepeatWithJustDisambiguate(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyA, Action: Repeat, UTF8: "a"},
		KeyOptions{KittyFlags: kitty.Disambiguate}, "a")
}

// zig: input/key_encode.zig: kitty: enter, backspace, tab
func TestKittyEnterBackspaceTab(t *testing.T) {
	dis := kitty.Disambiguate
	ev := dis | kitty.ReportEvents
	all := ev | kitty.ReportAll
	cases := []struct {
		e    KeyEvent
		o    KeyOptions
		want string
	}{
		{KeyEvent{Key: KeyEnter}, KeyOptions{KittyFlags: dis}, "\r"},
		// DECBKM reset
		{KeyEvent{Key: KeyBackspace}, KeyOptions{KittyFlags: dis, BackarrowKeyMode: false}, "\x7f"},
		// DECBKM set (Kitty does not support DECBKM so there should be no change)
		{KeyEvent{Key: KeyBackspace}, KeyOptions{KittyFlags: dis, BackarrowKeyMode: true}, "\x7f"},
		{KeyEvent{Key: KeyTab}, KeyOptions{KittyFlags: dis}, "\t"},

		// No release events if "report_all" is not set
		{KeyEvent{Action: Release, Key: KeyEnter}, KeyOptions{KittyFlags: ev}, ""},
		{KeyEvent{Action: Release, Key: KeyBackspace}, KeyOptions{KittyFlags: ev}, ""},
		{KeyEvent{Action: Release, Key: KeyTab}, KeyOptions{KittyFlags: ev}, ""},

		// Release events if "report_all" is set
		{KeyEvent{Action: Release, Key: KeyEnter}, KeyOptions{KittyFlags: all}, "\x1b[13;1:3u"},
		{KeyEvent{Action: Release, Key: KeyBackspace}, KeyOptions{KittyFlags: all}, "\x1b[127;1:3u"},
		{KeyEvent{Action: Release, Key: KeyTab}, KeyOptions{KittyFlags: all}, "\x1b[9;1:3u"},
	}
	for _, c := range cases {
		expectKeyAll(t, appendKitty, c.e, c.o, c.want)
	}
}

// zig: input/key_encode.zig: kitty: shift+backspace emits CSI u
func TestKittyShiftBackspaceEmitsCSIU(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyBackspace, Mods: Shift},
		KeyOptions{KittyFlags: kitty.Disambiguate}, "\x1b[127;2u")
}

// zig: input/key_encode.zig: kitty: alt+backspace emits CSI u
func TestKittyAltBackspaceEmitsCSIU(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyBackspace, Mods: Alt, ConsumedMods: Alt},
		KeyOptions{KittyFlags: kitty.Disambiguate}, "\x1b[127;3u")
}

// zig: input/key_encode.zig: kitty: shift+enter emits CSI u
func TestKittyShiftEnterEmitsCSIU(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyEnter, Mods: Shift},
		KeyOptions{KittyFlags: kitty.Disambiguate}, "\x1b[13;2u")
}

// zig: input/key_encode.zig: kitty: shift+tab emits CSI u
func TestKittyShiftTabEmitsCSIU(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyTab, Mods: Shift},
		KeyOptions{KittyFlags: kitty.Disambiguate}, "\x1b[9;2u")
}

// zig: input/key_encode.zig: kitty: enter with all flags
func TestKittyEnterWithAllFlags(t *testing.T) {
	expectKeyTail(t, appendKitty, KeyEvent{Key: KeyEnter},
		KeyOptions{KittyFlags: allKittyFlags}, "[13u")
}

// zig: input/key_encode.zig: kitty: ctrl with all flags
func TestKittyCtrlWithAllFlags(t *testing.T) {
	expectKeyTail(t, appendKitty, KeyEvent{Key: KeyControlLeft, Mods: Ctrl},
		KeyOptions{KittyFlags: allKittyFlags}, "[57442;5u")
}

// zig: input/key_encode.zig: kitty: ctrl release with ctrl mod set
func TestKittyCtrlReleaseWithCtrlModSet(t *testing.T) {
	expectKeyTail(t, appendKitty, KeyEvent{Action: Release, Key: KeyControlLeft, Mods: Ctrl},
		KeyOptions{KittyFlags: allKittyFlags}, "[57442;5:3u")
}

// zig: input/key_encode.zig: kitty: delete
func TestKittyDelete(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyDelete, UTF8: "\x7F"},
		KeyOptions{KittyFlags: kitty.Disambiguate}, "\x1b[3~")
}

// zig: input/key_encode.zig: kitty: composing with no modifier
func TestKittyComposingWithNoModifier(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyA, Mods: Shift, Composing: true},
		KeyOptions{KittyFlags: kitty.Disambiguate}, "")
}

// zig: input/key_encode.zig: kitty: composing with modifier
func TestKittyComposingWithModifier(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyShiftLeft, Mods: Shift, Composing: true},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAll}, "\x1b[57441;2u")
}

// zig: input/key_encode.zig: kitty: composed text with report all
func TestKittyComposedTextWithReportAll(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyUnidentified, UTF8: "\xc3\xbb"}, // û
		KeyOptions{KittyFlags: allKittyFlags}, "\xc3\xbb")
}

// zig: input/key_encode.zig: kitty: text fallback on release
func TestKittyTextFallbackOnRelease(t *testing.T) {
	for _, reportAll := range []bool{false, true} {
		flags := kitty.Disambiguate | kitty.ReportEvents | kitty.ReportAlternates | kitty.ReportAssociated
		if reportAll {
			flags |= kitty.ReportAll
		}
		expectKeyAll(t, appendKitty, KeyEvent{Action: Release, Key: KeyUnidentified, Mods: Shift, UTF8: "!"},
			KeyOptions{KittyFlags: flags}, "")
	}
}

// zig: input/key_encode.zig: kitty: text fallback on repeat
func TestKittyTextFallbackOnRepeat(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Action: Repeat, Key: KeyUnidentified, Mods: Shift, UTF8: "!"},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportEvents | kitty.ReportAlternates | kitty.ReportAssociated},
		"!")
}

// zig: input/key_encode.zig: kitty: shift+a on US keyboard
func TestKittyShiftAOnUSKeyboard(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyA, Mods: Shift, UTF8: "A", UnshiftedCodepoint: 97},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAlternates}, "\x1b[97:65;2u")
}

// zig: input/key_encode.zig: kitty: matching unshifted codepoint
func TestKittyMatchingUnshiftedCodepoint(t *testing.T) {
	// Not a valid encoding: a hypothetical one to test the logic around
	// matching unshifted codepoints, as the source says.
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyA, Mods: Shift, UTF8: "A", UnshiftedCodepoint: 65},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAlternates}, "\x1b[65::97;2u")
}

// zig: input/key_encode.zig: kitty: report alternates with caps
func TestKittyReportAlternatesWithCaps(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyJ, Mods: CapsLock, UTF8: "J", UnshiftedCodepoint: 106},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAll | kitty.ReportAlternates | kitty.ReportAssociated},
		"\x1b[106;65;74u")
}

// zig: input/key_encode.zig: kitty: report alternates colon (shift+';')
func TestKittyReportAlternatesColonShiftSemicolon(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeySemicolon, Mods: Shift, UTF8: ":", UnshiftedCodepoint: ';'},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAll | kitty.ReportAlternates | kitty.ReportAssociated},
		"\x1b[59:58;2;58u")
}

// zig: input/key_encode.zig: kitty: report alternates with ru layout
func TestKittyReportAlternatesWithRuLayout(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeySemicolon, UTF8: "ч", UnshiftedCodepoint: 1095},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAll | kitty.ReportAlternates | kitty.ReportAssociated},
		"\x1b[1095::59;;1095u")
}

// zig: input/key_encode.zig: kitty: report alternates with ru layout shifted
func TestKittyReportAlternatesWithRuLayoutShifted(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeySemicolon, Mods: Shift, UTF8: "Ч", UnshiftedCodepoint: 1095},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAll | kitty.ReportAlternates | kitty.ReportAssociated},
		"\x1b[1095:1063:59;2;1063u")
}

// zig: input/key_encode.zig: kitty: report alternates with ru layout caps lock
func TestKittyReportAlternatesWithRuLayoutCapsLock(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeySemicolon, Mods: CapsLock, UTF8: "Ч", UnshiftedCodepoint: 1095},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAll | kitty.ReportAlternates | kitty.ReportAssociated},
		"\x1b[1095::59;65;1063u")
}

// zig: input/key_encode.zig: kitty: report alternates with hu layout release
func TestKittyReportAlternatesWithHuLayoutRelease(t *testing.T) {
	expectKeyTail(t, appendKitty, KeyEvent{Action: Release, Key: KeyBracketLeft, Mods: Ctrl, UnshiftedCodepoint: 337},
		KeyOptions{KittyFlags: allKittyFlags}, "[337::91;5:3u")
}

// zig: input/key_encode.zig: kitty: up arrow with utf8
func TestKittyUpArrowWithUTF8(t *testing.T) {
	// macOS generates utf8 text for arrow keys.
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyArrowUp, UTF8: "\x1e"},
		KeyOptions{KittyFlags: kitty.Disambiguate}, "\x1b[A")
}

// zig: input/key_encode.zig: kitty: shift+tab
func TestKittyShiftTab(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyTab, Mods: Shift},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAlternates}, "\x1b[9;2u")
}

// zig: input/key_encode.zig: kitty: left shift
func TestKittyLeftShift(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyShiftLeft},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAlternates}, "")
}

// zig: input/key_encode.zig: kitty: left shift with report all
func TestKittyLeftShiftWithReportAll(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyShiftLeft},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAll}, "\x1b[57441u")
}

// zig: input/key_encode.zig: kitty: report associated with alt text on macOS with option
func TestKittyReportAssociatedWithAltTextOnMacOSWithOption(t *testing.T) {
	// Only runs on macOS in the source.
	expectKey(t, appendKitty, KeyEvent{Key: KeyW, Mods: Alt, UTF8: "∑", UnshiftedCodepoint: 119},
		KeyOptions{
			MacOS:       true,
			KittyFlags:  kitty.Disambiguate | kitty.ReportAll | kitty.ReportAlternates | kitty.ReportAssociated,
			OptionAsAlt: OptionAsAltNone,
		}, "\x1b[119;3;8721u")
}

// zig: input/key_encode.zig: kitty: report associated with alt text on macOS with alt
func TestKittyReportAssociatedWithAltTextOnMacOSWithAlt(t *testing.T) {
	// Only runs on macOS in the source.
	o := KeyOptions{
		MacOS:       true,
		KittyFlags:  kitty.Disambiguate | kitty.ReportAll | kitty.ReportAlternates | kitty.ReportAssociated,
		OptionAsAlt: OptionAsAltBoth,
	}
	// With Alt modifier
	expectKey(t, appendKitty, KeyEvent{Key: KeyW, Mods: Alt, UTF8: "∑", UnshiftedCodepoint: 119}, o, "\x1b[119;3u")
	// Without Alt modifier
	expectKey(t, appendKitty, KeyEvent{Key: KeyW, UTF8: "∑", UnshiftedCodepoint: 119}, o, "\x1b[119;;8721u")
}

// zig: input/key_encode.zig: kitty: report associated with modifiers
func TestKittyReportAssociatedWithModifiers(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyJ, Mods: Ctrl, UTF8: "j", UnshiftedCodepoint: 106},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAll | kitty.ReportAlternates | kitty.ReportAssociated},
		"\x1b[106;5u")
}

// zig: input/key_encode.zig: kitty: report associated
func TestKittyReportAssociated(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyJ, Mods: Shift, UTF8: "J", UnshiftedCodepoint: 106},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAll | kitty.ReportAlternates | kitty.ReportAssociated},
		"\x1b[106:74;2;74u")
}

// zig: input/key_encode.zig: kitty: report associated on release
func TestKittyReportAssociatedOnRelease(t *testing.T) {
	expectKeyTail(t, appendKitty, KeyEvent{Action: Release, Key: KeyJ, Mods: Shift, UTF8: "J", UnshiftedCodepoint: 106},
		KeyOptions{KittyFlags: allKittyFlags}, "[106:74;2:3u")
}

// zig: input/key_encode.zig: kitty: alternates omit control characters
func TestKittyAlternatesOmitControlCharacters(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyDelete, UTF8: "\x7F"},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAlternates | kitty.ReportAll}, "\x1b[3~")
}

// zig: input/key_encode.zig: kitty: enter with utf8 (dead key state)
func TestKittyEnterWithUTF8DeadKeyState(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyEnter, UTF8: "A", UnshiftedCodepoint: 0x0D},
		KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportAlternates | kitty.ReportAll}, "A")
}

// zig: input/key_encode.zig: kitty: keypad number
func TestKittyKeypadNumber(t *testing.T) {
	expectKeyTail(t, appendKitty, KeyEvent{Key: KeyNumpad1, UTF8: "1"},
		KeyOptions{KittyFlags: allKittyFlags}, "[57400;;49u")
}

// zig: input/key_encode.zig: kitty: backspace with utf8 (dead key state)
func TestKittyBackspaceWithUTF8DeadKeyState(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyBackspace, UTF8: "A", UnshiftedCodepoint: 0x0D},
		KeyOptions{KittyFlags: allKittyFlags}, "")
}

// zig: input/key_encode.zig: legacy: backspace with utf8 (dead key state)
func TestLegacyBackspaceWithUTF8DeadKeyState(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyBackspace, UTF8: "A", UnshiftedCodepoint: 0x0D},
		KeyOptions{}, "")
}

// zig: input/key_encode.zig: kitty: backspace (DECBKM reset) (report_all: true)
func TestKittyBackspaceDECBKMResetReportAll(t *testing.T) {
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyBackspace},
		KeyOptions{KittyFlags: allKittyFlags, BackarrowKeyMode: false}, "\x1b[127u")
}

// zig: input/key_encode.zig: kitty: backspace (DECBKM set) (report_all: true)
func TestKittyBackspaceDECBKMSetReportAll(t *testing.T) {
	// Kitty does not support DECBKM so there should be no difference.
	expectKeyAll(t, appendKitty, KeyEvent{Key: KeyBackspace},
		KeyOptions{KittyFlags: allKittyFlags, BackarrowKeyMode: true}, "\x1b[127u")
}

// zig: input/key_encode.zig: legacy: enter with utf8 (dead key state)
func TestLegacyEnterWithUTF8DeadKeyState(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyEnter, UTF8: "A", UnshiftedCodepoint: 0x0D},
		KeyOptions{}, "A")
}

// zig: input/key_encode.zig: legacy: esc with utf8 (dead key state)
func TestLegacyEscWithUTF8DeadKeyState(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyEscape, UTF8: "A", UnshiftedCodepoint: 0x0D},
		KeyOptions{}, "A")
}

// zig: input/key_encode.zig: legacy: alt+escape with modify other state 2
func TestLegacyAltEscapeWithModifyOtherState2(t *testing.T) {
	e := KeyEvent{Key: KeyEscape, Mods: Alt}
	expectKeyAll(t, appendLegacy, e, KeyOptions{}, "\x1b\x1b")
	expectKeyAll(t, appendLegacy, e, KeyOptions{ModifyOtherKeys2: true}, "\x1b[27;3;27~")
}

// zig: input/key_encode.zig: legacy: ctrl+shift+minus (underscore on US)
func TestLegacyCtrlShiftMinusUnderscoreOnUS(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyMinus, Mods: Ctrl | Shift, UTF8: "_"},
		KeyOptions{}, "\x1F")
}

// zig: input/key_encode.zig: legacy: ctrl+alt+c
func TestLegacyCtrlAltC(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyC, Mods: Ctrl | Alt, UTF8: "c"},
		KeyOptions{}, "\x1b\x03")
}

// zig: input/key_encode.zig: legacy: alt+c
func TestLegacyAltC(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyC, UTF8: "c", Mods: Alt},
		KeyOptions{AltEscPrefix: true, OptionAsAlt: OptionAsAltBoth}, "\x1Bc")
}

// zig: input/key_encode.zig: legacy: alt+e only unshifted
func TestLegacyAltEOnlyUnshifted(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyE, UnshiftedCodepoint: 'e', Mods: Alt},
		KeyOptions{AltEscPrefix: true, OptionAsAlt: OptionAsAltBoth}, "\x1Be")
}

// zig: input/key_encode.zig: legacy: alt+unicode
func TestLegacyAltUnicode(t *testing.T) {
	cases := []struct {
		text      string
		codepoint uint32
		want      string
	}{
		{"é", 'é', "\x1B" + "é"},
		{"ő", 'ő', "\x1B" + "ő"},
		{"界", '界', "\x1B" + "界"},
		{"😀", '😀', "\x1B" + "😀"},
	}
	for _, c := range cases {
		expectKeyAll(t, appendLegacy,
			KeyEvent{Key: KeyUnidentified, UTF8: c.text, UnshiftedCodepoint: c.codepoint, Mods: Alt},
			KeyOptions{AltEscPrefix: true, OptionAsAlt: OptionAsAltBoth}, c.want)
	}
}

// zig: input/key_encode.zig: legacy: alt+unicode only unshifted
func TestLegacyAltUnicodeOnlyUnshifted(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyUnidentified, UnshiftedCodepoint: '界', Mods: Alt},
		KeyOptions{AltEscPrefix: true, OptionAsAlt: OptionAsAltBoth}, "\x1B"+"界")
}

// zig: input/key_encode.zig: legacy: alt+unicode without unshifted
func TestLegacyAltUnicodeWithoutUnshifted(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyUnidentified, UTF8: "😀", Mods: Alt},
		KeyOptions{AltEscPrefix: true, OptionAsAlt: OptionAsAltBoth}, "\x1B"+"😀")
}

// zig: input/key_encode.zig: legacy: alt+x macos
func TestLegacyAltXMacOS(t *testing.T) {
	// Only runs on macOS in the source.
	expectKey(t, appendLegacy, KeyEvent{Key: KeyC, UTF8: "≈", UnshiftedCodepoint: 'c', Mods: Alt},
		KeyOptions{MacOS: true, AltEscPrefix: true, OptionAsAlt: OptionAsAltBoth}, "\x1Bc")
}

// zig: input/key_encode.zig: legacy: shift+alt+. macos
func TestLegacyShiftAltPeriodMacOS(t *testing.T) {
	// Only runs on macOS in the source.
	expectKey(t, appendLegacy, KeyEvent{Key: KeyPeriod, UTF8: ">", UnshiftedCodepoint: '.', Mods: Alt | Shift},
		KeyOptions{MacOS: true, AltEscPrefix: true, OptionAsAlt: OptionAsAltBoth}, "\x1B>")
}

// zig: input/key_encode.zig: legacy: alt+ф
func TestLegacyAltCyrillicEf(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyF, UTF8: "ф", Mods: Alt},
		KeyOptions{AltEscPrefix: true, OptionAsAlt: OptionAsAltBoth}, "\x1B"+"ф")
}

// zig: input/key_encode.zig: legacy: ctrl+c
func TestLegacyCtrlC(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyC, Mods: Ctrl, UTF8: "c"}, KeyOptions{}, "\x03")
}

// zig: input/key_encode.zig: legacy: ctrl+space
func TestLegacyCtrlSpace(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeySpace, Mods: Ctrl, UTF8: " "}, KeyOptions{}, "\x00")
}

// zig: input/key_encode.zig: legacy: ctrl+shift+backspace
func TestLegacyCtrlShiftBackspace(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyBackspace, Mods: Ctrl | Shift}, KeyOptions{}, "\x08")
}

// zig: input/key_encode.zig: legacy: ctrl+alt+shift+backspace
func TestLegacyCtrlAltShiftBackspace(t *testing.T) {
	e := KeyEvent{Key: KeyBackspace, Mods: Ctrl | Alt | Shift}
	expectKeyAll(t, appendLegacy, e, KeyOptions{}, "\x1b\x08")
	expectKeyAll(t, appendLegacy, e, KeyOptions{ModifyOtherKeys2: true}, "\x1b[27;8;127~")
}

// zig: input/key_encode.zig: legacy: backspace (DECBKM reset)
func TestLegacyBackspaceDECBKMReset(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyBackspace}, KeyOptions{BackarrowKeyMode: false}, "\x7f")
}

// zig: input/key_encode.zig: legacy: backspace (DECBKM reset, with ctrl)
func TestLegacyBackspaceDECBKMResetWithCtrl(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyBackspace, Mods: Ctrl}, KeyOptions{BackarrowKeyMode: false}, "\x08")
}

// zig: input/key_encode.zig: legacy: backspace (DECBKM set)
func TestLegacyBackspaceDECBKMSet(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyBackspace}, KeyOptions{BackarrowKeyMode: true}, "\x08")
}

// zig: input/key_encode.zig: legacy: backspace (DECBKM set, with ctrl)
func TestLegacyBackspaceDECBKMSetWithCtrl(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyBackspace, Mods: Ctrl}, KeyOptions{BackarrowKeyMode: true}, "\x7f")
}

// zig: input/key_encode.zig: legacy: ctrl+shift+char with modify other state 2
func TestLegacyCtrlShiftCharWithModifyOtherState2(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyH, Mods: Ctrl | Shift, UTF8: "H"},
		KeyOptions{ModifyOtherKeys2: true}, "\x1b[27;6;72~")
}

// zig: input/key_encode.zig: legacy: ctrl+char with modify other state 2
func TestLegacyCtrlCharWithModifyOtherState2(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyP, Mods: Ctrl, UTF8: "p"},
		KeyOptions{ModifyOtherKeys2: true}, "\x1b[27;5;112~")
}

// zig: input/key_encode.zig: legacy: ctrl+char without modify other state 2
func TestLegacyCtrlCharWithoutModifyOtherState2(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyP, Mods: Ctrl, UTF8: "p"}, KeyOptions{}, "\x10")
}

// zig: input/key_encode.zig: legacy: ctrl+shift+char with modify other state 2 and consumed mods
func TestLegacyCtrlShiftCharWithModifyOtherState2AndConsumedMods(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyH, Mods: Ctrl | Shift, ConsumedMods: Shift, UTF8: "H"},
		KeyOptions{ModifyOtherKeys2: true}, "\x1b[27;6;72~")
}

// zig: input/key_encode.zig: legacy: alt+digit with modify other state 2
func TestLegacyAltDigitWithModifyOtherState2(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyDigit8, Mods: Alt, UTF8: "8"},
		KeyOptions{ModifyOtherKeys2: true, OptionAsAlt: OptionAsAltBoth}, "\x1b[27;3;56~")
}

// zig: input/key_encode.zig: legacy: alt+digit with modify other state 2 and macos-option-as-alt = false
func TestLegacyAltDigitWithModifyOtherState2AndOptionAsAltFalse(t *testing.T) {
	// Only runs on macOS in the source. "[" is the common translation of
	// option+8 with European keyboard layouts.
	expectKey(t, appendLegacy, KeyEvent{Key: KeyDigit8, Mods: Alt, ConsumedMods: Alt, UTF8: "["},
		KeyOptions{MacOS: true, ModifyOtherKeys2: true, OptionAsAlt: OptionAsAltNone}, "[")
}

// zig: input/key_encode.zig: legacy: fixterm awkward letters
func TestLegacyFixtermAwkwardLetters(t *testing.T) {
	cases := []struct {
		e    KeyEvent
		want string
	}{
		{KeyEvent{Key: KeyI, Mods: Ctrl, UTF8: "i"}, "\x1b[105;5u"},
		{KeyEvent{Key: KeyM, Mods: Ctrl, UTF8: "m"}, "\x1b[109;5u"},
		{KeyEvent{Key: KeyBracketLeft, Mods: Ctrl, UTF8: "["}, "\x1b[91;5u"},
		{KeyEvent{Key: KeyDigit2, Mods: Ctrl | Shift, UTF8: "@", UnshiftedCodepoint: '2'}, "\x1b[64;5u"},
	}
	for _, c := range cases {
		expectKeyAll(t, appendLegacy, c.e, KeyOptions{}, c.want)
	}
}

// zig: input/key_encode.zig: legacy: ctrl+shift+letter ascii
func TestLegacyCtrlShiftLetterASCII(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyM, Mods: Ctrl | Shift, UTF8: "M", UnshiftedCodepoint: 'm'},
		KeyOptions{}, "\x1b[109;6u")
}

// zig: input/key_encode.zig: legacy: shift+function key should use all mods
func TestLegacyShiftFunctionKeyShouldUseAllMods(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyArrowUp, Mods: Shift, ConsumedMods: Shift},
		KeyOptions{}, "\x1b[1;2A")
}

// zig: input/key_encode.zig: legacy: keypad enter
func TestLegacyKeypadEnter(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyNumpadEnter}, KeyOptions{}, "\r")
}

// zig: input/key_encode.zig: legacy: keypad 1
func TestLegacyKeypad1(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyNumpad1, UTF8: "1"}, KeyOptions{}, "1")
}

// zig: input/key_encode.zig: legacy: keypad 1 with modify other state 2
func TestLegacyKeypad1WithModifyOtherState2(t *testing.T) {
	e := KeyEvent{Key: KeyNumpad1, Mods: Ctrl, UTF8: "1"}
	expectKeyAll(t, appendLegacy, e, KeyOptions{ModifyOtherKeys2: true}, "1")
	expectKeyAll(t, appendLegacy, e, KeyOptions{KeypadKeyApplication: true, ModifyOtherKeys2: true}, "\x1bO5q")
}

// zig: input/key_encode.zig: legacy: keypad 1 with application keypad
func TestLegacyKeypad1WithApplicationKeypad(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyNumpad1, UTF8: "1"},
		KeyOptions{KeypadKeyApplication: true}, "\x1bOq")
}

// zig: input/key_encode.zig: legacy: keypad 1 with application keypad and numlock
func TestLegacyKeypad1WithApplicationKeypadAndNumlock(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyNumpad1, Mods: NumLock, UTF8: "1"},
		KeyOptions{KeypadKeyApplication: true}, "\x1bOq")
}

// zig: input/key_encode.zig: legacy: keypad 1 with application keypad and numlock ignore
func TestLegacyKeypad1WithApplicationKeypadAndNumlockIgnore(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyNumpad1, UTF8: "1"},
		KeyOptions{KeypadKeyApplication: true, IgnoreKeypadWithNumlock: true}, "1")
}

// zig: input/key_encode.zig: legacy: f1
func TestLegacyF1(t *testing.T) {
	cases := []struct {
		key  Key
		want string
	}{
		{KeyF1, "\x1b[1;5P"},
		{KeyF2, "\x1b[1;5Q"},
		{KeyF3, "\x1b[13;5~"},
		{KeyF4, "\x1b[1;5S"},
		// F5 uses new encoding
		{KeyF5, "\x1b[15;5~"},
	}
	for _, c := range cases {
		expectKeyAll(t, appendLegacy, KeyEvent{Key: c.key, Mods: Ctrl}, KeyOptions{}, c.want)
	}
}

// zig: input/key_encode.zig: legacy: f13 through f25
func TestLegacyF13ThroughF25(t *testing.T) {
	cases := []struct {
		key  Key
		code string
	}{
		{KeyF13, "25"}, {KeyF14, "26"}, {KeyF15, "28"}, {KeyF16, "29"},
		{KeyF17, "31"}, {KeyF18, "32"}, {KeyF19, "33"}, {KeyF20, "34"},
		{KeyF21, "42"}, {KeyF22, "43"}, {KeyF23, "44"}, {KeyF24, "45"},
		{KeyF25, "46"},
	}
	for _, c := range cases {
		expectKeyAll(t, appendLegacy, KeyEvent{Key: c.key}, KeyOptions{}, "\x1b["+c.code+"~")
		expectKeyAll(t, appendLegacy, KeyEvent{Key: c.key, Mods: Ctrl},
			KeyOptions{ModifyOtherKeys2: true}, "\x1b["+c.code+";5~")
	}
}

// zig: input/key_encode.zig: legacy: help and context menu
func TestLegacyHelpAndContextMenu(t *testing.T) {
	cases := []struct {
		key  Key
		code string
	}{
		{KeyHelp, "28"},
		{KeyContextMenu, "29"},
	}
	for _, c := range cases {
		expectKeyAll(t, appendLegacy, KeyEvent{Key: c.key}, KeyOptions{}, "\x1b["+c.code+"~")
		expectKeyAll(t, appendLegacy, KeyEvent{Key: c.key, Mods: Ctrl},
			KeyOptions{ModifyOtherKeys2: true}, "\x1b["+c.code+";5~")
	}
}

// zig: input/key_encode.zig: legacy: left_shift+tab
func TestLegacyLeftShiftTab(t *testing.T) {
	// The left side is the zero value of the side bit.
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyTab, Mods: Shift}, KeyOptions{}, "\x1b[Z")
}

// zig: input/key_encode.zig: legacy: right_shift+tab
func TestLegacyRightShiftTab(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyTab, Mods: Shift | ShiftRight}, KeyOptions{}, "\x1b[Z")
}

// zig: input/key_encode.zig: legacy: hu layout ctrl+ő sends proper codepoint
func TestLegacyHuLayoutCtrlOSends(t *testing.T) {
	expectKeyTail(t, appendLegacy, KeyEvent{Key: KeyBracketLeft, Mods: Ctrl, UTF8: "ő", UnshiftedCodepoint: 337},
		KeyOptions{}, "[337;5u")
}

// zig: input/key_encode.zig: legacy: super-only on macOS with text
func TestLegacySuperOnlyOnMacOSWithText(t *testing.T) {
	// Only runs on macOS in the source.
	expectKey(t, appendLegacy, KeyEvent{Key: KeyB, UTF8: "b", Mods: Super},
		KeyOptions{MacOS: true}, "")
}

// zig: input/key_encode.zig: legacy: super and other mods on macOS with text
func TestLegacySuperAndOtherModsOnMacOSWithText(t *testing.T) {
	// Only runs on macOS in the source.
	expectKey(t, appendLegacy, KeyEvent{Key: KeyB, UTF8: "B", Mods: Super | Shift},
		KeyOptions{MacOS: true}, "")
}

// zig: input/key_encode.zig: legacy: backspace with DEL utf8 (DECBKM reset)
func TestLegacyBackspaceWithDELUTF8DECBKMReset(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyBackspace, UTF8: "\x7F", UnshiftedCodepoint: 0x08},
		KeyOptions{BackarrowKeyMode: false}, "\x7F")
}

// zig: input/key_encode.zig: legacy: backspace with DEL utf8 (DECBKM set)
func TestLegacyBackspaceWithDELUTF8DECBKMSet(t *testing.T) {
	expectKeyAll(t, appendLegacy, KeyEvent{Key: KeyBackspace, UTF8: "\x7F", UnshiftedCodepoint: 0x08},
		KeyOptions{BackarrowKeyMode: true}, "\x08")
}

func expectCtrlSeq(t *testing.T, key Key, text string, unshifted uint32, mods Mods, want byte, wantOK bool) {
	t.Helper()
	got, ok := ctrlSeq(key, text, unshifted, mods)
	if ok != wantOK || got != want {
		t.Errorf("ctrlSeq(%v, %q, %#x, %#x) = %#x, %v; want %#x, %v", key, text, unshifted, mods, got, ok, want, wantOK)
	}
}

// zig: input/key_encode.zig: ctrlseq: normal ctrl c
func TestCtrlSeqNormalCtrlC(t *testing.T) {
	expectCtrlSeq(t, KeyUnidentified, "c", 'c', Ctrl, 0x03, true)
}

// zig: input/key_encode.zig: ctrlseq: normal ctrl c, right control
func TestCtrlSeqNormalCtrlCRightControl(t *testing.T) {
	expectCtrlSeq(t, KeyUnidentified, "c", 'c', Ctrl|CtrlRight, 0x03, true)
}

// zig: input/key_encode.zig: ctrlseq: alt should be allowed
func TestCtrlSeqAltShouldBeAllowed(t *testing.T) {
	expectCtrlSeq(t, KeyUnidentified, "c", 'c', Alt|Ctrl, 0x03, true)
}

// zig: input/key_encode.zig: ctrlseq: no ctrl does nothing
func TestCtrlSeqNoCtrlDoesNothing(t *testing.T) {
	expectCtrlSeq(t, KeyUnidentified, "c", 'c', 0, 0, false)
}

// zig: input/key_encode.zig: ctrlseq: shifted non-character
func TestCtrlSeqShiftedNonCharacter(t *testing.T) {
	expectCtrlSeq(t, KeyUnidentified, "_", '-', Ctrl|Shift, 0x1F, true)
}

// zig: input/key_encode.zig: ctrlseq: caps ascii letter
func TestCtrlSeqCapsASCIILetter(t *testing.T) {
	expectCtrlSeq(t, KeyUnidentified, "C", 'c', Ctrl|CapsLock, 0x03, true)
}

// zig: input/key_encode.zig: ctrlseq: shift does not generate ctrl seq
func TestCtrlSeqShiftDoesNotGenerateCtrlSeq(t *testing.T) {
	expectCtrlSeq(t, KeyUnidentified, "C", 'c', Shift, 0, false)
	expectCtrlSeq(t, KeyUnidentified, "C", 'c', Shift|Ctrl, 0, false)
}

// zig: input/key_encode.zig: ctrlseq: russian ctrl c
func TestCtrlSeqRussianCtrlC(t *testing.T) {
	expectCtrlSeq(t, KeyC, "с", 0x0441, Ctrl, 0x03, true)
}

// zig: input/key_encode.zig: ctrlseq: russian shifted ctrl c
func TestCtrlSeqRussianShiftedCtrlC(t *testing.T) {
	expectCtrlSeq(t, KeyC, "с", 0x0441, Ctrl|Shift, 0, false)
}

// zig: input/key_encode.zig: ctrlseq: russian alt ctrl c
func TestCtrlSeqRussianAltCtrlC(t *testing.T) {
	expectCtrlSeq(t, KeyC, "с", 0x0441, Ctrl|Alt, 0x03, true)
}

// zig: input/key_encode.zig: ctrlseq: right ctrl c
func TestCtrlSeqRightCtrlC(t *testing.T) {
	expectCtrlSeq(t, KeyC, "с", 'c', Ctrl|CtrlRight, 0x03, true)
}
