// Ported from Ghostty src/terminal/stream_terminal.zig and paste.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package terminal

import (
	stdbase64 "encoding/base64"
	"errors"
	"slices"

	"github.com/akazwz/vtcore/internal/base64"
	"github.com/akazwz/vtcore/internal/clipboard"
	"github.com/akazwz/vtcore/internal/dnd"
	kittyclipboard "github.com/akazwz/vtcore/internal/kitty/clipboard"
	kittydnd "github.com/akazwz/vtcore/internal/kitty/dnd"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/paste"
)

// ClipboardContents handles OSC 52, which can only read and write text.
func (h *Handler) ClipboardContents(c osc.ClipboardContents) {
	loc := clipboard.Standard
	switch c.Kind {
	case 's':
		loc = clipboard.Selection
	case 'p':
		loc = clipboard.Primary
	}
	if c.Data == "?" {
		h.readText(loc, c.Terminator)
		return
	}
	if h.Effects.ClipboardWrite == nil {
		return
	}
	w := clipboard.Write{Location: loc}
	if c.Data != "" {
		// Data that is not valid is not written at all.
		data, err := base64.AppendStrict(nil, c.Data, true)
		if err != nil {
			return
		}
		w.Contents = []clipboard.Content{{MIME: "text/plain", Data: data}}
	}
	h.Effects.ClipboardWrite(w)
}

func (h *Handler) readText(loc clipboard.Location, t osc.Terminator) {
	if h.Effects.ClipboardRead == nil {
		return
	}
	p := pendingRead{location: loc, terminator: t}
	if len(h.pendingReads) >= maxPendingReads {
		h.answerRead(p, clipboard.ReadResult{Status: clipboard.Busy})
		return
	}
	p.id = h.nextReadID()
	h.answerOrWait(p, h.Effects.ClipboardRead(clipboard.Read{
		ID:       p.id,
		Location: loc,
		MIMEs:    []string{"text/plain"},
	}))
}

// answerText answers OSC 52.
func (h *Handler) answerText(p pendingRead, r clipboard.ReadResult) {
	var data []byte
	if r.Status == clipboard.Success {
		data = clipboard.Text(r.Contents)
	}
	// The program waits, so it gets an answer in any case.
	kind := "c"
	switch p.location {
	case clipboard.Selection:
		kind = "s"
	case clipboard.Primary:
		kind = "p"
	}
	b := []byte("\x1b]52;" + kind + ";")
	b = stdbase64.StdEncoding.AppendEncode(b, data)
	h.writePTY(append(b, p.terminator.String()...))
}

// maxPendingReads is the limit of reads that wait for their answer. Beyond it
// a read is busy at once.
const maxPendingReads = 16

// pendingRead is what the answer to a read needs, also if it comes later
// ([clipboard.Pending]). The application of the source keeps the same
// (apprt.ClipboardRequest).
type pendingRead struct {
	id         uint64
	location   clipboard.Location
	terminator osc.Terminator

	// kitty is set for OSC 5522, which has the rest.
	kitty bool
	// kittyID is the ID of the request in its metadata.
	kittyID string
	// mimes are the types to serve, and list is set to list all.
	mimes []string
	list  bool
	// password is the one to remember, or empty.
	password string
}

func (h *Handler) nextReadID() uint64 {
	h.lastReadID++
	return h.lastReadID
}

// answerOrWait answers a read, or keeps it for [Handler.AnswerClipboardRead].
func (h *Handler) answerOrWait(p pendingRead, r clipboard.ReadResult) {
	if r.Status != clipboard.Pending {
		h.answerRead(p, r)
		return
	}
	// The effect may keep the request, and its types with it.
	p.mimes = slices.Clone(p.mimes)
	h.pendingReads = append(h.pendingReads, p)
}

func (h *Handler) answerRead(p pendingRead, r clipboard.ReadResult) {
	if p.kitty {
		h.answerKitty(p, r)
	} else {
		h.answerText(p, r)
	}
}

