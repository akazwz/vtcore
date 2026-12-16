package graphics

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var (
	//go:embed testdata/image-rgb-none-20x15-2147483647-raw.data
	rgbData []byte
	//go:embed testdata/image-rgb-zlib_deflate-128x96-2147483647-raw.data
	rgbZlib []byte
	//go:embed testdata/image-rgba-zlib_deflate-256x65-2147483647-raw.data
	rgbaZlib []byte
	//go:embed testdata/image-png-none-50x76-2147483647-raw.data
	pngData []byte
	//go:embed testdata/image-png-zlib_deflate-50x76-2147483647-raw.data
	pngZlib []byte
)

// decodePNG is a decoder for tests.
func decodePNG(b []byte, limit int) (PNGImage, error) {
	c, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return PNGImage{}, err
	}
	if c.Width*c.Height*4 > limit {
		return PNGImage{}, ErrInvalidData
	}
	i, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return PNGImage{}, err
	}
	out := image.NewNRGBA(i.Bounds())
	draw.Draw(out, out.Bounds(), i, i.Bounds().Min, draw.Src)
	return PNGImage{uint32(c.Width), uint32(c.Height), out.Pix}, nil
}

func tempFiles(dir string) Limits { return Limits{TemporaryFile: true, TempDir: dir} }

var fileOnly = Limits{File: true}

func rgb(w, h uint32, m Medium) Transmission {
	return Transmission{
		Identifiers: Identifiers{ImageID: 31}, Format: RGB, Width: w, Height: h, Medium: m,
	}
}

// start starts to load an image.
func start(tr Transmission, data string, l Limits) (*LoadingImage, error) {
	return NewLoadingImage(Command{Control: Transmit{tr}, Data: []byte(data)}, l, decodePNG)
}

func load(t *testing.T, tr Transmission, data string, l Limits) Image {
	t.Helper()
	li, err := start(tr, data, l)
	isErr(t, err, nil)
	img, err := li.complete()
	isErr(t, err, nil)
	is(t, img.Compression, NoCompression)
	return img
}

func loadErr(t *testing.T, tr Transmission, data string, l Limits, want error) {
	t.Helper()
	_, err := start(tr, data, l)
	isErr(t, err, want)
}

func completeErr(t *testing.T, tr Transmission, data string, want error) {
	t.Helper()
	li, err := start(tr, data, Limits{})
	isErr(t, err, nil)
	_, err = li.complete()
	isErr(t, err, want)
}

// dirOf returns a directory, as a canonical path.
func dirOf(t *testing.T) string {
	t.Helper()
	d, err := realDir(t.TempDir())
	isErr(t, err, nil)
	return d
}

// file creates a file and returns its canonical path.
func file(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dirOf(t), name)
	isErr(t, os.WriteFile(p, data, 0o600), nil)
	return p
}

func exists(t *testing.T, p string, want bool) {
	t.Helper()
	_, err := os.Stat(p)
	is(t, err == nil, want)
}

func windowsOnly(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only on Windows")
	}
}

func notWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("not on Windows")
	}
}

const tempName = "tty-graphics-protocol-image.data"

// zig: terminal/kitty/graphics_image.zig: temporary file path must be inside directory
func TestIsInDir(t *testing.T) {
	is(t, isInDir("/tmp", "/tmp/"+tempName), true)
	is(t, isInDir("/tmp/", "/tmp/"+tempName), true)
	is(t, isInDir("/tmp", "/tmp"), true)
	is(t, isInDir("", "/tmp/"+tempName), false)
	is(t, isInDir("/tmp", "/tmpX/"+tempName), false)
	is(t, isInDir("/dev/shm", "/dev/shm-evil/"+tempName), false)
	is(t, isInDir("/custom/tmp", "/custom/tmp-suffix/"+tempName), false)
}

// zig: terminal/kitty/graphics_image.zig: shared memory names
func TestSharedMemoryNames(t *testing.T) {
	for _, c := range []struct {
		name  string
		limit int
		want  bool
	}{
		{"/kitty", 8, true}, {"/1234567", 8, true}, {"kitty", 8, true},
		{"TEAMID.group/kitty", 31, true}, {"/kitty/image", 16, true},
		{"", 8, false}, {"/", 8, false}, {"/kitty\x00image", 16, false},
		{"kitty\x00image", 16, false}, {"\x00", 16, false}, {"/12345678", 8, false},
	} {
		is(t, validSharedMemoryName(c.name, c.limit), c.want)
	}
}

