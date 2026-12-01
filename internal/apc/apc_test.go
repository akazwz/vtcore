package apc

import (
	"slices"
	"testing"

	"github.com/akazwz/vtcore/internal/apc/glyph"
)

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// feed returns the command of input by bytes, and checks that it is the same at
// once and in parts.
func feed(t *testing.T, h *Handler, in string) Command {
	t.Helper()
	h.Start()
	for _, c := range []byte(in) {
		h.Put([]byte{c})
	}
	cmd := h.End()
	for i := range len(in) + 1 {
		h.Start()
		h.Put([]byte(in[:i]))
		h.Put([]byte(in[i:]))
		if got := h.End(); !same(got, cmd) {
			t.Fatalf("%q at %d: got %v, want %v", in, i, got, cmd)
		}
	}
	return cmd
}

func same(a, b Command) bool {
	switch a := a.(type) {
	case KittyCommand:
		b, ok := b.(KittyCommand)
		return ok && a.Control == b.Control && a.Quiet == b.Quiet && slices.Equal(a.Data, b.Data)
	case Unknown:
		b, ok := b.(Unknown)
		return ok && a.Truncated == b.Truncated && slices.Equal(a.Content, b.Content)
	}
	return a == b
}

func none(t *testing.T, in string) {
	t.Helper()
	if cmd := feed(t, NewHandler(), in); cmd != nil {
		t.Fatalf("%q: %v", in, cmd)
	}
}

func isUnknown(t *testing.T, limit int, in, content string, truncated bool) {
	t.Helper()
	h := NewHandler()
	h.UnknownMaxBytes = limit
	u, ok := feed(t, h, in).(Unknown)
	eq(t, ok, true)
	eq(t, string(u.Content), content)
	eq(t, u.Truncated, truncated)
}

// zig: terminal/apc.zig: unknown APC command
func TestUnknown(t *testing.T) { none(t, "Xabcdef1234") }

// zig: terminal/apc.zig: capture unknown APC command
func TestCapture(t *testing.T) { isUnknown(t, 5, "abcd;payload", "abcd;", true) }

// zig: terminal/apc.zig: capture short unknown APC command
func TestCaptureShort(t *testing.T) {
	isUnknown(t, 16, "X", "X", false)
	isUnknown(t, 1, "XYZ", "X", true)
}

// zig: terminal/apc.zig: disabled known APC protocol is not unknown
func TestDisabledNotUnknown(t *testing.T) {
	h := NewHandler()
	h.UnknownMaxBytes = 64
	h.Disabled[Glyph] = true
	eq(t, feed(t, h, "25a1;q;cp=E0A0"), nil)
	eq(t, feed(t, h, "25a"), nil)
}

// zig: terminal/apc.zig: garbage Kitty command
func TestKittyGarbage(t *testing.T) { none(t, "Gabcdef1234") }

// zig: terminal/apc.zig: Kitty command with overflow u32
func TestKittyOverflowUint32(t *testing.T) { none(t, "Ga=p,i=10000000000") }

// zig: terminal/apc.zig: Kitty command with overflow i32
func TestKittyOverflowInt32(t *testing.T) { none(t, "Ga=p,i=1,z=-9999999999") }

// zig: terminal/apc.zig: kitty feed error deinits parser
func TestKittyError(t *testing.T) {
	h := NewHandler()
	h.Start()
	for _, c := range []byte("Ga=p,i=10000000000;") {
		h.Put([]byte{c})
	}
	eq(t, h.state, ignore)
	eq(t, h.kitty, nil)
}

// zig: terminal/apc.zig: kitty max bytes exceeded
func TestKittyLimit(t *testing.T) {
	h := NewHandler()
	h.MaxBytes[Kitty] = 4
	h.Start()
	for _, c := range []byte("Ga=t;abcd") {
		h.Put([]byte{c})
		eq(t, h.state, kitty)
	}
	h.Put([]byte("e"))
	eq(t, h.state, ignore)
}

func isKitty(t *testing.T, in string) KittyCommand {
	t.Helper()
	c, ok := feed(t, NewHandler(), in).(KittyCommand)
	eq(t, ok, true)
	return c
}

// zig: terminal/apc.zig: valid Kitty command
func TestKitty(t *testing.T) { isKitty(t, "Gf=24,s=10,v=20,hello=world") }

// zig: terminal/apc.zig: identify with unrecognized command
func TestUnrecognized(t *testing.T) { none(t, "abcd;payload") }

// zig: terminal/apc.zig: identify buffer overflow
func TestLongIdentifier(t *testing.T) { none(t, "abcde;payload") }

// zig: terminal/apc.zig: identify with no input
func TestNoInput(t *testing.T) { none(t, "") }

// zig: terminal/apc.zig: identify with unknown partial input
func TestPartial(t *testing.T) { none(t, "25a") }