// AnswerClipboardRead answers a read that [Effects.ClipboardRead] answered
// with [clipboard.Pending], with what the effect would have returned. It
// reports whether there was such a read; one that has its answer has none.
func (h *Handler) AnswerClipboardRead(id uint64, r clipboard.ReadResult) bool {
	i := slices.IndexFunc(h.pendingReads, func(p pendingRead) bool { return p.id == id })
	if i < 0 {
		return false
	}
	p := h.pendingReads[i]
	h.pendingReads = slices.Delete(h.pendingReads, i, i+1)
	h.answerRead(p, r)
	return true
}

// KittyClipboard handles OSC 5522.
func (h *Handler) KittyClipboard(c osc.KittyClipboard) {
	m, ok, err := kittyclipboard.ParseMetadata(c.Metadata)
	if err != nil {
		op, _ := kittyclipboard.ParseOperation(c.Metadata)
		if h.clipboardWrite != nil && (op == osc.ClipboardWdata || op == osc.ClipboardWalias) {
			h.finishWrite(osc.StatusEINVAL, c.Terminator)
		}
		return
	}
	if !ok {
		return
	}
	switch m.Op {
	case osc.ClipboardRead:
		h.kittyRead(m, c)
	case osc.ClipboardWrite:
		h.beginWrite(m, c.Terminator)
	case osc.ClipboardWdata:
		h.writeData(m, c)
	case osc.ClipboardWalias:
		h.writeAlias(m, c)
	}
}

var readStatus = map[clipboard.Status]osc.ClipboardStatus{
	clipboard.Denied:      osc.StatusEPERM,
	clipboard.Unsupported: osc.StatusENOSYS,
	clipboard.Busy:        osc.StatusEBUSY,
	clipboard.InvalidData: osc.StatusEINVAL,
	clipboard.IOError:     osc.StatusEIO,
	clipboard.Success:     osc.StatusDONE,
	clipboard.Pending:     osc.StatusEPERM, // not an answer
}

func (h *Handler) kittyRead(m kittyclipboard.Metadata, c osc.KittyClipboard) {
	// Like Kitty, do not answer.
	list, err := kittyclipboard.DecodeMIMEs(c.Payload)
	if err != nil {
		return
	}
	p := pendingRead{kitty: true, kittyID: m.ID, location: m.Location, terminator: c.Terminator}
	if h.Effects.ClipboardRead == nil {
		h.kittyReadStatus(p, osc.StatusEPERM)
		return
	}

	all := len(list)
	list = slices.DeleteFunc(list, func(s string) bool { return s == kittyclipboard.TargetsMIME })
	p.list = len(list) < all
	p.mimes = list[:min(len(list), kittyclipboard.MaxReadMIMEs)]

	// A password needs a name.
	p.password = m.Password
	if m.Name == "" {
		p.password = ""
	}
	// Before a grant is used.
	if len(h.pendingReads) >= maxPendingReads {
		h.kittyReadStatus(p, osc.StatusEBUSY)
		return
	}
	// A grant that is used once must be kept for the data, if only the types
	// are requested.
	granted := !kittyclipboard.ReadPromptExempt(len(p.mimes)) &&
		h.Grants.Use(p.password, kittyclipboard.DirectionRead)

	p.id = h.nextReadID()
	h.answerOrWait(p, h.Effects.ClipboardRead(clipboard.Read{
		ID:          p.id,
		Location:    m.Location,
		MIMEs:       p.mimes,
		List:        p.list,
		Name:        m.Name,
		Granted:     granted,
		CanRemember: p.password != "",
	}))
}

// answerKitty answers OSC 5522.
func (h *Handler) answerKitty(p pendingRead, r clipboard.ReadResult) {
	if r.Status != clipboard.Success {
		h.kittyReadStatus(p, readStatus[r.Status])
		return
	}
	if r.Remember && p.password != "" {
		h.Grants.Grant(p.password, kittyclipboard.DirectionRead, false)
	}

	// The types asked for, in their order and by their names: any name of
	// text is served the text, which a host has by one name alone, as in
	// Ghostty's application (Surface.completeKittyClipboardRead). A type it
	// has not is left out, which is how the protocol says so.
	var contents []clipboard.Content
	for _, s := range p.mimes {
		i := slices.IndexFunc(r.Contents, func(c clipboard.Content) bool {
			return c.MIME == s || clipboard.IsTextMIME(s) && clipboard.IsTextMIME(c.MIME)
		})
		if i >= 0 {
			contents = append(contents, clipboard.Content{MIME: s, Data: r.Contents[i].Data})
		}
	}
	h.writePTY(kittyclipboard.ReadSuccess{
		Primary:    p.location == clipboard.Primary,
		ID:         p.kittyID,
		List:       p.list,
		Available:  r.Available,
		Contents:   contents,
		Terminator: p.terminator,
	}.Append(nil))
}

