// Ported from Ghostty src/terminal/snapshot/screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"

	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/charset"
	"github.com/akazwz/vtcore/internal/kitty"
	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

const (
	screenHeaderLen      = 53
	screenSavedCursorLen = 23
)

var (
	// ErrPageCountOverflow means the active area spans more than 65535 pages.
	ErrPageCountOverflow = errors.New("snapshot: page count overflow")

	// ErrInvalidPageCount means a SCREEN header declares zero pages.
	ErrInvalidPageCount = errors.New("snapshot: invalid page count")

	// ErrInvalidKey means a SCREEN header has an unknown screen key.
	ErrInvalidKey = errors.New("snapshot: invalid screen key")

	// ErrInvalidCursorFlags means reserved bits in CursorFlags are non-zero.
	ErrInvalidCursorFlags = errors.New("snapshot: invalid cursor flags")

	// ErrInvalidCharsetState means a charset slot or charset value exceeds wire width.
	ErrInvalidCharsetState = errors.New("snapshot: invalid charset state")

	// ErrInvalidKittyKeyboardIndex means Kitty keyboard stack index >= 8.
	ErrInvalidKittyKeyboardIndex = errors.New("snapshot: invalid kitty keyboard index")

	// ErrInvalidKittyKeyboardFlags means reserved bits in Kitty keyboard flags are non-zero.
	ErrInvalidKittyKeyboardFlags = errors.New("snapshot: invalid kitty keyboard flags")

	// ErrInvalidSavedCursorFlags means reserved bits in SavedCursorFlags are non-zero.
	ErrInvalidSavedCursorFlags = errors.New("snapshot: invalid saved cursor flags")
)

// CursorFlags is the packed 1-byte cursor flag field in SCREEN headers.
type CursorFlags struct {
	PendingWrap             bool
	Protected               bool
	SemanticContent         page.SemanticContent
	SemanticContentClearEOL bool
	reserved                uint8
}

func cursorFlagsFromCursor(c *screen.Cursor) CursorFlags {
	return CursorFlags{
		PendingWrap:             c.PendingWrap,
		Protected:               c.Protected,
		SemanticContent:         c.SemanticContent,
		SemanticContentClearEOL: c.SemanticContentClearEOL,
	}
}

func (f CursorFlags) toByte() (byte, error) {
	if f.reserved != 0 {
		return 0, ErrInvalidCursorFlags
	}
	var b byte
	if f.PendingWrap {
		b |= 1 << 0
	}
	if f.Protected {
		b |= 1 << 1
	}
	b |= byte(f.SemanticContent&3) << 2
	if f.SemanticContentClearEOL {
		b |= 1 << 4
	}
	return b, nil
}

func decodeCursorFlags(r io.Reader) (CursorFlags, error) {
	raw, err := readByte(r)
	if err != nil {
		return CursorFlags{}, err
	}
	scRaw := (raw >> 2) & 3
	var sc page.SemanticContent
	if scRaw <= uint8(page.SemanticPromptContent) {
		sc = page.SemanticContent(scRaw)
	}
	return CursorFlags{
		PendingWrap:             raw&(1<<0) != 0,
		Protected:               raw&(1<<1) != 0,
		SemanticContent:         sc,
		SemanticContentClearEOL: raw&(1<<4) != 0,
	}, nil
}

// KittyKeyboardState is the fixed 9-byte Kitty keyboard flag stack in SCREEN headers.
type KittyKeyboardState struct {
	Index uint8
	Flags [8]kitty.Flags
}

func kittyKeyboardFromStack(st *kitty.FlagStack) KittyKeyboardState {
	return KittyKeyboardState{
		Index: st.Index(),
		Flags: st.Stack(),
	}
}

func (k KittyKeyboardState) toStack() kitty.FlagStack {
	var st kitty.FlagStack
	st.Restore(k.Index, k.Flags)
	return st
}

func decodeKittyKeyboard(r io.Reader) (KittyKeyboardState, error) {
	idxRaw, err := readByte(r)
	if err != nil {
		return KittyKeyboardState{}, err
	}
	var idx uint8
	if idxRaw < 8 {
		idx = idxRaw
	}
	var raw [8]byte
	if err := readSmall(r, raw[:]); err != nil {
		return KittyKeyboardState{}, err
	}
	var flags [8]kitty.Flags
	for i, b := range raw {
		flags[i] = kitty.Flags(b) & kitty.AllFlags
	}
	return KittyKeyboardState{Index: idx, Flags: flags}, nil
}

