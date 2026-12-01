package stream

import (
	"errors"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/parser"
)

func wantErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// Without writers that fail and allocations that fail.
//
// zig: terminal/stream.zig: stream: continuation lifecycle
func TestContinuationLifecycle(t *testing.T) {
	s, _ := newCounter(0)
	_, err := s.AppendContinuation(nil)
	wantErr(t, err, ErrContinuationDisabled)

	s, _ = newCounter(64)
	feed(s, "complete input")
	eq(t, cont(t, s), "")
	feed(s, "\x1b[")
	eq(t, cont(t, s), "\x1b[")
}

// zig: terminal/stream.zig: stream: continuation suffixes are replay safe
func TestContinuationSuffixes(t *testing.T) {
	for in, want := range map[string]string{
		"text\x1b":               "\x1b",
		"text\x1b[12;":           "\x1b[12;",
		"text\x1b[1\x07;2":       "\x1b[1;2",
		"text\x1b]2;hello":       "\x1b]2;hello",
		"text\x1b_Gabc":          "\x1b_Gabc",
		"text\x1bP+qabc":         "\x1bP+qabc",
		"text\xe0\xa0\xf0":       "\xf0",
		"text\x1b[12\x1b":        "\x1b",
		"text\x1b[12\x9d2;title": "\x1b]2;title",
		"text\x1b_Gabc\x9b1":     "\x1b[1",
	} {
		s, _ := newCounter(1024)
		feed(s, in)
		eq(t, cont(t, s), want)
	}
}

// zig: terminal/stream.zig: stream: continuation reconstructs every unfinished VT state
func TestContinuationStates(t *testing.T) {
	for in, st := range map[string]parser.State{
		"\x1b":          parser.StateEscape,
		"\x1b(":         parser.StateEscapeIntermediate,
		"\x1b[":         parser.StateCsiEntry,
		"\x1b[1":        parser.StateCsiParam,
		"\x1b[1$":       parser.StateCsiIntermediate,
		"\x1b[:":        parser.StateCsiIgnore,
		"\x1bP":         parser.StateDcsEntry,
		"\x1bP1":        parser.StateDcsParam,
		"\x1bP1$":       parser.StateDcsIntermediate,
		"\x1bP1q":       parser.StateDcsPassthrough,
		"\x1bP:":        parser.StateDcsIgnore,
		"\x1b]2;title":  parser.StateOscString,
		"\x1b_Gpayload": parser.StateSosPmApcString,
	} {
		s, _ := newCounter(1024)
		feed(s, in)
		eq(t, s.parser.State(), st)
		s2, c := newCounter(1024)
		feed(s2, cont(t, s))
		eq(t, c.committed(), 0)
		eq(t, s2.parser.State(), st)
		eq(t, s2.utf8, s.utf8)
	}

	s, _ := newCounter(4)
	s.Next(0xF0)
	eq(t, s.parser.State(), parser.StateGround)
	eq(t, s.utf8.Pending(), true)
	eq(t, cont(t, s), "\xf0")
}

// zig: terminal/stream.zig: stream: continuation is chunking-independent and idempotent
func TestContinuationChunks(t *testing.T) {
	in := "committed\x1b[1\x07;2"
	bulk, bc := newCounter(1024)
	feed(bulk, in)
	scalar, _ := newCounter(1024)
	for _, c := range []byte(in) {
		scalar.Next(c)
	}
	eq(t, cont(t, bulk), cont(t, scalar))

	s, c := newCounter(1024)
	feed(s, cont(t, bulk))
	eq(t, c.committed(), 0)
	eq(t, cont(t, s), cont(t, bulk))

	bc.log = nil
	feed(bulk, "mZ")
	s.Next('m')
	s.Next('Z')
	eq(t, c.committed(), bc.committed())
}

