package stream

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/akazwz/vtcore/internal/parser"
)

// counter counts all effects, as the tests of continuations in the source do.
type counter struct {
	rec
}

func (c *counter) committed() int {
	n := 0
	for _, l := range c.log {
		switch name, _, _ := strings.Cut(l, " "); name {
		case "APCStart", "APCPut", "DCSHook", "DCSPut":
		default:
			n++
		}
	}
	return n
}

func (c *counter) active(start, end string) bool { return len(c.has(start)) > len(c.has(end)) }
func (c *counter) apcActive() bool               { return c.active("APCStart", "APCEnd") }
func (c *counter) dcsActive() bool               { return c.active("DCSHook", "DCSUnhook") }

func newCounter(continuation int) (*Stream, *counter) {
	c := &counter{}
	return New(c, Options{ContinuationMaxBytes: continuation}), c
}

// stopAt is how much was consumed until ground, or -1.
func untilGround(t *testing.T, s *Stream, in string) int {
	t.Helper()
	stop, ok := s.NextSliceUntil([]byte(in), Ground.Set())
	if !ok {
		return -1
	}
	eq(t, stop, Stop{Consumed: stop.Consumed, Reached: Ground.Set()})
	return stop.Consumed
}

// zig: terminal/stream.zig: stream: nextSliceUntil ground stops at the earliest boundary
func TestUntilGround(t *testing.T) {
	s, c := newCounter(0)
	feed(s, "\x1b[31")
	eq(t, s.Ground(), false)
	in := "mABC\x1b["
	eq(t, untilGround(t, s, in), 1)
	eq(t, s.Ground(), true)
	eq(t, c.committed(), 1)
	feed(s, in[1:])
	eq(t, s.Ground(), false)
	eq(t, s.parser.State(), parser.StateCsiEntry)
	eq(t, c.committed(), 4)
}

// zig: terminal/stream.zig: stream: nextSliceUntil ground consumes all input without a boundary
func TestUntilGroundAll(t *testing.T) {
	s, _ := newCounter(0)
	eq(t, untilGround(t, s, "unprocessed"), 0)
	eq(t, s.Ground(), true)
	feed(s, "\x1b[")
	eq(t, untilGround(t, s, "123"), -1)
	eq(t, s.Ground(), false)
	eq(t, untilGround(t, s, "m"), 1)
	eq(t, s.Ground(), true)
}

// zig: terminal/stream.zig: stream: nextSliceUntil ground handles UTF-8 boundaries
func TestUntilGroundUTF8(t *testing.T) {
	s, c := newCounter(0)
	feed(s, "\xf0")
	eq(t, untilGround(t, s, "\x9f\x98\x84X"), 3)
	eq(t, s.Ground(), true)
	eq(t, c.committed(), 1)

	s, c = newCounter(0)
	feed(s, "\xe0\xa0")
	eq(t, untilGround(t, s, "A!"), 1)
	eq(t, s.Ground(), true)
	eq(t, c.committed(), 2)

	s, _ = newCounter(0)
	feed(s, "\xe0\xa0")
	eq(t, untilGround(t, s, "\x1b[mX"), 3)
	eq(t, s.Ground(), true)
}

// zig: terminal/stream.zig: stream: nextSliceUntil ground handles aborts and bulk strings
func TestUntilGroundAborts(t *testing.T) {
	s, _ := newCounter(0)
	feed(s, "\x1b[123")
	eq(t, untilGround(t, s, "\x18X"), 1)
	eq(t, s.Ground(), true)

	s, _ = newCounter(0)
	feed(s, "\x1b_Gseed")
	eq(t, untilGround(t, s, strings.Repeat("a", 128)+"\x1b\\X"), 130)
	eq(t, s.Ground(), true)
}