func encodeCharsetState(v screen.CharsetState) (uint16, error) {
	for i := range 4 {
		if v.Charsets[i] > charset.DECSpecial {
			return 0, ErrInvalidCharsetState
		}
	}
	if v.GL > charset.G3 || v.GR > charset.G3 {
		return 0, ErrInvalidCharsetState
	}
	var ss uint16
	if v.HasSingleShift {
		if v.SingleShift > charset.G3 {
			return 0, ErrInvalidCharsetState
		}
		ss = uint16(v.SingleShift) + 1
	}
	var bits uint16
	bits |= uint16(v.Charsets[0]) << 0
	bits |= uint16(v.Charsets[1]) << 2
	bits |= uint16(v.Charsets[2]) << 4
	bits |= uint16(v.Charsets[3]) << 6
	bits |= uint16(v.GL) << 8
	bits |= uint16(v.GR) << 10
	bits |= ss << 12
	return bits, nil
}

func decodeCharsetState(raw uint16) screen.CharsetState {
	res := screen.DefaultCharsetState
	res.Charsets[0] = charset.Charset((raw >> 0) & 3)
	res.Charsets[1] = charset.Charset((raw >> 2) & 3)
	res.Charsets[2] = charset.Charset((raw >> 4) & 3)
	res.Charsets[3] = charset.Charset((raw >> 6) & 3)
	res.GL = charset.Slot((raw >> 8) & 3)
	res.GR = charset.Slot((raw >> 10) & 3)
	ss := (raw >> 12) & 7
	if ss >= 1 && ss <= 4 {
		res.HasSingleShift = true
		res.SingleShift = charset.Slot(ss - 1)
	}
	return res
}

func decodeSemanticClick(r io.Reader) (screen.SemanticClick, error) {
	var buf [2]byte
	if err := readSmall(r, buf[:]); err != nil {
		return screen.SemanticClick{}, err
	}
	kind, val := buf[0], buf[1]
	switch screen.SemanticClickKind(kind) {
	case screen.ClickNone:
		return screen.SemanticClick{Kind: screen.ClickNone}, nil
	case screen.ClickEvents:
		if val <= uint8(osc.ClickRelative) {
			return screen.SemanticClick{Kind: screen.ClickEvents, Events: osc.ClickEvents(val)}, nil
		}
		return screen.SemanticClick{Kind: screen.ClickNone}, nil
	case screen.ClickKeys:
		if val <= uint8(osc.ClickSmartVertical) {
			return screen.SemanticClick{Kind: screen.ClickKeys, Keys: osc.Click(val)}, nil
		}
		return screen.SemanticClick{Kind: screen.ClickNone}, nil
	default:
		return screen.SemanticClick{Kind: screen.ClickNone}, nil
	}
}

// SavedCursorFlags is the 1-byte flag field of SavedCursorPayload.
type SavedCursorFlags struct {
	Protected   bool
	PendingWrap bool
	Origin      bool
	reserved    uint8
}

func (f SavedCursorFlags) toByte() (byte, error) {
	if f.reserved != 0 {
		return 0, ErrInvalidSavedCursorFlags
	}
	var b byte
	if f.Protected {
		b |= 1 << 0
	}
	if f.PendingWrap {
		b |= 1 << 1
	}
	if f.Origin {
		b |= 1 << 2
	}
	return b, nil
}

func decodeSavedCursorFlags(r io.Reader) (SavedCursorFlags, error) {
	raw, err := readByte(r)
	if err != nil {
		return SavedCursorFlags{}, err
	}
	return SavedCursorFlags{
		Protected:   raw&(1<<0) != 0,
		PendingWrap: raw&(1<<1) != 0,
		Origin:      raw&(1<<2) != 0,
	}, nil
}

// SavedCursorPayload is the optional 23-byte saved cursor section in SCREEN payloads.
type SavedCursorPayload struct {
	X       uint16
	Y       uint16
	Pen     page.Style
	Flags   SavedCursorFlags
	Charset screen.CharsetState
}

