// Ported from Ghostty src/terminal/kitty/graphics_animation.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

import "testing"

// zig: terminal/kitty/graphics_animation.zig: animation gap helpers
func TestAnimationGaps(t *testing.T) {
	a := Animation{Frames: []Frame{{Data: make([]byte, 4), Gap: 100}}}

	expectEq(t, a.FrameCount(), 2)
	expectEq(t, a.Gap(0), 0)
	expectEq(t, a.Gap(1), 100)
	expectEq(t, a.Duration(), 100)
	expectEq(t, a.FrameBytes(), 4)

	a.SetGap(0, 40)
	a.SetGap(1, 60)
	expectEq(t, a.Duration(), 100)
	expectEq(t, a.RootGap, 40)
}
