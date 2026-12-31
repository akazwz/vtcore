// Ported from Ghostty src/terminal/stream.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package stream turns the output of programs into actions.
package stream

import (
	"bytes"
	"encoding/binary"
	"math/bits"

	"github.com/akazwz/vtcore/internal/parser"
	"github.com/akazwz/vtcore/internal/vec"
)

// Options are the options of a stream.
type Options struct {
	// ContinuationMaxBytes is the limit for [Stream.AppendContinuation]. 0
	// disables it.
	ContinuationMaxBytes int

	// UnknownOSCMaxBytes is the most bytes to keep from each OSC with a number
	// that is not known. 0 discards them.
	UnknownOSCMaxBytes int
}

// Stream turns the output of programs into actions of a handler.
type Stream struct {
	Handler Handler

	raw          RawHandler  // nil if the handler has no Raw
	text         TextHandler // nil if the handler has no Text
	parser       *parser.Parser
	utf8         parser.UTF8Decoder
	continuation *Tracker

	cps  []uint32
	byte [1]byte
	sgr  [16]uint16 // parameters of shortCSI
}

// chunk is how many bytes are decoded at once.
const chunk = 4096

// New returns a stream.
func New(h Handler, o Options) *Stream {
	s := &Stream{Handler: h, parser: parser.New(), cps: make([]uint32, chunk)}
	s.raw, _ = h.(RawHandler)
	s.text, _ = h.(TextHandler)
	s.parser.OSCParser().UnknownMaxBytes = o.UnknownOSCMaxBytes
	if o.ContinuationMaxBytes > 0 {
		s.continuation = NewTracker(o.ContinuationMaxBytes)
	}
	return s
}

// AppendContinuation appends the input that brings a new stream to the same
// unfinished state, for example inside an escape sequence, without repeating
// actions. It is empty if the stream is in the ground state.
func (s *Stream) AppendContinuation(b []byte) ([]byte, error) {
	if s.continuation == nil {
		return b, ErrContinuationDisabled
	}
	if s.continuation.Broken() {
		return b, ErrContinuationUnavailable
	}
	return s.continuation.Append(b), nil
}

// Ground reports whether the stream is not inside an escape sequence or a
// character.
func (s *Stream) Ground() bool {
	return s.parser.State() == parser.StateGround && !s.utf8.Pending()
}

// track updates the continuation after input.
func (s *Stream) track(in []byte) {
	if s.continuation == nil {
		return
	}
	switch {
	case s.Ground():
		s.continuation.Reset()
	case s.parser.State() != parser.StateGround:
		s.continuation.Feed(PendingVT, in)
	default:
		s.continuation.Feed(PendingUTF8, in)
	}
}

// Next handles a byte. [Stream.NextSlice] is faster.
func (s *Stream) Next(c byte) {
	if s.parser.State() == parser.StateGround {
		s.nextUTF8(c)
	} else {
		s.nextVT(c, nil)
	}
	if s.continuation != nil {
		s.track([]byte{c})
	}
}

// NextSlice handles bytes.
func (s *Stream) NextSlice(in []byte) {
	s.next(in, nil)
	s.track(in)
}

// NextSliceUntil handles bytes up to the first one that reaches a boundary, and
// nothing after it. ok is false if there is none, and then it handles all.
//
// Feeding another stream only the bytes that were consumed brings it to the
// same state. So a program between another program and its terminal can find
// control strings, or a place for its own output.
//
// [Ground] is a state. If the stream is there already, nothing is consumed, so
// a loop must not ask for it then.
func (s *Stream) NextSliceUntil(in []byte, b Boundaries) (_ Stop, ok bool) {
	if b.Has(Ground) && s.Ground() {
		return Stop{Reached: Ground.Set()}, true
	}
	u := until{boundaries: b}
	s.next(in, &u)
	n := len(in)
	if u.stopped {
		n = u.stop.Consumed
	}
	if n > 0 {
		s.track(in[:n])
	}
	return u.stop, u.stopped
}

// reached is called after the byte before i. It reports whether to stop there.
func (s *Stream) reached(u *until, i int) bool {
	if u == nil {
		return false
	}
	ground := u.boundaries.Has(Ground) && s.Ground()
	if !u.stopped && !ground {
		return false
	}
	u.stopped = true
	u.stop.Consumed = i
	if ground {
		u.stop.Reached |= Ground.Set()
	}
	return true
}

func (s *Stream) next(in []byte, u *until) {
	for i := 0; ; {
		end := min(i+chunk, len(in))
		s.nextChunk(in[:end], i, u)
		i = end
		if u != nil && u.stopped || i >= len(in) {
			return
		}
	}
}

