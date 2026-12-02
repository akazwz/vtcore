// Ported from Ghostty src/input/key_mods.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package input

// Mods is a set of modifiers, with the same bits as the source.
type Mods uint16

// Modifiers. The side bits say which key of a pressed modifier is down; they
// mean nothing without the modifier. Not all systems tell the side.
const (
	Shift Mods = 1 << iota
	Ctrl
	Alt
	Super
	CapsLock
	NumLock
	ShiftRight
	CtrlRight
	AltRight
	SuperRight
)

// bindingMask are shift, ctrl, alt and super, without locks and sides.
const bindingMask = Shift | Ctrl | Alt | Super

// SideMask has all the side bits.
const SideMask = ShiftRight | CtrlRight | AltRight | SuperRight

// Has reports whether all of o are set.
func (m Mods) Has(o Mods) bool { return m&o == o }

// Empty reports whether no modifier is set.
func (m Mods) Empty() bool { return m == 0 }

// Binding are only shift, ctrl, alt and super: no locks, no sides.
func (m Mods) Binding() Mods { return m & bindingMask }

// Unset removes o from m.
func (m Mods) Unset(o Mods) Mods { return m &^ o }

// WithoutLocks removes caps lock and num lock.
func (m Mods) WithoutLocks() Mods { return m &^ (CapsLock | NumLock) }

// Translation are the mods to translate a key to text with: on macOS, alt
// is removed if option is alt on its side, so that the system does not
// compose a character with it. They are never what is encoded.
func (m Mods) Translation(optionAsAlt OptionAsAlt, macOS bool) Mods {
	if macOS && optionAsAlt.isAlt(m) {
		return m &^ Alt
	}
	return m
}

// CtrlOrSuper reports whether super is set on macOS, or ctrl elsewhere.
func (m Mods) CtrlOrSuper(macOS bool) bool {
	if macOS {
		return m&Super != 0
	}
	return m&Ctrl != 0
}

// OptionAsAlt is which option keys of a Mac are alt rather than keys that
// compose characters (macos-option-as-alt of Ghostty).
type OptionAsAlt uint8

// Option keys. The zero value is none, the default of the source.
const (
	OptionAsAltNone OptionAsAlt = iota
	OptionAsAltBoth
	OptionAsAltLeft
	OptionAsAltRight
)

// isAlt reports whether the alt of m is treated as alt: the option key that
// is down is set to be alt. The side is read even if alt is not down, as in
// the source.
func (o OptionAsAlt) isAlt(m Mods) bool {
	switch o {
	case OptionAsAltBoth:
		return true
	case OptionAsAltLeft:
		return m&AltRight == 0
	case OptionAsAltRight:
		return m&AltRight != 0
	}
	return false
}
