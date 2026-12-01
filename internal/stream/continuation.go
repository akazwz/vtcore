// Ported from Ghostty src/terminal/stream_continuation.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package stream

import (
	"bytes"
	"errors"

	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/parser"
)

// Errors of [Stream.AppendContinuation].
var (
	ErrContinuationDisabled    = errors.New("stream: continuation disabled")
	ErrContinuationUnavailable = errors.New("stream: continuation unavailable")
)

// Errors of [ValidateContinuation].
var (
	// ErrNoPendingState means that nothing is unfinished after the input.
	ErrNoPendingState = errors.New("stream: no pending state")
	// ErrNonCanonicalContinuation means that the input has bytes that are not
	// needed, or an introducer that is not written with ESC.
	ErrNonCanonicalContinuation = errors.New("stream: continuation is not canonical")
	// ErrReplayWouldCommit means that the input has an effect.
	ErrReplayWouldCommit = errors.New("stream: continuation has an effect")
)

// ValidateContinuation checks that the input is a continuation, exactly as
// [Tracker.Append] writes it. An empty one is valid.
//
//	ESC [ 3 1          valid, an unfinished CSI
//	ESC [ 3 1 m        ErrNoPendingState, the CSI is complete
//	A ESC [ 3 1        ErrNonCanonicalContinuation, A is extra
//	ESC _ G 0x9B 1     ErrNonCanonicalContinuation, use ESC [ 1
//	ESC [ 3 BEL 1      ErrReplayWouldCommit, BEL rings on replay
func ValidateContinuation(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	sc := newScanner()
	committed, restart := false, false
	for _, c := range b {
		committed = sc.next(c) != uncommitted || committed
		restart = restart || sc.restart != 0
	}
	if sc.ground() {
		return ErrNoPendingState
	}
	// An introducer of C1 can not be first, because at ground it is UTF-8.
	start := replayStart(sc.pending(), b)
	if restart || start != 0 {
		return ErrNonCanonicalContinuation
	}
	if committed {
		return ErrReplayWouldCommit
	}
	return nil
}

// Pending is what is unfinished.
type Pending uint8

// Unfinished states.
const (
	PendingVT   Pending = iota // an escape sequence
	PendingUTF8                // a character
)

// Tracker keeps the input that brings a new stream to the same unfinished
// state. Its bytes start at the last ESC or first byte of a character, which is
// found quickly. The rest of the work is done in [Tracker.Append].
//
// If there are too many bytes, it is broken until the stream reaches the ground
// state or the input has a new start.
type Tracker struct {
	bytes  []byte
	max    int
	broken bool
}

// NewTracker returns a tracker with a limit in bytes.
func NewTracker(limit int) *Tracker {
	return &Tracker{bytes: make([]byte, 0, min(limit, 4096)), max: limit}
}

// Broken reports whether the tracker is broken.
func (t *Tracker) Broken() bool { return t.broken }

// Reset is called when the stream reaches the ground state.
func (t *Tracker) Reset() {
	t.broken = false
	t.bytes = t.bytes[:0]
}

// Feed is called with input after which something is unfinished.
func (t *Tracker) Feed(p Pending, in []byte) {
	if i := replayStart(p, in); i >= 0 {
		// Nothing before it is needed.
		t.Reset()
		in = in[i:]
	}
	if t.broken {
		return
	}
	if len(in) > t.max-len(t.bytes) {
		t.broken = true
		t.bytes = t.bytes[:0]
		return
	}
	t.bytes = append(t.bytes, in...)
}