// zig: terminal/stream.zig: stream: nextSliceUntil ground tracks only the consumed prefix
func TestUntilGroundTracks(t *testing.T) {
	s, _ := newCounter(64)
	feed(s, "\x1b[31")
	eq(t, untilGround(t, s, "mX\x1b["), 1)
	eq(t, cont(t, s), "")
	feed(s, "\x1b[")
	eq(t, untilGround(t, s, "123"), -1)
	eq(t, cont(t, s), "\x1b[123")
}

var (
	apcSet     = BoundariesOf(APCStart, APCEnd)
	dcsSet     = BoundariesOf(DCSStart, DCSEnd)
	oscSet     = BoundariesOf(OSCStart, OSCEnd)
	stringsSet = apcSet | dcsSet | oscSet
	allSet     = stringsSet | Ground.Set()
)

// both runs a test with a stream and one where all bytes go through the state
// table.
func both(t *testing.T, f func(t *testing.T, newStream func() (*Stream, *rec))) {
	t.Run("bulk", func(t *testing.T) { f(t, newRec) })
	t.Run("raw", func(t *testing.T) { f(t, newRaw) })
}

// exit is what a byte does in a string. If reason is -1, it does not end it. If
// state is -1, it is any state of the same kind.
type exit struct{ reason, state int }

func apcExit(c byte) exit {
	const in = int(parser.StateSosPmApcString)
	switch {
	case c == 0x18 || c == 0x1A:
		return exit{int(EndCanceled), int(parser.StateGround)}
	case c == 0x1B:
		return exit{int(EndESC), int(parser.StateEscape)}
	case c == 0x9C:
		return exit{int(EndST), int(parser.StateGround)}
	case c == 0x90:
		return exit{int(EndAborted), int(parser.StateDcsEntry)}
	case c == 0x9B:
		return exit{int(EndAborted), int(parser.StateCsiEntry)}
	case c == 0x9D:
		return exit{int(EndAborted), int(parser.StateOscString)}
	case c == 0x98 || c == 0x9E || c == 0x9F:
		return exit{-1, in}
	case c >= 0x80 && c <= 0x9A:
		return exit{int(EndAborted), int(parser.StateGround)}
	}
	return exit{-1, in}
}

// tryExit feeds a byte to a stream in a string.
func tryExit(t *testing.T, newStream func() (*Stream, *rec), before string, c byte, kind StringKind, end Boundary, e exit) (*Stream, *rec) {
	t.Helper()
	s, r := newStream()
	feed(s, before)
	stop, ok := s.NextSliceUntil([]byte{c}, end.Set())
	if e.state >= 0 {
		eq(t, s.parser.State(), parser.State(e.state))
	} else {
		eq(t, stringKind(s.parser.State()), kind)
	}
	if e.reason < 0 {
		eq(t, ok, false)
		return s, r
	}
	eq(t, ok, true)
	eq(t, stop, Stop{Consumed: 1, Reached: end.Set(), End: StringEnd{kind, EndReason(e.reason), c}})
	return s, r
}

func testAPCExits(t *testing.T, newStream func() (*Stream, *rec)) {
	for i := range 256 {
		c := byte(i)
		e := apcExit(c)
		_, r := tryExit(t, newStream, "\x1b_Gab", c, APC, APCEnd, e)
		eq(t, len(r.has("APCStart")), 1)
		if e.reason >= 0 {
			terminated := e.reason == int(EndESC) || e.reason == int(EndST)
			eq(t, strings.Join(r.has("APCEnd"), ","), fmt.Sprint(terminated))
			eq(t, string(r.apc()), "Gab")
			continue
		}
		eq(t, len(r.has("APCEnd")), 0)
		want := "Gab"
		if c < 0x80 {
			want += string(rune(c))
		}
		eq(t, string(r.apc()), want)
	}
}

// zig: terminal/stream.zig: stream: nextSliceUntil every apc exit
func TestUntilAPCExits(t *testing.T) { testAPCExits(t, newRec) }

// zig: terminal/stream.zig: stream: nextSliceUntil every apc exit through the scalar path
func TestUntilAPCExitsRaw(t *testing.T) { testAPCExits(t, newRaw) }

