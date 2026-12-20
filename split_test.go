package vtcore_test

import (
	"bytes"
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"github.com/akazwz/vtcore"
)

// gradient is w x h pixels of bpp bytes, different from those of another
// seed.
func gradient(w, h, bpp int, seed byte) []byte {
	b := make([]byte, 0, w*h*bpp)
	for y := range h {
		for x := range w {
			b = append(b, byte(x*4)+seed, byte(y*4), byte(x+y)^seed)
			if bpp == 4 {
				b = append(b, 255)
			}
		}
	}
	return b
}

// graphics is a command of the graphics protocol that sends data.
func graphics(keys string, data []byte) string {
	return "\x1b_G" + keys + ",q=2;" + base64.StdEncoding.EncodeToString(data) + "\x1b\\"
}

// splitTerminal has text and images: on both screens, RGB and RGBA, an
// animation showing its second frame.
func splitTerminal(t *testing.T) *vtcore.Terminal {
	t.Helper()
	o := vtcore.DefaultOptions(40, 10)
	o.Size.CellWidth, o.Size.CellHeight = 9, 18
	o.KittyImageLimit = vtcore.DefaultKittyImageLimit
	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{
		"some text\r\n",
		graphics("a=T,f=32,s=64,v=64,i=1,c=4,r=2", gradient(64, 64, 4, 1)),
		graphics("a=T,f=24,s=64,v=48,i=2,c=4,r=2", gradient(64, 48, 3, 2)),
		graphics("a=T,f=32,s=64,v=64,i=3,c=4,r=2", gradient(64, 64, 4, 3)),
		graphics("a=f,i=3,f=32,s=64,v=64,z=40", gradient(64, 64, 4, 4)),
		"\x1b_Ga=a,i=3,c=2,q=2\x1b\\",
		"\x1b[?1049h",
		graphics("a=T,f=32,s=64,v=64,i=4,c=4,r=2", gradient(64, 64, 4, 5)),
		"\x1b[?1049l",
		"more text",
	} {
		_, _ = tm.Write([]byte(c))
	}
	return tm
}

