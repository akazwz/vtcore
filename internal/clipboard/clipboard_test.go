package clipboard

import "testing"

// zig: terminal/clipboard.zig: isTextMime
func TestIsTextMIME(t *testing.T) {
	for s, want := range map[string]bool{
		"text/plain":  true,
		"UTF8_STRING": true,
		"image/png":   false,
		".":           false,
		// The source does not test these.
		"text/plain;charset=utf-8": true,
		"TEXT":                     true,
		"STRING":                   true,
		"text/html":                false,
		"":                         false,
	} {
		if IsTextMIME(s) != want {
			t.Error(s)
		}
	}
}

func TestText(t *testing.T) {
	list := []Content{{"image/png", []byte("a")}, {"TEXT", []byte("b")}, {"text/plain", []byte("c")}}
	if s := string(Text(list)); s != "b" {
		t.Error(s)
	}
	if Text(list[:1]) != nil {
		t.Error("not text")
	}
}