// Append appends the continuation. The tracker must not be broken.
//
// Bytes that had an effect and did not change the state are left out. If a C1
// introducer started another sequence, it is the start, and is written with ESC
// because at ground it would be UTF-8.
func (t *Tracker) Append(b []byte) []byte {
	start, final := -1, byte(0)
	sc := newScanner()
	for i, c := range t.bytes {
		sc.next(c)
		if sc.restart != 0 {
			start, final = i, sc.restart
		}
	}

	sc = newScanner()
	rest := t.bytes
	if start >= 0 {
		for _, c := range []byte{0x1B, final} {
			if sc.next(c) != uncommitted {
				panic("stream: assertion failed")
			}
			b = append(b, c)
		}
		rest = rest[start+1:]
	}
	for _, c := range rest {
		if sc.next(c) != omittable {
			b = append(b, c)
		}
	}
	return b
}

// replayStart returns the index where the unfinished state starts, or -1 if
// that is before the input.
func replayStart(p Pending, in []byte) int {
	// ESC starts again in any state.
	if p == PendingVT {
		return bytes.LastIndexByte(in, 0x1B)
	}
	// An incomplete character has up to 3 bytes.
	for i := len(in) - 1; i >= max(len(in)-3, 0); i-- {
		if in[i] >= 0xC0 {
			return i
		}
	}
	return -1
}

// effect is the effect of a byte.
type effect uint8

const (
	// uncommitted is no effect. The byte can be needed for the state.
	uncommitted effect = iota
	// committed is an effect and a change of the state.
	committed
	// omittable is an effect without a change of the state.
	omittable
)

// scanner classifies bytes. It does what a stream does.
type scanner struct {
	parser *parser.Parser
	utf8   parser.UTF8Decoder

	// restart is the byte after ESC if the last byte was a C1 introducer that
	// started a sequence.
	restart byte
}

func newScanner() *scanner {
	p := parser.New()
	// The contents do not matter.
	p.OSCParser().MaxAllocatingBytes = osc.MaxBuf
	return &scanner{parser: p}
}

func (s *scanner) ground() bool {
	return s.parser.State() == parser.StateGround && !s.utf8.Pending()
}

func (s *scanner) pending() Pending {
	if s.parser.State() != parser.StateGround {
		return PendingVT
	}
	return PendingUTF8
}

func (s *scanner) next(c byte) effect {
	st, u := s.parser.State(), s.utf8
	s.restart = 0
	done := false
	if st == parser.StateGround {
		done = s.nextUTF8(c)
	} else {
		done = s.nextVT(c)
	}
	switch {
	case !done:
		return uncommitted
	case st == s.parser.State() && u.SameState(s.utf8) && !s.ground():
		return omittable
	}
	return committed
}

func (s *scanner) nextUTF8(c byte) (done bool) {
	cp, ok, consumed := s.utf8.Next(c)
	if ok {
		done = s.codepoint(cp)
	}
	if !consumed {
		if cp, ok, _ := s.utf8.Next(c); ok {
			done = s.codepoint(cp) || done
		}
	}
	return done
}

func (s *scanner) codepoint(cp rune) (done bool) {
	if cp == 0x1B {
		s.parser.StartEscape()
		return false
	}
	return true
}

func (s *scanner) nextVT(c byte) (done bool) {
	old := s.parser.State()
	actions := s.parser.Next(c)

	// An introducer that does not change the state is contents, or ignored.
	var final byte
	var state parser.State
	switch c {
	case 0x90:
		final, state = 'P', parser.StateDcsEntry
	case 0x98:
		final, state = 'X', parser.StateSosPmApcString
	case 0x9B:
		final, state = '[', parser.StateCsiEntry
	case 0x9D:
		final, state = ']', parser.StateOscString
	case 0x9E:
		final, state = '^', parser.StateSosPmApcString
	case 0x9F:
		final, state = '_', parser.StateSosPmApcString
	}
	if final != 0 && s.parser.State() == state && old != state {
		s.restart = final
	}

	for _, a := range actions {
		switch a {
		case parser.ActionNone,
			// The end of these is an effect.
			parser.ActionDcsHook, parser.ActionDcsPut,
			parser.ActionApcStart, parser.ActionApcPut:
		default:
			return true
		}
	}
	return false
}