// nextChunk handles in from i. The other functions with these parameters do the
// same, until something, and return the next index.
func (s *Stream) nextChunk(in []byte, i int, u *until) {
	// Complete a sequence that was started before.
	for s.utf8.Pending() {
		if i >= len(in) {
			return
		}
		s.nextUTF8(in[i])
		i++
	}
	if s.reached(u, i) || i >= len(in) {
		return
	}

	i = s.untilGround(in, i, u)
	if s.reached(u, i) || i >= len(in) {
		return
	}
	i = s.escapes(in, i, u)
	if s.reached(u, i) {
		return
	}

	// For short input this takes longer than it saves.
	if len(in)-i >= 256 && s.text != nil && s.parser.State() == parser.StateGround {
		i = s.startLines(in, i)
	}
	for s.parser.State() == parser.StateGround && i < len(in) {
		// The handler looks at each byte once. To find the end of the text
		// first would be slow for the short ones between colors.
		if c := in[i]; s.text != nil && c < 0x80 {
			if c != 0x1B {
				if i += s.text.Text(in[i:]); i >= len(in) {
					return
				}
			}
			if in[i] == 0x1B {
				i = s.escapes(in, i, u)
				if s.reached(u, i) {
					return
				}
				continue
			}
		}

		// In Chinese or Japanese, Lines most likely can handle the next line. In
		// others, to look for it takes longer than that saves.
		rest := in[i:]
		if s.text != nil && in[i]-0xE3 < 7 {
			rest = firstLine(rest)
		}
		consumed, decoded, ascii := decode(rest, s.cps)
		if ascii {
			s.printASCII(in[i : i+consumed])
		} else {
			s.printCodepoints(s.cps[:decoded])
		}
		i += consumed
		if i >= len(in) {
			return
		}

		if consumed > 0 && in[i-1] == '\n' && in[i] != 0x1B {
			if s.text != nil {
				if i += s.text.Lines(in[i:]); i >= len(in) {
					return
				}
			}
			continue
		}

		// An incomplete sequence.
		if in[i] != 0x1B {
			for _, c := range in[i:] {
				s.nextUTF8(c)
			}
			return
		}

		i = s.escapes(in, i, u)
		if s.reached(u, i) {
			return
		}
	}
}

// startLines handles the line that a chunk begins in, if it is not only ASCII and
// its end is near and before an ESC, and then lines with [TextHandler.Lines].
// After that Lines may be able to handle all of the chunk. in is not empty, and
// there is no incomplete character or sequence. It returns where it stopped.
//
//go:noinline
func (s *Stream) startLines(in []byte, i int) int {
	if c := in[i]; c < 0x80 && c != 0x1B {
		i += s.text.Text(in[i:])
	}
	if i >= len(in) || in[i] < 0x80 {
		return i
	}
	line := firstLine(in[i:])
	if line[len(line)-1] != '\n' {
		return i
	}
	// If there is an ESC before the line end, decode stops at the ESC.
	consumed, decoded, _ := decode(line, s.cps)
	s.printCodepoints(s.cps[:decoded])
	i += consumed
	if i < len(in) && in[i-1] == '\n' && in[i] != 0x1B {
		i += s.text.Lines(in[i:])
	}
	return i
}

// firstLine returns b until after the first LF, if that is before an ESC and
// near. Otherwise it returns b.
func firstLine(b []byte) []byte {
	for i, c := range b[:min(len(b), 16)] {
		if c == 0x1B {
			return b
		}
		if c == '\n' {
			return b[:i+1]
		}
	}
	near := b[:min(len(b), 256)]
	n := bytes.IndexByte(near, '\n')
	if n < 0 || bytes.IndexByte(near[:n], 0x1B) >= 0 {
		return b
	}
	return b[:n+1]
}

// isControl reports whether a codepoint is C0 or C1: it has no bits outside of
// 0x9F.
func isControl(cp uint32) bool { return cp&^0x9F == 0 }

func (s *Stream) printASCII(b []byte) {
	for i := 0; i < len(b); {
		if b[i] < 0x20 {
			s.execute(b[i])
			i++
			continue
		}
		end := i + 1 + Printable(b[i+1:])
		s.Handler.PrintASCII(b[i:end])
		i = end
	}
}

// Printable returns how many of the first bytes are from 0x20 to 0x7F. It looks
// at eight at a time.
func Printable(b []byte) int {
	const below = 0x20 * 0x0101010101010101
	i := 0
	for ; i+8 <= len(b); i += 8 {
		x := binary.LittleEndian.Uint64(b[i:])
		// The high bit of each byte below 0x20 or above 0x7F. A borrow can only
		// mark bytes after the first below 0x20, which is lower.
		if m := (x - below | x) & 0x8080808080808080; m != 0 {
			return i + bits.TrailingZeros64(m)/8
		}
	}
	if i == len(b) {
		return i
	}
	if len(b) < 8 {
		for ; i < len(b) && b[i]-0x20 < 0x60; i++ {
		}
		return i
	}
	// The last eight bytes, again with some that were looked at: they are not
	// marked and do not borrow.
	i = len(b) - 8
	x := binary.LittleEndian.Uint64(b[i:])
	if m := (x - below | x) & 0x8080808080808080; m != 0 {
		return i + bits.TrailingZeros64(m)/8
	}
	return len(b)
}

