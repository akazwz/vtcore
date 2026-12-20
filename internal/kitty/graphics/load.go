// Ported from Ghostty src/terminal/kitty/graphics_image.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
)

// The limits of Kitty.
const (
	maxDimension = 10000
	maxSize      = 400 * 1024 * 1024
)

// Errors of loading images. [ErrInvalidData] is another one.
var (
	ErrInsufficientData               = errors.New("graphics: insufficient data")
	ErrDecompressionFailed            = errors.New("graphics: decompression failed")
	ErrDimensionsRequired             = errors.New("graphics: dimensions required")
	ErrDimensionsTooLarge             = errors.New("graphics: dimensions too large")
	ErrTemporaryFileNotInTempDir      = errors.New("graphics: temporary file not in temporary directory")
	ErrTemporaryFileNotNamedCorrectly = errors.New("graphics: temporary file not named correctly")
	ErrUnsupportedFormat              = errors.New("graphics: unsupported format")
	ErrUnsupportedMedium              = errors.New("graphics: unsupported medium")
)

// PNGDecoder decodes a PNG to RGBA without premultiplied alpha. It must not
// return, and should not allocate, more than maxBytes. Data is not trusted.
type PNGDecoder func(data []byte, maxBytes int) (PNGImage, error)

// PNGImage is a decoded PNG.
type PNGImage struct {
	Width, Height uint32
	RGBA          []byte
}

// LoadingImage is an image that is loaded, from one or more commands.
type LoadingImage struct {
	image Image
	data  []byte

	// display is how to display the image when it is loaded, or nil.
	display *Display

	// frame is for a frame of an animation, or nil.
	frame *frameContext

	// quiet is of the first command. It is used if there is none in others.
	quiet Quiet

	// response has the identifiers of the first command. Others have none.
	response Response

	decodePNG PNGDecoder

	// shared: data was handed in by Limits.Read, and is not written.
	shared bool
}

// frameContext is for a frame of an animation.
type frameContext struct {
	cmd FrameLoading

	// generation is the one of the image at the start. If it has another one
	// at the end, it was replaced.
	generation uint64
}

// LoadingSnapshot is the serializable state of an in-progress [LoadingImage].
type LoadingSnapshot struct {
	Image    Image
	Data     []byte
	Display  *Display
	FrameCmd *FrameLoading
	Quiet    Quiet
	Response Response
}

// Snapshot returns the serializable state of an in-progress load.
func (l *LoadingImage) Snapshot() LoadingSnapshot {
	snap := LoadingSnapshot{
		Image:    l.image,
		Data:     l.data,
		Display:  l.display,
		Quiet:    l.quiet,
		Response: l.response,
	}
	if l.frame != nil {
		cmd := l.frame.cmd
		snap.FrameCmd = &cmd
	}
	return snap
}

// RestoreLoading reconstructs a [LoadingImage] from a snapshot, enforcing the
// same maximum data size as live chunked loading.
func RestoreLoading(snap LoadingSnapshot, imageGen uint64, decodePNG PNGDecoder) (*LoadingImage, error) {
	l := &LoadingImage{
		image:     snap.Image,
		display:   snap.Display,
		quiet:     snap.Quiet,
		response:  snap.Response,
		decodePNG: decodePNG,
	}
	if snap.FrameCmd != nil {
		l.frame = &frameContext{
			cmd:        *snap.FrameCmd,
			generation: imageGen,
		}
	}
	if err := l.addData(snap.Data); err != nil {
		return nil, err
	}
	return l, nil
}

