package vtcore

import "github.com/akazwz/vtcore/internal/dnd"

// Drag-and-drop protocol types.
type (
	DropEvent  = dnd.DropEvent
	DropInput  = dnd.DropInput
	DragEvent  = dnd.DragEvent
	DragInput  = dnd.DragInput
	DropError  = dnd.DropError
	DataStatus = dnd.DataStatus

	// Drop events emitted by the terminal.
	DropRegistration = dnd.Registration
	DropAcceptance   = dnd.Acceptance
	DropDataRequest  = dnd.DataRequest
	DropConcluded    = dnd.Concluded

	// Drop inputs fed from the host window.
	DropMove  = dnd.DropMove
	DropLeave = dnd.DropLeave
	Drop      = dnd.Drop
	DropData  = dnd.DropData
	DropEnd   = dnd.DropEnd
	DropFail  = dnd.DropFail

	// Drag events emitted by the terminal.
	DragOffers      = dnd.Offers
	DragStart       = dnd.Start
	DragChangeImage = dnd.ChangeImage
	DragData        = dnd.Data
	DragCancel      = dnd.Cancel

	// Drag inputs fed from the host window.
	DragGesture   = dnd.DragGesture
	DragStarted   = dnd.DragStarted
	DragAccepted  = dnd.DragAccepted
	DragOperation = dnd.DragOperation
	DragDropped   = dnd.DragDropped
	DragFinished  = dnd.DragFinished
	DragRequest   = dnd.DragRequest

	DnDOperation   = dnd.Operation
	DnDPosition    = dnd.Position
	DnDMotion      = dnd.Motion
	DnDStartResult = dnd.StartResult
)

// Drag-and-drop data statuses.
const (
	DnDDataPending  = dnd.DataPending
	DnDDataComplete = dnd.DataComplete
	DnDDataFailed   = dnd.DataFailed
)

// Drop read error codes.
const (
	DropErrIO          = dnd.DropIO
	DropErrNotFound    = dnd.DropNotFound
	DropErrDenied      = dnd.DropDenied
	DropErrTooLarge    = dnd.DropTooLarge
	DropErrOutOfMemory = dnd.DropOutOfMemory
)

// DropInput reports a host drag-and-drop event targeting the terminal.
func (t *Terminal) DropInput(in DropInput) (DropEvent, error) {
	defer t.begin()()
	return t.handler.DropInput(in)
}

// DragInput reports a host drag-out event originating from the terminal.
func (t *Terminal) DragInput(in DragInput) error {
	defer t.begin()()
	return t.handler.DragInput(in)
}
