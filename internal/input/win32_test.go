package input

import (
	"testing"

	"github.com/akazwz/vtcore/internal/kitty"
)

// win32Case is an event and the records for it. Most are from a real keyboard
// in a Windows 11 console window with a US layout and num lock off; the comments
// say which are not.
type win32Case struct {
	e    KeyEvent
	want string
}

// testWin32 runs cases with alt being alt, also for a Mac keyboard.
func testWin32(t *testing.T, cases []win32Case) {
	t.Helper()
	for _, c := range cases {
		expectKeyAll(t, AppendKey, c.e, KeyOptions{Win32Input: true, OptionAsAlt: OptionAsAltBoth}, c.want)
	}
}

// zig: input/key_encode.zig: win32: letters with modifiers
func TestWin32LettersWithModifiers(t *testing.T) {
	testWin32(t, []win32Case{
		{KeyEvent{Key: KeyA, UTF8: "a", UnshiftedCodepoint: 'a'}, "\x1b[65;30;97;1;0;1_"},
		{KeyEvent{Action: Release, Key: KeyA, UnshiftedCodepoint: 'a'}, "\x1b[65;30;97;0;0;1_"},
		{KeyEvent{Key: KeyZ, UTF8: "z", UnshiftedCodepoint: 'z'}, "\x1b[90;44;122;1;0;1_"},
		{KeyEvent{Key: KeyA, Mods: Shift, ConsumedMods: Shift, UTF8: "A", UnshiftedCodepoint: 'a'}, "\x1b[65;30;65;1;16;1_"},
		{KeyEvent{Action: Release, Key: KeyA, Mods: Shift, UnshiftedCodepoint: 'a'}, "\x1b[65;30;65;0;16;1_"},
		{KeyEvent{Key: KeyA, Mods: Ctrl, UnshiftedCodepoint: 'a'}, "\x1b[65;30;1;1;8;1_"},
		{KeyEvent{Key: KeyA, Mods: Ctrl, UTF8: "\x01", UnshiftedCodepoint: 'a'}, "\x1b[65;30;1;1;8;1_"},
		{KeyEvent{Action: Release, Key: KeyA, Mods: Ctrl, UnshiftedCodepoint: 'a'}, "\x1b[65;30;1;0;8;1_"},
		{KeyEvent{Key: KeyA, Mods: Ctrl | Shift, UnshiftedCodepoint: 'a'}, "\x1b[65;30;1;1;24;1_"},
		{KeyEvent{Key: KeyA, Mods: Ctrl | CtrlRight, UnshiftedCodepoint: 'a'}, "\x1b[65;30;1;1;4;1_"},
		{KeyEvent{Key: KeyA, Mods: Alt, UTF8: "a", UnshiftedCodepoint: 'a'}, "\x1b[65;30;97;1;2;1_"},
		// A key released with Alt held carries no character.
		{KeyEvent{Action: Release, Key: KeyA, Mods: Alt, UnshiftedCodepoint: 'a'}, "\x1b[65;30;0;0;2;1_"},
		{KeyEvent{Key: KeyA, Mods: Alt | Shift, ConsumedMods: Shift, UTF8: "A", UnshiftedCodepoint: 'a'}, "\x1b[65;30;65;1;18;1_"},
		{KeyEvent{Action: Release, Key: KeyA, Mods: Alt | Shift, UnshiftedCodepoint: 'a'}, "\x1b[65;30;0;0;18;1_"},
		{KeyEvent{Key: KeyA, Mods: Alt | AltRight, UTF8: "a", UnshiftedCodepoint: 'a'}, "\x1b[65;30;97;1;1;1_"},
		{KeyEvent{Action: Release, Key: KeyA, Mods: Alt | AltRight, UnshiftedCodepoint: 'a'}, "\x1b[65;30;0;0;1;1_"},
		{KeyEvent{Key: KeyA, Mods: Ctrl | Alt, UnshiftedCodepoint: 'a'}, "\x1b[65;30;0;1;10;1_"},
		{KeyEvent{Action: Release, Key: KeyA, Mods: Ctrl | Alt, UnshiftedCodepoint: 'a'}, "\x1b[65;30;0;0;10;1_"},
		{KeyEvent{Key: KeyA, Mods: CapsLock, UTF8: "A", UnshiftedCodepoint: 'a'}, "\x1b[65;30;65;1;128;1_"},
		{KeyEvent{Action: Release, Key: KeyA, Mods: CapsLock, UnshiftedCodepoint: 'a'}, "\x1b[65;30;65;0;128;1_"},
		{KeyEvent{Key: KeyA, Mods: CapsLock | Shift, ConsumedMods: Shift, UTF8: "a", UnshiftedCodepoint: 'a'}, "\x1b[65;30;97;1;144;1_"},
		{KeyEvent{Action: Release, Key: KeyA, Mods: CapsLock | Shift, UnshiftedCodepoint: 'a'}, "\x1b[65;30;97;0;144;1_"},
		{KeyEvent{Key: KeyA, Mods: NumLock, UTF8: "a", UnshiftedCodepoint: 'a'}, "\x1b[65;30;97;1;32;1_"},
	})
}

