package vtcore_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/draw"
	"image/png"
	"testing"

	"github.com/akazwz/vtcore"
)

func TestKittyImageTransmissionPlacementAndSnapshot(t *testing.T) {
	o := vtcore.DefaultOptions(20, 4)
	o.KittyImageLimit = vtcore.DefaultKittyImageLimit
	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}

	// Transmit and display a 1x1 RGBA red pixel with image ID 7, placement ID 3.
	pixel := []byte{0xFF, 0x00, 0x00, 0xFF}
	b64 := base64.StdEncoding.EncodeToString(pixel)
	_, _ = tm.Write([]byte("\x1b_Ga=T,f=32,s=1,v=1,i=7,p=3;" + b64 + "\x1b\\"))

	if tm.ImagesGeneration() == 0 {
		t.Fatal("expected ImagesGeneration > 0 after image transmission")
	}

	img, ok := tm.Image(7)
	if !ok {
		t.Fatal("expected image ID 7")
	}
	if img.Width != 1 || img.Height != 1 || img.Format != vtcore.ImageRGBA || img.Pending || !bytes.Equal(img.Data, pixel) {
		t.Fatalf("unexpected image: %+v", img)
	}

	count := 0
	for im := range tm.Images() {
		if im.ID == 7 {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("Images() count = %d, want 1", count)
	}

	var pls []vtcore.ImagePlacement
	for pl := range tm.ImagePlacements(vtcore.Active) {
		pls = append(pls, pl)
	}
	if len(pls) != 1 || pls[0].ImageID != 7 || pls[0].PlacementID != 3 || !pls[0].HasPosition || pls[0].Position.X != 0 || pls[0].Position.Y != 0 {
		t.Fatalf("unexpected placements: %+v", pls)
	}

	// Snapshot round-trip preserves the Kitty image and placement.
	var snap bytes.Buffer
	if err := tm.EncodeSnapshot(&snap); err != nil {
		t.Fatal(err)
	}
	decOpts := vtcore.DefaultSnapshotDecodeOptions()
	decOpts.KittyImageLimit = vtcore.DefaultKittyImageLimit
	restored, err := vtcore.DecodeSnapshot(bytes.NewReader(snap.Bytes()), decOpts)
	if err != nil {
		t.Fatal(err)
	}
	rimg, ok := restored.Image(7)
	if !ok || !bytes.Equal(rimg.Data, pixel) {
		t.Fatalf("restored image = %+v (ok=%v)", rimg, ok)
	}
}

func TestScrollbarAndScrollRow(t *testing.T) {
	tm, err := vtcore.New(vtcore.DefaultOptions(10, 3))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm.Write([]byte("r0\r\nr1\r\nr2\r\nr3\r\nr4"))

	sb := tm.Scrollbar()
	if sb.Total != 5 || sb.Len != 3 || sb.Offset != 2 {
		t.Fatalf("Scrollbar = %+v, want Total=5 Offset=2 Len=3", sb)
	}

	tm.ScrollRow(0)
	sb = tm.Scrollbar()
	if sb.Offset != 0 {
		t.Fatalf("after ScrollRow(0), Offset = %d, want 0", sb.Offset)
	}
	if got := tm.Text(vtcore.Viewport); got != "r0\nr1\nr2" {
		t.Fatalf("Viewport text = %q, want %q", got, "r0\nr1\nr2")
	}
}

// renderPlacements is what a renderer would draw of tm's images.
func renderPlacements(t *testing.T, tm *vtcore.Terminal) []vtcore.RenderImagePlacement {
	t.Helper()
	rs := vtcore.NewRenderState()
	rs.Update(tm)
	var out []vtcore.RenderImagePlacement
	for p := range rs.ImagePlacements() {
		out = append(out, p)
	}
	return out
}

