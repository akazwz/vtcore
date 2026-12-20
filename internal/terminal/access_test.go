package terminal

import (
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/clipboard"
	"github.com/akazwz/vtcore/internal/dnd"
	kittyclipboard "github.com/akazwz/vtcore/internal/kitty/clipboard"
	kittydnd "github.com/akazwz/vtcore/internal/kitty/dnd"
	"github.com/akazwz/vtcore/internal/mode"
)

type (
	clipboardWrite       = clipboard.Write
	clipboardWriteResult = clipboard.WriteResult
)

// clip records the access to clipboards.
type clip struct {
	*host
	written []clipboard.Write
	reads   []clipboard.Read

	writeResult clipboard.WriteResult
	readResult  clipboard.ReadResult
}

// newClip returns a terminal with access to clipboards, which is successful.
func newClip(t *testing.T) *clip {
	c := &clip{host: newPTY(t, 80, 24)}
	c.writeResult.Status = clipboard.Success
	c.readResult.Status = clipboard.Success
	c.h.Effects.ClipboardWrite = c.onWrite
	c.h.Effects.ClipboardRead = c.onRead
	return c
}

func (c *clip) onWrite(w clipboard.Write) clipboard.WriteResult {
	c.written = append(c.written, w)
	return c.writeResult
}

func (c *clip) onRead(r clipboard.Read) clipboard.ReadResult {
	c.reads = append(c.reads, r)
	return c.readResult
}

func (c *clip) lastRead() clipboard.Read   { return c.reads[len(c.reads)-1] }
func (c *clip) lastWrite() clipboard.Write { return c.written[len(c.written)-1] }

// wrote checks the contents of the last write as pairs of a type and data.
func (c *clip) wrote(n int, want ...string) {
	c.t.Helper()
	expectEq(c.t, len(c.written), n)
	var got []string
	for _, v := range c.lastWrite().Contents {
		got = append(got, v.MIME, string(v.Data))
	}
	expectSlice(c.t, got, want)
}

func contents(pairs ...string) (list []clipboard.Content) {
	for i := 0; i < len(pairs); i += 2 {
		list = append(list, clipboard.Content{MIME: pairs[i], Data: []byte(pairs[i+1])})
	}
	return list
}

// zig: terminal/stream_terminal.zig: clipboard_write effect callback
func TestClipboardWrite(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b]52;c;aGVsbG8=\x1b\\", "AfterClipboard")
	h.text("AfterClipboard")

	c := newClip(t)
	c.writeResult.Status = clipboard.Denied
	n := 0
	for _, v := range []struct {
		in   string
		loc  clipboard.Location
		data string
	}{
		{"\x1b]52;c;aGVsbG8=\x1b\\", clipboard.Standard, "hello"},
		{"\x1b]52;s;d29ybGQ=\x07", clipboard.Selection, "world"},
		{"\x1b]52;p;cHJpbWFyeQ==\x1b\\", clipboard.Primary, "primary"},
		{"\x1b]52;0;Y3V0\x1b\\", clipboard.Standard, "cut"},
		{"\x1b]52;x;ZmFsbGJhY2s=\x1b\\", clipboard.Standard, "fallback"},
		{"\x1b]52;c;YQBi\x1b\\", clipboard.Standard, "a\x00b"},
		{"\x1b]52;c;dW5wYWRkZWQ\x1b\\", clipboard.Standard, "unpadded"},
	} {
		n++
		c.feed(v.in)
		c.wrote(n, "text/plain", v.data)
		expectEq(t, c.lastWrite().Location, v.loc)
	}

	// An empty one clears it.
	c.feed("\x1b]52;s;\x1b\\")
	c.wrote(n + 1)
	expectEq(t, c.lastWrite().Location, clipboard.Selection)

	// A read, and data that is not valid.
	c.h.Effects.ClipboardRead = nil
	c.feed("\x1b]52;c;?\x1b\\", "\x1b]52;c;***\x1b\\", "\x1b]52;c;SGVs!!!bG8=\x1b\\", "\x1b]52;c;aGVs bG8=\x1b\\")
	expectEq(t, len(c.written), n+1)

	c.feed("\x1b]1337;Copy=:aVRlcm0y\x1b\\")
	c.wrote(n+2, "text/plain", "iTerm2")
	expectEq(t, c.lastWrite().Location, clipboard.Standard)
	c.feed("\x1b]52;p;ZnJh", "Z21lbnRlZA==\x1b", "\\")
	c.wrote(n+3, "text/plain", "fragmented")
	expectEq(t, c.lastWrite().Location, clipboard.Primary)
	expect(t, !c.lastWrite().Granted && !c.lastWrite().CanRemember)
	c.sent()
}