// zig: input/key_encode.zig: win32: digits and punctuation
func TestWin32DigitsAndPunctuation(t *testing.T) {
	testWin32(t, []win32Case{
		{KeyEvent{Key: KeyDigit1, UTF8: "1", UnshiftedCodepoint: '1'}, "\x1b[49;2;49;1;0;1_"},
		{KeyEvent{Key: KeyDigit1, Mods: Shift, ConsumedMods: Shift, UTF8: "!", UnshiftedCodepoint: '1'}, "\x1b[49;2;33;1;16;1_"},
		{KeyEvent{Action: Release, Key: KeyDigit1, Mods: Shift, UnshiftedCodepoint: '1'}, "\x1b[49;2;33;0;16;1_"},
		{KeyEvent{Key: KeyDigit1, Mods: CapsLock, UTF8: "1", UnshiftedCodepoint: '1'}, "\x1b[49;2;49;1;128;1_"},
		{KeyEvent{Key: KeyDigit1, Mods: Ctrl, UnshiftedCodepoint: '1'}, "\x1b[49;2;0;1;8;1_"},
		{KeyEvent{Key: KeyDigit1, Mods: Alt, UTF8: "1", UnshiftedCodepoint: '1'}, "\x1b[49;2;49;1;2;1_"},
		{KeyEvent{Action: Release, Key: KeyDigit1, Mods: Alt, UnshiftedCodepoint: '1'}, "\x1b[49;2;0;0;2;1_"},
		{KeyEvent{Key: KeyDigit2, Mods: Ctrl, UnshiftedCodepoint: '2'}, "\x1b[50;3;0;1;8;1_"},
		{KeyEvent{Key: KeyDigit2, Mods: Ctrl | Shift, UnshiftedCodepoint: '2'}, "\x1b[50;3;0;1;24;1_"},
		{KeyEvent{Key: KeyDigit6, Mods: Ctrl | Shift, UnshiftedCodepoint: '6'}, "\x1b[54;7;30;1;24;1_"},
		{KeyEvent{Key: KeyMinus, UTF8: "-", UnshiftedCodepoint: '-'}, "\x1b[189;12;45;1;0;1_"},
		{KeyEvent{Key: KeyMinus, Mods: Ctrl, UnshiftedCodepoint: '-'}, "\x1b[189;12;0;1;8;1_"},
		{KeyEvent{Key: KeyMinus, Mods: Ctrl | Shift, UnshiftedCodepoint: '-'}, "\x1b[189;12;31;1;24;1_"},
		{KeyEvent{Key: KeyBracketLeft, UTF8: "[", UnshiftedCodepoint: '['}, "\x1b[219;26;91;1;0;1_"},
		{KeyEvent{Key: KeyBracketLeft, Mods: Ctrl, UnshiftedCodepoint: '['}, "\x1b[219;26;27;1;8;1_"},
		{KeyEvent{Key: KeyBracketLeft, Mods: Alt, UTF8: "[", UnshiftedCodepoint: '['}, "\x1b[219;26;91;1;2;1_"},
		{KeyEvent{Key: KeyBackslash, Mods: Ctrl, UnshiftedCodepoint: '\\'}, "\x1b[220;43;28;1;8;1_"},
		{KeyEvent{Key: KeyBracketRight, Mods: Ctrl, UnshiftedCodepoint: ']'}, "\x1b[221;27;29;1;8;1_"},
		{KeyEvent{Key: KeyQuote, UTF8: "'", UnshiftedCodepoint: '\''}, "\x1b[222;40;39;1;0;1_"},
		{KeyEvent{Key: KeyQuote, Mods: Shift, ConsumedMods: Shift, UTF8: "\"", UnshiftedCodepoint: '\''}, "\x1b[222;40;34;1;16;1_"},
		{KeyEvent{Key: KeyBackquote, UTF8: "`", UnshiftedCodepoint: '`'}, "\x1b[192;41;96;1;0;1_"},
		{KeyEvent{Key: KeySemicolon, UTF8: ";", UnshiftedCodepoint: ';'}, "\x1b[186;39;59;1;0;1_"},
		{KeyEvent{Key: KeySlash, UTF8: "/", UnshiftedCodepoint: '/'}, "\x1b[191;53;47;1;0;1_"},
		{KeyEvent{Key: KeyComma, UTF8: ",", UnshiftedCodepoint: ','}, "\x1b[188;51;44;1;0;1_"},
		{KeyEvent{Key: KeyPeriod, UTF8: ".", UnshiftedCodepoint: '.'}, "\x1b[190;52;46;1;0;1_"},
		{KeyEvent{Key: KeyEqual, UTF8: "=", UnshiftedCodepoint: '='}, "\x1b[187;13;61;1;0;1_"},
		{KeyEvent{Key: KeyIntlBackslash, UTF8: "\\", UnshiftedCodepoint: '\\'}, "\x1b[226;86;92;1;0;1_"},
	})
}

// zig: input/key_encode.zig: win32: enter, tab, escape, backspace and space
func TestWin32EnterTabEscapeBackspaceAndSpace(t *testing.T) {
	testWin32(t, []win32Case{
		{KeyEvent{Key: KeyEnter, UTF8: "\r"}, "\x1b[13;28;13;1;0;1_"},
		{KeyEvent{Action: Release, Key: KeyEnter}, "\x1b[13;28;13;0;0;1_"},
		{KeyEvent{Key: KeyEnter, Mods: Ctrl}, "\x1b[13;28;10;1;8;1_"},
		{KeyEvent{Key: KeyEnter, Mods: Ctrl | CtrlRight}, "\x1b[13;28;10;1;4;1_"},
		{KeyEvent{Key: KeyEnter, Mods: Shift}, "\x1b[13;28;13;1;16;1_"},
		{KeyEvent{Key: KeyEnter, Mods: Ctrl | Shift}, "\x1b[13;28;0;1;24;1_"},
		{KeyEvent{Key: KeyEnter, Mods: Ctrl | Alt}, "\x1b[13;28;0;1;10;1_"},
		{KeyEvent{Key: KeyEnter, Mods: Ctrl | Alt | Shift}, "\x1b[13;28;0;1;26;1_"},
		{KeyEvent{Key: KeyEnter, Mods: CapsLock}, "\x1b[13;28;13;1;128;1_"},
		{KeyEvent{Key: KeyEnter, Mods: CapsLock | Shift}, "\x1b[13;28;13;1;144;1_"},
		{KeyEvent{Key: KeyNumpadEnter}, "\x1b[13;28;13;1;256;1_"},
		{KeyEvent{Key: KeyNumpadEnter, Mods: Ctrl}, "\x1b[13;28;10;1;264;1_"},
		{KeyEvent{Key: KeyNumpadEnter, Mods: Shift}, "\x1b[13;28;13;1;272;1_"},
		{KeyEvent{Key: KeyNumpadEnter, Mods: Ctrl | Shift}, "\x1b[13;28;0;1;280;1_"},
		{KeyEvent{Key: KeyNumpadEnter, Mods: Ctrl | Alt}, "\x1b[13;28;0;1;266;1_"},
		{KeyEvent{Key: KeyTab, UTF8: "\t"}, "\x1b[9;15;9;1;0;1_"},
		{KeyEvent{Key: KeyTab, Mods: Shift}, "\x1b[9;15;9;1;16;1_"},
		{KeyEvent{Key: KeyTab, Mods: Ctrl}, "\x1b[9;15;0;1;8;1_"},
		{KeyEvent{Key: KeyTab, Mods: Ctrl | Shift}, "\x1b[9;15;0;1;24;1_"},
		{KeyEvent{Key: KeyEscape, UTF8: "\x1b"}, "\x1b[27;1;27;1;0;1_"},
		{KeyEvent{Action: Release, Key: KeyEscape}, "\x1b[27;1;27;0;0;1_"},
		{KeyEvent{Key: KeyEscape, Mods: Shift}, "\x1b[27;1;27;1;16;1_"},
		{KeyEvent{Key: KeyBackspace, UTF8: "\x7f"}, "\x1b[8;14;8;1;0;1_"},
		{KeyEvent{Key: KeyBackspace, Mods: Shift}, "\x1b[8;14;8;1;16;1_"},
		{KeyEvent{Key: KeyBackspace, Mods: Ctrl}, "\x1b[8;14;127;1;8;1_"},
		{KeyEvent{Key: KeyBackspace, Mods: Ctrl | Shift}, "\x1b[8;14;0;1;24;1_"},
		{KeyEvent{Key: KeyBackspace, Mods: Alt}, "\x1b[8;14;8;1;2;1_"},
		{KeyEvent{Action: Release, Key: KeyBackspace, Mods: Alt}, "\x1b[8;14;0;0;2;1_"},
		{KeyEvent{Key: KeyBackspace, Mods: Alt | Shift}, "\x1b[8;14;8;1;18;1_"},
		{KeyEvent{Key: KeyBackspace, Mods: Ctrl | Alt}, "\x1b[8;14;0;1;10;1_"},
		{KeyEvent{Key: KeySpace, UTF8: " ", UnshiftedCodepoint: ' '}, "\x1b[32;57;32;1;0;1_"},
		{KeyEvent{Key: KeySpace, Mods: Shift, UTF8: " ", UnshiftedCodepoint: ' '}, "\x1b[32;57;32;1;16;1_"},
		{KeyEvent{Key: KeySpace, Mods: Ctrl, UnshiftedCodepoint: ' '}, "\x1b[32;57;32;1;8;1_"},
		{KeyEvent{Key: KeySpace, Mods: Ctrl | Shift, UnshiftedCodepoint: ' '}, "\x1b[32;57;0;1;24;1_"},
	})
}