func until1(t *testing.T, s *Stream, in string, b Boundaries) Stop {
	t.Helper()
	stop, ok := s.NextSliceUntil([]byte(in), b)
	eq(t, ok, true)
	return stop
}

func noStop(t *testing.T, s *Stream, in string, b Boundaries) {
	t.Helper()
	if stop, ok := s.NextSliceUntil([]byte(in), b); ok {
		t.Fatal(stop)
	}
}

// zig: terminal/stream.zig: stream: nextSliceUntil apc st_esc leaves the next byte for the next call
func TestUntilAPCEndESC(t *testing.T) {
	s, r := newRec()
	feed(s, "\x1b_Gab")
	stop := until1(t, s, "\x1b\\x", APCEnd.Set())
	eq(t, stop.Consumed, 1)
	eq(t, stop.End.Reason, EndESC)
	eq(t, s.parser.State(), parser.StateEscape)
	noStop(t, s, "\\x", APCEnd.Set())
	eq(t, s.Ground(), true)
	eq(t, len(r.printed()), 1)
	eq(t, string(r.apc()), "Gab")

	s, r = newRec()
	feed(s, "\x1b_Gab")
	stop = until1(t, s, "\x1b[1mx", APCEnd.Set())
	eq(t, stop.Consumed, 1)
	eq(t, stop.End.Reason, EndESC)
	eq(t, strings.Join(r.has("APCEnd"), ","), "true")
	noStop(t, s, "[1mx", APCEnd.Set())
	eq(t, s.Ground(), true)
	eq(t, len(r.printed()), 1)
}

// zig: terminal/stream.zig: stream: nextSliceUntil apc introducers
func TestUntilAPCIntroducers(t *testing.T) {
	for _, c := range []byte("_X^") {
		s, r := newRec()
		stop := until1(t, s, "\x1b"+string(c)+"G", APCStart.Set())
		eq(t, stop, Stop{Consumed: 2, Reached: APCStart.Set(), Start: StringStart{APC, false, c}})
		eq(t, s.parser.State(), parser.StateSosPmApcString)
		eq(t, len(r.has("APCStart")), 1)
		eq(t, len(r.apc()), 0)
	}

	s, _ := newRec()
	noStop(t, s, "\x1b", APCStart.Set())
	stop := until1(t, s, "_G", APCStart.Set())
	eq(t, stop.Consumed, 1)
	eq(t, stop.Start, StringStart{APC, false, '_'})

	for _, c := range []byte{0x98, 0x9E, 0x9F} {
		for _, before := range []string{"\x1b[1", "\x1b"} {
			s, r := newRec()
			feed(s, before)
			eq(t, s.Ground(), false)
			stop, ok := s.NextSliceUntil([]byte{c, 'G'}, APCStart.Set())
			eq(t, ok, true)
			eq(t, stop, Stop{Consumed: 1, Reached: APCStart.Set(), Start: StringStart{APC, true, c}})
			eq(t, s.parser.State(), parser.StateSosPmApcString)
			eq(t, len(r.has("APCStart")), 1)
		}
	}
}

// collect returns all stops, with Consumed from the start of the input.
func collect(t *testing.T, s *Stream, in string, base int, b Boundaries) (stops []Stop) {
	t.Helper()
	for i := 0; i < len(in); {
		set := b
		if s.Ground() {
			set &^= Ground.Set()
		}
		stop, ok := s.NextSliceUntil([]byte(in[i:]), set)
		if !ok {
			break
		}
		if stop.Consumed <= 0 || stop.Consumed > len(in)-i {
			t.Fatal(stop)
		}
		i += stop.Consumed
		stop.Consumed = base + i
		stops = append(stops, stop)
	}
	return stops
}

func stopsEqual(t *testing.T, got []Stop, want ...Stop) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func started(n int, b Boundary, k StringKind, c byte) Stop {
	return Stop{Consumed: n, Reached: b.Set(), Start: StringStart{k, c >= 0x80, c}}
}

