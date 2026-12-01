package dnd

import (
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/dnd"
	"github.com/akazwz/vtcore/internal/osc"
)

// harness has the state and what is sent to the program.
type harness struct {
	t      *testing.T
	state  *State
	sides  Sides
	limits Limits
	out    []byte
}

func newHarness(t *testing.T) *harness {
	return &harness{t: t, sides: Sides{Drop: true, Drag: true}, limits: DefaultLimits}
}

// do runs a command and checks the events.
func (h *harness) do(metadata, payload string, want ...Event) {
	h.t.Helper()
	h.doWith(osc.ST, metadata, payload, want...)
}

func (h *harness) doWith(term osc.Terminator, metadata, payload string, want ...Event) {
	h.t.Helper()
	got := HandleCommand(&h.state, &h.out, h.sides, h.limits,
		osc.KittyDnd{Metadata: metadata, Payload: payload, HasPayload: payload != "", Terminator: term})
	eq(h.t, got, want)
}

// sent checks what was sent since the last call.
func (h *harness) sent(want ...string) {
	h.t.Helper()
	eq(h.t, string(h.out), strings.Join(want, ""))
	h.out = nil
}

func (h *harness) active(want bool) {
	h.t.Helper()
	eq(h.t, h.state != nil, want)
}

func motion(mimes ...string) dnd.Motion {
	return dnd.Motion{Operations: dnd.Operations{Copy: true}, MIMEs: mimes}
}

// drop registers and drops.
func (h *harness) drop(mimes ...string) *DropTarget {
	h.do("t=a", "", EventRegistration)
	h.state.Drop.DragDrop(&h.out, motion(mimes...))
	h.out = nil
	return &h.state.Drop
}

func (h *harness) request() dnd.DataRequest {
	h.t.Helper()
	r, ok := h.state.Drop.Request()
	eq(h.t, ok, true)
	return r
}

func (h *harness) noRequest() {
	h.t.Helper()
	_, ok := h.state.Drop.Request()
	eq(h.t, ok, false)
}

func (h *harness) respond(id uint32, data string) {
	h.t.Helper()
	eq(h.t, h.state.Drop.RespondData(&h.out, id, []byte(data)), nil)
}

func (h *harness) end(id uint32) {
	h.t.Helper()
	eq(h.t, h.state.Drop.RespondEnd(&h.out, id), nil)
}

const (
	errPerm   = "\x1b]72;t=R:x=1:m=0;EPERM:drop data can only be requested after a drop\x1b\\"
	errBounds = ":m=0;ENOENT:drop data request index out of bounds\x1b\\"
)

// zig: terminal/kitty/dnd_test.zig: dnd: query response
func TestQuery(t *testing.T) {
	h := newHarness(t)
	h.do("t=q", "")
	h.sent("\x1b]72;t=q\x1b\\")
	h.active(false)
}

// zig: terminal/kitty/dnd_test.zig: dnd: query response echoes client id
func TestQueryClient(t *testing.T) {
	h := newHarness(t)
	h.do("t=q:i=31", "")
	h.sent("\x1b]72;t=q:i=31\x1b\\")
}

// zig: terminal/kitty/dnd_test.zig: dnd: register and unregister
func TestRegister(t *testing.T) {
	h := newHarness(t)
	h.do("t=a", "text/plain text/uri-list", EventRegistration)
	eq(t, h.state.Drop.RegisteredMIMEs(), []string{"text/plain", "text/uri-list"})

	// The machine is ignored.
	h.do("t=a:x=1", "1:deadbeef")
	h.active(true)

	// Again, with another list and with none.
	h.do("t=a", "image/png", EventRegistration)
	eq(t, h.state.Drop.RegisteredMIMEs(), []string{"image/png"})
	h.do("t=a", "", EventRegistration)
	eq(t, len(h.state.Drop.RegisteredMIMEs()), 0)

	h.do("t=A", "", EventRegistration)
	h.active(false)
	h.do("t=A", "")
	h.sent()
	h.active(false)
}

// zig: terminal/kitty/dnd_test.zig: dnd: no state before registration
func TestNoState(t *testing.T) {
	h := newHarness(t)
	h.do("t=m:o=1", "text/plain")
	h.do("t=r", "")
	h.sent()
	h.do("t=r:x=1", "")
	h.sent(errPerm)
	h.active(false)
}

