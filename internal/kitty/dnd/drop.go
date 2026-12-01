// Ported from Ghostty src/terminal/kitty/dnd_drop.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package dnd

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/akazwz/vtcore/internal/dnd"
	"github.com/akazwz/vtcore/internal/osc"
)

const (
	// maxMIMEListBytes is the limit of a list of types of a program.
	maxMIMEListBytes = 1024 * 1024
	// maxRequests is the limit of requests that wait. One more ends the drop.
	maxRequests = 128
)

// ErrStale means that a request is not the one that is served.
var ErrStale = errors.New("dnd: stale request")

// DropTarget is the state of drops to a program.
//
//  1. The program registers.
//  2. A drag moves over the terminal, [DropTarget.DragMove]. The program answers
//     whether it accepts it, [DropTarget.Accepted].
//  3. The drag leaves or is dropped. The program requests data, one at a time is
//     served, [DropTarget.Request].
//  4. The program concludes the drop.
//
// Methods with a writer append messages to the program to it.
type DropTarget struct {
	// Registered is set while the program accepts drops.
	Registered bool

	// ClientID is in all messages to the program.
	ClientID uint32

	registeredMIMEs []byte

	// hovered is set while a drag is over the terminal, and dropped from the
	// drop until the program concludes it.
	hovered, dropped bool

	// accepted is the answer to the drag. acceptInProgress is set until all
	// chunks of it were received.
	accepted         dnd.Operation
	hasAccepted      bool
	acceptInProgress bool
	acceptedMIMEs    []byte

	// offered are the types of the drag, or nil if there is none.
	offered []string

	// queue are the requests that were not answered yet. The first one is
	// served, if it needs data.
	queue   []queued
	serving *serving

	// lastID is the ID of the last request.
	lastID uint32
}

type queued struct {
	request    Request
	terminator osc.Terminator
}

type serving struct {
	id         uint32
	index      int
	terminator osc.Terminator
}

// mimeList splits a list of types.
func mimeList(b []byte) []string {
	return slices.Collect(strings.FieldsFuncSeq(string(b), func(r rune) bool { return r == ' ' }))
}

// RegisteredMIMEs are the types that the program registered with, often none.
func (d *DropTarget) RegisteredMIMEs() []string { return mimeList(d.registeredMIMEs) }

// Accepted is the answer to the drag. ok is false if there is none yet. Then it
// is not accepted, as if it was [dnd.None].
func (d *DropTarget) Accepted() (_ dnd.Operation, ok bool) {
	if d.acceptInProgress || !d.hasAccepted {
		return dnd.None, false
	}
	return d.accepted, true
}

// AcceptedMIMEs are the types that the program accepts, the best one first.
func (d *DropTarget) AcceptedMIMEs() []string {
	if d.acceptInProgress {
		return nil
	}
	return mimeList(d.acceptedMIMEs)
}

// Request is the request that has to be served. ok is false if there is none.
func (d *DropTarget) Request() (_ dnd.DataRequest, ok bool) {
	if d.serving == nil {
		return dnd.DataRequest{}, false
	}
	s := d.serving
	return dnd.DataRequest{ID: s.id, Index: s.index, MIME: d.offered[s.index]}, true
}

// register handles a chunk of a registration. It reports whether it is complete.
func (d *DropTarget) register(client uint32, payload string, continuation, more bool) bool {
	d.Registered = true
	d.ClientID = client
	if !continuation {
		d.registeredMIMEs = d.registeredMIMEs[:0]
	}
	// As in Kitty, the chunk is dropped and the registration not complete.
	if len(d.registeredMIMEs)+len(payload) > maxMIMEListBytes {
		return false
	}
	d.registeredMIMEs = append(d.registeredMIMEs, payload...)
	return !more
}

// unregister ends the registration. It reports whether a drop was not concluded.
func (d *DropTarget) unregister() bool {
	dropped := d.dropped
	*d = DropTarget{}
	return dropped
}

// acceptStatus handles a chunk of the answer to a drag. It reports whether it is
// complete.
func (d *DropTarget) acceptStatus(m Metadata, payload string) bool {
	if !d.acceptInProgress {
		d.acceptedMIMEs = d.acceptedMIMEs[:0]
		d.acceptInProgress = true
		d.accepted, d.hasAccepted = operationOf(m.Operation), true
	}
	// As in Kitty, an answer that is too long never ends.
	if payload != "" && len(d.acceptedMIMEs)+len(payload) > maxMIMEListBytes {
		return false
	}
	d.acceptedMIMEs = append(d.acceptedMIMEs, payload...)
	if m.More {
		return false
	}
	d.acceptInProgress = false
	return true
}

// dataRequest handles a request or the end of the drop. serve is set if a
// request has to be served now, and concluded if the drop ended.
func (d *DropTarget) dataRequest(w *[]byte, m Metadata, t osc.Terminator) (serve, concluded bool, _ dnd.Operation) {
	r := NewRequest(m)
	if r.Kind == RequestConclude {
		dropped := d.dropped
		d.resetDrop()
		return false, dropped, r.Operation
	}

	// Programs must not read data of a drag that the user did not drop.
	if !d.dropped {
		d.sendError(w, r, ErrnoEPERM, "drop data can only be requested after a drop", t)
		return false, false, dnd.None
	}
	if len(d.queue) >= maxRequests {
		d.sendError(w, r, ErrnoEMFILE, "too many drop data requests", t)
		op, _ := d.Accepted()
		d.resetDrop()
		return false, true, op
	}

	d.queue = append(d.queue, queued{r, t})
	if len(d.queue) > 1 {
		return false, false, dnd.None
	}
	d.process(w)
	return d.serving != nil, false, dnd.None
}

