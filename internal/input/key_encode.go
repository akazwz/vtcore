// Ported from Ghostty src/input/key_encode.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package input

import (
	"strconv"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/akazwz/vtcore/internal/kitty"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/terminal"
)

// KeyOptions are the state of the terminal and of the keyboard that change
// how keys are encoded.
type KeyOptions struct {
	CursorKeyApplication    bool // DEC mode 1
	KeypadKeyApplication    bool // DEC mode 66
	BackarrowKeyMode        bool // DECBKM, mode 67: backspace sends 0x08, not 0x7F
	IgnoreKeypadWithNumlock bool // mode 1035
	AltEscPrefix            bool // mode 1036
	// ModifyOtherKeys2 is xterm's modifyOtherKeys mode 2, see
	// https://invisible-island.net/xterm/modified-keys.html
	ModifyOtherKeys2 bool
	// KittyFlags are the flags of the Kitty keyboard protocol. Kitty
	// encoding is used if any is set.
	KittyFlags kitty.Flags

	// MacOS is set if the keyboard is a Mac's, on macOS or iOS: then
	// option composes characters unless OptionAsAlt says it is alt, and
	// command never types text. The source decides it when it is built.
	MacOS bool
	// OptionAsAlt is which option keys are alt, if MacOS is set.
	OptionAsAlt OptionAsAlt

	// Win32Input makes a record of win32-input-mode of every event. The Kitty
	// protocol takes precedence, as in Windows Terminal: ConPTY keeps the mode
	// 9001 set for the life of the console, and a program could never use that
	// protocol otherwise.
	Win32Input bool
}

// KeyOptionsFrom are the options of the state of t. MacOS, OptionAsAlt and
// Win32Input are not part of it, the caller sets them. The mode 9001 does not
// decide Win32Input: consoles of Windows always set it, and so do some programs
// that can not read the records.
func KeyOptionsFrom(t *terminal.Terminal) KeyOptions {
	return KeyOptions{
		AltEscPrefix:            t.Modes.Get(mode.AltEscPrefix),
		CursorKeyApplication:    t.Modes.Get(mode.CursorKeys),
		KeypadKeyApplication:    t.Modes.Get(mode.KeypadKeys),
		BackarrowKeyMode:        t.Modes.Get(mode.BackarrowKey),
		IgnoreKeypadWithNumlock: t.Modes.Get(mode.IgnoreKeypadWithNumlock),
		ModifyOtherKeys2:        t.Flags.ModifyOtherKeys2,
		KittyFlags:              t.Screen().KittyKeyboard.Current(),
	}
}

// AppendKey appends what the key event sends to the program: in the Kitty
// format if the program asked for it, as a record of Windows if the options say
// so, in the legacy formats otherwise. Many events send nothing.
func AppendKey(b []byte, e KeyEvent, o KeyOptions) []byte {
	switch {
	case o.KittyFlags != 0:
		return appendKitty(b, e, o)
	case o.Win32Input:
		return appendWin32(b, e, o)
	}
	return appendLegacy(b, e, o)
}

// appendWin32 encodes for win32-input-mode: every press, repeat and release is a
// record, CSI Vk ; Sc ; Uc ; Kd ; Cs ; Rc _. The console host does not make
// releases on its own.
func appendWin32(b []byte, e KeyEvent, o KeyOptions) []byte {
	// The input method has the keys while it composes.
	if e.Composing {
		return b
	}

	// Composed text is sent as it is, and so is that of a key without a
	// virtual key code.
	if e.Action != Release && e.UTF8 != "" && !isKeyText(e) {
		return append(b, e.UTF8...)
	}
	r, ok := newWin32Record(e, o)
	if !ok {
		if e.Action != Release {
			b = append(b, e.UTF8...)
		}
		return b
	}

	// A character that needs two UTF-16 code units is two records for a press,
	// as Windows does it, and none for a release.
	switch {
	case r.char <= 0xFFFF:
		return r.append(b, uint16(r.char))
	case r.down:
		hi, lo := utf16.EncodeRune(rune(r.char))
		return r.append(r.append(b, uint16(hi)), uint16(lo))
	}
	return r.append(b, 0)
}