// zig: terminal/kitty/dnd_test.zig: dnd: move event carries position, operations, and mime list
// zig: terminal/kitty/dnd_test.zig: dnd: move event echoes registration client id
func TestMove(t *testing.T) {
	h := newHarness(t)
	h.do("t=a", "text/plain", EventRegistration)
	m := motion("text/plain", "text/uri-list")
	m.Position = dnd.Position{CellX: 5, CellY: 3, PixelX: 100, PixelY: 60}
	eq(t, h.state.Drop.DragMove(&h.out, m), false)
	h.sent("\x1b]72;t=m:x=5:y=3:X=100:Y=60:o=1:m=0;text/plain text/uri-list \x1b\\")

	h = newHarness(t)
	h.do("t=a:i=7", "", EventRegistration)
	m = motion("text/plain")
	m.Position = dnd.Position{CellX: 1, CellY: 2, PixelX: 8, PixelY: 16}
	m.Operations.Move = true
	h.state.Drop.DragMove(&h.out, m)
	h.sent("\x1b]72;t=m:x=1:y=2:X=8:Y=16:o=3:i=7:m=0;text/plain \x1b\\")
}

// zig: terminal/kitty/dnd_test.zig: dnd: re-registration updates client id in place
func TestRegisterClient(t *testing.T) {
	h := newHarness(t)
	h.do("t=a:i=7", "", EventRegistration)
	s := h.state
	h.do("t=a:i=9", "", EventRegistration)
	eq(t, h.state == s, true)
	eq(t, s.Drop.ClientID, uint32(9))
}

// zig: terminal/kitty/dnd_test.zig: dnd: mime list sent on every move
func TestMoveList(t *testing.T) {
	h := newHarness(t)
	h.do("t=a", "", EventRegistration)
	for range 2 {
		h.state.Drop.DragMove(&h.out, motion("text/plain"))
		h.sent("\x1b]72;t=m:x=0:y=0:X=0:Y=0:o=1:m=0;text/plain \x1b\\")
	}
}

// zig: terminal/kitty/dnd_test.zig: dnd: leave event
// zig: terminal/kitty/dnd_test.zig: dnd: leave without hover sends nothing
func TestLeave(t *testing.T) {
	h := newHarness(t)
	h.do("t=a", "", EventRegistration)
	h.state.Drop.DragLeave(&h.out)
	h.sent()
	h.state.Drop.DragMove(&h.out, motion("text/plain"))
	h.out = nil
	h.state.Drop.DragLeave(&h.out)
	h.sent("\x1b]72;t=m:x=-1:y=-1\x1b\\")
}

// zig: terminal/kitty/dnd_test.zig: dnd: client acceptance recorded
func TestAccepted(t *testing.T) {
	h := newHarness(t)
	h.do("t=a", "", EventRegistration)
	_, ok := h.state.Drop.Accepted()
	eq(t, ok, false)
	h.do("t=m:o=1", "text/plain", EventAcceptance)
	h.sent()
	op, ok := h.state.Drop.Accepted()
	eq(t, ok, true)
	eq(t, op, dnd.Copy)

	h.do("t=m:o=0", "", EventAcceptance)
	op, ok = h.state.Drop.Accepted()
	eq(t, ok, true)
	eq(t, op, dnd.None)
}

// The list keeps its separators, which the source changes.
//
// zig: terminal/kitty/dnd_test.zig: dnd: chunked client acceptance
func TestAcceptedChunks(t *testing.T) {
	h := newHarness(t)
	h.do("t=a", "", EventRegistration)
	h.do("t=m:o=2:m=1", "text/pl")
	_, ok := h.state.Drop.Accepted()
	eq(t, ok, false)
	eq(t, len(h.state.Drop.AcceptedMIMEs()), 0)
	h.do("t=m:m=1", "ain text")
	h.do("t=m:m=0", "/html", EventAcceptance)
	op, _ := h.state.Drop.Accepted()
	eq(t, op, dnd.Move)
	eq(t, h.state.Drop.AcceptedMIMEs(), []string{"text/plain", "text/html"})
}