// zig: terminal/kitty/graphics_image.zig: image load rejects shared memory names containing NUL
func TestSharedMemoryNUL(t *testing.T) {
	notWindows(t)
	loadErr(t, rgb(1, 1, SharedMemory), "/kitty\x00image", Limits{SharedMemory: true}, ErrInvalidData)
}

// zig: terminal/kitty/graphics_image.zig: image load accepts shared memory names without a leading slash
func TestSharedMemory(t *testing.T) {
	if !sharedMemorySupported {
		t.Skip("no shared memory")
	}
	name := createSharedMemory(t, []byte{1, 2, 3})
	img := load(t, rgb(1, 1, SharedMemory), name, Limits{SharedMemory: true})
	b, _ := img.Data.Bytes()
	pixels(t, b, 1, 2, 3)

	// It must be unlinked.
	loadErr(t, rgb(1, 1, SharedMemory), name, Limits{SharedMemory: true}, ErrInvalidData)
}

func shmRange(t *testing.T, l *LoadingImage, tr Transmission, size int64, wantStart, wantEnd int) {
	t.Helper()
	start, end, err := l.sharedMemoryRange(tr, size)
	isErr(t, err, nil)
	is(t, start, wantStart)
	is(t, end, wantEnd)
}

func shmRangeErr(t *testing.T, l *LoadingImage, tr Transmission, size int64, want error) {
	t.Helper()
	_, _, err := l.sharedMemoryRange(tr, size)
	isErr(t, err, want)
}

func loading(w, h uint32, f Format) *LoadingImage {
	return &LoadingImage{image: Image{Width: w, Height: h, Format: f}}
}

// zig: terminal/kitty/graphics_image.zig: shared memory range with offset and size
func TestSharedMemoryRange(t *testing.T) {
	l := loading(1, 1, RGB)
	shmRange(t, l, Transmission{Offset: 2, Size: 3}, 5, 2, 5)
	shmRange(t, l, Transmission{Offset: 2}, 5, 2, 5)
}

// zig: terminal/kitty/graphics_image.zig: shared memory range rejects out of bounds offset
func TestSharedMemoryRangeOffset(t *testing.T) {
	shmRangeErr(t, loading(1, 1, RGB), Transmission{Offset: 4}, 3, ErrInvalidData)
}

// zig: terminal/kitty/graphics_image.zig: shared memory range validates dimensions before multiplication
func TestSharedMemoryRangeDimensions(t *testing.T) {
	shmRangeErr(t, loading(1<<32-1, 1<<32-1, RGBA), Transmission{}, 1, ErrDimensionsTooLarge)
}

// zig: terminal/kitty/graphics_image.zig: image load with invalid RGB data
func TestLoadInvalidRGB(t *testing.T) { loadErr(t, rgb(1, 1, Direct), "AAAA", Limits{}, nil) }

// zig: terminal/kitty/graphics_image.zig: image load with image too wide
func TestLoadTooWide(t *testing.T) {
	completeErr(t, rgb(maxDimension+1, 1, Direct), "AAAA", ErrDimensionsTooLarge)
}

// zig: terminal/kitty/graphics_image.zig: image load with image too tall
func TestLoadTooTall(t *testing.T) {
	completeErr(t, rgb(1, maxDimension+1, Direct), "AAAA", ErrDimensionsTooLarge)
}

func compressed(tr Transmission) Transmission {
	tr.Compression = Zlib
	return tr
}

// zig: terminal/kitty/graphics_image.zig: image load: rgb, zlib compressed, direct
func TestLoadZlib(t *testing.T) {
	load(t, compressed(rgb(128, 96, Direct)), string(rgbZlib), Limits{})
}

// zig: terminal/kitty/graphics_image.zig: image load: rgba, zlib compressed, inflates past the deflate window
func TestLoadZlibPastWindow(t *testing.T) {
	tr := compressed(rgb(256, 65, Direct))
	tr.Format = RGBA
	l, err := start(tr, string(rgbaZlib), Limits{})
	isErr(t, err, nil)
	img, err := l.complete()
	isErr(t, err, nil)
	is(t, img.Compression, NoCompression)
	b, _ := img.Data.Bytes()
	expect(t, bytes.Equal(b, bytes.Repeat([]byte{0xFF}, 256*65*4)))
}

