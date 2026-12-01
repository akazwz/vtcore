// Ported from Ghostty src/terminal/kitty/dnd_drag.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package dnd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/akazwz/vtcore/internal/base64"
	"github.com/akazwz/vtcore/internal/dnd"
	"github.com/akazwz/vtcore/internal/osc"
)

// Limits are limits of what a program can send for a drag. The drag is canceled
// if it sends more.
type Limits struct {
	// PresentBytes is the limit of the encoded data before the drag, and of the
	// encoded images. The decoded images can have twice as much. The protocol
	// requires at least 64 MiB.
	PresentBytes int

	// BufferedBytes is the limit of data during the drag that was not taken
	// yet.
	BufferedBytes int
}

// DefaultLimits are the default limits.
var DefaultLimits = Limits{PresentBytes: 64 * 1024 * 1024, BufferedBytes: 64 * 1024 * 1024}

// imageSlots is the number of images, as in Kitty. The first one is not used.
const imageSlots = 16

// Errors of methods of [DragSource].
var (
	ErrNotEnabled = errors.New("dnd: drags are not offered")
	ErrWrongPhase = errors.New("dnd: drag is not starting")
	ErrNotFound   = errors.New("dnd: no such data")
)

// Phase is the state of a drag.
type Phase uint8

const (
	// PhaseNone is without a drag.
	PhaseNone Phase = iota
	// PhaseBuilding is while the program sends what to drag.
	PhaseBuilding
	// PhaseStarting is until [DragSource.StartResult].
	PhaseStarting
	// PhaseStarted is during the drag.
	PhaseStarted
	// PhaseDropped is after the drop, when data can still be requested.
	PhaseDropped
)

// DragSource is the state of drags of a program.
//
//  1. The program offers drags. [DragSource.Gesture] asks it to start one.
//  2. It sends what to drag and starts it. [DragSource.StartResult] is the
//     answer. A drag that started loses the data and the images.
//  3. [DragSource.Report] reports the progress, and [DragSource.RequestData]
//     requests data.
//  4. The drag is reported as finished, or the program cancels it.
//
// Methods with a writer append messages to the program to it.
type DragSource struct {
	// Enabled is set while the program offers drags.
	Enabled bool

	// ClientID is in all messages to the program.
	ClientID uint32

	phase Phase

	// allowed are the operations of the offer, and 0 until they are known.
	allowed  uint32
	mimeList []byte
	items    []item

	images     [imageSlots]imageSlot
	imageIndex uint32

	// presentBytes and imageBytes are the encoded bytes that were received.
	presentBytes, imageBytes int

	// bufferedBytes are the bytes of items that were received during the drag
	// and not taken.
	bufferedBytes int

	limits Limits
}

type item struct {
	mime string

	// data is what was received before the drag, and during it what was
	// received and not taken.
	data    []byte
	decoder base64.Decoder

	// present is set if data was received before the drag.
	present bool

	// requested, complete, and failed are about data during the drag.
	requested, complete bool
	failed              Errno
}

type imageSlot struct {
	started                bool
	format                 int32
	width, height, opacity uint32
	data                   []byte
	decoder                base64.Decoder
}

// Formats of images in commands.
const (
	imageText = 0
	imageRGB  = 24
	imageRGBA = 32
	imagePNG  = 100
)

// Image is an image as the program sent it.
type Image struct {
	// Format is 0 for text, 24 for RGB, which is changed to RGBA when the drag
	// starts, 32 for RGBA, or 100 for PNG.
	Format int

	// Width, Height, and Opacity are as in [dnd.Image].
	Width, Height, Opacity uint32

	Data []byte
}

// Phase returns the state of the drag.
func (d *DragSource) Phase() Phase { return d.phase }

// Operations are the operations that the drag allows.
func (d *DragSource) Operations() dnd.Operations {
	return dnd.Operations{Copy: d.allowed&1 != 0, Move: d.allowed&2 != 0}
}

// MIMEs are the types of the drag. It is empty until all are known.
func (d *DragSource) MIMEs() (list []string) {
	for _, i := range d.items {
		list = append(list, i.mime)
	}
	return list
}

// Present is the data of a type from before the drag. ok is false if there is
// none, or if the drag started.
func (d *DragSource) Present(index int) (_ []byte, ok bool) {
	if d.phase != PhaseBuilding && d.phase != PhaseStarting || index >= len(d.items) || !d.items[index].present {
		return nil, false
	}
	return d.items[index].data, true
}