// zig: terminal/kitty/dnd_test.zig: dnd: drop and data serving round trip
func TestDrop(t *testing.T) {
	h := newHarness(t)
	h.do("t=a", "text/plain text/uri-list", EventRegistration)
	m := motion("text/uri-list", "text/plain")
	m.Position = dnd.Position{CellX: 4, CellY: 2, PixelX: 40, PixelY: 20}
	eq(t, h.state.Drop.DragDrop(&h.out, m), false)
	h.sent("\x1b]72;t=M:x=4:y=2:X=40:Y=20:o=1:m=0;text/uri-list text/plain \x1b\\")

	h.do("t=r:x=2", "", EventDataRequest)
	h.sent()
	r := h.request()
	eq(t, r.Index, 1)
	eq(t, r.MIME, "text/plain")
	h.respond(r.ID, "hello")
	h.end(r.ID)
	h.noRequest()
	h.sent("\x1b]72;t=r:x=2:m=0;aGVsbG8=\x1b\\", "\x1b]72;t=r:x=2\x1b\\")

	h.do("t=r:x=3", "")
	h.sent("\x1b]72;t=R:x=3", errBounds)

	// The end of the drop.
	h.do("t=r:o=1", "", EventConcludedCopy)
	h.sent()
	h.do("t=r:o=1", "")
	h.do("t=r:x=1", "")
	h.sent(errPerm)
}

// zig: terminal/kitty/dnd_test.zig: dnd: empty item served as a single end-of-data message
func TestEmptyData(t *testing.T) {
	h := newHarness(t)
	h.drop("text/plain")
	h.do("t=r:x=1", "", EventDataRequest)
	h.respond(h.request().ID, "")
	h.end(h.request().ID)
	h.sent("\x1b]72;t=r:x=1\x1b\\")
}

// zig: terminal/kitty/dnd_test.zig: dnd: data is sent as the embedder provides it
func TestDataPieces(t *testing.T) {
	h := newHarness(t)
	h.drop("text/plain")
	h.do("t=r:x=1", "", EventDataRequest)
	id := h.request().ID
	h.respond(id, "ab")
	h.sent("\x1b]72;t=r:x=1:m=0;YWI=\x1b\\")
	h.respond(id, "c")
	h.sent("\x1b]72;t=r:x=1:m=0;Yw==\x1b\\")
	h.end(id)
	h.sent("\x1b]72;t=r:x=1\x1b\\")
}

// zig: terminal/kitty/dnd_test.zig: dnd: read errors carry the request keys
func TestRespondError(t *testing.T) {
	h := newHarness(t)
	h.drop("text/plain")
	h.do("t=r:x=1", "", EventDataRequest)
	eq(t, h.state.Drop.RespondError(&h.out, h.request().ID, ErrnoEIO), nil)
	h.noRequest()
	h.sent("\x1b]72;t=R:x=1:m=0;EIO:drop data request failed to read data\x1b\\")
}

// zig: terminal/kitty/dnd_test.zig: dnd: requests are served in order
func TestRequestOrder(t *testing.T) {
	h := newHarness(t)
	h.drop("text/plain", "text/html")
	h.do("t=r:x=1", "", EventDataRequest)
	h.do("t=r:x=2", "")
	first := h.request()
	eq(t, first.MIME, "text/plain")
	h.respond(first.ID, "plain")
	h.end(first.ID)
	second := h.request()
	eq(t, second.MIME, "text/html")
	eq(t, second.ID != first.ID, true)
	h.respond(second.ID, "html")
	h.end(second.ID)
	h.noRequest()
	h.sent(
		"\x1b]72;t=r:x=1:m=0;cGxhaW4=\x1b\\", "\x1b]72;t=r:x=1\x1b\\",
		"\x1b]72;t=r:x=2:m=0;aHRtbA==\x1b\\", "\x1b]72;t=r:x=2\x1b\\",
	)
}

// zig: terminal/kitty/dnd_test.zig: dnd: errors are answered in queue order
func TestErrorOrder(t *testing.T) {
	h := newHarness(t)
	h.drop("text/plain")
	h.do("t=r:x=10", "")
	h.do("t=r:x=20", "")
	h.sent("\x1b]72;t=R:x=10", errBounds, "\x1b]72;t=R:x=20", errBounds)

	// After another request it waits.
	h.do("t=r:x=1", "", EventDataRequest)
	h.do("t=r:x=30", "")
	h.sent()
	h.end(h.request().ID)
	h.noRequest()
	h.sent("\x1b]72;t=r:x=1\x1b\\", "\x1b]72;t=R:x=30", errBounds)
}