func savedCursorFromNative(v screen.SavedCursor) SavedCursorPayload {
	return SavedCursorPayload{
		X:   uint16(v.X),
		Y:   uint16(v.Y),
		Pen: v.Style,
		Flags: SavedCursorFlags{
			Protected:   v.Protected,
			PendingWrap: v.PendingWrap,
			Origin:      v.Origin,
		},
		Charset: v.Charset,
	}
}

func (s SavedCursorPayload) toNative(cols, rows int) screen.SavedCursor {
	return screen.SavedCursor{
		X:           min(int(s.X), cols-1),
		Y:           min(int(s.Y), rows-1),
		Style:       s.Pen,
		Protected:   s.Flags.Protected,
		PendingWrap: s.Flags.PendingWrap,
		Origin:      s.Flags.Origin,
		Charset:     s.Charset,
	}
}

func (s SavedCursorPayload) encode(w *bytes.Buffer) error {
	flagByte, err := s.Flags.toByte()
	if err != nil {
		return err
	}
	cs, err := encodeCharsetState(s.Charset)
	if err != nil {
		return err
	}
	if err := writeU16(w, s.X); err != nil {
		return err
	}
	if err := writeU16(w, s.Y); err != nil {
		return err
	}
	if err := encodeStyle(s.Pen, w); err != nil {
		return err
	}
	if err := writeByte(w, flagByte); err != nil {
		return err
	}
	return writeU16(w, cs)
}

func decodeSavedCursor(r io.Reader) (SavedCursorPayload, error) {
	x, err := readU16(r)
	if err != nil {
		return SavedCursorPayload{}, err
	}
	y, err := readU16(r)
	if err != nil {
		return SavedCursorPayload{}, err
	}
	pen, ok, err := decodeStyleOrNull(r)
	if err != nil {
		return SavedCursorPayload{}, err
	}
	if !ok {
		pen = page.Style{}
	}
	flags, err := decodeSavedCursorFlags(r)
	if err != nil {
		return SavedCursorPayload{}, err
	}
	csRaw, err := readU16(r)
	if err != nil {
		return SavedCursorPayload{}, err
	}
	return SavedCursorPayload{
		X:       x,
		Y:       y,
		Pen:     pen,
		Flags:   flags,
		Charset: decodeCharsetState(csRaw),
	}, nil
}

// ScreenHeader is the fixed 53-byte header at the start of a SCREEN payload.
type ScreenHeader struct {
	Key                 screen.Key
	PageCount           uint16
	HistoryRows         uint64
	CursorX             uint16
	CursorY             uint16
	CursorStyle         screen.CursorStyle
	CursorFlags         CursorFlags
	CursorPen           page.Style
	HyperlinkImplicitID uint32
	Charset             screen.CharsetState
	ProtectedMode       ansi.ProtectedMode
	KittyKeyboard       KittyKeyboardState
	SemanticClick       screen.SemanticClick
	SavedCursorPresent  bool
}

func screenHeaderFromScreen(s *screen.Screen, key screen.Key, pageCount uint16) ScreenHeader {
	return ScreenHeader{
		Key:                 key,
		PageCount:           pageCount,
		HistoryRows:         uint64(s.Pages.TotalRows() - s.Pages.Rows()),
		CursorX:             uint16(s.Cursor.X),
		CursorY:             uint16(s.Cursor.Y),
		CursorStyle:         s.Cursor.Shape,
		CursorFlags:         cursorFlagsFromCursor(&s.Cursor),
		CursorPen:           s.Cursor.Style,
		HyperlinkImplicitID: s.Cursor.HyperlinkImplicitID,
		Charset:             s.Charset,
		ProtectedMode:       s.ProtectedMode,
		KittyKeyboard:       kittyKeyboardFromStack(&s.KittyKeyboard),
		SemanticClick:       s.SemanticPrompt.Click,
		SavedCursorPresent:  s.SavedCursor != nil,
	}
}

