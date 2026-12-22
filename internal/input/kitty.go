// Ported from Ghostty src/input/kitty.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package input

// kittyKey is how the Kitty keyboard protocol encodes a functional key.
type kittyKey struct {
	key      Key
	code     uint32
	final    byte
	modifier bool
}

// kittyKeys are the functional keys of the Kitty protocol, in the order of
// https://sw.kovidgoyal.net/kitty/keyboard-protocol/#functional-key-definitions
// The table is from foot's kitty-keymap.h (MIT License, see
// third_party/foot/LICENSE). There are about a hundred; they
// are searched linearly.
var kittyKeys = [...]kittyKey{
	{KeyEscape, 27, 'u', false},
	{KeyEnter, 13, 'u', false},
	{KeyTab, 9, 'u', false},
	{KeyBackspace, 127, 'u', false},
	{KeyInsert, 2, '~', false},
	{KeyDelete, 3, '~', false},
	{KeyArrowLeft, 1, 'D', false},
	{KeyArrowRight, 1, 'C', false},
	{KeyArrowUp, 1, 'A', false},
	{KeyArrowDown, 1, 'B', false},
	{KeyPageUp, 5, '~', false},
	{KeyPageDown, 6, '~', false},
	{KeyHome, 1, 'H', false},
	{KeyEnd, 1, 'F', false},
	{KeyCapsLock, 57358, 'u', true},
	{KeyScrollLock, 57359, 'u', false},
	{KeyNumLock, 57360, 'u', true},
	{KeyPrintScreen, 57361, 'u', false},
	{KeyPause, 57362, 'u', false},

	{KeyF1, 1, 'P', false},
	{KeyF2, 1, 'Q', false},
	{KeyF3, 13, '~', false},
	{KeyF4, 1, 'S', false},
	{KeyF5, 15, '~', false},
	{KeyF6, 17, '~', false},
	{KeyF7, 18, '~', false},
	{KeyF8, 19, '~', false},
	{KeyF9, 20, '~', false},
	{KeyF10, 21, '~', false},
	{KeyF11, 23, '~', false},
	{KeyF12, 24, '~', false},
	{KeyF13, 57376, 'u', false},
	{KeyF14, 57377, 'u', false},
	{KeyF15, 57378, 'u', false},
	{KeyF16, 57379, 'u', false},
	{KeyF17, 57380, 'u', false},
	{KeyF18, 57381, 'u', false},
	{KeyF19, 57382, 'u', false},
	{KeyF20, 57383, 'u', false},
	{KeyF21, 57384, 'u', false},
	{KeyF22, 57385, 'u', false},
	{KeyF23, 57386, 'u', false},
	{KeyF24, 57387, 'u', false},
	{KeyF25, 57388, 'u', false},

	{KeyNumpad0, 57399, 'u', false},
	{KeyNumpad1, 57400, 'u', false},
	{KeyNumpad2, 57401, 'u', false},
	{KeyNumpad3, 57402, 'u', false},
	{KeyNumpad4, 57403, 'u', false},
	{KeyNumpad5, 57404, 'u', false},
	{KeyNumpad6, 57405, 'u', false},
	{KeyNumpad7, 57406, 'u', false},
	{KeyNumpad8, 57407, 'u', false},
	{KeyNumpad9, 57408, 'u', false},
	{KeyNumpadDecimal, 57409, 'u', false},
	{KeyNumpadDivide, 57410, 'u', false},
	{KeyNumpadMultiply, 57411, 'u', false},
	{KeyNumpadSubtract, 57412, 'u', false},
	{KeyNumpadAdd, 57413, 'u', false},
	{KeyNumpadEnter, 57414, 'u', false},
	{KeyNumpadEqual, 57415, 'u', false},
	{KeyNumpadSeparator, 57416, 'u', false},
	{KeyNumpadLeft, 57417, 'u', false},
	{KeyNumpadRight, 57418, 'u', false},
	{KeyNumpadUp, 57419, 'u', false},
	{KeyNumpadDown, 57420, 'u', false},
	{KeyNumpadPageUp, 57421, 'u', false},
	{KeyNumpadPageDown, 57422, 'u', false},
	{KeyNumpadHome, 57423, 'u', false},
	{KeyNumpadEnd, 57424, 'u', false},
	{KeyNumpadInsert, 57425, 'u', false},
	{KeyNumpadDelete, 57426, 'u', false},
	{KeyNumpadBegin, 57427, 'u', false},

	{KeyShiftLeft, 57441, 'u', true},
	{KeyShiftRight, 57447, 'u', true},
	{KeyControlLeft, 57442, 'u', true},
	{KeyControlRight, 57448, 'u', true},
	{KeyMetaLeft, 57444, 'u', true},
	{KeyMetaRight, 57450, 'u', true},
	{KeyAltLeft, 57443, 'u', true},
	{KeyAltRight, 57449, 'u', true},
}
