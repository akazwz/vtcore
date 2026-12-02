package input

import "testing"

// zig: input/key_mods.zig: (anonymous 1)
func TestModsBits(t *testing.T) {
	if Mods(0) != 0 || Shift != 0b1 {
		t.Fail()
	}
}

// zig: input/key_mods.zig: translation macos-option-as-alt
func TestTranslation(t *testing.T) {
	for _, c := range []struct {
		mods Mods
		o    OptionAsAlt
		want Mods
	}{
		{0, OptionAsAltBoth, 0},                           // unset
		{Alt, OptionAsAltBoth, 0},                         // set
		{Alt, OptionAsAltNone, Alt},                       // set but disabled
		{Alt | AltRight, OptionAsAltLeft, Alt | AltRight}, // wrong side
		{Alt, OptionAsAltRight, Alt},                      // wrong side
		{Alt | Shift, OptionAsAltBoth, Shift},             // with other mods
	} {
		if got := c.mods.Translation(c.o, true); got != c.want {
			t.Errorf("%b %d: got %b, want %b", c.mods, c.o, got, c.want)
		}
		// The source skips the test elsewhere; there it changes nothing.
		if got := c.mods.Translation(c.o, false); got != c.mods {
			t.Errorf("not macOS: %b %d: got %b", c.mods, c.o, got)
		}
	}
}