func (r win32Record) append(b []byte, unit uint16) []byte {
	down := uint16(0)
	if r.down {
		down = 1
	}
	b = append(b, "\x1b["...)
	for _, v := range [5]uint16{uint16(r.vk), uint16(r.sc), unit, down, uint16(r.state)} {
		b = strconv.AppendUint(b, uint64(v), 10)
		b = append(b, ';')
	}
	return append(b, "1_"...)
}

// appendKitty encodes in the Kitty keyboard protocol.
func appendKitty(b []byte, e KeyEvent, o KeyOptions) []byte {
	flags := o.KittyFlags
	if flags == 0 {
		return appendLegacy(b, e, o)
	}

	// Only presses, unless events are reported.
	if e.Action == Release {
		if flags&kitty.ReportEvents == 0 {
			return b
		}
		// Enter, backspace and tab have no releases unless all is reported.
		if flags&kitty.ReportAll == 0 {
			switch e.Key {
			case KeyEnter, KeyBackspace, KeyTab:
				return b
			}
		}
	}

	allMods := e.Mods
	bindingMods := e.EffectiveMods().Binding()

	// The entry of the key: a functional key, or else the unshifted
	// codepoint.
	var entry kittyKey
	found := false
	for _, k := range kittyKeys {
		if k.key == e.Key {
			entry, found = k, true
			break
		}
	}
	if !found && e.UnshiftedCodepoint > 0 {
		entry = kittyKey{key: e.Key, code: e.UnshiftedCodepoint, final: 'u'}
		found = true
	}

	// Preprocessing.
	switch {
	case e.Composing:
		// While composing, only plain modifiers are sent.
		if !found || !entry.modifier {
			return b
		}
	default:
		// Confirming in an IME still sends enter: with text, enter sends the
		// text. See appendLegacy.
		if len(e.UTF8) > 0 && (e.Key == KeyEnter || e.Key == KeyBackspace) && !isControlUTF8(e.UTF8) {
			if e.Key == KeyBackspace {
				return b
			}
			return append(b, e.UTF8...)
		}

		// Unless all is reported, enter, tab and backspace send what they
		// send in legacy mode, so that one can still type `reset` after a
		// program crashed with the mode set. Plain text is sent as it is.
		if flags&kitty.ReportAll == 0 {
			if bindingMods.Empty() {
				switch e.Key {
				case KeyEnter:
					return append(b, '\r')
				case KeyTab:
					return append(b, '\t')
				case KeyBackspace:
					return append(b, 0x7f)
				}
			}

			// Only printable text. Invalid UTF-8 is a mistake of the caller:
			// it is encoded as if there were no text.
			if len(e.UTF8) > 0 && bindingMods.Empty() && e.Action != Release &&
				utf8.ValidString(e.UTF8) && !hasControl(e.UTF8) {
				return append(b, e.UTF8...)
			}
		}
	}

	if !found {
		// Without an entry, text is sent as it is, as composed text, so
		// that programs still get it. Releases never send text.
		if e.Action == Release {
			return b
		}
		return append(b, e.UTF8...)
	}

	// A modifier alone is only sent if all is reported.
	if entry.modifier && flags&kitty.ReportAll == 0 {
		return b
	}

	seq := kittySequence{key: entry.code, final: entry.final, mods: kittyModsFrom(allMods)}

	if flags&kitty.ReportEvents != 0 {
		switch e.Action {
		case Press:
			seq.event = kittyPress
		case Release:
			seq.event = kittyRelease
		case Repeat:
			seq.event = kittyRepeat
		}
	}

	if flags&kitty.ReportAlternates != 0 && !isControl(seq.key) && utf8.ValidString(e.UTF8) {
		base, hasBase := e.Key.Codepoint()
		if cp1, n := utf8.DecodeRuneInString(e.UTF8); n > 0 {
			// The shifted key.
			if uint32(cp1) != seq.key && seq.mods&kittyShift != 0 {
				seq.alt[0], seq.hasAlt[0] = uint32(cp1), true
			}
			// The key of the base layout, if it differs from the key and the
			// text is that single codepoint.
			hasCP2 := n < len(e.UTF8)
			if hasBase && base != seq.key && uint32(cp1) != base && !hasCP2 {
				seq.alt[1], seq.hasAlt[1] = base, true
			}
		} else if hasBase && base != seq.key {
			// Without text there is no shifted key, but there is a base one.
			seq.alt[1], seq.hasAlt[1] = base, true
		}
	}

	if flags&kitty.ReportAssociated != 0 && seq.event != kittyRelease {
		// Alt prevents text if it is a real alt, not the option key of a Mac.
		altPreventsText := !o.MacOS || o.OptionAsAlt.isAlt(allMods)
		if !seq.mods.preventsText(altPreventsText) {
			seq.text = e.UTF8
		}
	}

	return seq.append(b)
}

