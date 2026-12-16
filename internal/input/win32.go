// Ported from Ghostty src/input/win32.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package input

import (
	"unicode/utf16"
	"unicode/utf8"
)

// This file makes Windows key records (KEY_EVENT_RECORD) for
// win32-input-mode, see
// https://github.com/microsoft/terminal/blob/main/doc/specs/%234999%20-%20Improved%20keyboard%20handling%20in%20Conpty.md
//
// The values are those of a Windows 11 console window with a US layout and of
// the tables of Windows for that layout. The choices for other layouts, in
// charVirtualKey and ctrlChar, are from the tables of all layouts of Windows
// 11. They are only used for what the event does not have in Win32.

// Win32Key is what Windows said about a key. The zero value is nothing. Then
// the records can be wrong in some fields for some layouts.
type Win32Key struct {
	// VirtualKey is the virtual key code, the wParam of WM_KEYDOWN. 0 if
	// unknown.
	VirtualKey uint16
	// ScanCode is the scan code, the bits 16 to 23 of the lParam of
	// WM_KEYDOWN, without the prefix 0xE0 of an extended key. 0 if unknown.
	ScanCode uint16
	// Extended is set for an extended key, bit 24 of the lParam of
	// WM_KEYDOWN. It is only read if ScanCode is set.
	Extended bool
	// HasUnicodeChar is set if UnicodeChar is known.
	HasUnicodeChar bool
	// UnicodeChar is the character that the key typed, from WM_CHAR, as a
	// UTF-16 code unit. 0 if it typed none.
	UnicodeChar uint16
}

// controlKeyState are the bits of dwControlKeyState.
type controlKeyState uint16

const (
	stateRightAlt controlKeyState = 1 << iota
	stateLeftAlt
	stateRightCtrl
	stateLeftCtrl
	stateShift
	stateNumLock
	stateScrollLock
	stateCapsLock
	stateEnhanced
)

// win32Record is a key record, without its repeat count, which is always 1.
type win32Record struct {
	vk uint8
	// sc is without the prefix 0xE0 of an extended key, which is the bit
	// stateEnhanced.
	sc uint8
	// char is a codepoint. A record has one UTF-16 code unit, so a character
	// that needs two becomes two records.
	char  uint32
	down  bool
	state controlKeyState
}

func (s *controlKeyState) set(bit controlKeyState, on bool) {
	*s &^= bit
	if on {
		*s |= bit
	}
}

// Virtual key codes.
const (
	vkCancel     = 0x03
	vkProcessKey = 0xE5
)

