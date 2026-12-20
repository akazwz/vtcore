package vtcore

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"testing"
)

// Every key of internal/input is a constant here.
func TestKeyConstants(t *testing.T) {
	names := func(file string) (list []string) {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
				for _, s := range g.Specs {
					for _, n := range s.(*ast.ValueSpec).Names {
						if n.Name != "keyCount" {
							list = append(list, n.Name)
						}
					}
				}
			}
		}
		return list
	}
	if got, want := names("keys.go"), names("internal/input/keys.go"); !slices.Equal(got, want) {
		t.Errorf("keys.go is not up to date: %d keys, want %d", len(got), len(want))
	}
}

func TestAppendKey(t *testing.T) {
	tm := open(t, 80, 24)
	key := func(e KeyEvent, k Keyboard) string { return string(tm.AppendKey(nil, e, k)) }
	up := KeyEvent{Key: KeyArrowUp}
	eq(t, key(up, Keyboard{}), "\x1b[A")
	write(t, tm, "\x1b[?1h")
	eq(t, key(up, Keyboard{}), "\x1bOA")

	eq(t, key(KeyEvent{Key: KeyC, Mods: Ctrl, UTF8: "c", UnshiftedCodepoint: 'c'}, Keyboard{}), "\x03")
	eq(t, key(KeyEvent{Key: KeyA, Action: Release, UTF8: "a"}, Keyboard{}), "")

	// Command types no text on a Mac.
	b := KeyEvent{Key: KeyB, Mods: Super, UTF8: "b", UnshiftedCodepoint: 'b'}
	eq(t, key(b, Keyboard{}), "b")
	eq(t, key(b, Keyboard{MacOS: true}), "")

	// Kitty: disambiguate and report events.
	write(t, tm, "\x1b[>3u")
	eq(t, key(KeyEvent{Key: KeyA, Action: Release, UTF8: "a", UnshiftedCodepoint: 'a'}, Keyboard{}), "\x1b[97;1:3u")
	write(t, tm, "\x1b[<u")
	eq(t, key(KeyEvent{Key: KeyA, Action: Release, UTF8: "a"}, Keyboard{}), "")

	if k, ok := KeyFromW3C("Digit1"); !ok || k != KeyDigit1 {
		t.Error(k, ok)
	}
}

func TestAppendMouse(t *testing.T) {
	tm := open(t, 80, 24)
	resizeCells(t, tm, 10, 20)
	m := &Mouse{Width: 800 + 4, Height: 480 + 4, Padding: Padding{Top: 2, Bottom: 2, Left: 2, Right: 2}}
	mouse := func(e MouseEvent) string { return string(tm.AppendMouse(nil, e, m)) }

	// Nothing unless the program asks.
	eq(t, mouse(MouseEvent{Button: ButtonLeft}), "")

	write(t, tm, "\x1b[?1002h\x1b[?1006h")
	eq(t, mouse(MouseEvent{Button: ButtonLeft, X: 2 + 25, Y: 2 + 45}), "\x1b[<0;3;3M")
	// Motion within the cell is not sent again; to another cell it is.
	eq(t, mouse(MouseEvent{Action: MouseMotion, Button: ButtonLeft, X: 2 + 35, Y: 2 + 45}), "\x1b[<32;4;3M")
	eq(t, mouse(MouseEvent{Action: MouseMotion, Button: ButtonLeft, X: 2 + 37, Y: 2 + 46}), "")
	// Dragged out of the window, with the button down.
	eq(t, mouse(MouseEvent{Action: MouseMotion, Button: ButtonLeft, X: -50, Y: 2 + 45}), "\x1b[<32;1;3M")
	eq(t, mouse(MouseEvent{Action: MouseRelease, Button: ButtonLeft, X: -50, Y: 2 + 45}), "\x1b[<0;1;3m")
	// Now no button is down: motion outside is not sent.
	write(t, tm, "\x1b[?1003h")
	eq(t, mouse(MouseEvent{Action: MouseMotion, X: -60, Y: 2 + 65}), "")
	eq(t, mouse(MouseEvent{Action: MouseMotion, X: 2 + 5, Y: 2 + 65}), "\x1b[<35;1;4M")
}

func resizeCells(t *testing.T, tm *Terminal, w, h int) {
	t.Helper()
	s := tm.Size()
	s.CellWidth, s.CellHeight = w, h
	if err := tm.Resize(s); err != nil {
		t.Fatal(err)
	}
}

func TestPaste(t *testing.T) {
	var got []byte
	tm := openWith(t, 80, 24, Events{Reply: func(b []byte) { got = append(got, b...) }})
	if err := tm.Paste("a\nb", false); err != ErrUnsafePaste || got != nil {
		t.Fatal(err, got)
	}
	if err := tm.Paste("a\nb\x03", true); err != nil {
		t.Fatal(err)
	}
	eq(t, string(got), "a\rb ")

	got = nil
	write(t, tm, "\x1b[?2004h")
	if err := tm.Paste("a\nb", false); err != nil {
		t.Fatal(err)
	}
	eq(t, string(got), "\x1b[200~a\nb\x1b[201~")

	// Without Reply nothing happens.
	if err := open(t, 80, 24).Paste("a\nb", true); err != nil {
		t.Fatal(err)
	}
}

func TestFocus(t *testing.T) {
	var got []byte
	tm := openWith(t, 80, 24, Events{Reply: func(b []byte) { got = append(got, b...) }})
	tm.Focus(false)
	eq(t, string(got), "")
	write(t, tm, "\x1b[?1004h")
	tm.Focus(false) // no change
	tm.Focus(true)
	tm.Focus(false)
	eq(t, string(got), "\x1b[I\x1b[O")
}

// As Focus, with mode 2033: a change is reported if the program asked for it.
// A query is answered in any case, and a reset keeps it.
func TestSetVisible(t *testing.T) {
	var got []byte
	tm := openWith(t, 80, 24, Events{Reply: func(b []byte) { got = append(got, b...) }})
	sent := func(want string) {
		t.Helper()
		eq(t, string(got), want)
		got = nil
	}
	write(t, tm, "\x1b[?998n")
	sent("\x1b[?999;1n")
	tm.SetVisible(false)
	sent("")
	write(t, tm, "\x1b[?998n")
	sent("\x1b[?999;2n")

	// Setting the mode reports at once.
	write(t, tm, "\x1b[?2033h")
	sent("\x1b[?999;2n")
	tm.SetVisible(false) // no change
	tm.SetVisible(true)
	tm.SetVisible(true)
	tm.SetVisible(false)
	sent("\x1b[?999;1n\x1b[?999;2n")
	write(t, tm, "\x1bc\x1b[?998n")
	sent("\x1b[?999;2n")
	tm.SetVisible(true) // the reset ended the mode
	sent("")
}
