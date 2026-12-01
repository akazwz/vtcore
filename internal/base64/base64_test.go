package base64

import (
	stdbase64 "encoding/base64"
	"math/rand/v2"
	"strings"
	"testing"
)

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// bad is a result for an error.
const bad = "\x00error"

func res(b []byte, err error) string {
	if err != nil {
		return bad
	}
	return string(b)
}

func decode(in string) string { return res(Append(nil, in)) }

func strict(in string, unpadded bool) string { return res(AppendStrict(nil, in, unpadded)) }

// zig: simd/base64.zig: base64 maxLen
func TestMaxLen(t *testing.T) { eq(t, MaxLen("aGVsbG8gd29ybGQ="), 11) }

// zig: simd/base64.zig: base64 empty input
func TestEmpty(t *testing.T) {
	eq(t, MaxLen(""), 0)
	eq(t, decode(""), "")
}

// zig: simd/base64.zig: base64 decode
func TestDecode(t *testing.T) { eq(t, decode("aGVsbG8gd29ybGQ="), "hello world") }

// zig: simd/base64.zig: base64 strict decode valid
func TestStrict(t *testing.T) {
	for in, want := range map[string]string{
		"":                 "",
		"aGVsbG8gd29ybGQ=": "hello world",
		"bGlnaHQgdw==":     "light w",
		"Zm9vYmFy":         "foobar",
		"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/": "\x00\x10\x83\x10\x51\x87\x20\x92\x8b\x30\xd3\x8f\x41\x14\x93\x51\x55\x97\x61\x96\x9b\x71\xd7\x9f\x82\x18\xa3\x92\x59\xa7\xa2\x9a\xab\xb2\xdb\xaf\xc3\x1c\xb3\xd3\x5d\xb7\xe3\x9e\xbb\xf3\xdf\xbf",
	} {
		eq(t, strict(in, false), want)
		eq(t, strict(in, true), want)
	}
}

// zig: simd/base64.zig: base64 strict decode invalid
func TestStrictInvalid(t *testing.T) {
	for _, in := range []string{
		"bGlnaHQgdw=", "bGln!!Qgdw==", "bGlnaHQgdw==\n", "\nbGlnaHQgdw==", "bGlnaHQg dw==",
		"!!!!", "=", "==", "A===", "AB=C", "Zm9v YmFy",
	} {
		eq(t, strict(in, false), bad)
		eq(t, strict(in, true), bad)
	}
	eq(t, strict("bGlnaHQgdw", false), bad)
	eq(t, strict("bGlnaHQgdw", true), "light w")
	eq(t, strict("bGl", false), bad)
	eq(t, strict("bGl", true), "li")
	eq(t, strict("bGlna", true), bad)
}

// feed feeds chunks and returns their results.
func feed(t *testing.T, d *Decoder, in, want string) {
	t.Helper()
	eq(t, res(d.Feed(nil, []byte(in))), want)
}

func finish(t *testing.T, d *Decoder, want error) {
	t.Helper()
	eq(t, d.Finish(), want)
}

// zig: simd/base64.zig: base64 streaming decode chunk boundaries
func TestDecoderChunks(t *testing.T) {
	in, want := []byte("c29tZSBsb25nZXIgZGF0YSB3aXRoIHBhZGRpbmc+Pz8="), "some longer data with padding>??"
	for i := range len(in) + 1 {
		var d Decoder
		out, err := d.Feed(nil, in[:i])
		eq(t, err, nil)
		out, err = d.Feed(out, in[i:])
		eq(t, err, nil)
		finish(t, &d, nil)
		eq(t, string(out), want)
	}
	var d Decoder
	var out []byte
	for i := range in {
		var err error
		out, err = d.Feed(out, in[i:i+1])
		eq(t, err, nil)
	}
	finish(t, &d, nil)
	eq(t, string(out), want)
}

// zig: simd/base64.zig: base64 streaming decode unpadded finish
func TestDecoderUnpadded(t *testing.T) {
	var d Decoder
	feed(t, &d, "ZHJhZ2dlZCBmcm9tIGtpdHRl", "dragged from kitte")
	feed(t, &d, "bgo", "")
	eq(t, res(d.FinishUnpadded(nil)), "n\n")

	feed(t, &d, "aG", "")
	eq(t, res(d.FinishUnpadded(nil)), "h")

	feed(t, &d, "Z29vZA==", "good")
	eq(t, res(d.FinishUnpadded(nil)), "")

	feed(t, &d, "aGVsb", "hel")
	eq(t, res(d.FinishUnpadded(nil)), bad)
	feed(t, &d, "aGk=", "hi")

	feed(t, &d, "aG=", "")
	eq(t, res(d.FinishUnpadded(nil)), bad)
}