// zig: input/key_encode.zig: win32: arrow, editing and function keys
func TestWin32ArrowEditingAndFunctionKeys(t *testing.T) {
	testWin32(t, []win32Case{
		{KeyEvent{Key: KeyArrowUp}, "\x1b[38;72;0;1;256;1_"},
		{KeyEvent{Action: Release, Key: KeyArrowUp}, "\x1b[38;72;0;0;256;1_"},
		{KeyEvent{Key: KeyArrowDown}, "\x1b[40;80;0;1;256;1_"},
		{KeyEvent{Key: KeyArrowLeft}, "\x1b[37;75;0;1;256;1_"},
		{KeyEvent{Key: KeyArrowRight}, "\x1b[39;77;0;1;256;1_"},
		{KeyEvent{Key: KeyArrowUp, Mods: Ctrl}, "\x1b[38;72;0;1;264;1_"},
		{KeyEvent{Key: KeyArrowLeft, Mods: Shift}, "\x1b[37;75;0;1;272;1_"},
		{KeyEvent{Key: KeyArrowRight, Mods: Alt}, "\x1b[39;77;0;1;258;1_"},
		{KeyEvent{Action: Release, Key: KeyArrowRight, Mods: Alt}, "\x1b[39;77;0;0;258;1_"},
		{KeyEvent{Key: KeyInsert}, "\x1b[45;82;0;1;256;1_"},
		{KeyEvent{Key: KeyDelete}, "\x1b[46;83;0;1;256;1_"},
		{KeyEvent{Key: KeyHome}, "\x1b[36;71;0;1;256;1_"},
		{KeyEvent{Key: KeyEnd}, "\x1b[35;79;0;1;256;1_"},
		{KeyEvent{Key: KeyPageUp}, "\x1b[33;73;0;1;256;1_"},
		{KeyEvent{Key: KeyPageDown}, "\x1b[34;81;0;1;256;1_"},
		{KeyEvent{Key: KeyDelete, Mods: Ctrl}, "\x1b[46;83;0;1;264;1_"},
		{KeyEvent{Key: KeyDelete, Mods: Shift}, "\x1b[46;83;0;1;272;1_"},
		{KeyEvent{Key: KeyContextMenu}, "\x1b[93;93;0;1;256;1_"},
		{KeyEvent{Key: KeyF1}, "\x1b[112;59;0;1;0;1_"},
		{KeyEvent{Key: KeyF2}, "\x1b[113;60;0;1;0;1_"},
		{KeyEvent{Key: KeyF5}, "\x1b[116;63;0;1;0;1_"},
		{KeyEvent{Key: KeyF10}, "\x1b[121;68;0;1;0;1_"},
		{KeyEvent{Key: KeyF12}, "\x1b[123;88;0;1;0;1_"},
		{KeyEvent{Key: KeyF13}, "\x1b[124;100;0;1;0;1_"},
		{KeyEvent{Key: KeyF1, Mods: Shift}, "\x1b[112;59;0;1;16;1_"},
		{KeyEvent{Key: KeyF5, Mods: Ctrl}, "\x1b[116;63;0;1;8;1_"},
		// Not captured.
		{KeyEvent{Key: KeyPause}, "\x1b[19;69;0;1;0;1_"},
		// Ctrl+Pause is Break. These were captured by sending the
		// keyboard's scan codes (Ctrl, then E0 46) with SendInput, which
		// Windows maps the same way as a real keyboard. The console never
		// showed the press because the host raised CTRL_BREAK_EVENT for
		// it and dropped it.
		{KeyEvent{Key: KeyPause, Mods: Ctrl}, "\x1b[3;70;3;1;264;1_"},
		{KeyEvent{Action: Release, Key: KeyPause, Mods: Ctrl}, "\x1b[3;70;3;0;264;1_"},
		{KeyEvent{Action: Release, Key: KeyPause, Mods: Ctrl | CtrlRight}, "\x1b[3;70;3;0;260;1_"},
		{KeyEvent{Key: KeyPause, Mods: Ctrl | Alt}, "\x1b[3;70;0;1;266;1_"},
		{KeyEvent{Action: Release, Key: KeyPause, Mods: Ctrl | Alt}, "\x1b[3;70;0;0;266;1_"},
	})
}

