// Ported from Ghostty src/terminal/stream.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package stream

import "github.com/akazwz/vtcore/internal/parser"

// Boundary is where [Stream.NextSliceUntil] can stop. It stops after the byte
// that reaches it.
type Boundary uint8

const (
	// Ground is outside of escape sequences and characters, where it is safe to
	// insert sequences.
	Ground Boundary = iota

	// APCStart is the byte that starts an APC: _ after ESC, or 0x9F. The
	// parser handles SOS and PM the same, so they are included.
	APCStart
	// APCEnd is the byte that ends it.
	APCEnd

	// DCSStart is the byte that starts a DCS: P after ESC, or 0x90. It is
	// before the parameters. A 0x90 in them starts the parameters again, but
	// does not leave the string.
	DCSStart
	// DCSEnd is the byte that ends it. If it is in the parameters, the handler
	// never knew about the DCS.
	DCSEnd

	// OSCStart is the byte that starts an OSC: ] after ESC, or 0x9D.
	OSCStart
	// OSCEnd is the byte that ends it, also if the number is not known.
	OSCEnd
)

// Set returns a set of only this boundary.
func (b Boundary) Set() Boundaries { return 1 << b }

// Boundaries is a set of boundaries.
type Boundaries uint8

// BoundariesOf returns a set.
func BoundariesOf(bs ...Boundary) (s Boundaries) {
	for _, b := range bs {
		s |= b.Set()
	}
	return s
}

// Has reports whether a boundary is in the set.
func (s Boundaries) Has(b Boundary) bool { return s&b.Set() != 0 }

// StringKind is a kind of control strings.
type StringKind uint8

// Kinds. APC includes SOS and PM.
const (
	APC StringKind = iota
	DCS
	OSC
	noString
)

// EndReason is how a string ended.
type EndReason uint8

const (
	// EndESC is the ESC of the string terminator. The byte after it is not
	// consumed.
	EndESC EndReason = iota
	// EndST is the string terminator 0x9C.
	EndST
	// EndCanceled is CAN or SUB.
	EndCanceled
	// EndAborted is another control character. It can start another string.
	// In an OSC, and after the parameters of a DCS, such bytes are contents.
	EndAborted
	// EndBEL is BEL, in an OSC.
	EndBEL
)

// Stop is where a stream stopped.
type Stop struct {
	// Consumed is the number of bytes with the one that reached the boundary.
	Consumed int

	// Reached are the boundaries that were asked for and reached. A byte can
	// end a string and reach the ground state, or end a string and start one
	// of another kind.
	Reached Boundaries

	// Start is for a reached start.
	Start StringStart
	// End is for a reached end.
	End StringEnd
}

// StringStart is the start of a string.
type StringStart struct {
	Kind StringKind
	// C1 is true for a single byte, and false for ESC and a byte. At ground it
	// would be UTF-8, so it is only possible in another sequence.
	C1 bool
	// Byte is the byte, which tells SOS and PM from APC.
	Byte byte
}

// StringEnd is the end of a string.
type StringEnd struct {
	Kind   StringKind
	Reason EndReason
	Byte   byte
}

// until is the state of NextSliceUntil. Its methods do nothing for nil.
type until struct {
	boundaries Boundaries
	stopped    bool
	stop       Stop
}

func stringKind(s parser.State) StringKind {
	switch s {
	case parser.StateSosPmApcString:
		return APC
	case parser.StateDcsEntry, parser.StateDcsParam, parser.StateDcsIntermediate,
		parser.StateDcsPassthrough, parser.StateDcsIgnore:
		return DCS
	case parser.StateOscString:
		return OSC
	}
	return noString
}

func (u *until) transition(from, to parser.State, c byte) {
	if u == nil || from == to {
		return
	}
	old, kind := stringKind(from), stringKind(to)
	if old == kind {
		return
	}
	if old != noString {
		u.stringEnd(old, c)
	}
	if kind == noString {
		return
	}
	b := [...]Boundary{APCStart, DCSStart, OSCStart}[kind]
	if u.boundaries.Has(b) {
		u.stopped = true
		u.stop.Reached |= b.Set()
		u.stop.Start = StringStart{kind, c >= 0x80, c}
	}
}

func (u *until) stringEnd(kind StringKind, c byte) {
	if u == nil {
		return
	}
	b := [...]Boundary{APCEnd, DCSEnd, OSCEnd}[kind]
	if !u.boundaries.Has(b) {
		return
	}
	r := EndAborted
	switch c {
	case 0x07:
		r = EndBEL
	case 0x18, 0x1A:
		r = EndCanceled
	case 0x1B:
		r = EndESC
	case 0x9C:
		r = EndST
	}
	u.stopped = true
	u.stop.Reached |= b.Set()
	u.stop.End = StringEnd{kind, r, c}
}
