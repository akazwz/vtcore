// Ported from Ghostty src/terminal/kitty/dnd_state.zig and dnd_embed.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package dnd

import (
	"errors"

	"github.com/akazwz/vtcore/internal/dnd"
	"github.com/akazwz/vtcore/internal/osc"
)

// Event is a change of the state. [Event.Deliver] has the details.
type Event uint8

const (
	eventNone Event = iota

	// EventRegistration says that the program started or stopped to accept
	// drops.
	EventRegistration
	// EventAcceptance says that the program answered to a drag.
	EventAcceptance
	// EventDataRequest says that a request has to be served.
	EventDataRequest
	// EventConcludedNone, EventConcludedCopy, and EventConcludedMove say that
	// the program concluded a drop.
	EventConcludedNone
	EventConcludedCopy
	EventConcludedMove

	// EventOffers says that the program started or stopped to offer drags.
	EventOffers
	// EventDragStart says that a drag has to be started.
	EventDragStart
	// EventDragImage says that the image changed.
	EventDragImage
	// EventDragData says that data was received.
	EventDragData
	// EventDragCancel says that the drag has to be canceled.
	EventDragCancel
)

// IsDrop reports whether the event is about drops and not about drags.
func (e Event) IsDrop() bool { return e <= EventConcludedMove }

// Sides are the parts of the protocol that are supported.
type Sides struct {
	// Drop are drops to the terminal. Without it commands are ignored.
	Drop bool

	// Drag are drags out of the terminal. Without it commands are refused.
	Drag bool
}

// State is the state of the protocol. It is nil for terminals without a program
// that accepts drops or offers drags, see [HandleCommand].
type State struct {
	Chunking Chunking
	Drop     DropTarget
	Drag     DragSource
}

func (s *State) idle() bool { return !s.Drop.Registered && !s.Drag.Enabled }

// HandleCommand handles a command. It sets the state when the program starts to
// accept drops or offer drags, and sets it to nil when it does not any longer.
// Responses are appended to w.
func HandleCommand(state **State, w *[]byte, sides Sides, l Limits, c osc.KittyDnd) []Event {
	raw, ok := ParseMetadata(c.Metadata)
	if !ok {
		return nil
	}
	switch raw.Type {
	case EventRegister, EventUnregister, EventStatus, EventRequest:
		if !sides.Drop {
			return nil
		}
	case EventOffer, EventPresent, EventStartDrag, EventDrag, EventDragError, EventRemoteData:
		if !sides.Drag {
			refuseDrag(w, raw, c.Terminator)
			return nil
		}
	}

	// Before that, commands are for an empty state, as in Kitty.
	s := *state
	if s == nil {
		s = &State{}
		if raw.Type == EventRegister && raw.X != 1 || raw.Type == EventOffer && raw.X == 1 {
			*state = s
		}
	}
	s.Drag.limits = l

	continuation := s.Chunking.Active
	events := s.dispatch(w, s.Chunking.Apply(raw), c.Payload, continuation, c.Terminator)
	if s.idle() {
		*state = nil
	}
	return events
}

func (s *State) dispatch(w *[]byte, m Metadata, payload string, continuation bool, t osc.Terminator) (events []Event) {
	add := func(e Event) {
		if e != eventNone {
			events = append(events, e)
		}
	}
	switch m.Type {
	case EventRegister:
		// The machine is not needed, because all programs are local.
		if m.X != 1 && s.Drop.register(m.ClientID, payload, continuation, m.More) {
			add(EventRegistration)
		}
	case EventUnregister:
		if !s.Drop.Registered {
			break
		}
		if s.Drop.unregister() {
			add(EventConcludedNone)
		}
		add(EventRegistration)
	case EventStatus:
		if s.Drop.Registered && s.Drop.acceptStatus(m, payload) {
			add(EventAcceptance)
		}
	case EventRequest:
		serve, concluded, op := s.Drop.dataRequest(w, m, t)
		switch {
		case serve:
			add(EventDataRequest)
		case concluded:
			add(EventConcludedNone + Event(op))
		}
	case EventOffer:
		switch m.X {
		case 1:
			add(s.Drag.enable())
		case 2:
			if !s.Drag.Enabled {
				break
			}
			if s.Drag.disable() {
				add(EventDragCancel)
			}
			add(EventOffers)
		case 0:
			add(s.Drag.offer(w, m, payload, continuation, t))
		}
	case EventPresent:
		add(s.Drag.present(w, m, payload, t))
	case EventStartDrag:
		if m.X >= 0 {
			add(s.Drag.changeImage(uint32(m.X)))
		} else {
			add(s.Drag.start(w, t))
		}
	case EventDrag:
		add(s.Drag.itemData(w, m, payload, false, t))
	case EventDragError:
		if m.Y != -1 {
			add(s.Drag.itemData(w, m, payload, true, t))
		} else if s.Drag.cancel() {
			add(EventDragCancel)
		}
	case EventQuery:
		*w = appendMessage(*w, "t=q", m.ClientID, "", false, t)
	}
	return events
}

// refuseDrag answers to a command about drags if they are not supported.
// Programs are never asked to start a drag, so they can offer it.
func refuseDrag(w *[]byte, m Metadata, t osc.Terminator) {
	switch {
	case m.Type == EventOffer && m.X == 0, m.Type == EventPresent, m.Type == EventStartDrag:
		*w = appendError(*w, 'E', requestKeys{}, m.ClientID, ErrnoEPERM, "drag out is not supported by this terminal", t)
	}
}