// Images are the images, until the drag started.
func (d *DragSource) Images() (list []Image) {
	for _, s := range d.images {
		if s.started {
			list = append(list, Image{int(s.format), s.width, s.height, s.opacity, s.data})
		}
	}
	return list
}

// CurrentImage is the index of the image to show, or -1.
func (d *DragSource) CurrentImage() int {
	if (d.phase == PhaseBuilding || d.phase == PhaseStarting) && int(d.imageIndex) >= len(d.Images()) {
		return -1
	}
	return int(d.imageIndex)
}

// freeOffer clears everything but whether drags are offered.
func (d *DragSource) freeOffer() {
	*d = DragSource{Enabled: d.Enabled, ClientID: d.ClientID, imageIndex: d.imageIndex, limits: d.limits}
}

// active reports whether there can be a drag in the system.
func (d *DragSource) active() bool { return d.phase >= PhaseStarting }

// enable offers drags. It reports whether that changed.
func (d *DragSource) enable() Event {
	if d.Enabled {
		return eventNone
	}
	d.Enabled = true
	return EventOffers
}

// disable ends that. It reports whether a drag has to be canceled.
func (d *DragSource) disable() bool {
	active := d.active()
	d.freeOffer()
	d.Enabled = false
	return active
}

// offer handles a chunk of the types of a drag.
func (d *DragSource) offer(w *[]byte, m Metadata, payload string, continuation bool, t osc.Terminator) Event {
	if !d.Enabled {
		return d.abort(w, ErrnoEINVAL, "cannot add drag source mimes as not offerring drag", t)
	}
	if !continuation && d.phase == PhaseBuilding {
		d.freeOffer()
	}
	if d.allowed == 0 {
		d.allowed = m.Operation
	}
	switch {
	case d.allowed == 0:
		return d.abort(w, ErrnoEINVAL, "cannot add drag source mimes as allowed operations are not set", t)
	case d.active():
		return d.abort(w, ErrnoEINVAL, "cannot add drag source mimes as drag source is not being built", t)
	}
	d.phase = PhaseBuilding
	d.ClientID = m.ClientID
	if len(d.mimeList)+len(payload) > maxMIMEListBytes {
		return d.abort(w, ErrnoEFBIG, "drag source mimes size too large", t)
	}
	d.mimeList = append(d.mimeList, payload...)
	if m.More {
		return eventNone
	}

	d.items = nil
	for _, s := range mimeList(d.mimeList) {
		d.items = append(d.items, item{mime: s})
	}
	d.presentBytes = 0
	return eventNone
}

// present handles data or an image before the drag.
func (d *DragSource) present(w *[]byte, m Metadata, payload string, t osc.Terminator) Event {
	if m.X < 0 {
		return d.addImage(w, m, payload, t)
	}
	i := int(m.X)
	switch {
	case i >= len(d.items):
		return d.abort(w, ErrnoEINVAL, "pre-sent data item idx too large", t)
	case d.phase != PhaseBuilding:
		return d.abort(w, ErrnoEINVAL, "drag source not being currently built, cannot add pre-sent data", t)
	case len(payload)+d.presentBytes > d.limits.PresentBytes:
		return d.abort(w, ErrnoEFBIG, "too much pre-sent data", t)
	}
	d.presentBytes += len(payload)
	it := &d.items[i]
	var err error
	if it.data, err = it.decoder.Feed(it.data, []byte(payload)); err != nil {
		return d.abort(w, ErrnoEINVAL, "error while decoding base64 pre-sent data", t)
	}
	it.present = true
	return eventNone
}

func (d *DragSource) addImage(w *[]byte, m Metadata, payload string, t osc.Terminator) Event {
	if d.phase != PhaseBuilding {
		return d.abort(w, ErrnoEINVAL, "cannot add drag thumbnail as drag source not currently being built", t)
	}
	number := -int64(m.X)
	switch {
	case number+1 >= imageSlots:
		return d.abort(w, ErrnoEFBIG, "too many drag thumbnails", t)
	case d.imageBytes+len(payload) > d.limits.PresentBytes:
		return d.abort(w, ErrnoEFBIG, "drag thumbnails too large", t)
	}
	d.imageBytes += len(payload)

	s := &d.images[number]
	if !s.started {
		switch m.Y {
		case imageText, imageRGB, imageRGBA, imagePNG:
		default:
			return d.abort(w, ErrnoEINVAL, "unknown drag thumbnail format", t)
		}
		if m.Y != imageText && (m.PixelX < 1 || m.PixelY < 1) {
			return d.abort(w, ErrnoEINVAL, "invalid drag thumbnail image dimensions", t)
		}
		*s = imageSlot{
			started: true,
			format:  m.Y,
			width:   uint32(max(m.PixelX, 0)),
			height:  uint32(max(m.PixelY, 0)),
			opacity: m.Operation,
		}
	}
	var err error
	if s.data, err = s.decoder.Feed(s.data, []byte(payload)); err != nil {
		return d.abort(w, ErrnoEINVAL, "could not base64 decode drag thumbnail data", t)
	}
	return eventNone
}

