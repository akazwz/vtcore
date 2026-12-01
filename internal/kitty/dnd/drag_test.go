package dnd

import (
	"fmt"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/dnd"
)

// offer enables drags and builds an offer.
func (h *harness) offer(mimes string) *DragSource {
	h.t.Helper()
	enabled := h.state != nil && h.state.Drag.Enabled
	if enabled {
		h.do("t=o:x=1", "")
	} else {
		h.do("t=o:x=1", "", EventOffers)
	}
	h.do("t=o:o=1", mimes)
	h.out = nil
	return &h.state.Drag
}

// start starts the drag.
func (h *harness) start() {
	h.t.Helper()
	h.do("t=P:x=-1", "", EventDragStart)
	eq(h.t, h.state.Drag.StartResult(&h.out, ErrnoNone), nil)
	h.out = nil
}

func (h *harness) failed(s string) {
	h.t.Helper()
	h.sent("\x1b]72;t=E:m=0;", s, "\x1b\\")
}

func (h *harness) phase(p Phase) {
	h.t.Helper()
	eq(h.t, h.state.Drag.Phase(), p)
}

func (h *harness) present(i int, want string, ok bool) {
	h.t.Helper()
	b, got := h.state.Drag.Present(i)
	eq(h.t, got, ok)
	eq(h.t, string(b), want)
}

func (h *harness) take(i int, want string, status dnd.DataStatus, e Errno) {
	h.t.Helper()
	b, s, ge, err := h.state.Drag.TakeData(i)
	eq(h.t, err, nil)
	eq(h.t, string(b), want)
	eq(h.t, s, status)
	eq(h.t, ge, e)
}

const (
	red        = "/wAA/w=="
	notBuilt   = "EINVAL:cannot start drag as drag source is not being built"
	tooLarge   = "EINVAL:pre-sent data item idx too large"
	notStarted = "EINVAL:cannot process drag source item data as drag has not been started"
	badData    = "EINVAL:error while decoding base64 pre-sent data"
)

