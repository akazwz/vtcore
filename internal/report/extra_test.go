package report

import "testing"

// The tests in this file are not from Ghostty.

func TestAttributes(t *testing.T) {
	a := DefaultAttributes()
	eq(t, string(a.Append(nil, DAPrimary)), "\x1b[?62;22c")
	eq(t, string(a.Append(nil, DASecondary)), "\x1b[>1;0;0c")
	eq(t, string(a.Append(nil, DATertiary)), "\x1bP!|00000000\x1b\\")
}

func TestParseStatusRequest(t *testing.T) {
	want := map[[2]uint16]StatusRequest{
		{5, 0}: OperatingStatus, {6, 0}: CursorPosition, {6, 1}: CursorPositionExtended,
		{996, 1}: ColorSchemeStatus, {998, 1}: VisibilityStatus,
	}
	for v := range 1 << 16 {
		for q := range 2 {
			r, ok := ParseStatusRequest(uint16(v), q == 1)
			w, wantOK := want[[2]uint16{uint16(v), uint16(q)}]
			if r != w || ok != wantOK {
				t.Fatal(v, q, r, ok)
			}
		}
	}
}
