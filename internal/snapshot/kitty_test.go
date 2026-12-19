// Ported from Ghostty src/terminal/snapshot/kitty.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"reflect"
	"slices"
	"testing"

	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/render"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/sgr"
	"github.com/akazwz/vtcore/internal/stream"
	"github.com/akazwz/vtcore/internal/terminal"
)

func testKittyTerminal(t *testing.T, cols, rows int) *terminal.Terminal {
	t.Helper()
	tm, err := terminal.New(terminal.Options{
		Cols:               cols,
		Rows:               rows,
		DefaultCursorShape: screen.CursorBlock,
	})
	if err != nil {
		t.Fatal(err)
	}
	tm.WidthPx = uint32(cols) * 10
	tm.HeightPx = uint32(rows) * 20
	return tm
}

func testKittyFeed(tm *terminal.Terminal, data []byte) {
	st := stream.New(terminal.NewHandler(tm), stream.Options{})
	st.NextSlice(data)
}

func testKittyCommand(tm *terminal.Terminal, keys string, payload []byte) {
	enc := base64.StdEncoding.EncodeToString(payload)
	var buf bytes.Buffer
	buf.WriteString("\x1b_G")
	buf.WriteString(keys)
	if len(payload) > 0 {
		buf.WriteByte(';')
		buf.WriteString(enc)
	}
	buf.WriteString("\x1b\\")
	testKittyFeed(tm, buf.Bytes())
}

func testKittyPixels(n int, rgba [4]byte) []byte {
	out := make([]byte, n)
	for i := 0; i+4 <= n; i += 4 {
		copy(out[i:i+4], rgba[:])
	}
	return out
}