// zig: terminal/kitty/graphics_image.zig: image load: rgb, not compressed, direct
func TestLoadRGB(t *testing.T) { load(t, rgb(20, 15, Direct), string(rgbData), Limits{}) }

func loadChunks(t *testing.T, first, rest []byte) {
	t.Helper()
	tr := compressed(rgb(128, 96, Direct))
	tr.MoreChunks = true
	l, err := start(tr, string(first), Limits{})
	isErr(t, err, nil)
	for len(rest) > 0 {
		n := min(1024, len(rest))
		isErr(t, l.addData(rest[:n]), nil)
		rest = rest[n:]
	}
	img, err := l.complete()
	isErr(t, err, nil)
	is(t, img.Compression, NoCompression)
	is(t, img.Data.Len(), 128*96*3)
}

// zig: terminal/kitty/graphics_image.zig: image load: rgb, zlib compressed, direct, chunked
func TestLoadChunks(t *testing.T) { loadChunks(t, rgbZlib[:1024], rgbZlib[1024:]) }

// zig: terminal/kitty/graphics_image.zig: image load: rgb, zlib compressed, direct, chunked with zero initial chunk
func TestLoadChunksEmptyFirst(t *testing.T) { loadChunks(t, nil, rgbZlib) }

// zig: terminal/kitty/graphics_image.zig: image load: temporary file without correct path
func TestTempFileName(t *testing.T) {
	p := file(t, "image.data", rgbData)
	loadErr(t, rgb(20, 15, TemporaryFile), p, tempFiles(filepath.Dir(p)), ErrTemporaryFileNotNamedCorrectly)
	exists(t, p, true)
}

// zig: terminal/kitty/graphics_image.zig: image load: temporary file outside directory prefix is rejected
func TestTempFileOutside(t *testing.T) {
	d := dirOf(t)
	isErr(t, os.Mkdir(filepath.Join(d, "temp"), 0o700), nil)
	isErr(t, os.Mkdir(filepath.Join(d, "temp-suffix"), 0o700), nil)
	p := filepath.Join(d, "temp-suffix", tempName)
	isErr(t, os.WriteFile(p, rgbData, 0o600), nil)
	for _, b := range builtinTempDirs() {
		if isInDir(b, p) {
			t.Skip("in a temporary directory")
		}
	}
	loadErr(t, rgb(20, 15, TemporaryFile), p, tempFiles(filepath.Join(d, "temp")), ErrTemporaryFileNotInTempDir)
	exists(t, p, true)
}

// zig: terminal/kitty/graphics_image.zig: image load: temporary file in /tmp on macOS
func TestTempFileInTmp(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only on macOS")
	}
	f, err := os.CreateTemp("/tmp", "vtcore-test-*-"+tempName)
	isErr(t, err, nil)
	p := f.Name()
	t.Cleanup(func() { os.Remove(p) })
	_, err = f.Write(rgbData)
	isErr(t, err, nil)
	isErr(t, f.Close(), nil)
	load(t, rgb(20, 15, TemporaryFile), p, tempFiles(dirOf(t)))
	exists(t, p, false)
}

// zig: terminal/kitty/graphics_image.zig: image load: rgb, not compressed, temporary file
func TestTempFile(t *testing.T) {
	p := file(t, tempName, rgbData)
	load(t, rgb(20, 15, TemporaryFile), p, AllLimits(filepath.Dir(p)))
	exists(t, p, false)
}

// zig: terminal/kitty/graphics_image.zig: image load: rgb, not compressed, regular file
func TestFile(t *testing.T) {
	p := file(t, "image.data", rgbData)
	load(t, rgb(20, 15, File), p, AllLimits(filepath.Dir(p)))
	exists(t, p, true)
}

// zig: terminal/kitty/graphics_image.zig: image load: regular file size reads exactly requested bytes
func TestFileSize(t *testing.T) {
	p := file(t, "image.data", []byte{1, 2, 3, 4, 5, 6})
	for _, c := range []struct {
		offset uint32
		want   []byte
	}{{0, []byte{1, 2, 3}}, {3, []byte{4, 5, 6}}} {
		tr := rgb(1, 1, File)
		tr.Size, tr.Offset = 3, c.offset
		b, _ := load(t, tr, p, fileOnly).Data.Bytes()
		pixels(t, b, c.want...)
	}
}

