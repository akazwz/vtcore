package input

import "testing"

// zig: input/kitty.zig: (anonymous 1)
// The source only makes the compiler build the table. Here: every key has
// one entry, and only 'u' entries are modifiers.
func TestKittyKeys(t *testing.T) {
	seen := map[Key]bool{}
	for _, k := range kittyKeys {
		if seen[k.key] {
			t.Errorf("%v twice", k.key)
		}
		seen[k.key] = true
		if k.modifier && k.final != 'u' {
			t.Errorf("%v", k.key)
		}
	}
}