func ended(n int, b Boundary, k StringKind, r EndReason, c byte) Stop {
	return Stop{Consumed: n, Reached: b.Set(), End: StringEnd{k, r, c}}
}

// splits checks the stops of input split at every position.
func splits(t *testing.T, newStream func() (*Stream, *rec), in string, b Boundaries, want ...Stop) {
	t.Helper()
	s, ref := newStream()
	stopsEqual(t, collect(t, s, in, 0, b), want...)
	eq(t, s.Ground(), true)
	for i := range len(in) + 1 {
		s, r := newStream()
		got := collect(t, s, in[:i], 0, b)
		got = append(got, collect(t, s, in[i:], i, b)...)
		stopsEqual(t, got, want...)
		eq(t, s.Ground(), true)
		if !slices.Equal(r.log, ref.log) {
			t.Fatal(i, r.log, ref.log)
		}
	}
}

// zig: terminal/stream.zig: stream: nextSliceUntil stops do not depend on the split
func TestUntilAPCSplit(t *testing.T) {
	splits(t, newRec, "\x1b_Gf=100\x1b\\", apcSet,
		started(2, APCStart, APC, '_'), ended(9, APCEnd, APC, EndESC, 0x1B))
	s, r := newRec()
	feed(s, "\x1b_Gf=100\x1b\\")
	apc(t, r, "Gf=100", 1)
}

// zig: terminal/stream.zig: stream: nextSliceUntil C1 introducer inside an apc is dropped
func TestUntilAPCInAPC(t *testing.T) {
	s, r := newRec()
	stopsEqual(t, collect(t, s, "\x1b_a\x9fb\x1b\\", 0, apcSet),
		started(2, APCStart, APC, '_'), ended(6, APCEnd, APC, EndESC, 0x1B))
	apc(t, r, "ab", 1)
}

// zig: terminal/stream.zig: stream: nextSliceUntil combined ground and apc end
func TestUntilGroundAndAPC(t *testing.T) {
	set := BoundariesOf(Ground, APCEnd)
	for _, c := range []struct {
		in string
		r  EndReason
	}{{"\x18x", EndCanceled}, {"\x9cx", EndST}} {
		s, _ := newRec()
		feed(s, "\x1b_Gab")
		stop := until1(t, s, c.in, set)
		eq(t, stop, Stop{Consumed: 1, Reached: set, End: StringEnd{APC, c.r, c.in[0]}})
		eq(t, s.Ground(), true)
	}

	s, r := newRec()
	feed(s, "\x1b_Gab")
	eq(t, until1(t, s, "\x1b\\x", set), ended(1, APCEnd, APC, EndESC, 0x1B))
	eq(t, s.Ground(), false)
	eq(t, until1(t, s, "\\x", set), Stop{Consumed: 1, Reached: Ground.Set()})
	eq(t, s.Ground(), true)
	eq(t, until1(t, s, "x", set), Stop{Reached: Ground.Set()})
	eq(t, len(r.printed()), 0)
}

// zig: terminal/stream.zig: stream: nextSliceUntil apc start with ground requested
func TestUntilAPCAndGround(t *testing.T) {
	s, _ := newRec()
	eq(t, until1(t, s, "\x1b_Gab\x1b\\", apcSet), started(2, APCStart, APC, '_'))
	eq(t, until1(t, s, "Gab\x1b\\\x1b_x", allSet), ended(4, APCEnd, APC, EndESC, 0x1B))
	eq(t, until1(t, s, "\\\x1b_x", allSet), Stop{Consumed: 1, Reached: Ground.Set()})
}

