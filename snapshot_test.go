package vtcore_test

import (
	"bytes"
	"testing"

	"github.com/akazwz/vtcore"
)

func TestSnapshotRoundTripWithContinuation(t *testing.T) {
	tm, err := vtcore.New(vtcore.DefaultOptions(20, 3))
	if err != nil {
		t.Fatal(err)
	}
	// Leave an incomplete CSI SGR sequence at the cut point.
	_, _ = tm.Write([]byte("line1\r\nline2\r\nline3\r\nA\x1b[31"))

	var buf bytes.Buffer
	if err := tm.EncodeSnapshot(&buf); err != nil {
		t.Fatal(err)
	}

	restored, err := vtcore.DecodeSnapshot(bytes.NewReader(buf.Bytes()), vtcore.DefaultSnapshotDecodeOptions())
	if err != nil {
		t.Fatal(err)
	}

	// Finish the SGR sequence on both terminals and verify identical text and style.
	_, _ = tm.Write([]byte("mB"))
	_, _ = restored.Write([]byte("mB"))

	if got, want := restored.Text(vtcore.All), tm.Text(vtcore.All); got != want {
		t.Fatalf("Text mismatch:\ngot:  %q\nwant: %q", got, want)
	}
	if restored.Cursor().Style != tm.Cursor().Style {
		t.Fatalf("Cursor style mismatch: got %+v, want %+v", restored.Cursor().Style, tm.Cursor().Style)
	}
}

func TestSnapshotIncrementalDecoder(t *testing.T) {
	o := vtcore.DefaultOptions(10, 2)
	o.ScrollbackBytes = -1
	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	for range 200 {
		_, _ = tm.Write([]byte("hello\r\n"))
	}

	var buf bytes.Buffer
	if err := tm.EncodeSnapshot(&buf); err != nil {
		t.Fatal(err)
	}

	dec := vtcore.NewSnapshotDecoder(bytes.NewReader(buf.Bytes()))
	restored, err := dec.Ready(vtcore.DefaultSnapshotDecodeOptions())
	if err != nil {
		t.Fatal(err)
	}

	steps := 0
	for {
		prog, err := dec.Next(restored)
		if err != nil {
			t.Fatal(err)
		}
		if prog == nil {
			break
		}
		steps++
	}
	if restored.Text(vtcore.All) != tm.Text(vtcore.All) {
		t.Fatalf("incremental restore text mismatch (steps=%d)", steps)
	}
}