// newWin32Record returns the record of an event. ok is false for a key without
// a virtual key code.
//
// Windows applies num lock and ctrl+break to the virtual key codes that it
// reports, so one in e.Win32 is used as it is.
func newWin32Record(e KeyEvent, o KeyOptions) (_ win32Record, ok bool) {
	mods := e.Mods
	down := e.Action != Release
	givenVK, hasVK := givenCode(e.Win32.VirtualKey)
	givenSC, hasSC := givenCode(e.Win32.ScanCode)

	// The navigation functions of the keypad are keys of their own here.
	// Windows reports them as the digit keys with num lock off.
	physical, navKey := keypadKey(e.Key)

	// A digit key of the keypad that typed its digit means that num lock is
	// on, even if the mods do not say so. macOS never reports num lock, and
	// the keypad of a Mac always types digits.
	navVK, hasNav := numLockOffVirtualKey(physical)
	typed := hasNav && !navKey && typedNumLockChar(e, physical)
	numLock := mods.Has(NumLock) || typed

	var state controlKeyState
	state.set(stateShift, mods.Has(Shift))
	state.set(stateLeftCtrl, mods.Has(Ctrl) && !mods.Has(CtrlRight))
	state.set(stateRightCtrl, mods.Has(Ctrl|CtrlRight))
	state.set(stateCapsLock, mods.Has(CapsLock))
	state.set(stateNumLock, numLock)

	// The bit of a modifier key itself is set while it is down and clear in
	// its release, whatever the mods are.
	switch physical {
	case KeyShiftLeft, KeyShiftRight:
		state.set(stateShift, down)
	case KeyControlLeft, KeyControlRight:
		state.set(stateLeftCtrl, down && physical == KeyControlLeft)
		state.set(stateRightCtrl, down && physical == KeyControlRight)
	}

	// Alt is last, because option on a Mac can set left ctrl, too.
	altDown, altRight := mods.Has(Alt), mods.Has(AltRight)
	switch physical {
	case KeyAltLeft:
		altDown, altRight = down, false
	case KeyAltRight:
		altDown, altRight = down, true
	}
	switch {
	case !altDown:
	case optionIsAltGr(altRight, o):
		// Option that types text is AltGr, which Windows reports as right
		// alt with left ctrl. Programs take left alt with a character as a
		// shortcut: option+a, which types "å", would run Alt+A.
		state |= stateRightAlt | stateLeftCtrl
	case altRight:
		state |= stateRightAlt
	default:
		state |= stateLeftAlt
	}

	// A digit of the keypad is a navigation key with num lock off, and also
	// with shift and num lock on. In the second case Windows clears the shift
	// bit in the record of the key. It also sends a release of shift before
	// and a press after it, which no program needs.
	var nav bool
	if hasVK {
		nav = hasNav && navVK == givenVK
	} else {
		nav = hasNav && !typed && (navKey || !numLock || mods.Has(Shift))
	}
	if nav && numLock && mods.Has(Shift) && !navKey {
		state.set(stateShift, false)
	}

	// Ctrl makes break of pause. Windows reports it as VK_CANCEL with the
	// scan code E0 46, and the host raises CTRL_BREAK_EVENT only for that.
	ctrlBreak := physical == KeyPause && mods.Has(Ctrl)
	if hasVK {
		ctrlBreak = givenVK == vkCancel
	}

	var vk uint8
	switch {
	case hasVK:
		vk = givenVK
	case ctrlBreak:
		vk = vkCancel
	case nav:
		vk = navVK
	default:
		vk = virtualKey(physical, e.UnshiftedCodepoint)
	}
	if vk == 0 {
		return win32Record{}, false
	}

	var scan uint16
	switch {
	case hasSC:
		scan = uint16(givenSC)
		if e.Win32.Extended {
			scan |= 0xE000
		}
	case ctrlBreak:
		scan = 0xE046
	default:
		if physical >= 0 && physical < keyCount {
			scan = scanCodes[physical]
		}
	}
	state.set(stateEnhanced, scan>>8 == 0xE0)

	char, ok := givenChar(e)
	if !ok {
		char = recordChar(e, physical, vk, nav)
	}
	return win32Record{vk: vk, sc: uint8(scan), char: char, down: down, state: state}, true
}

// keypadKey returns the digit key of a navigation key of the keypad, or the key
// itself.
func keypadKey(k Key) (_ Key, nav bool) {
	switch k {
	case KeyNumpadInsert:
		return KeyNumpad0, true
	case KeyNumpadEnd:
		return KeyNumpad1, true
	case KeyNumpadDown:
		return KeyNumpad2, true
	case KeyNumpadPageDown:
		return KeyNumpad3, true
	case KeyNumpadLeft:
		return KeyNumpad4, true
	case KeyNumpadBegin:
		return KeyNumpad5, true
	case KeyNumpadRight:
		return KeyNumpad6, true
	case KeyNumpadHome:
		return KeyNumpad7, true
	case KeyNumpadUp:
		return KeyNumpad8, true
	case KeyNumpadPageUp:
		return KeyNumpad9, true
	case KeyNumpadDelete:
		return KeyNumpadDecimal, true
	}
	return k, false
}

// givenCode returns a code of Win32. They have 8 bits in a record, so a larger
// one is not from Windows.
func givenCode(v uint16) (uint8, bool) { return uint8(v), v != 0 && v <= 0xFF }

// givenChar returns the character of Win32.
func givenChar(e KeyEvent) (uint32, bool) {
	w := e.Win32
	if !w.HasUnicodeChar {
		return 0, false
	}
	// Windows sends one record for each half of a surrogate pair. Here is
	// only one of them, so the character is from the text.
	if utf16.IsSurrogate(rune(w.UnicodeChar)) && e.Action != Release {
		if cp, ok := singleCodepoint(e.UTF8); ok && cp > 0xFFFF {
			return cp, true
		}
	}
	return uint32(w.UnicodeChar), true
}