func testOSCExits(t *testing.T, newStream func() (*Stream, *rec)) {
	for i := range 256 {
		c := byte(i)
		e := exit{-1, int(parser.StateOscString)}
		titles := 0
		switch c {
		case 0x07:
			e = exit{int(EndBEL), int(parser.StateGround)}
			titles = 1
		case 0x18, 0x1A:
			e = exit{int(EndCanceled), int(parser.StateGround)}
		case 0x1B:
			e = exit{int(EndESC), int(parser.StateEscape)}
			titles = 1
		}
		_, r := tryExit(t, newStream, "\x1b]2;ab", c, OSC, OSCEnd, e)
		eq(t, len(r.has("WindowTitle")), titles)
	}
}

// zig: terminal/stream.zig: stream: nextSliceUntil every osc exit
func TestUntilOSCExits(t *testing.T) { testOSCExits(t, newRec) }

// zig: terminal/stream.zig: stream: nextSliceUntil every osc exit through the scalar path
func TestUntilOSCExitsRaw(t *testing.T) { testOSCExits(t, newRaw) }

// zig: terminal/stream.zig: stream: nextSliceUntil osc end without a dispatch
func TestUntilOSCUnknown(t *testing.T) {
	both(t, func(t *testing.T, newStream func() (*Stream, *rec)) {
		s, r := newStream()
		eq(t, until1(t, s, "\x1b]9999;ab\x07x", OSCEnd.Set()), ended(10, OSCEnd, OSC, EndBEL, 7))
		eq(t, s.Ground(), true)
		eq(t, len(r.log), 0)
	})
}

// zig: terminal/stream.zig: stream: nextSliceUntil osc st_esc leaves the next byte for the next call
func TestUntilOSCEndESC(t *testing.T) {
	both(t, func(t *testing.T, newStream func() (*Stream, *rec)) {
		for _, rest := range []string{"\\x", "[1mx"} {
			s, r := newStream()
			feed(s, "\x1b]2;ab")
			eq(t, until1(t, s, "\x1b"+rest, OSCEnd.Set()), ended(1, OSCEnd, OSC, EndESC, 0x1B))
			eq(t, s.parser.State(), parser.StateEscape)
			noStop(t, s, rest, OSCEnd.Set())
			eq(t, s.Ground(), true)
			eq(t, len(r.has("WindowTitle")), 1)
			eq(t, len(r.printed()), 1)
		}
	})
}

func dcsExit(st parser.State, c byte) exit {
	header := st == parser.StateDcsEntry || st == parser.StateDcsParam ||
		st == parser.StateDcsIntermediate
	switch {
	case c == 0x18 || c == 0x1A:
		return exit{int(EndCanceled), int(parser.StateGround)}
	case c == 0x1B:
		return exit{int(EndESC), int(parser.StateEscape)}
	case c < 0x80 || c >= 0xA0:
		return exit{-1, -1}
	case !header:
		return exit{-1, int(st)}
	case c == 0x9C:
		return exit{int(EndST), int(parser.StateGround)}
	case c == 0x9B:
		return exit{int(EndAborted), int(parser.StateCsiEntry)}
	case c == 0x9D:
		return exit{int(EndAborted), int(parser.StateOscString)}
	case c == 0x98 || c == 0x9E || c == 0x9F:
		return exit{int(EndAborted), int(parser.StateSosPmApcString)}
	case c == 0x90:
		return exit{-1, int(parser.StateDcsEntry)}
	}
	return exit{int(EndAborted), int(parser.StateGround)}
}

func testDCSExits(t *testing.T, newStream func() (*Stream, *rec)) {
	for _, e := range []struct {
		in string
		st parser.State
	}{
		{"\x1bP", parser.StateDcsEntry},
		{"\x1bP1", parser.StateDcsParam},
		{"\x1bP ", parser.StateDcsIntermediate},
		{"\x1bP1q", parser.StateDcsPassthrough},
		{"\x1bP:", parser.StateDcsIgnore},
	} {
		s, _ := newStream()
		feed(s, e.in)
		eq(t, s.parser.State(), e.st)
		for i := range 256 {
			x := dcsExit(e.st, byte(i))
			_, r := tryExit(t, newStream, e.in, byte(i), DCS, DCSEnd, x)
			hooks := len(r.has("DCSHook"))
			unhooks := 0
			if e.st == parser.StateDcsPassthrough && x.reason >= 0 {
				unhooks = 1
			}
			eq(t, len(r.has("DCSUnhook")), unhooks)
			if x.reason >= 0 {
				eq(t, hooks, unhooks)
			}
		}
	}
}

