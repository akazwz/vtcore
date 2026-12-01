// Ported from Ghostty src/terminal/kitty/clipboard_response.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package clipboard

import (
	"encoding/base64"
	"strings"

	"github.com/akazwz/vtcore/internal/clipboard"
	"github.com/akazwz/vtcore/internal/osc"
)

const (
	// readChunkSize is the size of a chunk before it is encoded.
	readChunkSize = 4096

	// MaxReadMIMEs is the limit of types of a request. There is no data for
	// more, as if they were not available.
	MaxReadMIMEs = 4

	// TargetsMIME asks for the list of types.
	TargetsMIME = "."

	// MaxListingMIMEs is the limit of types in the list of a paste.
	MaxListingMIMEs = 16
)

// Response is a packet.
type Response struct {
	Op       osc.ClipboardOperation
	Status   osc.ClipboardStatus
	Primary  bool
	ID       string
	MIME     string
	Password string

	// Payload is not encoded. If it is empty there is none.
	Payload []byte

	Terminator osc.Terminator
}

// Append appends the packet.
func (r Response) Append(b []byte) []byte {
	b = r.appendMetadata(b)
	if len(r.Payload) > 0 {
		b = append(b, ';')
		b = base64.StdEncoding.AppendEncode(b, r.Payload)
	}
	return append(b, r.Terminator.String()...)
}

// appendMetadata appends everything up to the payload, in the order of Kitty.
func (r Response) appendMetadata(b []byte) []byte {
	b = append(b, "\x1b]5522;type="+r.Op.String()+":status="+r.Status.String()...)
	if r.Primary {
		b = append(b, ":loc=primary"...)
	}
	if r.ID != "" {
		b = append(b, ":id="+r.ID...)
	}
	if r.MIME != "" {
		b = append(b, ":mime="...)
		b = base64.StdEncoding.AppendEncode(b, []byte(r.MIME))
	}
	if r.Password != "" {
		b = append(b, ":pw="...)
		b = base64.StdEncoding.AppendEncode(b, []byte(r.Password))
	}
	return b
}

// ReadSuccess is the response to a read: OK, the list of types, the data, and
// DONE. It is also used for pastes, with a password.
type ReadSuccess struct {
	Primary  bool
	ID       string
	Password string

	// List is set to send the available types.
	List      bool
	Available []string

	// Contents is the data. There are no packets for empty data.
	Contents []clipboard.Content

	Terminator osc.Terminator
}

// Append appends the packets.
func (s ReadSuccess) Append(b []byte) []byte {
	r := Response{Op: osc.ClipboardRead, Status: osc.StatusOK, Primary: s.Primary, ID: s.ID, Password: s.Password, Terminator: s.Terminator}
	b = r.Append(b)

	r.Primary = false
	r.Status = osc.StatusDATA
	if s.List {
		r.MIME = TargetsMIME
		r.Payload = listing(s.Available)
		b = r.Append(b)
	}
	for _, c := range s.Contents {
		for data := c.Data; len(data) > 0; {
			n := min(len(data), readChunkSize)
			r.MIME, r.Payload = c.MIME, data[:n]
			b = r.Append(b)
			data = data[n:]
		}
	}
	r.Status, r.MIME, r.Payload = osc.StatusDONE, "", nil
	return r.Append(b)
}

// listing is the list of types in one chunk. Others are dropped.
func listing(list []string) []byte {
	if len(list) == 0 {
		return nil
	}
	var s strings.Builder
	for i, m := range list {
		sep := min(i, 1)
		if s.Len()+sep+len(m)+1 > readChunkSize {
			break
		}
		if i > 0 {
			s.WriteByte(' ')
		}
		s.WriteString(m)
	}
	return []byte(s.String() + "\n")
}

// PasteEvent says that the user pasted, with the available types and the
// password to read them.
type PasteEvent struct {
	Primary    bool
	Password   string
	Available  []string
	Terminator osc.Terminator
}

// Append appends the packets.
func (e PasteEvent) Append(b []byte) []byte {
	return ReadSuccess{
		Primary:    e.Primary,
		Password:   e.Password,
		List:       true,
		Available:  e.Available,
		Terminator: e.Terminator,
	}.Append(b)
}
