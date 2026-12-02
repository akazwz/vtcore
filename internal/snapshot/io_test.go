// Ported from Ghostty src/terminal/snapshot/io.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"testing"
)

// zig: terminal/snapshot/io.zig: integer round trip with a one-byte reader buffer
func TestIntegerRoundTripWithOneByteReaderBuffer(t *testing.T) {
	var buf bytes.Buffer
	if err := writeU16(&buf, 0x1234); err != nil {
		t.Fatal(err)
	}
	if err := writeU32(&buf, 0x56789abc); err != nil {
		t.Fatal(err)
	}

	r := &oneByteReader{r: bytes.NewReader(buf.Bytes())}

	v16, err := readU16(r)
	if err != nil {
		t.Fatal(err)
	}
	if v16 != 0x1234 {
		t.Fatalf("readU16 = %#x, want 0x1234", v16)
	}

	v32, err := readU32(r)
	if err != nil {
		t.Fatal(err)
	}
	if v32 != 0x56789abc {
		t.Fatalf("readU32 = %#x, want 0x56789abc", v32)
	}
}