// zig: input/key_encode.zig: win32: keypad
func TestWin32Keypad(t *testing.T) {
	testWin32(t, []win32Case{
		// With Num Lock off, the digits are navigation keys.
		{KeyEvent{Key: KeyNumpad0}, "\x1b[45;82;0;1;0;1_"},
		{KeyEvent{Key: KeyNumpad1}, "\x1b[35;79;0;1;0;1_"},
		{KeyEvent{Key: KeyNumpad5}, "\x1b[12;76;0;1;0;1_"},
		{KeyEvent{Key: KeyNumpad8}, "\x1b[38;72;0;1;0;1_"},
		{KeyEvent{Key: KeyNumpadDecimal}, "\x1b[46;83;0;1;0;1_"},
		{KeyEvent{Key: KeyNumpadAdd, UTF8: "+"}, "\x1b[107;78;43;1;0;1_"},
		{KeyEvent{Key: KeyNumpadSubtract, UTF8: "-"}, "\x1b[109;74;45;1;0;1_"},
		{KeyEvent{Key: KeyNumpadMultiply, UTF8: "*"}, "\x1b[106;55;42;1;0;1_"},
		{KeyEvent{Key: KeyNumpadDivide, UTF8: "/"}, "\x1b[111;53;47;1;256;1_"},
		{KeyEvent{Key: KeyNumpadEqual}, "\x1b[12;89;0;1;0;1_"},
		// Ghostty's own keypad navigation keys, which Windows reports
		// as the digit keys with Num Lock off. Not captured.
		{KeyEvent{Key: KeyNumpadUp}, "\x1b[38;72;0;1;0;1_"},
		{KeyEvent{Key: KeyNumpadInsert, Mods: NumLock}, "\x1b[45;82;0;1;32;1_"},

		// Num Lock on.
		{KeyEvent{Key: KeyNumpad0, Mods: NumLock, UTF8: "0"}, "\x1b[96;82;48;1;32;1_"},
		{KeyEvent{Action: Release, Key: KeyNumpad0, Mods: NumLock}, "\x1b[96;82;48;0;32;1_"},
		{KeyEvent{Key: KeyNumpad1, Mods: NumLock, UTF8: "1"}, "\x1b[97;79;49;1;32;1_"},
		{KeyEvent{Key: KeyNumpad5, Mods: NumLock, UTF8: "5"}, "\x1b[101;76;53;1;32;1_"},
		{KeyEvent{Key: KeyNumpad8, Mods: NumLock, UTF8: "8"}, "\x1b[104;72;56;1;32;1_"},
		{KeyEvent{Key: KeyNumpadDecimal, Mods: NumLock, UTF8: "."}, "\x1b[110;83;46;1;32;1_"},
		{KeyEvent{Key: KeyNumpadAdd, Mods: NumLock, UTF8: "+"}, "\x1b[107;78;43;1;32;1_"},
		{KeyEvent{Key: KeyNumpadDivide, Mods: NumLock, UTF8: "/"}, "\x1b[111;53;47;1;288;1_"},
		{KeyEvent{Key: KeyNumpadEnter, Mods: NumLock}, "\x1b[13;28;13;1;288;1_"},
		{KeyEvent{Key: KeyArrowUp, Mods: NumLock}, "\x1b[38;72;0;1;288;1_"},
		// Shift with Num Lock on types the navigation key, and Windows
		// clears the Shift bit in its record.
		{KeyEvent{Key: KeyNumpad8, Mods: NumLock | Shift}, "\x1b[38;72;0;1;32;1_"},
		{KeyEvent{Key: KeyNumpad8, Mods: NumLock | Ctrl}, "\x1b[104;72;0;1;40;1_"},

		// A keypad digit key whose text or unshifted codepoint is its
		// digit means Num Lock is on, even if the mods don't say so.
		// macOS never reports Num Lock. Not captured.
		{KeyEvent{Key: KeyNumpad8, UTF8: "8", UnshiftedCodepoint: '8'}, "\x1b[104;72;56;1;32;1_"},
		{KeyEvent{Action: Release, Key: KeyNumpad8, UnshiftedCodepoint: '8'}, "\x1b[104;72;56;0;32;1_"},
		{KeyEvent{Key: KeyNumpad8, Mods: Shift, UTF8: "8", UnshiftedCodepoint: '8'}, "\x1b[104;72;56;1;48;1_"},
		{KeyEvent{Key: KeyNumpadDecimal, UTF8: ",", UnshiftedCodepoint: ','}, "\x1b[110;83;44;1;32;1_"},
	})
}

// zig: input/key_encode.zig: win32: modifier and lock keys alone
func TestWin32ModifierAndLockKeysAlone(t *testing.T) {
	testWin32(t, []win32Case{
		{KeyEvent{Key: KeyShiftLeft, Mods: Shift}, "\x1b[16;42;0;1;16;1_"},
		{KeyEvent{Action: Release, Key: KeyShiftLeft}, "\x1b[16;42;0;0;0;1_"},
		// A platform that still reports the modifier in its release.
		{KeyEvent{Action: Release, Key: KeyShiftLeft, Mods: Shift}, "\x1b[16;42;0;0;0;1_"},
		{KeyEvent{Key: KeyShiftRight, Mods: Shift | ShiftRight}, "\x1b[16;54;0;1;16;1_"},
		{KeyEvent{Key: KeyControlLeft, Mods: Ctrl}, "\x1b[17;29;0;1;8;1_"},
		{KeyEvent{Action: Release, Key: KeyControlLeft}, "\x1b[17;29;0;0;0;1_"},
		// A platform that doesn't report sides.
		{KeyEvent{Key: KeyControlRight, Mods: Ctrl}, "\x1b[17;29;0;1;260;1_"},
		{KeyEvent{Action: Release, Key: KeyControlRight, Mods: Ctrl}, "\x1b[17;29;0;0;256;1_"},
		{KeyEvent{Key: KeyAltLeft, Mods: Alt}, "\x1b[18;56;0;1;2;1_"},
		{KeyEvent{Action: Release, Key: KeyAltLeft}, "\x1b[18;56;0;0;0;1_"},
		{KeyEvent{Key: KeyAltRight, Mods: Alt | AltRight}, "\x1b[18;56;0;1;257;1_"},
		{KeyEvent{Action: Release, Key: KeyAltRight}, "\x1b[18;56;0;0;256;1_"},
		// Shift pressed and released while Ctrl is held.
		{KeyEvent{Key: KeyShiftLeft, Mods: Ctrl | Shift}, "\x1b[16;42;0;1;24;1_"},
		{KeyEvent{Action: Release, Key: KeyShiftLeft, Mods: Ctrl}, "\x1b[16;42;0;0;8;1_"},
		{KeyEvent{Key: KeyMetaLeft, Mods: Super}, "\x1b[91;91;0;1;256;1_"},
		// Not captured, because the release opened the Start menu.
		{KeyEvent{Action: Release, Key: KeyMetaLeft}, "\x1b[91;91;0;0;256;1_"},
		// A lock key's record carries the state it leaves behind.
		{KeyEvent{Key: KeyCapsLock, Mods: CapsLock}, "\x1b[20;58;0;1;128;1_"},
		{KeyEvent{Key: KeyCapsLock}, "\x1b[20;58;0;1;0;1_"},
		{KeyEvent{Key: KeyNumLock, Mods: NumLock}, "\x1b[144;69;0;1;288;1_"},
		{KeyEvent{Key: KeyNumLock}, "\x1b[144;69;0;1;256;1_"},
	})
}