// optionIsAltGr reports whether the option key of this side types text.
func optionIsAltGr(right bool, o KeyOptions) bool {
	if !o.MacOS {
		return false
	}
	switch o.OptionAsAlt {
	case OptionAsAltNone:
		return true
	case OptionAsAltLeft:
		return right
	case OptionAsAltRight:
		return !right
	}
	return false
}

// typedNumLockChar reports whether the text or the unshifted codepoint is what
// the key of the keypad types with num lock on. The decimal key types a comma
// with some layouts.
func typedNumLockChar(e KeyEvent, physical Key) bool {
	want := numLockOnChar(physical)
	if want == 0 {
		return false
	}
	typed, _ := singleCodepoint(e.UTF8)
	for _, cp := range [2]uint32{e.UnshiftedCodepoint, typed} {
		if cp == want || want == '.' && cp == ',' {
			return true
		}
	}
	return false
}

// numLockOnChar is the character of a digit or decimal key of the keypad with
// num lock on, or 0.
func numLockOnChar(k Key) uint32 {
	switch {
	case k >= KeyNumpad0 && k <= KeyNumpad9:
		return '0' + uint32(k-KeyNumpad0)
	case k == KeyNumpadDecimal:
		return '.'
	}
	return 0
}

// singleCodepoint returns the codepoint of a text that has exactly one.
func singleCodepoint(s string) (uint32, bool) {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || n != len(s) || r == utf8.RuneError && n == 1 {
		return 0, false
	}
	return uint32(r), true
}

// isKeyText reports whether the text is what the key typed, and so is part of
// the record. Other text, such as a composed string or that of an input method
// confirmed with enter, is sent as it is, as Windows Terminal does.
func isKeyText(e KeyEvent) bool {
	cp, ok := singleCodepoint(e.UTF8)
	if !ok {
		return false
	}
	// Control characters are of keys such as enter and backspace.
	if cp < 0x20 || cp == 0x7F {
		return true
	}
	// A key with a virtual key code typed it, unless an input method used it.
	if vk, ok := givenCode(e.Win32.VirtualKey); ok {
		return vk != vkProcessKey
	}
	return isTextKey(e.Key)
}

// recordChar is the character of the record of an event.
func recordChar(e KeyEvent, physical Key, vk uint8, nav bool) uint32 {
	mods := e.Mods

	// A key released while alt is held has none, and neither has a navigation
	// key, even if there is a text.
	if e.Action == Release && mods.Has(Alt) || nav {
		return 0
	}

	// The text, unless ctrl changed it. Ctrl and alt that the layout used for
	// the text, as with AltGr, do not count.
	if !e.EffectiveMods().Has(Ctrl) && isKeyText(e) {
		if cp, _ := singleCodepoint(e.UTF8); cp >= 0x20 && cp != 0x7F {
			return cp
		}
	}

	if mods.Has(Ctrl) {
		// Without AltGr, ctrl with alt types nothing.
		if mods.Has(Alt) {
			return 0
		}
		return ctrlChar(vk, usVirtualKeys.at(physical), e.UnshiftedCodepoint, mods.Has(Shift))
	}

	switch physical {
	case KeyEnter, KeyNumpadEnter:
		return '\r'
	case KeyTab:
		return '\t'
	case KeyBackspace:
		return 0x08
	case KeyEscape:
		return 0x1B
	case KeyNumpadMultiply:
		return '*'
	case KeyNumpadAdd:
		return '+'
	case KeyNumpadSubtract:
		return '-'
	case KeyNumpadDivide:
		return '/'
	}
	if c := numLockOnChar(physical); c != 0 {
		return c
	}
	return textKeyChar(e, physical)
}

