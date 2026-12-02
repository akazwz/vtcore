package vtcore_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/akazwz/vtcore"
)

func TestRenderStateHighlightsLinksAndImages(t *testing.T) {
	o := vtcore.DefaultOptions(20, 4)
	o.Size.CellWidth = 10
	o.Size.CellHeight = 20
	o.KittyImageLimit = vtcore.DefaultKittyImageLimit
	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}

	// Row 0: OSC 8 link; Row 1: searchable word; Row 2: Kitty image placement.
	_, _ = tm.Write([]byte("\x1b]8;id=lnk1;https://example.com\x1b\\clickme\x1b]8;;\x1b\\\r\n"))
	_, _ = tm.Write([]byte("find needle here\r\n"))
	pixel := []byte{255, 0, 0, 255}
	b64 := base64.StdEncoding.EncodeToString(pixel)
	_, _ = tm.Write([]byte("\x1b_Ga=T,f=32,s=1,v=1,i=11,p=2;" + b64 + "\x1b\\"))

	// Select "here" on row 1.
	if !tm.Select(vtcore.Point{Area: vtcore.Active, X: 12, Y: 1}, vtcore.Point{Area: vtcore.Active, X: 15, Y: 1}, false) {
		t.Fatal("Select failed")
	}

	// Search for "needle".
	s := vtcore.NewSearch("needle")
	defer s.Close(tm)
	s.Run(tm)

	rs := vtcore.NewRenderState()
	rs.SetOverscan(1, 1)
	rs.Update(tm)
	rs.UpdateSearchHighlights(7, s)

	// 1. Verify OSC 8 LinkCells.
	linkCells := rs.LinkCells(2, 0)
	if len(linkCells) != len("clickme") {
		t.Fatalf("LinkCells len = %d, want %d (%+v)", len(linkCells), len("clickme"), linkCells)
	}
	if linkCells[0] != (vtcore.Point{Area: vtcore.Viewport, X: 0, Y: 0}) ||
		linkCells[len(linkCells)-1] != (vtcore.Point{Area: vtcore.Viewport, X: 6, Y: 0}) {
		t.Fatalf("unexpected LinkCells span: %+v", linkCells)
	}
	if got := rs.LinkCells(15, 0); len(got) != 0 {
		t.Fatalf("expected no link at (15,0), got %+v", got)
	}

	// 2. Verify selection and search highlights on row 1.
	vpRow1 := rs.Row(rs.ViewportStart() + 1)
	if sc, ec, ok := vpRow1.Selection(); !ok || sc != 12 || ec != 15 {
		t.Fatalf("row 1 selection = (%d,%d,%v), want (12,15,true)", sc, ec, ok)
	}
	hls := vpRow1.Highlights()
	if len(hls) != 1 || hls[0].Tag != 7 || hls[0].Range != [2]int{5, 10} {
		t.Fatalf("row 1 highlights = %+v, want [{Tag:7 Range:[5 10]}]", hls)
	}

	// 3. Verify Kitty image placement captured in RenderState.
	var placements []vtcore.RenderImagePlacement
	for pl := range rs.ImagePlacements() {
		placements = append(placements, pl)
	}
	if len(placements) != 1 || placements[0].ImageID != 11 || placements[0].Kitty.PlacementID != 2 || placements[0].Kitty.Kind != vtcore.RenderKittyFixed {
		t.Fatalf("unexpected RenderState placements: %+v", placements)
	}
	if rs.ImagePlacementsGeneration() == 0 {
		t.Fatal("expected non-zero ImagePlacementsGeneration")
	}
}

func TestKittyImageAnimationAdvance(t *testing.T) {
	o := vtcore.DefaultOptions(20, 4)
	o.Size.CellWidth = 10
	o.Size.CellHeight = 20
	o.KittyImageLimit = vtcore.DefaultKittyImageLimit
	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}

	frame1 := []byte{255, 0, 0, 255} // red
	frame2 := []byte{0, 255, 0, 255} // green
	b1 := base64.StdEncoding.EncodeToString(frame1)
	b2 := base64.StdEncoding.EncodeToString(frame2)

	// Transmit root frame (id=5), add frame 2 with gap 40ms, set root gap 40ms and start animation (s=3, v=1 infinite loop).
	_, _ = tm.Write([]byte("\x1b_Ga=T,f=32,s=1,v=1,i=5;" + b1 + "\x1b\\"))
	_, _ = tm.Write([]byte("\x1b_Ga=f,f=32,s=1,v=1,i=5,z=40;" + b2 + "\x1b\\"))
	_, _ = tm.Write([]byte("\x1b_Ga=a,i=5,r=1,z=40,s=3,v=1;\x1b\\"))

	img0, ok := tm.Image(5)
	if !ok || !bytes.Equal(img0.Data, frame1) {
		t.Fatalf("initial frame = %x (ok=%v), want %x", img0.Data, ok, frame1)
	}

	// Kick off animation clock at t=100ms.
	delay, playing := tm.AdvanceImageAnimations(100 * time.Millisecond)
	if !playing || delay <= 0 {
		t.Fatalf("first AdvanceImageAnimations = (%v, %v), want playing with positive delay", delay, playing)
	}

	// Advance past 40ms gap -> should display frame 2.
	delay2, playing2 := tm.AdvanceImageAnimations(150 * time.Millisecond)
	if !playing2 || delay2 <= 0 {
		t.Fatalf("second AdvanceImageAnimations = (%v, %v)", delay2, playing2)
	}
	img1, ok := tm.Image(5)
	if !ok || !bytes.Equal(img1.Data, frame2) {
		t.Fatalf("advanced frame = %x (ok=%v), want %x", img1.Data, ok, frame2)
	}
	if img1.Generation == img0.Generation {
		t.Fatal("expected image Generation to change after advancing frame")
	}
}

