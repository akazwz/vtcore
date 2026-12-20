package vtcore

import "github.com/akazwz/vtcore/internal/clipboard"

// ClipboardLocation identifies a system clipboard.
type ClipboardLocation = clipboard.Location

// System clipboards.
const (
	ClipboardStandard  = clipboard.Standard
	ClipboardSelection = clipboard.Selection
	ClipboardPrimary   = clipboard.Primary
)

// ClipboardStatus is the result of a clipboard request. The zero value denies it.
type ClipboardStatus = clipboard.Status

// Clipboard request results.
const (
	ClipboardDenied      = clipboard.Denied
	ClipboardSuccess     = clipboard.Success
	ClipboardUnsupported = clipboard.Unsupported
	ClipboardBusy        = clipboard.Busy
	ClipboardInvalidData = clipboard.InvalidData
	ClipboardIOError     = clipboard.IOError

	// ClipboardPending answers a read later, with
	// [Terminal.AnswerClipboardRead]. Only a read can wait: as the answer to
	// a write, or the later answer to a read, it denies.
	ClipboardPending = clipboard.Pending
)

// ClipboardContent is clipboard data for a single MIME type.
type ClipboardContent = clipboard.Content

// ClipboardWrite is a program's request to write to a clipboard.
type ClipboardWrite = clipboard.Write

// ClipboardWriteResult is the host's response to a [ClipboardWrite].
type ClipboardWriteResult = clipboard.WriteResult

// ClipboardRead is a program's request to read from a clipboard. Its ID is
// for an answer that comes later.
type ClipboardRead = clipboard.Read

// ClipboardReadResult is the host's response to a [ClipboardRead].
type ClipboardReadResult = clipboard.ReadResult

// IsTextMIME reports whether a MIME type represents plain text.
func IsTextMIME(mime string) bool { return clipboard.IsTextMIME(mime) }

// ClipboardText returns the first plain-text payload from list, or nil.
func ClipboardText(list []ClipboardContent) []byte { return clipboard.Text(list) }

// AnswerClipboardRead answers a read that [Events.ClipboardRead] answered with
// [ClipboardPending], by the request's ID: the program gets what it would have
// got had the event returned r then, with [Events.Reply], and a read to
// remember grants the program's later reads, as Ghostty's application answers
// after it read the clipboard or asked the user. A read that waits for no
// answer, because it has one or never waited, gets nothing. At most 16 reads
// wait: the next is busy at once (an empty clipboard for OSC 52), without
// the event. It is not called from an event.
func (t *Terminal) AnswerClipboardRead(id uint64, r ClipboardReadResult) {
	defer t.begin()()
	t.handler.AnswerClipboardRead(id, r)
}