func (h ScreenHeader) encode(w *bytes.Buffer) error {
	cursorFlagByte, err := h.CursorFlags.toByte()
	if err != nil {
		return err
	}
	cs, err := encodeCharsetState(h.Charset)
	if err != nil {
		return err
	}
	if h.KittyKeyboard.Index >= 8 {
		return ErrInvalidKittyKeyboardIndex
	}
	for _, f := range h.KittyKeyboard.Flags {
		if f&^kitty.AllFlags != 0 {
			return ErrInvalidKittyKeyboardFlags
		}
	}

	if err := writeU16(w, uint16(h.Key)); err != nil {
		return err
	}
	if err := writeU16(w, h.PageCount); err != nil {
		return err
	}
	if err := writeU64(w, h.HistoryRows); err != nil {
		return err
	}
	if err := writeU16(w, h.CursorX); err != nil {
		return err
	}
	if err := writeU16(w, h.CursorY); err != nil {
		return err
	}
	if err := writeByte(w, byte(h.CursorStyle)); err != nil {
		return err
	}
	if err := writeByte(w, cursorFlagByte); err != nil {
		return err
	}
	if err := encodeStyle(h.CursorPen, w); err != nil {
		return err
	}
	if err := writeU32(w, h.HyperlinkImplicitID); err != nil {
		return err
	}
	if err := writeU16(w, cs); err != nil {
		return err
	}
	if err := writeByte(w, byte(h.ProtectedMode)); err != nil {
		return err
	}
	if err := writeByte(w, h.KittyKeyboard.Index); err != nil {
		return err
	}
	var kf [8]byte
	for i, f := range h.KittyKeyboard.Flags {
		kf[i] = byte(f)
	}
	if err := writeBytes(w, kf[:]); err != nil {
		return err
	}
	if err := writeByte(w, byte(h.SemanticClick.Kind)); err != nil {
		return err
	}
	var clickVal byte
	switch h.SemanticClick.Kind {
	case screen.ClickEvents:
		clickVal = byte(h.SemanticClick.Events)
	case screen.ClickKeys:
		clickVal = byte(h.SemanticClick.Keys)
	}
	if err := writeByte(w, clickVal); err != nil {
		return err
	}
	var savedByte byte
	if h.SavedCursorPresent {
		savedByte = 1
	}
	return writeByte(w, savedByte)
}