func (h *Handler) kittyReadStatus(p pendingRead, s osc.ClipboardStatus) {
	h.writePTY(kittyclipboard.Response{Op: osc.ClipboardRead, Status: s, ID: p.kittyID, Terminator: p.terminator}.Append(nil))
}

func (h *Handler) beginWrite(m kittyclipboard.Metadata, t osc.Terminator) {
	// It replaces another one without an answer.
	h.clipboardWrite = nil
	if h.Effects.ClipboardWrite == nil {
		h.respondWrite(osc.StatusENOSYS, m.ID, t)
		return
	}
	h.clipboardWrite = kittyclipboard.NewTransaction(m, h.KittyClipboardMaxBytes)
}

func (h *Handler) writeData(m kittyclipboard.Metadata, c osc.KittyClipboard) {
	if h.clipboardWrite == nil {
		return
	}
	if m.MIME == "" {
		h.commitWrite(c.Terminator)
		return
	}
	h.checkWrite(h.clipboardWrite.Data(m.MIME, c.Payload), c.Terminator)
}

func (h *Handler) writeAlias(m kittyclipboard.Metadata, c osc.KittyClipboard) {
	if h.clipboardWrite == nil {
		return
	}
	err := kittyclipboard.ErrInvalid
	if m.MIME != "" {
		err = h.clipboardWrite.Alias(m.MIME, c.Payload)
	}
	h.checkWrite(err, c.Terminator)
}

// checkWrite ends the transaction if there is an error.
func (h *Handler) checkWrite(err error, t osc.Terminator) {
	switch {
	case errors.Is(err, kittyclipboard.ErrTooLarge):
		h.finishWrite(osc.StatusEFBIG, t)
	case err != nil:
		h.finishWrite(osc.StatusEINVAL, t)
	}
}

func (h *Handler) commitWrite(t osc.Terminator) {
	tx := h.clipboardWrite
	contents, err := tx.Commit()
	switch {
	case err != nil:
		h.finishWrite(osc.StatusEINVAL, t)
		return
	case h.Effects.ClipboardWrite == nil:
		h.finishWrite(osc.StatusENOSYS, t)
		return
	}

	password := tx.Password
	if tx.Name == "" {
		password = ""
	}
	r := h.Effects.ClipboardWrite(clipboard.Write{
		Location:    tx.Location,
		Contents:    contents,
		Name:        tx.Name,
		Granted:     h.Grants.Use(password, kittyclipboard.DirectionWrite),
		CanRemember: password != "",
	})
	if r.Status == clipboard.Success && r.Remember && password != "" {
		h.Grants.Grant(password, kittyclipboard.DirectionWrite, false)
	}
	h.finishWrite(readStatus[r.Status], t)
}

// finishWrite ends the transaction with its answer.
func (h *Handler) finishWrite(s osc.ClipboardStatus, t osc.Terminator) {
	id := h.clipboardWrite.ID
	h.clipboardWrite = nil
	h.respondWrite(s, id, t)
}

func (h *Handler) respondWrite(s osc.ClipboardStatus, id string, t osc.Terminator) {
	h.writePTY(kittyclipboard.Response{Op: osc.ClipboardWrite, Status: s, ID: id, Terminator: t}.Append(nil))
}