// zig: terminal/kitty/graphics_image.zig: image load: regular file size rejects short data
func TestFileShort(t *testing.T) {
	tr := rgb(1, 1, File)
	tr.Size = 3
	loadErr(t, tr, file(t, "image.data", []byte{1, 2}), fileOnly, ErrInvalidData)
}

// zig: terminal/kitty/graphics_image.zig: image load: rgb, not compressed, relative regular file
func TestFileRelative(t *testing.T) {
	p := file(t, "image.data", rgbData)
	t.Chdir(filepath.Dir(filepath.Dir(p)))
	load(t, rgb(20, 15, File), filepath.Join(filepath.Base(filepath.Dir(p)), "image.data"), fileOnly)
}

// zig: terminal/kitty/graphics_image.zig: image load: blocklist applies to opened file after symlink swap
func TestFileSwapped(t *testing.T) {
	notWindows(t)
	d := dirOf(t)
	link := filepath.Join(d, "image.data")
	isErr(t, os.WriteFile(filepath.Join(d, "safe.data"), []byte("safe"), 0o600), nil)
	isErr(t, os.Symlink("/dev/null", link), nil)
	blocked, err := os.Open(link)
	isErr(t, err, nil)
	defer blocked.Close()
	isErr(t, os.Remove(link), nil)
	isErr(t, os.Symlink("safe.data", link), nil)

	_, err = validatedPath(blocked)
	isErr(t, err, ErrInvalidData)
	safe, err := os.Open(link)
	isErr(t, err, nil)
	defer safe.Close()
	_, err = validatedPath(safe)
	isErr(t, err, nil)
}

// zig: terminal/kitty/graphics_image.zig: image load: windows UNC path is rejected before open
func TestFileUNC(t *testing.T) {
	windowsOnly(t)
	for _, p := range []string{
		`\\nonexistent-host.invalid\share\tty-graphics-protocol-image.data`,
		`//nonexistent-host.invalid/share/tty-graphics-protocol-image.data`,
		`\\?\UNC\nonexistent-host.invalid\share\image.data`,
	} {
		loadErr(t, rgb(20, 15, File), p, fileOnly, ErrInvalidData)
	}
}

