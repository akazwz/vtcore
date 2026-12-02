package input

import "testing"

type keyEncoder func([]byte, KeyEvent, KeyOptions) []byte

// expectKey encodes with o as given.
func expectKey(t *testing.T, f keyEncoder, e KeyEvent, o KeyOptions, want string) {
	t.Helper()
	if got := string(f(nil, e, o)); got != want {
		t.Errorf("MacOS=%v: got %q, want %q", o.MacOS, got, want)
	}
}

// expectKeyAll encodes for a Mac keyboard and for another one: the source
// runs the tests that it does not skip on both.
func expectKeyAll(t *testing.T, f keyEncoder, e KeyEvent, o KeyOptions, want string) {
	t.Helper()
	for _, mac := range []bool{false, true} {
		o.MacOS = mac
		expectKey(t, f, e, o, want)
	}
}
