package oracle

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/akazwz/vtcore"
)

func TestOracleKeyEncoding(t *testing.T) {
	modes := []struct {
		name  string
		setup string
	}{
		{"legacy", ""},
		{"decckm", "\x1b[?1h"},
		{"modify_other_keys_2", "\x1b[>4;2m"},
		{"kitty_disambiguate", "\x1b[>1u"},
		{"kitty_all_flags", "\x1b[>31u"},
	}

	events := []vtcore.KeyEvent{
		{Action: vtcore.Press, Key: vtcore.KeyA, UTF8: "a", UnshiftedCodepoint: 'a'},
		{Action: vtcore.Press, Key: vtcore.KeyA, Mods: vtcore.Ctrl, UnshiftedCodepoint: 'a'},
		{Action: vtcore.Press, Key: vtcore.KeyA, Mods: vtcore.Alt, UTF8: "a", UnshiftedCodepoint: 'a'},
		{Action: vtcore.Press, Key: vtcore.KeyEnter},
		{Action: vtcore.Press, Key: vtcore.KeyEnter, Mods: vtcore.Shift},
		{Action: vtcore.Press, Key: vtcore.KeyArrowUp},
		{Action: vtcore.Press, Key: vtcore.KeyArrowUp, Mods: vtcore.Ctrl | vtcore.Shift},
		{Action: vtcore.Press, Key: vtcore.KeyF1},
		{Action: vtcore.Press, Key: vtcore.KeyEscape},
		{Action: vtcore.Press, Key: vtcore.KeyBackspace},
		{Action: vtcore.Release, Key: vtcore.KeyA, UnshiftedCodepoint: 'a'},
		{Action: vtcore.Repeat, Key: vtcore.KeyArrowRight},
	}

	// Official libghostty-vt uses host OS for macOS key rules; match it in vtcore.Keyboard.
	kb := vtcore.Keyboard{MacOS: runtime.GOOS == "darwin"}

	for _, m := range modes {
		t.Run(m.name, func(t *testing.T) {
			p := newPair(t, 80, 24)
			p.write([]byte(m.setup))
			for i, ev := range events {
				got := p.goTerm.AppendKey(nil, ev, kb)
				want, err := p.cTerm.EncodeKey(ev, false)
				if err != nil {
					t.Fatalf("event %d encode error: %v", i, err)
				}
				if !bytes.Equal(got, want) {
					t.Fatalf("mode=%s event[%d]=%+v:\n  vtcore:  %q\n  ghostty: %q", m.name, i, ev, got, want)
				}
			}
		})
	}
}

// Every key with sets of modifiers, as records of win32-input-mode.
func TestOracleWin32KeyEncoding(t *testing.T) {
	mods := []vtcore.Mods{
		0, vtcore.Shift, vtcore.Ctrl, vtcore.Alt, vtcore.Super, vtcore.CapsLock, vtcore.NumLock,
		vtcore.Ctrl | vtcore.Shift, vtcore.Ctrl | vtcore.Alt, vtcore.Shift | vtcore.Alt, vtcore.Shift | vtcore.CapsLock,
	}
	texts := []struct {
		text      string
		unshifted uint32
	}{{"", 0}, {"a", 'a'}, {"A", 'a'}, {"é", 'é'}, {"ß", '-'}, {"漢", 0}, {"😀", 0}, {"e\u0301", 'e'}, {"#", '#'}, {"\x03", 'c'}}
	win32 := []vtcore.Win32Key{
		{}, {VirtualKey: 0xBF, ScanCode: 0x2B, HasUnicodeChar: true, UnicodeChar: 0x1C},
		{VirtualKey: 0xE5}, {ScanCode: 0x1D, Extended: true}, {HasUnicodeChar: true}, {VirtualKey: 0x41},
	}
	for _, setup := range []string{"", "\x1b[>1u", "\x1b[?1h\x1b[>4;2m"} {
		p := newPair(t, 80, 24)
		p.write([]byte(setup))
		for k := vtcore.Key(0); !strings.HasPrefix(k.String(), "Key("); k++ {
			for _, m := range mods {
				for _, x := range texts {
					for _, w := range win32 {
						for _, a := range []vtcore.KeyAction{vtcore.Press, vtcore.Release, vtcore.Repeat} {
							ev := vtcore.KeyEvent{Action: a, Key: k, Mods: m, UTF8: x.text, UnshiftedCodepoint: x.unshifted, Win32: w}
							got := p.goTerm.AppendKey(nil, ev, vtcore.Keyboard{MacOS: runtime.GOOS == "darwin", Win32Input: true})
							want, err := p.cTerm.EncodeKey(ev, true)
							if err != nil {
								t.Fatal(err)
							}
							if !bytes.Equal(got, want) {
								t.Fatalf("setup %q, %+v:\n  vtcore:  %q\n  ghostty: %q", setup, ev, got, want)
							}
						}
					}
				}
			}
		}
	}
}

