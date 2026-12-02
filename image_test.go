package vtcore_test

import (
	"bytes"
	"encoding/base64"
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
