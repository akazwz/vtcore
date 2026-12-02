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
)

// ClipboardContent is clipboard data for a single MIME type.
type ClipboardContent = clipboard.Content

// ClipboardWrite is a program's request to write to a clipboard.
type ClipboardWrite = clipboard.Write

// ClipboardWriteResult is the host's response to a [ClipboardWrite].
type ClipboardWriteResult = clipboard.WriteResult

// ClipboardRead is a program's request to read from a clipboard.
type ClipboardRead = clipboard.Read

// ClipboardReadResult is the host's response to a [ClipboardRead].
type ClipboardReadResult = clipboard.ReadResult

// IsTextMIME reports whether a MIME type represents plain text.
func IsTextMIME(mime string) bool { return clipboard.IsTextMIME(mime) }

// ClipboardText returns the first plain-text payload from list, or nil.
func ClipboardText(list []ClipboardContent) []byte { return clipboard.Text(list) }
