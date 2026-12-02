// Ported from Ghostty src/terminal/snapshot/hyperlink.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"errors"
	"io"
	"math"

	"github.com/akazwz/vtcore/internal/page"
)

const (
	hyperlinkKindImplicit uint8 = 1
	hyperlinkKindExplicit uint8 = 2
)

var (
	// ErrInvalidHyperlinkKind means a wire hyperlink kind is not 1 or 2.
	ErrInvalidHyperlinkKind = errors.New("snapshot: invalid hyperlink kind")

	// ErrInvalidURI means a hyperlink URI is empty.
	ErrInvalidURI = errors.New("snapshot: invalid empty hyperlink URI")

	// ErrInvalidExplicitID means an explicit hyperlink ID is empty.
	ErrInvalidExplicitID = errors.New("snapshot: invalid empty explicit hyperlink ID")

	// ErrStringTooLong means a wire string exceeds the u32 length limit.
	ErrStringTooLong = errors.New("snapshot: string too long")
)

func encodeHyperlink(h page.Hyperlink, w io.Writer) error {
	if len(h.URI) == 0 {
		return ErrInvalidURI
	}
	if uint64(len(h.URI)) > math.MaxUint32 {
		return ErrStringTooLong
	}
	if h.Explicit {
		if len(h.ID) == 0 {
			return ErrInvalidExplicitID
		}
		if uint64(len(h.ID)) > math.MaxUint32 {
			return ErrStringTooLong
		}
		if err := writeByte(w, hyperlinkKindExplicit); err != nil {
			return err
		}
		if err := writeU32(w, uint32(len(h.ID))); err != nil {
			return err
		}
		if err := writeAll(w, []byte(h.ID)); err != nil {
			return err
		}
		if err := writeU32(w, uint32(len(h.URI))); err != nil {
			return err
		}
		return writeAll(w, []byte(h.URI))
	}

	if err := writeByte(w, hyperlinkKindImplicit); err != nil {
		return err
	}
	if err := writeU32(w, h.Implicit); err != nil {
		return err
	}
	if err := writeU32(w, uint32(len(h.URI))); err != nil {
		return err
	}
	return writeAll(w, []byte(h.URI))
}

func decodeHyperlink(r io.Reader) (page.Hyperlink, error) {
	kind, err := readByte(r)
	if err != nil {
		return page.Hyperlink{}, err
	}
	switch kind {
	case hyperlinkKindImplicit:
		id, err := readU32(r)
		if err != nil {
			return page.Hyperlink{}, err
		}
		uriLen, err := readU32(r)
		if err != nil {
			return page.Hyperlink{}, err
		}
		if uriLen == 0 {
			return page.Hyperlink{}, ErrInvalidURI
		}
		uri, err := readSizedBytes(r, uriLen)
		if err != nil {
			return page.Hyperlink{}, err
		}
		return page.Hyperlink{
			Explicit: false,
			Implicit: id,
			URI:      string(uri),
		}, nil

	case hyperlinkKindExplicit:
		idLen, err := readU32(r)
		if err != nil {
			return page.Hyperlink{}, err
		}
		if idLen == 0 {
			return page.Hyperlink{}, ErrInvalidExplicitID
		}
		id, err := readSizedBytes(r, idLen)
		if err != nil {
			return page.Hyperlink{}, err
		}
		uriLen, err := readU32(r)
		if err != nil {
			return page.Hyperlink{}, err
		}
		if uriLen == 0 {
			return page.Hyperlink{}, ErrInvalidURI
		}
		uri, err := readSizedBytes(r, uriLen)
		if err != nil {
			return page.Hyperlink{}, err
		}
		return page.Hyperlink{
			Explicit: true,
			ID:       string(id),
			URI:      string(uri),
		}, nil

	default:
		return page.Hyperlink{}, ErrInvalidHyperlinkKind
	}
}

// decodePageHyperlink reads one hyperlink entry directly into pg. Entries that
// cannot be represented in pg (empty strings or insufficient page capacity) are
// fully consumed from r and return ID 0.
func decodePageHyperlink(pg *page.Page, r io.Reader) (page.HyperlinkID, error) {
	kind, err := readByte(r)
	if err != nil {
		return 0, err
	}
	maxStr := uint64(pg.Capacity().StringBytes)

	switch kind {
	case hyperlinkKindImplicit:
		id, err := readU32(r)
		if err != nil {
			return 0, err
		}
		uriLen, err := readU32(r)
		if err != nil {
			return 0, err
		}
		if uriLen == 0 {
			return 0, nil
		}
		if uint64(uriLen) > maxStr || !pg.StringFits(int(uriLen)) {
			if err := discardAll(r, int64(uriLen)); err != nil {
				return 0, err
			}
			return 0, nil
		}
		uri, err := readSizedBytes(r, uriLen)
		if err != nil {
			return 0, err
		}
		hid, err := pg.InsertHyperlink(page.Hyperlink{
			Explicit: false,
			Implicit: id,
			URI:      string(uri),
		})
		if err != nil {
			return 0, nil
		}
		return hid, nil

	case hyperlinkKindExplicit:
		idLen, err := readU32(r)
		if err != nil {
			return 0, err
		}
		if idLen == 0 {
			uriLen, err := readU32(r)
			if err != nil {
				return 0, err
			}
			if err := discardAll(r, int64(uriLen)); err != nil {
				return 0, err
			}
			return 0, nil
		}
		if uint64(idLen) > maxStr || !pg.StringFits(int(idLen)) {
			if err := discardAll(r, int64(idLen)); err != nil {
				return 0, err
			}
			uriLen, err := readU32(r)
			if err != nil {
				return 0, err
			}
			if err := discardAll(r, int64(uriLen)); err != nil {
				return 0, err
			}
			return 0, nil
		}
		id, err := readSizedBytes(r, idLen)
		if err != nil {
			return 0, err
		}
		uriLen, err := readU32(r)
		if err != nil {
			return 0, err
		}
		if uriLen == 0 {
			return 0, nil
		}
		if uint64(uriLen) > maxStr || !pg.StringFits(int(uriLen)) {
			if err := discardAll(r, int64(uriLen)); err != nil {
				return 0, err
			}
			return 0, nil
		}
		uri, err := readSizedBytes(r, uriLen)
		if err != nil {
			return 0, err
		}
		hid, err := pg.InsertHyperlink(page.Hyperlink{
			Explicit: true,
			ID:       string(id),
			URI:      string(uri),
		})
		if err != nil {
			return 0, nil
		}
		return hid, nil

	default:
		return 0, ErrInvalidHyperlinkKind
	}
}