// There is only one answer, which the effect returns. The zero value is the one
// if the source gets none.
//
// zig: terminal/stream_terminal.zig: clipboard_read effect callback
func TestClipboardRead(t *testing.T) {
	newPTY(t, 80, 24).asks("\x1b]52;c;?\x1b\\")

	c := newClip(t)
	c.readResult.Contents = contents("text/plain", "hello")
	c.asks("\x1b]52;c;?\x1b\\", "\x1b]52;c;aGVsbG8=\x1b\\")
	r := c.lastRead()
	expectEq(t, r.Location, clipboard.Standard)
	expectSlice(t, r.MIMEs, []string{"text/plain"})
	expect(t, !r.List && r.Name == "" && !r.Granted && !r.CanRemember)
	c.asks("\x1b]52;p;?\x07", "\x1b]52;p;aGVsbG8=\x07")
	expectEq(t, c.lastRead().Location, clipboard.Primary)

	// The first text.
	c.readResult.Contents = contents("image/png", "\x89PNG", "UTF8_STRING", "hi")
	c.readResult.Remember = true
	c.asks("\x1b]52;s;?\x1b\\", "\x1b]52;s;aGk=\x1b\\")
	expectEq(t, c.lastRead().Location, clipboard.Selection)

	for _, s := range []clipboard.Status{clipboard.Denied, clipboard.Unsupported, clipboard.Busy, clipboard.IOError} {
		c.readResult.Status = s
		c.asks("\x1b]52;c;?\x1b\\", "\x1b]52;c;\x1b\\")
	}
	c.readResult = clipboard.ReadResult{Status: clipboard.Success}
	c.asks("\x1b]52;c;?\x1b\\", "\x1b]52;c;\x1b\\")
}

const (
	kittyWrite = "\x1b]5522;type=write\x1b\\"
	kittyDone  = "\x1b]5522;type=wdata\x1b\\"
	plainData  = "\x1b]5522;type=wdata:mime=dGV4dC9wbGFpbg==;"
	plainRead  = ";dGV4dC9wbGFpbg==\x1b\\"
)

func status(s string) string { return "\x1b]5522;type=write:status=" + s + "\x1b\\" }

// zig: terminal/stream_terminal.zig: kitty clipboard write transaction round trip
func TestKittyWrite(t *testing.T) {
	c := newClip(t)
	c.feed("\x1b]5522;type=write:id=42\x1b\\")
	c.feed(plainData+"R2hvc3Q=\x1b\\", plainData+"dHk=\x1b\\")
	c.feed("\x1b]5522;type=wdata:mime=dGV4dC9odG1s;PGI+aGk8L2I+\x1b\\")
	c.feed("\x1b]5522;type=walias:mime=dGV4dC9wbGFpbg==;VEVYVCBVVEY4X1NUUklORw==\x1b\\")
	expectEq(t, len(c.written), 0)
	c.sent()
	c.asks(kittyDone, status("DONE:id=42"))
	c.wrote(1, "text/plain", "Ghostty", "text/html", "<b>hi</b>", "TEXT", "Ghostty", "UTF8_STRING", "Ghostty")
	expectEq(t, c.lastWrite().Location, clipboard.Standard)
	c.asks(kittyDone)
	expectEq(t, len(c.written), 1)
}

// There is only one answer, see TestClipboardRead.
//
// zig: terminal/stream_terminal.zig: kitty clipboard write result maps to response status
func TestKittyWriteStatus(t *testing.T) {
	c := newClip(t)
	for s, want := range map[clipboard.Status]string{
		clipboard.Success: "DONE", clipboard.Denied: "EPERM", clipboard.Unsupported: "ENOSYS",
		clipboard.Busy: "EBUSY", clipboard.InvalidData: "EINVAL", clipboard.IOError: "EIO",
	} {
		c.written = nil
		c.writeResult.Status = s
		c.asks(kittyWrite+kittyDone, status(want))
		c.wrote(1)
	}
	c.writeResult.Status = clipboard.Success
	c.asks("\x1b]5522;type=write:loc=primary\x07\x1b]5522;type=wdata\x07", "\x1b]5522;type=write:status=DONE\x07")
	expectEq(t, c.lastWrite().Location, clipboard.Primary)
	c.writeResult.Status = clipboard.Unsupported
	c.asks("\x1b]5522;type=write:loc=primary:id=p1\x1b\\"+kittyDone, status("ENOSYS:id=p1"))
}

// zig: terminal/stream_terminal.zig: kitty clipboard write without clipboard effect responds ENOSYS
func TestKittyWriteNoEffect(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b]5522;type=write:id=x\x1b\\", status("ENOSYS:id=x"))
	h.asks(plainData + "R2hvc3Q=\x1b\\" + kittyDone)

	// The source does not test that the effect can be removed.
	c := newClip(t)
	c.feed(kittyWrite)
	c.h.Effects.ClipboardWrite = nil
	c.asks(kittyDone, status("ENOSYS"))
}

// zig: terminal/stream_terminal.zig: kitty clipboard read without effect is denied with EPERM
func TestKittyReadNoEffect(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b]5522;type=read:loc=primary:id=*4 2*"+plainRead, "\x1b]5522;type=read:status=EPERM:id=42\x1b\\")
	h.asks("\x1b]5522;type=read\x07", "\x1b]5522;type=read:status=EPERM\x07")
	h.asks("\x1b]5522;type=read;!!!\x1b\\")
}