// zig: input/key_encode.zig: win32: other layouts
func TestWin32OtherLayouts(t *testing.T) {
	testWin32(t, []win32Case{
		// German: Z is where Y is on a US keyboard.
		{KeyEvent{Key: KeyY, UTF8: "z", UnshiftedCodepoint: 'z'}, "\x1b[90;21;122;1;0;1_"},
		// French: the 1 key types &.
		{KeyEvent{Key: KeyDigit1, UTF8: "&", UnshiftedCodepoint: '&'}, "\x1b[49;2;38;1;0;1_"},
		{KeyEvent{Action: Release, Key: KeyDigit1, UnshiftedCodepoint: '&'}, "\x1b[49;2;38;0;0;1_"},
		// French: A is where Q is on a US keyboard, shifted on release.
		{KeyEvent{Action: Release, Key: KeyQ, Mods: Shift, UnshiftedCodepoint: 'a'}, "\x1b[65;16;65;0;16;1_"},
		// Russian: the F key types а. Ctrl uses the virtual key.
		{KeyEvent{Key: KeyF, UTF8: "а", UnshiftedCodepoint: 0x0430}, "\x1b[70;33;1072;1;0;1_"},
		{KeyEvent{Key: KeyF, Mods: Ctrl, UnshiftedCodepoint: 0x0430}, "\x1b[70;33;6;1;8;1_"},
		// German AltGr+Q types @. Windows reports AltGr as right Alt with
		// left Ctrl, both used by the layout.
		{KeyEvent{Key: KeyQ, Mods: Ctrl | Alt | AltRight, ConsumedMods: Ctrl | Alt, UTF8: "@", UnshiftedCodepoint: 'q'}, "\x1b[81;16;64;1;9;1_"},
	})
}

// zig: input/key_encode.zig: win32: punctuation on other layouts
func TestWin32PunctuationOnOtherLayouts(t *testing.T) {
	testWin32(t, []win32Case{
		// German: the "+" key is where "]" is on a US keyboard. Its code
		// comes from the character it types, and its Ctrl character from
		// its position.
		{KeyEvent{Key: KeyBracketRight, UTF8: "+", UnshiftedCodepoint: '+'}, "\x1b[187;27;43;1;0;1_"},
		{KeyEvent{Key: KeyBracketRight, Mods: Ctrl, UnshiftedCodepoint: '+'}, "\x1b[187;27;29;1;8;1_"},
		{KeyEvent{Key: KeyBracketRight, Mods: Ctrl | Alt | AltRight, ConsumedMods: Ctrl | Alt, UTF8: "~", UnshiftedCodepoint: '+'}, "\x1b[187;27;126;1;9;1_"},
		// German: "-" is on the US slash key, and Ctrl+Shift with it is
		// 0x1F.
		{KeyEvent{Key: KeySlash, UTF8: "-", UnshiftedCodepoint: '-'}, "\x1b[189;53;45;1;0;1_"},
		{KeyEvent{Key: KeySlash, Mods: Ctrl, UnshiftedCodepoint: '-'}, "\x1b[189;53;0;1;8;1_"},
		{KeyEvent{Key: KeySlash, Mods: Ctrl | Shift, UnshiftedCodepoint: '-'}, "\x1b[189;53;31;1;24;1_"},
		// German: "ß" is on the US minus key.
		{KeyEvent{Key: KeyMinus, UTF8: "ß", UnshiftedCodepoint: 'ß'}, "\x1b[219;12;223;1;0;1_"},
		{KeyEvent{Key: KeyMinus, Mods: Ctrl | Shift, UnshiftedCodepoint: 'ß'}, "\x1b[219;12;0;1;24;1_"},
		// German: wrong codes, right control characters. A German
		// keyboard gives "ü" VK_OEM_1 (186) and "#" VK_OEM_2 (191). A UK
		// keyboard gives "#" VK_OEM_7 (222), so the character can't
		// decide.
		{KeyEvent{Key: KeyBracketLeft, Mods: Ctrl, UnshiftedCodepoint: 'ü'}, "\x1b[219;26;27;1;8;1_"},
		{KeyEvent{Key: KeyBackslash, Mods: Ctrl, UnshiftedCodepoint: '#'}, "\x1b[220;43;28;1;8;1_"},
		// German: "z" is where "y" is on a US keyboard. Letters follow
		// the character, for the code and for Ctrl.
		{KeyEvent{Key: KeyY, Mods: Ctrl, UnshiftedCodepoint: 'z'}, "\x1b[90;21;26;1;8;1_"},

		// Swedish: "+" is on the US minus key and "å" on the US "[" key.
		{KeyEvent{Key: KeyMinus, UTF8: "+", UnshiftedCodepoint: '+'}, "\x1b[187;12;43;1;0;1_"},
		{KeyEvent{Key: KeyMinus, Mods: Ctrl | Shift, UnshiftedCodepoint: '+'}, "\x1b[187;12;0;1;24;1_"},
		{KeyEvent{Key: KeyBracketLeft, UTF8: "å", UnshiftedCodepoint: 'å'}, "\x1b[221;26;229;1;0;1_"},
		{KeyEvent{Key: KeyBracketLeft, Mods: Ctrl, UnshiftedCodepoint: 'å'}, "\x1b[221;26;27;1;8;1_"},
		// Swedish: wrong character. Swedish gives 0x1F for Ctrl with "-"
		// and nothing with Ctrl+Shift, the reverse of US and German.
		{KeyEvent{Key: KeySlash, Mods: Ctrl, UnshiftedCodepoint: '-'}, "\x1b[189;53;0;1;8;1_"},

		// Spanish: "'" is on the US minus key. Its code is wrong, as
		// Spanish gives it VK_OEM_4 (219), but Ctrl+Shift with it is
		// rightly nothing.
		{KeyEvent{Key: KeyMinus, Mods: Ctrl | Shift, UnshiftedCodepoint: '\''}, "\x1b[189;12;0;1;24;1_"},
		// Spanish: "ñ" is on the US semicolon key.
		{KeyEvent{Key: KeySemicolon, UTF8: "ñ", UnshiftedCodepoint: 'ñ'}, "\x1b[192;39;241;1;0;1_"},
		// French (Standard, AZERTY): "." is on the US M key.
		{KeyEvent{Key: KeyM, UTF8: ".", UnshiftedCodepoint: '.'}, "\x1b[190;50;46;1;0;1_"},
		// Russian: "." is on the US slash key, which keeps VK_OEM_2.
		{KeyEvent{Key: KeySlash, UTF8: ".", UnshiftedCodepoint: '.'}, "\x1b[191;53;46;1;0;1_"},
		// Dvorak: "-" is on the US quote key.
		{KeyEvent{Key: KeyQuote, UTF8: "-", UnshiftedCodepoint: '-'}, "\x1b[189;40;45;1;0;1_"},
		{KeyEvent{Key: KeyQuote, Mods: Ctrl | Shift, UnshiftedCodepoint: '-'}, "\x1b[189;40;31;1;24;1_"},
		// Czech: the 1 key types "+" and keeps its digit's code.
		{KeyEvent{Key: KeyDigit1, UTF8: "+", UnshiftedCodepoint: '+'}, "\x1b[49;2;43;1;0;1_"},
	})
}

