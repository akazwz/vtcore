// Ported from Ghostty src/input/function_keys.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package input

import "strconv"

// The "PC style function keys" of xterm for the legacy protocols. Even the
// newest protocols keep these sequences, so they always come first. Mostly
// from foot's keymap.h: https://codeberg.org/dnkl/foot/src/branch/master/keymap.h
// (MIT License, see third_party/foot/LICENSE).

// modeReq is the state of cursor or keypad mode that an entry needs.
type modeReq uint8

const (
	modeAny modeReq = iota
	modeNormal
	modeApplication
)

// modifyKeysReq is the state of modifyOtherKeys that an entry needs. Only
// "other keys" (ESC [ > 4 ; 2 m) changes something: modifyKeysSet needs it
// off, modifyKeysSetOther needs it on.
// See https://invisible-island.net/xterm/modified-keys.html
type modifyKeysReq uint8

const (
	modifyKeysAny modifyKeysReq = iota
	modifyKeysSet
	modifyKeysSetOther
)

// functionKey is an entry of the table of a key.
type functionKey struct {
	// mods must be exactly the binding mods. If it is empty, any mods
	// match, unless noMods is set: then there must be none.
	mods   Mods
	noMods bool

	cursor          modeReq
	keypad          modeReq
	modifyOtherKeys modifyKeysReq

	// sequence is sent to the program, decbkm instead if DECBKM is set and
	// it is not empty.
	sequence string
	decbkm   string
}

// modifyOtherKeysMods are the combinations of modifiers of the modify
// other keys sequences. The code is the index plus 2.
var modifyOtherKeysMods = [...]Mods{
	Shift,
	Alt,
	Shift | Alt,
	Ctrl,
	Shift | Ctrl,
	Alt | Ctrl,
	Shift | Alt | Ctrl,
	Super,
	Shift | Super,
	Alt | Super,
	Shift | Alt | Super,
	Ctrl | Super,
	Shift | Ctrl | Super,
	Alt | Ctrl | Super,
	Shift | Alt | Ctrl | Super,
}

