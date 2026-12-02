// Ported from Ghostty src/terminal/snapshot/hyperlink.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"errors"
	"io"
	"math"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
)

// zig: terminal/snapshot/hyperlink.zig: golden implicit encoding
func TestHyperlinkGoldenImplicitEncoding(t *testing.T) {
	golden := mustLoadFixture(t, "hyperlink-implicit-v1.hex")
	val := page.Hyperlink{
		Explicit: false,
		Implicit: 0x01020304,
		URI:      "uri",
	}

	var buf bytes.Buffer
	if err := encodeHyperlink(val, &buf); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "hyperlink-implicit-v1.hex", golden, buf.Bytes())

	got, err := decodeHyperlink(bytes.NewReader(golden))
	if err != nil {
		t.Fatal(err)
	}
	if got != val {
		t.Fatalf("decoded = %+v, want %+v", got, val)
	}
}

// zig: terminal/snapshot/hyperlink.zig: golden explicit encoding
func TestHyperlinkGoldenExplicitEncoding(t *testing.T) {
	golden := mustLoadFixture(t, "hyperlink-explicit-v1.hex")
	val := page.Hyperlink{
		Explicit: true,
		ID:       "id",
		URI:      "uri",
	}

	var buf bytes.Buffer
	if err := encodeHyperlink(val, &buf); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "hyperlink-explicit-v1.hex", golden, buf.Bytes())

	got, err := decodeHyperlink(bytes.NewReader(golden))
	if err != nil {
		t.Fatal(err)
	}
	if got != val {
		t.Fatalf("decoded = %+v, want %+v", got, val)
	}
}

// zig: terminal/snapshot/hyperlink.zig: encode rejects invalid strings before writing
func TestHyperlinkEncodeRejectsInvalidStringsBeforeWriting(t *testing.T) {
	cases := []struct {
		val  page.Hyperlink
		want error
	}{
		{page.Hyperlink{Implicit: 1, URI: ""}, ErrInvalidURI},
		{page.Hyperlink{Explicit: true, ID: "", URI: "uri"}, ErrInvalidExplicitID},
		{page.Hyperlink{Explicit: true, ID: "id", URI: ""}, ErrInvalidURI},
	}

	for _, tc := range cases {
		var buf bytes.Buffer
		if err := encodeHyperlink(tc.val, &buf); !errors.Is(err, tc.want) {
			t.Fatalf("encode(%+v) err = %v, want %v", tc.val, err, tc.want)
		}
		if buf.Len() != 0 {
			t.Fatalf("encode(%+v) wrote %d bytes before failing", tc.val, buf.Len())
		}
	}
}

// zig: terminal/snapshot/hyperlink.zig: decode rejects empty strings
func TestHyperlinkDecodeRejectsEmptyStrings(t *testing.T) {
	cases := []struct {
		raw  string
		want error
	}{
		{"\x01\x04\x03\x02\x01\x00\x00\x00\x00", ErrInvalidURI},
		{"\x02\x00\x00\x00\x00", ErrInvalidExplicitID},
		{"\x02\x02\x00\x00\x00id\x00\x00\x00\x00", ErrInvalidURI},
	}

	for _, tc := range cases {
		if _, err := decodeHyperlink(bytes.NewReader([]byte(tc.raw))); !errors.Is(err, tc.want) {
			t.Fatalf("decode(%q) err = %v, want %v", tc.raw, err, tc.want)
		}
	}
}

// zig: terminal/snapshot/hyperlink.zig: decodePage ignores empty strings
func TestHyperlinkDecodePageIgnoresEmptyStrings(t *testing.T) {
	fixtures := []string{
		"\x01\x04\x03\x02\x01\x00\x00\x00\x00",
		"\x02\x00\x00\x00\x00\x03\x00\x00\x00uri",
		"\x02\x02\x00\x00\x00id\x00\x00\x00\x00",
	}

	for _, raw := range fixtures {
		cap := page.NewCapacity(1, 1)
		cap.HyperlinkBytes = 512
		cap.StringBytes = 32
		pg := page.New(cap)

		r := bytes.NewReader([]byte(raw))
		id, err := decodePageHyperlink(pg, r)
		if err != nil {
			t.Fatalf("decodePage(%q) err = %v", raw, err)
		}
		if id != 0 {
			t.Fatalf("decodePage(%q) id = %d, want 0", raw, id)
		}
		if pg.Hyperlinks.Count() != 0 {
			t.Fatalf("decodePage(%q) count = %d, want 0", raw, pg.Hyperlinks.Count())
		}
		if _, err := readByte(r); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("decodePage(%q) left unread bytes: err = %v", raw, err)
		}
	}
}

// zig: terminal/snapshot/hyperlink.zig: decode rejects invalid kinds
func TestHyperlinkDecodeRejectsInvalidKinds(t *testing.T) {
	for _, kind := range []byte{0, 3, math.MaxUint8} {
		if _, err := decodeHyperlink(bytes.NewReader([]byte{kind})); !errors.Is(err, ErrInvalidHyperlinkKind) {
			t.Fatalf("kind %d err = %v, want ErrInvalidHyperlinkKind", kind, err)
		}
	}
}

// zig: terminal/snapshot/hyperlink.zig: reject every truncation
func TestHyperlinkRejectEveryTruncation(t *testing.T) {
	fixtures := [][]byte{
		mustLoadFixture(t, "hyperlink-implicit-v1.hex"),
		mustLoadFixture(t, "hyperlink-explicit-v1.hex"),
	}
	for fi, raw := range fixtures {
		for l := range len(raw) {
			if _, err := decodeHyperlink(bytes.NewReader(raw[:l])); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("fixture %d len=%d err = %v, want io.ErrUnexpectedEOF", fi, l, err)
			}
		}
	}
}