// zig: terminal/apc.zig: garbage glyph command
func TestGlyphGarbage(t *testing.T) { none(t, "25a1;X") }

func isGlyph(t *testing.T, in string) {
	t.Helper()
	c, ok := feed(t, NewHandler(), in).(GlyphCommand)
	eq(t, ok, true)
	_, ok = c.Request.(glyph.Query)
	eq(t, ok, true)
}

// zig: terminal/apc.zig: valid glyph command
func TestGlyph(t *testing.T) { isGlyph(t, "25a1;q;cp=E0A0") }

// zig: terminal/apc.zig: feedSlice valid Kitty command
func TestKittySlice(t *testing.T) {
	eq(t, string(isKitty(t, "Gf=24,s=10,v=20;aGVsbG8=").Data), "hello")
}

// zig: terminal/apc.zig: feedSlice identify split across slices
func TestKittySlices(t *testing.T) {
	h := NewHandler()
	h.Start()
	for _, s := range []string{"G", "f=24,s=10,", "v=20;aGVsbG8="} {
		h.Put([]byte(s))
	}
	eq(t, string(h.End().(KittyCommand).Data), "hello")
}

// zig: terminal/apc.zig: feedSlice unknown APC command is ignored
func TestUnknownSlice(t *testing.T) {
	h := NewHandler()
	h.Start()
	h.Put([]byte("Xabcdef1234"))
	eq(t, h.state, ignore)
	h.Put([]byte("more data that is dropped"))
	eq(t, h.End(), nil)
}

// zig: terminal/apc.zig: feedSlice valid glyph command
func TestGlyphSlice(t *testing.T) {
	h := NewHandler()
	h.Start()
	h.Put([]byte("25a1;q;cp=E0A0"))
	_, ok := h.End().(GlyphCommand)
	eq(t, ok, true)
}

// zig: terminal/apc.zig: feedSlice kitty max bytes exceeded
func TestKittySliceLimit(t *testing.T) {
	h := NewHandler()
	h.MaxBytes[Kitty] = 4
	h.Start()
	h.Put([]byte("Ga=t;abcd"))
	eq(t, h.state, kitty)
	h.Put([]byte("e"))
	eq(t, h.state, ignore)
}

// zig: terminal/apc.zig: disabled glyph command is ignored
func TestDisabled(t *testing.T) {
	h := NewHandler()
	h.Disabled[Glyph] = true
	eq(t, feed(t, h, "25a1;q;cp=e0a0"), nil)
}

// The rest is not from Ghostty.

func TestCaptureIdentifiers(t *testing.T) {
	isUnknown(t, 64, "25a;x", "25a;x", false)
	isUnknown(t, 64, "25a12;x", "25a12;x", false)
	isUnknown(t, 64, ";x", ";x", false)
	isUnknown(t, 64, "gx", "gx", false)
	isUnknown(t, 64, "2G", "2G", false)
	isUnknown(t, 3, "25b;x", "25b", true)
	isUnknown(t, 3, "25b", "25b", false)
	isUnknown(t, 2, "25b", "25", true)
}

func TestCaptureNot(t *testing.T) {
	for _, in := range []string{"", "25", "25a1", "25a1;X", "Gabc", "G"} {
		h := NewHandler()
		h.UnknownMaxBytes = 64
		eq(t, feed(t, h, in), nil)
	}
	h := NewHandler()
	h.UnknownMaxBytes = 64
	h.Disabled[Kitty] = true
	eq(t, feed(t, h, "Gf=24,s=10,v=20"), nil)
}

func TestLimits(t *testing.T) {
	eq(t, DefaultMaxBytes[Kitty], 68157440)
	eq(t, DefaultMaxBytes[Glyph], 1048576)
	h := NewHandler()
	h.MaxBytes[Glyph] = 4
	eq(t, feed(t, h, "25a1;q;cp"), Command(GlyphCommand{mustParse("q;cp")}))
	eq(t, feed(t, h, "25a1;q;cp="), nil)
}

func mustParse(s string) glyph.Request {
	r, err := glyph.ParseRequest(s)
	if err != nil {
		panic(err)
	}
	return r
}

// TestRestart checks that a command that was not ended leaves nothing.
func TestRestart(t *testing.T) {
	h := NewHandler()
	h.UnknownMaxBytes = 64
	for _, s := range []string{"25", "Ga=t", "25a1;q;", "Xyz"} {
		h.Start()
		h.Put([]byte(s))
		h.Start()
		h.Put([]byte("X1"))
		u := h.End().(Unknown)
		eq(t, string(u.Content), "X1")
	}
}

func TestInactive(t *testing.T) {
	for _, f := range []func(*Handler){func(h *Handler) { h.Put([]byte("x")) }, func(h *Handler) { h.End() }} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			f(NewHandler())
		}()
	}
}
