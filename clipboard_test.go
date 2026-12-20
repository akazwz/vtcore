package vtcore_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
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

// clipHost is a terminal whose reads of clipboards wait for their answer.
type clipHost struct {
	t       *testing.T
	tm      *vtcore.Terminal
	replies bytes.Buffer
	reads   []vtcore.ClipboardRead
	result  vtcore.ClipboardReadResult // what the event returns
}

func newClipHost(t *testing.T) *clipHost {
	c := &clipHost{t: t, result: vtcore.ClipboardReadResult{Status: vtcore.ClipboardPending}}
	o := vtcore.DefaultOptions(80, 24)
	o.Events.Reply = func(b []byte) { c.replies.Write(b) }
	o.Events.ClipboardRead = func(r vtcore.ClipboardRead) vtcore.ClipboardReadResult {
		c.reads = append(c.reads, r)
		return c.result
	}
	var err error
	c.tm, err = vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// asks writes and checks what was replied.
func (c *clipHost) asks(in, want string) {
	c.t.Helper()
	c.tm.Write([]byte(in))
	c.sent(want)
}

func (c *clipHost) sent(want string) {
	c.t.Helper()
	if got := c.replies.String(); got != want {
		c.t.Fatalf("replied %q, want %q", got, want)
	}
	c.replies.Reset()
}

func (c *clipHost) last() vtcore.ClipboardRead { return c.reads[len(c.reads)-1] }

const (
	kittyReadPlain = "\x1b]5522;type=read:id=x;dGV4dC9wbGFpbg==\x1b\\"
	kittyRead      = "\x1b]5522;type=read:loc=primary:id=r1;LiB0ZXh0L3BsYWluIHRleHQvaHRtbA==\x1b\\" // . text/plain text/html
)

// A read answered later gets what it would have got at once, for both
// protocols and every answer.
func TestClipboardReadAnsweredLater(t *testing.T) {
	contents := []vtcore.ClipboardContent{
		{MIME: "image/png", Data: []byte("\x89PNG")},
		{MIME: "text/html", Data: []byte("<b>hi</b>")},
		{MIME: "text/plain", Data: []byte("Ghostty")},
	}
	requests := []string{
		"\x1b]52;c;?\x07", "\x1b]52;s;?\x1b\\", "\x1b]52;p;?\x1b\\",
		kittyRead, kittyReadPlain,
		"\x1b]5522;type=read;Lg==\x07",        // only the list
		"\x1b]5522;type=read:id=e;\x1b\\",     // no types
		"\x1b]5522;type=read:loc=primary\x07", // no payload
	}
	var results []vtcore.ClipboardReadResult
	for _, s := range []vtcore.ClipboardStatus{
		vtcore.ClipboardDenied, vtcore.ClipboardUnsupported, vtcore.ClipboardBusy,
		vtcore.ClipboardInvalidData, vtcore.ClipboardIOError, vtcore.ClipboardPending,
	} {
		results = append(results, vtcore.ClipboardReadResult{Status: s})
	}
	results = append(results,
		vtcore.ClipboardReadResult{Status: vtcore.ClipboardSuccess},
		vtcore.ClipboardReadResult{Status: vtcore.ClipboardSuccess, Contents: contents,
			Available: []string{"text/plain", "text/html"}, Remember: true})

	for _, req := range requests {
		for _, r := range results {
			t.Run(fmt.Sprintf("%q/%d", req, r.Status), func(t *testing.T) {
				now := newClipHost(t)
				now.result = r
				if r.Status == vtcore.ClipboardPending {
					// As a later answer it denies.
					now.result.Status = vtcore.ClipboardDenied
				}
				now.tm.Write([]byte(req))
				want := now.replies.String()
				if want == "" {
					t.Fatal("no reply")
				}

				later := newClipHost(t)
				later.asks(req, "")
				if len(later.reads) != 1 {
					t.Fatalf("%d reads", len(later.reads))
				}
				later.tm.AnswerClipboardRead(later.last().ID, r)
				later.sent(want)
				later.tm.AnswerClipboardRead(later.last().ID, r)
				later.sent("")
			})
		}
	}
}

// Each read has its own ID, from 1, and reads are answered in any order;
// an ID that waits for nothing gets nothing.
func TestClipboardReadIDs(t *testing.T) {
	c := newClipHost(t)
	c.asks("\x1b]52;c;?\x07", "")
	c.asks(kittyReadPlain, "")
	c.asks("\x1b]52;p;?\x1b\\", "")
	for i, r := range c.reads {
		if r.ID != uint64(i+1) {
			t.Fatalf("read %d has ID %d", i, r.ID)
		}
	}
	text := vtcore.ClipboardReadResult{Status: vtcore.ClipboardSuccess,
		Contents: []vtcore.ClipboardContent{{MIME: "text/plain", Data: []byte("hi")}}}
	for _, id := range []uint64{0, 4, 99} {
		c.tm.AnswerClipboardRead(id, text)
	}
	c.sent("")
	c.tm.AnswerClipboardRead(3, text)
	c.sent("\x1b]52;p;aGk=\x1b\\")
	c.tm.AnswerClipboardRead(1, vtcore.ClipboardReadResult{})
	c.sent("\x1b]52;c;\x07")
	c.tm.AnswerClipboardRead(2, text)
	c.sent("\x1b]5522;type=read:status=OK:id=x\x1b\\" +
		"\x1b]5522;type=read:status=DATA:id=x:mime=dGV4dC9wbGFpbg==;aGk=\x1b\\" +
		"\x1b]5522;type=read:status=DONE:id=x\x1b\\")
	c.tm.AnswerClipboardRead(2, text)
	c.sent("")

	// The next read has the next ID, and one answered at once has one too.
	c.result = text
	c.asks("\x1b]52;c;?\x07", "\x1b]52;c;aGk=\x07")
	if c.last().ID != 4 {
		t.Fatalf("ID %d", c.last().ID)
	}
	c.tm.AnswerClipboardRead(4, text)
	c.sent("")

	// A full reset does not end a read that waits.
	c.result.Status = vtcore.ClipboardPending
	c.asks("\x1b]52;c;?\x07\x1bc", "")
	c.tm.AnswerClipboardRead(5, text)
	c.sent("\x1b]52;c;aGk=\x07")

	// Not from an event.
	c.result = text
	c.tm = nil
	o := vtcore.DefaultOptions(80, 24)
	o.Events.ClipboardRead = func(r vtcore.ClipboardRead) vtcore.ClipboardReadResult {
		c.tm.AnswerClipboardRead(r.ID, text)
		return text
	}
	c.tm, _ = vtcore.New(o)
	func() {
		defer func() {
			if r := recover(); r != "vtcore: terminal changed by an event" {
				t.Fatalf("recovered %v", r)
			}
		}()
		c.tm.Write([]byte("\x1b]52;c;?\x07"))
	}()
}

// At most 16 reads wait. The next is busy at once, without the event, until
// one of them has its answer.
func TestClipboardReadsThatWait(t *testing.T) {
	c := newClipHost(t)
	for i := range 16 {
		if i%2 == 0 {
			c.asks("\x1b]52;c;?\x07", "")
		} else {
			c.asks(kittyReadPlain, "")
		}
	}
	c.asks(kittyReadPlain, "\x1b]5522;type=read:status=EBUSY:id=x\x1b\\")
	c.asks("\x1b]52;s;?\x1b\\", "\x1b]52;s;\x1b\\")
	if len(c.reads) != 16 {
		t.Fatalf("%d reads", len(c.reads))
	}
	c.tm.AnswerClipboardRead(7, vtcore.ClipboardReadResult{})
	c.sent("\x1b]52;c;\x07")
	c.asks(kittyReadPlain, "")
	if len(c.reads) != 17 || c.last().ID != 17 {
		t.Fatalf("%d reads, last %d", len(c.reads), c.last().ID)
	}
	c.asks("\x1b]52;c;?\x07", "\x1b]52;c;\x07")
}

// A read answered later to remember grants the program's later reads with
// its password, as one answered at once.
func TestClipboardReadGrantedLater(t *testing.T) {
	c := newClipHost(t)
	const secret = "\x1b]5522;type=read:pw=c2VjcmV0:name=YXBw;dGV4dC9wbGFpbg==\x1b\\"
	ok := vtcore.ClipboardReadResult{Status: vtcore.ClipboardSuccess, Remember: true}
	c.asks(secret, "")
	if r := c.last(); r.Granted || !r.CanRemember || r.Name != "app" {
		t.Fatalf("%+v", r)
	}
	c.asks(secret, "")
	if c.last().Granted {
		t.Fatal("granted before the answer")
	}
	c.tm.AnswerClipboardRead(1, ok)
	c.sent("\x1b]5522;type=read:status=OK\x1b\\\x1b]5522;type=read:status=DONE\x1b\\")
	c.asks(secret, "")
	if !c.last().Granted {
		t.Fatal("not granted")
	}

	// Not if it is denied, and not without a name.
	for _, read := range []string{
		"\x1b]5522;type=read:pw=b3RoZXI=:name=YXBw;dGV4dC9wbGFpbg==\x1b\\",
		"\x1b]5522;type=read:pw=dGhpcmQ=;dGV4dC9wbGFpbg==\x1b\\",
	} {
		c.asks(read, "")
		id := c.last().ID
		if strings.Contains(read, "name") {
			c.tm.AnswerClipboardRead(id, vtcore.ClipboardReadResult{Remember: true})
		} else {
			c.tm.AnswerClipboardRead(id, ok)
		}
		c.replies.Reset()
		c.asks(read, "")
		if c.last().Granted {
			t.Fatalf("granted %q", read)
		}
	}
}

// Programs are told that pastes can be events (mode 5522) only if the
// clipboard can be read, and then it is reset, as in Ghostty's application.
func TestKittyPasteEventsMode(t *testing.T) {
	var replies bytes.Buffer
	o := vtcore.DefaultOptions(80, 24)
	o.Events.Reply = func(b []byte) { replies.Write(b) }
	tm, _ := vtcore.New(o)
	ask := func(want string) {
		t.Helper()
		replies.Reset()
		tm.Write([]byte("\x1b[?5522$p"))
		if replies.String() != want {
			t.Fatalf("replied %q, want %q", replies.String(), want)
		}
	}
	ask("\x1b[?5522;0$y")
	o.Events.ClipboardRead = func(vtcore.ClipboardRead) vtcore.ClipboardReadResult { return vtcore.ClipboardReadResult{} }
	tm, _ = vtcore.New(o)
	ask("\x1b[?5522;2$y")
	tm.Write([]byte("\x1b[?5522h"))
	ask("\x1b[?5522;1$y")
}

// With paste events on, a paste from the clipboard sends the types it has and
// a one-time password, which lets the program read them once without the
// user being asked; without them, nothing, and the text is pasted.
func TestAPasteIsAnEvent(t *testing.T) {
	var replies bytes.Buffer
	var reads []vtcore.ClipboardRead
	o := vtcore.DefaultOptions(80, 24)
	o.Events.Reply = func(b []byte) { replies.Write(b) }
	o.Events.ClipboardRead = func(r vtcore.ClipboardRead) vtcore.ClipboardReadResult {
		reads = append(reads, r)
		return vtcore.ClipboardReadResult{Status: vtcore.ClipboardPending}
	}
	tm, _ := vtcore.New(o)
	if tm.PasteEvent(vtcore.ClipboardStandard, []string{"image/png", "text/plain"}) || replies.Len() != 0 {
		t.Fatalf("without the mode: sent %q", replies.String())
	}
	tm.Write([]byte("\x1b[?5522h"))
	if !tm.PasteEvent(vtcore.ClipboardStandard, []string{"image/png", "text/plain"}) {
		t.Fatal("no event")
	}
	ev := replies.String()
	_, after, ok := strings.Cut(ev, "pw=")
	if !ok || !strings.Contains(ev, "type=read") || !strings.Contains(ev, "status=OK") {
		t.Fatalf("sent %q", ev)
	}
	pw, _, _ := strings.Cut(after, "\x1b")
	// A password counts with a name.
	read := "\x1b]5522;type=read:name=" + base64.StdEncoding.EncodeToString([]byte("app")) + ":pw=" + pw + ";" + base64.StdEncoding.EncodeToString([]byte("image/png")) + "\x1b\\"
	tm.Write([]byte(read))
	if len(reads) != 1 || !reads[0].Granted {
		t.Fatalf("the read with the password: %+v", reads)
	}
	tm.Write([]byte(read))
	if len(reads) != 2 || reads[1].Granted {
		t.Fatalf("the password used twice: %+v", reads)
	}
}

// A program asks for text by any of its names, and gets the text under the
// name it asked for, as Ghostty's application serves it; a type the
// clipboard has not is left out.
func TestClipboardTextByAnyName(t *testing.T) {
	c := newClipHost(t)
	c.result = vtcore.ClipboardReadResult{Status: vtcore.ClipboardSuccess,
		Contents: []vtcore.ClipboardContent{{MIME: "text/plain", Data: []byte("hi")}}}
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	c.asks("\x1b]5522;type=read:id=u;"+b64("UTF8_STRING image/png")+"\x1b\\",
		"\x1b]5522;type=read:status=OK:id=u\x1b\\"+
			"\x1b]5522;type=read:status=DATA:id=u:mime="+b64("UTF8_STRING")+";"+b64("hi")+"\x1b\\"+
			"\x1b]5522;type=read:status=DONE:id=u\x1b\\")
}