// textKeyChar is the character of a text key without ctrl. Without the text, it
// is the unshifted codepoint, shifted as with a US layout.
func textKeyChar(e KeyEvent, physical Key) uint32 {
	us := usLayoutChars(physical)
	if us == "" {
		return 0
	}
	shift, caps := e.Mods.Has(Shift), e.Mods.Has(CapsLock)

	if u := e.UnshiftedCodepoint; u != 0 && u != uint32(us[0]) {
		// Another layout. Only ASCII letters can be shifted here.
		if u > 0xFFFF || u < 0x20 {
			return 0
		}
		if u >= 'a' && u <= 'z' && shift != caps {
			return u - ('a' - 'A')
		}
		return u
	}

	letter := us[0] >= 'a' && us[0] <= 'z'
	if shift != (caps && letter) {
		return uint32(us[1])
	}
	return uint32(us[0])
}

// ctrlChar is the character that Windows gives for ctrl with a key.
//
// vk is the virtual key code of the record, us the one that the key has with a
// US layout, and unshifted what it types without modifiers.
//
// With a US keyboard, ctrl with "[", "\" and "]" gives ESC, 0x1C and 0x1D. Most
// other layouts give these for the same physical keys, whatever they type, so
// they are chosen by us and not by vk. With a German keyboard, ctrl+ü gives
// ESC, because "ü" is where "[" is with a US one.
func ctrlChar(vk, us uint8, unshifted uint32, shift bool) uint32 {
	if vk >= 'A' && vk <= 'Z' {
		return uint32(vk) - 0x40
	}
	unlessShift := func(c uint32) uint32 {
		if shift {
			return 0
		}
		return c
	}
	switch us {
	case 0xDB: // [
		return unlessShift(0x1B)
	case 0xDC, 0xE2: // \
		return unlessShift(0x1C)
	case 0xDD: // ]
		return unlessShift(0x1D)
	}
	switch vk {
	case vkCancel:
		return 0x03
	case '6': // ^
		if shift {
			return 0x1E
		}
	case 0xBD: // _
		// With US and German layouts, this is ctrl+shift with the key that
		// types "-". Nordic, Swiss, Spanish and Italian ones have it for ctrl
		// alone. The event does not say which one it is.
		//
		// A key can have this code only for its US position, and type
		// something else, such as "'" with Spanish. It gives nothing. An
		// unknown character is taken as "-".
		if shift && (unshifted == '-' || unshifted == 0) {
			return 0x1F
		}
	case 0x20: // space
		return unlessShift(0x20)
	case 0x0D: // enter
		return unlessShift(0x0A)
	case 0x08: // backspace
		return unlessShift(0x7F)
	case 0x1B: // escape
		return unlessShift(0x1B)
	}
	return 0
}

// isTextKey reports whether a key types text of its own.
func isTextKey(k Key) bool {
	if usLayoutChars(k) != "" || k >= KeyNumpad0 && k <= KeyNumpad9 {
		return true
	}
	switch k {
	case KeyNumpadDecimal, KeyNumpadDivide, KeyNumpadMultiply, KeyNumpadSubtract,
		KeyNumpadAdd, KeyNumpadComma, KeyNumpadSeparator, KeyNumpadEqual:
		return true
	}
	return false
}

// usLayoutChars are the characters of a text key with a US layout, without and
// with shift.
func usLayoutChars(k Key) string {
	if k >= KeyA && k <= KeyZ {
		const letters = "aAbBcCdDeEfFgGhHiIjJkKlLmMnNoOpPqQrRsStTuUvVwWxXyYzZ"
		i := 2 * int(k-KeyA)
		return letters[i : i+2]
	}
	if isDigitKey(k) {
		const digits = "0)1!2@3#4$5%6^7&8*9("
		i := 2 * int(k-KeyDigit0)
		return digits[i : i+2]
	}
	switch k {
	case KeyBackquote:
		return "`~"
	case KeyMinus:
		return "-_"
	case KeyEqual:
		return "=+"
	case KeyBracketLeft:
		return "[{"
	case KeyBracketRight:
		return "]}"
	case KeyBackslash, KeyIntlBackslash:
		return `\|`
	case KeySemicolon:
		return ";:"
	case KeyQuote:
		return `'"`
	case KeyComma:
		return ",<"
	case KeyPeriod:
		return ".>"
	case KeySlash:
		return "/?"
	case KeySpace:
		return "  "
	}
	return ""
}

