// Ported from Ghostty src/input/mouse.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package input

// MouseAction is what a mouse event is.
type MouseAction uint8

// Mouse actions. The zero value is press, the default of the source.
const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMotion
)

// MouseButton is a mouse button. Mouse reports can tell up to eleven.
type MouseButton uint8

// Buttons. The zero value is no button: motion with nothing pressed. The
// source's unknown button is 0, here it is last; it is never reported.
const (
	ButtonNone MouseButton = iota
	ButtonLeft
	ButtonRight
	ButtonMiddle
	ButtonFour
	ButtonFive
	ButtonSix
	ButtonSeven
	ButtonEight
	ButtonNine
	ButtonTen
	ButtonEleven
	ButtonUnknown
)