func decodeScreenHeader(r io.Reader) (ScreenHeader, error) {
	keyRaw, err := readU16(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	if keyRaw > uint16(screen.Alternate) {
		return ScreenHeader{}, ErrInvalidKey
	}
	pageCount, err := readU16(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	historyRows, err := readU64(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	cursorX, err := readU16(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	cursorY, err := readU16(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	csStyleRaw, err := readByte(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	cursorStyle := screen.CursorBlock
	if csStyleRaw <= uint8(screen.CursorBlockHollow) {
		cursorStyle = screen.CursorStyle(csStyleRaw)
	}
	cursorFlags, err := decodeCursorFlags(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	cursorPen, ok, err := decodeStyleOrNull(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	if !ok {
		cursorPen = page.Style{}
	}
	implicitID, err := readU32(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	charsetRaw, err := readU16(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	pmRaw, err := readByte(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	protectedMode := ansi.ProtectedOff
	if pmRaw <= uint8(ansi.ProtectedDEC) {
		protectedMode = ansi.ProtectedMode(pmRaw)
	}
	kittyKbd, err := decodeKittyKeyboard(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	semClick, err := decodeSemanticClick(r)
	if err != nil {
		return ScreenHeader{}, err
	}
	savedRaw, err := readByte(r)
	if err != nil {
		return ScreenHeader{}, err
	}

	return ScreenHeader{
		Key:                 screen.Key(keyRaw),
		PageCount:           pageCount,
		HistoryRows:         historyRows,
		CursorX:             cursorX,
		CursorY:             cursorY,
		CursorStyle:         cursorStyle,
		CursorFlags:         cursorFlags,
		CursorPen:           cursorPen,
		HyperlinkImplicitID: implicitID,
		Charset:             decodeCharsetState(charsetRaw),
		ProtectedMode:       protectedMode,
		KittyKeyboard:       kittyKbd,
		SemanticClick:       semClick,
		SavedCursorPresent:  savedRaw != 0,
	}, nil
}

func encodeCursorHyperlink(h *page.Hyperlink, w *bytes.Buffer) error {
	if h == nil {
		return writeByte(w, 0)
	}
	return encodeHyperlink(*h, w)
}

func decodeCursorHyperlink(r io.Reader) (*page.Hyperlink, error) {
	kind, err := readByte(r)
	if err != nil {
		return nil, err
	}
	if kind == 0 {
		return nil, nil
	}
	mr := io.MultiReader(bytes.NewReader([]byte{kind}), r)
	h, err := decodeHyperlink(mr)
	if err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) ||
			errors.Is(err, ErrInvalidHyperlinkKind) ||
			errors.Is(err, ErrInvalidURI) ||
			errors.Is(err, ErrInvalidExplicitID) {
			if _, derr := io.Copy(io.Discard, r); derr != nil {
				return nil, derr
			}
			return nil, nil
		}
		return nil, err
	}
	return &h, nil
}

func encodeScreenPayload(s *screen.Screen, key screen.Key, pageCount uint16, w *bytes.Buffer) error {
	if err := screenHeaderFromScreen(s, key, pageCount).encode(w); err != nil {
		return err
	}
	if s.SavedCursor != nil {
		if err := savedCursorFromNative(*s.SavedCursor).encode(w); err != nil {
			return err
		}
	}
	return encodeCursorHyperlink(s.Cursor.Hyperlink, w)
}

func encodeScreen(s *screen.Screen, key screen.Key, dst *recordWriter) error {
	first := s.Pages.TopLeft(point.Active).Node
	pageCount := 0
	for n := first; n != nil; n = n.Next() {
		pageCount++
	}
	if pageCount > math.MaxUint16 {
		return ErrPageCountOverflow
	}

	payload := dst.begin(TagScreen)
	if err := encodeScreenPayload(s, key, uint16(pageCount), payload); err != nil {
		dst.cancel()
		return err
	}
	if err := dst.finish(); err != nil {
		return err
	}

	for n := first; n != nil; n = n.Next() {
		if err := encodePage(n.PagePreservingState(), dst); err != nil {
			return err
		}
	}
	return nil
}

// DecodedScreen holds a restored Screen along with its ScreenSet key and advisory history row count.
type DecodedScreen struct {
	Key         screen.Key
	HistoryRows uint64
	Screen      *screen.Screen
}

func decodeScreen(r io.Reader, hdr RecordHeader, opts screen.Options) (DecodedScreen, error) {
	return decodeScreenReusing(r, hdr, opts, nil)
}

// decodeScreenReusing is decodeScreen. If old is not nil, it returns the
// screen that the decoded one replaces, whose pages are used again.
func decodeScreenReusing(r io.Reader, hdr RecordHeader, opts screen.Options, old func(screen.Key) *screen.Screen) (DecodedScreen, error) {
	if hdr.Tag != TagScreen {
		return DecodedScreen{}, ErrUnexpectedRecordTag
	}
	rr := newRecordReader(r, hdr)
	pr := rr.payloadReader()

	sh, err := decodeScreenHeader(pr)
	if err != nil {
		return DecodedScreen{}, err
	}
	var saved *SavedCursorPayload
	if sh.SavedCursorPresent {
		sc, err := decodeSavedCursor(pr)
		if err != nil {
			return DecodedScreen{}, err
		}
		saved = &sc
	}
	cursorLink, err := decodeCursorHyperlink(pr)
	if err != nil {
		return DecodedScreen{}, err
	}
	if err := rr.finish(); err != nil {
		return DecodedScreen{}, err
	}

	if sh.PageCount == 0 {
		return DecodedScreen{}, ErrInvalidPageCount
	}
	if opts.Cols <= 0 || opts.Rows <= 0 {
		return DecodedScreen{}, ErrInvalidDimensions
	}

	zero := 0
	plOpts := pagelist.Options{
		Cols:     opts.Cols,
		Rows:     opts.Rows,
		MaxSize:  opts.MaxScrollbackBytes,
		MaxLines: opts.MaxScrollbackLines,
	}
	if sh.Key == screen.Alternate {
		plOpts.MaxSize = &zero
		plOpts.MaxLines = &zero
	}
	builder := pagelist.NewBuilder(plOpts)
	if old != nil {
		if s := old(sh.Key); s != nil {
			builder.Reuse(s.Pages)
		}
	}
	for i := range int(sh.PageCount) {
		pHdr, err := nextHeader(r)
		if err != nil {
			return DecodedScreen{}, err
		}
		var dec pageDecoder
		if err := dec.init(r, pHdr); err != nil {
			return DecodedScreen{}, err
		}
		cap := dec.capacity()
		if i == int(sh.PageCount)-1 {
			cap = pagelist.FillPooled(cap)
		}
		nativePage := builder.AllocatePage(cap)
		if err := dec.decode(nativePage); err != nil {
			return DecodedScreen{}, err
		}
	}

	pages, err := builder.Finish()
	if err != nil {
		return DecodedScreen{}, err
	}

	cy := min(int(sh.CursorY), opts.Rows-1)
	rowPin, ok := pages.Pin(point.Active.At(0, cy))
	if !ok {
		panic("snapshot: active cursor row missing after builder finish")
	}
	cx := min(int(sh.CursorX), rowPin.Node.Cols()-1)
	pin := pages.TrackPin(pagelist.Pin{
		Node: rowPin.Node,
		X:    cx,
		Y:    rowPin.Y,
	})

	// The terminal never clears to the end of the line after output
	// (Terminal.Index asserts it); a snapshot can say so anyway.
	clearEOL := sh.CursorFlags.SemanticContentClearEOL &&
		sh.CursorFlags.SemanticContent != page.SemanticOutput
	result := &screen.Screen{
		Pages: pages,
		Cursor: screen.Cursor{
			X:                       cx,
			Y:                       cy,
			Shape:                   sh.CursorStyle,
			PendingWrap:             sh.CursorFlags.PendingWrap,
			Protected:               sh.CursorFlags.Protected,
			Style:                   sh.CursorPen,
			HyperlinkImplicitID:     sh.HyperlinkImplicitID,
			SemanticContent:         sh.CursorFlags.SemanticContent,
			SemanticContentClearEOL: clearEOL,
			Pin:                     pin,
		},
		Charset:       sh.Charset,
		ProtectedMode: sh.ProtectedMode,
		KittyKeyboard: sh.KittyKeyboard.toStack(),
		KittyImages:   graphics.NewStorage(),
		SemanticPrompt: screen.SemanticPrompt{
			Seen:  false,
			Click: sh.SemanticClick,
		},
	}
	result.SetNoScrollback(sh.Key == screen.Alternate || (opts.MaxScrollbackBytes != nil && *opts.MaxScrollbackBytes == 0))
	if saved != nil {
		nativeSaved := saved.toNative(opts.Cols, opts.Rows)
		result.SavedCursor = &nativeSaved
	}

	result.ManualStyleUpdate()

	if cursorLink != nil {
		if cursorLink.Explicit {
			result.StartHyperlink(cursorLink.URI, cursorLink.ID, true)
		} else {
			result.Cursor.HyperlinkImplicitID = cursorLink.Implicit
			result.StartHyperlink(cursorLink.URI, "", false)
			result.Cursor.HyperlinkImplicitID = sh.HyperlinkImplicitID
		}
	}

	result.SemanticPrompt.Seen = deriveSemanticPromptSeen(result)

	limit := screen.DefaultKittyImageLimit
	if opts.KittyImageLimit != nil {
		limit = *opts.KittyImageLimit
	}
	result.KittyImages.SetLimit(result.Pages, limit)
	result.KittyImages.Limits = opts.KittyImageLimits
	result.KittyImages.DecodePNG = opts.DecodePNG

	result.Pages.AssertIntegrity()
	result.AssertIntegrity()
	return DecodedScreen{
		Key:         sh.Key,
		HistoryRows: sh.HistoryRows,
		Screen:      result,
	}, nil
}

func deriveSemanticPromptSeen(s *screen.Screen) bool {
	if s.Cursor.SemanticContent != page.SemanticOutput {
		return true
	}
	for n := s.Pages.First(); n != nil; n = n.Next() {
		p := n.PagePreservingState()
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
	}
	return false
}

// makeScreenHeaderFixtureBytes is unused in production; binary import kept for consistency.
var _ = binary.LittleEndian