// NewLoadingImage starts to load the image of a command, which must be one that
// transmits. If there are more chunks, it must be the first one. It keeps the
// data of the command. If decodePNG is nil, PNG is not supported.
func NewLoadingImage(c Command, limits Limits, decodePNG PNGDecoder) (*LoadingImage, error) {
	t, ok := c.Transmission()
	assert(ok)
	if t.FormatUnknown {
		return nil, ErrUnsupportedFormat
	}
	l := &LoadingImage{
		image: Image{
			ID: t.ImageID, Number: t.ImageNumber,
			Width: t.Width, Height: t.Height,
			Format: t.Format, Compression: t.Compression,
			Transient: t.Transient,
		},
		quiet:     c.Quiet,
		response:  Response{ID: t.ImageID, ImageNumber: t.ImageNumber, PlacementID: t.PlacementID},
		decodePNG: decodePNG,
	}
	if d, ok := c.Display(); ok {
		l.display = &d
	}

	if t.Medium == Direct {
		return l, l.addData(c.Data)
	}

	// Do not read a file for nothing.
	if t.Format == PNG && decodePNG == nil {
		return nil, ErrUnsupportedMedium
	}
	if !limits.allows(t.Medium) {
		return nil, ErrUnsupportedMedium
	}

	// The data is a path. Everything that depends on the machine is in read
	// (Limits.Read).
	path := string(c.Data)
	read := func() ([]byte, error) {
		if runtime.GOOS != "windows" && strings.IndexByte(path, 0) >= 0 {
			return nil, ErrInvalidData
		}
		if t.Medium == SharedMemory {
			return l.readSharedMemory(t, path)
		}
		return readFile(t, path, limits.TempDir)
	}
	var err error
	if limits.Read != nil {
		l.data, err = limits.Read(read)
		l.shared = true
		if err != nil && !knownError(err) {
			err = ErrInvalidData
		}
	} else {
		l.data, err = read()
	}
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (l Limits) allows(m Medium) bool {
	switch m {
	case File:
		return l.File
	case TemporaryFile:
		return l.TemporaryFile
	case SharedMemory:
		return l.SharedMemory
	}
	return true
}

// addData adds a chunk. It keeps the first one.
func (l *LoadingImage) addData(b []byte) error {
	if len(l.data)+len(b) > maxSize {
		return ErrInvalidData
	}
	switch {
	case l.data == nil:
		l.data = b
	case l.shared:
		// Not into what may be left of what was handed in.
		l.data = append(slices.Clip(l.data), b...)
		l.shared = false
	default:
		l.data = append(l.data, b...)
	}
	return nil
}

// complete returns the image after all chunks were added.
func (l *LoadingImage) complete() (Image, error) {
	img := &l.image
	if img.Compression == Zlib {
		if err := l.decompress(); err != nil {
			return Image{}, err
		}
	}
	if img.Format == PNG {
		if err := l.decode(); err != nil {
			return Image{}, err
		}
	}

	if img.Width == 0 || img.Height == 0 {
		return Image{}, ErrDimensionsRequired
	}
	if img.Width > maxDimension || img.Height > maxDimension {
		return Image{}, ErrDimensionsTooLarge
	}

	want := int(img.Width) * int(img.Height) * img.Format.bytesPerPixel()
	if l.frame != nil {
		// Like in Kitty, frames can have more.
		if len(l.data) < want {
			return Image{}, ErrInsufficientData
		}
		l.data = l.data[:want]
	} else if len(l.data) != want {
		return Image{}, ErrInvalidData
	}

	result := *img
	result.Data = Data{bytes: l.data, shared: l.shared}
	l.image, l.data, l.shared = Image{}, nil, false
	return result, nil
}

func (l *LoadingImage) decompress() error {
	b, err := inflate(l.data, maxSize)
	if err != nil {
		return ErrDecompressionFailed
	}
	l.data, l.shared = b, false
	l.image.Compression = NoCompression
	return nil
}

// inflate decodes a complete zlib stream.
func inflate(b []byte, limit int) ([]byte, error) {
	in := bytes.NewReader(b)
	z, err := zlib.NewReader(in)
	if err != nil {
		return nil, err
	}
	out, err := io.ReadAll(io.LimitReader(z, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(out) > limit || in.Len() > 0 {
		return nil, ErrDecompressionFailed
	}
	return out, nil
}

func (l *LoadingImage) decode() error {
	if l.decodePNG == nil {
		return ErrUnsupportedFormat
	}
	p, err := l.decodePNG(l.data, maxSize)
	if err != nil || len(p.RGBA) > maxSize {
		return ErrInvalidData
	}
	l.data, l.shared = p.RGBA, false
	l.image.Width, l.image.Height = p.Width, p.Height
	l.image.Format = RGBA
	return nil
}

// readFile reads a file, and deletes it if it is a temporary file in a safe
// place.
func readFile(t Transmission, path, tempDir string) ([]byte, error) {
	if runtime.GOOS == "windows" {
		if checkWindowsPath(path) != nil {
			return nil, ErrInvalidData
		}
	}

	// It is opened first, so that what is checked is what is read. Without
	// openNonblock, opening a FIFO waits.
	f, err := os.OpenFile(path, os.O_RDONLY|openNonblock, 0)
	if err != nil {
		return nil, ErrInvalidData
	}
	remove := ""
	defer func() {
		f.Close()
		if remove != "" {
			os.Remove(remove)
		}
	}()

	abs, err := validatedPath(f)
	if err != nil {
		return nil, ErrInvalidData
	}
	if t.Medium == TemporaryFile {
		if !isInTempDir(tempDir, abs) {
			return nil, ErrTemporaryFileNotInTempDir
		}
		if !strings.Contains(abs, "tty-graphics-protocol") {
			return nil, ErrTemporaryFileNotNamedCorrectly
		}
		remove = abs
	}

	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrInvalidData
	}

	rest := max(info.Size()-int64(t.Offset), 0)
	size := int64(t.Size)
	if size == 0 && rest > maxSize || size > maxSize || size > rest {
		return nil, ErrInvalidData
	}
	if size == 0 {
		// Up to the end. The file can grow in between.
		b, err := io.ReadAll(io.NewSectionReader(f, int64(t.Offset), maxSize+1))
		if err != nil || len(b) > maxSize {
			return nil, ErrInvalidData
		}
		return b, nil
	}
	b := make([]byte, size)
	if n, _ := f.ReadAt(b, int64(t.Offset)); n < len(b) {
		return nil, ErrInvalidData
	}
	return b, nil
}

// validatedPath returns the canonical path of an open file if it is allowed.
func validatedPath(f *os.File) (string, error) {
	p, err := filePath(f)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return p, checkWindowsCanonicalPath(p)
	}
	if isBlocked(p) {
		return "", ErrInvalidData
	}
	return p, nil
}

// isBlocked reports whether a canonical path is of a system file. This is mostly
// what Kitty does. It catches obvious cases.
func isBlocked(p string) bool {
	return strings.HasPrefix(p, "/proc/") || strings.HasPrefix(p, "/sys/") ||
		strings.HasPrefix(p, "/dev/") && !strings.HasPrefix(p, "/dev/shm/")
}

// isInTempDir reports whether a canonical path is in a temporary directory.
func isInTempDir(dir, path string) bool {
	for _, d := range builtinTempDirs() {
		if isInDir(d, path) {
			return true
		}
	}
	if isInDir(dir, path) {
		return true
	}
	// The directory can be a symlink, and on Windows it can be spelled in
	// another way.
	if dir == "" {
		return false
	}
	real, err := realDir(dir)
	return err == nil && isInDir(real, path)
}

// realDir returns the canonical path of a directory.
func realDir(dir string) (string, error) {
	f, err := os.Open(dir)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return filePath(f)
}

// builtinTempDirs are directories where temporary files are always accepted.
// Kitty has the same, and kitten icat uses /dev/shm. On macOS, /tmp is a
// symlink, and paths are canonical.
func builtinTempDirs() []string {
	dirs := []string{"/tmp", "/dev/shm"}
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		dirs = append(dirs, "/private/tmp")
	}
	return dirs
}