// zig: input/key_encode.zig: win32: Windows key data
func TestWin32WindowsKeyData(t *testing.T) {
	testWin32(t, []win32Case{
		// German "ü", where US has "[". Without the key data its code is
		// VK_OEM_4 (219).
		{KeyEvent{Key: KeyBracketLeft, UTF8: "ü", UnshiftedCodepoint: 'ü', Win32: Win32Key{VirtualKey: 0xBA, ScanCode: 0x1A, HasUnicodeChar: true, UnicodeChar: 'ü'}}, "\x1b[186;26;252;1;0;1_"},
		{KeyEvent{Key: KeyBracketLeft, Mods: Ctrl, UnshiftedCodepoint: 'ü', Win32: Win32Key{VirtualKey: 0xBA, ScanCode: 0x1A, HasUnicodeChar: true, UnicodeChar: 0x1B}}, "\x1b[186;26;27;1;8;1_"},
		// German "#", where US has "\". Without the key data its code is
		// VK_OEM_5 (220).
		{KeyEvent{Key: KeyBackslash, UTF8: "#", UnshiftedCodepoint: '#', Win32: Win32Key{VirtualKey: 0xBF, ScanCode: 0x2B, HasUnicodeChar: true, UnicodeChar: '#'}}, "\x1b[191;43;35;1;0;1_"},
		{KeyEvent{Key: KeyBackslash, Mods: Ctrl, UnshiftedCodepoint: '#', Win32: Win32Key{VirtualKey: 0xBF, ScanCode: 0x2B, HasUnicodeChar: true, UnicodeChar: 0x1C}}, "\x1b[191;43;28;1;8;1_"},
		// German Ctrl with "<" gives nothing. Without the key data it is
		// 0x1C.
		{KeyEvent{Key: KeyIntlBackslash, Mods: Ctrl, UnshiftedCodepoint: '<', Win32: Win32Key{VirtualKey: 0xE2, ScanCode: 0x56, HasUnicodeChar: true}}, "\x1b[226;86;0;1;8;1_"},
		// Spanish "'", where US has "-". Without the key data its code is
		// VK_OEM_MINUS (189).
		{KeyEvent{Key: KeyMinus, UTF8: "'", UnshiftedCodepoint: '\'', Win32: Win32Key{VirtualKey: 0xDB, ScanCode: 0x0C, HasUnicodeChar: true, UnicodeChar: '\''}}, "\x1b[219;12;39;1;0;1_"},
		{KeyEvent{Key: KeyMinus, Mods: Ctrl | Shift, UnshiftedCodepoint: '\'', Win32: Win32Key{VirtualKey: 0xDB, ScanCode: 0x0C, HasUnicodeChar: true}}, "\x1b[219;12;0;1;24;1_"},
		// Swedish Ctrl with "-" gives 0x1F and Ctrl+Shift gives nothing,
		// the reverse of US. Without the key data both follow US.
		{KeyEvent{Key: KeySlash, Mods: Ctrl, UnshiftedCodepoint: '-', Win32: Win32Key{VirtualKey: 0xBD, ScanCode: 0x35, HasUnicodeChar: true, UnicodeChar: 0x1F}}, "\x1b[189;53;31;1;8;1_"},
		{KeyEvent{Key: KeySlash, Mods: Ctrl | Shift, UnshiftedCodepoint: '-', Win32: Win32Key{VirtualKey: 0xBD, ScanCode: 0x35, HasUnicodeChar: true}}, "\x1b[189;53;0;1;24;1_"},
		// Japanese "@", where US has "[". Its code is VK_OEM_3 and Ctrl
		// with it gives nothing. Without the key data they are VK_OEM_4
		// (219) and ESC.
		{KeyEvent{Key: KeyBracketLeft, UTF8: "@", UnshiftedCodepoint: '@', Win32: Win32Key{VirtualKey: 0xC0, ScanCode: 0x1A, HasUnicodeChar: true, UnicodeChar: '@'}}, "\x1b[192;26;64;1;0;1_"},
		{KeyEvent{Key: KeyBracketLeft, Mods: Ctrl, UnshiftedCodepoint: '@', Win32: Win32Key{VirtualKey: 0xC0, ScanCode: 0x1A, HasUnicodeChar: true}}, "\x1b[192;26;0;1;8;1_"},
		// Japanese "[", where US has "]". Ctrl with it gives ESC. Without
		// the key data it gives 0x1D.
		{KeyEvent{Key: KeyBracketRight, Mods: Ctrl, UnshiftedCodepoint: '[', Win32: Win32Key{VirtualKey: 0xDB, ScanCode: 0x1B, HasUnicodeChar: true, UnicodeChar: 0x1B}}, "\x1b[219;27;27;1;8;1_"},
		// Japanese ":", where US has "'", and the Ro key, which has no US
		// counterpart.
		{KeyEvent{Key: KeyQuote, UTF8: ":", UnshiftedCodepoint: ':', Win32: Win32Key{VirtualKey: 0xBA, ScanCode: 0x28, HasUnicodeChar: true, UnicodeChar: ':'}}, "\x1b[186;40;58;1;0;1_"},
		{KeyEvent{Key: KeyIntlRo, UTF8: "\\", UnshiftedCodepoint: '\\', Win32: Win32Key{VirtualKey: 0xE2, ScanCode: 0x73, HasUnicodeChar: true, UnicodeChar: '\\'}}, "\x1b[226;115;92;1;0;1_"},

		// Only a virtual key code. The encoder works out the scan code and
		// the character, and uses the given code for Ctrl's character.
		// Without it, the German Z key with no unshifted codepoint would
		// be VK_Y with 0x19.
		{KeyEvent{Key: KeyBracketLeft, UTF8: "ü", UnshiftedCodepoint: 'ü', Win32: Win32Key{VirtualKey: 0xBA}}, "\x1b[186;26;252;1;0;1_"},
		{KeyEvent{Key: KeyY, Mods: Ctrl, Win32: Win32Key{VirtualKey: 0x5A}}, "\x1b[90;21;26;1;8;1_"},
		// Only a scan code. A French keyboard's A key, named from its
		// virtual key code, is where US has Q.
		{KeyEvent{Key: KeyA, UTF8: "a", UnshiftedCodepoint: 'a', Win32: Win32Key{ScanCode: 0x10}}, "\x1b[65;16;97;1;0;1_"},
		// Only a character, the Swedish Ctrl with "-".
		{KeyEvent{Key: KeySlash, Mods: Ctrl, UnshiftedCodepoint: '-', Win32: Win32Key{HasUnicodeChar: true, UnicodeChar: 0x1F}}, "\x1b[189;53;31;1;8;1_"},
		// The extended flag without a scan code is ignored.
		{KeyEvent{Key: KeyA, UTF8: "a", UnshiftedCodepoint: 'a', Win32: Win32Key{Extended: true}}, "\x1b[65;30;97;1;0;1_"},
		// A code above 0xFF can't be from Windows, so the encoder works
		// it out.
		{KeyEvent{Key: KeyA, UTF8: "a", UnshiftedCodepoint: 'a', Win32: Win32Key{VirtualKey: 0x141, ScanCode: 0x11E}}, "\x1b[65;30;97;1;0;1_"},

		// German Y is where US has Z. A program that names keys from
		// virtual key codes calls it the Y key, whose US scan code is
		// 0x15. With the real scan code the record is right.
		{KeyEvent{Key: KeyY, UTF8: "y", UnshiftedCodepoint: 'y', Win32: Win32Key{ScanCode: 0x2C}}, "\x1b[89;44;121;1;0;1_"},
		{KeyEvent{Key: KeyZ, UTF8: "y", UnshiftedCodepoint: 'y'}, "\x1b[89;44;121;1;0;1_"},

		// A release with no character gets the one the encoder works out,
		// here from the unshifted codepoint.
		{KeyEvent{Action: Release, Key: KeyBracketLeft, UnshiftedCodepoint: 'ü', Win32: Win32Key{VirtualKey: 0xBA, ScanCode: 0x1A}}, "\x1b[186;26;252;0;0;1_"},

		// A key the encoder has no code for gets a record with one, and
		// its text goes in it.
		{KeyEvent{UTF8: "a", Win32: Win32Key{VirtualKey: 0x41, ScanCode: 0x1E, HasUnicodeChar: true, UnicodeChar: 'a'}}, "\x1b[65;30;97;1;0;1_"},
		{KeyEvent{Action: Release, Win32: Win32Key{VirtualKey: 0x41, ScanCode: 0x1E, HasUnicodeChar: true, UnicodeChar: 'a'}}, "\x1b[65;30;97;0;0;1_"},
		// Text from an input method is written as plain text.
		{KeyEvent{Key: KeyA, UTF8: "あ", UnshiftedCodepoint: 'a', Win32: Win32Key{VirtualKey: 0xE5, ScanCode: 0x1E}}, "あ"},

		// A character outside the Basic Multilingual Plane comes from the
		// text, as two records. A lone surrogate is written as it is.
		{KeyEvent{Key: KeyA, UTF8: "😀", UnshiftedCodepoint: 'a', Win32: Win32Key{VirtualKey: 0x41, ScanCode: 0x1E, HasUnicodeChar: true, UnicodeChar: 0xD83D}}, "\x1b[65;30;55357;1;0;1_\x1b[65;30;56832;1;0;1_"},
		{KeyEvent{Key: KeyA, UnshiftedCodepoint: 'a', Win32: Win32Key{VirtualKey: 0x41, ScanCode: 0x1E, HasUnicodeChar: true, UnicodeChar: 0xDE00}}, "\x1b[65;30;56832;1;0;1_"},

		// The keypad and Break, with the values Windows reports for them.
		// The encoder keeps the given codes, and still clears the Shift
		// bit for a keypad key that Shift made a navigation key.
		{KeyEvent{Key: KeyNumpad8, Win32: Win32Key{VirtualKey: 0x26, ScanCode: 0x48, HasUnicodeChar: true}}, "\x1b[38;72;0;1;0;1_"},
		{KeyEvent{Key: KeyNumpad8, Mods: NumLock | Shift, Win32: Win32Key{VirtualKey: 0x26, ScanCode: 0x48, HasUnicodeChar: true}}, "\x1b[38;72;0;1;32;1_"},
		{KeyEvent{Key: KeyNumpad8, Mods: NumLock, UTF8: "8", Win32: Win32Key{VirtualKey: 0x68, ScanCode: 0x48, HasUnicodeChar: true, UnicodeChar: '8'}}, "\x1b[104;72;56;1;32;1_"},
		{KeyEvent{Key: KeyNumpad8, Mods: NumLock | Ctrl, Win32: Win32Key{VirtualKey: 0x68, ScanCode: 0x48, HasUnicodeChar: true}}, "\x1b[104;72;0;1;40;1_"},
		{KeyEvent{Key: KeyNumpadUp, Win32: Win32Key{VirtualKey: 0x26}}, "\x1b[38;72;0;1;0;1_"},
		{KeyEvent{Key: KeyNumpad8, Win32: Win32Key{VirtualKey: 0x26}}, "\x1b[38;72;0;1;0;1_"},
		{KeyEvent{Key: KeyPause, Mods: Ctrl, Win32: Win32Key{VirtualKey: 0x03, ScanCode: 0x46, Extended: true, HasUnicodeChar: true, UnicodeChar: 0x03}}, "\x1b[3;70;3;1;264;1_"},
		{KeyEvent{Key: KeyPause, Mods: Ctrl | Alt, Win32: Win32Key{VirtualKey: 0x03, ScanCode: 0x46, Extended: true, HasUnicodeChar: true}}, "\x1b[3;70;0;1;266;1_"},
		{KeyEvent{Key: KeyPause, Mods: Ctrl, Win32: Win32Key{VirtualKey: 0x03}}, "\x1b[3;70;3;1;264;1_"},
		// The enhanced bit comes from the extended flag.
		{KeyEvent{Key: KeyNumpadEnter, Win32: Win32Key{VirtualKey: 0x0D, ScanCode: 0x1C, Extended: true, HasUnicodeChar: true, UnicodeChar: '\r'}}, "\x1b[13;28;13;1;256;1_"},
		{KeyEvent{Key: KeyControlRight, Mods: Ctrl | CtrlRight, Win32: Win32Key{VirtualKey: 0x11, ScanCode: 0x1D, Extended: true, HasUnicodeChar: true}}, "\x1b[17;29;0;1;260;1_"},
	})
}

