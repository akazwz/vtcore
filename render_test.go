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