// zig: simd/base64.zig: base64 streaming decode invalid
func TestDecoderInvalid(t *testing.T) {
	for _, in := range []string{"!!!!", "SGVs!!!bG8=", "\nc29tZSBkYXRh", "Z29vZA==SGVsbG8=", "YQ=X", "=AAA"} {
		var d Decoder
		feed(t, &d, in, bad)
	}

	var d Decoder
	feed(t, &d, "Z29vZA=", "goo")
	feed(t, &d, "=SGVs", bad)

	d = Decoder{}
	feed(t, &d, "Z29vZA==", "good")
	feed(t, &d, "SGVsbG8=", "Hello")
	finish(t, &d, nil)

	feed(t, &d, "Z29vZA=", "goo")
	feed(t, &d, "=", "d")
	feed(t, &d, "bW9yZQ==", "more")
	finish(t, &d, nil)

	feed(t, &d, "SGVsbG8", "Hel")
	finish(t, &d, ErrInvalid)
	feed(t, &d, "SGVsbG8", "Hel")
	feed(t, &d, "=", "lo")
	finish(t, &d, nil)
}

// The rest is not from Ghostty.

// TestLoose has what simdutf does by default.
func TestLoose(t *testing.T) {
	for in, want := range map[string]string{
		" AAAA": "\x00\x00\x00", "AA AA": "\x00\x00\x00", "QUFBQQ": "AAAA", "QUFBQQ==": "AAAA", "QUFBQUE": "AAAAA", "QUFBQUE=": "AAAAA",
		"QU FB\tQU\nFB\r\f": "AAAAAA", "QUFBQQ= =": "AAAA", "QUFBQQ =\t=\n": "AAAA", " \n": "",
		// The bits that are left can be anything.
		"QUFBQR": "AAAA", "QUFBQUF": "AAAAA",
		// Incomplete padding.
		"QUFBQQ=": bad, "QUFBQUE==": bad, "QUFB=": bad, "QUFB==": bad, "QUFBQQ===": bad,
		"=": bad, "==": bad, " = ": bad,
		"Q": bad, "QUFBQ": bad, "Q===": bad, "Q=": bad,
		"QU=FB": bad, "QUFB-_": bad, "QU\x00FB": bad, "QUF\x0bB": bad, "QUF\xffB": bad, "QUFBQ*": bad,
	} {
		if got := decode(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
		if got := res(Append(nil, []byte(in))); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestMaxLens(t *testing.T) {
	for in, want := range map[string]int{"A": 0, "AB": 1, "ABC": 2, "ABCD": 3, "AB==": 1, "ABC=": 2, "=": 0, "==": 0, "===": 0, "ABCDE": 3, "A===": 1} {
		eq(t, MaxLen(in), want)
	}
}

func TestAppendKeeps(t *testing.T) {
	eq(t, res(Append([]byte("x"), "QUFB")), "xAAA")
	eq(t, res(AppendStrict([]byte("x"), "QUFB", false)), "xAAA")
	var d Decoder
	eq(t, res(d.Feed([]byte("x"), []byte("QUFBQ"))), "xAAA")
	eq(t, res(d.Feed([]byte("y"), []byte("UFBQUFB"))), "yAAAAAA")
	b, err := AppendStrict([]byte("x"), "QUF!", false)
	eq(t, string(b), "x")
	eq(t, err, ErrInvalid)
}

func TestRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for n := range 300 {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(r.Uint32())
		}
		in := stdbase64.StdEncoding.EncodeToString(b)
		eq(t, decode(in), string(b))
		eq(t, strict(in, false), string(b))
		raw := strings.TrimRight(in, "=")
		eq(t, decode(raw), string(b))
		eq(t, strict(raw, true), string(b))
		if MaxLen(in) != n {
			t.Fatal(n)
		}
		// White space anywhere.
		i := r.IntN(len(in) + 1)
		ws := in[:i] + " \n" + in[i:]
		eq(t, decode(ws), string(b))
		eq(t, strict(ws, true), bad)

		var d Decoder
		var out []byte
		for rest := []byte(in); len(rest) > 0; {
			k := min(1+r.IntN(9), len(rest))
			var err error
			out, err = d.Feed(out, rest[:k])
			eq(t, err, nil)
			rest = rest[k:]
		}
		finish(t, &d, nil)
		eq(t, string(out), string(b))
	}
}

func TestPartial(t *testing.T) {
	for _, in := range []string{"A=", "=", "AB=C", "Z29vZA==S", "YWI=S"} {
		var d Decoder
		feed(t, &d, in, bad)
	}
	var d Decoder
	feed(t, &d, "AB", "")
	feed(t, &d, " ", bad)
	feed(t, &d, "=", "")
	feed(t, &d, "", "")
	feed(t, &d, "=", "\x00")
	finish(t, &d, nil)
	// Padding in a group from two chunks, with more after it.
	feed(t, &d, "QUFBQQ", "AAA")
	feed(t, &d, "==Q", bad)
}
