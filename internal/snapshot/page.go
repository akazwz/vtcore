// Ported from Ghostty src/terminal/snapshot/page.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"sync"

	"github.com/akazwz/vtcore/internal/page"
)

var (
	// ErrInvalidDimensions means a PAGE header has zero columns or zero rows.
	ErrInvalidDimensions = errors.New("snapshot: invalid page dimensions")

	// ErrPageTooLarge means a PAGE header's derived layout exceeds max_page_size (u32 max).
	ErrPageTooLarge = errors.New("snapshot: page too large")

	// ErrPageColumns means a page is not as wide as its terminal.
	ErrPageColumns = errors.New("snapshot: page with other columns than the terminal")

	// ErrInvalidDestinationCapacity means a caller-supplied Page does not match the PAGE header capacity.
	ErrInvalidDestinationCapacity = errors.New("snapshot: invalid destination page capacity")
)

const (
	pageHeaderLen = 20

	// hyperlinkItemSize matches Ghostty's @sizeOf(terminal_hyperlink.Set.Item) and internal/page/hyperlink.go.
	hyperlinkItemSize       = 48
	maxHintedHyperlinkItems = math.MaxUint16 / hyperlinkItemSize
	maxHintedHyperlinkCells = maxHintedHyperlinkItems * page.HyperlinkCellMultiplier

	// eagerPageSize is the size of a page that is allocated because its header
	// says so. A larger one has to be backed by its payload, see
	// pageDecoder.limit.
	eagerPageSize = 4 * 1024 * 1024

	// maxStagedPagePayload caps one-shot staging of remaining PAGE bytes to 8 MiB.
	maxStagedPagePayload = 8 * 1024 * 1024
)

// PageHeader is the fixed 20-byte header at the start of a PAGE record payload.
type PageHeader struct {
	Columns                uint16
	Rows                   uint16
	StyleCount             uint16
	HyperlinkCount         uint16
	StyleCapacity          uint16
	HyperlinkCapacityBytes uint16
	GraphemeCapacityBytes  uint32
	StringCapacityBytes    uint32
}

func pageHeaderFromPage(p *page.Page) PageHeader {
	c := p.Capacity()
	return PageHeader{
		Columns:                p.Size.Cols,
		Rows:                   p.Size.Rows,
		StyleCount:             uint16(p.Styles.Count()),
		HyperlinkCount:         uint16(p.Hyperlinks.Count()),
		StyleCapacity:          c.Styles,
		HyperlinkCapacityBytes: hyperlinkCapacityBytes(c),
		GraphemeCapacityBytes:  c.GraphemeBytes,
		StringCapacityBytes:    c.StringBytes,
	}
}

func hyperlinkCapacityBytes(c page.Capacity) uint16 {
	itemsForCells := (int(c.HyperlinkCells) + page.HyperlinkCellMultiplier - 1) / page.HyperlinkCellMultiplier
	hint := max(int(c.HyperlinkBytes), itemsForCells*hyperlinkItemSize)
	return uint16(min(hint, math.MaxUint16))
}

func (h PageHeader) encode(w *bytes.Buffer) error {
	var buf [pageHeaderLen]byte
	binary.LittleEndian.PutUint16(buf[0:2], h.Columns)
	binary.LittleEndian.PutUint16(buf[2:4], h.Rows)
	binary.LittleEndian.PutUint16(buf[4:6], h.StyleCount)
	binary.LittleEndian.PutUint16(buf[6:8], h.HyperlinkCount)
	binary.LittleEndian.PutUint16(buf[8:10], h.StyleCapacity)
	binary.LittleEndian.PutUint16(buf[10:12], h.HyperlinkCapacityBytes)
	binary.LittleEndian.PutUint32(buf[12:16], h.GraphemeCapacityBytes)
	binary.LittleEndian.PutUint32(buf[16:20], h.StringCapacityBytes)
	return writeBytes(w, buf[:])
}

func decodePageHeader(r io.Reader) (PageHeader, error) {
	var buf [pageHeaderLen]byte
	if err := readSmall(r, buf[:]); err != nil {
		return PageHeader{}, err
	}
	return PageHeader{
		Columns:                binary.LittleEndian.Uint16(buf[0:2]),
		Rows:                   binary.LittleEndian.Uint16(buf[2:4]),
		StyleCount:             binary.LittleEndian.Uint16(buf[4:6]),
		HyperlinkCount:         binary.LittleEndian.Uint16(buf[6:8]),
		StyleCapacity:          binary.LittleEndian.Uint16(buf[8:10]),
		HyperlinkCapacityBytes: binary.LittleEndian.Uint16(buf[10:12]),
		GraphemeCapacityBytes:  binary.LittleEndian.Uint32(buf[12:16]),
		StringCapacityBytes:    binary.LittleEndian.Uint32(buf[16:20]),
	}, nil
}

func (h PageHeader) pageCapacity() (page.Capacity, error) {
	c, _, err := h.pageLayout()
	return c, err
}