// zig: terminal/stream.zig: stream: nextSliceUntil every dcs exit
func TestUntilDCSExits(t *testing.T) { testDCSExits(t, newRec) }

// zig: terminal/stream.zig: stream: nextSliceUntil every dcs exit through the scalar path
func TestUntilDCSExitsRaw(t *testing.T) { testDCSExits(t, newRaw) }

// zig: terminal/stream.zig: stream: nextSliceUntil dcs header restart is not a boundary
func TestUntilDCSRestart(t *testing.T) {
	both(t, func(t *testing.T, newStream func() (*Stream, *rec)) {
		in := "\x1bP1\x902qx\x1b\\"
		s, r := newStream()
		stopsEqual(t, collect(t, s, in, 0, dcsSet),
			started(2, DCSStart, DCS, 'P'), ended(len(in)-1, DCSEnd, DCS, EndESC, 0x1B))
		eq(t, s.Ground(), true)
		eq(t, len(r.has("DCSHook")), 1)
		eq(t, len(r.has("DCSUnhook")), 1)
	})
}

// zig: terminal/stream.zig: stream: nextSliceUntil dcs and osc introducers
func TestUntilIntroducers(t *testing.T) {
	both(t, func(t *testing.T, newStream func() (*Stream, *rec)) {
		for _, c := range []struct {
			in   string
			kind StringKind
			n    int
			st   parser.State
		}{
			{"\x1bP1q", DCS, 2, parser.StateDcsEntry},
			{"\x1b]2;ab", OSC, 2, parser.StateOscString},
			{"\x1b[1\x1bP1q", DCS, 5, parser.StateDcsEntry},
			{"\x1b[1\x1b]2;ab", OSC, 5, parser.StateOscString},
			{"\x1b[1\x901q", DCS, 4, parser.StateDcsEntry},
			{"\x1b[1\x9d2;ab", OSC, 4, parser.StateOscString},
		} {
			s, _ := newStream()
			b := DCSStart
			if c.kind == OSC {
				b = OSCStart
			}
			eq(t, until1(t, s, c.in, stringsSet), started(c.n, b, c.kind, c.in[c.n-1]))
			eq(t, s.parser.State(), c.st)
		}
	})
}

// zig: terminal/stream.zig: stream: nextSliceUntil osc stops do not depend on the split
func TestUntilOSCSplit(t *testing.T) {
	both(t, func(t *testing.T, newStream func() (*Stream, *rec)) {
		in := "\x1b]52;c;QUJD\x07"
		splits(t, newStream, in, stringsSet,
			started(2, OSCStart, OSC, ']'), ended(len(in), OSCEnd, OSC, EndBEL, 7))
		s, r := newStream()
		feed(s, in)
		eq(t, len(r.log), 1)
		eq(t, len(r.has("ClipboardContents")), 1)
	})
}

// zig: terminal/stream.zig: stream: nextSliceUntil dcs stops do not depend on the split
func TestUntilDCSSplit(t *testing.T) {
	both(t, func(t *testing.T, newStream func() (*Stream, *rec)) {
		for _, in := range []string{"\x1bP$qm\x1b\\", "\x1bP1;2|data\x1b\\"} {
			splits(t, newStream, in, stringsSet,
				started(2, DCSStart, DCS, 'P'), ended(len(in)-1, DCSEnd, DCS, EndESC, 0x1B))
			s, r := newStream()
			feed(s, in)
			eq(t, len(r.has("DCSHook")), 1)
			eq(t, len(r.has("DCSUnhook")), 1)
		}
	})
}

