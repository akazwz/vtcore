package vtcore_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/akazwz/vtcore"
)

func mediumTerm(t *testing.T, limits vtcore.ImageLimits) *vtcore.Terminal {
	t.Helper()
	o := vtcore.DefaultOptions(20, 4)
	o.KittyImageLimit = vtcore.DefaultKittyImageLimit
	o.ImageLimits = limits
	o.DecodePNG = func(b []byte, limit int) (vtcore.PNGImage, error) {
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			return vtcore.PNGImage{}, err
		}
		n := image.NewNRGBA(img.Bounds())
		draw.Draw(n, n.Bounds(), img, image.Point{}, draw.Src)
		return vtcore.PNGImage{Width: uint32(n.Rect.Dx()), Height: uint32(n.Rect.Dy()), RGBA: n.Pix}, nil
	}
	tm, err := vtcore.New(o)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// A copy of a terminal on a machine that cannot reach the files takes the
// images a program sends by a file, a temporary file or shared memory from
// what the original read, in order: the original's Read keeps what it read,
// the copy's hands it in. The two have the same images, and fail the same.
func TestACopyTakesWhatTheOriginalRead(t *testing.T) {
	dir := t.TempDir()
	type read struct {
		data []byte
		err  error
	}
	var reads []read
	orig := mediumTerm(t, vtcore.ImageLimits{File: true, TemporaryFile: true, TempDir: dir, SharedMemory: true,
		Read: func(r func() ([]byte, error)) ([]byte, error) {
			b, err := r()
			reads = append(reads, read{b, err})
			return b, err
		}})
	copied := 0
	cp := mediumTerm(t, vtcore.ImageLimits{File: true, TemporaryFile: true, SharedMemory: true,
		Read: func(func() ([]byte, error)) ([]byte, error) {
			if copied >= len(reads) {
				t.Fatal("the copy reads more than the original did")
			}
			r := reads[copied]
			copied++
			if r.err != nil {
				return nil, errors.New("not read")
			}
			return r.data, nil
		}})

	var pngData bytes.Buffer
	pic := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	pic.Set(1, 1, color.NRGBA{10, 20, 30, 255})
	if err := png.Encode(&pngData, pic); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "picture.png")
	if err := os.WriteFile(file, pngData.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(dir, "tty-graphics-protocol-1.rgba")
	if err := os.WriteFile(temp, []byte{1, 2, 3, 4, 5, 6, 7, 8}, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, cmd := range []string{
		"\x1b_Ga=T,i=1,f=100,t=f,q=2;" + b64(file) + "\x1b\\",
		"\x1b_Ga=t,i=2,f=32,s=2,v=1,t=t,q=2;" + b64(temp) + "\x1b\\",
		"\x1b_Ga=t,i=3,f=100,t=f,q=2;" + b64(filepath.Join(dir, "missing.png")) + "\x1b\\",
		"\x1b_Ga=t,i=4,f=100,t=f,q=2;" + b64(file+"\x00") + "\x1b\\",
		"\x1b_Ga=t,i=5,f=32,s=1,v=1,q=2;" + base64.StdEncoding.EncodeToString([]byte{9, 9, 9, 9}) + "\x1b\\",
	} {
		_, _ = orig.Write([]byte(cmd))
		_, _ = cp.Write([]byte(cmd))
	}

	if len(reads) != 4 || copied != 4 {
		t.Fatalf("read %d times, the copy %d: want 4, the direct one not", len(reads), copied)
	}
	if _, err := os.Stat(temp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the temporary file is left: %v", err)
	}
	for id, want := range map[uint32]bool{1: true, 2: true, 3: false, 4: false, 5: true} {
		a, aok := orig.Image(id)
		b, bok := cp.Image(id)
		if aok != want || bok != want {
			t.Fatalf("image %d: the original has it %v, the copy %v, want %v", id, aok, bok, want)
		}
		if want && (a.Width != b.Width || a.Height != b.Height || a.Format != b.Format || !bytes.Equal(a.Data, b.Data)) {
			t.Fatalf("image %d: the copy's %+v is not the original's %+v", id, b, a)
		}
	}
	if img, _ := cp.Image(1); img.Width != 2 || img.Height != 2 || !bytes.Equal(img.Data[12:], []byte{10, 20, 30, 255}) {
		t.Fatalf("the PNG in the copy: %+v", img)
	}
}

// The bytes handed in are not written: work on the image is done in a copy, so
// whoever handed them in may send them on as they were read.
func TestTheBytesHandedInAreNotWritten(t *testing.T) {
	red := []byte{255, 0, 0, 255, 255, 0, 0, 255}
	handed := bytes.Clone(red)
	tm := mediumTerm(t, vtcore.ImageLimits{File: true,
		Read: func(func() ([]byte, error)) ([]byte, error) { return handed, nil }})
	_, _ = tm.Write([]byte("\x1b_Ga=t,i=1,f=32,s=2,v=1,t=f,q=2;" + b64("/anywhere") + "\x1b\\"))
	// The first pixel of its own frame made green.
	green := base64.StdEncoding.EncodeToString([]byte{0, 255, 0, 255})
	_, _ = tm.Write([]byte("\x1b_Ga=f,i=1,r=1,f=32,s=1,v=1,q=2;" + green + "\x1b\\"))

	img, ok := tm.Image(1)
	if !ok || !bytes.Equal(img.Data, []byte{0, 255, 0, 255, 255, 0, 0, 255}) {
		t.Fatalf("the image worked on: %+v (%v)", img, ok)
	}
	if !bytes.Equal(handed, red) {
		t.Fatalf("the bytes handed in were written: %v", handed)
	}
}