// numLockOffVirtualKey is the virtual key code of a key of the keypad with num
// lock off. ok is false if num lock does not change it.
func numLockOffVirtualKey(k Key) (_ uint8, ok bool) {
	if k >= KeyNumpad0 && k <= KeyNumpad9 {
		return [10]uint8{
			0x2D, // insert
			0x23, // end
			0x28, // down
			0x22, // page down
			0x25, // left
			0x0C, // clear
			0x27, // right
			0x24, // home
			0x26, // up
			0x21, // page up
		}[k-KeyNumpad0], true
	}
	return 0x2E, k == KeyNumpadDecimal // delete
}

// virtualKey is the virtual key code of a key, or 0. The layout is not known, so
// the first of these is used:
//
//  1. The code of the letter or digit that it types. Windows does this with
//     every layout.
//  2. The code of its digit, for a key of the digit row. With a Czech layout,
//     the key 1 types "+" and has still the code of 1.
//  3. The code of charVirtualKey for the character that it types.
//  4. The code of its position with a US layout.
func virtualKey(k Key, unshifted uint32) uint8 {
	if usLayoutChars(k) != "" {
		switch {
		case unshifted >= 'a' && unshifted <= 'z':
			return uint8(unshifted) - ('a' - 'A')
		case unshifted >= '0' && unshifted <= '9':
			return uint8(unshifted)
		}
		if !isDigitKey(k) {
			if vk := charVirtualKey(k, unshifted); vk != 0 {
				return vk
			}
		}
	}
	return usVirtualKeys.at(k)
}

// charVirtualKey is the virtual key code of the punctuation key that types
// unshifted, or 0 if the character does not decide it. k is its position.
//
// Windows documents the codes of "+", ",", "-" and "." for any layout, which is
// right for nearly all of them. Each layout chooses the others. Every layout
// that types "ß", "å" or "ñ" with a punctuation key has the same code for it.
func charVirtualKey(k Key, unshifted uint32) uint8 {
	switch unshifted {
	case '+':
		return 0xBB
	case ',':
		return 0xBC
	case '-':
		return 0xBD
	case '.':
		// Russian, Ukrainian and similar layouts type it with the key of "/"
		// and keep its code.
		if k != KeySlash {
			return 0xBE
		}
	case 'ß':
		return 0xDB
	case 'å':
		return 0xDD
	case 'ñ':
		return 0xC0
	}
	return 0
}

// isDigitKey reports whether a key is a digit above the letters.
func isDigitKey(k Key) bool { return k >= KeyDigit0 && k <= KeyDigit9 }

type virtualKeyTable [keyCount]uint8

func (t *virtualKeyTable) at(k Key) uint8 {
	if k < 0 || k >= keyCount {
		return 0
	}
	return t[k]
}