// A restored terminal's cell size is the one its snapshot was taken at, which
// its images were placed in, whatever the options say; the options give it to
// a snapshot that has none. Size and the images' placement agree either way.
func TestASnapshotKeepsItsCellSize(t *testing.T) {
	// A 4x2 image placed with no cells given: its cells follow from the cell size.
	place := []byte("\x1b_Ga=T,f=32,s=4,v=2,i=1;" + base64.StdEncoding.EncodeToString(make([]byte, 4*2*4)) + "\x1b\\")
	encode := func(cellW, cellH int) []byte {
		o := vtcore.DefaultOptions(20, 4)
		o.Size.CellWidth, o.Size.CellHeight = cellW, cellH
		o.KittyImageLimit = vtcore.DefaultKittyImageLimit
		tm, err := vtcore.New(o)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = tm.Write(place)
		var snap bytes.Buffer
		if err := tm.EncodeSnapshot(&snap); err != nil {
			t.Fatal(err)
		}
		return snap.Bytes()
	}
	decode := func(snap []byte, cellW, cellH int) *vtcore.Terminal {
		o := vtcore.DefaultSnapshotDecodeOptions()
		o.KittyImageLimit = vtcore.DefaultKittyImageLimit
		o.CellWidth, o.CellHeight = cellW, cellH
		tm, err := vtcore.DecodeSnapshot(bytes.NewReader(snap), o)
		if err != nil {
			t.Fatal(err)
		}
		return tm
	}

	sized := encode(2, 1)
	for _, given := range [][2]int{{0, 0}, {9, 18}} {
		tm := decode(sized, given[0], given[1])
		if sz := tm.Size(); sz.CellWidth != 2 || sz.CellHeight != 1 {
			t.Fatalf("given %v: cell %dx%d, want the snapshot's 2x1", given, sz.CellWidth, sz.CellHeight)
		}
		if pls := renderPlacements(t, tm); len(pls) != 1 || pls[0].Cols != 2 || pls[0].Rows != 2 {
			t.Fatalf("given %v: placements %+v, want 2x2 cells", given, pls)
		}
	}

	unsized := encode(0, 0)
	tm := decode(unsized, 4, 2)
	if sz := tm.Size(); sz.CellWidth != 4 || sz.CellHeight != 2 {
		t.Fatalf("cell %dx%d, want the options' 4x2", sz.CellWidth, sz.CellHeight)
	}
	if pls := renderPlacements(t, tm); len(pls) != 1 || pls[0].Cols != 1 || pls[0].Rows != 1 {
		t.Fatalf("placements %+v, want one cell", pls)
	}
	if sz := decode(unsized, 0, 0).Size(); sz.CellWidth != 0 || sz.CellHeight != 0 {
		t.Fatalf("cell %dx%d, want none", sz.CellWidth, sz.CellHeight)
	}
}

// A PNG a program was in the middle of sending (m=1) when the snapshot was
// taken goes on loading in the restored terminal, with its decoder: the rest
// of it completes it.
func TestASnapshotKeepsAPNGBeingLoaded(t *testing.T) {
	decode := func(b []byte, limit int) (vtcore.PNGImage, error) {
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			return vtcore.PNGImage{}, err
		}
		n := image.NewNRGBA(img.Bounds())
		draw.Draw(n, n.Bounds(), img, image.Point{}, draw.Src)
		return vtcore.PNGImage{Width: uint32(n.Rect.Dx()), Height: uint32(n.Rect.Dy()), RGBA: n.Pix}, nil
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString(data.Bytes())
	cut := len(b64) / 8 * 4

	o := vtcore.DefaultOptions(20, 4)
	o.KittyImageLimit = vtcore.DefaultKittyImageLimit
	o.DecodePNG = decode
	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tm.Write([]byte("\x1b_Ga=T,f=100,i=2,q=2,m=1;" + b64[:cut] + "\x1b\\"))
	var snap bytes.Buffer
	if err := tm.EncodeSnapshot(&snap); err != nil {
		t.Fatal(err)
	}

	var reply bytes.Buffer
	do := vtcore.DefaultSnapshotDecodeOptions()
	do.KittyImageLimit = vtcore.DefaultKittyImageLimit
	do.DecodePNG = decode
	do.Events.Reply = func(b []byte) { reply.Write(b) }
	restored, err := vtcore.DecodeSnapshot(bytes.NewReader(snap.Bytes()), do)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = restored.Write([]byte("\x1b_Gm=0;" + b64[cut:] + "\x1b\\"))
	if img, ok := restored.Image(2); !ok || img.Width != 3 || img.Height != 2 || img.Format != vtcore.ImageRGBA {
		t.Fatalf("the image after the rest of it: %+v (%v), answered %q", img, ok, reply.String())
	}
}