func snapshotOf(t *testing.T, tm *vtcore.Terminal) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := tm.EncodeSnapshot(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// readySnapshot decodes snap and its history, and keeps the decoder.
func readySnapshot(t *testing.T, snap []byte) (*vtcore.SnapshotDecoder, *vtcore.Terminal) {
	t.Helper()
	o := vtcore.DefaultSnapshotDecodeOptions()
	o.KittyImageLimit = vtcore.DefaultKittyImageLimit
	dec := vtcore.NewSnapshotDecoder(bytes.NewReader(snap))
	tm, err := dec.Ready(o)
	if err != nil {
		t.Fatal(err)
	}
	for {
		p, err := dec.Next(tm)
		if err != nil {
			t.Fatal(err)
		}
		if p == nil {
			return dec, tm
		}
	}
}

// A snapshot split restores the terminal at once with its images pending, and
// the same terminal as the whole snapshot once their pixels are applied, as
// they are or packed, or filled from pixels the decoder already has.
func TestASplitSnapshotRestoresTheSame(t *testing.T) {
	tm := splitTerminal(t)
	snap := snapshotOf(t, tm)
	_, whole := readySnapshot(t, snap)
	want := snapshotOf(t, whole)

	head, images, err := vtcore.SplitSnapshot(snap)
	if err != nil {
		t.Fatal(err)
	}
	if len(head) >= len(snap)/4 {
		t.Fatalf("the head is %d bytes of %d", len(head), len(snap))
	}
	type frame struct {
		alt       bool
		id, frame uint32
	}
	var got []frame
	for _, im := range images {
		got = append(got, frame{im.AltScreen, im.ImageID, im.Frame})
	}
	// The ones on screen first, then the rest; the alternate screen's after.
	if !slices.Contains(got, frame{true, 4, 1}) || !slices.Contains(got, frame{false, 3, 2}) || len(got) != 5 {
		t.Fatalf("the images split: %v", got)
	}

	for _, how := range []string{"records", "packed", "filled"} {
		dec, r := readySnapshot(t, head)
		if s := r.Text(vtcore.All); !strings.Contains(s, "some text") || !strings.Contains(s, "more text") {
			t.Fatalf("%s: the text before the images: %q", how, s)
		}
		for _, im := range images {
			if n, ok := dec.Pending(r, im.AltScreen, im.ImageID, im.Frame); !ok || n != len(im.Pixels) {
				t.Fatalf("%s: image %d frame %d pending %d, %v", how, im.ImageID, im.Frame, n, ok)
			}
		}
		if img, ok := r.Image(1); !ok || !img.Pending {
			t.Fatalf("%s: image 1 before its pixels: %+v", how, img)
		}
		for _, im := range images {
			switch how {
			case "records", "packed":
				rec := im.Record()
				if how == "packed" {
					if rec, err = im.Pack(); err != nil {
						t.Fatal(err)
					}
					if len(rec) >= len(im.Record()) {
						t.Fatalf("image %d frame %d packed to %d of %d", im.ImageID, im.Frame, len(rec), len(im.Record()))
					}
				}
				p, err := dec.Apply(r, rec)
				if err != nil || p.Bytes != len(im.Pixels) {
					t.Fatalf("%s: image %d frame %d: %+v, %v", how, im.ImageID, im.Frame, p, err)
				}
			default:
				if !dec.Fill(r, im.AltScreen, im.ImageID, im.Frame, bytes.Clone(im.Pixels)) {
					t.Fatalf("image %d frame %d not filled", im.ImageID, im.Frame)
				}
			}
			if _, ok := dec.Pending(r, im.AltScreen, im.ImageID, im.Frame); ok {
				t.Fatalf("%s: image %d frame %d still pending", how, im.ImageID, im.Frame)
			}
		}
		if !bytes.Equal(snapshotOf(t, r), want) {
			t.Fatalf("%s: another terminal than the whole snapshot's", how)
		}
		// Given again, they change nothing.
		if p, err := dec.Apply(r, images[0].Record()); err != nil || p.Bytes != 0 {
			t.Fatalf("%s: applied again: %+v, %v", how, p, err)
		}
		if dec.Fill(r, images[0].AltScreen, images[0].ImageID, images[0].Frame, bytes.Clone(images[0].Pixels)) {
			t.Fatalf("%s: filled again", how)
		}
	}

	// Pixels for an image sent again since, or of another size, or that went
	// wrong, change nothing.
	dec, r := readySnapshot(t, head)
	_, _ = r.Write([]byte(graphics("a=t,f=32,s=64,v=64,i=1", gradient(64, 64, 4, 9))))
	if p, err := dec.Apply(r, images[0].Record()); err != nil || p.Bytes != 0 {
		t.Fatalf("pixels of the image sent again: %+v, %v", p, err)
	}
	if _, ok := dec.Pending(r, false, 1, 1); ok {
		t.Fatal("the image sent again is pending")
	}
	if dec.Fill(r, images[1].AltScreen, images[1].ImageID, images[1].Frame, make([]byte, len(images[1].Pixels)-1)) {
		t.Fatal("filled with pixels of another size")
	}
	bad := bytes.Clone(images[1].Record())
	bad[len(bad)/2] ^= 0x40
	if _, err := dec.Apply(r, bad); err == nil {
		t.Fatal("a record that went wrong applied")
	}
	if n, ok := dec.Pending(r, images[1].AltScreen, images[1].ImageID, images[1].Frame); !ok || n != len(images[1].Pixels) {
		t.Fatal("a record that went wrong changed the image")
	}
	if _, err := dec.Apply(r, head[:40]); err == nil {
		t.Fatal("a record of something else applied")
	}

	// With no images there is nothing to split.
	plain, _ := vtcore.New(vtcore.DefaultOptions(20, 4))
	_, _ = plain.Write([]byte("no image"))
	ps := snapshotOf(t, plain)
	if h, im, err := vtcore.SplitSnapshot(ps); err != nil || len(im) != 0 || &h[0] != &ps[0] {
		t.Fatalf("a snapshot with no image: %d images, %v", len(im), err)
	}
	if _, _, err := vtcore.SplitSnapshot(snap[:len(snap)-3]); err == nil {
		t.Fatal("a snapshot cut short split")
	}
}

// ImageFrames yields every frame whose pixels are there, of both screens, and
// none that are pending.
func TestImageFramesAreThoseThere(t *testing.T) {
	tm := splitTerminal(t)
	type frame struct {
		alt       bool
		id, frame uint32
		pixels    []byte
	}
	frames := func(tm *vtcore.Terminal) []frame {
		var fs []frame
		for f := range tm.ImageFrames() {
			if f.Transmission == 0 {
				t.Fatalf("image %d has no transmission", f.ImageID)
			}
			fs = append(fs, frame{f.AltScreen, f.ImageID, f.Frame, f.Pixels})
		}
		return fs
	}
	want := []frame{
		{false, 1, 1, gradient(64, 64, 4, 1)},
		{false, 2, 1, gradient(64, 48, 3, 2)},
		{false, 3, 1, gradient(64, 64, 4, 3)},
		{false, 3, 2, gradient(64, 64, 4, 4)},
		{true, 4, 1, gradient(64, 64, 4, 5)},
	}
	got := frames(tm)
	if !slices.EqualFunc(got, want, func(a, b frame) bool {
		return a.alt == b.alt && a.id == b.id && a.frame == b.frame && bytes.Equal(a.pixels, b.pixels)
	}) {
		t.Fatalf("frames %d, want %d", len(got), len(want))
	}

	head, images, err := vtcore.SplitSnapshot(snapshotOf(t, tm))
	if err != nil {
		t.Fatal(err)
	}
	dec, r := readySnapshot(t, head)
	if fs := frames(r); len(fs) != 0 {
		t.Fatalf("%d frames before the pixels", len(fs))
	}
	if _, err := dec.Apply(r, images[len(images)-1].Record()); err != nil {
		t.Fatal(err)
	}
	if fs := frames(r); len(fs) != 1 {
		t.Fatalf("%d frames with the pixels of one", len(fs))
	}
}

// ImageEdit is told of every command that works on the pixels or the frames of
// a stored image, before it does, and which image by its transmission; not of
// those that place, animate, send or delete images.
func TestImageEditIsToldOfWorkOnPixels(t *testing.T) {
	type edit struct {
		alt          bool
		id           uint32
		transmission uint64
	}
	var edits []edit
	o := vtcore.DefaultOptions(40, 10)
	o.Size.CellWidth, o.Size.CellHeight = 9, 18
	o.KittyImageLimit = vtcore.DefaultKittyImageLimit
	o.Events.ImageEdit = func(alt bool, id uint32, transmission uint64) {
		edits = append(edits, edit{alt, id, transmission})
	}
	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	transmission := func(alt bool, id uint32) uint64 {
		for f := range tm.ImageFrames() {
			if f.AltScreen == alt && f.ImageID == id {
				return f.Transmission
			}
		}
		t.Fatalf("no image %d", id)
		return 0
	}
	type ref struct {
		alt bool
		id  uint32
	}
	edited := func(alt bool, id uint32) []ref { return []ref{{alt, id}} }
	var first uint64
	for i, c := range []struct {
		cmd  string
		want []ref
	}{
		{graphics("a=T,f=32,s=8,v=8,i=1", gradient(8, 8, 4, 1)), nil},
		{"\x1b_Ga=p,i=1,p=2,q=2\x1b\\", nil},
		{graphics("a=f,i=1,f=32,s=8,v=8", gradient(8, 8, 4, 2)), edited(false, 1)},
		// In chunks: before the first, and before the frame is made.
		{"\x1b_Ga=f,i=1,f=32,s=8,v=8,m=1,q=2;" + base64.StdEncoding.EncodeToString(gradient(8, 8, 4, 3)[:96]) + "\x1b\\", edited(false, 1)},
		{"\x1b_Gm=0;" + base64.StdEncoding.EncodeToString(gradient(8, 8, 4, 3)[96:]) + "\x1b\\", edited(false, 1)},
		{"\x1b_Ga=c,i=1,r=1,c=2,q=2\x1b\\", edited(false, 1)},
		{"\x1b_Ga=a,i=1,c=2,q=2\x1b\\", nil},
		{"\x1b_Ga=d,d=f,i=1,q=2\x1b\\", edited(false, 1)},
		// One that fails: told all the same.
		{"\x1b_Ga=c,i=1,r=1,c=9,q=2\x1b\\", edited(false, 1)},
		{"\x1b_Ga=c,i=7,r=1,c=2,q=2\x1b\\", nil},
		// Sent again with its ID and worked on: the image worked on is the
		// new one.
		{graphics("a=T,f=32,s=8,v=8,i=1", gradient(8, 8, 4, 6)) + graphics("a=f,i=1,f=32,s=8,v=8", gradient(8, 8, 4, 7)), edited(false, 1)},
		{"\x1b[?1049h" + graphics("a=T,f=32,s=8,v=8,i=1", gradient(8, 8, 4, 4)), nil},
		{graphics("a=f,i=1,f=32,s=8,v=8", gradient(8, 8, 4, 5)), edited(true, 1)},
		{"\x1b_Ga=d,d=I,i=1,q=2\x1b\\", nil},
	} {
		edits = nil
		_, _ = tm.Write([]byte(c.cmd))
		if i == 0 {
			first = transmission(false, 1)
		}
		var want []edit
		for _, r := range c.want {
			want = append(want, edit{r.alt, r.id, transmission(r.alt, r.id)})
		}
		if !slices.Equal(edits, want) {
			t.Fatalf("%q: told %v, want %v", c.cmd, edits, want)
		}
	}
	if transmission(false, 1) == first {
		t.Fatal("an image sent again has the transmission of the one before")
	}
}

// A frame being loaded into an animation as a snapshot is taken is added once
// the rest of it comes, though the frame on show came after the snapshot's
// text, and the image got another generation with it.
func TestAFrameBeingLoadedOutlivesThePixelsOfTheFrameShown(t *testing.T) {
	tm := splitTerminal(t)
	frame := base64.StdEncoding.EncodeToString(gradient(64, 64, 4, 7))
	cut := len(frame) / 8 * 4
	_, _ = tm.Write([]byte("\x1b_Ga=f,i=3,f=32,s=64,v=64,m=1,q=2;" + frame[:cut] + "\x1b\\"))
	head, images, err := vtcore.SplitSnapshot(snapshotOf(t, tm))
	if err != nil {
		t.Fatal(err)
	}
	rest := []byte("\x1b_Gm=0;" + frame[cut:] + "\x1b\\")
	_, _ = tm.Write(rest)

	dec, r := readySnapshot(t, head)
	for _, im := range images {
		if _, err := dec.Apply(r, im.Record()); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = r.Write(rest)
	if !bytes.Equal(snapshotOf(t, r), snapshotOf(t, tm)) {
		t.Fatal("the frame being loaded was lost")
	}
}

// A snapshot encoded split is the whole snapshot split: the same text, and the
// same records of the same pixels, packed the same. The pixels are the
// terminal's, not copied, and it never writes them again.
func TestASnapshotEncodedSplitIsTheSnapshotSplit(t *testing.T) {
	tm := splitTerminal(t)
	wantHead, want, err := vtcore.SplitSnapshot(snapshotOf(t, tm))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	images, err := tm.EncodeSnapshotSplit(&b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b.Bytes(), wantHead) || len(images) != len(want) {
		t.Fatalf("the head is %d bytes, want %d; %d images, want %d", b.Len(), len(wantHead), len(images), len(want))
	}
	for i, im := range images {
		w := want[i]
		if im.AltScreen != w.AltScreen || im.ImageID != w.ImageID || im.Frame != w.Frame || !bytes.Equal(im.Record(), w.Record()) {
			t.Fatalf("image %d frame %d: another record than the split snapshot's", im.ImageID, im.Frame)
		}
		packed, err := im.Pack()
		if err != nil {
			t.Fatal(err)
		}
		wantPacked, _ := w.Pack()
		if !bytes.Equal(packed, wantPacked) {
			t.Fatalf("image %d frame %d: packed otherwise", im.ImageID, im.Frame)
		}
	}

	for _, im := range images {
		if !bytes.Equal(append(bytes.Clone(im.RecordHead()), im.Pixels...), im.Record()) {
			t.Fatalf("image %d frame %d: the record is not its head and pixels", im.ImageID, im.Frame)
		}
	}
	// Each tells the image it is of by its transmission, as the terminal
	// does; a snapshot split does not say.
	for _, im := range images {
		var transmission uint64
		for f := range tm.ImageFrames() {
			if f.AltScreen == im.AltScreen && f.ImageID == im.ImageID && f.Frame == im.Frame {
				transmission = f.Transmission
			}
		}
		if transmission == 0 || im.Transmission != transmission {
			t.Fatalf("image %d frame %d: transmission %d, the terminal's %d", im.ImageID, im.Frame, im.Transmission, transmission)
		}
	}
	for _, im := range want {
		if im.Transmission != 0 {
			t.Fatalf("image %d frame %d of the split snapshot: transmission %d", im.ImageID, im.Frame, im.Transmission)
		}
	}
	for _, im := range want {
		if !bytes.Equal(append(bytes.Clone(im.RecordHead()), im.Pixels...), im.Record()) {
			t.Fatalf("image %d frame %d of the split snapshot: the record is not its head and pixels", im.ImageID, im.Frame)
		}
	}

	// The pixels handed out are not written again: a frame a program works
	// on in place afterwards is worked on in a copy, which the terminal keeps.
	edit := func(r string) string { return graphics("a=f,i=3,"+r+",f=32,s=64,v=64,X=1", gradient(64, 64, 4, 8)) }
	for _, c := range []struct {
		name, cmd string
		// the frame that changes, of the terminal's after
		id, frame uint32
	}{
		{"the image edited", graphics("a=f,i=1,r=1,f=32,s=64,v=64", gradient(64, 64, 4, 8)), 1, 1},
		{"a frame edited", edit("r=2"), 3, 2},
		{"a frame composed into", "\x1b_Ga=c,i=3,r=2,c=1,q=2\x1b\\", 3, 1},
		{"a frame edited once it is the image", "\x1b_Ga=d,d=f,i=3,q=2\x1b\\" + edit("r=1"), 3, 1},
	} {
		tm := splitTerminal(t)
		var b bytes.Buffer
		images, err := tm.EncodeSnapshotSplit(&b)
		if err != nil {
			t.Fatal(err)
		}
		was := make([][]byte, len(images))
		for i, im := range images {
			was[i] = bytes.Clone(im.Pixels)
		}
		_, _ = tm.Write([]byte(c.cmd))
		for i, im := range images {
			if !bytes.Equal(im.Pixels, was[i]) {
				t.Fatalf("%s: the pixels handed out of image %d frame %d changed", c.name, im.ImageID, im.Frame)
			}
		}
		b.Reset()
		after, err := tm.EncodeSnapshotSplit(&b)
		if err != nil {
			t.Fatal(err)
		}
		of := func(images []vtcore.SnapshotImage) int {
			return slices.IndexFunc(images, func(im vtcore.SnapshotImage) bool {
				return !im.AltScreen && im.ImageID == c.id && im.Frame == c.frame
			})
		}
		if i, j := of(after), of(images); i < 0 || j < 0 || bytes.Equal(after[i].Pixels, was[j]) {
			t.Fatalf("%s: the terminal did not change", c.name)
		}
	}

	// With no images, none.
	plain, _ := vtcore.New(vtcore.DefaultOptions(20, 4))
	_, _ = plain.Write([]byte("no image"))
	b.Reset()
	if images, err := plain.EncodeSnapshotSplit(&b); err != nil || len(images) != 0 || !bytes.Equal(b.Bytes(), snapshotOf(t, plain)) {
		t.Fatalf("a snapshot with no image: %d images, %v", len(images), err)
	}
}
