// Ported from Ghostty src/terminal/snapshot/history.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"

	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

const historyHeaderLen = 6

var (
	// ErrUnexpectedScreenKey means a SCREEN or HISTORY record names an unexpected screen key.
	ErrUnexpectedScreenKey = errors.New("snapshot: unexpected screen key")

	// ErrExistingHistory means one-shot history decoding was called on a screen that already has complete history pages.
	ErrExistingHistory = errors.New("snapshot: screen already has history")
)

// HistoryHeader is the fixed 6-byte payload of a HISTORY record.
type HistoryHeader struct {
	Key       screen.Key
	PageCount uint32
}

func (h HistoryHeader) encode(w *bytes.Buffer) error {
	var buf [historyHeaderLen]byte
	binary.LittleEndian.PutUint16(buf[0:2], uint16(h.Key))
	binary.LittleEndian.PutUint32(buf[2:6], h.PageCount)
	return writeBytes(w, buf[:])
}

func decodeHistoryHeader(r io.Reader) (HistoryHeader, error) {
	var buf [historyHeaderLen]byte
	if err := readSmall(r, buf[:]); err != nil {
		return HistoryHeader{}, err
	}
	rawKey := binary.LittleEndian.Uint16(buf[0:2])
	if rawKey > uint16(screen.Alternate) {
		return HistoryHeader{}, ErrInvalidKey
	}
	return HistoryHeader{
		Key:       screen.Key(rawKey),
		PageCount: binary.LittleEndian.Uint32(buf[2:6]),
	}, nil
}

// HistoryDecodeOptions configures per-page history restoration.
type HistoryDecodeOptions struct {
	Compress bool
}

func encodeHistory(s *screen.Screen, key screen.Key, dst *recordWriter, kittyPlan *kittyScreenPlan) error {
	first := s.Pages.TopLeft(point.Active).Node.Prev()
	pageCount := 0
	for n := first; n != nil; n = n.Prev() {
		pageCount++
	}
	if uint64(pageCount) > math.MaxUint32 {
		return ErrPageCountOverflow
	}

	payload := dst.begin(TagHistory)
	if err := (HistoryHeader{Key: key, PageCount: uint32(pageCount)}).encode(payload); err != nil {
		dst.cancel()
		return err
	}
	if err := dst.finish(); err != nil {
		return err
	}

	for n := first; n != nil; n = n.Prev() {
		if err := encodePage(n.PagePreservingState(), dst); err != nil {
			return err
		}
		if kittyPlan != nil {
			if err := kittyPlan.encodePagePlacements(n, dst); err != nil {
				return err
			}
		}
	}
	return nil
}

func decodeHistoryPage(r io.Reader, hdr RecordHeader, s *screen.Screen, opts HistoryDecodeOptions) (int, error) {
	var dec pageDecoder
	if err := dec.init(r, hdr); err != nil {
		return 0, err
	}
	if int(dec.header.Columns) != s.Pages.Cols() {
		return 0, ErrPageColumns
	}
	alloc := s.Pages.AllocatePage(dec.capacity())
	defer alloc.Release()

	if err := dec.decode(alloc.Page()); err != nil {
		return 0, err
	}
	rows := int(alloc.Page().Size.Rows)
	hasPrompt := dec.hasPrompt
	if page.SlowChecks {
		assert(hasPrompt == pageHasSemanticPrompt(alloc.Page()))
	}
	if err := alloc.Prepend(opts.Compress); err != nil {
		return 0, err
	}
	if hasPrompt {
		s.SemanticPrompt.Seen = true
	}
	return rows, nil
}

type historyDecoder struct {
	source io.Reader
	header HistoryHeader
}

func (d *historyDecoder) init(r io.Reader, hdr RecordHeader) error {
	if hdr.Tag != TagHistory {
		return ErrUnexpectedRecordTag
	}
	rr := newRecordReader(r, hdr)
	h, err := decodeHistoryHeader(rr.payloadReader())
	if err != nil {
		return err
	}
	if err := rr.finish(); err != nil {
		return err
	}
	d.source = r
	d.header = h
	return nil
}

func (d *historyDecoder) decode(s *screen.Screen, opts HistoryDecodeOptions) error {
	if s.Pages.TopLeft(point.Screen).Node != s.Pages.TopLeft(point.Active).Node {
		return ErrExistingHistory
	}
	for range d.header.PageCount {
		pHdr, err := nextHeader(d.source)
		if err != nil {
			return err
		}
		if _, err := decodeHistoryPage(d.source, pHdr, s, opts); err != nil {
			return err
		}
	}
	s.Pages.AssertIntegrity()
	s.AssertIntegrity()
	return nil
}

func decodeHistory(r io.Reader, hdr RecordHeader, expectedKey screen.Key, s *screen.Screen, opts HistoryDecodeOptions) error {
	var dec historyDecoder
	if err := dec.init(r, hdr); err != nil {
		return err
	}
	if dec.header.Key != expectedKey {
		return ErrUnexpectedScreenKey
	}
	return dec.decode(s, opts)
}

func pageHasSemanticPrompt(p *page.Page) bool {
	rows := p.Rows()
	for y := range rows {
		row := &rows[y]
		if row.SemanticPrompt() != page.PromptNone {
			return true
		}
		for _, cell := range p.Cells(row) {
			if cell.SemanticContent() == page.SemanticPromptContent {
				return true
			}
		}
	}
	return false
}