func TestOracleMouseEncoding(t *testing.T) {
	protocols := []struct {
		name  string
		setup string
	}{
		{"normal_x10", "\x1b[?1000h"},
		{"normal_sgr", "\x1b[?1000h\x1b[?1006h"},
		{"button_sgr", "\x1b[?1002h\x1b[?1006h"},
		{"any_sgr_pixels", "\x1b[?1003h\x1b[?1016h"},
		{"normal_utf8", "\x1b[?1000h\x1b[?1005h"},
		{"normal_urxvt", "\x1b[?1000h\x1b[?1015h"},
	}

	events := []vtcore.MouseEvent{
		{Action: vtcore.MousePress, Button: vtcore.ButtonLeft, X: 25, Y: 45},
		{Action: vtcore.MouseMotion, Button: vtcore.ButtonLeft, X: 27, Y: 46}, // same cell
		{Action: vtcore.MouseMotion, Button: vtcore.ButtonLeft, X: 55, Y: 65}, // new cell
		{Action: vtcore.MouseRelease, Button: vtcore.ButtonLeft, X: 55, Y: 65},
		{Action: vtcore.MousePress, Button: vtcore.ButtonFour, Mods: vtcore.Ctrl, X: 15, Y: 25},
		{Action: vtcore.MouseMotion, Button: vtcore.ButtonNone, X: 75, Y: 85},
	}

	const (
		cols, rows = 20, 10
		cw, ch     = 10, 20
		sw, sh     = cols * cw, rows * ch
	)

	for _, pr := range protocols {
		t.Run(pr.name, func(t *testing.T) {
			p := newPair(t, cols, rows)
			_ = p.goTerm.Resize(vtcore.Size{Cols: cols, Rows: rows, CellWidth: cw, CellHeight: ch})
			p.write([]byte(pr.setup))

			goMouse := &vtcore.Mouse{Width: sw, Height: sh}
			cMouse, err := NewGhosttyMouseEncoder()
			if err != nil {
				t.Fatal(err)
			}
			defer cMouse.Close()

			for i, ev := range events {
				got := p.goTerm.AppendMouse(nil, ev, goMouse)
				want, err := cMouse.Encode(p.cTerm, sw, sh, cw, ch, ev)
				if err != nil {
					t.Fatalf("event %d error: %v", i, err)
				}
				if !bytes.Equal(got, want) {
					t.Fatalf("proto=%s event[%d]=%+v:\n  vtcore:  %q\n  ghostty: %q", pr.name, i, ev, got, want)
				}
			}
		})
	}
}

