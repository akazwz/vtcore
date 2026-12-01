// Ported from Ghostty src/terminal/xt_checksum.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package report

import "fmt"

// ChecksumFlags are the bits of XTCHECKSUM. 0 is the checksum of DEC.
//
// They follow the code of xterm. Its documentation differs: it says that bit 3
// omits cells that were never written to, but without it they are omitted, and
// with it they are spaces. It also has a bit 5 that is never used.
type ChecksumFlags uint8

// Flags.
const (
	// ChecksumPositive does not negate the result.
	ChecksumPositive ChecksumFlags = 1 << iota
	// ChecksumNoAttributes does not add the attributes of cells.
	ChecksumNoAttributes
	// ChecksumNoTrim does not omit blanks. Otherwise a space only counts if it
	// is the first cell.
	ChecksumNoTrim
	// ChecksumUndrawn counts cells that were never written to as spaces.
	ChecksumUndrawn
	// ChecksumFull uses the full codepoint instead of 8 bits. The second half
	// of wide characters is skipped, and so are combining marks.
	ChecksumFull

	ChecksumMask ChecksumFlags = 1<<iota - 1
)

// ChecksumRequest is a request for the checksum of an area, DECRQCRA. The
// coordinates are from 1, and 0 if they are omitted. The page is ignored.
type ChecksumRequest struct {
	ID                       uint16
	Top, Left, Bottom, Right uint16
}

// Append appends the reply with a checksum.
func (r ChecksumRequest) Append(b []byte, sum uint16) []byte {
	return fmt.Appendf(b, "\x1bP%d!~%04X\x1b\\", r.ID, sum)
}
