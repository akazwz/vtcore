package input

import "testing"

// zig: input/key.zig: fromASCII should not return keypad keys
func TestKeyFromASCII(t *testing.T) {
	if k, ok := KeyFromASCII('0'); !ok || k != KeyDigit0 {
		t.Errorf("'0': %v %v", k, ok)
	}
	if k, ok := KeyFromASCII('*'); ok {
		t.Errorf("'*': %v", k)
	}
}

// zig: input/key.zig: keypad keys
func TestKeypad(t *testing.T) {
	if !KeyNumpad0.Keypad() || KeyDigit1.Keypad() {
		t.Fail()
	}
}

// zig: input/key.zig: w3c
func TestW3C(t *testing.T) {
	for k := Key(0); k < keyCount; k++ {
		if got, ok := KeyFromW3C(k.W3C()); !ok || got != k {
			t.Errorf("%v: %q gives %v %v", k, k.W3C(), got, ok)
		}
	}
}

// zig: input/key.zig: ctrlOrSuper
func TestCtrlOrSuper(t *testing.T) {
	for _, mac := range []bool{false, true} {
		if !CtrlOrSuper(0, mac).CtrlOrSuper(mac) {
			t.Errorf("macOS=%v", mac)
		}
	}
}
