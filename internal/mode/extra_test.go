package mode

import "testing"

// The tests in this file are not from Ghostty.

func TestDefaults(t *testing.T) {
	want := map[Mode]bool{
		SendReceive: true, Wraparound: true, CursorVisible: true,
		MouseAlternateScroll: true, IgnoreKeypadWithNumlock: true, AltEscPrefix: true,
	}
	s := NewState()
	for m := range count {
		eq(t, s.Get(m), want[m])
		eq(t, s.GetDefault(m), want[m])
		// The saved values start as the defaults, not as false.
		eq(t, s.Restore(m), want[m])
		tag := m.Tag()
		eq(t, fromInt(tag.Value, tag.ANSI), int(m))
	}
}

func TestResetSaved(t *testing.T) {
	s := NewState()
	s.SetDefault(GraphemeCluster, true)
	s.Set(Origin, true)
	s.Save(Origin)
	s.Save(GraphemeCluster)
	s.Reset()
	eq(t, s.Get(Origin), false)
	eq(t, s.Get(GraphemeCluster), true)
	// The saved values are those of a new state, not the configured defaults.
	eq(t, s.Restore(Origin), false)
	eq(t, s.Restore(GraphemeCluster), false)
}

// TestFixed lists the modes whose default can not be configured.
func TestFixed(t *testing.T) {
	want := map[Mode]bool{
		Columns132: true, Origin: true, MouseEventX10: true, CursorBlinking: true,
		AltScreenLegacy: true, EnableLeftAndRightMargin: true, MouseEventNormal: true,
		MouseEventButton: true, MouseEventAny: true, MouseFormatUTF8: true,
		MouseFormatSGR: true, MouseFormatURXVT: true, MouseFormatSGRPixels: true,
		AltScreen: true, SaveCursor: true, AltScreenSaveCursorClearEnter: true,
		SynchronizedOutput: true, ReportVisibility: true,
	}
	for m := range count {
		eq(t, m.DefaultConfigurable(), !want[m])
	}
}
