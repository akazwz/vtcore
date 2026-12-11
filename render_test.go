package vtcore_test

import (
	"testing"

	"github.com/akazwz/vtcore"
)

func TestRenderStateIncrementalUpdate(t *testing.T) {
	tm, err := vtcore.New(vtcore.DefaultOptions(20, 3))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm.Write([]byte("row0\r\nrow1\r\nrow2"))

	rs := vtcore.NewRenderState()
	rs.Update(tm)
	if rs.Dirty() != vtcore.RenderDirtyFull {
		t.Fatalf("initial Dirty = %v, want RenderDirtyFull", rs.Dirty())
	}
	if rs.Cols() != 20 || rs.Rows() != 3 || rs.AltScreen() {
		t.Fatalf("dims = (%d,%d) alt=%v", rs.Cols(), rs.Rows(), rs.AltScreen())
	}
	if got := rs.Row(0).Cell(0).Text; got != "r" {
		t.Fatalf("row 0 col 0 = %q, want %q", got, "r")
	}
	cur := rs.Cursor()
	if !cur.InViewport || cur.ViewportX != 4 || cur.ViewportY != 2 {
		t.Fatalf("cursor = %+v", cur)
	}

	rs.Clean()
	if rs.Dirty() != vtcore.RenderDirtyNone {
		t.Fatalf("after Clean Dirty = %v, want None", rs.Dirty())
	}

	// Modify only row 2.
	_, _ = tm.Write([]byte("!"))
	rs.Update(tm)
	if rs.Dirty() != vtcore.RenderDirtyPartial {
		t.Fatalf("partial Dirty = %v, want Partial", rs.Dirty())
	}
	if rs.Row(0).Dirty() || rs.Row(1).Dirty() || !rs.Row(2).Dirty() {
		t.Fatalf("row dirty flags = [%v %v %v], want [false false true]",
			rs.Row(0).Dirty(), rs.Row(1).Dirty(), rs.Row(2).Dirty())
	}
	if got := rs.Row(2).Cell(4).Text; got != "!" {
		t.Fatalf("row 2 col 4 = %q, want !", got)
	}
}

func TestDnDRegistrationAndDropInput(t *testing.T) {
	var replies []byte
	var gotDrop vtcore.DropEvent
	o := vtcore.DefaultOptions(20, 4)
	o.Events.Reply = func(b []byte) { replies = append(replies, b...) }
	o.Events.Drop = func(ev vtcore.DropEvent) { gotDrop = ev }

	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}

	// Kitty DnD register drop client: OSC 72 ; t=a ; text/plain ST
	_, _ = tm.Write([]byte("\x1b]72;t=a;text/plain\x1b\\"))
	if _, ok := gotDrop.(vtcore.DropRegistration); !ok {
		t.Fatalf("expected DropRegistration event, got %T", gotDrop)
	}

	// Host reports drag leaving; should succeed without error.
	if _, err := tm.DropInput(vtcore.DropLeave{}); err != nil {
		t.Fatalf("DropInput(DropLeave) err = %v", err)
	}
}

func TestGlyphProtocolDisabledByDefaultAndEnabledViaOption(t *testing.T) {
	// Disabled by default: support query gets no reply.
	var disabledReply []byte
	o1 := vtcore.DefaultOptions(20, 4)
	o1.Events.Reply = func(b []byte) { disabledReply = append(disabledReply, b...) }
	tm1, err := vtcore.New(o1)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm1.Write([]byte("\x1b_25a1;s\x1b\\"))
	if len(disabledReply) != 0 {
		t.Fatalf("expected no reply when glyphs disabled, got %q", string(disabledReply))
	}

	// Enabled via Option: support query gets response and ClearGlyphs works.
	var enabledReply []byte
	o2 := vtcore.DefaultOptions(20, 4)
	o2.EnableGlyphs = true
	o2.Events.Reply = func(b []byte) { enabledReply = append(enabledReply, b...) }
	tm2, err := vtcore.New(o2)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm2.Write([]byte("\x1b_25a1;s\x1b\\"))
	if len(enabledReply) == 0 {
		t.Fatal("expected support reply when EnableGlyphs=true")
	}
	if len(tm2.GlyphCodepoints()) != 0 {
		t.Fatalf("expected 0 glyphs initially")
	}
	if _, ok := tm2.Glyph(0xE000); ok {
		t.Fatal("expected unregistered glyph false")
	}
	tm2.ClearGlyphs()
}

