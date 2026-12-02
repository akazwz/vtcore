package vtcore_test

import (
	"bytes"
	"encoding/base64"
	"testing"

	"github.com/akazwz/vtcore"
)

func TestClipboardOSC52WriteAndRead(t *testing.T) {
	var replies bytes.Buffer
	var stored string
	var gotLoc vtcore.ClipboardLocation

	o := vtcore.DefaultOptions(80, 24)
	o.Events.Reply = func(b []byte) { replies.Write(b) }
	o.Events.ClipboardWrite = func(w vtcore.ClipboardWrite) vtcore.ClipboardWriteResult {
		gotLoc = w.Location
		stored = string(vtcore.ClipboardText(w.Contents))
		return vtcore.ClipboardWriteResult{Status: vtcore.ClipboardSuccess}
	}
	o.Events.ClipboardRead = func(r vtcore.ClipboardRead) vtcore.ClipboardReadResult {
		if r.Location != vtcore.ClipboardStandard {
			return vtcore.ClipboardReadResult{Status: vtcore.ClipboardDenied}
		}
		return vtcore.ClipboardReadResult{
			Status: vtcore.ClipboardSuccess,
			Contents: []vtcore.ClipboardContent{
				{MIME: "text/plain", Data: []byte(stored)},
			},
		}
	}

	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}

	// OSC 52 write "hello" to standard clipboard ('c').
	enc := base64.StdEncoding.EncodeToString([]byte("hello"))
	_, _ = tm.Write([]byte("\x1b]52;c;" + enc + "\x07"))
	if gotLoc != vtcore.ClipboardStandard || stored != "hello" {
		t.Fatalf("write: loc=%v stored=%q", gotLoc, stored)
	}

	// OSC 52 query ('?') from standard clipboard.
	_, _ = tm.Write([]byte("\x1b]52;c;?\x07"))
	wantReply := "\x1b]52;c;" + enc + "\x07"
	if replies.String() != wantReply {
		t.Fatalf("read reply = %q, want %q", replies.String(), wantReply)
	}

	// Clear clipboard (empty payload).
	_, _ = tm.Write([]byte("\x1b]52;p;\x07"))
	if gotLoc != vtcore.ClipboardPrimary || stored != "" {
		t.Fatalf("clear: loc=%v stored=%q", gotLoc, stored)
	}
}

func TestClipboardNilCallbacksSafe(t *testing.T) {
	var replies bytes.Buffer
	o := vtcore.DefaultOptions(80, 24)
	o.Events.Reply = func(b []byte) { replies.Write(b) }

	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm.Write([]byte("\x1b]52;c;aGVsbG8=\x07"))
	_, _ = tm.Write([]byte("\x1b]52;c;?\x07"))
	if replies.Len() != 0 {
		t.Fatalf("expected denied read to produce no reply, got %q", replies.String())
	}
	if !vtcore.IsTextMIME("text/plain") || vtcore.IsTextMIME("image/png") {
		t.Fatal("IsTextMIME mismatch")
	}
}