// zig: input/key_encode.zig: win32: text that no single key typed
func TestWin32TextThatNoSingleKeyTyped(t *testing.T) {
	testWin32(t, []win32Case{
		// Input method text arrives without a key and is written as
		// plain text.
		{KeyEvent{UTF8: "日本語"}, "日本語"},
		{KeyEvent{Key: KeyEnter, UTF8: "あ"}, "あ"},
		{KeyEvent{Key: KeyE, UTF8: "e\u0301", UnshiftedCodepoint: 'e'}, "e\u0301"},
		// Nothing while composing, and nothing for a key with no code.
		{KeyEvent{Key: KeyA, Composing: true, UTF8: "a", UnshiftedCodepoint: 'a'}, ""},
		{KeyEvent{Key: KeyShiftLeft, Composing: true, Mods: Shift}, ""},
		{KeyEvent{}, ""},
		{KeyEvent{Action: Release, UTF8: "日"}, ""},
		// A key with no virtual key code writes its text, even a
		// control character.
		{KeyEvent{UTF8: "\r"}, "\r"},
		{KeyEvent{Key: KeyFn}, ""},
		// One key that types a character outside the Basic Multilingual
		// Plane writes two press records, one per surrogate, as
		// Windows Terminal does. The release carries no character.
		{KeyEvent{Key: KeyA, UTF8: "😀", UnshiftedCodepoint: 0x1F600}, "\x1b[65;30;55357;1;0;1_\x1b[65;30;56832;1;0;1_"},
		{KeyEvent{Action: Release, Key: KeyA, UnshiftedCodepoint: 0x1F600}, "\x1b[65;30;0;0;0;1_"},
	})
}

