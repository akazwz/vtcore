// Ported from Ghostty src/input/key.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package input encodes key and mouse events for the program in the terminal.
package input

import (
	"strconv"
	"strings"
)

// KeyEvent is a key event of the embedder: what is needed to encode it,
// whatever the windowing system.
type KeyEvent struct {
	// Action is press, release or repeat.
	Action Action
	// Key is the physical key, independent of the layout.
	Key Key
	// Mods are the pressed modifiers.
	Mods Mods
	// ConsumedMods are the modifiers that were used to produce UTF8. They
	// mean nothing if UTF8 is empty.
	ConsumedMods Mods
	// Composing is set in the middle of a dead key composition. UTF8 is
	// then the preedit text.
	Composing bool
	// UTF8 is the text of the event, if any.
	UTF8 string
	// UnshiftedCodepoint is the codepoint of the key without shift: 'a'
	// for shift+a. 0 if unknown.
	UnshiftedCodepoint uint32
	// Win32 is what Windows said about the key, for win32-input-mode. It is
	// optional.
	Win32 Win32Key
}

// EffectiveMods are the modifiers that were not used to produce the text.
func (e KeyEvent) EffectiveMods() Mods {
	if len(e.UTF8) == 0 {
		return e.Mods
	}
	return e.Mods.Unset(e.ConsumedMods)
}

// Action is the action of a key event.
type Action uint8

// Actions. The zero value is press, the default of the source.
const (
	Press Action = iota
	Release
	Repeat
)

// Key is a physical key, named as in the W3C UI Events KeyboardEvent code
// values. The constants are in keys.go, in the order of the source.
type Key int32

// String is the name of the key in the source, in snake case.
func (k Key) String() string {
	if k < 0 || k >= keyCount {
		return "Key(" + strconv.Itoa(int(k)) + ")"
	}
	return keyNames[k]
}

// KeyFromASCII returns the key that produces an ASCII character, never a
// keypad key: '0' is KeyDigit0.
func KeyFromASCII(ch byte) (Key, bool) {
	for _, e := range codepointMap {
		if e.key.Keypad() {
			continue
		}
		if e.cp == uint32(ch) {
			return e.key, true
		}
	}
	return 0, false
}

// KeyFromW3C returns the key of a W3C code, such as "KeyA" or "Digit1".
func KeyFromW3C(code string) (Key, bool) {
	// If the code is bigger than the buffer of the source it can't match.
	if len(code) > 128 {
		return 0, false
	}
	if k, ok := keyByName(strings.ToLower(code)); ok {
		return k, true
	}
	// FooBar becomes foo_bar.
	var b strings.Builder
	for i := 0; i < len(code); i++ {
		ch := code[i]
		switch {
		case ch >= 'a' && ch <= 'z':
			b.WriteByte(ch)
		case ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9':
			if i > 0 {
				b.WriteByte('_')
			}
			if ch >= 'A' && ch <= 'Z' {
				ch += 'a' - 'A'
			}
			b.WriteByte(ch)
		default:
			return 0, false
		}
	}
	if b.Len() > 128 {
		return 0, false
	}
	return keyByName(b.String())
}

// strings.ToLower is ASCII lower casing for the ASCII names; a name with
// other bytes can not match.
func keyByName(name string) (Key, bool) {
	for i, n := range keyNames {
		if n == name {
			return Key(i), true
		}
	}
	return 0, false
}

// W3C is the W3C code of the key: "KeyA", "Digit1", "F1".
func (k Key) W3C() string {
	name := k.String()
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		switch {
		case i == 0:
			b.WriteByte(upper(name[i]))
		case name[i] == '_':
			i++
			b.WriteByte(upper(name[i]))
		default:
			b.WriteByte(name[i])
		}
	}
	return b.String()
}

func upper(c byte) byte {
	if c >= 'a' && c <= 'z' {
		return c - ('a' - 'A')
	}
	return c
}

// Printable reports whether the key produces a character.
func (k Key) Printable() bool {
	for _, e := range codepointMap {
		if e.key == k {
			return true
		}
	}
	return false
}

