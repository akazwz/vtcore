// Ported from Ghostty src/terminal/kitty/dnd_response.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package dnd

import (
	"encoding/base64"
	"fmt"

	"github.com/akazwz/vtcore/internal/osc"
)

const (
	// maxChunkRaw is the size of a chunk that is encoded as base64.
	maxChunkRaw = 3072
	// maxChunkPlain is the size of other chunks.
	maxChunkPlain = 4096
)

// Errno is an error of the protocol.
type Errno string

// Errors, of which the empty one is none.
const (
	ErrnoNone    Errno = ""
	ErrnoOK      Errno = "OK"
	ErrnoEPERM   Errno = "EPERM"
	ErrnoENOENT  Errno = "ENOENT"
	ErrnoEIO     Errno = "EIO"
	ErrnoEINVAL  Errno = "EINVAL"
	ErrnoEMFILE  Errno = "EMFILE"
	ErrnoENOMEM  Errno = "ENOMEM"
	ErrnoEFBIG   Errno = "EFBIG"
	ErrnoEISDIR  Errno = "EISDIR"
	ErrnoENOSPC  Errno = "ENOSPC"
	ErrnoUnknown Errno = "EUNKNOWN"
)

// requestKeys are the keys of a request, for its answer.
type requestKeys struct{ x, y, Y int32 }

func (k requestKeys) String() (s string) {
	if k.x != 0 {
		s += fmt.Sprintf(":x=%d", k.x)
	}
	if k.y != 0 {
		s += fmt.Sprintf(":y=%d", k.y)
	}
	if k.Y != 0 {
		s += fmt.Sprintf(":Y=%d", k.Y)
	}
	return s
}

// appendMessage appends a message, with a header of metadata. Data that is too
// long is in chunks, of which each is complete.
func appendMessage[T string | []byte](b []byte, header string, client uint32, data T, encode bool, t osc.Terminator) []byte {
	if client != 0 {
		header += fmt.Sprintf(":i=%d", client)
	}
	if len(data) == 0 {
		return fmt.Appendf(b, "\x1b]72;%s%s", header, t)
	}
	limit := maxChunkPlain
	if encode {
		limit = maxChunkRaw
	}
	for len(data) > 0 {
		n := min(len(data), limit)
		chunk := data[:n]
		data = data[n:]
		more := 0
		if len(data) > 0 {
			more = 1
		}
		b = fmt.Appendf(b, "\x1b]72;%s:m=%d;", header, more)
		if encode {
			b = base64.StdEncoding.AppendEncode(b, []byte(chunk))
		} else {
			b = append(b, chunk...)
		}
		b = append(b, t.String()...)
	}
	return b
}

// appendError appends an error. kind is R for requests and E for drags.
func appendError(b []byte, kind byte, k requestKeys, client uint32, e Errno, desc string, t osc.Terminator) []byte {
	payload := string(e)
	if desc != "" {
		payload += ":" + desc
	}
	return appendMessage(b, fmt.Sprintf("t=%c%s", kind, k), client, payload, false, t)
}