// zig: terminal/stream.zig: stream: continuation rebuilds APC handler input
func TestContinuationAPC(t *testing.T) {
	a, ac := newCounter(1024)
	feed(a, "committed\x1b_Gabc")
	b, bc := newCounter(1024)
	feed(b, cont(t, a))
	eq(t, bc.committed(), 0)
	eq(t, bc.apcActive(), true)
	eq(t, string(bc.apc()), string(ac.apc()))

	ac.log, bc.log = nil, nil
	feed(a, "\x1b\\")
	feed(b, "\x1b\\")
	eq(t, ac.committed(), bc.committed())
	eq(t, ac.apcActive(), false)
	eq(t, bc.apcActive(), false)
}

// zig: terminal/stream.zig: stream: continuation cap and recovery
func TestContinuationCap(t *testing.T) {
	s, _ := newCounter(4)
	feed(s, "committed text\x1b[1")
	eq(t, cont(t, s), "\x1b[1")

	s, _ = newCounter(4)
	feed(s, "\x1b[123")
	_, err := s.AppendContinuation(nil)
	wantErr(t, err, ErrContinuationUnavailable)
	feed(s, "mtext\x1b[")
	eq(t, cont(t, s), "\x1b[")

	feed(s, "\x1b[123")
	_, err = s.AppendContinuation(nil)
	wantErr(t, err, ErrContinuationUnavailable)
	feed(s, "\x1b]0;")
	eq(t, cont(t, s), "\x1b]0;")
}

// zig: terminal/stream.zig: stream: continuation spans multiple bulk feeds
func TestContinuationFeeds(t *testing.T) {
	s, _ := newCounter(1024)
	feed(s, "text\x1b_Gab")
	feed(s, "cd")
	feed(s, "ef")
	eq(t, cont(t, s), "\x1b_Gabcdef")

	s, _ = newCounter(1024)
	feed(s, "text\xf0")
	feed(s, "\x9f")
	eq(t, cont(t, s), "\xf0\x9f")
	feed(s, "\x98\x84 done \x1b[38;5")
	eq(t, cont(t, s), "\x1b[38;5")
}

// zig: terminal/stream.zig: stream: continuation exact cap and large unfinished string
func TestContinuationExactCap(t *testing.T) {
	s, _ := newCounter(5)
	feed(s, "\x1b[123")
	eq(t, cont(t, s), "\x1b[123")

	in := "\x1b_G" + strings.Repeat("A", 12*1024-3)
	s, _ = newCounter(len(in))
	feed(s, in)
	eq(t, cont(t, s), in)
}

// zig: terminal/stream.zig: stream: continuation every-byte cuts preserve future behavior
func TestContinuationCuts(t *testing.T) {
	for _, in := range []string{
		"plain \xF0\x9F\x98\x84 utf8",
		"bad \xE0\xA0\xF0\x9F\x98\x84 utf8",
		"\x1b[1\x07;2mstyled\x1b[0m",
		"\x1b]2;window title\x1b\\text",
		"\x1bP$qm\x1b\\text",
		"\x1b_Ga=q;payload\x1b\\text",
		"\x1b_25a1;s\x1b\\text",
		"\x1b]2;first\x1b\\\x1b_Gsecond",
		"\x1b[12\x9D2;title\x1b\\text",
		"\x1b[12\x18text\x1b[1\x1Atext",
	} {
		for cut := range len(in) + 1 {
			a, ac := newCounter(64 * 1024)
			feed(a, in[:cut])
			c := cont(t, a)
			b, bc := newCounter(64 * 1024)
			feed(b, c)
			eq(t, bc.committed(), 0)
			eq(t, bc.apcActive(), ac.apcActive())
			eq(t, bc.dcsActive(), ac.dcsActive())
			if ac.apcActive() {
				eq(t, string(bc.apc()), string(ac.apc()))
			}
			eq(t, cont(t, b), c)

			ac.log, bc.log = nil, nil
			feed(a, in[cut:])
			partition := uint64(cut + len(in) + 1)
			for i := cut; i < len(in); {
				partition = partition*1664525 + 1013904223
				n := min(1+int(partition%7), len(in)-i)
				feed(b, in[i:i+n])
				i += n
			}
			eq(t, bc.committed(), ac.committed())
			eq(t, bc.apcActive(), ac.apcActive())
			eq(t, bc.dcsActive(), ac.dcsActive())
			eq(t, cont(t, b), cont(t, a))
		}
	}
}

