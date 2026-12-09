package vtcore

import (
	"bytes"
	"testing"
)

// The cursor blinks by default when the terminal says so, until a program
// chooses; choosing the default again, or a reset, brings it back. A snapshot
// keeps the default, and SetCursorBlink changes it for a terminal made already.
func TestCursorBlinkIsTheDefaultUntilAProgramChooses(t *testing.T) {
	o := DefaultOptions(20, 4)
	o.CursorBlink = true
	tm, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	step := func(out string, want bool) {
		t.Helper()
		tm.Write([]byte(out))
		if got := tm.Cursor().Blinking; got != want {
			t.Fatalf("after %q: blinking %v, want %v", out, got, want)
		}
	}
	step("", true)
	step("\x1b[2 q", false) // steady block
	step("\x1b[0 q", true)  // the default again
	step("\x1b[6 q", false) // steady bar
	step("\x1bc", true)     // reset
	step("\x1b[?12l", false)
	step("\x1b[?12h", true)
	step("\x1b[0 q", true)

	var buf bytes.Buffer
	if err := tm.EncodeSnapshot(&buf); err != nil {
		t.Fatal(err)
	}
	back, err := DecodeSnapshot(&buf, DefaultSnapshotDecodeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if !back.Cursor().Blinking {
		t.Fatal("the snapshot lost the default")
	}
	back.SetCursorBlink(false)
	if back.Cursor().Blinking {
		t.Fatal("SetCursorBlink(false) left a default cursor blinking")
	}

	plain, _ := New(DefaultOptions(20, 4))
	if plain.Cursor().Blinking {
		t.Fatal("blinking without CursorBlink")
	}
	plain.SetCursorBlink(true)
	if !plain.Cursor().Blinking {
		t.Fatal("SetCursorBlink(true) did not reach a default cursor")
	}
	plain.Write([]byte("\x1b[2 q"))
	plain.SetCursorBlink(true)
	if plain.Cursor().Blinking {
		t.Fatal("SetCursorBlink overrode a program's steady cursor")
	}
}

// The shape is the terminal's until a program chooses one, like the blink; a
// snapshot keeps it, and SetCursorShape changes it for a terminal made already.
func TestCursorShapeIsTheDefaultUntilAProgramChooses(t *testing.T) {
	o := DefaultOptions(20, 4)
	o.CursorShape = CursorBar
	tm, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	step := func(out string, want CursorShape) {
		t.Helper()
		tm.Write([]byte(out))
		if got := tm.Cursor().Shape; got != want {
			t.Fatalf("after %q: shape %v, want %v", out, got, want)
		}
	}
	step("", CursorBar)
	step("\x1b[2 q", CursorBlock) // steady block
	step("\x1b[0 q", CursorBar)   // the default again
	step("\x1b[4 q", CursorUnderline)
	step("\x1bc", CursorBar) // reset

	var buf bytes.Buffer
	if err := tm.EncodeSnapshot(&buf); err != nil {
		t.Fatal(err)
	}
	back, err := DecodeSnapshot(&buf, DefaultSnapshotDecodeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if back.Cursor().Shape != CursorBar {
		t.Fatal("the snapshot lost the default")
	}
	back.SetCursorShape(CursorBlock)
	if back.Cursor().Shape != CursorBlock {
		t.Fatal("SetCursorShape(CursorBlock) left a default cursor a bar")
	}

	plain, _ := New(DefaultOptions(20, 4))
	if plain.Cursor().Shape != CursorBlock {
		t.Fatal("not a block without CursorShape")
	}
	plain.Write([]byte("\x1b[2 q"))
	plain.SetCursorShape(CursorBar)
	if plain.Cursor().Shape != CursorBlock {
		t.Fatal("SetCursorShape overrode a program's block")
	}
}