// KittyDnd handles OSC 72.
func (h *Handler) KittyDnd(c osc.KittyDnd) {
	sides := kittydnd.Sides{Drop: h.Effects.Drop != nil, Drag: h.Effects.Drag != nil}
	if !sides.Drop && !sides.Drag {
		return
	}
	t := h.Terminal
	var resp []byte
	events := kittydnd.HandleCommand(&t.Dnd, &resp, sides, t.DndLimits, c)
	h.writePTY(resp)

	// Effects can change the state and send messages of their own.
	for _, e := range events {
		if !e.IsDrop() {
			kittydnd.DragEvents(&t.Dnd, e, func(e dnd.DragEvent) {
				if h.Effects.Drag != nil {
					h.Effects.Drag(e)
				}
			})
		} else if h.Effects.Drop != nil {
			if e, ok := kittydnd.DropEvent(t.Dnd, e); ok {
				h.Effects.Drop(e)
			}
		}
	}
}

// DropInput reports what happens to a drop to the terminal. The event is the
// next one, or nil. The error is [kittydnd.ErrInactive] if no program accepts
// drops.
func (h *Handler) DropInput(in dnd.DropInput) (dnd.DropEvent, error) {
	if h.Terminal.Dnd == nil {
		return nil, kittydnd.ErrInactive
	}
	var b []byte
	e, err := h.Terminal.Dnd.DropInput(&b, in)
	h.writePTY(b)
	return e, err
}

// DragInput reports what happens to a drag out of the terminal.
func (h *Handler) DragInput(in dnd.DragInput) error {
	if h.Terminal.Dnd == nil {
		return kittydnd.ErrInactive
	}
	var b []byte
	err := h.Terminal.Dnd.DragInput(&b, in)
	h.writePTY(b)
	return err
}

// Errors of [Handler.Paste].
var (
	// ErrUnsafePaste means that the text could run commands.
	ErrUnsafePaste = errors.New("terminal: unsafe paste")
	// ErrNoWritePTY means that nothing can be written.
	ErrNoWritePTY = errors.New("terminal: no effect to write to the PTY")
)

// Paste is what the user pastes.
type Paste struct {
	// Insert is set for text that is not from a clipboard, such as dropped
	// text. Only a paste from a clipboard can be an event. Location is the
	// clipboard.
	Insert   bool
	Location clipboard.Location

	// MIMEs are the available types, the best one first.
	MIMEs []string

	// Read reads one of them. It is called at most once, and only for text.
	Read func(mime string) ([]byte, error)

	// AllowUnsafe allows text that could run commands. Ask the user after
	// [ErrUnsafePaste].
	AllowUnsafe bool
}

// PasteText returns the paste of text that does not come from a clipboard.
func PasteText(text string) Paste {
	return Paste{
		Insert: true,
		MIMEs:  []string{"text/plain"},
		Read:   func(string) ([]byte, error) { return []byte(text), nil },
	}
}

// pasteChunk is the size of the writes of a paste.
const pasteChunk = 4096

// Paste pastes: as an event with mode 5522, if the clipboard can be read, or as
// text. It reports whether anything was written, which is not the case without
// text. If there is an error nothing was written.
func (h *Handler) Paste(p Paste) (written bool, _ error) {
	if h.Effects.WritePTY == nil {
		return false, ErrNoWritePTY
	}
	if !p.Insert && h.Terminal.Modes.Get(mode.KittyPasteEvents) && h.Effects.ClipboardRead != nil {
		password := kittyclipboard.GeneratePassword()
		h.Grants.Grant(password, kittyclipboard.DirectionRead, true)
		h.writePTY(kittyclipboard.PasteEvent{
			Primary:   p.Location != clipboard.Standard,
			Password:  password,
			Available: p.MIMEs[:min(len(p.MIMEs), kittyclipboard.MaxListingMIMEs)],
		}.Append(nil))
		return true, nil
	}

	i := slices.IndexFunc(p.MIMEs, clipboard.IsTextMIME)
	if i < 0 {
		return false, nil
	}
	text, err := p.Read(p.MIMEs[i])
	if err != nil || len(text) == 0 {
		return false, err
	}
	bracketed := h.Terminal.Modes.Get(mode.BracketedPaste)
	if !p.AllowUnsafe && !paste.IsSafe(text, bracketed) {
		return false, ErrUnsafePaste
	}
	for chunk := range slices.Chunk(paste.Append(nil, text, bracketed), pasteChunk) {
		h.writePTY(chunk)
	}
	return true, nil
}