func (s *Stream) printCodepoints(cps []uint32) {
	for i := 0; i < len(cps); {
		if cp := cps[i]; isControl(cp) {
			// C1 as UTF-8 is ignored, like in xterm.
			if cp <= 0x1F {
				s.execute(byte(cp))
			}
			i++
			continue
		}
		end := i + 1
		if vec.FastWide && len(cps)-end >= vec.MinWide {
			end += vec.CountAnyBit(cps[end:], ^uint32(0x9F))
		}
		for end < len(cps) && !isControl(cps[end]) {
			end++
		}
		s.Handler.PrintSlice(cps[i:end])
		i = end
	}
}

// escapes handles escape sequences until there is something else.
func (s *Stream) escapes(in []byte, i int, u *until) int {
	for in[i] == 0x1B {
		// Most sequences are SGR with one parameter of up to two digits. The
		// parser is in the ground state before and after them.
		if s.raw == nil && len(in)-i >= 5 && in[i+1] == '[' && in[i+2]-'0' < 10 {
			n, d := uint16(in[i+2]-'0'), 3
			if e := in[i+3] - '0'; e < 10 {
				n, d = n*10+uint16(e), 4
			}
			end := 0
			if in[i+d] == 'm' {
				s.parser.Ground()
				s.sgr[0] = n
				s.Handler.SetAttributes(Attributes{Params: s.sgr[:1]})
				end = i + d + 1
			} else if in[i+d] == ';' {
				if m := s.shortCSI(n, in[i+d:]); m > 0 {
					end = i + d + m
				}
			}
			if end > 0 {
				i = end
				if s.reached(u, i) || i >= len(in) {
					return i
				}
				continue
			}
		}
		s.parser.StartEscape()
		i++
		// Most are control sequences that are complete.
		final := false
		if s.raw == nil && i < len(in) && in[i] == '[' {
			var n int
			n, final = s.parser.StartCSIParams(in[i:])
			i += n
		}
		if final {
			s.endCSI(in[i-1])
		} else {
			i = s.untilGround(in, i, u)
		}
		if s.reached(u, i) || i >= len(in) {
			return i
		}
	}
	return i
}

// shortCSI handles the most common control sequences with more parameters without
// the parser: SGR, mostly with colors, and CUP with two. There is room for a
// style with two direct colors, because to give up late is slow. The first
// parameter is given, and the others have up to three digits. b is what follows
// it, and begins with a semicolon. It returns how many bytes that were, or 0 if
// it is something else.
func (s *Stream) shortCSI(first uint16, b []byte) (n int) {
	s.sgr[0] = first
	params := 1
	for b[n] == ';' {
		// The end of the input is rarely this near.
		if params == len(s.sgr) || len(b)-n < 5 {
			return 0
		}
		c := b[n+1 : n+5 : n+5]
		v := uint16(c[0] - '0')
		if v >= 10 {
			return 0
		}
		n += 2
		if d := uint16(c[1] - '0'); d < 10 {
			v = v*10 + d
			n++
			if d := uint16(c[2] - '0'); d < 10 {
				v = v*10 + d
				n++
			}
		}
		s.sgr[params] = v
		params++
	}
	switch {
	case b[n] == 'm':
		s.parser.Ground()
		s.Handler.SetAttributes(Attributes{Params: s.sgr[:params]})
	case b[n] == 'H' && params == 2:
		s.parser.Ground()
		s.Handler.CursorPos(first, s.sgr[1])
	default:
		return 0
	}
	return n + 1
}