// zig: terminal/stream_terminal.zig: kitty clipboard read round trip
func TestKittyRead(t *testing.T) {
	c := newClip(t)
	c.readResult.Contents = contents("image/png", "\x89PNG", "text/html", "<b>hi</b>", "text/plain", "Ghostty")
	c.readResult.Available = []string{"text/plain", "text/html"}
	const listing = "mime=Lg==;dGV4dC9wbGFpbiB0ZXh0L2h0bWwK\x1b\\"

	// The list and two types, in the order of the request.
	c.asks("\x1b]5522;type=read:loc=primary:id=r1;LiB0ZXh0L3BsYWluIHRleHQvaHRtbA==\x1b\\",
		"\x1b]5522;type=read:status=OK:loc=primary:id=r1\x1b\\",
		"\x1b]5522;type=read:status=DATA:id=r1:"+listing,
		"\x1b]5522;type=read:status=DATA:id=r1:mime=dGV4dC9wbGFpbg==;R2hvc3R0eQ==\x1b\\",
		"\x1b]5522;type=read:status=DATA:id=r1:mime=dGV4dC9odG1s;PGI+aGk8L2I+\x1b\\",
		"\x1b]5522;type=read:status=DONE:id=r1\x1b\\")
	r := c.lastRead()
	expectEq(t, r.Location, clipboard.Primary)
	expectSlice(t, r.MIMEs, []string{"text/plain", "text/html"})
	expect(t, r.List && r.Name == "" && !r.Granted && !r.CanRemember)

	c.asks("\x1b]5522;type=read:id=r2;dGV4dC9wbGFpbg==\x07",
		"\x1b]5522;type=read:status=OK:id=r2\x07",
		"\x1b]5522;type=read:status=DATA:id=r2:mime=dGV4dC9wbGFpbg==;R2hvc3R0eQ==\x07",
		"\x1b]5522;type=read:status=DONE:id=r2\x07")
	r = c.lastRead()
	expectEq(t, r.Location, clipboard.Standard)
	expectEq(t, len(r.MIMEs), 1)
	expect(t, !r.List)

	c.asks("\x1b]5522;type=read;Lg==\x1b\\",
		"\x1b]5522;type=read:status=OK\x1b\\", "\x1b]5522;type=read:status=DATA:"+listing,
		"\x1b]5522;type=read:status=DONE\x1b\\")
	expectEq(t, len(c.lastRead().MIMEs), 0)
	expect(t, c.lastRead().List)
}

// There is only one answer, see TestClipboardRead.
//
// zig: terminal/stream_terminal.zig: kitty clipboard read result maps to response status
func TestKittyReadStatus(t *testing.T) {
	c := newClip(t)
	for s, want := range map[clipboard.Status]string{
		clipboard.Denied: "EPERM", clipboard.Unsupported: "ENOSYS", clipboard.Busy: "EBUSY", clipboard.IOError: "EIO",
	} {
		c.readResult.Status = s
		c.asks("\x1b]5522;type=read:id=x"+plainRead, "\x1b]5522;type=read:status="+want+":id=x\x1b\\")
	}
	c.readResult.Status = clipboard.Success
	c.asks("\x1b]5522;type=read:id=x"+plainRead,
		"\x1b]5522;type=read:status=OK:id=x\x1b\\", "\x1b]5522;type=read:status=DONE:id=x\x1b\\")
}

// zig: terminal/stream_terminal.zig: kitty clipboard read caps requested types
func TestKittyReadLimit(t *testing.T) {
	c := newClip(t)
	c.feed("\x1b]5522;type=read;YS8wIGEvMSBhLzIgYS8zIGEvNCBhLzUgLg==\x1b\\")
	expectSlice(t, c.lastRead().MIMEs, []string{"a/0", "a/1", "a/2", "a/3"})
	expect(t, c.lastRead().List)
}

// zig: terminal/stream_terminal.zig: kitty clipboard read password grants
func TestKittyReadGrants(t *testing.T) {
	c := newClip(t)
	read := func(metadata string, granted, can bool) {
		t.Helper()
		c.feed("\x1b]5522;type=read:" + metadata + plainRead)
		expectEq(t, c.lastRead().Granted, granted)
		expectEq(t, c.lastRead().CanRemember, can)
	}
	const secret, other = "pw=c2VjcmV0:name=YXBw", "pw=b3RoZXI=:name=YXBw"
	c.readResult.Remember = true
	read(secret, false, true)
	expectEq(t, c.lastRead().Name, "app")
	c.readResult.Remember = false
	read(secret, true, true)
	read(other, false, true)

	// Without a name there is no password.
	c.readResult.Remember = true
	read("pw=c2VjcmV0", false, false)
	expectEq(t, c.lastRead().Name, "")
	read("pw=b3RoZXI=", false, false)
	c.readResult.Remember = false
	read(other, false, true)

	// It can still be denied.
	c.out = nil
	c.readResult.Status = clipboard.Denied
	read("id=d:"+secret, true, true)
	c.sent("\x1b]5522;type=read:status=EPERM:id=d\x1b\\")
}

// zig: terminal/stream_terminal.zig: kitty clipboard read targets-only never consumes a one-time grant
func TestKittyReadTargets(t *testing.T) {
	c := newClip(t)
	c.h.Grants.Grant("otp", kittyclipboard.DirectionRead, true)
	c.feed("\x1b]5522;type=read:pw=b3Rw:name=YXBw;Lg==\x1b\\")
	expect(t, c.lastRead().List && len(c.lastRead().MIMEs) == 0 && !c.lastRead().Granted)
	for _, granted := range []bool{true, false} {
		c.feed("\x1b]5522;type=read:pw=b3Rw:name=YXBw" + plainRead)
		expectEq(t, c.lastRead().Granted, granted)
	}
}

