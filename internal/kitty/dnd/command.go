// Ported from Ghostty src/terminal/kitty/dnd_command.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package dnd is the drag and drop protocol of Kitty, OSC 72.
//
// Programs can accept drops ([DropTarget]) and offer drags ([DragSource]).
// [HandleCommand] handles their commands, and [State.DropInput] and
// [State.DragInput] report what happens.
//
// All programs are treated as local ones: there is no transfer of files of other
// machines. Responses use the terminator of the command, where Kitty always uses
// ST.
//
// See https://sw.kovidgoyal.net/kitty/dnd-protocol/.
package dnd

import (
	"math"
	"strings"

	"github.com/akazwz/vtcore/internal/dnd"
)

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("dnd: assertion failed")
	}
}

// Metadata is the part of a command before the payload.
type Metadata struct {
	// Type is 0 if there is none. Then the command is ignored.
	Type EventType

	// More is set if there are more chunks.
	More bool

	// ClientID is for multiplexers. All responses have it.
	ClientID uint32

	// Operation depends on the type.
	Operation uint32

	X, Y           int32 // cells
	PixelX, PixelY int32
}

// ParseMetadata parses metadata. Like in Kitty, the whole command is ignored if
// it is not valid.
func ParseMetadata(s string) (m Metadata, ok bool) {
	for pos := 0; pos < len(s); pos++ {
		key := s[pos]
		if pos+2 >= len(s) || s[pos+1] != '=' || !strings.ContainsRune("tmioxyXY", rune(key)) {
			return Metadata{}, false
		}
		pos += 2

		if key == 't' {
			m.Type = EventType(s[pos])
			if !m.Type.valid() {
				return Metadata{}, false
			}
			pos++
		} else {
			negative := strings.ContainsRune("xyXY", rune(key)) && s[pos] == '-'
			if negative {
				pos++
			}
			n, v, ok := parseUnsigned(s[pos:])
			if !ok {
				return Metadata{}, false
			}
			pos += n

			// Like in Kitty it wraps around.
			signed := int32(v)
			if negative {
				signed = -signed
			}
			switch key {
			case 'm':
				m.More = v != 0
			case 'i':
				m.ClientID = v
			case 'o':
				m.Operation = v
			case 'x':
				m.X = signed
			case 'y':
				m.Y = signed
			case 'X':
				m.PixelX = signed
			case 'Y':
				m.PixelY = signed
			}
		}

		if pos < len(s) && s[pos] != ':' {
			return Metadata{}, false
		}
	}
	return m, true
}

// parseUnsigned parses up to 10 digits. n is how many there are.
func parseUnsigned(s string) (n int, v uint32, ok bool) {
	var acc uint64
	for n < len(s) && n < 10 && s[n] >= '0' && s[n] <= '9' {
		acc = acc*10 + uint64(s[n]-'0')
		n++
	}
	return n, uint32(acc), n > 0 && acc <= math.MaxUint32
}

// EventType is the type of a command or a message to the program. Most have
// another meaning in each direction.
type EventType byte

// Event types.
const (
	// The program accepts drops. With x=1 the payload identifies its machine.
	EventRegister EventType = 'a'
	// The program does not accept drops.
	EventUnregister EventType = 'A'
	// From the program: whether it accepts the drag. To it: the drag moved, or
	// left if x and y are -1.
	EventStatus EventType = 'm'
	// To the program: a drop.
	EventDrop EventType = 'M'
	// From the program: a request for data, or the end of the drop if x, y, and
	// Y are 0. To it: the data.
	EventRequest EventType = 'r'
	// To the program: a request failed.
	EventRequestError EventType = 'R'
	// From the program: offer drags with x=1, stop with x=2, and the types of a
	// drag with x=0. To it: start a drag.
	EventOffer EventType = 'o'
	// From the program: data before a drag, for the type x, or an image if x
	// is negative.
	EventPresent EventType = 'p'
	// From the program: start the drag with x=-1, or change its image to x.
	EventStartDrag EventType = 'P'
	// From the program: data for the type y. To it: what happens to the drag.
	EventDrag EventType = 'e'
	// From the program: an error for the type y, or of the drag if it is -1. To
	// it: the result of starting the drag.
	EventDragError EventType = 'E'
	// Files of other machines.
	EventRemoteData EventType = 'k'
	// A query for support, and the response.
	EventQuery EventType = 'q'
)

func (t EventType) valid() bool { return strings.IndexByte("aAmMrRopPeEkq", byte(t)) >= 0 }

// operationOf returns an operation of a command. Like in Kitty, other values are
// none.
func operationOf(v uint32) dnd.Operation {
	switch v {
	case 1:
		return dnd.Copy
	case 2:
		return dnd.Move
	}
	return dnd.None
}

// operationsValue is the value of a key for the operations that are allowed.
func operationsValue(o dnd.Operations) (v int) {
	if o.Copy {
		v |= 1
	}
	if o.Move {
		v |= 2
	}
	return v
}

// RequestKind is the kind of a [Request].
type RequestKind uint8

const (
	// RequestConclude ends the drop.
	RequestConclude RequestKind = iota
	// RequestMIME asks for data.
	RequestMIME
	// RequestURI asks for a file of another machine.
	RequestURI
	// RequestDir asks for an entry of a directory of another machine.
	RequestDir
)

// Request is a request for data of a drop. Which kind it is depends on the keys
// that are not 0.
type Request struct {
	Kind RequestKind

	// Operation is for RequestConclude.
	Operation dnd.Operation

	// MIME is the type from 1, for RequestMIME and RequestURI. URI is the file
	// from 1.
	MIME, URI int32

	// Handle and Entry are for RequestDir.
	Handle, Entry int32
}

// NewRequest returns the request of a command.
func NewRequest(m Metadata) Request {
	switch {
	case m.PixelY != 0:
		return Request{Kind: RequestDir, Handle: m.PixelY, Entry: m.X}
	case m.Y != 0:
		return Request{Kind: RequestURI, MIME: m.X, URI: m.Y}
	case m.X != 0:
		return Request{Kind: RequestMIME, MIME: m.X}
	}
	return Request{Operation: operationOf(m.Operation)}
}

// Chunking is the state of a command with many chunks. All have the metadata of
// the first one, except for whether there are more.
type Chunking struct {
	Active   bool
	Metadata Metadata
}

// Apply returns the metadata for a chunk.
func (c *Chunking) Apply(m Metadata) Metadata {
	if c.Active {
		c.Active = m.More
		n := c.Metadata
		n.More = m.More
		return n
	}
	if m.More {
		c.Active, c.Metadata = true, m
	}
	return m
}