// usVirtualKeys are the virtual key codes of the positions with a US layout.
var usVirtualKeys = func() virtualKeyTable {
	t := virtualKeyTable{
		KeyBackspace:          0x08,
		KeyTab:                0x09,
		KeyEnter:              0x0D,
		KeyNumpadEnter:        0x0D,
		KeyShiftLeft:          0x10,
		KeyShiftRight:         0x10,
		KeyControlLeft:        0x11,
		KeyControlRight:       0x11,
		KeyAltLeft:            0x12,
		KeyAltRight:           0x12,
		KeyPause:              0x13,
		KeyCapsLock:           0x14,
		KeyKanaMode:           0x15,
		KeyConvert:            0x1C,
		KeyNonConvert:         0x1D,
		KeyEscape:             0x1B,
		KeySpace:              0x20,
		KeyPageUp:             0x21,
		KeyPageDown:           0x22,
		KeyEnd:                0x23,
		KeyHome:               0x24,
		KeyArrowLeft:          0x25,
		KeyArrowUp:            0x26,
		KeyArrowRight:         0x27,
		KeyArrowDown:          0x28,
		KeyPrintScreen:        0x2C,
		KeyInsert:             0x2D,
		KeyDelete:             0x2E,
		KeyHelp:               0x2F,
		KeyMetaLeft:           0x5B,
		KeyMetaRight:          0x5C,
		KeyContextMenu:        0x5D,
		KeySleep:              0x5F,
		KeyNumpadMultiply:     0x6A,
		KeyNumpadAdd:          0x6B,
		KeyNumpadSeparator:    0x6C,
		KeyNumpadSubtract:     0x6D,
		KeyNumpadDecimal:      0x6E,
		KeyNumpadDivide:       0x6F,
		KeyNumLock:            0x90,
		KeyScrollLock:         0x91,
		KeyNumpadEqual:        0x0C, // VK_CLEAR, as Windows maps its scan code
		KeyBrowserBack:        0xA6,
		KeyBrowserForward:     0xA7,
		KeyBrowserRefresh:     0xA8,
		KeyBrowserStop:        0xA9,
		KeyBrowserSearch:      0xAA,
		KeyBrowserFavorites:   0xAB,
		KeyBrowserHome:        0xAC,
		KeyAudioVolumeMute:    0xAD,
		KeyAudioVolumeDown:    0xAE,
		KeyAudioVolumeUp:      0xAF,
		KeyMediaTrackNext:     0xB0,
		KeyMediaTrackPrevious: 0xB1,
		KeyMediaStop:          0xB2,
		KeyMediaPlayPause:     0xB3,
		KeyLaunchMail:         0xB4,
		KeyMediaSelect:        0xB5,
		KeyLaunchApp1:         0xB6,
		KeyLaunchApp2:         0xB7,
		KeySemicolon:          0xBA,
		KeyEqual:              0xBB,
		KeyComma:              0xBC,
		KeyMinus:              0xBD,
		KeyPeriod:             0xBE,
		KeySlash:              0xBF,
		KeyBackquote:          0xC0,
		KeyIntlRo:             0xC1,
		KeyNumpadComma:        0xC2,
		KeyBracketLeft:        0xDB,
		KeyBackslash:          0xDC,
		KeyIntlYen:            0xDC,
		KeyBracketRight:       0xDD,
		KeyQuote:              0xDE,
		KeyIntlBackslash:      0xE2,
	}
	for i := range 26 {
		t[int(KeyA)+i] = uint8('A' + i)
	}
	for i := range 10 {
		t[int(KeyDigit0)+i] = uint8('0' + i)
		t[int(KeyNumpad0)+i] = uint8(0x60 + i)
	}
	for i := range 24 {
		t[int(KeyF1)+i] = uint8(0x70 + i)
	}
	return t
}()