// zig: terminal/kitty/dnd_test.zig: dnd: queue overflow returns EMFILE and ends the drop
func TestTooManyRequests(t *testing.T) {
	h := newHarness(t)
	h.drop("text/plain")
	h.do("t=m:o=1", "text/plain", EventAcceptance)
	h.do("t=r:x=1", "", EventDataRequest)
	for range maxRequests - 1 {
		h.do("t=r:x=1", "")
	}
	h.sent()
	id := h.request().ID
	h.do("t=r:x=1", "", EventConcludedCopy)
	h.sent("\x1b]72;t=R:x=1:m=0;EMFILE:too many drop data requests\x1b\\")
	h.noRequest()
	eq(t, h.state.Drop.RespondEnd(&h.out, id), ErrStale)
}

// zig: terminal/kitty/dnd_test.zig: dnd: replies to abandoned requests are stale
func TestStale(t *testing.T) {
	h := newHarness(t)
	d := h.drop("text/plain")
	h.do("t=r:x=1", "", EventDataRequest)
	id := h.request().ID
	h.do("t=r:o=0", "", EventConcludedNone)
	eq(t, d.RespondData(&h.out, id, []byte("x")), ErrStale)
	eq(t, d.RespondEnd(&h.out, id), ErrStale)
	eq(t, d.RespondError(&h.out, id, ErrnoEIO), ErrStale)
	h.sent()
}

// zig: terminal/kitty/dnd_test.zig: dnd: data request with no drop
func TestRequestBeforeDrop(t *testing.T) {
	h := newHarness(t)
	h.do("t=a", "", EventRegistration)
	h.state.Drop.DragMove(&h.out, motion("text/plain"))
	h.out = nil
	h.do("t=r:x=1", "")
	h.sent(errPerm)
}

// zig: terminal/kitty/dnd_test.zig: dnd: leave after drop is ignored
func TestLeaveAfterDrop(t *testing.T) {
	h := newHarness(t)
	h.drop("text/plain").DragLeave(&h.out)
	h.sent()
	h.do("t=r:x=1", "", EventDataRequest)
}

// zig: terminal/kitty/dnd_test.zig: dnd: new drag discards an unconcluded drop
func TestNewDrag(t *testing.T) {
	h := newHarness(t)
	d := h.drop("text/plain")
	h.do("t=r:x=1", "", EventDataRequest)
	id := h.request().ID
	eq(t, d.DragMove(&h.out, motion("text/plain")), true)
	h.out = nil
	eq(t, d.RespondEnd(&h.out, id), ErrStale)
	h.do("t=r:x=1", "")
	h.sent(errPerm)
}

// zig: terminal/kitty/dnd_test.zig: dnd: remote transfer requests refused
func TestRemote(t *testing.T) {
	h := newHarness(t)
	h.drop("text/plain", "text/uri-list")
	h.do("t=r:x=2:y=1", "")
	h.sent("\x1b]72;t=R:x=2:y=1:m=0;EINVAL:remote drop data is not supported\x1b\\")
	h.do("t=r:Y=2:x=1", "")
	h.sent("\x1b]72;t=R:x=1:Y=2:m=0;EINVAL:remote drop data is not supported\x1b\\")
}

// zig: terminal/kitty/dnd_test.zig: dnd: unregister ends a held drop
func TestUnregisterDrop(t *testing.T) {
	h := newHarness(t)
	h.drop("text/plain")
	h.do("t=A", "", EventConcludedNone, EventRegistration)
	h.active(false)
}

// zig: terminal/kitty/dnd_test.zig: dnd: chunked registration reuses first chunk metadata
func TestRegisterChunks(t *testing.T) {
	h := newHarness(t)
	h.do("t=a:i=4:m=1", "text/pla")
	h.active(true)
	h.do("t=q:m=0", "in", EventRegistration)
	h.sent()
	eq(t, h.state.Drop.ClientID, uint32(4))
	eq(t, h.state.Drop.RegisteredMIMEs(), []string{"text/plain"})
	h.do("t=q", "")
	h.sent("\x1b]72;t=q\x1b\\")
}

// zig: terminal/kitty/dnd_test.zig: dnd: malformed metadata ignored
func TestMalformed(t *testing.T) {
	h := newHarness(t)
	h.do("t=a:zz=1", "")
	h.do("x=1", "")
	h.sent()
	h.active(false)
}

// zig: terminal/kitty/dnd_test.zig: dnd: bel terminator echoed in responses
func TestTerminator(t *testing.T) {
	h := newHarness(t)
	h.doWith(osc.BEL, "t=q", "")
	h.sent("\x1b]72;t=q\x07")
	h.drop("text/plain")
	h.doWith(osc.BEL, "t=r:x=1", "", EventDataRequest)
	h.end(h.request().ID)
	h.sent("\x1b]72;t=r:x=1\x07")
}