func TestSnapshotIncrementalWithLiveWriteAndSearch(t *testing.T) {
	o := vtcore.DefaultOptions(80, 2)
	o.ScrollbackBytes = -1
	src, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	const totalOld = 800
	for i := range totalOld {
		_, _ = src.Write([]byte(fmt.Sprintf("hit-%04d\r\n", i)))
	}

	var snap bytes.Buffer
	if err := src.EncodeSnapshot(&snap); err != nil {
		t.Fatal(err)
	}

	dec := vtcore.NewSnapshotDecoder(bytes.NewReader(snap.Bytes()))
	rt, err := dec.Ready(vtcore.DefaultSnapshotDecodeOptions())
	if err != nil {
		t.Fatal(err)
	}

	// Search while only READY active pages are loaded.
	s := vtcore.NewSearch("hit-")
	defer s.Close(rt)
	s.Run(rt)
	beforeLive := s.MatchesLen()
	if beforeLive == 0 || beforeLive >= totalOld {
		t.Fatalf("expected partial matches at READY, got %d (totalOld=%d)", beforeLive, totalOld)
	}

	// Write live output while history pages are still in flight.
	_, _ = rt.Write([]byte("hit-live\r\n"))
	s.Feed(rt, true)
	s.Run(rt)
	if s.MatchesLen() != beforeLive+1 {
		t.Fatalf("after live write MatchesLen = %d, want %d", s.MatchesLen(), beforeLive+1)
	}

	// Finish loading all prepended history pages.
	historyPages := 0
	for {
		prog, err := dec.Next(rt)
		if err != nil {
			t.Fatal(err)
		}
		if prog == nil {
			break
		}
		if prog.Kind == vtcore.SnapshotProgressPage && prog.Rows > 0 {
			historyPages++
		}
	}
	if historyPages == 0 {
		t.Fatal("expected at least one restored history page")
	}

	// Refresh search: must discover all old + live matches.
	s.Feed(rt, true)
	s.Run(rt)
	if got, want := s.MatchesLen(), totalOld+1; got != want {
		t.Fatalf("final MatchesLen = %d, want %d", got, want)
	}
}

func TestBoundaryAndInvalidInputs(t *testing.T) {
	// 1. Continuation disabled while inside an unfinished escape sequence.
	o := vtcore.Options{Size: vtcore.Size{Cols: 10, Rows: 2}}
	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	// Ground state succeeds even with ContinuationMaxBytes == 0.
	var okBuf bytes.Buffer
	if err := tm.EncodeSnapshot(&okBuf); err != nil {
		t.Fatalf("ground snapshot with disabled continuation failed: %v", err)
	}
	// Mid-CSI sequence must return ErrContinuationDisabled.
	_, _ = tm.Write([]byte("\x1b[31"))
	var failBuf bytes.Buffer
	if err := tm.EncodeSnapshot(&failBuf); !errors.Is(err, vtcore.ErrContinuationDisabled) {
		t.Fatalf("got %v, want ErrContinuationDisabled", err)
	}

	// 2. Invalid coordinates and Area values never panic.
	badPt := vtcore.Point{Area: vtcore.Area(99), X: -1, Y: -5}
	if tm.Select(badPt, badPt, false) || tm.SelectWord(badPt, nil) || tm.SelectLine(badPt, vtcore.SelectLineOptions{}) || tm.SelectOutput(badPt) {
		t.Fatal("expected invalid points to return false")
	}
	if _, ok := tm.Selection(vtcore.Area(99)); ok {
		t.Fatal("expected invalid area Selection to return false")
	}
	if _, ok := tm.Glyph(-1); ok {
		t.Fatal("expected negative rune Glyph to return false")
	}

	// 3. Search with nil terminal Close and empty/no-match queries.
	s := vtcore.NewSearch("nonexistent")
	s.Run(tm)
	if s.Select(tm, vtcore.SearchNext, vtcore.SearchScrollIfNeeded) {
		t.Fatal("expected Select false for no matches")
	}
	s.Close(nil)

	// 4. RenderState negative LinkCells and nil search highlights.
	rs := vtcore.NewRenderState()
	rs.Update(tm)
	rs.UpdateSearchHighlights(1, nil)
	if got := rs.LinkCells(-1, -1); got != nil {
		t.Fatalf("expected nil LinkCells for negative coords, got %+v", got)
	}

	// 5. Invalid Resize leaves terminal dimensions intact.
	if err := tm.Resize(vtcore.Size{Cols: 0, Rows: 2}); !errors.Is(err, vtcore.ErrInvalidSize) {
		t.Fatalf("got %v, want ErrInvalidSize", err)
	}
	if err := tm.Resize(vtcore.Size{Cols: 10, Rows: 2, CellWidth: -1}); !errors.Is(err, vtcore.ErrInvalidSize) {
		t.Fatalf("negative CellWidth got %v, want ErrInvalidSize", err)
	}
	if sz := tm.Size(); sz.Cols != 10 || sz.Rows != 2 {
		t.Fatalf("size mutated after invalid Resize: %+v", sz)
	}
}