// zig: terminal/stream_continuation.zig: boundary scanner classifies effects and ground
func TestScanner(t *testing.T) {
	s := newScanner()
	eq(t, s.ground(), true)
	eq(t, s.next('A'), committed)
	eq(t, s.ground(), true)
	eq(t, s.next(0x1B), uncommitted)
	eq(t, s.ground(), false)
	eq(t, s.next('['), uncommitted)
	eq(t, s.next('1'), uncommitted)
	eq(t, s.next(0x07), omittable)
	eq(t, s.ground(), false)
	eq(t, s.next('m'), committed)
	eq(t, s.ground(), true)
}

// zig: terminal/stream_continuation.zig: boundary scanner preserves unfinished builder actions
func TestScannerStrings(t *testing.T) {
	for _, in := range []string{"\x1b_G", "\x1bPqx"} {
		s := newScanner()
		for _, c := range []byte(in) {
			eq(t, s.next(c), uncommitted)
		}
		eq(t, s.next(0x1B), committed)
	}
}

// zig: terminal/stream_continuation.zig: boundary scanner handles UTF-8 and malformed retries
func TestScannerUTF8(t *testing.T) {
	s := newScanner()
	eq(t, s.next(0xF0), uncommitted)
	eq(t, s.ground(), false)
	eq(t, s.next(0x9F), uncommitted)
	eq(t, s.next(0x98), uncommitted)
	eq(t, s.next(0x84), committed)
	eq(t, s.ground(), true)

	s = newScanner()
	eq(t, s.next(0xE0), uncommitted)
	eq(t, s.next(0xA0), uncommitted)
	eq(t, s.next(0xF0) != uncommitted, true)
	eq(t, s.ground(), false)
}

func vtStart(in string) int   { return replayStart(PendingVT, []byte(in)) }
func utf8Start(in string) int { return replayStart(PendingUTF8, []byte(in)) }

// zig: terminal/stream_continuation.zig: findVTReplayStart finds the latest ESC across vector boundaries
func TestVTStart(t *testing.T) {
	eq(t, vtStart(""), -1)
	eq(t, vtStart("no escapes here"), -1)
	eq(t, vtStart("\x1b"), 0)
	eq(t, vtStart("\x1b[1m\x20\x1b[2"), 5)
	const n = 193
	eq(t, vtStart(strings.Repeat("a", n)), -1)
	for i := range n {
		rest := strings.Repeat("a", n-i-1)
		eq(t, vtStart(strings.Repeat("a", i)+"\x1b"+rest), i)
		if i > 0 {
			eq(t, vtStart(strings.Repeat("a", i-1)+"\x1b\x1b"+rest), i)
		}
	}
}

// zig: terminal/stream_continuation.zig: findUtf8ReplayStart finds the pending lead byte
func TestUTF8Start(t *testing.T) {
	eq(t, utf8Start(""), -1)
	eq(t, utf8Start("text\xF0"), 4)
	eq(t, utf8Start("text\xF0\x9F"), 4)
	eq(t, utf8Start("text\xF0\x9F\x98"), 4)
	eq(t, utf8Start("\xE0\xA0"), 0)
	eq(t, utf8Start("\xE0\xA0\xF0"), 2)
	eq(t, utf8Start("\x9F"), -1)
	eq(t, utf8Start("\x9F\x98"), -1)
}

func feedVT(tr *Tracker, in string) { tr.Feed(PendingVT, []byte(in)) }