// What a real program sent, as recorded by the source.
//
// zig: terminal/kitty/dnd_test.zig: dnd: kitten 0.47 conversation replay
func TestKittenDrop(t *testing.T) {
	const machine = "1:5cff8247c477900a8727e2281fe890252f8848f87c224dd8dd7fb6303e94ddbd"
	h := newHarness(t)
	h.do("t=a:m=0", "text/uri-list text/plain", EventRegistration)
	h.do("t=a:x=1:m=0", machine)
	h.do("t=A", "", EventRegistration)
	h.active(false)
	h.do("t=o:x=2", "")
	h.do("t=a:m=0", "text/uri-list text/plain", EventRegistration)
	h.do("t=a:x=1:m=0", machine)
	h.sent()
	h.active(true)

	m := motion("text/plain")
	m.Position = dnd.Position{CellX: 2, CellY: 1, PixelX: 20, PixelY: 18}
	h.state.Drop.DragMove(&h.out, m)
	h.sent("\x1b]72;t=m:x=2:y=1:X=20:Y=18:o=1:m=0;text/plain \x1b\\")
	h.do("t=m:o=1:m=0", "text/plain", EventAcceptance)
	h.sent()
	op, _ := h.state.Drop.Accepted()
	eq(t, op, dnd.Copy)
	h.state.Drop.DragDrop(&h.out, m)
	h.sent("\x1b]72;t=M:x=2:y=1:X=20:Y=18:o=1:m=0;text/plain \x1b\\")

	h.do("t=r:x=1", "", EventDataRequest)
	id := h.request().ID
	h.respond(id, "hello from ghostty\n")
	h.end(id)
	h.sent("\x1b]72;t=r:x=1:m=0;aGVsbG8gZnJvbSBnaG9zdHR5Cg==\x1b\\", "\x1b]72;t=r:x=1\x1b\\")
	h.do("t=r:o=1", "", EventConcludedCopy)
	h.sent()
	eq(t, h.state.Drop.dropped, false)
}

// zig: terminal/kitty/dnd_test.zig: dnd: large data served in chunks
func TestLargeData(t *testing.T) {
	h := newHarness(t)
	h.drop("application/octet-stream")
	h.do("t=r:x=1", "", EventDataRequest)
	id := h.request().ID
	h.respond(id, strings.Repeat("Z", maxChunkRaw+1))
	h.end(id)
	h.sent("\x1b]72;t=r:x=1:m=1;", strings.Repeat("Wlpa", 1024), "\x1b\\",
		"\x1b]72;t=r:x=1:m=0;Wg==\x1b\\", "\x1b]72;t=r:x=1\x1b\\")
}

// zig: terminal/kitty/dnd_test.zig: dnd: over-cap registration list never completes
func TestRegisterTooLong(t *testing.T) {
	h := newHarness(t)
	h.do("t=a", strings.Repeat("a", maxMIMEListBytes+1))
	h.active(true)
	eq(t, len(h.state.Drop.RegisteredMIMEs()), 0)

	// The source does not test the limit of answers.
	h.do("t=a", strings.Repeat("a", maxMIMEListBytes), EventRegistration)
	h.do("t=m:o=1", strings.Repeat("a", maxMIMEListBytes+1))
	_, ok := h.state.Drop.Accepted()
	eq(t, ok, false)
}

// zig: terminal/kitty/dnd_test.zig: dnd: drag out refused without drag support
func TestNoDrag(t *testing.T) {
	const refused = "EPERM:drag out is not supported by this terminal\x1b\\"
	h := newHarness(t)
	h.sides.Drag = false
	h.do("t=o:x=1", "")
	h.do("t=o:x=2", "")
	h.sent()
	h.active(false)
	h.do("t=o:x=1", "")
	h.do("t=o:o=3", "text/plain")
	h.sent("\x1b]72;t=E:m=0;", refused)
	h.do("t=P:x=-1:i=9", "")
	h.sent("\x1b]72;t=E:i=9:m=0;", refused)
	h.active(false)

	// The source does not test the others.
	h.do("t=p:x=0", "YQ==")
	h.sent("\x1b]72;t=E:m=0;", refused)
	for _, s := range []string{"t=e:y=0", "t=E:y=0", "t=k"} {
		h.do(s, "YQ==")
	}
	h.sent()
	h.do("t=a", "", EventRegistration)
}