// changeImage changes the image.
func (d *DragSource) changeImage(i uint32) Event {
	d.imageIndex = i
	if d.phase == PhaseStarted {
		return EventDragImage
	}
	return eventNone
}

// start starts the drag.
func (d *DragSource) start(w *[]byte, t osc.Terminator) Event {
	if d.phase != PhaseBuilding {
		return d.abort(w, ErrnoEINVAL, "cannot start drag as drag source is not being built", t)
	}

	// Data before the drag has no end of its own.
	var err error
	for i := range d.items {
		it := &d.items[i]
		if it.data, err = it.decoder.FinishUnpadded(it.data); err != nil {
			return d.abort(w, ErrnoEINVAL, "error while decoding base64 pre-sent data", t)
		}
	}
	for i := range d.images {
		s := &d.images[i]
		if s.data, err = s.decoder.FinishUnpadded(s.data); err != nil {
			return d.abort(w, ErrnoEINVAL, "could not base64 decode drag thumbnail data", t)
		}
	}

	total := 0
	for i := range d.images {
		s := &d.images[i]
		if len(s.data) == 0 {
			// As in Kitty, it is not an image.
			*s = imageSlot{}
			continue
		}
		pixels := uint64(s.width) * uint64(s.height)
		switch s.format {
		case imageRGB:
			if uint64(len(s.data)) != pixels*3 {
				return d.abort(w, ErrnoEINVAL, "drag thumbnail RGB data not correct size", t)
			}
			s.expandRGB()
		case imageRGBA:
			if uint64(len(s.data)) != pixels*4 {
				return d.abort(w, ErrnoEINVAL, "drag thumbnail size incorrect", t)
			}
		}
		total += len(s.data)
		if total > 2*d.limits.PresentBytes {
			return d.abort(w, ErrnoEFBIG, "too large a drag thumbnail", t)
		}
	}
	d.phase = PhaseStarting
	return EventDragStart
}

func (s *imageSlot) expandRGB() {
	rgba := make([]byte, 0, len(s.data)/3*4)
	for b := s.data; len(b) > 0; b = b[3:] {
		rgba = append(rgba, b[0], b[1], b[2], 0xFF)
	}
	s.data, s.format = rgba, imageRGBA
}

// StartResult answers that the drag started, or why it did not. The data and the
// images from before the drag are gone if it started.
func (d *DragSource) StartResult(w *[]byte, e Errno) error {
	if d.phase != PhaseStarting {
		return ErrWrongPhase
	}
	if e != ErrnoNone {
		desc := "failed to start drag in OS"
		if e == ErrnoEPERM {
			desc = "permission to start drag denied, this can happen if the user has already released the drag or if the mouse has moved out of the window"
		}
		d.abort(w, e, desc, osc.ST)
		return nil
	}
	for i := range d.items {
		d.items[i] = item{mime: d.items[i].mime}
	}
	d.bufferedBytes = 0
	d.images = [imageSlots]imageSlot{}
	d.phase = PhaseStarted
	*w = appendError(*w, 'E', requestKeys{}, d.ClientID, ErrnoOK, "", osc.ST)
	return nil
}

// Gesture asks the program to start a drag.
func (d *DragSource) Gesture(w *[]byte, p dnd.Position) error {
	if !d.Enabled {
		return ErrNotEnabled
	}
	header := fmt.Sprintf("t=o:x=%d:y=%d:X=%d:Y=%d", p.CellX, p.CellY, p.PixelX, p.PixelY)
	*w = appendMessage(*w, header, d.ClientID, "", false, osc.ST)
	return nil
}

func (d *DragSource) started() bool { return d.phase == PhaseStarted || d.phase == PhaseDropped }