// functionKeys are the entries of each key, tried in order. No key has
// more than a few dozen.
var functionKeys = func() (t [keyCount][]functionKey) {
	set := func(k Key, e ...[]functionKey) {
		for _, e := range e {
			t[k] = append(t[k], e...)
		}
	}
	one := func(seq string) []functionKey { return []functionKey{{sequence: seq}} }

	set(KeyArrowUp, pcStyle("\x1b[1;", "A"), cursorKey("\x1b[A", "\x1bOA"))
	set(KeyArrowDown, pcStyle("\x1b[1;", "B"), cursorKey("\x1b[B", "\x1bOB"))
	set(KeyArrowRight, pcStyle("\x1b[1;", "C"), cursorKey("\x1b[C", "\x1bOC"))
	set(KeyArrowLeft, pcStyle("\x1b[1;", "D"), cursorKey("\x1b[D", "\x1bOD"))
	set(KeyHome, pcStyle("\x1b[1;", "H"), cursorKey("\x1b[H", "\x1bOH"))
	set(KeyEnd, pcStyle("\x1b[1;", "F"), cursorKey("\x1b[F", "\x1bOF"))
	set(KeyInsert, pcStyle("\x1b[2;", "~"), one("\x1b[2~"))
	set(KeyDelete, pcStyle("\x1b[3;", "~"), one("\x1b[3~"))
	set(KeyPageUp, pcStyle("\x1b[5;", "~"), one("\x1b[5~"))
	set(KeyPageDown, pcStyle("\x1b[6;", "~"), one("\x1b[6~"))
	set(KeyHelp, pcStyle("\x1b[28;", "~"), one("\x1b[28~"))
	set(KeyContextMenu, pcStyle("\x1b[29;", "~"), one("\x1b[29~"))

	set(KeyF1, pcStyle("\x1b[1;", "P"), one("\x1bOP"))
	set(KeyF2, pcStyle("\x1b[1;", "Q"), one("\x1bOQ"))
	set(KeyF3, pcStyle("\x1b[13;", "~"), one("\x1bOR"))
	set(KeyF4, pcStyle("\x1b[1;", "S"), one("\x1bOS"))
	for _, f := range []struct {
		k    Key
		code string
	}{
		{KeyF5, "15"}, {KeyF6, "17"}, {KeyF7, "18"}, {KeyF8, "19"}, {KeyF9, "20"},
		{KeyF10, "21"}, {KeyF11, "23"}, {KeyF12, "24"}, {KeyF13, "25"}, {KeyF14, "26"},
		{KeyF15, "28"}, {KeyF16, "29"}, {KeyF17, "31"}, {KeyF18, "32"}, {KeyF19, "33"},
		{KeyF20, "34"}, {KeyF21, "42"}, {KeyF22, "43"}, {KeyF23, "44"}, {KeyF24, "45"},
		{KeyF25, "46"},
	} {
		set(f.k, pcStyle("\x1b["+f.code+";", "~"), one("\x1b["+f.code+"~"))
	}

	for _, kp := range []struct {
		k              Key
		suffix, normal string
	}{
		{KeyNumpad0, "p", "0"}, {KeyNumpad1, "q", "1"}, {KeyNumpad2, "r", "2"},
		{KeyNumpad3, "s", "3"}, {KeyNumpad4, "t", "4"}, {KeyNumpad5, "u", "5"},
		{KeyNumpad6, "v", "6"}, {KeyNumpad7, "w", "7"}, {KeyNumpad8, "x", "8"},
		{KeyNumpad9, "y", "9"}, {KeyNumpadDecimal, "n", "."}, {KeyNumpadDivide, "o", "/"},
		{KeyNumpadMultiply, "j", "*"}, {KeyNumpadSubtract, "m", "-"},
		{KeyNumpadAdd, "k", "+"}, {KeyNumpadEnter, "M", "\r"},
	} {
		set(kp.k, kpKeys(kp.suffix, kp.normal))
	}
	set(KeyNumpadUp, pcStyle("\x1b[1;", "A"), cursorKey("\x1b[A", "\x1bOA"))
	set(KeyNumpadDown, pcStyle("\x1b[1;", "B"), cursorKey("\x1b[B", "\x1bOB"))
	set(KeyNumpadRight, pcStyle("\x1b[1;", "C"), cursorKey("\x1b[C", "\x1bOC"))
	set(KeyNumpadLeft, pcStyle("\x1b[1;", "D"), cursorKey("\x1b[D", "\x1bOD"))
	set(KeyNumpadBegin, pcStyle("\x1b[1;", "E"), cursorKey("\x1b[E", "\x1bOE"))
	set(KeyNumpadHome, pcStyle("\x1b[1;", "H"), cursorKey("\x1b[H", "\x1bOH"))
	set(KeyNumpadEnd, pcStyle("\x1b[1;", "F"), cursorKey("\x1b[F", "\x1bOF"))
	set(KeyNumpadInsert, pcStyle("\x1b[2;", "~"), one("\x1b[2~"))
	set(KeyNumpadDelete, pcStyle("\x1b[3;", "~"), one("\x1b[3~"))
	set(KeyNumpadPageUp, pcStyle("\x1b[5;", "~"), one("\x1b[5~"))
	set(KeyNumpadPageDown, pcStyle("\x1b[6;", "~"), one("\x1b[6~"))

	const set1, setOther = modifyKeysSet, modifyKeysSetOther
	set(KeyBackspace, []functionKey{
		// Modify keys normal.
		{mods: Shift, modifyOtherKeys: set1, sequence: "\x7f"},
		{mods: Alt, modifyOtherKeys: set1, sequence: "\x1b\x7f"},
		{mods: Alt | Shift, modifyOtherKeys: set1, sequence: "\x1b\x7f"},
		{mods: Ctrl | Shift, modifyOtherKeys: set1, sequence: "\x08"},
		{mods: Alt | Ctrl, modifyOtherKeys: set1, sequence: "\x1b\x08"},
		{mods: Alt | Shift | Ctrl, modifyOtherKeys: set1, sequence: "\x1b\x08"},
		{mods: Super, modifyOtherKeys: set1, sequence: "\x7f"},
		{mods: Super | Shift, modifyOtherKeys: set1, sequence: "\x7f"},
		{mods: Alt | Super, modifyOtherKeys: set1, sequence: "\x1b\x7f"},
		{mods: Alt | Super | Shift, modifyOtherKeys: set1, sequence: "\x1b\x7f"},
		{mods: Super | Ctrl, modifyOtherKeys: set1, sequence: "\x08"},
		{mods: Super | Ctrl | Shift, modifyOtherKeys: set1, sequence: "\x08"},
		{mods: Alt | Super | Ctrl, modifyOtherKeys: set1, sequence: "\x1b\x08"},
		{mods: Alt | Super | Ctrl | Shift, modifyOtherKeys: set1, sequence: "\x1b\x08"},

		// Modify keys other.
		{mods: Shift, modifyOtherKeys: setOther, sequence: "\x1b[27;2;127~"},
		{mods: Alt, modifyOtherKeys: setOther, sequence: "\x1b[27;3;127~"},
		{mods: Alt | Shift, modifyOtherKeys: setOther, sequence: "\x1b[27;4;127~"},
		{mods: Ctrl | Shift, modifyOtherKeys: setOther, sequence: "\x1b[27;6;127~"},
		{mods: Alt | Ctrl, modifyOtherKeys: setOther, sequence: "\x1b[27;7;127~"},
		{mods: Alt | Shift | Ctrl, modifyOtherKeys: setOther, sequence: "\x1b[27;8;127~"},
		{mods: Super, modifyOtherKeys: setOther, sequence: "\x1b[27;9;127~"},
		{mods: Super | Shift, modifyOtherKeys: setOther, sequence: "\x1b[27;10;127~"},
		{mods: Alt | Super, modifyOtherKeys: setOther, sequence: "\x1b[27;11;127~"},
		{mods: Alt | Super | Shift, modifyOtherKeys: setOther, sequence: "\x1b[27;12;127~"},
		{mods: Super | Ctrl, modifyOtherKeys: setOther, sequence: "\x1b[27;13;127~"},
		{mods: Super | Ctrl | Shift, modifyOtherKeys: setOther, sequence: "\x1b[27;14;127~"},
		{mods: Alt | Super | Ctrl, modifyOtherKeys: setOther, sequence: "\x1b[27;15;127~"},
		{mods: Alt | Super | Ctrl | Shift, modifyOtherKeys: setOther, sequence: "\x1b[27;16;127~"},

		{mods: Ctrl, sequence: "\x08", decbkm: "\x7f"},
		{sequence: "\x7f", decbkm: "\x08"},
	})

	set(KeyTab, []functionKey{
		{mods: Shift, modifyOtherKeys: set1, sequence: "\x1b[Z"},
		{mods: Alt, modifyOtherKeys: set1, sequence: "\x1b\t"},
		{mods: Shift, modifyOtherKeys: setOther, sequence: "\x1b[27;2;9~"},
		{mods: Alt, modifyOtherKeys: setOther, sequence: "\x1b[27;3;9~"},
	}, csi27From(Alt|Shift, "9"), one("\t"))

	set(KeyEnter, []functionKey{
		{mods: Shift, sequence: "\x1b[27;2;13~"},
		{mods: Alt, modifyOtherKeys: set1, sequence: "\x1b\r"},
		{mods: Alt, modifyOtherKeys: setOther, sequence: "\x1b[27;3;13~"},
	}, csi27From(Alt|Shift, "13"), one("\r"))

	set(KeyEscape, []functionKey{
		{mods: Shift, sequence: "\x1b[27;2;27~"},
		{mods: Alt, modifyOtherKeys: set1, sequence: "\x1b\x1b"},
		{mods: Alt, modifyOtherKeys: setOther, sequence: "\x1b[27;3;27~"},
	}, csi27From(Alt|Shift, "27"), one("\x1b"))

	return t
}()

