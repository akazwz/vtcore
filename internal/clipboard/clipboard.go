// Ported from Ghostty src/terminal/clipboard.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package clipboard has the types for access of programs to clipboards.
package clipboard

// Location is a clipboard.
type Location uint8

// Clipboards.
const (
	Standard Location = iota
	Selection
	Primary
)

// IsTextMIME reports whether a type is plain text. It knows the names of several
// systems.
func IsTextMIME(s string) bool {
	switch s {
	case "text/plain", "text/plain;charset=utf-8", "UTF8_STRING", "TEXT", "STRING":
		return true
	}
	return false
}

// Content is the data of a clipboard in one of its types.
type Content struct {
	MIME string
	Data []byte
}

// Text returns the first data that is text, or nil.
func Text(list []Content) []byte {
	for _, c := range list {
		if IsTextMIME(c.MIME) {
			return c.Data
		}
	}
	return nil
}

// Write is a request of a program to write a clipboard. It waits for the answer.
type Write struct {
	Location Location

	// Contents is empty to clear the clipboard.
	Contents []Content

	// Name is the name of the program, to ask the user. It can be empty.
	Name string

	// Granted is set if the user does not need to be asked, because of an
	// earlier answer.
	Granted bool

	// CanRemember is set if the answer can be remembered.
	CanRemember bool
}

// Status is the result of a request. The zero value denies it.
type Status uint8

// Results.
const (
	Denied Status = iota
	Success
	Unsupported
	Busy
	InvalidData // only for writes
	IOError

	// Pending is the answer to a read that is answered later, with its ID,
	// as Ghostty's application does: after the clipboard was read, maybe
	// after asking the user. Only a read can wait; as the answer to a write,
	// or the later answer to a read, it denies.
	Pending
)

// WriteResult is the answer to a [Write].
type WriteResult struct {
	Status Status

	// Remember is set to grant later requests of the program, if it was
	// successful.
	Remember bool
}

// Read is a request of a program to read a clipboard. It waits for the answer,
// unless that is [Pending].
type Read struct {
	// ID is the request among the terminal's reads, for an answer that comes
	// later. It is never 0, and each read has a larger one.
	ID uint64

	Location Location

	// MIMEs are the types that the program wants.
	MIMEs []string

	// List is set if the program wants to know the types that are available.
	List bool

	// Name, Granted, and CanRemember are as in [Write]. Granted is never set if
	// there are no MIMEs: then the user does not need to be asked.
	Name        string
	Granted     bool
	CanRemember bool
}

// ReadResult is the answer to a [Read].
type ReadResult struct {
	Status Status

	// Contents are the types that the program wants and the clipboard has.
	Contents []Content

	// Available are all types of the clipboard, if List was set.
	Available []string

	Remember bool
}