// zig: terminal/stream_terminal.zig: kitty clipboard write password grants
func TestKittyWriteGrants(t *testing.T) {
	c := newClip(t)
	write := func(metadata string, granted, can bool) {
		t.Helper()
		c.feed("\x1b]5522;type=write:"+metadata+"\x1b\\", kittyDone)
		expectEq(t, c.lastWrite().Granted, granted)
		expectEq(t, c.lastWrite().CanRemember, can)
	}
	const secret = "pw=c2VjcmV0:name=YXBw"
	c.writeResult.Remember = true
	write(secret, false, true)
	expectEq(t, c.lastWrite().Name, "app")
	c.writeResult.Remember = false
	write(secret, true, true)
	write("pw=b3RoZXI=:name=YXBw", false, true)

	// It is not a grant to read.
	c.feed("\x1b]5522;type=read:" + secret + plainRead)
	expect(t, !c.lastRead().Granted)

	c.writeResult.Remember = true
	write("pw=c2VjcmV0", false, false)
	expectEq(t, c.lastWrite().Name, "")
	c.out = nil
	c.writeResult.Status = clipboard.Denied
	write("id=d:"+secret, true, true)
	c.sent(status("EPERM:id=d"))
}

// zig: terminal/stream_terminal.zig: kitty clipboard malformed packets are silently dropped
func TestKittyMalformed(t *testing.T) {
	c := newClip(t)
	c.asks("\x1b]5522;loc=primary\x1b\\" +
		"\x1b]5522;type=bobr\x1b\\" +
		"\x1b]5522;type=read:bare\x1b\\" +
		"\x1b]5522;type=wdata:mime=!!!;R2hvc3Q=\x1b\\" +
		plainData + "R2hvc3Q=\x1b\\" +
		"\x1b]5522;type=walias:mime=dGV4dC9wbGFpbg==;VEVYVA==\x1b\\")
	expectEq(t, len(c.written), 0)
	c.ok()
	c.feed("ok")
	c.text("ok")
}

// zig: terminal/stream_terminal.zig: kitty clipboard new write replaces in-flight transaction
func TestKittyWriteReplaced(t *testing.T) {
	c := newClip(t)
	c.asks("\x1b]5522;type=write:id=old\x1b\\"+plainData+"b2xk\x1b\\"+
		"\x1b]5522;type=write:id=new\x1b\\"+plainData+"bmV3\x1b\\"+kittyDone, status("DONE:id=new"))
	c.wrote(1, "text/plain", "new")
}

const kittyWriteW = "\x1b]5522;type=write:id=w\x1b\\"

// zig: terminal/stream_terminal.zig: kitty clipboard invalid write packets abort with EINVAL
func TestKittyWriteInvalid(t *testing.T) {
	c := newClip(t)
	for _, s := range []string{
		"\x1b]5522;type=walias:mime=dGV4dC9wbGFpbg==;/w==\x1b\\",
		"\x1b]5522;type=walias;VEVYVA==\x1b\\",
		"\x1b]5522;type=walias:mime=//4=;VEVYVA==\x1b\\",
		"\x1b]5522;type=wdata:mime=//4=;R2hvc3Q=\x1b\\",
	} {
		c.asks(kittyWriteW + plainData + "R2hvc3Q=\x1b\\")
		c.asks(s, status("EINVAL:id=w"))
		c.ok()
		c.asks(kittyDone)
		expectEq(t, len(c.written), 0)
	}
}

// zig: terminal/stream_terminal.zig: kitty clipboard invalid read text does not abort a write
func TestKittyReadInvalid(t *testing.T) {
	c := newClip(t)
	c.asks(kittyWriteW + plainData + "R2hvc3Q=\x1b\\" + "\x1b]5522;type=read;/w==\x1b\\" +
		"\x1b]5522;type=read:mime=//4=;/w==\x1b\\")
	expectEq(t, len(c.reads), 0)
	c.asks(kittyDone, status("DONE:id=w"))
	c.wrote(1, "text/plain", "Ghost")
}

// zig: terminal/stream_terminal.zig: kitty clipboard oversized text write aborts with EFBIG
func TestKittyWriteTooLarge(t *testing.T) {
	c := newClip(t)
	c.h.KittyClipboardMaxBytes = 4
	c.asks(kittyWriteW + plainData + "SGVsbA==\x1b\\")
	c.asks(plainData+"bw==\x1b\\", status("EFBIG:id=w"))
	c.ok()
	c.asks(plainData + "IQ==\x1b\\" + kittyDone)
	expectEq(t, len(c.written), 0)
}

// zig: terminal/stream_terminal.zig: kitty clipboard invalid wdata chunk aborts with EINVAL
func TestKittyWriteInvalidData(t *testing.T) {
	c := newClip(t)
	c.feed(kittyWriteW, plainData+"SGVsbG8=\x1b\\")
	c.asks(plainData+"!!!bad!!!\x1b\\", status("EINVAL:id=w"))
	c.ok()
	c.asks(plainData + "V29ybGQ=\x1b\\" + kittyDone)
	expectEq(t, len(c.written), 0)
}