// pageLayout returns the capacity, and the size of a page with it.
func (h PageHeader) pageLayout() (_ page.Capacity, size int, _ error) {
	if h.Columns == 0 || h.Rows == 0 {
		return page.Capacity{}, 0, ErrInvalidDimensions
	}

	hyperlinkItems := int(h.HyperlinkCapacityBytes) / hyperlinkItemSize
	var hyperlinkCells int
	if hyperlinkItems >= maxHintedHyperlinkItems {
		hyperlinkCells = int(h.Columns) * int(h.Rows)
	} else {
		hyperlinkCells = hyperlinkItems * page.HyperlinkCellMultiplier
	}

	cap := page.Capacity{
		Cols:           h.Columns,
		Rows:           h.Rows,
		Styles:         h.StyleCapacity,
		HyperlinkBytes: h.HyperlinkCapacityBytes,
		HyperlinkCells: uint16(min(hyperlinkCells, math.MaxUint16)),
		GraphemeBytes:  h.GraphemeCapacityBytes,
		StringBytes:    h.StringCapacityBytes,
	}

	layout := page.NewLayout(cap)
	if uint64(layout.TotalSize) > math.MaxUint32 {
		return page.Capacity{}, 0, ErrPageTooLarge
	}
	return cap, layout.TotalSize, nil
}

func encodePage(p *page.Page, dst *recordWriter) error {
	payload := dst.begin(TagPage)
	if err := encodePagePayload(p, payload); err != nil {
		dst.cancel()
		return err
	}
	return dst.finish()
}

func encodePagePayload(p *page.Page, w *bytes.Buffer) error {
	if err := pageHeaderFromPage(p).encode(w); err != nil {
		return err
	}

	var styleErr error
	p.Styles.All(func(id page.StyleID, s *page.Style) bool {
		if err := writeU16(w, id); err != nil {
			styleErr = err
			return false
		}
		if err := encodeStyle(*s, w); err != nil {
			styleErr = err
			return false
		}
		return true
	})
	if styleErr != nil {
		return styleErr
	}

	var linkErr error
	p.Hyperlinks.All(func(id page.HyperlinkID, _ *page.HyperlinkEntry) bool {
		if err := writeU16(w, id); err != nil {
			linkErr = err
			return false
		}
		if err := encodeHyperlink(p.Hyperlink(id), w); err != nil {
			linkErr = err
			return false
		}
		return true
	})
	if linkErr != nil {
		return linkErr
	}

	return encodeGrid(p, w)
}

func decodePage(r io.Reader, hdr RecordHeader) (*page.Page, error) {
	var dec pageDecoder
	if err := dec.init(r, hdr); err != nil {
		return nil, err
	}
	dst := page.New(dec.capacity())
	if err := dec.decode(dst); err != nil {
		return nil, err
	}
	return dst, nil
}

func discardPage(r io.Reader, hdr RecordHeader) error {
	if hdr.Tag != TagPage {
		return ErrUnexpectedRecordTag
	}
	rr := newRecordReader(r, hdr)
	if err := discardAll(rr.payloadReader(), int64(hdr.PayloadLen)); err != nil {
		return err
	}
	return rr.finish()
}

// stagedPool keeps the buffers that page payloads are read into: a snapshot
// has a page after another, of mostly the same size.
var stagedPool = sync.Pool{New: func() any { return new([]byte) }}

type pageDecoder struct {
	rr     recordReader
	header PageHeader
	cap    page.Capacity

	// body is the rest of the payload, if limit had to read it.
	body    []byte
	hasBody bool

	// hasPrompt is set by decode, see pageHasSemanticPrompt.
	hasPrompt bool
}

func (d *pageDecoder) init(r io.Reader, hdr RecordHeader) error {
	if hdr.Tag != TagPage {
		return ErrUnexpectedRecordTag
	}
	d.rr = newRecordReader(r, hdr)
	h, err := decodePageHeader(d.rr.payloadReader())
	if err != nil {
		return err
	}
	cap, size, err := h.pageLayout()
	if err != nil {
		return err
	}
	d.header = h
	d.cap = cap
	if size > eagerPageSize {
		return d.limit()
	}
	return nil
}

// limit prevents that a few bytes claim gigabytes. The header of a large page
// is not trusted before its payload was read, and then the memory for strings
// and graphemes is limited to what the payload can fill. The source allocates
// what the header says, but as address space that it does not touch.
func (d *pageDecoder) limit() error {
	// The buffer grows with what is really there.
	var b bytes.Buffer
	if _, err := b.ReadFrom(d.rr.payloadReader()); err != nil {
		return err
	}
	if d.rr.remaining != 0 {
		return io.ErrUnexpectedEOF
	}
	d.body, d.hasBody = b.Bytes(), true

	// The header of a row has 3 bytes.
	n := uint64(len(d.body))
	if uint64(d.header.Rows)*3 > n {
		return io.ErrUnexpectedEOF
	}

	// Strings take whole chunks of 32 bytes, two for each link, and graphemes
	// 16 bytes for at least 4 of the payload. Twice that leaves room for the
	// ends of the bitmap's words that an allocation does not fit in.
	const floor = eagerPageSize / 4
	strings := 2 * (n + 64*uint64(d.header.HyperlinkCount))
	d.cap.StringBytes = uint32(min(uint64(d.cap.StringBytes), max(floor, strings)))
	d.cap.GraphemeBytes = uint32(min(uint64(d.cap.GraphemeBytes), max(floor, 8*n)))
	return nil
}