// Modifier reports whether the key is shift, control, alt or meta.
func (k Key) Modifier() bool {
	switch k {
	case KeyShiftLeft, KeyControlLeft, KeyAltLeft, KeyMetaLeft,
		KeyShiftRight, KeyControlRight, KeyAltRight, KeyMetaRight:
		return true
	}
	return false
}

// ShouldBeRemappable reports whether the system may remap the key: all but
// the writing system keys (§3.1.1 of the W3C codes).
func (k Key) ShouldBeRemappable() bool {
	return !(k >= KeyBackquote && k <= KeySlash)
}

// Keypad reports whether it is a numpad key.
func (k Key) Keypad() bool { return strings.HasPrefix(k.String(), "numpad_") }

// Codepoint is the character of a printable key.
func (k Key) Codepoint() (uint32, bool) {
	for _, e := range codepointMap {
		if e.key == k {
			return e.cp, true
		}
	}
	return 0, false
}

// CtrlOrSuper reports whether the key is meta on macOS, or control
// elsewhere.
func (k Key) CtrlOrSuper(macOS bool) bool {
	if macOS {
		return k == KeyMetaLeft || k == KeyMetaRight
	}
	return k == KeyControlLeft || k == KeyControlRight
}

// LeftOrRightShift reports whether the key is a shift key.
func (k Key) LeftOrRightShift() bool { return k == KeyShiftLeft || k == KeyShiftRight }

// LeftOrRightAlt reports whether the key is an alt key.
func (k Key) LeftOrRightAlt() bool { return k == KeyAltLeft || k == KeyAltRight }

// CtrlOrSuper sets super on macOS and ctrl elsewhere.
func CtrlOrSuper(m Mods, macOS bool) Mods {
	if macOS {
		return m | Super
	}
	return m | Ctrl
}

type codepointKey struct {
	cp  uint32
	key Key
}

// codepointMap: the keypad keys must be last, so that KeyFromASCII does not
// find them before the other keys.
var codepointMap = []codepointKey{
	{'a', KeyA}, {'b', KeyB}, {'c', KeyC}, {'d', KeyD}, {'e', KeyE}, {'f', KeyF},
	{'g', KeyG}, {'h', KeyH}, {'i', KeyI}, {'j', KeyJ}, {'k', KeyK}, {'l', KeyL},
	{'m', KeyM}, {'n', KeyN}, {'o', KeyO}, {'p', KeyP}, {'q', KeyQ}, {'r', KeyR},
	{'s', KeyS}, {'t', KeyT}, {'u', KeyU}, {'v', KeyV}, {'w', KeyW}, {'x', KeyX},
	{'y', KeyY}, {'z', KeyZ},
	{'0', KeyDigit0}, {'1', KeyDigit1}, {'2', KeyDigit2}, {'3', KeyDigit3},
	{'4', KeyDigit4}, {'5', KeyDigit5}, {'6', KeyDigit6}, {'7', KeyDigit7},
	{'8', KeyDigit8}, {'9', KeyDigit9},
	{';', KeySemicolon}, {' ', KeySpace}, {'\'', KeyQuote}, {',', KeyComma},
	{'`', KeyBackquote}, {'.', KeyPeriod}, {'/', KeySlash}, {'-', KeyMinus},
	{'=', KeyEqual}, {'[', KeyBracketLeft}, {']', KeyBracketRight}, {'\\', KeyBackslash},
	{'\t', KeyTab},

	{'0', KeyNumpad0}, {'1', KeyNumpad1}, {'2', KeyNumpad2}, {'3', KeyNumpad3},
	{'4', KeyNumpad4}, {'5', KeyNumpad5}, {'6', KeyNumpad6}, {'7', KeyNumpad7},
	{'8', KeyNumpad8}, {'9', KeyNumpad9},
	{'.', KeyNumpadDecimal}, {'/', KeyNumpadDivide}, {'*', KeyNumpadMultiply},
	{'-', KeyNumpadSubtract}, {'+', KeyNumpadAdd}, {'=', KeyNumpadEqual},
}