// zig: terminal/stream_terminal.zig: kitty clipboard wdata chunks split one base64 stream
func TestKittyWriteSplit(t *testing.T) {
	c := newClip(t)
	c.feed(kittyWrite)
	for _, s := range []string{"c29", "tZSBk", "YXRh"} {
		c.feed(plainData + s + "\x1b\\")
	}
	c.asks(kittyDone, status("DONE"))
	c.wrote(1, "text/plain", "some data")
}

// zig: terminal/stream_terminal.zig: kitty clipboard unpadded wdata stream aborts at commit
func TestKittyWriteUnpadded(t *testing.T) {
	c := newClip(t)
	c.asks(kittyWriteW + plainData + "SGVsbG8\x1b\\")
	c.asks(kittyDone, status("EINVAL:id=w"))
	expectEq(t, len(c.written), 0)
	c.ok()
}

// zig: terminal/stream_terminal.zig: kitty clipboard without write_pty still commits writes
func TestKittyWriteReadOnly(t *testing.T) {
	c := newClip(t)
	c.h.Effects.WritePTY = nil
	c.feed(kittyWrite, plainData+"R2hvc3Q=\x1b\\", kittyDone)
	c.wrote(1, "text/plain", "Ghost")
	c.feed("\x1b]5522;type=read\x1b\\")
	c.sent()
}

func ignoreDrop(dnd.DropEvent) {}

func dragged() dnd.Motion {
	return dnd.Motion{
		Position:   dnd.Position{CellX: 2, CellY: 1, PixelX: 20, PixelY: 18},
		Operations: dnd.Operations{Copy: true},
		MIMEs:      []string{"text/plain"},
	}
}

// zig: terminal/stream_terminal.zig: kitty dnd: ignored without drop effect
func TestDndIgnored(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b]72;t=q\x1b\\\x1b]72;t=a;text/plain\x1b\\")
	expect(t, h.tm.Dnd == nil)
	_, err := h.h.DropInput(dnd.DropLeave{})
	expectErr(t, err, kittydnd.ErrInactive)
	expectErr(t, h.h.DragInput(dnd.DragDropped{}), kittydnd.ErrInactive)
}

// zig: terminal/stream_terminal.zig: kitty dnd: query response
func TestDndQuery(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.h.Effects.Drop = ignoreDrop
	h.asks("\x1b]72;t=q:i=3\x1b\\", "\x1b]72;t=q:i=3\x1b\\")
}

// zig: terminal/stream_terminal.zig: kitty dnd: register, drop, and serve data from the effect
func TestDndDrop(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.h.Effects.Drop = func(e dnd.DropEvent) {
		for r, ok := e.(dnd.DataRequest); ok; r, ok = e.(dnd.DataRequest) {
			expectEq(t, r.MIME, "text/plain")
			_, err := h.h.DropInput(dnd.DropData{ID: r.ID, Bytes: []byte("hello")})
			noErr(t, err)
			e, err = h.h.DropInput(dnd.DropEnd{ID: r.ID})
			noErr(t, err)
		}
	}
	h.asks("\x1b]72;t=a;text/plain text/uri-list\x1b\\")
	e, err := h.h.DropInput(dnd.Drop{Motion: dragged()})
	noErr(t, err)
	expect(t, e == nil)
	h.sent("\x1b]72;t=M:x=2:y=1:X=20:Y=18:o=1:m=0;text/plain \x1b\\")
	h.asks("\x1b]72;t=r:x=1\x1b\\", "\x1b]72;t=r:x=1:m=0;aGVsbG8=\x1b\\", "\x1b]72;t=r:x=1\x1b\\")
	h.asks("\x1b]72;t=r\x1b\\")
	_, ok := h.tm.Dnd.Drop.Request()
	expect(t, !ok)
}

// zig: terminal/stream_terminal.zig: kitty dnd: state updates work without write_pty effect
func TestDndReadOnly(t *testing.T) {
	h := newHost(t, 80, 24)
	h.h.Effects.Drop = ignoreDrop
	h.feed("\x1b]72;t=q\x1b\\", "\x1b]72;t=a\x1b\\")
	expect(t, h.tm.Dnd != nil)
	h.feed("ok")
	h.text("ok")
}

// zig: terminal/stream_terminal.zig: kitty dnd: registration survives terminal reset
func TestDndReset(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.h.Effects.Drop = ignoreDrop
	h.feed("\x1b]72;t=a:i=5\x1b\\", "\x1b]72;t=m:o=1:m=1;text/pl\x1b\\")
	expect(t, h.tm.Dnd.Chunking.Active)
	h.feed("\x1bc")
	expect(t, h.tm.Dnd != nil)
	expect(t, !h.tm.Dnd.Chunking.Active)
	h.asks("\x1b]72;t=q\x1b\\", "\x1b]72;t=q\x1b\\")
}