func testSnapshotEncode(t *testing.T, tm *terminal.Terminal) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Encode(&buf, tm, EncodeOptions{Continuation: Continuation{}}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testSnapshotDecode(data []byte, opts DecodeOptions) (*terminal.Terminal, error) {
	d, err := Decode(&oneByteReader{r: bytes.NewReader(data)}, opts)
	if err != nil {
		return nil, err
	}
	return d.Terminal, nil
}

var testKittyDecodeOpts = DecodeOptions{MaxContinuationBytes: 1024}

func expectKittyStorageEqual(t *testing.T, expectedTm, actualTm *terminal.Terminal, key screen.Key) {
	t.Helper()
	eScr := expectedTm.Screens.Get(key)
	aScr := actualTm.Screens.Get(key)
	eSt := eScr.KittyImages
	aSt := aScr.KittyImages

	if eSt.NextImageCounter() != aSt.NextImageCounter() ||
		eSt.NextPlacementCounter() != aSt.NextPlacementCounter() ||
		eSt.TotalBytes() != aSt.TotalBytes() {
		t.Fatalf("storage header mismatch: next=(%d,%d vs %d,%d) bytes=(%d vs %d)",
			eSt.NextImageCounter(), eSt.NextPlacementCounter(),
			aSt.NextImageCounter(), aSt.NextPlacementCounter(),
			eSt.TotalBytes(), aSt.TotalBytes())
	}

	if len(eSt.Images()) != len(aSt.Images()) {
		t.Fatalf("image count = %d, want %d", len(aSt.Images()), len(eSt.Images()))
	}
	for id, eImg := range eSt.Images() {
		aImg := aSt.ImageByID(id)
		if aImg == nil {
			t.Fatalf("missing image %d", id)
		}
		if eImg.Number != aImg.Number || eImg.Width != aImg.Width || eImg.Height != aImg.Height ||
			eImg.Format != aImg.Format || eImg.Transient != aImg.Transient || eImg.ImplicitID != aImg.ImplicitID ||
			eImg.PlacementCount() != aImg.PlacementCount() ||
			eImg.Data.Len() != aImg.Data.Len() || eImg.Data.Pending() != aImg.Data.Pending() {
			t.Fatalf("image %d metadata mismatch", id)
		}
		if eb, ok := eImg.Data.Bytes(); ok {
			ab, aok := aImg.Data.Bytes()
			if !aok || !bytes.Equal(eb, ab) {
				t.Fatalf("image %d pixels mismatch", id)
			}
		}
		if (eImg.Animation == nil) != (aImg.Animation == nil) {
			t.Fatalf("image %d animation presence mismatch", id)
		}
		if eImg.Animation != nil {
			ea, aa := eImg.Animation, aImg.Animation
			if ea.State != aa.State || ea.MaxLoops != aa.MaxLoops || ea.Loop != aa.Loop ||
				ea.Current != aa.Current || ea.RootGap != aa.RootGap || len(ea.Frames) != len(aa.Frames) {
				t.Fatalf("image %d animation mismatch", id)
			}
			for i := range ea.Frames {
				ef, af := ea.Frames[i], aa.Frames[i]
				if ef.Gap != af.Gap || ef.PendingLen != af.PendingLen || !bytes.Equal(ef.Data, af.Data) {
					t.Fatalf("image %d frame %d mismatch", id, i)
				}
			}
		}
	}

	if len(eSt.Placements()) != len(aSt.Placements()) {
		t.Fatalf("placement count = %d, want %d", len(aSt.Placements()), len(eSt.Placements()))
	}
	eGeom := graphics.Geometry{Cols: expectedTm.Cols, Rows: expectedTm.Rows, Width: expectedTm.WidthPx, Height: expectedTm.HeightPx}
	aGeom := graphics.Geometry{Cols: actualTm.Cols, Rows: actualTm.Rows, Width: actualTm.WidthPx, Height: actualTm.HeightPx}
	for k, ep := range eSt.Placements() {
		ap, ok := aSt.Placements()[k]
		if !ok {
			t.Fatalf("missing placement %+v", k)
		}
		if (ep.Pin != nil) != (ap.Pin != nil) || (ep.Relative != nil) != (ap.Relative != nil) {
			t.Fatalf("placement %+v location kind mismatch", k)
		}
		if ep.Pin != nil {
			ePt, _ := eScr.Pages.PointFromPin(point.Screen, *ep.Pin)
			aPt, _ := aScr.Pages.PointFromPin(point.Screen, *ap.Pin)
			if ePt != aPt {
				t.Fatalf("placement %+v pin point = %+v, want %+v", k, aPt, ePt)
			}
		}
		if ep.Relative != nil && *ep.Relative != *ap.Relative {
			t.Fatalf("placement %+v relative = %+v, want %+v", k, *ap.Relative, *ep.Relative)
		}
		if ep.OffsetX != ap.OffsetX || ep.OffsetY != ap.OffsetY ||
			ep.SourceX != ap.SourceX || ep.SourceY != ap.SourceY ||
			ep.SourceWidth != ap.SourceWidth || ep.SourceHeight != ap.SourceHeight ||
			ep.Columns != ap.Columns || ep.Rows != ap.Rows || ep.Z != ap.Z {
			t.Fatalf("placement %+v geometry fields mismatch", k)
		}
		eImg, aImg := eSt.ImageByID(k.Image), aSt.ImageByID(k.Image)
		ew, eh := ep.PixelSize(eImg, eGeom)
		aw, ah := ap.PixelSize(aImg, aGeom)
		if ew != aw || eh != ah {
			t.Fatalf("placement %+v pixel size mismatch", k)
		}
		ec, er := ep.GridSize(eImg, eGeom)
		ac, ar := ap.GridSize(aImg, aGeom)
		if ec != ac || er != ar {
			t.Fatalf("placement %+v grid size mismatch", k)
		}
		if ep.SourceRect(eImg) != ap.SourceRect(aImg) {
			t.Fatalf("placement %+v source rect mismatch", k)
		}
	}

	if (eSt.Loading() == nil) != (aSt.Loading() == nil) {
		t.Fatalf("loading presence mismatch")
	}
	if eSt.Loading() != nil {
		es := eSt.Loading().Snapshot()
		as := aSt.Loading().Snapshot()
		if es.Image.ID != as.Image.ID || es.Image.Number != as.Image.Number ||
			es.Image.Width != as.Image.Width || es.Image.Height != as.Image.Height ||
			es.Image.Format != as.Image.Format || es.Image.Compression != as.Image.Compression ||
			es.Image.Transient != as.Image.Transient || es.Image.ImplicitID != as.Image.ImplicitID ||
			!reflect.DeepEqual(es.Display, as.Display) ||
			!reflect.DeepEqual(es.FrameCmd, as.FrameCmd) ||
			es.Quiet != as.Quiet || es.Response != as.Response ||
			!bytes.Equal(es.Data, as.Data) {
			t.Fatalf("loading state mismatch")
		}
	}
}

func testKittyGolden(t *testing.T, tm *terminal.Terminal, name string) {
	t.Helper()
	fixture := mustLoadFixture(t, name+"-v1.hex")
	encoded := testSnapshotEncode(t, tm)
	expectFixtureEqual(t, fixtureSnapshot, name+"-v1.hex", fixture, encoded)

	restored, err := testSnapshotDecode(fixture, testKittyDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range allScreenKeys {
		if tm.Screens.Get(key) == nil {
			continue
		}
		expectKittyStorageEqual(t, tm, restored, key)
	}

	reencoded := testSnapshotEncode(t, restored)
	if !bytes.Equal(reencoded, fixture) {
		t.Fatalf("%s re-encoded snapshot differs from golden", name)
	}
}

func testKittyPlacedTerminal(t *testing.T) *terminal.Terminal {
	t.Helper()
	tm := testKittyTerminal(t, 4, 2)
	pixels := testKittyPixels(256, [4]byte{255, 0, 0, 255})
	testKittyCommand(tm, "a=T,f=32,s=8,v=8,i=1,c=2,r=1,C=1,q=2", pixels)
	if len(tm.Screens.Active().KittyImages.Placements()) != 1 {
		t.Fatalf("expected 1 placement")
	}
	return tm
}

func testKittyVirtualTerminal(t *testing.T) *terminal.Terminal {
	t.Helper()
	tm := testKittyTerminal(t, 4, 2)
	pixels := testKittyPixels(16, [4]byte{0, 0, 255, 255})
	testKittyCommand(tm, "a=T,U=1,f=32,s=2,v=2,i=3,c=2,r=1,q=2", pixels)
	tm.SetAttribute(sgr.Attribute{Kind: sgr.Fg256, Index: 3})
	testKittyFeed(tm, []byte("\U0010EEEE\u0305\u0305\U0010EEEE\u0305\u030D"))
	return tm
}

func testKittyHistoryTerminal(t *testing.T) *terminal.Terminal {
	t.Helper()
	tm := testKittyTerminal(t, 2, 2)
	primary := tm.Screens.Get(screen.Primary)
	b := pagelist.NewBuilder(pagelist.Options{Cols: 2, Rows: 2})
	for _, ch := range []uint32{'A', 'B', 'C'} {
		p := b.AllocatePage(page.NewCapacity(2, 2))
		p.Size.Rows = 2
		_, cell := p.RowAndCell(0, 0)
		*cell = page.NewCell(ch)
	}
	pages, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	pin, _ := pages.Pin(point.Active.At(0, 0))
	tracked := pages.TrackPin(pin)
	repl := &screen.Screen{
		Pages:       pages,
		Cursor:      screen.Cursor{Shape: screen.CursorBlock, Pin: tracked},
		Charset:     screen.DefaultCharsetState,
		KittyImages: graphics.NewStorage(),
	}
	repl.KittyImages.SetLimit(pages, primary.KittyImages.Limit())
	tm.Screens.Replace(screen.Primary, repl)
	return tm
}

func testKittyPlace(t *testing.T, tm *terminal.Terminal, node *pagelist.Node, imgID, placingID uint32, y, x int) {
	t.Helper()
	s := tm.Screens.Active()
	pin := s.Pages.TrackPin(pagelist.Pin{Node: node, Y: y, X: x})
	if err := s.KittyImages.AddPlacement(s.Pages, imgID, placingID, graphics.Placement{
		Pin:     pin,
		Columns: 1,
		Rows:    1,
	}); err != nil {
		t.Fatal(err)
	}
}

func testKittyHistoryPlacedTerminal(t *testing.T) *terminal.Terminal {
	t.Helper()
	tm := testKittyHistoryTerminal(t)
	pixels := testKittyPixels(4, [4]byte{9, 9, 9, 255})
	testKittyCommand(tm, "a=t,f=32,s=1,v=1,i=4,q=2", pixels)
	oldest := tm.Screens.Active().Pages.First()
	newestHist := oldest.Next()
	testKittyPlace(t, tm, oldest, 4, 1, 1, 1)
	testKittyPlace(t, tm, newestHist, 4, 2, 0, 0)
	testKittyPlace(t, tm, newestHist.Next(), 4, 3, 1, 0)
	testKittyCommand(tm, "a=p,i=4,p=9,P=4,Q=1,H=1,q=2", nil)
	if len(tm.Screens.Active().KittyImages.Placements()) != 4 {
		t.Fatalf("expected 4 placements, got %d", len(tm.Screens.Active().KittyImages.Placements()))
	}
	return tm
}

func testKittyAnimationTerminal(t *testing.T) *terminal.Terminal {
	t.Helper()
	tm := testKittyTerminal(t, 4, 2)
	testKittyCommand(tm, "a=T,f=32,s=2,v=1,i=5,C=1,q=2", testKittyPixels(8, [4]byte{255, 0, 0, 255}))
	testKittyCommand(tm, "a=f,i=5,f=32,s=2,v=1,z=50,q=2", testKittyPixels(8, [4]byte{0, 255, 0, 255}))
	testKittyCommand(tm, "a=f,i=5,f=32,s=1,v=1,z=70,q=2", testKittyPixels(4, [4]byte{0, 0, 255, 255}))
	testKittyCommand(tm, "a=a,i=5,r=1,z=30,q=2", nil)
	testKittyCommand(tm, "a=a,i=5,c=2,q=2", nil)
	testKittyCommand(tm, "a=a,i=5,s=3,v=3,q=2", nil)
	anim := tm.Screens.Active().KittyImages.ImageByID(5).Animation
	if anim == nil || anim.State != graphics.Running || anim.FrameCount() != 3 || anim.Current != 1 {
		t.Fatalf("unexpected animation state: %+v", anim)
	}
	return tm
}

type testRecordSpan struct {
	start int
	end   int
	tag   RecordTag
}

func splitSnapshotRecords(data []byte) []testRecordSpan {
	var out []testRecordSpan
	off := EnvelopeLen
	for off < len(data) {
		tag := RecordTag(binary.LittleEndian.Uint16(data[off : off+2]))
		l := int(binary.LittleEndian.Uint32(data[off+2 : off+6]))
		end := off + RecordHeaderLen + l
		out = append(out, testRecordSpan{start: off, end: end, tag: tag})
		off = end
	}
	return out
}

func isKittyRecordTag(tag RecordTag) bool {
	return tag == TagKittyImageStorage || tag == TagKittyImagePayload || tag == TagKittyImagePagePlacements
}

func stripKittyRecords(data []byte) []byte {
	recs := splitSnapshotRecords(data)
	var out bytes.Buffer
	out.Write(data[:recs[0].start])
	for _, r := range recs {
		if isKittyRecordTag(r.tag) {
			continue
		}
		out.Write(data[r.start:r.end])
	}
	return out.Bytes()
}

func writeRawRecord(w io.Writer, tag uint16, payload []byte) {
	crc := crc32.Update(crc32cPrefix(RecordTag(tag), uint32(len(payload))), crc32cTable, payload)
	_ = (RecordHeader{Tag: RecordTag(tag), PayloadLen: uint32(len(payload)), CRC32C: crc}).encode(w)
	_, _ = w.Write(payload)
}

func insertUnknownRecordsEverywhere(data []byte) []byte {
	recs := splitSnapshotRecords(data)
	var out bytes.Buffer
	out.Write(data[:recs[0].start])
	for i, r := range recs {
		payload := bytes.Repeat([]byte{byte(i)}, i%8)
		writeRawRecord(&out, uint16(0x4000+i), payload)
		out.Write(data[r.start:r.end])
	}
	return out.Bytes()
}

// zig: terminal/snapshot/kitty.zig: golden snapshot with one placed RGBA image
func TestKittyGoldenPlacedRGBAImage(t *testing.T) {
	tm := testKittyPlacedTerminal(t)
	testKittyGolden(t, tm, "kitty-placed")
}

// zig: terminal/snapshot/kitty.zig: golden snapshot with a source rectangle and offsets
func TestKittyGoldenSourceRectAndOffsets(t *testing.T) {
	tm := testKittyTerminal(t, 4, 2)
	pixels := testKittyPixels(64, [4]byte{0, 255, 0, 255})
	testKittyCommand(tm, "a=T,f=32,s=4,v=4,i=2,p=7,x=1,y=1,w=2,h=2,X=3,Y=4,z=-5,C=1,q=2", pixels)
	testKittyGolden(t, tm, "kitty-source-rect")
}

// zig: terminal/snapshot/kitty.zig: golden snapshot with a virtual placement
func TestKittyGoldenVirtualPlacement(t *testing.T) {
	tm := testKittyVirtualTerminal(t)
	testKittyGolden(t, tm, "kitty-virtual")
}

// zig: terminal/snapshot/kitty.zig: golden snapshot with a relative chain rooted at a pinned placement
func TestKittyGoldenRelativeChain(t *testing.T) {
	tm := testKittyTerminal(t, 4, 3)
	pixels := testKittyPixels(4, [4]byte{1, 2, 3, 4})
	testKittyCommand(tm, "a=t,f=32,s=1,v=1,i=1,q=2", pixels)
	testKittyCommand(tm, "a=t,f=32,s=1,v=1,i=2,q=2", pixels)
	testKittyCommand(tm, "a=p,i=1,C=1,q=2", nil)
	testKittyCommand(tm, "a=p,i=2,p=5,P=1,H=1,V=1,q=2", nil)
	testKittyCommand(tm, "a=p,i=1,p=6,P=2,Q=5,H=-1,V=1,q=2", nil)
	if len(tm.Screens.Active().KittyImages.Placements()) != 3 {
		t.Fatalf("expected 3 placements")
	}
	testKittyGolden(t, tm, "kitty-relative")
}

// zig: terminal/snapshot/kitty.zig: golden snapshot with placements in history
func TestKittyGoldenPlacementsInHistory(t *testing.T) {
	tm := testKittyHistoryPlacedTerminal(t)
	testKittyGolden(t, tm, "kitty-history")
}

// zig: terminal/snapshot/kitty.zig: golden snapshot with a running three-frame animation
func TestKittyGoldenRunningThreeFrameAnimation(t *testing.T) {
	tm := testKittyAnimationTerminal(t)
	testKittyGolden(t, tm, "kitty-animation")
}

var testKittyLoadingPixels = testKittyPixels(16, [4]byte{7, 7, 7, 255})

const testKittyLoadingCut = 6

// zig: terminal/snapshot/kitty.zig: golden snapshot with an in-progress chunked load
func TestKittyGoldenInProgressChunkedLoad(t *testing.T) {
	tm := testKittyTerminal(t, 4, 2)
	testKittyCommand(tm, "a=T,f=32,s=2,v=2,i=6,c=1,r=1,q=2,m=1", testKittyLoadingPixels[:testKittyLoadingCut])
	if tm.Screens.Active().KittyImages.Loading() == nil {
		t.Fatalf("expected active loading")
	}
	testKittyGolden(t, tm, "kitty-loading")
}

// zig: terminal/snapshot/kitty.zig: golden snapshot with an image on the alternate screen
func TestKittyGoldenImageOnAlternateScreen(t *testing.T) {
	tm := testKittyTerminal(t, 4, 2)
	testKittyCommand(tm, "a=T,f=32,s=1,v=1,i=1,C=1,q=2", testKittyPixels(4, [4]byte{1, 1, 1, 255}))
	tm.SwitchScreen(screen.Alternate)
	testKittyCommand(tm, "a=T,f=24,s=1,v=1,i=1,C=1,q=2", []byte{2, 2, 2})
	testKittyGolden(t, tm, "kitty-alternate")
}

// zig: terminal/snapshot/kitty.zig: a terminal without images encodes no Kitty graphics records
func TestKittyTerminalWithoutImagesEncodesNoKittyRecords(t *testing.T) {
	tm := testKittyTerminal(t, 4, 2)
	before := testSnapshotEncode(t, tm)
	for _, r := range splitSnapshotRecords(before) {
		if isKittyRecordTag(r.tag) {
			t.Fatalf("unexpected kitty record %v", r.tag)
		}
	}

	testKittyCommand(tm, "a=t,f=32,s=1,v=1,i=1,q=2", testKittyPixels(4, [4]byte{1, 2, 3, 4}))
	testKittyCommand(tm, "a=t,f=32,s=1,v=1,I=4,q=2", testKittyPixels(4, [4]byte{1, 2, 3, 4}))
	testKittyCommand(tm, "a=p,i=1,C=1,q=2", nil)
	if len(tm.Screens.Active().KittyImages.Images()) != 2 {
		t.Fatalf("expected 2 images")
	}
	testKittyFeed(tm, []byte("\x1b_Ga=d,d=I,i=1,q=2\x1b\\\x1b_Ga=d,d=N,I=4,q=2\x1b\\"))
	if len(tm.Screens.Active().KittyImages.Images()) != 0 || tm.Screens.Active().KittyImages.NextPlacementCounter() == 0 {
		t.Fatalf("expected empty images with nonzero counter")
	}
	after := testSnapshotEncode(t, tm)
	if !bytes.Equal(before, after) {
		t.Fatalf("encoded bytes differed after deleting all images")
	}
}

// zig: terminal/snapshot/kitty.zig: Kitty graphics records are skipped without Kitty graphics support
func TestKittyRecordsSkippedWithoutKittySupport(t *testing.T) {
	names := []string{
		"kitty-placed-v1.hex",
		"kitty-source-rect-v1.hex",
		"kitty-virtual-v1.hex",
		"kitty-relative-v1.hex",
		"kitty-history-v1.hex",
		"kitty-animation-v1.hex",
		"kitty-loading-v1.hex",
		"kitty-alternate-v1.hex",
	}
	for _, name := range names {
		fx := mustLoadFixture(t, name)
		stripped := stripKittyRecords(fx)
		if len(stripped) >= len(fx) {
			t.Fatalf("%s: stripped not smaller", name)
		}
		restored, err := testSnapshotDecode(stripped, testKittyDecodeOpts)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		reencoded := testSnapshotEncode(t, restored)
		if !bytes.Equal(stripped, reencoded) {
			t.Fatalf("%s: re-encoded stripped snapshot differs", name)
		}
	}
}

// zig: terminal/snapshot/kitty.zig: golden snapshot with an unknown record in every position
func TestKittyGoldenUnknownRecordInEveryPosition(t *testing.T) {
	histFx := mustLoadFixture(t, "kitty-history-v1.hex")
	unkFx := mustLoadFixture(t, "unknown-records-v1.hex")
	expected := insertUnknownRecordsEverywhere(histFx)
	expectFixtureEqual(t, fixtureSnapshot, "unknown-records-v1.hex", unkFx, expected)

	restored, err := testSnapshotDecode(unkFx, testKittyDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	reencoded := testSnapshotEncode(t, restored)
	if !bytes.Equal(histFx, reencoded) {
		t.Fatalf("reencoded differs from history fixture")
	}

	// Incremental decoder matches.
	dec := NewDecoder(bytes.NewReader(unkFx))
	d, err := dec.Ready(testKittyDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	for {
		prog, err := dec.Next(d.Terminal)
		if err != nil {
			t.Fatal(err)
		}
		if prog == nil {
			break
		}
	}
	if !bytes.Equal(reencoded, testSnapshotEncode(t, d.Terminal)) {
		t.Fatalf("incremental decode mismatch")
	}

	// Corrupted unknown record fails CRC in every position.
	for _, r := range splitSnapshotRecords(unkFx) {
		if r.tag.Known() {
			continue
		}
		corrupt := append([]byte(nil), unkFx...)
		corrupt[r.start] ^= 1
		if _, err := testSnapshotDecode(corrupt, testKittyDecodeOpts); !errors.Is(err, ErrInvalidChecksum) {
			t.Fatalf("unknown record at %d: got %v, want ErrInvalidChecksum", r.start, err)
		}
	}
}

// zig: terminal/snapshot/kitty.zig: decode with a smaller limit keeps the newest images
func TestKittyDecodeWithSmallerLimitKeepsNewestImages(t *testing.T) {
	tm := testKittyTerminal(t, 4, 3)
	pixels := testKittyPixels(64, [4]byte{5, 5, 5, 255})
	testKittyCommand(tm, "a=T,f=32,s=4,v=4,i=1,p=1,C=1,q=2", pixels)
	testKittyCommand(tm, "a=T,f=32,s=4,v=4,i=2,p=1,C=1,q=2", pixels)
	testKittyCommand(tm, "a=T,f=32,s=4,v=4,i=3,p=1,C=1,q=2", pixels)
	testKittyCommand(tm, "a=p,i=3,p=2,P=1,Q=1,H=1,q=2", nil)
	encoded := testSnapshotEncode(t, tm)

	lim150 := 150
	restored, err := testSnapshotDecode(encoded, DecodeOptions{KittyImageStorageLimit: &lim150})
	if err != nil {
		t.Fatal(err)
	}
	st := restored.Screens.Active().KittyImages
	if st.Limit() != 150 || len(st.Images()) != 2 || st.ImageByID(1) != nil || st.TotalBytes() != 128 {
		t.Fatalf("smaller limit storage state mismatch")
	}
	if b, ok := st.ImageByID(2).Data.Bytes(); !ok || !bytes.Equal(b, pixels) {
		t.Fatalf("image 2 pixels mismatch")
	}
	if b, ok := st.ImageByID(3).Data.Bytes(); !ok || !bytes.Equal(b, pixels) {
		t.Fatalf("image 3 pixels mismatch")
	}
	if len(st.Placements()) != 2 {
		t.Fatalf("placements = %d, want 2", len(st.Placements()))
	}
	for k := range st.Placements() {
		if k.Image == 1 {
			t.Fatalf("evicted image 1 placement survived")
		}
	}

	lim10 := 10
	empty, err := testSnapshotDecode(encoded, DecodeOptions{KittyImageStorageLimit: &lim10})
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Screens.Active().KittyImages.Images()) != 0 || empty.Screens.Active().KittyImages.TotalBytes() != 0 {
		t.Fatalf("tiny limit should keep 0 images")
	}
}

// zig: terminal/snapshot/kitty.zig: incremental decode restores images at READY and payloads after
func TestKittyIncrementalDecodeRestoresImagesAtReadyAndPayloadsAfter(t *testing.T) {
	tm := testKittyAnimationTerminal(t)
	testKittyCommand(tm, "a=T,f=32,s=8,v=8,i=9,C=1,q=2", testKittyPixels(256, [4]byte{3, 3, 3, 255}))
	encoded := testSnapshotEncode(t, tm)

	dec := NewDecoder(bytes.NewReader(encoded))
	d, err := dec.Ready(testKittyDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	restored := d.Terminal

	counts := d.Kitty[screen.Primary]
	if counts.Images != 2 || counts.PendingBytes != 256+3*8 || d.Kitty[screen.Alternate].Images != 0 {
		t.Fatalf("kitty counts = %+v", d.Kitty)
	}
	st := restored.Screens.Active().KittyImages
	if st.TotalBytes() != tm.Screens.Active().KittyImages.TotalBytes() ||
		!st.ImageByID(5).Data.Pending() || !st.ImageByID(5).RenderData().Pending() ||
		len(st.Placements()) != 2 {
		t.Fatalf("READY storage mismatch")
	}
	if _, playing := st.AnimationTick(0); playing {
		t.Fatalf("animation should not play while pending")
	}

	expected := []struct {
		id, frame uint32
		bytes     int
	}{
		{5, 2, 8},
		{9, 1, 256},
		{5, 1, 8},
		{5, 3, 8},
	}
	for i, e := range expected {
		prog, err := dec.Next(restored)
		if err != nil || prog == nil || prog.Kind != ProgressImageKind ||
			prog.Image != (ProgressImage{Key: screen.Primary, ImageID: e.id, Frame: e.frame, Bytes: e.bytes}) {
			t.Fatalf("step %d: got (%+v, %v), want %+v", i, prog, err, e)
		}
		_, playing := st.AnimationTick(1000)
		if playing != (i == len(expected)-1) {
			t.Fatalf("step %d: playing=%v, want %v", i, playing, i == len(expected)-1)
		}
	}
	if prog, err := dec.Next(restored); err != nil || prog != nil {
		t.Fatalf("expected nil after finish, got (%+v, %v)", prog, err)
	}
	expectKittyStorageEqual(t, tm, restored, screen.Primary)
}

// zig: terminal/snapshot/kitty.zig: a payload for an image replaced after READY is dropped
func TestKittyPayloadForReplacedImageAfterReadyIsDropped(t *testing.T) {
	tm := testKittyPlacedTerminal(t)
	encoded := testSnapshotEncode(t, tm)

	dec := NewDecoder(bytes.NewReader(encoded))
	d, err := dec.Ready(testKittyDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	restored := d.Terminal

	live := testKittyPixels(4, [4]byte{0, 0, 0, 255})
	testKittyCommand(restored, "a=t,f=32,s=1,v=1,i=1,q=2", live)

	prog, err := dec.Next(restored)
	if err != nil || prog == nil || prog.Kind != ProgressImageKind || prog.Image.ImageID != 1 || prog.Image.Bytes != 0 {
		t.Fatalf("got (%+v, %v)", prog, err)
	}
	if prog, err := dec.Next(restored); err != nil || prog != nil {
		t.Fatalf("expected finish, got (%+v, %v)", prog, err)
	}

	st := restored.Screens.Active().KittyImages
	if b, ok := st.ImageByID(1).Data.Bytes(); !ok || !bytes.Equal(b, live) || st.TotalBytes() != 4 {
		t.Fatalf("live image overwritten")
	}
}

// zig: terminal/snapshot/kitty.zig: a dropped history page drops its placements
func TestKittyDroppedHistoryPageDropsItsPlacements(t *testing.T) {
	tm := testKittyHistoryPlacedTerminal(t)
	encoded := testSnapshotEncode(t, tm)

	// Unchanged: all history placements restored with their pages.
	{
		dec := NewDecoder(bytes.NewReader(encoded))
		d, err := dec.Ready(testKittyDecodeOpts)
		if err != nil {
			t.Fatal(err)
		}
		rs := d.Terminal
		st := rs.Screens.Active().KittyImages
		if len(st.Placements()) != 1 {
			t.Fatalf("at READY placements = %d, want 1", len(st.Placements()))
		}
		if p, err := dec.Next(rs); err != nil || p == nil || p.Kind != ProgressImageKind {
			t.Fatalf("expected image payload first")
		}
		if p, err := dec.Next(rs); err != nil || p == nil || p.Kind != ProgressPageKind || p.Page.Rows != 2 || len(st.Placements()) != 2 {
			t.Fatalf("newest history page mismatch")
		}
		if p, err := dec.Next(rs); err != nil || p == nil || p.Kind != ProgressPageKind || p.Page.Rows != 2 || len(st.Placements()) != 4 {
			t.Fatalf("oldest history page mismatch")
		}
		if p, err := dec.Next(rs); err != nil || p != nil {
			t.Fatalf("expected finish")
		}
		expectKittyStorageEqual(t, tm, rs, screen.Primary)
	}

	// After resize: history pages and placements dropped, FINISH still validates.
	{
		dec := NewDecoder(bytes.NewReader(encoded))
		d, err := dec.Ready(testKittyDecodeOpts)
		if err != nil {
			t.Fatal(err)
		}
		rs := d.Terminal
		if err := rs.Resize(terminal.Resize{Cols: 3, Rows: 2}); err != nil {
			t.Fatal(err)
		}
		pages := 0
		for {
			prog, err := dec.Next(rs)
			if err != nil {
				t.Fatal(err)
			}
			if prog == nil {
				break
			}
			if prog.Kind == ProgressPageKind {
				if prog.Page.Rows != 0 {
					t.Fatalf("dropped page rows = %d, want 0", prog.Page.Rows)
				}
				pages++
			}
		}
		if pages != 2 {
			t.Fatalf("pages = %d, want 2", pages)
		}
		for k := range rs.Screens.Active().KittyImages.Placements() {
			if k.ID != (graphics.PlacementID{External: true, ID: 3}) {
				t.Fatalf("unexpected surviving placement %+v", k)
			}
		}
	}
}

// zig: terminal/snapshot/kitty.zig: an image placed only in history arrives with its page
func TestKittyImagePlacedOnlyInHistoryArrivesWithItsPage(t *testing.T) {
	tm := testKittyHistoryTerminal(t)
	testKittyCommand(tm, "a=t,f=32,s=1,v=1,i=4,q=2", testKittyPixels(4, [4]byte{9, 9, 9, 255}))
	testKittyCommand(tm, "a=t,f=32,s=1,v=1,i=5,q=2", testKittyPixels(4, [4]byte{7, 7, 7, 255}))
	testKittyPlace(t, tm, tm.Screens.Active().Pages.First(), 4, 1, 1, 1)
	encoded := testSnapshotEncode(t, tm)

	var afterReadyTags []RecordTag
	afterReady := false
	for _, r := range splitSnapshotRecords(encoded) {
		if afterReady {
			afterReadyTags = append(afterReadyTags, r.tag)
		}
		if r.tag == TagReady {
			afterReady = true
		}
	}
	wantTags := []RecordTag{
		TagHistory,
		TagPage,
		TagPage,
		TagKittyImagePagePlacements,
		TagKittyImagePayload,
		TagKittyImagePayload,
		TagFinish,
	}
	if !slices.Equal(afterReadyTags, wantTags) {
		t.Fatalf("tags after READY = %v, want %v", afterReadyTags, wantTags)
	}

	dec := NewDecoder(bytes.NewReader(encoded))
	d, err := dec.Ready(testKittyDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	rs := d.Terminal
	st := rs.Screens.Active().KittyImages
	if len(st.Placements()) != 0 {
		t.Fatalf("expected 0 placements at READY")
	}
	for range 2 {
		if p, err := dec.Next(rs); err != nil || p == nil || p.Kind != ProgressPageKind {
			t.Fatalf("expected history page")
		}
	}
	if len(st.Placements()) != 1 || !st.ImageByID(4).Data.Pending() {
		t.Fatalf("expected placement before payload")
	}
	first, err := dec.Next(rs)
	if err != nil || first == nil || first.Kind != ProgressImageKind || first.Image.ImageID != 4 || first.Image.Bytes != 4 {
		t.Fatalf("first payload = (%+v, %v)", first, err)
	}
	second, err := dec.Next(rs)
	if err != nil || second == nil || second.Kind != ProgressImageKind || second.Image.ImageID != 5 {
		t.Fatalf("second payload = (%+v, %v)", second, err)
	}
	if p, err := dec.Next(rs); err != nil || p != nil {
		t.Fatalf("expected finish")
	}
	expectKittyStorageEqual(t, tm, rs, screen.Primary)
}

// zig: terminal/snapshot/kitty.zig: history placements restore onto compressed history pages
func TestKittyHistoryPlacementsRestoreOntoCompressedHistoryPages(t *testing.T) {
	tm := testKittyHistoryPlacedTerminal(t)
	encoded := testSnapshotEncode(t, tm)

	restored, err := testSnapshotDecode(encoded, DecodeOptions{
		MaxContinuationBytes: 1024,
		CompressHistory:      true,
	})
	if err != nil {
		t.Fatal(err)
	}
	expectKittyStorageEqual(t, tm, restored, screen.Primary)
	if len(restored.Screens.Active().KittyImages.Placements()) != 4 {
		t.Fatalf("expected 4 placements")
	}
}

// zig: terminal/snapshot/kitty.zig: a restored in-progress load continues the chunked transmission
func TestKittyRestoredInProgressLoadContinuesChunkedTransmission(t *testing.T) {
	tm := testKittyTerminal(t, 4, 2)
	testKittyCommand(tm, "a=T,f=32,s=2,v=2,i=6,c=1,r=1,q=2,m=1", testKittyLoadingPixels[:testKittyLoadingCut])

	restored, err := testSnapshotDecode(mustLoadFixture(t, "kitty-loading-v1.hex"), testKittyDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []*terminal.Terminal{tm, restored} {
		testKittyCommand(target, "m=0", testKittyLoadingPixels[testKittyLoadingCut:])
		st := target.Screens.Active().KittyImages
		if st.Loading() != nil || len(st.Placements()) != 1 {
			t.Fatalf("chunked load did not complete cleanly")
		}
		if b, ok := st.ImageByID(6).Data.Bytes(); !ok || !bytes.Equal(b, testKittyLoadingPixels) {
			t.Fatalf("completed pixels mismatch")
		}
	}
	expectKittyStorageEqual(t, tm, restored, screen.Primary)
}

// zig: terminal/snapshot/kitty.zig: a payload with fewer pixels than it declares fails
func TestKittyPayloadWithFewerPixelsThanDeclaredFails(t *testing.T) {
	fx := mustLoadFixture(t, "kitty-placed-v1.hex")
	recs := splitSnapshotRecords(fx)
	var payload testRecordSpan
	for _, r := range recs {
		if r.tag == TagKittyImagePayload {
			payload = r
			break
		}
	}

	var short bytes.Buffer
	short.Write(fx[:payload.start])
	body := fx[payload.start+RecordHeaderLen : payload.end-1]
	writeRawRecord(&short, uint16(TagKittyImagePayload), body)
	short.Write(fx[payload.end:])

	if _, err := testSnapshotDecode(short.Bytes(), testKittyDecodeOpts); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("got %v, want ErrUnexpectedEOF", err)
	}
}

// zig: terminal/snapshot/kitty.zig: completing a placeholder image's payload updates the render state
func TestKittyCompletingPlaceholderImageUpdatesRenderState(t *testing.T) {
	tm := testKittyVirtualTerminal(t)
	encoded := testSnapshotEncode(t, tm)

	dec := NewDecoder(bytes.NewReader(encoded))
	d, err := dec.Ready(testKittyDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	rs := d.Terminal

	var state render.State
	state.Update(rs)
	it := state.ImagePlacementIterator()
	if pl, ok := it.Next(); !ok || pl.ImageID != 3 || !pl.Pending {
		t.Fatalf("pending image placement = (%+v, %v), want image 3 pending", pl, ok)
	}

	gen := rs.Screens.Active().KittyImages.Generation()
	prog, err := dec.Next(rs)
	if err != nil || prog == nil || prog.Kind != ProgressImageKind || prog.Image.Bytes != 16 {
		t.Fatalf("payload progress = (%+v, %v)", prog, err)
	}
	if rs.Screens.Active().KittyImages.Generation() == gen {
		t.Fatalf("storage generation did not advance")
	}
	state.Update(rs)
	it = state.ImagePlacementIterator()
	pl, ok := it.Next()
	if !ok || pl.ImageID != 3 || pl.Cols != 2 || pl.Pending {
		t.Fatalf("render placement = (%+v, %v)", pl, ok)
	}
	if _, more := it.Next(); more {
		t.Fatalf("expected only 1 render placement")
	}
}

func moveKittyPayload(data []byte, pos int) []byte {
	recs := splitSnapshotRecords(data)
	var payload testRecordSpan
	for _, r := range recs {
		if r.tag == TagKittyImagePayload {
			payload = r
			break
		}
	}
	var out bytes.Buffer
	out.Write(data[:recs[0].start])
	idx := 0
	for _, r := range recs {
		if r.tag == TagKittyImagePayload {
			continue
		}
		if idx == pos {
			out.Write(data[payload.start:payload.end])
		}
		out.Write(data[r.start:r.end])
		idx++
	}
	return out.Bytes()
}

// zig: terminal/snapshot/kitty.zig: a payload may come anywhere after READY
func TestKittyPayloadMayComeAnywhereAfterReady(t *testing.T) {
	tm := testKittyHistoryPlacedTerminal(t)
	encoded := testSnapshotEncode(t, tm)

	var others []RecordTag
	for _, r := range splitSnapshotRecords(encoded) {
		if r.tag != TagKittyImagePayload {
			others = append(others, r.tag)
		}
	}
	readyIdx := slices.Index(others, TagReady)
	finishIdx := len(others) - 1
	if others[finishIdx] != TagFinish {
		t.Fatalf("last record not FINISH")
	}

	for pos := readyIdx + 1; pos <= finishIdx; pos++ {
		moved := moveKittyPayload(encoded, pos)
		if others[pos] == TagKittyImagePagePlacements {
			if _, err := testSnapshotDecode(moved, testKittyDecodeOpts); !errors.Is(err, ErrUnexpectedRecordTag) {
				t.Fatalf("pos=%d: got %v, want ErrUnexpectedRecordTag", pos, err)
			}
			continue
		}
		restored, err := testSnapshotDecode(moved, testKittyDecodeOpts)
		if err != nil {
			t.Fatalf("pos=%d: %v", pos, err)
		}
		expectKittyStorageEqual(t, tm, restored, screen.Primary)
	}

	// Golden check for payload between two history pages.
	idx := -1
	for i := readyIdx + 1; i < len(others); i++ {
		if others[i] == TagPage && others[i-1] == TagKittyImagePagePlacements {
			idx = i
			break
		}
	}
	expected := moveKittyPayload(encoded, idx)
	fx := mustLoadFixture(t, "kitty-payload-in-history-v1.hex")
	expectFixtureEqual(t, fixtureSnapshot, "kitty-payload-in-history-v1.hex", fx, expected)
}

// zig: terminal/snapshot/kitty.zig: KITTY_IMAGE_STORAGE must belong to the screen before it
func TestKittyImageStorageMustBelongToPrecedingScreen(t *testing.T) {
	tm := testKittyPlacedTerminal(t)
	primary := tm.Screens.Get(screen.Primary)

	var buf bytes.Buffer
	rw := newRecordWriter(&buf)
	_ = encodeEnvelope(&buf)
	_ = encodeTerminal(tm, &rw)
	_ = encodeScreen(primary, screen.Primary, &rw)
	plan := newKittyScreenPlan(primary, screen.Alternate)
	_ = plan.encodeStorage(&rw)
	_ = encodeContinuation(Continuation{}, &rw)

	if _, err := testSnapshotDecode(buf.Bytes(), testKittyDecodeOpts); !errors.Is(err, ErrUnexpectedKittyKey) {
		t.Fatalf("got %v, want ErrUnexpectedKittyKey", err)
	}
}

// zig: terminal/snapshot/kitty.zig: history placements skip an image replaced after READY
func TestKittyHistoryPlacementsSkipImageReplacedAfterReady(t *testing.T) {
	tm := testKittyHistoryPlacedTerminal(t)
	encoded := testSnapshotEncode(t, tm)

	dec := NewDecoder(bytes.NewReader(encoded))
	d, err := dec.Ready(testKittyDecodeOpts)
	if err != nil {
		t.Fatal(err)
	}
	rs := d.Terminal

	live := testKittyPixels(4, [4]byte{0, 0, 0, 255})
	testKittyCommand(rs, "a=t,f=32,s=1,v=1,i=4,q=2", live)
	for {
		prog, err := dec.Next(rs)
		if err != nil {
			t.Fatal(err)
		}
		if prog == nil {
			break
		}
	}

	st := rs.Screens.Active().KittyImages
	if b, ok := st.ImageByID(4).Data.Bytes(); !ok || !bytes.Equal(b, live) || len(st.Placements()) != 0 {
		t.Fatalf("replaced image got stale history placements or lost pixels")
	}
}