// appendLegacy encodes the "legacy" way: traditional terminals, xterm's
// modifyOtherKeys and Paul Evans's fixterms. They are all extensions that do
// not change what exists, so they combine.
func appendLegacy(b []byte, e KeyEvent, o KeyOptions) []byte {
	allMods := e.Mods
	bindingMods := e.EffectiveMods().Binding()

	// Only presses and repeats, and nothing in the middle of a dead key.
	if e.Action != Press && e.Action != Repeat || e.Composing {
		return b
	}

	if seq, ok := pcStyleFunctionKey(e.Key, allMods, o); ok {
		// With text, escape, enter and backspace send no function key: they
		// mean something to dead keys (escape clears in Japanese and
		// commits in Korean, backspace deletes a preedit character).
		// Control characters as text are what macOS sends; they are ignored.
		textual := len(e.UTF8) > 0 && !isControlUTF8(e.UTF8) &&
			(e.Key == KeyBackspace || e.Key == KeyEnter || e.Key == KeyEscape)
		switch {
		case !textual:
			return append(b, seq...)
		case e.Key == KeyBackspace:
			// The IME changed the text.
			return b
		}
		// Enter and escape send the committed text, below.
	}

	// In modifyOtherKeys mode 2, a character with a modifier is sent as
	// CSI 27. It comes before ctrl+<char> as C0, because the mode encodes
	// those too.
	if o.ModifyOtherKeys2 && utf8.ValidString(e.UTF8) {
		if cp, n := utf8.DecodeRuneInString(e.UTF8); n > 0 && n == len(e.UTF8) {
			// Shift, ctrl, super, and alt unless it is option.
			mods := e.Mods.Binding()
			if o.MacOS && !o.OptionAsAlt.isAlt(e.Mods) {
				mods &^= Alt
			}
			// xterm's ModifyOtherKeys: IsControlInput, or anything besides
			// shift, or shift with space. The rest of xterm's logic is not
			// copied by the source.
			if cp >= 0x40 && cp <= 0x7f || mods&^Shift != 0 || cp == ' ' {
				for i, m := range modifyOtherKeysMods {
					if mods == m {
						b = append(b, "\x1b[27;"...)
						b = strconv.AppendInt(b, int64(i+2), 10)
						b = append(b, ';')
						b = strconv.AppendInt(b, int64(cp), 10)
						return append(b, '~')
					}
				}
			}
		}
	}

	// ctrl+<char> as a C0 byte, from all mods so that only ctrl matches.
	if c, ok := ctrlSeq(e.Key, e.UTF8, e.UnshiftedCodepoint, allMods); ok {
		// With alt, prefixed with ESC.
		if bindingMods&Alt != 0 {
			b = append(b, 0x1b)
		}
		return append(b, c)
	}

	// Without text, only the alt prefix of the unshifted codepoint remains.
	if len(e.UTF8) == 0 {
		b, _ = appendLegacyAltPrefix(b, e, bindingMods, allMods, o)
		return b
	}

	// With ctrl, a codepoint is sent as fixterms' CSI u.
	if e.Mods&Ctrl != 0 && utf8.ValidString(e.UTF8) {
		if cp, n := utf8.DecodeRuneInString(e.UTF8); n > 0 && n == len(e.UTF8) {
			// All mods, not the effective ones: fixterms sends shifted
			// characters in upper case, Kitty sends all mods.
			mods := allMods & (Shift | Alt | Ctrl)
			ch := uint32(cp)
			// A to Z with shift are lowered, as Kitty does and unlike
			// fixterms, so that programs see shifted letters. The unshifted
			// codepoint is trusted to be right.
			if ch >= 'A' && ch <= 'Z' && mods&Shift != 0 {
				ch += 'a' - 'A'
			}
			// Shift counts only if it did not produce the character.
			if e.UnshiftedCodepoint != ch {
				mods &^= Shift
			}
			b = append(b, "\x1b["...)
			b = strconv.AppendUint(b, uint64(ch), 10)
			b = append(b, ';')
			b = strconv.AppendInt(b, int64(csiUMods(mods)), 10)
			return append(b, 'u')
		}
	}

	// Alt with the ESC prefix mode.
	if r, ok := appendLegacyAltPrefix(b, e, bindingMods, allMods, o); ok {
		return r
	}

	// On a Mac, command+key types no text, as in TextEdit, Terminal.app and
	// iTerm2. Elsewhere it does: GNOME Console types "b" for super+b.
	if o.MacOS && allMods&Super != 0 {
		return b
	}

	return append(b, e.UTF8...)
}