// zig: terminal/kitty/dnd_test.zig: dnd drag: enable and disable offers
func TestOffers(t *testing.T) {
	h := newHarness(t)
	h.do("t=o:x=1", "", EventOffers)
	h.do("t=o:x=1", "1:machine-id")
	eq(t, h.state.Drag.Enabled, true)
	h.do("t=o:x=2", "", EventOffers)
	h.do("t=o:x=2", "")
	h.sent()
	h.active(false)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: drops and drags share the state
func TestSharedState(t *testing.T) {
	h := newHarness(t)
	h.do("t=a", "", EventRegistration)
	h.do("t=o:x=1", "", EventOffers)
	s := h.state
	h.do("t=A", "", EventRegistration)
	eq(t, h.state == s, true)
	h.do("t=a", "", EventRegistration)
	h.do("t=o:x=2", "", EventOffers)
	eq(t, h.state == s, true)
	h.do("t=A", "", EventRegistration)
	h.active(false)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: offer without enabling
func TestOfferNotEnabled(t *testing.T) {
	h := newHarness(t)
	h.do("t=o:o=1", "text/plain")
	h.failed("EINVAL:cannot add drag source mimes as not offerring drag")
	h.active(false)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: offer needs operations
func TestOfferNoOperations(t *testing.T) {
	h := newHarness(t)
	h.do("t=o:x=1", "", EventOffers)
	h.do("t=o:o=0", "text/plain")
	h.failed("EINVAL:cannot add drag source mimes as allowed operations are not set")
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: offer mime list
func TestOffer(t *testing.T) {
	h := newHarness(t)
	h.do("t=o:x=1", "", EventOffers)
	h.do("t=o:o=3", "text/plain text/uri-list application/json")
	h.sent()
	h.phase(PhaseBuilding)
	eq(t, h.state.Drag.Operations(), dnd.Operations{Copy: true, Move: true})
	eq(t, h.state.Drag.MIMEs(), []string{"text/plain", "text/uri-list", "application/json"})
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: chunked offer
func TestOfferChunks(t *testing.T) {
	h := newHarness(t)
	h.do("t=o:x=1", "", EventOffers)
	h.do("t=o:o=1:m=1", "text/plain ")
	eq(t, len(h.state.Drag.MIMEs()), 0)
	h.do("t=o", "text/html")
	h.sent()
	eq(t, h.state.Drag.MIMEs(), []string{"text/plain", "text/html"})
	h.do("t=p:x=1", "aHRtbA==")
	h.sent()
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: over-cap offer
func TestOfferTooLong(t *testing.T) {
	h := newHarness(t)
	h.do("t=o:x=1", "", EventOffers)
	h.do("t=o:o=1", strings.Repeat("x", maxMIMEListBytes+1))
	h.failed("EFBIG:drag source mimes size too large")
	h.phase(PhaseNone)
	h.do("t=o:o=1", strings.Repeat("x", maxMIMEListBytes))
	h.sent()
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: second offer replaces the first
func TestOfferReplaced(t *testing.T) {
	h := newHarness(t)
	h.offer("text/plain")
	h.do("t=p:x=0", "Zmlyc3Q=")
	h.offer("text/html")
	eq(t, h.state.Drag.MIMEs(), []string{"text/html"})
	h.present(0, "", false)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: pre-sent data
func TestPresent(t *testing.T) {
	h := newHarness(t)
	h.offer("text/plain text/html image/png")
	h.do("t=p:x=0", "cGxhaW4gdGV4dCBkYXRh")
	h.do("t=p:x=1:m=1", "PGgxP")
	h.do("t=p:x=1", "mh0bWw8L2gxPg==")
	h.sent()
	h.present(0, "plain text data", true)
	h.present(1, "<h1>html</h1>", true)
	h.present(2, "", false)
	h.present(3, "", false)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: embedder limits pre-sent data and images
func TestPresentLimit(t *testing.T) {
	h := newHarness(t)
	h.limits.PresentBytes = 8
	h.offer("text/plain")
	h.do("t=p:x=0", "ZGF0YQ==")
	h.sent()
	h.do("t=p:x=0", "ZGF0YQ==")
	h.failed("EFBIG:too much pre-sent data")
	h.phase(PhaseNone)

	h.offer("text/plain")
	h.do("t=p:x=-1:y=32:X=1:Y=1", red)
	h.sent()
	h.do("t=p:x=-2:y=32:X=1:Y=1", red)
	h.failed("EFBIG:drag thumbnails too large")
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: pre-sent data errors
func TestPresentErrors(t *testing.T) {
	h := newHarness(t)
	h.do("t=p:x=0", "ZGF0YQ==")
	h.failed(tooLarge)
	h.offer("text/plain")
	h.do("t=p:x=5", "ZGF0YQ==")
	h.failed(tooLarge)
	h.do("t=p:x=0", "ZGF0YQ==")
	h.failed(tooLarge)
	h.offer("text/plain")
	h.do("t=p:x=0", "!@#$%^&*()")
	h.failed(badData)

	// The source does not test data after the start.
	h.offer("text/plain")
	h.start()
	h.do("t=p:x=0", "ZGF0YQ==", EventDragCancel)
	h.failed("EINVAL:drag source not being currently built, cannot add pre-sent data")
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: images
func TestImages(t *testing.T) {
	h := newHarness(t)
	d := h.offer("text/plain")
	h.do("t=p:x=-1:y=32:X=2:Y=1", "/wAA/wD/AP8=")
	h.do("t=p:x=-2:y=24:X=1:Y=1:m=1", "AA")
	h.do("t=p:x=-2", "D/")
	h.do("t=p:x=-3:y=0:X=0:Y=0:o=512", "8J+TgQ==")
	h.sent()
	eq(t, d.Images(), []Image{
		{32, 2, 1, 0, []byte("\xff\x00\x00\xff\x00\xff\x00\xff")},
		{24, 1, 1, 0, []byte("\x00\x00\xff")},
		{0, 0, 0, 512, []byte("📁")},
	})

	eq(t, d.CurrentImage(), 0)
	h.do("t=P:x=2", "")
	eq(t, d.CurrentImage(), 2)
	h.do("t=P:x=999", "")
	eq(t, d.CurrentImage(), -1)
	h.do("t=P:x=0", "")
	h.do("t=P:x=-1", "", EventDragStart)
	h.sent()
	eq(t, d.Images()[1], Image{32, 1, 1, 0, []byte("\x00\x00\xff\xff")})
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: image errors
func TestImageErrors(t *testing.T) {
	h := newHarness(t)
	h.do("t=p:x=-1:y=32:X=1:Y=1", red)
	h.failed("EINVAL:cannot add drag thumbnail as drag source not currently being built")
	for _, c := range [][3]string{
		{"t=p:x=-1:y=16:X=1:Y=1", "/wAA", "EINVAL:unknown drag thumbnail format"},
		{"t=p:x=-1:y=24:X=0:Y=2", "/wAA", "EINVAL:invalid drag thumbnail image dimensions"},
		{"t=p:x=-1:y=32:X=1:Y=1", "!@#$%^&*()", "EINVAL:could not base64 decode drag thumbnail data"},
		// The source does not test these.
		{"t=p:x=-1:y=24:X=2:Y=0", "/wAA", "EINVAL:invalid drag thumbnail image dimensions"},
		{"t=p:x=-1:y=256:X=1:Y=1", "/wAA", "EINVAL:unknown drag thumbnail format"},
		{"t=p:x=-2147483648:y=32:X=1:Y=1", red, "EFBIG:too many drag thumbnails"},
	} {
		h.offer("text/plain")
		h.do(c[0], c[1])
		h.failed(c[2])
	}

	// There are 14.
	h.offer("text/plain")
	for i := 1; i < 15; i++ {
		h.do(fmt.Sprintf("t=p:x=-%d:y=32:X=1:Y=1", i), red)
	}
	h.sent()
	h.do("t=p:x=-15:y=32:X=1:Y=1", red)
	h.failed("EFBIG:too many drag thumbnails")
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: image size checked at start
func TestImageSize(t *testing.T) {
	h := newHarness(t)
	h.offer("text/plain")
	h.do("t=p:x=-1:y=32:X=2:Y=2", "/wAA//8AAP8=")
	h.do("t=P:x=-1", "")
	h.failed("EINVAL:drag thumbnail size incorrect")
	h.offer("text/plain")
	h.do("t=p:x=-1:y=24:X=2:Y=2", "/wAA/wAAAAA=")
	h.do("t=P:x=-1", "")
	h.failed("EINVAL:drag thumbnail RGB data not correct size")

	// The source does not test images that are too large after they became
	// RGBA, and images without data.
	h.limits.PresentBytes = 16
	h.offer("text/plain")
	h.do("t=p:x=-1:y=24:X=4:Y=1", "AAAAAAAAAAAAAAAA")
	h.do("t=p:x=-2:y=32:X=1:Y=1", "")
	h.do("t=P:x=-1", "", EventDragStart)
	eq(t, len(h.state.Drag.Images()), 1)
	h.do("t=E:y=-1", "", EventDragCancel)

	h.limits.PresentBytes = 16
	h.offer("text/plain")
	h.do("t=p:x=-1:y=24:X=3:Y=1", "AAAAAAAAAAAA")
	h.limits.PresentBytes = 5
	h.do("t=P:x=-1", "")
	h.failed("EFBIG:too large a drag thumbnail")
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: start
func TestStart(t *testing.T) {
	h := newHarness(t)
	h.do("t=P:x=-1", "")
	h.failed(notBuilt)
	d := h.offer("text/plain")
	h.do("t=p:x=0", "aGVsbG8=")
	h.do("t=P:x=-1", "", EventDragStart)
	h.sent()
	h.phase(PhaseStarting)
	h.present(0, "hello", true)
	eq(t, d.StartResult(&h.out, ErrnoNone), nil)
	h.failed("OK")
	h.phase(PhaseStarted)
	h.present(0, "", false)
	eq(t, d.MIMEs(), []string{"text/plain"})
	eq(t, d.StartResult(&h.out, ErrnoNone), ErrWrongPhase)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: start refused by the OS
func TestStartRefused(t *testing.T) {
	h := newHarness(t)
	h.do("t=o:x=1", "", EventOffers)
	h.do("t=o:o=1:i=99", "text/plain")
	h.do("t=P:x=-1:i=99", "", EventDragStart)
	eq(t, h.state.Drag.StartResult(&h.out, ErrnoEPERM), nil)
	h.sent("\x1b]72;t=E:i=99:m=0;EPERM:permission to start drag denied, this can happen if the user has already released the drag or if the mouse has moved out of the window\x1b\\")
	h.phase(PhaseNone)
	eq(t, h.state.Drag.Enabled, true)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: gesture asks the client to offer a drag
func TestGesture(t *testing.T) {
	h := newHarness(t)
	h.do("t=o:x=1", "", EventOffers)
	p := dnd.Position{CellX: 3, CellY: 4, PixelX: 30, PixelY: 70}
	eq(t, h.state.Drag.Gesture(&h.out, p), nil)
	h.sent("\x1b]72;t=o:x=3:y=4:X=30:Y=70\x1b\\")
	eq(t, (&DragSource{}).Gesture(&h.out, p), ErrNotEnabled)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: reports to the client
func TestReport(t *testing.T) {
	h := newHarness(t)
	d := h.offer("text/plain text/html")
	d.Report(&h.out, dnd.DragDropped{})
	h.sent()
	h.start()
	d.Report(&h.out, dnd.DragAccepted{Index: 1})
	d.Report(&h.out, dnd.DragAccepted{Index: -1})
	d.Report(&h.out, dnd.DragOperation{Operation: dnd.Move})
	d.Report(&h.out, dnd.DragOperation{Operation: dnd.Copy})
	d.Report(&h.out, dnd.DragDropped{})
	h.phase(PhaseDropped)
	d.Report(&h.out, dnd.DragFinished{})
	h.sent("\x1b]72;t=e:x=1:y=1\x1b\\", "\x1b]72;t=e:x=1\x1b\\", "\x1b]72;t=e:x=2:o=2\x1b\\",
		"\x1b]72;t=e:x=2:o=1\x1b\\", "\x1b]72;t=e:x=3\x1b\\", "\x1b]72;t=e:x=4:y=0\x1b\\")
	h.phase(PhaseNone)
	eq(t, len(d.MIMEs()), 0)

	h.offer("text/plain")
	h.start()
	d.Report(&h.out, dnd.DragFinished{Canceled: true})
	h.sent("\x1b]72;t=e:x=4:y=1\x1b\\")
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: data requested during the drag
func TestData(t *testing.T) {
	h := newHarness(t)
	h.do("t=o:x=1", "", EventOffers)
	h.do("t=o:o=1:i=2", "text/plain text/html")
	h.start()
	d := &h.state.Drag

	// The request is sent once.
	eq(t, d.RequestData(&h.out, 1), nil)
	eq(t, d.RequestData(&h.out, 1), nil)
	h.sent("\x1b]72;t=e:x=5:y=1:i=2\x1b\\")
	eq(t, d.RequestData(&h.out, 2), ErrNotFound)

	h.do("t=e:y=1:m=1", "PGh0", EventDragData)
	h.take(1, "<ht", dnd.DataPending, ErrnoNone)
	h.do("t=e:y=1:m=1", "bWw+", EventDragData)
	h.do("t=e:y=1:m=0", "", EventDragData)
	h.take(1, "ml>", dnd.DataComplete, ErrnoNone)

	// Now again.
	eq(t, d.RequestData(&h.out, 1), nil)
	h.sent("\x1b]72;t=e:x=5:y=1:i=2\x1b\\")

	eq(t, d.RequestData(&h.out, 0), nil)
	h.out = nil
	h.do("t=E:y=0", "ENOENT:no such file", EventDragData)
	h.take(0, "", dnd.DataFailed, ErrnoENOENT)
	h.sent()

	// The source does not test other errors.
	for in, want := range map[string]Errno{"EPERM": ErrnoEPERM, "EFBIG:x": ErrnoEFBIG, "ENOSPC": ErrnoEIO, "": ErrnoEIO} {
		h.do("t=E:y=0", in, EventDragData)
		h.take(0, "", dnd.DataFailed, want)
	}
	_, _, _, err := d.TakeData(2)
	eq(t, err, ErrNotFound)
	_, _, _, err = (&DragSource{}).TakeData(0)
	eq(t, err, ErrNotFound)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: data before the drag started
func TestDataNotStarted(t *testing.T) {
	h := newHarness(t)
	h.offer("text/plain")
	h.do("t=e:y=0", "ZGF0YQ==")
	h.failed(notStarted)
	h.offer("text/plain")
	h.do("t=E:y=0", "EIO")
	h.failed(notStarted)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: buffered data is limited across all items
func TestDataLimit(t *testing.T) {
	h := newHarness(t)
	d := h.offer("text/plain text/html")
	h.start()
	h.do("t=e:y=0", "ZGF0YQ==", EventDragData)
	h.do("t=e:y=1", "ZGF0YQ==", EventDragData)
	eq(t, d.bufferedBytes, 8)
	h.take(0, "data", dnd.DataPending, ErrnoNone)
	eq(t, d.bufferedBytes, 4)
	eq(t, d.RequestData(&h.out, 1), nil)
	h.out = nil
	eq(t, d.bufferedBytes, 0)

	h.limits.BufferedBytes = 6
	h.do("t=e:y=0", "ZGF0YQ==", EventDragData)
	h.do("t=e:y=1", "ZGF0YQ==", EventDragCancel)
	h.failed("EFBIG:too much drag source item data")
	h.phase(PhaseNone)

	// The source does not test data that is not valid.
	h.offer("text/plain")
	h.start()
	h.do("t=e:y=0", "!", EventDragCancel)
	h.failed("EINVAL:failed to base64 decode drag source item data")
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: client cancels
func TestCancel(t *testing.T) {
	h := newHarness(t)
	h.offer("text/plain")
	h.do("t=E:y=-1", "")
	h.sent()
	h.do("t=P:x=-1", "")
	h.failed(notBuilt)

	h.offer("text/plain")
	h.start()
	h.do("t=E:y=-1", "", EventDragCancel)
	h.sent()
	h.phase(PhaseNone)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: disabling offers cancels the drag
func TestDisable(t *testing.T) {
	h := newHarness(t)
	h.offer("text/plain")
	h.start()
	h.do("t=o:x=2", "", EventDragCancel, EventOffers)
	h.sent()
	h.active(false)
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: errors during the drag cancel it
func TestDragErrors(t *testing.T) {
	h := newHarness(t)
	h.offer("text/plain")
	h.start()
	h.do("t=o:o=1", "text/html", EventDragCancel)
	h.failed("EINVAL:cannot add drag source mimes as drag source is not being built")
	h.phase(PhaseNone)
	h.offer("text/plain")
	h.start()
	h.do("t=e:y=3", "ZGF0YQ==", EventDragCancel)
	h.failed("EINVAL:cannot process drag source item data as item index is out of bounds")
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: image change during the drag
func TestChangeImage(t *testing.T) {
	h := newHarness(t)
	d := h.offer("text/plain")
	h.do("t=p:x=-1:y=32:X=1:Y=1", red)
	h.do("t=p:x=-2:y=32:X=1:Y=1", "AP8A/w==")
	h.start()
	eq(t, len(d.Images()), 0)
	h.do("t=P:x=1", "", EventDragImage)
	eq(t, d.CurrentImage(), 1)
}

// The source tests that memory is released, and this that the state is empty.
//
// zig: terminal/kitty/dnd_test.zig: dnd drag: freeing the offer releases everything
func TestFreeOffer(t *testing.T) {
	h := newHarness(t)
	d := h.offer("text/plain text/html")
	h.do("t=p:x=0", "cGFydGlhbA==")
	h.do("t=p:x=-1:y=32:X=1:Y=1", red)
	h.do("t=p:x=-2:y=100:X=1:Y=1", "iVBO")
	h.do("t=o:x=2", "", EventOffers)
	eq(t, *d, DragSource{limits: DefaultLimits})
	h.offer("text/plain")
	h.start()
	eq(t, h.state.Drag.RequestData(&h.out, 0), nil)
	h.do("t=e:y=0:m=1", "cGFydGlhbA==", EventDragData)
}

// What a real program sent, as recorded by the source.
//
// zig: terminal/kitty/dnd_test.zig: dnd drag: kitten 0.49 conversation replay
func TestKittenDrag(t *testing.T) {
	const machine = "1:336353752f4a4c9599d03e4196a20682cbba909067044416486329929abf09c3"
	h := newHarness(t)
	h.do("t=a:m=0", "text/uri-list", EventRegistration)
	h.do("t=a:x=1:m=0", machine)
	h.do("t=o:x=1:m=0", machine, EventOffers)
	h.sent()

	d := &h.state.Drag
	eq(t, d.Gesture(&h.out, dnd.Position{CellX: 2, CellY: 1, PixelX: 25, PixelY: 30}), nil)
	h.sent("\x1b]72;t=o:x=2:y=1:X=25:Y=30\x1b\\")
	h.do("t=o:o=3:m=0", "text/plain")
	h.do("t=p:x=-1:X=6:Y=1:m=0", "74Wc")
	h.do("t=p:x=-1:X=6:Y=1", "")
	h.do("t=P:x=-1", "", EventDragStart)
	h.sent()
	eq(t, d.MIMEs(), []string{"text/plain"})
	h.present(0, "", false)
	eq(t, d.Images(), []Image{{0, 6, 1, 0, []byte("")}})

	eq(t, d.StartResult(&h.out, ErrnoNone), nil)
	d.Report(&h.out, dnd.DragAccepted{Index: 0})
	d.Report(&h.out, dnd.DragOperation{Operation: dnd.Copy})
	d.Report(&h.out, dnd.DragDropped{})
	eq(t, d.RequestData(&h.out, 0), nil)
	h.sent("\x1b]72;t=E:m=0;OK\x1b\\", "\x1b]72;t=e:x=1:y=0\x1b\\", "\x1b]72;t=e:x=2:o=1\x1b\\",
		"\x1b]72;t=e:x=3\x1b\\", "\x1b]72;t=e:x=5:y=0\x1b\\")

	// The padding is missing.
	h.do("t=e:m=0", "ZHJhZ2dlZCBmcm9tIGtpdHRl", EventDragData)
	h.do("t=e:m=0", "bgo", EventDragData)
	h.do("t=e", "", EventDragData)
	h.take(0, "dragged from kitten\n", dnd.DataComplete, ErrnoNone)
	d.Report(&h.out, dnd.DragFinished{})
	h.sent("\x1b]72;t=e:x=4:y=0\x1b\\")
}

// zig: terminal/kitty/dnd_test.zig: dnd drag: unpadded pre-sent data and images end at start
func TestUnpadded(t *testing.T) {
	h := newHarness(t)
	d := h.offer("text/plain")
	h.do("t=p:x=0", "aGVsbG8gd29ybA")
	h.do("t=p:x=-1:y=32:X=1:Y=1", "AAAM/w")
	h.do("t=P:x=-1", "", EventDragStart)
	h.sent()
	h.present(0, "hello worl", true)
	eq(t, string(d.Images()[0].Data), "\x00\x00\x0c\xff")

	h.do("t=E:y=-1", "", EventDragCancel)
	h.offer("text/plain")
	h.do("t=p:x=0", "aGVsb")
	h.do("t=P:x=-1", "")
	h.failed(badData)

	// The source does not test an image.
	h.offer("text/plain")
	h.do("t=p:x=-1:y=32:X=1:Y=1", "aGVsb")
	h.do("t=P:x=-1", "")
	h.failed("EINVAL:could not base64 decode drag thumbnail data")
}

// zig: terminal/kitty/dnd_test.zig: dnd embed: drag input
func TestDragInput(t *testing.T) {
	h := newHarness(t)
	in := func(i dnd.DragInput) error { return h.state.DragInput(&h.out, i) }
	h.do("t=a", "", EventRegistration)
	eq(t, in(dnd.DragDropped{}), ErrInactive)
	h.do("t=o:x=1", "", EventOffers)
	eq(t, in(dnd.DragGesture{Position: dnd.Position{CellX: 3, CellY: 4, PixelX: 30, PixelY: 40}}), nil)
	h.sent("\x1b]72;t=o:x=3:y=4:X=30:Y=40\x1b\\")
	eq(t, in(dnd.DragStarted{}), ErrRejected)
	eq(t, in(dnd.DragRequest{}), ErrInactive)

	h.do("t=o:o=1", "text/plain")
	h.do("t=p:x=0", "aGk=")
	h.do("t=P:x=-1", "", EventDragStart)
	eq(t, h.events(EventDragStart), []dnd.DragEvent{dnd.Start{
		Operations: dnd.Operations{Copy: true},
		Items:      []dnd.Item{{MIME: "text/plain", Data: []byte("hi"), HasData: true}},
		Image:      -1,
	}})
	eq(t, in(dnd.DragStarted{Result: dnd.StartDenied}), nil)
	h.failed("EPERM:permission to start drag denied, this can happen if the user has already released the drag or if the mouse has moved out of the window")
}

func (h *harness) events(e Event) (list []dnd.DragEvent) {
	DragEvents(&h.state, e, func(e dnd.DragEvent) { list = append(list, e) })
	return list
}

// The source tests the other events only with a stream.
func TestDragEvents(t *testing.T) {
	h := newHarness(t)
	h.offer("a b")
	h.do("t=p:x=-1:y=24:X=1:Y=1", "AAAA")
	h.do("t=p:x=-2:y=100:X=1:Y=1", "iVBO")
	h.do("t=p:x=-3:y=0:o=7", "YQ==")
	h.do("t=P:x=1", "")
	h.do("t=P:x=-1", "", EventDragStart)
	eq(t, h.events(EventDragStart), []dnd.DragEvent{dnd.Start{
		Operations: dnd.Operations{Copy: true},
		Items:      []dnd.Item{{MIME: "a"}, {MIME: "b"}},
		Images: []dnd.Image{
			{Format: dnd.ImageRGBA, Width: 1, Height: 1, Data: []byte("\x00\x00\x00\xff")},
			{Format: dnd.ImagePNG, Width: 1, Height: 1, Data: []byte("\x89PN")},
			{Format: dnd.ImageText, Opacity: 7, Data: []byte("a")},
		},
		Image: 1,
	}})
	eq(t, h.state.DragInput(&h.out, dnd.DragStarted{}), nil)
	eq(t, h.state.DragInput(&h.out, dnd.DragRequest{Index: 1}), nil)
	h.do("t=P:x=9", "", EventDragImage)
	eq(t, h.events(EventDragImage), []dnd.DragEvent{dnd.ChangeImage{Image: 9}})
	h.do("t=e:y=1", "YWJj", EventDragData)
	h.do("t=E:y=0", "", EventDragData)
	eq(t, h.events(EventDragData), []dnd.DragEvent{
		dnd.Data{Index: 0, Status: dnd.DataFailed},
		dnd.Data{Index: 1, Bytes: []byte("abc")},
	})
	eq(t, len(h.events(EventDragData)), 0)
	h.do("t=e:y=1", "", EventDragData)
	eq(t, h.events(EventDragData), []dnd.DragEvent{dnd.Data{Index: 1, Status: dnd.DataComplete}})
	eq(t, h.events(EventDragCancel), []dnd.DragEvent{dnd.Cancel{}})
	eq(t, h.events(EventOffers), []dnd.DragEvent{dnd.Offers{Enabled: true}})

	// The state can be gone.
	h.do("t=o:x=2", "", EventDragCancel, EventOffers)
	h.active(false)
	eq(t, h.events(EventOffers), []dnd.DragEvent{dnd.Offers{}})
	eq(t, h.events(EventDragCancel), []dnd.DragEvent{dnd.Cancel{}})
	for _, e := range []Event{EventDragStart, EventDragImage, EventDragData} {
		eq(t, len(h.events(e)), 0)
	}
	for _, r := range []dnd.StartResult{dnd.StartDenied, dnd.StartFailed} {
		h.offer("a")
		h.do("t=P:x=-1", "", EventDragStart)
		eq(t, h.state.DragInput(&h.out, dnd.DragStarted{Result: r}), nil)
		eq(t, strings.Contains(string(h.out), "EIO:failed to start drag in OS"), r == dnd.StartFailed)
		h.out = nil
	}
}

// Leading zeros count as digits, a new list resets the limit of the data, and a
// drag leaves only once.
func TestMore(t *testing.T) {
	if _, ok := ParseMetadata("i=00000000001"); ok {
		t.Fatal("11 digits")
	}
	eq(t, parse(t, "i=0000000001").ClientID, uint32(1))

	h := newHarness(t)
	h.limits.PresentBytes = 8
	h.do("t=o:x=1", "", EventOffers)
	h.do("t=o:o=1", "a")
	h.do("t=p:x=0", "ZGF0YQ==")
	h.do("t=o:o=1:m=1", "a ")
	h.do("t=o", "b")
	h.do("t=p:x=1", "ZGF0YQ==")
	h.sent()

	h = newHarness(t)
	h.do("t=a", "", EventRegistration)
	h.state.Drop.DragMove(&h.out, motion("a"))
	h.out = nil
	h.state.Drop.DragLeave(&h.out)
	h.sent("\x1b]72;t=m:x=-1:y=-1\x1b\\")
	h.state.Drop.DragLeave(&h.out)
	h.sent()
}