// untilGround handles bytes until the parser is in the ground state.
func (s *Stream) untilGround(in []byte, i int, u *until) int {
	p := s.parser
	for {
		st := p.State()
		if st == parser.StateGround || i >= len(in) {
			return i
		}
		if st == parser.StateEscape && in[i] == '[' {
			if s.raw != nil {
				p.StartCSI()
				i++
				continue
			}
			n, final := p.StartCSIParams(in[i:])
			i += n
			if final {
				s.endCSI(in[i-1])
			}
			continue
		}
		if s.raw == nil {
			switch st {
			case parser.StateCsiEntry:
				handled, final := p.CSIEntry(in[i])
				if final {
					s.endCSI(in[i])
				}
				if handled {
					i++
					continue
				}

			case parser.StateCsiParam:
				n, final := p.CSIParams(in[i:])
				i += n
				if final {
					s.endCSI(in[i-1])
					continue
				}
				if i >= len(in) {
					return i
				}

			case parser.StateSosPmApcString:
				n := apcLen(in[i:])
				if n > 0 {
					s.Handler.APCPut(in[i : i+n])
				}
				if i += n; i >= len(in) {
					return i
				}
				c := in[i]
				if c == 0x1B || c == 0x9C {
					if c == 0x1B {
						p.StartEscape()
					} else {
						p.Ground()
					}
					s.Handler.APCEnd(true)
					i++
					u.stringEnd(APC, c)
					if s.reached(u, i) {
						return i
					}
					continue
				}

			case parser.StateOscString:
				n := oscLen(in[i:])
				if n > 0 {
					p.OSCParser().NextSlice(in[i : i+n])
				}
				if i += n; i >= len(in) {
					return i
				}
				c := in[i]
				if c == 0x1B || c == 0x07 {
					if cmd := p.OSCParser().End(c); cmd != nil {
						s.osc(cmd)
					}
					if c == 0x1B {
						p.StartEscape()
					} else {
						p.Ground()
					}
					i++
					u.stringEnd(OSC, c)
					if s.reached(u, i) {
						return i
					}
					continue
				}
			}
		}
		s.nextVT(in[i], u)
		i++
		if s.reached(u, i) {
			return i
		}
	}
}

// apcLen returns how many bytes are the contents of an APC. From 0xA0 they are
// ignored, and the other ones end it.
func apcLen(b []byte) int {
	for i, c := range b {
		if c >= 0x80 || c == 0x18 || c == 0x1A || c == 0x1B {
			return i
		}
	}
	return len(b)
}

// oscLen returns how many bytes are the contents of an OSC. The others end it
// or are ignored.
func oscLen(b []byte) int {
	for i, c := range b {
		if c < 0x20 {
			return i
		}
	}
	return len(b)
}

// nextUTF8 handles a byte in the ground state.
func (s *Stream) nextUTF8(c byte) {
	cp, ok, consumed := s.utf8.Next(c)
	if ok {
		s.codepoint(uint32(cp))
	}
	if !consumed {
		// The second time it is always consumed.
		if cp, ok, _ := s.utf8.Next(c); ok {
			s.codepoint(uint32(cp))
		}
	}
}

func (s *Stream) codepoint(cp uint32) {
	switch {
	case cp == 0x1B:
		s.parser.StartEscape()
	case !isControl(cp):
		s.Handler.Print(cp)
	case cp <= 0x1F:
		s.execute(byte(cp))
	}
}

// nextVT handles a byte outside of the ground state.
func (s *Stream) nextVT(c byte, u *until) {
	p := s.parser
	switch st := p.State(); {
	case st == parser.StateEscape && c == '[':
		p.StartCSI()
		return

	case st == parser.StateCsiParam:
		if s.raw != nil && c >= 0x40 && c <= 0x7E {
			break
		}
		handled, execute, final := p.CSIParam(c)
		switch {
		case execute:
			s.execute(c)
		case final:
			s.endCSI(c)
		}
		if handled {
			return
		}

	case st == parser.StateCsiEntry && s.raw == nil:
		handled, final := p.CSIEntry(c)
		if final {
			s.endCSI(c)
		}
		if handled {
			return
		}
	}

	// Boundaries are found by state: a string can start and end without an
	// action.
	old := p.State()
	actions := p.Next(c)
	u.transition(old, p.State(), c)

	for _, a := range actions {
		if a == parser.ActionNone || s.raw != nil && s.raw.Raw(a, c, p) {
			continue
		}
		switch a {
		case parser.ActionPrint:
			s.Handler.Print(uint32(c))
		case parser.ActionExecute:
			s.execute(c)
		case parser.ActionCsiDispatch:
			s.csi(p.CSI())
		case parser.ActionEscDispatch:
			s.esc(p.ESC())
		case parser.ActionOscDispatch:
			s.osc(p.OSC())
		case parser.ActionDcsHook:
			s.Handler.DCSHook(p.DCS())
		case parser.ActionDcsPut:
			s.Handler.DCSPut(c)
		case parser.ActionDcsUnhook:
			s.Handler.DCSUnhook()
		case parser.ActionApcStart:
			s.Handler.APCStart()
		case parser.ActionApcPut:
			s.byte[0] = c
			s.Handler.APCPut(s.byte[:])
		case parser.ActionApcEnd:
			s.Handler.APCEnd(c == 0x1B || c == 0x9C)
		}
	}
}

func (s *Stream) endCSI(c byte) {
	if !s.parser.EndCSI(c) {
		return
	}
	if c == 'm' {
		// SGR, as csi does it: most sequences are.
		if params, sep, ok := s.parser.SGR(); ok {
			s.Handler.SetAttributes(Attributes{params, sep})
			return
		}
	}
	s.csi(s.parser.CSI())
}