func TestOracleKittyGraphicsAndSnapshot(t *testing.T) {
	o := vtcore.DefaultOptions(20, 6)
	o.KittyImageLimit = vtcore.DefaultKittyImageLimit
	var goOut bytes.Buffer
	o.Events.Reply = func(b []byte) { goOut.Write(b) }
	gt, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	ct, err := NewGhostty(20, 6)
	if err != nil {
		t.Fatal(err)
	}
	defer ct.Close()
	if err := ct.SetKittyLimit(vtcore.DefaultKittyImageLimit); err != nil {
		t.Fatal(err)
	}

	// Transmit 2x2 RGBA image (id=42, placement=5) and query response.
	pixels := []byte{
		255, 0, 0, 255, 0, 255, 0, 255,
		0, 0, 255, 255, 255, 255, 0, 255,
	}
	b64 := base64.StdEncoding.EncodeToString(pixels)
	seq := []byte("\x1b_Ga=T,f=32,s=2,v=2,i=42,p=5;" + b64 + "\x1b\\")
	_, _ = gt.Write(seq)
	ct.Write(seq)

	// Compare PTY OK response.
	if gRep, cRep := goOut.Bytes(), ct.TakeReply(); !bytes.Equal(gRep, cRep) {
		t.Fatalf("kitty reply mismatch:\n  vtcore:  %q\n  ghostty: %q", gRep, cRep)
	}

	// Compare stored image metadata & pixels.
	gImg, gok := gt.Image(42)
	cw, ch, cPix, cok := ct.KittyImage(42)
	if !gok || !cok {
		t.Fatalf("image 42 presence: vtcore=%v ghostty=%v", gok, cok)
	}
	if gImg.Width != cw || gImg.Height != ch || !bytes.Equal(gImg.Data, cPix) {
		t.Fatalf("image 42 mismatch: vtcore=(%dx%d,%x) ghostty=(%dx%d,%x)",
			gImg.Width, gImg.Height, gImg.Data, cw, ch, cPix)
	}

	// Cross-decode snapshot containing Kitty image.
	var goSnap bytes.Buffer
	if err := gt.EncodeSnapshot(&goSnap); err != nil {
		t.Fatal(err)
	}
	cFromGo, err := DecodeGhosttySnapshot(goSnap.Bytes())
	if err != nil {
		t.Fatalf("ghostty decode kitty snapshot: %v", err)
	}
	defer cFromGo.Close()
	rw, rh, rPix, rok := cFromGo.KittyImage(42)
	if !rok || rw != 2 || rh != 2 || !bytes.Equal(rPix, pixels) {
		t.Fatalf("cross-decoded kitty image mismatch: ok=%v %dx%d %x", rok, rw, rh, rPix)
	}
}

func TestOracleSelectionAndSearch(t *testing.T) {
	p := newPair(t, 20, 4)
	for i := range 12 {
		p.write([]byte(fmt.Sprintf("alpha needle_%02d beta\r\n", i)))
	}
	p.write([]byte("hello world_word end"))

	// 1. Compare SelectWord on "world_word".
	if !p.goTerm.SelectWord(vtcore.Point{Area: vtcore.Active, X: 8, Y: 3}, []rune{' '}) {
		t.Fatal("vtcore SelectWord failed")
	}
	gWord := p.goTerm.SelectedText(true)
	cWord, err := p.cTerm.SelectWordText(8, 3)
	if err != nil {
		t.Fatalf("ghostty SelectWordText: %v", err)
	}
	if gWord != cWord {
		t.Fatalf("SelectWord mismatch: vtcore=%q ghostty=%q", gWord, cWord)
	}

	// 2. Compare Search total matches and viewport matches across scrollback.
	s := vtcore.NewSearch("NEEDLE")
	defer s.Close(p.goTerm)
	s.Run(p.goTerm)
	gTotal := s.MatchesLen()
	gVP := len(s.ViewportMatches(p.goTerm))

	cTotal, _, err := p.cTerm.SearchCount("NEEDLE")
	if err != nil {
		t.Fatalf("ghostty SearchCount: %v", err)
	}
	if gTotal != cTotal || gTotal != 12 || gVP != 3 {
		t.Fatalf("Search mismatch: vtcore=(total=%d, vp=%d) ghostty=(total=%d)",
			gTotal, gVP, cTotal)
	}
}
