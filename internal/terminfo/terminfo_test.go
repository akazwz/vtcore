package terminfo

import "testing"

// Ported from the test "xtgettcap map" of terminfo/Source.zig, with the real
// entry. Encoding a source file is not ported.
func TestXTGETTCAP(t *testing.T) {
	for name, want := range map[string]string{
		"am":    "\x1bP1+r616D\x1b\\",
		"kbs":   "\x1bP1+r6B6273=7F\x1b\\",
		"kf1":   "\x1bP1+r6B6631=1B4F50\x1b\\",
		"cub1":  "\x1bP1+r63756231=08\x1b\\",
		"Smulx": "\x1bP1+r536D756C78=5C455B343A25703125646D\x1b\\",
		"Co":    "\x1bP1+r436F=323536\x1b\\",
		"RGB":   "\x1bP1+r524742=38\x1b\\",
		"it":    "\x1bP1+r6974=38\x1b\\",
	} {
		if s, ok := XTGETTCAP(hexString(name)); !ok || s != want {
			t.Errorf("%s: %q %v", name, s, ok)
		}
	}
	for _, name := range []string{"TN", "x", ""} {
		if s, ok := XTGETTCAP(hexString(name)); ok {
			t.Errorf("%s: %q", name, s)
		}
	}
	if len(replies()) != len(capabilities)+2 {
		t.Error("names are not unique")
	}
}