// zig: terminal/stream_terminal.zig: kitty dnd: effect reports registration, acceptance, and conclusion
func TestDndEvents(t *testing.T) {
	h := newHost(t, 80, 24)
	var list []string
	h.h.Effects.Drop = func(e dnd.DropEvent) { list = append(list, fmt.Sprintf("%T%v", e, e)) }
	h.feed("\x1b]72;t=a;image/png text/plain\x1b\\")
	_, err := h.h.DropInput(dnd.Drop{Motion: dragged()})
	noErr(t, err)
	h.feed("\x1b]72;t=m:o=2;text/plain\x1b\\", "\x1b]72;t=r:o=2\x1b\\", "\x1b]72;t=A\x1b\\")
	expect(t, h.tm.Dnd == nil)
	expectSlice(t, list, []string{
		"dnd.Registration{true [image/png text/plain]}",
		"dnd.Acceptance{2 [text/plain]}",
		"dnd.Concluded{2}",
		"dnd.Registration{false []}",
	})
}

// zig: terminal/stream_terminal.zig: kitty dnd: drag offers refused without drag effect
func TestDndNoDrag(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.h.Effects.Drop = ignoreDrop
	h.asks("\x1b]72;t=o:x=1\x1b\\")
	expect(t, h.tm.Dnd == nil)
	h.asks("\x1b]72;t=P:x=-1\x1b\\", "\x1b]72;t=E:m=0;EPERM:drag out is not supported by this terminal\x1b\\")
}

// zig: terminal/stream_terminal.zig: kitty dnd: drops ignored without drop effect
func TestDndNoDrop(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.h.Effects.Drag = func(dnd.DragEvent) {}
	h.asks("\x1b]72;t=a;text/plain\x1b\\")
	expect(t, h.tm.Dnd == nil)
	h.asks("\x1b]72;t=q\x1b\\", "\x1b]72;t=q\x1b\\")
}

// zig: terminal/stream_terminal.zig: kitty dnd: effect reports drag start and data
func TestDndDrag(t *testing.T) {
	h := newHost(t, 80, 24)
	var list []dnd.DragEvent
	data := ""
	h.h.Effects.Drag = func(e dnd.DragEvent) {
		list = append(list, e)
		if d, ok := e.(dnd.Data); ok {
			expectEq(t, d.Index, 1)
			data += string(d.Bytes)
		}
	}
	h.feed("\x1b]72;t=o:x=1\x1b\\", "\x1b]72;t=o:o=1;text/plain text/html\x1b\\",
		"\x1b]72;t=p:x=0;aGVsbG8=\x1b\\", "\x1b]72;t=P:x=-1\x1b\\")
	expectEq(t, len(list), 2)
	expectEq(t, list[0], dnd.Offers{Enabled: true})
	start := list[1].(dnd.Start)
	expectEq(t, start.Operations, dnd.Operations{Copy: true})
	expectEq(t, len(start.Items), 2)
	expectEq(t, start.Items[0].MIME, "text/plain")
	expectEq(t, string(start.Items[0].Data), "hello")
	expectEq(t, start.Items[1].MIME, "text/html")
	expect(t, !start.Items[1].HasData)
	expectEq(t, len(start.Images), 0)

	noErr(t, h.h.DragInput(dnd.DragStarted{}))
	noErr(t, h.h.DragInput(dnd.DragRequest{Index: 1}))
	h.feed("\x1b]72;t=e:y=1:m=1;PGh0\x1b\\", "\x1b]72;t=e:y=1:m=1;bWw+\x1b\\")
	expectEq(t, list[len(list)-1].(dnd.Data).Status, dnd.DataPending)
	h.feed("\x1b]72;t=e:y=1:m=0\x1b\\")
	expectEq(t, data, "<html>")
	expectEq(t, list[len(list)-1].(dnd.Data).Status, dnd.DataComplete)
	expectEq(t, len(list), 5)
	h.feed("\x1b]72;t=E:y=-1\x1b\\")
	expectEq(t, list[len(list)-1], dnd.Cancel{})
}

// pasteOf returns a paste of a clipboard with pairs of a type and data. reads
// are the types that are read.
func pasteOf(reads *[]string, pairs ...string) Paste {
	p := Paste{Read: func(mime string) ([]byte, error) {
		*reads = append(*reads, mime)
		return []byte(pairs[slices.Index(pairs, mime)+1]), nil
	}}
	for i := 0; i < len(pairs); i += 2 {
		p.MIMEs = append(p.MIMEs, pairs[i])
	}
	return p
}

func textPaste(s string) Paste { return pasteOf(new([]string), "text/plain", s) }

func (p Paste) unsafe() Paste {
	p.AllowUnsafe = true
	return p
}

// pastes checks what is written.
func (h *host) pastes(p Paste, want string) {
	h.t.Helper()
	ok, err := h.h.Paste(p)
	noErr(h.t, err)
	expectEq(h.t, ok, want != "")
	h.sent(want)
}

func (h *host) refuses(p Paste, want error) {
	h.t.Helper()
	ok, err := h.h.Paste(p)
	expectErr(h.t, err, want)
	expect(h.t, !ok)
	h.sent()
}

// zig: terminal/stream_terminal.zig: paste: no write_pty effect is an error
func TestPasteReadOnly(t *testing.T) { newHost(t, 80, 24).refuses(textPaste("hello"), ErrNoWritePTY) }