// zig: terminal/kitty/graphics_image.zig: image load: windows device namespace paths are rejected before open
func TestFileDevices(t *testing.T) {
	windowsOnly(t)
	p := file(t, tempName, rgbData)
	limits := AllLimits(filepath.Dir(p))
	for _, prefix := range []string{`\\?\`, `\\.\`, `\??\`} {
		for _, m := range []Medium{File, TemporaryFile} {
			loadErr(t, rgb(20, 15, m), prefix+p, limits, ErrInvalidData)
		}
	}
	loadErr(t, rgb(20, 15, File), `\\.\pipe\ghostty-kitty-graphics-test`, limits, ErrInvalidData)
	exists(t, p, true)
}

// zig: terminal/kitty/graphics_image.zig: image load: windows reserved device names are rejected before open
func TestFileReserved(t *testing.T) {
	windowsOnly(t)
	d := dirOf(t)
	for _, n := range []string{"CON", "NUL.data", "com1", "LPT9.png", "AUX", "PRN."} {
		loadErr(t, rgb(20, 15, File), d+`\`+n, fileOnly, ErrInvalidData)
	}
}

// zig: terminal/kitty/graphics_image.zig: image load: windows local file accepted in forward slash and upper case spellings
func TestFileSpellings(t *testing.T) {
	windowsOnly(t)
	p := file(t, "image.data", rgbData)
	for _, s := range []string{strings.ReplaceAll(p, `\`, "/"), asciiUpper(p)} {
		load(t, rgb(20, 15, File), s, fileOnly)
	}
	exists(t, p, true)
}

// zig: terminal/kitty/graphics_image.zig: image load: windows temporary file with differently spelled directory
func TestTempFileSpelling(t *testing.T) {
	windowsOnly(t)
	p := file(t, tempName, rgbData)
	d := filepath.Dir(p)
	upper := asciiUpper(d)
	is(t, !isInDir(upper, p) || upper == d, true)
	load(t, rgb(20, 15, TemporaryFile), asciiUpper(p), tempFiles(upper))
	exists(t, p, false)
}

// zig: terminal/kitty/graphics_image.zig: image load: windows canonical path check accepts a local file opened through a device spelling
func TestCanonicalDevice(t *testing.T) {
	windowsOnly(t)
	p := file(t, "image.data", []byte("safe"))
	f, err := os.Open(`\\.\` + p)
	isErr(t, err, nil)
	defer f.Close()
	got, err := validatedPath(f)
	isErr(t, err, nil)
	is(t, got, p)
}

// zig: terminal/kitty/graphics_image.zig: image load: windows canonical path check rejects a file reached through a UNC share
func TestCanonicalUNC(t *testing.T) {
	windowsOnly(t)
	p := file(t, "image.data", []byte("safe"))
	is(t, isDriveAbsolute(p), true)
	f, err := os.Open(`\\localhost\` + p[:1] + `$\` + p[3:])
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	_, err = validatedPath(f)
	isErr(t, err, errNotDriveAbsolute)
}

func pngImage(m Medium) Transmission {
	return Transmission{Identifiers: Identifiers{ImageID: 31}, Format: PNG, Medium: m}
}

// zig: terminal/kitty/graphics_image.zig: image load: png, not compressed, regular file
func TestPNGFile(t *testing.T) {
	p := file(t, tempName, pngData)
	img := load(t, pngImage(File), p, AllLimits(filepath.Dir(p)))
	is(t, img.Format, RGBA)
	exists(t, p, true)
}

// zig: terminal/kitty/graphics_image.zig: image load: png, zlib compressed, direct
func TestPNGZlib(t *testing.T) {
	img := load(t, compressed(pngImage(Direct)), string(pngZlib), Limits{})
	is(t, img.Format, RGBA)
	is(t, img.Width, 50)
	is(t, img.Height, 76)
}

// The source gives the decoder a limited allocator. Here it gets the limit, and
// the size of the result is checked.
//
// zig: terminal/kitty/graphics_image.zig: image load: png rejects oversized decoder allocation
func TestPNGOversizedResult(t *testing.T) {
	l := loading(0, 0, PNG)
	l.decodePNG = func(_ []byte, limit int) (PNGImage, error) {
		is(t, limit, maxSize)
		return PNGImage{1, 1, make([]byte, limit+1)}, nil
	}
	_, err := l.complete()
	isErr(t, err, ErrInvalidData)
}

// zig: terminal/kitty/graphics_image.zig: image load: png rejects oversized Wuffs image before allocation
func TestPNGOversizedImage(t *testing.T) {
	b := bytes.Clone(pngData)
	binary.BigEndian.PutUint32(b[16:], 32768)
	binary.BigEndian.PutUint32(b[20:], 32767)
	binary.BigEndian.PutUint32(b[29:], crc32.ChecksumIEEE(b[12:29]))
	completeErr(t, pngImage(Direct), string(b), ErrInvalidData)
}

// zig: terminal/kitty/graphics_image.zig: limits: direct medium always allowed
func TestLimitsDirect(t *testing.T) { loadErr(t, rgb(1, 1, Direct), "AAAA", Limits{}, nil) }

// zig: terminal/kitty/graphics_image.zig: limits: file medium blocked by limits
func TestLimitsFileBlocked(t *testing.T) {
	loadErr(t, rgb(20, 15, File), file(t, "image.data", rgbData), Limits{}, ErrUnsupportedMedium)
}

// zig: terminal/kitty/graphics_image.zig: limits: file medium allowed by limits
func TestLimitsFile(t *testing.T) {
	loadErr(t, rgb(20, 15, File), file(t, "image.data", rgbData), fileOnly, nil)
}

// zig: terminal/kitty/graphics_image.zig: limits: temporary file medium blocked by limits
func TestLimitsTempFileBlocked(t *testing.T) {
	p := file(t, tempName, rgbData)
	loadErr(t, rgb(20, 15, TemporaryFile), p, Limits{File: true, SharedMemory: true}, ErrUnsupportedMedium)
	exists(t, p, true)
}

// zig: terminal/kitty/graphics_image.zig: limits: temporary file medium allowed by limits
func TestLimitsTempFile(t *testing.T) {
	p := file(t, tempName, rgbData)
	loadErr(t, rgb(20, 15, TemporaryFile), p, tempFiles(filepath.Dir(p)), nil)
}

// The rest is not from Ghostty.

func TestLimitsSharedMemory(t *testing.T) {
	loadErr(t, rgb(1, 1, SharedMemory), "/x", AllButSharedMemory, ErrUnsupportedMedium)
	tr := pngImage(File)
	_, err := NewLoadingImage(Command{Control: Transmit{tr}, Data: []byte("/x")}, fileOnly, nil)
	isErr(t, err, ErrUnsupportedMedium)
}

var AllButSharedMemory = Limits{File: true, TemporaryFile: true, TempDir: "/tmp"}

func TestLoadErrors(t *testing.T) {
	tr := rgb(1, 1, Direct)
	tr.FormatUnknown = true
	loadErr(t, tr, "", Limits{}, ErrUnsupportedFormat)
	completeErr(t, rgb(0, 1, Direct), "", ErrDimensionsRequired)
	completeErr(t, rgb(1, 0, Direct), "", ErrDimensionsRequired)
	completeErr(t, rgb(1, 1, Direct), "ab", ErrInvalidData)
	completeErr(t, rgb(1, 1, Direct), "abcd", ErrInvalidData)
	completeErr(t, compressed(rgb(1, 1, Direct)), "abc", ErrDecompressionFailed)
	completeErr(t, pngImage(Direct), "abc", ErrInvalidData)
	l, err := NewLoadingImage(Command{Control: Transmit{pngImage(Direct)}, Data: pngData}, Limits{}, nil)
	isErr(t, err, nil)
	_, err = l.complete()
	isErr(t, err, ErrUnsupportedFormat)
}

func TestLoadFields(t *testing.T) {
	tr := Transmission{Identifiers: Identifiers{1, 2, 3}, Format: Gray, Width: 1, Height: 2, Transient: true}
	l, err := NewLoadingImage(Command{
		Control: TransmitAndDisplay{tr, Display{Columns: 4}}, Quiet: QuietOK, Data: []byte{7, 8},
	}, Limits{}, nil)
	isErr(t, err, nil)
	is(t, l.display.Columns, 4)
	is(t, l.quiet, QuietOK)
	is(t, l.response, Response{ID: 1, ImageNumber: 2, PlacementID: 3})
	img, err := l.complete()
	isErr(t, err, nil)
	is(t, img.ID, 1)
	is(t, img.Number, 2)
	is(t, img.Transient, true)
	is(t, img.Format, Gray)
	l, _ = start(tr, "", Limits{})
	is(t, l.display, nil)
}

func TestFrameData(t *testing.T) {
	for data, want := range map[string]error{"ab": ErrInsufficientData, "abc": nil, "abcd": nil} {
		l, _ := start(rgb(1, 1, Direct), data, Limits{})
		l.frame = &frameContext{}
		img, err := l.complete()
		isErr(t, err, want)
		if err == nil {
			b, _ := img.Data.Bytes()
			is(t, string(b), "abc")
		}
	}
}

func deflate(b []byte) []byte {
	var out bytes.Buffer
	w := zlib.NewWriter(&out)
	w.Write(b)
	w.Close()
	return out.Bytes()
}

func TestInflate(t *testing.T) {
	// From the tests of the wrapper of Wuffs in the source.
	in := []byte{
		0x78, 0x9c, 0xcb, 0x48, 0xcd, 0xc9, 0xc9, 0x57, 0x28, 0x2f,
		0x4d, 0x4b, 0x2b, 0x06, 0x00, 0x1a, 0x02, 0x04, 0x60,
	}
	b, err := inflate(in, 11)
	isErr(t, err, nil)
	is(t, string(b), "hello wuffs")
	for _, limit := range []int{0, 10} {
		_, err = inflate(in, limit)
		isErr(t, err, ErrDecompressionFailed)
	}
	for _, bad := range [][]byte{nil, in[:len(in)-1], in[:8], append(bytes.Clone(in), 0)} {
		if _, err := inflate(bad, 64); err == nil {
			t.Errorf("%x", bad)
		}
	}
	bad := bytes.Clone(in)
	bad[len(bad)-1] ^= 1
	if _, err := inflate(bad, 64); err == nil {
		t.Error("checksum")
	}
	is(t, len(deflate(make([]byte, 1000))) < 100, true)
	b, err = inflate(deflate(make([]byte, 1000)), 1000)
	isErr(t, err, nil)
	is(t, len(b), 1000)
}

func TestAddDataLimit(t *testing.T) {
	// The memory is never touched.
	l := &LoadingImage{data: make([]byte, 0, maxSize)}
	l.data = l.data[:maxSize-1]
	isErr(t, l.addData([]byte{1}), nil)
	isErr(t, l.addData([]byte{1}), ErrInvalidData)
	isErr(t, l.addData(nil), nil)
}

func TestFileErrors(t *testing.T) {
	d := dirOf(t)
	loadErr(t, rgb(1, 1, File), filepath.Join(d, "nope"), fileOnly, ErrInvalidData)
	loadErr(t, rgb(1, 1, File), "", fileOnly, ErrInvalidData)
	loadErr(t, rgb(1, 1, File), d, fileOnly, ErrInvalidData)
	p := file(t, "image.data", []byte{1, 2, 3, 4})
	tr := rgb(1, 1, File)
	tr.Offset = 5
	li, err := start(tr, p, fileOnly)
	isErr(t, err, nil)
	is(t, len(li.data), 0)
	tr.Size = 1
	loadErr(t, tr, p, fileOnly, ErrInvalidData)
	tr.Offset, tr.Size = 1, 3
	load(t, tr, p, fileOnly)
	tr.Offset = 2
	loadErr(t, tr, p, fileOnly, ErrInvalidData)
	tr.Offset, tr.Size = 1, 0
	load(t, tr, p, fileOnly)
	tr.Size = 1<<32 - 1
	loadErr(t, tr, p, fileOnly, ErrInvalidData)
}

func TestFileTooLarge(t *testing.T) {
	notWindows(t)
	// A sparse file.
	p := file(t, tempName, nil)
	isErr(t, os.Truncate(p, maxSize+10), nil)
	tr := rgb(1, 1, TemporaryFile)
	tr.Size = maxSize + 1
	loadErr(t, tr, p, tempFiles(filepath.Dir(p)), ErrInvalidData)
	// It is removed even after an error.
	exists(t, p, false)

	p = file(t, "image.data", nil)
	isErr(t, os.Truncate(p, maxSize+10), nil)
	tr = rgb(1, 1, File)
	loadErr(t, tr, p, fileOnly, ErrInvalidData)
	tr.Offset = 9
	loadErr(t, tr, p, fileOnly, ErrInvalidData)
	tr.Offset = maxSize
	loadErr(t, tr, p, fileOnly, nil)
}

func TestConstants(t *testing.T) {
	is(t, maxSize, 419430400)
	is(t, maxDimension, 10000)
	gray := Transmission{Format: Gray, Width: maxDimension, Height: 1}
	load(t, gray, strings.Repeat("x", maxDimension), Limits{})
	gray.Width, gray.Height = 1, maxDimension
	load(t, gray, strings.Repeat("x", maxDimension), Limits{})
}

func TestIsBlocked(t *testing.T) {
	for p, want := range map[string]bool{
		"/proc/1": true, "/sys/x": true, "/dev/null": true, "/dev/shm": true, "/dev/shmx": true,
		"/dev/shm/x": false, "/procx": false, "/sysx": false, "/devx": false, "/tmp/dev/x": false,
	} {
		is(t, isBlocked(p), want)
	}
}

func TestBlockedFiles(t *testing.T) {
	notWindows(t)
	loadErr(t, rgb(1, 1, File), "/dev/null", fileOnly, ErrInvalidData)
	loadErr(t, rgb(1, 1, File), "/dev/zero", fileOnly, ErrInvalidData)
	loadErr(t, rgb(1, 1, File), "a\x00b", fileOnly, ErrInvalidData)
	if runtime.GOOS == "linux" {
		loadErr(t, rgb(1, 1, File), "/proc/self/status", fileOnly, ErrInvalidData)
		loadErr(t, rgb(1, 1, File), "/proc/self/environ", fileOnly, ErrInvalidData)
	}
}

func TestTempDirSymlink(t *testing.T) {
	notWindows(t)
	d := dirOf(t)
	real, link := filepath.Join(d, "real"), filepath.Join(d, "link")
	isErr(t, os.Mkdir(real, 0o700), nil)
	isErr(t, os.Symlink(real, link), nil)
	p := filepath.Join(real, tempName)
	isErr(t, os.WriteFile(p, rgbData, 0o600), nil)
	load(t, rgb(20, 15, TemporaryFile), filepath.Join(link, tempName), tempFiles(link))
	exists(t, p, false)

	// A symlink in the directory to a file outside is not in it.
	p = file(t, tempName, rgbData)
	out := filepath.Join(real, tempName)
	isErr(t, os.Symlink(p, out), nil)
	if !isInTempDir("", p) {
		loadErr(t, rgb(20, 15, TemporaryFile), out, tempFiles(real), ErrTemporaryFileNotInTempDir)
		exists(t, p, true)
		loadErr(t, rgb(20, 15, TemporaryFile), out, Limits{TemporaryFile: true}, ErrTemporaryFileNotInTempDir)
		loadErr(t, rgb(20, 15, TemporaryFile), out, tempFiles(filepath.Join(d, "nope")), ErrTemporaryFileNotInTempDir)
	}
	// The name in the path of a directory is enough.
	dir := filepath.Join(real, "tty-graphics-protocol-dir")
	isErr(t, os.Mkdir(dir, 0o700), nil)
	p = filepath.Join(dir, "x")
	isErr(t, os.WriteFile(p, rgbData, 0o600), nil)
	load(t, rgb(20, 15, TemporaryFile), p, tempFiles(real))
}

func TestBuiltinTempDirs(t *testing.T) {
	is(t, isInTempDir("", "/tmp/x"), true)
	is(t, isInTempDir("", "/dev/shm/x"), true)
	is(t, isInTempDir("", "/private/tmp/x"), runtime.GOOS == "darwin")
	is(t, isInTempDir("", "/etc/x"), false)
}

func TestSharedMemoryRanges(t *testing.T) {
	shmRange(t, loading(0, 0, RGB), Transmission{}, 9, 0, 0)
	l := loading(2, 1, RGB)
	shmRange(t, l, Transmission{}, 6, 0, 6)
	shmRange(t, l, Transmission{}, 4096, 0, 6)
	shmRange(t, l, Transmission{Size: 7}, 4096, 0, 7)
	shmRange(t, l, Transmission{Offset: 4090}, 4096, 4090, 4096)
	shmRangeErr(t, l, Transmission{Offset: 4091}, 4096, ErrInvalidData)
	shmRangeErr(t, l, Transmission{}, 5, ErrInvalidData)
	shmRangeErr(t, l, Transmission{}, 0, ErrInvalidData)
	shmRangeErr(t, l, Transmission{}, -1, ErrInvalidData)
	shmRangeErr(t, l, Transmission{Offset: 4000, Size: 97}, 4096, ErrInvalidData)

	p := loading(1<<32-1, 1<<32-1, PNG)
	shmRange(t, p, Transmission{}, 100, 0, 100)
	shmRange(t, p, Transmission{Offset: 100}, 100, 100, 100)
	shmRange(t, p, Transmission{}, maxSize, 0, maxSize)
	shmRangeErr(t, p, Transmission{}, maxSize+1, ErrInvalidData)
	shmRangeErr(t, p, Transmission{}, 0, ErrInvalidData)
	shmRangeErr(t, p, Transmission{Size: maxSize + 1}, 1<<40, ErrInvalidData)

	// The size of compressed data is not known.
	z := loading(2, 1, RGB)
	z.image.Compression = Zlib
	shmRange(t, z, Transmission{Offset: 1}, 9, 1, 9)
	shmRangeErr(t, loading(maxDimension+1, 1, RGB), Transmission{}, 9, ErrDimensionsTooLarge)
	shmRangeErr(t, loading(1, maxDimension+1, RGB), Transmission{}, 9, ErrDimensionsTooLarge)
	shmRange(t, loading(maxDimension, 1, Gray), Transmission{}, maxDimension, 0, maxDimension)
}

func TestSharedMemoryErrors(t *testing.T) {
	if !sharedMemorySupported {
		loadErr(t, rgb(1, 1, SharedMemory), "/x", AllLimits(""), ErrUnsupportedMedium)
		return
	}
	for _, name := range []string{"", "/", "/vtcore-nope", strings.Repeat("x", 256)} {
		loadErr(t, rgb(1, 1, SharedMemory), name, AllLimits(""), ErrInvalidData)
	}
	// The name is removed even after an error.
	name := createSharedMemory(t, []byte{1, 2, 3})
	tr := rgb(1, 1, SharedMemory)
	tr.Offset = 1 << 20
	loadErr(t, tr, name, AllLimits(""), ErrInvalidData)
	tr.Offset = 0
	loadErr(t, tr, name, AllLimits(""), ErrInvalidData)
}