// appendLegacyAltPrefix sends ESC and the text if alt is down and the alt
// prefix mode is set.
func appendLegacyAltPrefix(b []byte, e KeyEvent, bindingMods, mods Mods, o KeyOptions) ([]byte, bool) {
	if bindingMods&Alt == 0 || !o.AltEscPrefix {
		return b, false
	}
	// On a Mac, option is alt only as configured; otherwise the system's
	// translation stands.
	if o.MacOS && !o.OptionAsAlt.isAlt(mods) {
		return b, false
	}

	// A single byte is exactly the text to prefix, shifted punctuation too.
	text := e.UTF8
	if len(text) == 1 {
		return append(append(b, 0x1b), text...), true
	}

	// On a Mac, option may have translated the text to something else; the
	// unshifted codepoint of the key is what alt means.
	if o.MacOS && e.UnshiftedCodepoint > 0 {
		return appendAltCodepoint(b, e.UnshiftedCodepoint)
	}
	// Otherwise the whole text, not its first byte.
	if len(text) > 0 {
		return append(append(b, 0x1b), text...), true
	}
	// The text may be missing while the unshifted codepoint is there.
	if e.UnshiftedCodepoint > 0 {
		return appendAltCodepoint(b, e.UnshiftedCodepoint)
	}
	return b, false
}

// appendAltCodepoint sends ESC and the codepoint; nothing if it can not
// be encoded in UTF-8, as the source.
func appendAltCodepoint(b []byte, cp uint32) ([]byte, bool) {
	if !validScalar(cp) {
		return b, false
	}
	return utf8.AppendRune(append(b, 0x1b), rune(cp)), true
}

// validScalar reports whether the source's utf8Encode encodes cp: not a
// surrogate and not above U+10FFFF.
func validScalar(cp uint32) bool {
	return cp <= utf8.MaxRune && (cp < 0xd800 || cp > 0xdfff)
}

// pcStyleFunctionKey is the sequence of xterm's "PC-style function keys",
// roughly: a fixed table of keys and modifiers.
func pcStyleFunctionKey(k Key, mods Mods, o KeyOptions) (string, bool) {
	if k < 0 || k >= keyCount {
		return "", false
	}
	// Locks and sides do not matter.
	m := mods.Binding()

	// Keypad application mode: xterm in VT220 mode is in it with num lock
	// alone, but newer modes ignore num lock with mode 1035 (on by default):
	// the keypad is then always numeric. Without 1035, the requested mode
	// holds; num lock shows in the key (1 with num lock is numpad end).
	keypadApplication := !o.IgnoreKeypadWithNumlock && o.KeypadKeyApplication

	for _, e := range functionKeys[k] {
		if !modeMatches(e.cursor, o.CursorKeyApplication) ||
			!modeMatches(e.keypad, keypadApplication) {
			continue
		}
		switch e.modifyOtherKeys {
		case modifyKeysSet:
			if o.ModifyOtherKeys2 {
				continue
			}
		case modifyKeysSetOther:
			if !o.ModifyOtherKeys2 {
				continue
			}
		}
		if e.mods == 0 {
			if m != 0 && e.noMods {
				continue
			}
		} else if e.mods != m {
			continue
		}
		if o.BackarrowKeyMode && e.decbkm != "" {
			return e.decbkm, true
		}
		return e.sequence, true
	}
	return "", false
}

