package osc

import (
	"strings"
	"testing"
)

// The tests in this file are not from Ghostty. They cover behavior of the
// source that its own tests do not.

// Bits after the last whole byte must be zero, in both encodings.
func TestProgramStatusTrailingBits(t *testing.T) {
	for _, body := range []string{"UGxhbh", "UGxhbh=="} {
		p := NewParser()
		feed(p, "7501;state=done:msg="+body)
		wantNil(t, p.End(0x1B))
	}
}

func TestKittyColorLimit(t *testing.T) {
	// The limit is checked before each key, so it can be reached but not
	// followed by anything.
	body := strings.TrimSuffix(strings.Repeat("1=;", maxKittyColorKeys*2), ";")
	p := NewParser()
	feed(p, "21;"+body)
	eq(t, len(as[KittyColor](t, p.End(0x1B)).Requests), maxKittyColorKeys*2)

	p.Reset()
	feed(p, "21;"+body+";")
	wantNil(t, p.End(0x1B))
}

func TestHyperlinkLeadingColon(t *testing.T) {
	p := NewParser()
	feed(p, "8;:id=foo;http://example.com")
	eq(t, as[HyperlinkStart](t, p.End(0x1B)), HyperlinkStart{URI: "http://example.com"})
}

// A large command must not keep its memory, and must not affect the next one.
func TestResetReleasesLargeBuffer(t *testing.T) {
	p := NewParser()
	feed(p, "52;c;"+strings.Repeat("a", 4*keepBuf))
	eq(t, len(as[ClipboardContents](t, p.End(0x07)).Data), 4*keepBuf)
	p.Reset()
	eq(t, cap(p.buf) <= keepBuf, true)
	feed(p, "2;title")
	eq(t, as[ChangeWindowTitle](t, p.End(0x07)), "title")
}

// Commands must not refer to the parser's buffer.
func TestCommandOutlivesParser(t *testing.T) {
	p := NewParser()
	feed(p, "2;first")
	first := as[ChangeWindowTitle](t, p.End(0x07))
	p.Reset()
	feed(p, "2;other")
	p.End(0x07)
	eq(t, first, "first")
}