// scanCodes are the Windows scan codes of the keys. The prefix 0xE0 marks an
// extended key. They are the Windows column of src/input/keycodes.zig, which is
// from Chromium's dom_code_data.inc, see third_party/chromium/LICENSE.
var scanCodes = [keyCount]uint16{
	KeyBackquote:          0x29,
	KeyBackslash:          0x2B,
	KeyBracketLeft:        0x1A,
	KeyBracketRight:       0x1B,
	KeyComma:              0x33,
	KeyDigit0:             0x0B,
	KeyDigit1:             0x02,
	KeyDigit2:             0x03,
	KeyDigit3:             0x04,
	KeyDigit4:             0x05,
	KeyDigit5:             0x06,
	KeyDigit6:             0x07,
	KeyDigit7:             0x08,
	KeyDigit8:             0x09,
	KeyDigit9:             0x0A,
	KeyEqual:              0x0D,
	KeyIntlBackslash:      0x56,
	KeyIntlRo:             0x73,
	KeyIntlYen:            0x7D,
	KeyA:                  0x1E,
	KeyB:                  0x30,
	KeyC:                  0x2E,
	KeyD:                  0x20,
	KeyE:                  0x12,
	KeyF:                  0x21,
	KeyG:                  0x22,
	KeyH:                  0x23,
	KeyI:                  0x17,
	KeyJ:                  0x24,
	KeyK:                  0x25,
	KeyL:                  0x26,
	KeyM:                  0x32,
	KeyN:                  0x31,
	KeyO:                  0x18,
	KeyP:                  0x19,
	KeyQ:                  0x10,
	KeyR:                  0x13,
	KeyS:                  0x1F,
	KeyT:                  0x14,
	KeyU:                  0x16,
	KeyV:                  0x2F,
	KeyW:                  0x11,
	KeyX:                  0x2D,
	KeyY:                  0x15,
	KeyZ:                  0x2C,
	KeyMinus:              0x0C,
	KeyPeriod:             0x34,
	KeyQuote:              0x28,
	KeySemicolon:          0x27,
	KeySlash:              0x35,
	KeyAltLeft:            0x38,
	KeyAltRight:           0xE038,
	KeyBackspace:          0x0E,
	KeyCapsLock:           0x3A,
	KeyContextMenu:        0xE05D,
	KeyControlLeft:        0x1D,
	KeyControlRight:       0xE01D,
	KeyEnter:              0x1C,
	KeyMetaLeft:           0xE05B,
	KeyMetaRight:          0xE05C,
	KeyShiftLeft:          0x2A,
	KeyShiftRight:         0x36,
	KeySpace:              0x39,
	KeyTab:                0x0F,
	KeyConvert:            0x79,
	KeyKanaMode:           0x70,
	KeyNonConvert:         0x7B,
	KeyDelete:             0xE053,
	KeyEnd:                0xE04F,
	KeyHelp:               0xE03B,
	KeyHome:               0xE047,
	KeyInsert:             0xE052,
	KeyPageDown:           0xE051,
	KeyPageUp:             0xE049,
	KeyArrowDown:          0xE050,
	KeyArrowLeft:          0xE04B,
	KeyArrowRight:         0xE04D,
	KeyArrowUp:            0xE048,
	KeyNumLock:            0xE045,
	KeyNumpad0:            0x52,
	KeyNumpad1:            0x4F,
	KeyNumpad2:            0x50,
	KeyNumpad3:            0x51,
	KeyNumpad4:            0x4B,
	KeyNumpad5:            0x4C,
	KeyNumpad6:            0x4D,
	KeyNumpad7:            0x47,
	KeyNumpad8:            0x48,
	KeyNumpad9:            0x49,
	KeyNumpadAdd:          0x4E,
	KeyNumpadComma:        0x7E,
	KeyNumpadDecimal:      0x53,
	KeyNumpadDivide:       0xE035,
	KeyNumpadEnter:        0xE01C,
	KeyNumpadEqual:        0x59,
	KeyNumpadMultiply:     0x37,
	KeyNumpadSubtract:     0x4A,
	KeyEscape:             0x01,
	KeyF1:                 0x3B,
	KeyF2:                 0x3C,
	KeyF3:                 0x3D,
	KeyF4:                 0x3E,
	KeyF5:                 0x3F,
	KeyF6:                 0x40,
	KeyF7:                 0x41,
	KeyF8:                 0x42,
	KeyF9:                 0x43,
	KeyF10:                0x44,
	KeyF11:                0x57,
	KeyF12:                0x58,
	KeyF13:                0x64,
	KeyF14:                0x65,
	KeyF15:                0x66,
	KeyF16:                0x67,
	KeyF17:                0x68,
	KeyF18:                0x69,
	KeyF19:                0x6A,
	KeyF20:                0x6B,
	KeyF21:                0x6C,
	KeyF22:                0x6D,
	KeyF23:                0x6E,
	KeyF24:                0x76,
	KeyPrintScreen:        0xE037,
	KeyScrollLock:         0x46,
	KeyPause:              0x45,
	KeyBrowserBack:        0xE06A,
	KeyBrowserFavorites:   0xE066,
	KeyBrowserForward:     0xE069,
	KeyBrowserHome:        0xE032,
	KeyBrowserRefresh:     0xE067,
	KeyBrowserSearch:      0xE065,
	KeyBrowserStop:        0xE068,
	KeyEject:              0xE02C,
	KeyLaunchApp1:         0xE06B,
	KeyLaunchApp2:         0xE021,
	KeyLaunchMail:         0xE06C,
	KeyMediaPlayPause:     0xE022,
	KeyMediaSelect:        0xE06D,
	KeyMediaStop:          0xE024,
	KeyMediaTrackNext:     0xE019,
	KeyMediaTrackPrevious: 0xE010,
	KeyPower:              0xE05E,
	KeySleep:              0xE05F,
	KeyAudioVolumeDown:    0xE02E,
	KeyAudioVolumeMute:    0xE020,
	KeyAudioVolumeUp:      0xE030,
	KeyWakeUp:             0xE063,
	KeyCopy:               0xE018,
	KeyCut:                0xE017,
	KeyPaste:              0xE00A,
}