// Report reports a [dnd.DragAccepted], [dnd.DragOperation], [dnd.DragDropped],
// or [dnd.DragFinished] to the program, if the drag started.
func (d *DragSource) Report(w *[]byte, in dnd.DragInput) {
	if !d.started() {
		return
	}
	header := ""
	switch in := in.(type) {
	case dnd.DragAccepted:
		header = "t=e:x=1"
		if in.Index >= 0 {
			header += fmt.Sprintf(":y=%d", in.Index)
		}
	case dnd.DragOperation:
		header = "t=e:x=2:o=1"
		if in.Operation == dnd.Move {
			header = "t=e:x=2:o=2"
		}
	case dnd.DragDropped:
		header = "t=e:x=3"
	case dnd.DragFinished:
		header = "t=e:x=4:y=0"
		if in.Canceled {
			header = "t=e:x=4:y=1"
		}
	default:
		return
	}
	*w = appendMessage(*w, header, d.ClientID, "", false, osc.ST)
	switch in.(type) {
	case dnd.DragDropped:
		d.phase = PhaseDropped
	case dnd.DragFinished:
		d.freeOffer()
	}
}

// RequestData requests the data of a type. The answer is taken with
// [DragSource.TakeData]. Until then the request is not repeated.
func (d *DragSource) RequestData(w *[]byte, index int) error {
	if !d.started() || index < 0 || index >= len(d.items) {
		return ErrNotFound
	}
	it := &d.items[index]
	if it.requested {
		return nil
	}
	d.bufferedBytes -= len(it.data)
	*it = item{mime: it.mime, requested: true}
	*w = appendMessage(*w, fmt.Sprintf("t=e:x=5:y=%d", index), d.ClientID, "", false, osc.ST)
	return nil
}

// TakeData returns the data of a type that was received since the last call. The
// error is not empty if the program failed. Once it is complete or failed, it
// can be requested again.
func (d *DragSource) TakeData(index int) (_ []byte, _ dnd.DataStatus, _ Errno, _ error) {
	if !d.started() || index < 0 || index >= len(d.items) {
		return nil, 0, ErrnoNone, ErrNotFound
	}
	it := &d.items[index]
	b, status, e := it.data, dnd.DataPending, it.failed
	it.data = nil
	d.bufferedBytes -= len(b)
	switch {
	case e != ErrnoNone:
		status = dnd.DataFailed
	case it.complete:
		status = dnd.DataComplete
	}
	if status != dnd.DataPending {
		*it = item{mime: it.mime}
	}
	return b, status, e, nil
}

// itemData handles data during the drag, or an error.
func (d *DragSource) itemData(w *[]byte, m Metadata, payload string, failed bool, t osc.Terminator) Event {
	switch {
	case !d.started():
		return d.abort(w, ErrnoEINVAL, "cannot process drag source item data as drag has not been started", t)
	case m.Y < 0 || int(m.Y) >= len(d.items):
		return d.abort(w, ErrnoEINVAL, "cannot process drag source item data as item index is out of bounds", t)
	}
	it := &d.items[m.Y]
	if failed {
		it.failed = parseErrno(payload)
		return EventDragData
	}

	// The last chunk is empty. The padding can be missing.
	before := len(it.data)
	var err error
	if !m.More && payload == "" {
		it.data, err = it.decoder.FinishUnpadded(it.data)
		it.complete = err == nil
	} else {
		if d.bufferedBytes+it.decoder.MaxLen(len(payload)) > d.limits.BufferedBytes {
			return d.abort(w, ErrnoEFBIG, "too much drag source item data", t)
		}
		it.data, err = it.decoder.Feed(it.data, []byte(payload))
	}
	if err != nil {
		return d.abort(w, ErrnoEINVAL, "failed to base64 decode drag source item data", t)
	}
	d.bufferedBytes += len(it.data) - before
	return EventDragData
}

// cancel ends the drag. It reports whether one has to be canceled.
func (d *DragSource) cancel() bool {
	active := d.active()
	d.freeOffer()
	return active
}

// abort ends the drag with an error.
func (d *DragSource) abort(w *[]byte, e Errno, desc string, t osc.Terminator) Event {
	*w = appendError(*w, 'E', requestKeys{}, d.ClientID, e, desc, t)
	if d.cancel() {
		return EventDragCancel
	}
	return eventNone
}

// parseErrno parses an error of a program. Like in Kitty, others are EIO.
func parseErrno(s string) Errno {
	for _, e := range []Errno{ErrnoENOENT, ErrnoEPERM, ErrnoEINVAL, ErrnoENOMEM, ErrnoEFBIG, ErrnoEIO, ErrnoEMFILE} {
		if strings.HasPrefix(s, string(e)) {
			return e
		}
	}
	return ErrnoEIO
}