// process answers requests until one needs data.
func (d *DropTarget) process(w *[]byte) {
	assert(d.serving == nil)
	for len(d.queue) > 0 {
		q := d.queue[0]
		if q.request.Kind == RequestMIME {
			if i := int(q.request.MIME); i >= 1 && i <= len(d.offered) {
				d.lastID++
				if d.lastID == 0 {
					d.lastID = 1
				}
				d.serving = &serving{d.lastID, i - 1, q.terminator}
				return
			}
			d.sendError(w, q.request, ErrnoENOENT, "drop data request index out of bounds", q.terminator)
		} else {
			// Programs only send these if the terminal says that it has files
			// of another machine.
			d.sendError(w, q.request, ErrnoEINVAL, "remote drop data is not supported", q.terminator)
		}
		d.queue = d.queue[1:]
	}
}

// RespondData sends some of the data of a request.
func (d *DropTarget) RespondData(w *[]byte, id uint32, data []byte) error {
	if !d.isServing(id) {
		return ErrStale
	}
	if len(data) > 0 {
		*w = appendMessage(*w, d.serving.header(), d.ClientID, data, true, d.serving.terminator)
	}
	return nil
}

// RespondEnd ends the data of a request. [DropTarget.Request] is the next one.
func (d *DropTarget) RespondEnd(w *[]byte, id uint32) error {
	if !d.isServing(id) {
		return ErrStale
	}
	*w = appendMessage(*w, d.serving.header(), d.ClientID, "", true, d.serving.terminator)
	d.next(w)
	return nil
}

// RespondError fails a request. [DropTarget.Request] is the next one.
func (d *DropTarget) RespondError(w *[]byte, id uint32, e Errno) error {
	if !d.isServing(id) {
		return ErrStale
	}
	q := d.queue[0]
	d.sendError(w, q.request, e, "drop data request failed to read data", q.terminator)
	d.next(w)
	return nil
}

func (d *DropTarget) isServing(id uint32) bool { return d.serving != nil && d.serving.id == id }

func (d *DropTarget) next(w *[]byte) {
	d.serving = nil
	d.queue = d.queue[1:]
	d.process(w)
}

func (s *serving) header() string { return fmt.Sprintf("t=r:x=%d", s.index+1) }

func (d *DropTarget) sendError(w *[]byte, r Request, e Errno, desc string, t osc.Terminator) {
	var k requestKeys
	switch r.Kind {
	case RequestMIME:
		k = requestKeys{x: r.MIME}
	case RequestURI:
		k = requestKeys{x: r.MIME, y: r.URI}
	case RequestDir:
		k = requestKeys{x: r.Entry, Y: r.Handle}
	}
	*w = appendError(*w, 'R', k, d.ClientID, e, desc, t)
}

// resetDrop clears everything but the registration.
func (d *DropTarget) resetDrop() {
	*d = DropTarget{
		Registered:      d.Registered,
		ClientID:        d.ClientID,
		registeredMIMEs: d.registeredMIMEs,
		lastID:          d.lastID,
	}
}

// DragMove sends that a drag moved. It reports whether a drop that was not
// concluded is replaced.
func (d *DropTarget) DragMove(w *[]byte, m dnd.Motion) (discarded bool) { return d.move(w, m, 'm') }

// DragDrop sends that a drag was dropped. It reports whether a drop that was not
// concluded is replaced.
func (d *DropTarget) DragDrop(w *[]byte, m dnd.Motion) (discarded bool) { return d.move(w, m, 'M') }

// DragLeave sends that a drag left. Some systems also report this for a drop, so
// after one it does nothing.
func (d *DropTarget) DragLeave(w *[]byte) {
	if d.dropped {
		return
	}
	hovered := d.hovered
	d.hovered = false
	d.offered = nil
	if hovered {
		*w = appendMessage(*w, "t=m:x=-1:y=-1", d.ClientID, "", false, osc.ST)
	}
}

func (d *DropTarget) move(w *[]byte, m dnd.Motion, kind byte) (discarded bool) {
	if !d.hovered {
		discarded = d.dropped
		d.resetDrop()
		d.hovered = true
	}
	if kind == 'M' {
		d.dropped, d.hovered = true, false
	}
	d.offered = slices.Clone(m.MIMEs)

	// Like Kitty, send the list every time. There is a space after each type.
	var list strings.Builder
	for _, s := range d.offered {
		list.WriteString(s)
		list.WriteByte(' ')
	}
	p := m.Position
	header := fmt.Sprintf("t=%c:x=%d:y=%d:X=%d:Y=%d:o=%d", kind, p.CellX, p.CellY, p.PixelX, p.PixelY, operationsValue(m.Operations))
	*w = appendMessage(*w, header, d.ClientID, list.String(), false, osc.ST)
	return discarded
}
