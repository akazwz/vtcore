// Ported from Ghostty src/terminal/dnd.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package dnd has the types for drag and drop between programs in the terminal
// and the system. They do not depend on the protocol, see the package for
// Kitty's.
package dnd

// Operation is what a drop does.
type Operation uint8

// Operations.
const (
	None Operation = iota
	Copy
	Move
)

// Operations are the operations that a drag allows.
type Operations struct{ Copy, Move bool }

// Position is a position in the terminal.
type Position struct {
	// CellX and CellY are a cell, from 0.
	CellX, CellY uint32
	// PixelX and PixelY are relative to the first cell.
	PixelX, PixelY int32
}

// DropEvent is a change in drops to the terminal: a [Registration],
// [Acceptance], [DataRequest], or [Concluded].
type DropEvent interface{ isDropEvent() }

// Registration says that the program started or stopped to accept drops. While
// it does, drags over the terminal are for it.
type Registration struct {
	Accepting bool

	// MIMEs are the types that the program accepts, if it says so. Some systems
	// need them before a drag.
	MIMEs []string
}

// Acceptance is the answer to the drag over the terminal, as feedback for the
// user. Before it, and with [None], a drop has to be refused.
type Acceptance struct {
	Operation Operation

	// MIMEs are the types that the program wants, the best one first. It is
	// empty if it did not say.
	MIMEs []string
}

// DataRequest asks for data of the drop.
type DataRequest struct {
	// ID is for the answer. It is never used again, so that the answer to a
	// request that was abandoned is refused.
	ID uint32

	// Index is the index of the type in the drop.
	Index int
	MIME  string
}

// Concluded says that the program finished the drop with an operation.
type Concluded struct{ Operation Operation }

func (Registration) isDropEvent() {}
func (Acceptance) isDropEvent()   {}
func (DataRequest) isDropEvent()  {}
func (Concluded) isDropEvent()    {}

// DragEvent is a change in the drag out of the terminal: an [Offers], [Start],
// [ChangeImage], [Data], or [Cancel].
type DragEvent interface{ isDragEvent() }

// Offers says if the program offers drags. While it does, the gesture of the
// system that starts a drag is for it.
type Offers struct{ Enabled bool }

// Start asks to start a drag, and to report whether it started.
type Start struct {
	Operations Operations
	Items      []Item
	Images     []Image

	// Image is the index of the image to show, or -1.
	Image int
}

// Item is a type of data in a drag.
type Item struct {
	MIME string

	// Data is what the program sent before the drag, if HasData is set. Other
	// data has to be requested.
	Data    []byte
	HasData bool
}

// ChangeImage changes the image to one of those at the start, or to none if
// Image is -1.
type ChangeImage struct{ Image int }

// Data is data that was requested.
type Data struct {
	// Index is the index of the item.
	Index int

	// Bytes were received since the last event.
	Bytes  []byte
	Status DataStatus
}

// DataStatus is the state of requested data.
type DataStatus uint8

// States of data.
const (
	DataPending  DataStatus = iota // there can be more
	DataComplete                   // that was all
	DataFailed                     // the program failed
)

// Cancel ends the drag.
type Cancel struct{}

func (Offers) isDragEvent()      {}
func (Start) isDragEvent()       {}
func (ChangeImage) isDragEvent() {}
func (Data) isDragEvent()        {}
func (Cancel) isDragEvent()      {}

// Image is an image of a drag.
type Image struct {
	Format ImageFormat

	// Width and Height are in pixels. For text they are the scale of the font
	// size as a fraction, where 0 is 1.
	Width, Height uint32

	// Opacity is the one of the background of text, from 0 to 1024.
	Opacity uint32

	Data []byte
}

// ImageFormat is the format of an image.
type ImageFormat uint8

// Formats of images.
const (
	ImageRGBA ImageFormat = iota
	ImagePNG
	ImageText // UTF-8
)

// DropInput is what happens to a drop to the terminal: a [DropMove],
// [DropLeave], [Drop], [DropData], [DropEnd], or [DropFail].
type DropInput interface{ isDropInput() }

// Motion is the state of a drag over the terminal.
type Motion struct {
	Position   Position
	Operations Operations

	// MIMEs are the types of the data, for [DataRequest.Index].
	MIMEs []string
}

// DropMove says that a drag entered or moved.
type DropMove struct{ Motion }

// DropLeave says that a drag left.
type DropLeave struct{}

// Drop is a drop. Its data is needed until it is concluded.
type Drop struct{ Motion }

// DropData is some of the requested data.
type DropData struct {
	ID    uint32
	Bytes []byte
}

// DropEnd says that the requested data is complete.
type DropEnd struct{ ID uint32 }

// DropFail says that the data can not be read.
type DropFail struct {
	ID    uint32
	Error DropError
}

// DropError is why data can not be read.
type DropError uint8

// Errors.
const (
	DropIO DropError = iota
	DropNotFound
	DropDenied
	DropTooLarge
	DropOutOfMemory
)

func (DropMove) isDropInput()  {}
func (DropLeave) isDropInput() {}
func (Drop) isDropInput()      {}
func (DropData) isDropInput()  {}
func (DropEnd) isDropInput()   {}
func (DropFail) isDropInput()  {}

// DragInput is what happens to a drag out of the terminal: a [DragGesture],
// [DragStarted], [DragAccepted], [DragOperation], [DragDropped], [DragFinished],
// or [DragRequest].
type DragInput interface{ isDragInput() }

// DragGesture says that the user wants to start a drag.
type DragGesture struct{ Position }

// DragStarted is the answer to [Start].
type DragStarted struct{ Result StartResult }

// StartResult is the result of starting a drag.
type StartResult uint8

// Results.
const (
	Started StartResult = iota
	StartDenied
	StartFailed
)

// DragAccepted says that a target accepts the drag, and the index of the type
// that it prefers or -1.
type DragAccepted struct{ Index int }

// DragOperation says that the operation changed.
type DragOperation struct{ Operation Operation }

// DragDropped says that the drag was dropped.
type DragDropped struct{}

// DragFinished ends the drag.
type DragFinished struct{ Canceled bool }

// DragRequest asks for data that was not sent before the drag.
type DragRequest struct{ Index int }

func (DragGesture) isDragInput()   {}
func (DragStarted) isDragInput()   {}
func (DragAccepted) isDragInput()  {}
func (DragOperation) isDragInput() {}
func (DragDropped) isDragInput()   {}
func (DragFinished) isDragInput()  {}
func (DragRequest) isDragInput()   {}