// zig: terminal/stream_terminal.zig: paste: plain text converts newlines and strips unsafe bytes
func TestPaste(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.pastes(textPaste("hel\x1blo\nwor\x00ld").unsafe(), "hel lo\rwor ld")
	var reads []string
	h.pastes(pasteOf(&reads, "image/png", "\x89PNG", "UTF8_STRING", "hi", "text/plain", "ignored"), "hi")
	expectSlice(t, reads, []string{"UTF8_STRING"})
}

// zig: terminal/stream_terminal.zig: paste: unsafe text is refused unless allowed
func TestPasteUnsafe(t *testing.T) {
	h := newPTY(t, 80, 24)
	for _, s := range []string{"rm -rf /\n", "rm -rf /\r"} {
		h.refuses(textPaste(s), ErrUnsafePaste)
		h.pastes(textPaste(s).unsafe(), "rm -rf /\r")
	}
}

// zig: terminal/stream_terminal.zig: paste: bracketed paste frames the text
func TestPasteBracketed(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.feed("\x1b[?2004h")
	h.pastes(textPaste("hello\nworld"), "\x1b[200~hello\nworld\x1b[201~")
	h.pastes(textPaste("hello\r\nworld"), "\x1b[200~hello\r\nworld\x1b[201~")
	h.refuses(textPaste("he\x1b[201~llo"), ErrUnsafePaste)
	h.pastes(textPaste("he\x1b[201~llo").unsafe(), "\x1b[200~he [201~llo\x1b[201~")
}

// zig: terminal/stream_terminal.zig: paste: no text representation writes nothing
func TestPasteNoText(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.pastes(pasteOf(new([]string), "image/png", "\x89PNG"), "")
	h.pastes(Paste{}, "")
	h.pastes(textPaste(""), "")
}

// zig: terminal/stream_terminal.zig: paste: large text streams to the pty in chunks
func TestPasteLarge(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.feed("\x1b[?2004h")
	ok, err := h.h.Paste(textPaste(strings.Repeat("x", 10_000)))
	noErr(t, err)
	expect(t, ok)
	expectEq(t, h.writes, 3)
	h.sent("\x1b[200~", strings.Repeat("x", 10_000), "\x1b[201~")
}

// zig: terminal/stream_terminal.zig: paste: reader contents are read on demand
func TestPasteReads(t *testing.T) {
	c := newClip(t)
	var reads []string
	p := pasteOf(&reads, "image/png", "\x89PNG", "text/plain", "echo hi\nrm -rf /\n")
	c.refuses(p, ErrUnsafePaste)
	expectSlice(t, reads, []string{"text/plain"})
	reads = nil
	c.pastes(p.unsafe(), "echo hi\rrm -rf /\r")
	expectSlice(t, reads, []string{"text/plain"})

	reads = nil
	c.pastes(pasteOf(&reads, "text/plain", "hello world"), "hello world")
	c.pastes(pasteOf(&reads, "text/plain", ""), "")
	expectSlice(t, reads, []string{"text/plain", "text/plain"})

	// An event reads nothing.
	reads = nil
	c.tm.Modes.Set(mode.KittyPasteEvents, true)
	ok, err := c.h.Paste(pasteOf(&reads, "text/plain", "secret", "image/png", "\x89PNG"))
	noErr(t, err)
	expect(t, ok)
	expect(t, strings.Contains(string(c.out), ";dGV4dC9wbGFpbiBpbWFnZS9wbmcK\x1b\\"))
	expectEq(t, len(reads), 0)
}

// zig: terminal/stream_terminal.zig: paste: reader failure writes nothing
func TestPasteReadError(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.feed("\x1b[?2004h")
	failed := errors.New("failed")
	p := Paste{MIMEs: []string{"text/plain"}, Read: func(string) ([]byte, error) { return []byte("hello"), failed }}
	h.refuses(p, failed)
	h.refuses(p.unsafe(), failed)
}

// zig: terminal/stream_terminal.zig: paste: mode 5522 sends an event the program can read with
func TestPasteEvent(t *testing.T) {
	c := newClip(t)
	c.readResult.Contents = contents("text/plain", "Ghostty")
	c.feed("\x1b[?5522h\x1b[?2004h")
	p := pasteOf(new([]string), "text/plain", "secret", "image/png", "")
	event := func() string {
		ok, err := c.h.Paste(p)
		noErr(t, err)
		expect(t, ok)
		expectEq(t, c.writes, 1)
		rest, ok := strings.CutPrefix(string(c.out), "\x1b]5522;type=read:status=OK:pw=")
		expect(t, ok)
		pw, _, _ := strings.Cut(rest, "\x1b\\")
		expectEq(t, len(pw), base64.StdEncoding.EncodedLen(22))
		c.sent("\x1b]5522;type=read:status=OK:pw="+pw+"\x1b\\",
			"\x1b]5522;type=read:status=DATA:mime=Lg==:pw="+pw+";dGV4dC9wbGFpbiBpbWFnZS9wbmcK\x1b\\",
			"\x1b]5522;type=read:status=DONE:pw="+pw+"\x1b\\")
		return pw
	}
	pw := event()

	// The password can be used once.
	read := "\x1b]5522;type=read:pw=" + pw + ":name=UGFzdGUgZXZlbnQ=" + plainRead
	c.asks(read, "\x1b]5522;type=read:status=OK\x1b\\",
		"\x1b]5522;type=read:status=DATA:mime=dGV4dC9wbGFpbg==;R2hvc3R0eQ==\x1b\\",
		"\x1b]5522;type=read:status=DONE\x1b\\")
	expect(t, c.lastRead().Granted)
	expectEq(t, c.lastRead().Name, "Paste event")
	c.feed(read)
	expect(t, !c.lastRead().Granted)
	c.out, c.writes = nil, 0
	expect(t, event() != pw)
}