func modeMatches(req modeReq, application bool) bool {
	switch req {
	case modeNormal:
		return !application
	case modeApplication:
		return application
	}
	return true
}

// ctrlSeq is the C0 byte of a ctrl+<char> event, such as 0x03 for ctrl+c,
// if it is sent as one.
func ctrlSeq(logical Key, text string, unshifted uint32, mods Mods) (byte, bool) {
	if mods&Ctrl == 0 {
		return 0, false
	}

	// Only binding mods, and without alt: alt does not change whether this
	// is a ctrl sequence, its ESC prefix is handled by the caller.
	unset := mods.Binding() &^ Alt

	var ch byte
	switch cp, ok := logical.Codepoint(); {
	case len(text) == 1:
		// One byte of text is the character.
		ch = text[0]
	case ok && cp <= 0xff:
		// A key that maps to a byte: Russian and Mongolian layouts have a c
		// key that types U+0441, and every terminal sends ctrl+c for it.
		// Only with ctrl alone, since the layout would be needed to apply
		// shift, and shift is sent as CSI u.
		if unset != Ctrl {
			return 0, false
		}
		ch = byte(cp)
	default:
		return 0, false
	}

	// Shift is removed outside of A to Z, so that ctrl+shift+- works (emacs
	// uses it); '@' is the awkward case of fixterms.
	if unset&Shift != 0 && (ch < 'A' || ch > 'Z') && ch != '@' {
		unset &^= Shift
	}

	// Upper case is lowered with the unshifted codepoint: that is caps lock.
	// Shift was handled above. With caps lock, ctrl+M is 0x0D; ctrl+shift+m
	// is not a ctrl sequence but CSI u, so that programs can tell them
	// apart. Only Kitty does this, unlike fixterms and most terminals.
	if ch >= 'A' && ch <= 'Z' && unshifted > 0 && unshifted <= 0xff {
		ch = byte(unshifted)
	}

	if unset != Ctrl {
		return 0, false
	}

	// As Kitty does. 'i', 'm' and '[' are CSI u, as fixterms says:
	// https://www.leonerd.org.uk/hacks/fixterms/
	switch {
	case ch >= 'a' && ch <= 'z' && ch != 'i' && ch != 'm':
		return ch - 'a' + 1, true
	}
	switch ch {
	case ' ', '2', '@':
		return 0, true
	case '/', '7', '_':
		return 31, true
	case '0', '1', '9':
		return ch, true
	case '3':
		return 27, true
	case '4', '\\':
		return 28, true
	case '5', ']':
		return 29, true
	case '6', '^', '~':
		return 30, true
	case '8', '?':
		return 127, true
	}
	return 0, false
}

// isControl reports whether cp is an ASCII control character, as in libc.
func isControl(cp uint32) bool { return cp < 0x20 || cp == 0x7f }

// isControlUTF8 reports whether s is one control character.
func isControlUTF8(s string) bool { return len(s) == 1 && isControl(uint32(s[0])) }

// hasControl reports whether valid UTF-8 has an ASCII control character.
func hasControl(s string) bool {
	for _, r := range s {
		if isControl(uint32(r)) {
			return true
		}
	}
	return false
}

// csiUMods is the modifier parameter of fixterms' CSI u: the bits of shift,
// alt and ctrl, plus 1.
func csiUMods(m Mods) int {
	v := 1
	if m&Shift != 0 {
		v += 1
	}
	if m&Alt != 0 {
		v += 2
	}
	if m&Ctrl != 0 {
		v += 4
	}
	return v
}

