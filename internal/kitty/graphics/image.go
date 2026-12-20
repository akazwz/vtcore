// Ported from Ghostty src/terminal/kitty/graphics_image.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package graphics has the images of the Kitty graphics protocol.
package graphics

import (
	"slices"

	"github.com/akazwz/vtcore/internal/pagelist"
)

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("graphics: assertion failed")
	}
}

// Format is the format of pixels.
type Format uint8

const (
	RGB Format = iota
	RGBA
	PNG

	// The protocol does not have these, but a PNG can be decoded to them.
	GrayAlpha
	Gray
)

// Compression is the compression of data.
type Compression uint8

const (
	// NoCompression is data that is not compressed.
	NoCompression Compression = iota
	// Zlib is zlib data.
	Zlib
)

// Limits are the ways of transmission that are allowed. Direct transmission is
// always allowed.
type Limits struct {
	File bool

	// TemporaryFile allows temporary files, which are expected in TempDir.
	TemporaryFile bool
	TempDir       string

	SharedMemory bool

	// Read, if set, is how the data of a transmission by a file, a temporary
	// file or shared memory is had, once the medium is allowed: it is given
	// read, which reads it as the terminal would, and returns what read
	// returns, or the same bytes had in another way. A copy of a terminal on
	// a machine that cannot reach the files is handed what the original's
	// read returned, transmission by transmission in order, and the two stay
	// the same: what happens before read depends on the command and these
	// limits alone, never on the machine. The bytes are not written by the
	// terminal (an image that keeps them is worked on in a copy), so whoever
	// handed them in may go on reading them. An error not of this package is
	// answered as invalid data.
	Read func(read func() ([]byte, error)) ([]byte, error)
}

// AllLimits allows everything.
func AllLimits(tempDir string) Limits {
	return Limits{File: true, TemporaryFile: true, TempDir: tempDir, SharedMemory: true}
}

// Image is an image with known metadata. The data is always decoded, so the
// format of a stored image is not PNG and the data is not compressed.
type Image struct {
	ID, Number    uint32
	Width, Height uint32
	Format        Format
	Compression   Compression

	Data Data

	// Transient is a hint of the program for which images to remove first.
	Transient bool

	// ImplicitID says that the image has an ID from us, because it was
	// transmitted without an ID or number. Such images get no responses.
	ImplicitID bool

	// placements is the number of placements of the image.
	placements uint32

	// Generation is the stamp of the last change of what is displayed. A
	// storage sets it when the image is added, and changes it when another
	// animation frame is displayed. Two different contents never have the same
	// one. 0 is an image that is not in a storage.
	Generation uint64

	// Transmission is the Generation that the image had when it was added. It
	// stays the same and tells the image apart from others with the same ID.
	Transmission uint64

	// Animation is nil if no animation command was used. It is lost when the
	// image is transmitted again.
	Animation *Animation
}

// maxPlacements is the maximum number of placements of an image.
const maxPlacements = 1<<30 - 1

// PlacementCount is the number of placements of the image.
func (i *Image) PlacementCount() int { return int(i.placements) }

// Data is the pixels of an image, or their size if they are not there yet.
type Data struct {
	bytes   []byte
	pending int
	isPend  bool
	// shared: the bytes were handed out as they are (Image.ShareFrame), and
	// are not written again.
	shared bool
}

// Complete returns data that is there.
func Complete(b []byte) Data { return Data{bytes: b} }

// PendingData returns data that will have n bytes.
func PendingData(n int) Data { return Data{pending: n, isPend: true} }

// Len is the number of bytes that count against the limit.
func (d Data) Len() int {
	if d.isPend {
		return d.pending
	}
	return len(d.bytes)
}

// Bytes returns the pixels. ok is false if they are not there yet.
func (d Data) Bytes() (_ []byte, ok bool) { return d.bytes, !d.isPend }

// Pending reports whether the pixels are not there yet.
func (d Data) Pending() bool { return d.isPend }

// RenderData returns the pixels to display: those of the current frame. They
// can be pending even if the data of the image is there.
func (i *Image) RenderData() Data {
	if i.Animation != nil && i.Animation.Current > 0 {
		f := i.Animation.Frames[i.Animation.Current-1]
		if f.Pending() {
			return PendingData(f.PendingLen)
		}
		return Complete(f.Data)
	}
	return i.Data
}

// FrameData returns the pixels of a frame, from 1. ok is false if there is no
// such frame or its pixels are not there yet. Frame 1 is the image.
func (i *Image) FrameData(number uint32) (_ []byte, ok bool) {
	switch {
	case number == 0:
		return nil, false
	case number == 1:
		return i.Data.Bytes()
	case i.Animation == nil || int(number-2) >= len(i.Animation.Frames):
		return nil, false
	}
	f := i.Animation.Frames[number-2]
	return f.Data, !f.Pending()
}

// ShareFrame notes that the pixels of a frame, from 1, are handed out as they
// are, not copied (a snapshot's, to send them apart from the terminal): they
// are not written again. A frame worked on after it is worked on in a copy,
// made then (writableFrame), so that handing them out costs no copy, and a
// frame not worked on is never copied.
func (i *Image) ShareFrame(number uint32) {
	switch {
	case number == 1:
		i.Data.shared = true
	case number > 1 && i.Animation != nil && int(number-2) < len(i.Animation.Frames):
		i.Animation.Frames[number-2].shared = true
	}
}

// writableFrame is FrameData of a frame to write into: pixels handed out
// (ShareFrame) are copied first, and the copy takes their place.
func (i *Image) writableFrame(number uint32) (_ []byte, ok bool) {
	b, ok := i.FrameData(number)
	if !ok {
		return nil, false
	}
	if number == 1 {
		if i.Data.shared {
			b = slices.Clone(b)
			i.Data = Complete(b)
		}
		return b, true
	}
	if f := &i.Animation.Frames[number-2]; f.shared {
		b = slices.Clone(b)
		f.Data, f.shared = b, false
	}
	return b, true
}

// StorageSize is the number of bytes that count against the limit: the data and
// the frames.
func (i *Image) StorageSize() int {
	n := i.Data.Len()
	if i.Animation != nil {
		n += i.Animation.FrameBytes()
	}
	return n
}

// Rect is the cells of a placement.
type Rect struct{ TopLeft, BottomRight pagelist.Pin }

// Contains reports whether a cell is in the rectangle.
func (r Rect) Contains(p pagelist.Pin) bool {
	if p.X < r.TopLeft.X || p.X > r.BottomRight.X {
		return false
	}
	// Between compares the order in the page, so it is only used for the row.
	p.X = r.TopLeft.X
	return p.Between(r.TopLeft, r.BottomRight)
}