// zig: terminal/stream_terminal.zig: paste: mode 5522 reports the selection as primary
func TestPasteEventLocation(t *testing.T) {
	c := newClip(t)
	c.feed("\x1b[?5522h")
	for loc, n := range map[clipboard.Location]int{clipboard.Primary: 1, clipboard.Selection: 1, clipboard.Standard: 0} {
		p := textPaste("x")
		p.Location = loc
		_, err := c.h.Paste(p)
		noErr(t, err)
		expectEq(t, strings.Count(string(c.out), "loc=primary"), n)
		expectEq(t, strings.HasPrefix(string(c.out), "\x1b]5522;type=read:status=OK:loc=primary:pw="), n == 1)
		c.out = nil
	}
}

// zig: terminal/stream_terminal.zig: paste: mode 5522 without clipboard_read pastes text
func TestPasteNoEvent(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.feed("\x1b[?5522h")
	h.pastes(textPaste("hello"), "hello")
}

// zig: terminal/stream_terminal.zig: paste: text source never becomes an event
func TestPasteInsert(t *testing.T) {
	c := newClip(t)
	c.feed("\x1b[?5522h")
	c.pastes(PasteText("committed"), "committed")
}

// zig: terminal/stream_terminal.zig: paste: mode 5522 DECRQM requires clipboard read effect
func TestPasteEventMode(t *testing.T) {
	c := newClip(t)
	c.h.Effects.ClipboardRead = nil
	c.asks("\x1b[?5522$p", "\x1b[?5522;0$y")
	c.asks("\x1b[?5522h\x1b[?5522$p", "\x1b[?5522;0$y")
	expect(t, c.tm.Modes.Get(mode.KittyPasteEvents))
	c.h.Effects.ClipboardRead = c.onRead
	c.asks("\x1b[?5522$p", "\x1b[?5522;1$y")
	c.asks("\x1b[?5522l\x1b[?5522$p", "\x1b[?5522;2$y")
	expect(t, !c.tm.Modes.Get(mode.KittyPasteEvents))
	c.h.Effects.ClipboardRead = nil
	c.asks("\x1b[?5522$p", "\x1b[?5522;0$y")
}

// zig: terminal/stream_terminal.zig: full reset drops kitty clipboard grants
func TestResetGrants(t *testing.T) {
	c := newClip(t)
	read := "\x1b]5522;type=read:pw=cHc=:name=YXBw" + plainRead
	c.h.Grants.Grant("pw", kittyclipboard.DirectionRead, false)
	c.feed(read)
	expect(t, c.lastRead().Granted)
	c.feed("\x1bc", read)
	expect(t, !c.lastRead().Granted)
}

// zig: terminal/kitty/clipboard_write.zig: write: default limit when unset
func TestKittyWriteDefaultLimit(t *testing.T) {
	expectEq(t, NewHandler(newTerm(t, 1, 1)).KittyClipboardMaxBytes, 64*1024*1024)
}

// A read that is busy because 16 wait uses no grant: a one-time grant is still
// there for the read after. The types of a read that waits are its own.
func TestKittyReadPending(t *testing.T) {
	c := newClip(t)
	c.readResult.Status = clipboard.Pending
	c.h.Grants.Grant("otp", kittyclipboard.DirectionRead, true)
	for range maxPendingReads {
		c.asks("\x1b]5522;type=read" + plainRead)
	}
	c.asks("\x1b]5522;type=read:pw=b3Rw:name=YXBw"+plainRead, "\x1b]5522;type=read:status=EBUSY\x1b\\")
	expectEq(t, len(c.reads), maxPendingReads)
	c.lastRead().MIMEs[0] = "image/png"
	expect(t, c.h.AnswerClipboardRead(maxPendingReads, clipboard.ReadResult{
		Status: clipboard.Success, Contents: contents("text/plain", "a", "image/png", "b"),
	}))
	c.sent("\x1b]5522;type=read:status=OK\x1b\\",
		"\x1b]5522;type=read:status=DATA:mime=dGV4dC9wbGFpbg==;YQ==\x1b\\",
		"\x1b]5522;type=read:status=DONE\x1b\\")
	expect(t, !c.h.AnswerClipboardRead(maxPendingReads, clipboard.ReadResult{}))
	c.asks("\x1b]5522;type=read:pw=b3Rw:name=YXBw" + plainRead)
	expect(t, c.lastRead().Granted)
	expectEq(t, c.lastRead().ID, uint64(maxPendingReads+1))
}

// Only a read can wait. A write that would is denied.
func TestKittyWritePending(t *testing.T) {
	c := newClip(t)
	c.writeResult.Status = clipboard.Pending
	c.asks(kittyWrite+kittyDone, status("EPERM"))
	c.wrote(1)
}