// zig: terminal/stream.zig: stream: nextSliceUntil string end that is also a string start
func TestUntilEndAndStart(t *testing.T) {
	both(t, func(t *testing.T, newStream func() (*Stream, *rec)) {
		abort := func(n int, end, start Boundary, from, to StringKind, c byte) Stop {
			return Stop{
				Consumed: n, Reached: BoundariesOf(end, start),
				Start: StringStart{to, true, c}, End: StringEnd{from, EndAborted, c},
			}
		}

		in := "\x1b_a\x9d0;x\x07"
		s, r := newStream()
		stopsEqual(t, collect(t, s, in, 0, stringsSet),
			started(2, APCStart, APC, '_'),
			abort(4, APCEnd, OSCStart, APC, OSC, 0x9D),
			ended(len(in), OSCEnd, OSC, EndBEL, 7))
		eq(t, s.Ground(), true)
		eq(t, strings.Join(r.has("APCEnd"), ","), "false")

		in = "\x1bP1\x9fb\x1b\\"
		s, r = newStream()
		stopsEqual(t, collect(t, s, in, 0, stringsSet),
			started(2, DCSStart, DCS, 'P'),
			abort(4, DCSEnd, APCStart, DCS, APC, 0x9F),
			ended(len(in)-1, APCEnd, APC, EndESC, 0x1B))
		eq(t, s.Ground(), true)
		eq(t, len(r.has("DCSHook"))+len(r.has("DCSUnhook")), 0)
		apc(t, r, "b", 1)

		in = "\x1b_a\x90q\x1b\\"
		s, r = newStream()
		stopsEqual(t, collect(t, s, in, 0, stringsSet),
			started(2, APCStart, APC, '_'),
			abort(4, APCEnd, DCSStart, APC, DCS, 0x90),
			ended(len(in)-1, DCSEnd, DCS, EndESC, 0x1B))
		eq(t, s.Ground(), true)
		eq(t, len(r.has("DCSHook")), 1)
		eq(t, len(r.has("DCSUnhook")), 1)
	})
}

// zig: terminal/stream.zig: stream: nextSliceUntil combined ground and osc end
func TestUntilGroundAndOSC(t *testing.T) {
	set := BoundariesOf(Ground, OSCEnd)
	s, r := newRec()
	feed(s, "\x1b]2;ab")
	eq(t, until1(t, s, "\x07x", set),
		Stop{Consumed: 1, Reached: set, End: StringEnd{OSC, EndBEL, 7}})
	eq(t, s.Ground(), true)
	eq(t, len(r.printed()), 0)

	s, _ = newRec()
	feed(s, "\x1b]2;ab")
	eq(t, until1(t, s, "\x1b\\x", set), ended(1, OSCEnd, OSC, EndESC, 0x1B))
	eq(t, s.Ground(), false)
	eq(t, until1(t, s, "\\x", set), Stop{Consumed: 1, Reached: Ground.Set()})
	eq(t, s.Ground(), true)
}

// differential compares one NextSlice with NextSliceUntil for all boundaries,
// and with a stream that gets only what was consumed.
func differential(t *testing.T, in []byte) {
	t.Helper()
	plain, pr := newRec()
	plain.NextSlice(in)

	s, sr := newRec()
	ref, rr := newRec()
	for rest := in; len(rest) > 0; {
		set := allSet
		if s.Ground() {
			set &^= Ground.Set()
		}
		stop, ok := s.NextSliceUntil(rest, set)
		if !ok {
			ref.NextSlice(rest)
			break
		}
		if stop.Consumed <= 0 || stop.Consumed > len(rest) {
			t.Fatal(stop)
		}
		ref.NextSlice(rest[:stop.Consumed])
		rest = rest[stop.Consumed:]

		eq(t, s.parser.State(), ref.parser.State())
		eq(t, s.utf8, ref.utf8)
		if stop.Reached.Has(Ground) {
			eq(t, s.Ground(), true)
		}
		kind := stringKind(s.parser.State())
		for k, b := range map[StringKind][2]Boundary{
			APC: {APCStart, APCEnd}, DCS: {DCSStart, DCSEnd}, OSC: {OSCStart, OSCEnd},
		} {
			if stop.Reached.Has(b[0]) {
				eq(t, kind, k)
				eq(t, stop.Start.Kind, k)
			}
			if stop.Reached.Has(b[1]) {
				if kind == k {
					t.Fatal("still in the string")
				}
				eq(t, stop.End.Kind, k)
			}
			if stop.Reached.Has(b[0]) && stop.Reached.Has(b[1]) {
				t.Fatal("end and start of the same kind")
			}
		}
	}
	eq(t, s.parser.State(), plain.parser.State())
	eq(t, s.utf8, plain.utf8)
	if !slices.Equal(pr.log, sr.log) || !slices.Equal(pr.log, rr.log) {
		t.Fatalf("%q:\nplain %q\nuntil %q\nref   %q", in, pr.log, sr.log, rr.log)
	}
}