// zig: terminal/kitty/dnd_test.zig: dnd: drops ignored without drop support
func TestNoDrop(t *testing.T) {
	h := newHarness(t)
	h.sides.Drop = false
	h.do("t=a", "text/plain")
	h.do("t=r:x=1", "")
	h.do("t=A", "")
	h.do("t=m:o=1", "")
	h.sent()
	h.active(false)
	h.do("t=q", "")
	h.sent("\x1b]72;t=q\x1b\\")
	h.do("t=o:x=1", "", EventOffers)
}

// zig: terminal/kitty/dnd_test.zig: dnd embed: drop input and follow-up events
func TestDropInput(t *testing.T) {
	h := newHarness(t)
	m := motion("text/plain")
	m.Position = dnd.Position{CellX: 1, CellY: 2, PixelX: 10, PixelY: 20}
	in := func(i dnd.DropInput) dnd.DropEvent {
		t.Helper()
		e, err := h.state.DropInput(&h.out, i)
		eq(t, err, nil)
		return e
	}
	event := func(e Event) dnd.DropEvent {
		t.Helper()
		v, ok := DropEvent(h.state, e)
		eq(t, ok, true)
		return v
	}
	h.do("t=q", "")
	h.out = nil
	h.do("t=a", "", EventRegistration)
	eq(t, event(EventRegistration).(dnd.Registration).Accepting, true)
	eq(t, in(dnd.Drop{Motion: m}), nil)
	h.sent("\x1b]72;t=M:x=1:y=2:X=10:Y=20:o=1:m=0;text/plain \x1b\\")

	// The answer to the first request leads to the second.
	h.do("t=r:x=1", "", EventDataRequest)
	h.do("t=r:x=1", "")
	first := event(EventDataRequest).(dnd.DataRequest)
	eq(t, in(dnd.DropData{ID: first.ID, Bytes: []byte("hi")}), nil)
	next := in(dnd.DropEnd{ID: first.ID}).(dnd.DataRequest)
	eq(t, next.ID != first.ID, true)
	for _, i := range []dnd.DropInput{dnd.DropEnd{ID: first.ID}, dnd.DropData{ID: first.ID}, dnd.DropFail{ID: first.ID}} {
		_, err := h.state.DropInput(&h.out, i)
		eq(t, err, ErrRejected)
	}
	eq(t, in(dnd.DropFail{ID: next.ID, Error: dnd.DropNotFound}), nil)
	h.sent("\x1b]72;t=r:x=1:m=0;aGk=\x1b\\", "\x1b]72;t=r:x=1\x1b\\",
		"\x1b]72;t=R:x=1:m=0;ENOENT:drop data request failed to read data\x1b\\")

	// A new drag ends the drop.
	eq(t, in(dnd.DropMove{Motion: m}), dnd.Concluded{Operation: dnd.None})
	h.sent("\x1b]72;t=m:x=1:y=2:X=10:Y=20:o=1:m=0;text/plain \x1b\\")

	// The source does not test the rest.
	eq(t, in(dnd.DropLeave{}), nil)
	h.sent("\x1b]72;t=m:x=-1:y=-1\x1b\\")
	for i, name := range []Errno{ErrnoEIO, ErrnoENOENT, ErrnoEPERM, ErrnoEFBIG, ErrnoENOMEM} {
		in(dnd.Drop{Motion: m})
		h.do("t=r:x=1", "", EventDataRequest)
		h.out = nil
		in(dnd.DropFail{ID: h.request().ID, Error: dnd.DropError(i)})
		h.sent("\x1b]72;t=R:x=1:m=0;" + string(name) + ":drop data request failed to read data\x1b\\")
	}
	h.do("t=m:o=2", "a b", EventAcceptance)
	eq(t, event(EventAcceptance), dnd.Acceptance{Operation: dnd.Move, MIMEs: []string{"a", "b"}})
	_, ok := DropEvent(h.state, EventDataRequest)
	eq(t, ok, false)
	eq(t, event(EventConcludedMove), dnd.Concluded{Operation: dnd.Move})
	for _, e := range []Event{EventAcceptance, EventDataRequest, EventOffers} {
		_, ok := DropEvent(nil, e)
		eq(t, ok, false)
	}
	e, ok := DropEvent(nil, EventRegistration)
	eq(t, ok, true)
	eq(t, e, dnd.Registration{})
	_, err := (&State{}).DropInput(&h.out, dnd.DropLeave{})
	eq(t, err, ErrInactive)
}