func (d *pageDecoder) capacity() page.Capacity { return d.cap }

func (d *pageDecoder) decode(dst *page.Page) error {
	expected := d.cap
	dstCap := dst.Capacity()
	if dstCap.Rows < expected.Rows {
		return ErrInvalidDestinationCapacity
	}
	expected.Rows = dstCap.Rows
	if dstCap != expected {
		return ErrInvalidDestinationCapacity
	}

	dst.Size = page.Size{
		Cols: d.header.Columns,
		Rows: d.header.Rows,
	}

	remaining := d.rr.header.PayloadLen - pageHeaderLen
	if d.hasBody {
		sr := &memReader{d.body}
		hasPrompt, err := decodePagePayloadBody(sr, dst, d.header)
		if err != nil {
			return err
		}
		if len(sr.b) != 0 {
			return ErrPayloadNotExhausted
		}
		d.hasPrompt = hasPrompt
	} else if remaining <= maxStagedPagePayload {
		buf := stagedPool.Get().(*[]byte)
		defer stagedPool.Put(buf)
		if cap(*buf) < int(remaining) {
			*buf = make([]byte, remaining)
		}
		staged := (*buf)[:remaining]
		if err := readFull(d.rr.payloadReader(), staged); err != nil {
			return err
		}
		sr := &memReader{staged}
		hasPrompt, err := decodePagePayloadBody(sr, dst, d.header)
		if err != nil {
			return err
		}
		if len(sr.b) != 0 {
			return ErrPayloadNotExhausted
		}
		d.hasPrompt = hasPrompt
	} else {
		hasPrompt, err := decodePagePayloadBody(d.rr.payloadReader(), dst, d.header)
		if err != nil {
			return err
		}
		d.hasPrompt = hasPrompt
	}

	if err := d.rr.finish(); err != nil {
		return err
	}

	if page.SlowChecks {
		if err := dst.VerifyIntegrity(); err != nil {
			return err
		}
	}
	return nil
}

func decodePagePayload(r io.Reader) (*page.Page, error) {
	h, err := decodePageHeader(r)
	if err != nil {
		return nil, err
	}
	cap, err := h.pageCapacity()
	if err != nil {
		return nil, err
	}
	dst := page.New(cap)
	if _, err := decodePagePayloadBody(r, dst, h); err != nil {
		return nil, err
	}
	return dst, nil
}

// decodePagePayloadBody decodes the rest of a page payload. hasPrompt reports
// what pageHasSemanticPrompt would.
func decodePagePayloadBody(r io.Reader, dst *page.Page, h PageHeader) (hasPrompt bool, _ error) {
	dst.PauseIntegrityChecks(true)
	defer dst.PauseIntegrityChecks(false)

	styleRemap, hyperlinkRemap := &idRemap{}, &idRemap{}
	if h.StyleCount > 0 {
		styleRemap = takeIDRemap()
		defer styleRemap.release()
	}
	if h.HyperlinkCount > 0 {
		hyperlinkRemap = takeIDRemap()
		defer hyperlinkRemap.release()
	}

	for range h.StyleCount {
		nativeID, err := readU16(r)
		if err != nil {
			return false, err
		}
		val, ok, err := decodeStyleOrNull(r)
		if err != nil {
			return false, err
		}
		if nativeID == 0 || styleRemap.contains(nativeID) {
			continue
		}
		var decodedID page.StyleID
		if ok && val != (page.Style{}) {
			if id, err := dst.Styles.Add(val); err == nil {
				decodedID = id
			}
		}
		styleRemap.put(nativeID, decodedID)
	}

	for range h.HyperlinkCount {
		nativeID, err := readU16(r)
		if err != nil {
			return false, err
		}
		decodedID, err := decodePageHyperlink(dst, r)
		if err != nil {
			return false, err
		}
		if nativeID == 0 || hyperlinkRemap.contains(nativeID) {
			if decodedID != 0 {
				dst.Hyperlinks.Release(decodedID)
			}
			continue
		}
		hyperlinkRemap.put(nativeID, decodedID)
	}

	hasPrompt, err := decodeGridPrompt(dst, r, styleRemap, hyperlinkRemap)
	if err != nil {
		return false, err
	}

	styleRemap.forEachSeen(func(_, id uint16) {
		if id != 0 {
			dst.Styles.Release(id)
		}
	})
	hyperlinkRemap.forEachSeen(func(_, id uint16) {
		if id != 0 {
			dst.Hyperlinks.Release(id)
		}
	})
	return hasPrompt, nil
}