// csi27From are CSI 27 ; mods ; code ~ for every combination from the
// first one on, in the order of modifyOtherKeysMods. The tables of the
// source list them one by one, in the same order.
func csi27From(first Mods, code string) []functionKey {
	var r []functionKey
	found := false
	for i, m := range modifyOtherKeysMods {
		found = found || m == first
		if found {
			r = append(r, functionKey{mods: m, sequence: "\x1b[27;" + strconv.Itoa(i+2) + ";" + code + "~"})
		}
	}
	return r
}

// kpKeys are the entries of a keypad key. suffix is the last character of
// the application sequence, such as "r" for numpad 2.
func kpKeys(suffix, normal string) []functionKey {
	r := []functionKey{{noMods: true, keypad: modeApplication, sequence: "\x1bO" + suffix}}
	for _, e := range pcStyle("\x1bO", suffix) {
		e.keypad = modeApplication
		r = append(r, e)
	}
	return append(r, functionKey{keypad: modeNormal, sequence: normal})
}

// cursorKey are the entries that depend on cursor key mode.
func cursorKey(normal, application string) []functionKey {
	return []functionKey{
		{cursor: modeNormal, sequence: normal},
		{cursor: modeApplication, sequence: application},
	}
}

// pcStyle is an entry for each combination of modifiers, with the code of
// the combination between prefix and suffix: "\x1b[1;" and "A" give
// "\x1b[1;2A" for shift.
func pcStyle(prefix, suffix string) []functionKey {
	r := make([]functionKey, len(modifyOtherKeysMods))
	for i, m := range modifyOtherKeysMods {
		r[i] = functionKey{mods: m, sequence: prefix + strconv.Itoa(i+2) + suffix}
	}
	return r
}