// zig: terminal/stream_continuation.zig: tracker retains and normalizes replay-safe bytes
func TestTracker(t *testing.T) {
	tr := NewTracker(64)
	feedVT(tr, "committed\x1b[1\x07")
	feedVT(tr, ";2")
	eq(t, tr.Broken(), false)
	eq(t, string(tr.Append(nil)), "\x1b[1;2")

	feedVT(tr, "committed\x1b]0;t")
	eq(t, string(tr.Append(nil)), "\x1b]0;t")

	tr.Feed(PendingUTF8, []byte("committed\xF0"))
	tr.Feed(PendingUTF8, []byte("\x9F"))
	eq(t, string(tr.Append(nil)), "\xF0\x9F")
}

// zig: terminal/stream_continuation.zig: tracker restarts at a C1 introducer that aborts a string
func TestTrackerC1(t *testing.T) {
	tr := NewTracker(64)
	for in, want := range map[string]string{
		"\x1b_hello\x9b":    "\x1b[",
		"\x1b_hello\x9b1;2": "\x1b[1;2",
		"\x1b_hello\x90q":   "\x1bPq",
		"\x1b_hello\x9d2;t": "\x1b]2;t",
		"\x1b[1\x9fx":       "\x1b_x",
		"\x1b[1\x9b2":       "\x1b[2",
		"\x1b\x98":          "\x1bX",
		"\x1b[1\x9e":        "\x1b^",
		"\x1b]2;\x9b":       "\x1b]2;\x9b",
		"\x1bPq\x9b":        "\x1bPq\x9b",
		"\x1b_a\x9fb":       "\x1b_a\x9fb",
	} {
		tr.Reset()
		feedVT(tr, in)
		b := tr.Append(nil)
		eq(t, string(b), want)
		wantErr(t, ValidateContinuation(b), nil)
	}

	tr.Reset()
	feedVT(tr, "\x1b_hello")
	feedVT(tr, "\x9b")
	feedVT(tr, "3")
	eq(t, string(tr.Append(nil)), "\x1b[3")
}

func valid(t *testing.T, in string, want error) {
	t.Helper()
	wantErr(t, ValidateContinuation([]byte(in)), want)
}

// zig: terminal/stream_continuation.zig: validate matches its documented examples
func TestValidate(t *testing.T) {
	valid(t, "", nil)
	valid(t, "\x1b[31", nil)
	valid(t, "\x1b[31m", ErrNoPendingState)
	valid(t, "A\x1b[31", ErrNonCanonicalContinuation)
	valid(t, "\x1b_G\x9b1", ErrNonCanonicalContinuation)
	valid(t, "\x1b[3\x071", ErrReplayWouldCommit)
}

// zig: terminal/stream_continuation.zig: validate rejects C1 introducers as non-canonical
func TestValidateC1(t *testing.T) {
	valid(t, "\x9b", ErrNoPendingState)
	valid(t, "\x1b_hello\x9b", ErrNonCanonicalContinuation)
	valid(t, "\x1b[1\x9b2", ErrNonCanonicalContinuation)
	valid(t, "\x1b]2;\x9b", nil)
	valid(t, "\x1bPq\x9b", nil)
}

// zig: terminal/stream_continuation.zig: tracker cap, reset, and broken recovery
func TestTrackerCap(t *testing.T) {
	tr := NewTracker(4)
	feedVT(tr, "\x1b[123")
	eq(t, tr.Broken(), true)
	feedVT(tr, "4")
	eq(t, tr.Broken(), true)
	eq(t, len(tr.bytes), 0)

	tr.Reset()
	feedVT(tr, "\x1b[1")
	feedVT(tr, "23")
	eq(t, tr.Broken(), true)

	feedVT(tr, "\x1b[")
	eq(t, tr.Broken(), false)
	eq(t, string(tr.Append(nil)), "\x1b[")

	feedVT(tr, "\x1b[123")
	eq(t, tr.Broken(), true)
	tr.Reset()
	eq(t, tr.Broken(), false)
	eq(t, string(tr.Append(nil)), "")
}
