package snapshot

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/page"
)

func TestRecordTagKnownBounds(t *testing.T) {
	if RecordTag(0).Known() {
		t.Fatal("tag 0 unexpectedly known")
	}
	for tag := TagTerminal; tag <= TagKittyImagePagePlacements; tag++ {
		if !tag.Known() {
			t.Fatalf("tag %d expected known", tag)
		}
		if name, ok := tag.tagName(); !ok || name == "" {
			t.Fatalf("tag %d missing tagName", tag)
		}
	}
	if (TagKittyImagePagePlacements + 1).Known() {
		t.Fatalf("tag %d unexpectedly known", TagKittyImagePagePlacements+1)
	}
}

func TestContinuationEmptyPayloadValidatesCRC(t *testing.T) {
	ground := mustLoadFixture(t, "continuation-ground-v1.hex")
	corrupt := append([]byte(nil), ground...)
	corrupt[RecordHeaderLen-1] ^= 1

	src := bytes.NewReader(corrupt)
	hdr, err := nextHeader(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeContinuation(src, hdr, 0); !errors.Is(err, ErrInvalidChecksum) {
		t.Fatalf("empty continuation bad crc err = %v, want ErrInvalidChecksum", err)
	}
}

func TestStyleRejectsAllColorPaddingBytes(t *testing.T) {
	// ColorNone bytes 1, 2, 3 must all be zero.
	for _, b := range []int{1, 2, 3} {
		var raw [styleEncodedLen]byte
		raw[b] = 1
		if _, err := decodeStyle(bytes.NewReader(raw[:])); !errors.Is(err, ErrInvalidColor) {
			t.Fatalf("none byte %d err = %v, want ErrInvalidColor", b, err)
		}
	}
	// ColorPalette bytes 2, 3 must both be zero.
	for _, b := range []int{2, 3} {
		var raw [styleEncodedLen]byte
		raw[0] = styleColorPalette
		raw[b] = 1
		if _, err := decodeStyle(bytes.NewReader(raw[:])); !errors.Is(err, ErrInvalidColor) {
			t.Fatalf("palette byte %d err = %v, want ErrInvalidColor", b, err)
		}
	}
}

func TestHyperlinkDecodePageCapacityOverflowPreservesStreamAlignment(t *testing.T) {
	const sentinel byte = 0xAB

	newSmallPage := func() *page.Page {
		c := page.NewCapacity(1, 1)
		c.HyperlinkBytes = 192
		c.StringBytes = 32
		return page.New(c)
	}

	// Implicit URI larger than StringBytes must be discarded cleanly.
	{
		pg := newSmallPage()
		var buf bytes.Buffer
		if err := encodeHyperlink(page.Hyperlink{Implicit: 9, URI: strings.Repeat("u", 64)}, &buf); err != nil {
			t.Fatal(err)
		}
		buf.WriteByte(sentinel)

		r := bytes.NewReader(buf.Bytes())
		id, err := decodePageHyperlink(pg, r)
		if err != nil || id != 0 {
			t.Fatalf("implicit overflow = (%d, %v), want (0, nil)", id, err)
		}
		next, err := readByte(r)
		if err != nil || next != sentinel {
			t.Fatalf("implicit overflow next = (%#x, %v), want %#x", next, err, sentinel)
		}
	}

	// Explicit ID larger than StringBytes must discard both ID and URI cleanly.
	{
		pg := newSmallPage()
		var buf bytes.Buffer
		if err := encodeHyperlink(page.Hyperlink{Explicit: true, ID: strings.Repeat("i", 64), URI: "ok"}, &buf); err != nil {
			t.Fatal(err)
		}
		buf.WriteByte(sentinel)

		r := bytes.NewReader(buf.Bytes())
		id, err := decodePageHyperlink(pg, r)
		if err != nil || id != 0 {
			t.Fatalf("explicit id overflow = (%d, %v), want (0, nil)", id, err)
		}
		next, err := readByte(r)
		if err != nil || next != sentinel {
			t.Fatalf("explicit id overflow next = (%#x, %v), want %#x", next, err, sentinel)
		}
	}

	// Explicit URI larger than StringBytes must discard URI cleanly without leaking ID.
	{
		pg := newSmallPage()
		var buf bytes.Buffer
		if err := encodeHyperlink(page.Hyperlink{Explicit: true, ID: "id", URI: strings.Repeat("u", 64)}, &buf); err != nil {
			t.Fatal(err)
		}
		buf.WriteByte(sentinel)

		r := bytes.NewReader(buf.Bytes())
		id, err := decodePageHyperlink(pg, r)
		if err != nil || id != 0 {
			t.Fatalf("explicit uri overflow = (%d, %v), want (0, nil)", id, err)
		}
		next, err := readByte(r)
		if err != nil || next != sentinel {
			t.Fatalf("explicit uri overflow next = (%#x, %v), want %#x", next, err, sentinel)
		}
		if pg.Hyperlinks.Count() != 0 {
			t.Fatalf("page hyperlink count = %d, want 0", pg.Hyperlinks.Count())
		}
	}

	// Truncated oversized entry must still report io.ErrUnexpectedEOF.
	{
		pg := newSmallPage()
		var buf bytes.Buffer
		_ = writeByte(&buf, hyperlinkKindImplicit)
		_ = writeU32(&buf, 1)
		_ = writeU32(&buf, 1000)
		buf.WriteString("short")

		if _, err := decodePageHyperlink(pg, bytes.NewReader(buf.Bytes())); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("truncated overflow err = %v, want io.ErrUnexpectedEOF", err)
		}
	}
}