// kittyMods are the modifier bits of the Kitty protocol.
type kittyMods uint8

const (
	kittyShift kittyMods = 1 << iota
	kittyAlt
	kittyCtrl
	kittySuper
	kittyHyper
	kittyMeta
	kittyCapsLock
	kittyNumLock
)

func kittyModsFrom(m Mods) kittyMods {
	var k kittyMods
	for _, p := range [...]struct {
		m Mods
		k kittyMods
	}{
		{Shift, kittyShift}, {Alt, kittyAlt}, {Ctrl, kittyCtrl}, {Super, kittySuper},
		{CapsLock, kittyCapsLock}, {NumLock, kittyNumLock},
	} {
		if m&p.m != 0 {
			k |= p.k
		}
	}
	return k
}

// preventsText reports whether the modifiers mean there is no printable
// text. Alt does only if altPreventsText: always outside of macOS, and on
// macOS if option is alt.
func (k kittyMods) preventsText(altPreventsText bool) bool {
	return k&kittyAlt != 0 && altPreventsText || k&(kittyCtrl|kittySuper|kittyHyper|kittyMeta) != 0
}

// seq is the parameter of the sequence: the bits plus 1.
func (k kittyMods) seq() int { return int(k) + 1 }

// kittyEvent is the event type of a Kitty sequence. Kitty leaves out ":1"
// for presses; others do not, nor does the source.
type kittyEvent uint8

const (
	kittyNone kittyEvent = iota
	kittyPress
	kittyRepeat
	kittyRelease
)

// kittySequence is a key in the Kitty protocol:
//
//	CSI unicode-key-code:alternate-key-codes ; modifiers:event-type ; text-as-codepoints u
type kittySequence struct {
	key    uint32
	final  byte
	mods   kittyMods
	event  kittyEvent
	alt    [2]uint32 // shifted and base layout key
	hasAlt [2]bool
	text   string
}

func (s kittySequence) append(b []byte) []byte {
	if s.final == 'u' || s.final == '~' {
		return s.appendFull(b)
	}
	return s.appendSpecial(b)
}

func (s kittySequence) appendFull(b []byte) []byte {
	b = append(b, "\x1b["...)
	b = strconv.AppendUint(b, uint64(s.key), 10)
	if s.hasAlt[0] {
		b = append(b, ':')
		b = strconv.AppendUint(b, uint64(s.alt[0]), 10)
	}
	if s.hasAlt[1] {
		if !s.hasAlt[0] {
			b = append(b, ':')
		}
		b = append(b, ':')
		b = strconv.AppendUint(b, uint64(s.alt[1]), 10)
	}

	mods := s.mods.seq()
	emitted := false
	if s.event != kittyNone && s.event != kittyPress {
		b = append(b, ';')
		b = strconv.AppendInt(b, int64(mods), 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(s.event), 10)
		emitted = true
	} else if mods > 1 {
		b = append(b, ';')
		b = strconv.AppendInt(b, int64(mods), 10)
		emitted = true
	}

	// Invalid UTF-8 is no text. Control characters are skipped.
	if len(s.text) > 0 && utf8.ValidString(s.text) {
		count := 0
		for _, r := range s.text {
			if isControl(uint32(r)) {
				continue
			}
			if count == 0 {
				if !emitted {
					b = append(b, ';')
				}
				b = append(b, ';')
			} else {
				b = append(b, ':')
			}
			b = strconv.AppendInt(b, int64(r), 10)
			count++
		}
	}

	return append(b, s.final)
}

func (s kittySequence) appendSpecial(b []byte) []byte {
	mods := s.mods.seq()
	switch {
	case s.event != kittyNone:
		b = append(b, "\x1b[1;"...)
		b = strconv.AppendInt(b, int64(mods), 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(s.event), 10)
	case mods > 1:
		b = append(b, "\x1b[1;"...)
		b = strconv.AppendInt(b, int64(mods), 10)
	default:
		b = append(b, "\x1b["...)
	}
	return append(b, s.final)
}