// DropEvent returns the event for a program outside of the terminal, from the
// current state, which can be nil. ok is false if the event is outdated.
func DropEvent(s *State, e Event) (_ dnd.DropEvent, ok bool) {
	switch e {
	case EventConcludedNone, EventConcludedCopy, EventConcludedMove:
		return dnd.Concluded{Operation: dnd.Operation(e - EventConcludedNone)}, true
	case EventRegistration:
		if s == nil {
			return dnd.Registration{}, true
		}
		return dnd.Registration{Accepting: s.Drop.Registered, MIMEs: s.Drop.RegisteredMIMEs()}, true
	}
	if s == nil {
		return nil, false
	}
	switch e {
	case EventAcceptance:
		if op, ok := s.Drop.Accepted(); ok {
			return dnd.Acceptance{Operation: op, MIMEs: s.Drop.AcceptedMIMEs()}, true
		}
	case EventDataRequest:
		if r, ok := s.Drop.Request(); ok {
			return r, true
		}
	}
	return nil, false
}

// DragEvents calls a function with the events for a program outside of the
// terminal. The function can change the state. Data is only in one event.
func DragEvents(state **State, e Event, emit func(dnd.DragEvent)) {
	s := *state
	if e == EventOffers {
		emit(dnd.Offers{Enabled: s != nil && s.Drag.Enabled})
		return
	}
	switch e {
	case EventDragCancel:
		emit(dnd.Cancel{})
	case EventDragImage:
		if s != nil {
			emit(dnd.ChangeImage{Image: s.Drag.CurrentImage()})
		}
	case EventDragStart:
		if s != nil {
			emit(s.Drag.startEvent())
		}
	case EventDragData:
		for i := 0; ; i++ {
			s := *state
			if s == nil {
				return
			}
			b, status, _, err := s.Drag.TakeData(i)
			if err != nil {
				return
			}
			if len(b) > 0 || status != dnd.DataPending {
				emit(dnd.Data{Index: i, Bytes: b, Status: status})
			}
		}
	}
}

func (d *DragSource) startEvent() dnd.Start {
	e := dnd.Start{Operations: d.Operations(), Image: d.CurrentImage()}
	for i, m := range d.MIMEs() {
		b, ok := d.Present(i)
		e.Items = append(e.Items, dnd.Item{MIME: m, Data: b, HasData: ok})
	}
	for _, i := range d.Images() {
		f := dnd.ImageRGBA
		switch i.Format {
		case imagePNG:
			f = dnd.ImagePNG
		case imageText:
			f = dnd.ImageText
		}
		e.Images = append(e.Images, dnd.Image{Format: f, Width: i.Width, Height: i.Height, Opacity: i.Opacity, Data: i.Data})
	}
	return e
}

// Errors of [State.DropInput] and [State.DragInput].
var (
	// ErrInactive means that the program does not take part.
	ErrInactive = errors.New("dnd: inactive")
	// ErrRejected means that the input does not fit to the state.
	ErrRejected = errors.New("dnd: rejected")
)

// DropInput reports what happens to a drop. It returns the next event, or nil: a
// request for data, or the end of a drop that was not concluded.
func (s *State) DropInput(w *[]byte, in dnd.DropInput) (dnd.DropEvent, error) {
	d := &s.Drop
	if !d.Registered {
		return nil, ErrInactive
	}
	discarded := false
	var err error
	switch in := in.(type) {
	case dnd.DropMove:
		discarded = d.DragMove(w, in.Motion)
	case dnd.Drop:
		discarded = d.DragDrop(w, in.Motion)
	case dnd.DropLeave:
		d.DragLeave(w)
	case dnd.DropData:
		if d.RespondData(w, in.ID, in.Bytes) != nil {
			return nil, ErrRejected
		}
	case dnd.DropEnd:
		err = d.RespondEnd(w, in.ID)
	case dnd.DropFail:
		e := ErrnoEIO
		switch in.Error {
		case dnd.DropNotFound:
			e = ErrnoENOENT
		case dnd.DropDenied:
			e = ErrnoEPERM
		case dnd.DropTooLarge:
			e = ErrnoEFBIG
		case dnd.DropOutOfMemory:
			e = ErrnoENOMEM
		}
		err = d.RespondError(w, in.ID, e)
	}
	if err != nil {
		return nil, ErrRejected
	}
	switch in.(type) {
	case dnd.DropEnd, dnd.DropFail:
		if r, ok := d.Request(); ok {
			return r, nil
		}
	}
	if discarded {
		return dnd.Concluded{}, nil
	}
	return nil, nil
}

// DragInput reports what happens to a drag.
func (s *State) DragInput(w *[]byte, in dnd.DragInput) error {
	d := &s.Drag
	if !d.Enabled {
		return ErrInactive
	}
	switch in := in.(type) {
	case dnd.DragGesture:
		return d.Gesture(w, in.Position)
	case dnd.DragStarted:
		e := ErrnoNone
		switch in.Result {
		case dnd.StartDenied:
			e = ErrnoEPERM
		case dnd.StartFailed:
			e = ErrnoEIO
		}
		if d.StartResult(w, e) != nil {
			return ErrRejected
		}
	case dnd.DragRequest:
		if d.RequestData(w, in.Index) != nil {
			return ErrInactive
		}
	default:
		d.Report(w, in)
	}
	return nil
}