// generate returns a stream of strings, the bytes that end them, and text.
func generate(r *rand.Rand) (b []byte) {
	const base64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	ends := []string{"\x1b\\", "\x9c", "\x18", "\x1a", "\x9f", "\x90", "\x9b", "\x85", "\x1b[m", "\x1b_", "\x9d", "\x07"}
	between := func(lo, hi int) int { return lo + r.IntN(hi-lo+1) }
	random := func(lo, hi, from, to int) {
		for range between(lo, hi) {
			b = append(b, byte(between(from, to)))
		}
	}
	either := func(x, y string) {
		if r.IntN(2) == 0 {
			x = y
		}
		b = append(b, x...)
	}
	end := func() { b = append(b, ends[r.IntN(len(ends))]...) }
	for range between(1, 48) {
		switch kind := r.IntN(13); kind {
		case 0:
			random(1, 64, 0x20, 0x7E)
		case 1:
			for range between(1, 32) {
				b = utf8.AppendRune(b, rune(between(0x80, 0x10FFFF)))
			}
		case 2:
			b = fmt.Appendf(b, "\x1b[%d;%d%c", r.IntN(100), r.IntN(100), "mHJKABCDhlr"[r.IntN(11)])
		case 3:
			b = fmt.Appendf(b, "\x1b]%d;title%d", r.IntN(10), r.IntN(65536))
			either("\x07", "\x1b\\")
		case 4:
			either("\x1b]", "\x9d")
			b = append(b, "52;c;"...)
			random(0, 100, 0x20, 0xFF)
			end()
		case 5, 6:
			either("\x1bP", "\x90")
			b = fmt.Appendf(b, "%d;%d", r.IntN(100), r.IntN(100))
			if kind == 5 || r.IntN(2) == 0 {
				b = append(b, "q|$p"[r.IntN(4)])
				random(0, 100, 0, 0xFF)
			}
			if kind == 5 {
				b = append(b, "\x1b\\"...)
			} else {
				end()
			}
		case 7, 8, 9:
			if kind == 8 {
				b = append(b, 0x9F)
			} else {
				b = append(b, "\x1b_"...)
			}
			b = append(b, "Gf=100,a=T;"...)
			random(0, 200, 0x20, 0x7E)
			end()
		case 10:
			random(1, 16, 0, 0xFF)
		case 11:
			random(4000, 9000, 0x20, 0x7E)
		case 12:
			b = append(b, "\x1b_Gf=100,a=T;"...)
			for range between(4000, 9000) {
				b = append(b, base64[r.IntN(64)])
			}
			b = append(b, "\x1b\\"...)
		}
	}
	return b
}

// The random numbers are others. The source skips inputs for which it logs an
// error.
//
// zig: terminal/stream.zig: stream: nextSliceUntil differential on generated streams
func TestUntilDifferential(t *testing.T) {
	r := rand.New(rand.NewPCG(0x5eed, 0))
	for range 64 {
		differential(t, generate(r))
	}
}