// isInDir reports whether a path is a directory or in it.
func isInDir(dir, path string) bool {
	if dir == "" || !strings.HasPrefix(path, dir) {
		return false
	}
	return len(path) == len(dir) || os.IsPathSeparator(dir[len(dir)-1]) ||
		os.IsPathSeparator(path[len(dir)])
}

// validSharedMemoryName reports whether a name can be given to the system.
// Which slashes are valid depends on it.
func validSharedMemoryName(name string, limit int) bool {
	return name != "" && len(name) <= limit && name != "/" && strings.IndexByte(name, 0) < 0
}

func (l *LoadingImage) readSharedMemory(t Transmission, name string) ([]byte, error) {
	if !sharedMemorySupported {
		return nil, ErrUnsupportedMedium
	}
	if !validSharedMemoryName(name, 255) {
		return nil, ErrInvalidData
	}
	return withSharedMemory(name, func(size int64) (start, end int, err error) {
		// The size is a multiple of the page size on some systems.
		return l.sharedMemoryRange(t, size)
	})
}

// sharedMemoryRange returns the part of shared memory with a size to read.
func (l *LoadingImage) sharedMemoryRange(t Transmission, size int64) (start, end int, err error) {
	if size <= 0 {
		return 0, 0, ErrInvalidData
	}
	want := int64(-1)
	if l.image.Format != PNG {
		if l.image.Width > maxDimension || l.image.Height > maxDimension {
			return 0, 0, ErrDimensionsTooLarge
		}
		want = int64(l.image.Width) * int64(l.image.Height) * int64(l.image.Format.bytesPerPixel())
	}
	offset := int64(t.Offset)
	if offset > size {
		return 0, 0, ErrInvalidData
	}
	n := size - offset
	switch {
	case t.Size > 0:
		want = int64(t.Size)
	case l.image.Compression != NoCompression || want < 0:
		want = n
	}
	if want > maxSize || want > n {
		return 0, 0, ErrInvalidData
	}
	return int(offset), int(offset + want), nil
}