func TestRenderRowClearsOverwrittenStyle(t *testing.T) {
	tm, err := vtcore.New(vtcore.DefaultOptions(20, 3))
	if err != nil {
		t.Fatal(err)
	}
	rs := vtcore.NewRenderState()

	// 1. Write styled text across row 0.
	_, _ = tm.Write([]byte("\x1b[1;31mhello\x1b[0m \x1b[32mkeep\x1b[0m"))
	rs.Update(tm)
	c0 := rs.Row(0).Cell(0)
	if c0.Text != "h" || !c0.Style.Bold || c0.Style.Fg != (vtcore.Color{Kind: vtcore.ColorPalette, Index: 1}) {
		t.Fatalf("initial col 0 = %+v, want bold red 'h'", c0)
	}
	c6 := rs.Row(0).Cell(6)
	if c6.Text != "k" || c6.Style.Fg != (vtcore.Color{Kind: vtcore.ColorPalette, Index: 2}) {
		t.Fatalf("initial col 6 = %+v, want green 'k'", c6)
	}
	rs.Clean()

	// 2. Overwrite cols 0..4 with unstyled text while row 0 retains styled cells at cols 6..9.
	_, _ = tm.Write([]byte("\rplain"))
	rs.Update(tm)
	c0 = rs.Row(0).Cell(0)
	if c0.Text != "p" || c0.Style != (vtcore.Style{}) {
		t.Fatalf("partial overwrite col 0 = %+v, want default style 'p'", c0)
	}
	c6 = rs.Row(0).Cell(6)
	if c6.Text != "k" || c6.Style.Fg != (vtcore.Color{Kind: vtcore.ColorPalette, Index: 2}) {
		t.Fatalf("partial overwrite col 6 = %+v, want green 'k'", c6)
	}
	rs.Clean()

	// 3. Overwrite entire styled span with unstyled text (triggers !ManagedMemory fast path).
	_, _ = tm.Write([]byte("\r0123456789"))
	rs.Update(tm)
	for _, x := range []int{0, 6} {
		c := rs.Row(0).Cell(x)
		if c.Style != (vtcore.Style{}) {
			t.Fatalf("full overwrite col %d = %+v, want default style", x, c)
		}
	}
	rs.Clean()

	// 4. Background-only cells (ContentBgPalette without StyleID) still report Bg.
	_, _ = tm.Write([]byte("\r\x1b[44m   \x1b[0m"))
	rs.Update(tm)
	bgCell := rs.Row(0).Cell(0)
	wantBg := vtcore.Color{Kind: vtcore.ColorPalette, Index: 4}
	if bgCell.Style.Bg != wantBg || bgCell.Style.Bold || bgCell.Style.Fg != (vtcore.Color{}) {
		t.Fatalf("bg-only col 0 = %+v, want bg palette 4 only", bgCell)
	}
}

// AppendCell gives the text Cell gives, into the caller's buffer, and the same
// cell otherwise, whatever was in the cell it is given; with room in the buffer
// it allocates nothing.
func TestAppendCellIsCellIntoABuffer(t *testing.T) {
	tm, err := vtcore.New(vtcore.DefaultOptions(20, 2))
	if err != nil {
		t.Fatal(err)
	}
	// Grapheme clustering on; then ASCII, a wide character, a combining accent,
	// a ZWJ sequence, bold.
	_, _ = tm.Write([]byte("\x1b[?2027ha终é\U0001F469‍\U0001F4BB\x1b[1mB"))
	rs := vtcore.NewRenderState()
	rs.Update(tm)
	row := rs.Row(0)
	// What a cell of another row leaves: every field set.
	full := vtcore.Color{Kind: vtcore.ColorRGB, Index: 9, RGB: vtcore.RGB{R: 1, G: 2, B: 3}}
	left := vtcore.Cell{Text: "x", Width: 2, Link: "https://example.com", LinkID: "id", Style: vtcore.Style{
		Fg: full, Bg: full, Underline: vtcore.UnderlineCurly, UnderlineColor: full,
		Bold: true, Faint: true, Italic: true, Blink: true, Inverse: true, Invisible: true, Strikethrough: true, Overline: true,
	}}
	// The buffer starts without room, so that the first cell grows it.
	var buf []byte
	for x := range row.Len() {
		want := row.Cell(x)
		start := len(buf)
		got := left
		buf = row.AppendCell(buf, x, &got)
		if text := string(buf[start:]); text != want.Text {
			t.Fatalf("cell %d text = %q, want %q", x, text, want.Text)
		}
		if got.Text != "" {
			t.Fatalf("cell %d Text = %q, want it left empty", x, got.Text)
		}
		got.Text = want.Text
		if got != want {
			t.Fatalf("cell %d = %+v, want %+v", x, got, want)
		}
	}
	if want := "a终é\U0001F469‍\U0001F4BBB"; string(buf) != want {
		t.Fatalf("row text = %q, want %q", buf, want)
	}
	buf = make([]byte, 0, 256)
	allocs := testing.AllocsPerRun(100, func() {
		buf = buf[:0]
		var c vtcore.Cell
		for x := range row.Len() {
			buf = row.AppendCell(buf, x, &c)
		}
	})
	if allocs != 0 {
		t.Fatalf("AppendCell allocated %v times a row, want 0", allocs)
	}
}