// zig: input/key_encode.zig: win32: macOS Option
func TestWin32MacOSOption(t *testing.T) {
	// Option that types text is AltGr on a Mac: right alt with left ctrl.
	optionA := KeyEvent{Key: KeyA, Mods: Alt, ConsumedMods: Alt, UTF8: "å", UnshiftedCodepoint: 'a'}
	for _, c := range []struct {
		e          KeyEvent
		o          OptionAsAlt
		mac, other string
	}{
		{optionA, OptionAsAltNone, "\x1b[65;30;229;1;9;1_", "\x1b[65;30;229;1;2;1_"},
		{optionA, OptionAsAltRight, "\x1b[65;30;229;1;9;1_", "\x1b[65;30;229;1;2;1_"},
		{KeyEvent{Action: Release, Key: KeyA, Mods: Alt, UnshiftedCodepoint: 'a'}, OptionAsAltNone, "\x1b[65;30;0;0;9;1_", "\x1b[65;30;0;0;2;1_"},
		{KeyEvent{Key: KeyA, Mods: Alt, UTF8: "a", UnshiftedCodepoint: 'a'}, OptionAsAltBoth, "\x1b[65;30;97;1;2;1_", "\x1b[65;30;97;1;2;1_"},
		{KeyEvent{Key: KeyA, Mods: Alt, UTF8: "a", UnshiftedCodepoint: 'a'}, OptionAsAltLeft, "\x1b[65;30;97;1;2;1_", "\x1b[65;30;97;1;2;1_"},
		// The Option keys themselves.
		{KeyEvent{Key: KeyAltLeft, Mods: Alt}, OptionAsAltNone, "\x1b[18;56;0;1;9;1_", "\x1b[18;56;0;1;2;1_"},
		{KeyEvent{Action: Release, Key: KeyAltLeft}, OptionAsAltNone, "\x1b[18;56;0;0;0;1_", "\x1b[18;56;0;0;0;1_"},
		{KeyEvent{Action: Release, Key: KeyAltLeft, Mods: Ctrl}, OptionAsAltNone, "\x1b[18;56;0;0;8;1_", "\x1b[18;56;0;0;8;1_"},
		{KeyEvent{Key: KeyAltRight, Mods: Alt | AltRight}, OptionAsAltLeft, "\x1b[18;56;0;1;265;1_", "\x1b[18;56;0;1;257;1_"},
		{KeyEvent{Key: KeyAltLeft, Mods: Alt}, OptionAsAltLeft, "\x1b[18;56;0;1;2;1_", "\x1b[18;56;0;1;2;1_"},
	} {
		o := KeyOptions{Win32Input: true, OptionAsAlt: c.o}
		expectKey(t, AppendKey, c.e, o, c.other)
		o.MacOS = true
		expectKey(t, AppendKey, c.e, o, c.mac)
	}
}

// zig: input/key_encode.zig: win32: repeat
func TestWin32Repeat(t *testing.T) {
	// Windows reports a held key as more presses, each with a repeat count of 1.
	testWin32(t, []win32Case{
		{KeyEvent{Action: Repeat, Key: KeyB, UTF8: "b", UnshiftedCodepoint: 'b'}, "\x1b[66;48;98;1;0;1_"},
	})
}

// zig: input/key_encode.zig: win32: kitty flags take precedence
func TestWin32KittyFlagsTakePrecedence(t *testing.T) {
	o := KeyOptions{KittyFlags: kitty.Disambiguate | kitty.ReportEvents}
	win32 := o
	win32.Win32Input = true
	for k := range Key(keyCount) {
		for _, action := range []Action{Press, Repeat, Release} {
			for _, mods := range []Mods{0, Ctrl, Shift | Alt} {
				cp, _ := k.Codepoint()
				e := KeyEvent{Action: action, Key: k, Mods: mods, UnshiftedCodepoint: cp}
				expectKeyAll(t, AppendKey, e, win32, string(AppendKey(nil, e, o)))
			}
		}
	}
}

// Any key value is accepted, as the ones of an embedder are not checked.
func TestWin32UnknownKeys(t *testing.T) {
	for _, k := range []Key{-1, keyCount, 1 << 20} {
		expectKeyAll(t, AppendKey, KeyEvent{Key: k, UTF8: "a"}, KeyOptions{Win32Input: true}, "a")
		expectKeyAll(t, AppendKey, KeyEvent{Key: k, Win32: Win32Key{VirtualKey: 0x41}}, KeyOptions{Win32Input: true}, "\x1b[65;0;0;1;0;1_")
	}
}
