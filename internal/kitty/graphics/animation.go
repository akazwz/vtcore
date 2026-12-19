// Ported from Ghostty src/terminal/kitty/graphics_animation.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

// DefaultGap is the gap in milliseconds of a new frame if none is given. It is
// the one of Kitty.
const DefaultGap = 40

// Animation is the animation of an image. Every frame is composed to the full
// size of the image when it is loaded, as RGBA. Unlike the rectangles that
// Kitty keeps, they are always ready and do not depend on each other.
type Animation struct {
	// Frames are the frames after the root frame, so they have the numbers
	// from 2. The root frame is the data of the image.
	Frames []Frame

	// RootGap is the gap of the root frame, in milliseconds.
	RootGap uint32

	// Current is the index of the frame that is displayed. 0 is the root
	// frame.
	Current int

	State AnimationState

	// MaxLoops is the number of loops to play. 0 is no limit.
	MaxLoops uint32

	// Loop is the number of loops since the animation was started.
	Loop uint32

	// Shown reports whether ShownAt is set, the time in milliseconds at which
	// the current frame was displayed. Otherwise the next tick sets it.
	Shown   bool
	ShownAt uint64
}

// AnimationState is whether an animation plays.
type AnimationState uint8

const (
	// Stopped is an animation where the frames are changed only by commands.
	Stopped AnimationState = iota
	// Loading stays at the last frame and waits for more frames.
	Loading
	// Running plays in a loop.
	Running
)

// Frame is a frame after the root frame. It can be pending: it has its place
// and its size counts against the limit, but the pixels are not there yet. This
// happens when a terminal is restored from a snapshot.
type Frame struct {
	// Data is the pixels, always the width times the height of the image as
	// RGBA. It is empty while the frame is pending.
	Data []byte

	// Gap is how long the frame is displayed, in milliseconds. If it is 0, the
	// frame is skipped.
	Gap uint32

	// PendingLen is the size of the pixels that are not there yet, or 0.
	PendingLen int

	// shared: Data was handed out as it is (Image.ShareFrame), and is not
	// written again.
	shared bool
}

// Pending reports whether the pixels are not there yet.
func (f Frame) Pending() bool { return f.PendingLen > 0 }

// StorageSize is the number of bytes that count against the limit.
func (f Frame) StorageSize() int {
	if f.Pending() {
		return f.PendingLen
	}
	return len(f.Data)
}

// FrameCount is the number of frames with the root frame.
func (a *Animation) FrameCount() int { return len(a.Frames) + 1 }

// Gap returns the gap of the frame at an index.
func (a *Animation) Gap(i int) uint32 { return *a.gap(i) }

// SetGap sets the gap of the frame at an index.
func (a *Animation) SetGap(i int, ms uint32) { *a.gap(i) = ms }

func (a *Animation) gap(i int) *uint32 {
	if i == 0 {
		return &a.RootGap
	}
	return &a.Frames[i-1].Gap
}

// Duration is the sum of all gaps. If it is 0, the animation never advances.
func (a *Animation) Duration() uint64 {
	d := uint64(a.RootGap)
	for _, f := range a.Frames {
		d += uint64(f.Gap)
	}
	return d
}

// FrameBytes is the number of bytes of frames that count against the limit.
func (a *Animation) FrameBytes() int {
	n := 0
	for _, f := range a.Frames {
		n += f.StorageSize()
	}
	return n
}

// HasPendingFrames reports whether the pixels of any frame are not there yet.
// Such an animation does not play.
func (a *Animation) HasPendingFrames() bool {
	for _, f := range a.Frames {
		if f.Pending() {
			return true
		}
	}
	return false
}
