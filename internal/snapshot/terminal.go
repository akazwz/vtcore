// Ported from Ghostty src/terminal/snapshot/terminal.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"errors"
	"io"
	"math"

	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/mouse"
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/tabstops"
	"github.com/akazwz/vtcore/internal/terminal"
)

const (
	terminalHeaderLen        = 103
	terminalModeMask  uint64 = (1 << 44) - 1
)

var (
	// ErrInvalidScrollingRegion means a TERMINAL header has an out-of-range scrolling region.
	ErrInvalidScrollingRegion = errors.New("snapshot: invalid scrolling region")

	// ErrInvalidScreenCount means a TERMINAL header declares a screen count other than 1 or 2.
	ErrInvalidScreenCount = errors.New("snapshot: invalid screen count")

	// ErrInvalidActiveScreenKey means alternate is active when only 1 screen is declared.
	ErrInvalidActiveScreenKey = errors.New("snapshot: invalid active screen key")

	// ErrInvalidPreviousCodepoint means previous_codepoint is not a valid Unicode scalar.
	ErrInvalidPreviousCodepoint = errors.New("snapshot: invalid previous codepoint")

	// ErrInvalidScrollbackLimit means a finite scrollback limit equals u64 max (the unlimited sentinel).
	ErrInvalidScrollbackLimit = errors.New("snapshot: invalid scrollback limit")

	// ErrInvalidTabStops means tabstops column count does not match header columns.
	ErrInvalidTabStops = errors.New("snapshot: invalid tab stops")

	// ErrInvalidPalette means an unmasked palette entry differs from its original color.
	ErrInvalidPalette = errors.New("snapshot: invalid palette")
)

// TerminalHeader is the fixed 103-byte header at the start of a TERMINAL payload.
type TerminalHeader struct {
	Columns  uint16
	Rows     uint16
	WidthPx  uint32
	HeightPx uint32

	ScrollingRegionTop    uint16
	ScrollingRegionBottom uint16
	ScrollingRegionLeft   uint16
	ScrollingRegionRight  uint16

	StatusDisplay     ansi.StatusDisplay
	ActiveScreenKey   screen.Key
	ScreenCount       uint16
	PreviousCodepoint uint32 // 0 or math.MaxUint32? Use HasPreviousCodepoint for clarity.
	HasPreviousCP     bool

	CursorIsDefault    bool
	CursorDefaultStyle screen.CursorStyle
	CursorDefaultBlink *bool

	ShellRedraw       osc.Redraw
	ModifyOtherKeys2  bool
	MouseEvent        mouse.Event
	MouseFormat       mouse.Format
	MouseShiftCapture *bool
	MouseShape        mouse.Shape
	PasswordInput     bool

	CurrentModes mode.Set
	SavedModes   mode.Set
	DefaultModes mode.Set

	Background  color.DynamicRGB
	Foreground  color.DynamicRGB
	CursorColor color.DynamicRGB

	MaxScrollbackBytes *uint64
	MaxScrollbackRows  *uint64
}

func boolPtr(v bool) *bool { return &v }

func terminalHeaderFromTerminal(tm *terminal.Terminal) (TerminalHeader, error) {
	primary := tm.Screens.Get(screen.Primary)
	var screenCount uint16 = 1
	if tm.Screens.Get(screen.Alternate) != nil {
		screenCount = 2
	}

	var shiftCap *bool
	switch tm.Flags.MouseShiftCapture {
	case terminal.ShiftCaptureFalse:
		shiftCap = boolPtr(false)
	case terminal.ShiftCaptureTrue:
		shiftCap = boolPtr(true)
	}

	maxBytes, maxLines := primary.Pages.Limits()
	encBytes, err := encodeScrollbackLimit(maxBytes)
	if err != nil {
		return TerminalHeader{}, err
	}
	encRows, err := encodeScrollbackLimit(maxLines)
	if err != nil {
		return TerminalHeader{}, err
	}

	h := TerminalHeader{
		Columns:               uint16(tm.Cols),
		Rows:                  uint16(tm.Rows),
		WidthPx:               tm.WidthPx,
		HeightPx:              tm.HeightPx,
		ScrollingRegionTop:    uint16(tm.Region.Top),
		ScrollingRegionBottom: uint16(tm.Region.Bottom),
		ScrollingRegionLeft:   uint16(tm.Region.Left),
		ScrollingRegionRight:  uint16(tm.Region.Right),
		StatusDisplay:         tm.StatusDisplay,
		ActiveScreenKey:       tm.Screens.ActiveKey(),
		ScreenCount:           screenCount,
		PreviousCodepoint:     tm.PreviousChar,
		HasPreviousCP:         tm.PreviousChar != 0,
		CursorIsDefault:       tm.Cursor.IsDefault,
		CursorDefaultStyle:    tm.Cursor.DefaultShape,
		CursorDefaultBlink:    boolPtr(tm.Cursor.DefaultBlink),
		ShellRedraw:           tm.Flags.ShellRedrawsPrompt,
		ModifyOtherKeys2:      tm.Flags.ModifyOtherKeys2,
		MouseEvent:            tm.Flags.MouseEvent,
		MouseFormat:           tm.Flags.MouseFormat,
		MouseShiftCapture:     shiftCap,
		MouseShape:            tm.MouseShape,
		PasswordInput:         tm.Flags.PasswordInput,
		CurrentModes:          tm.Modes.Values,
		SavedModes:            tm.Modes.Saved,
		DefaultModes:          tm.Modes.Default,
		Background:            tm.Colors.Background,
		Foreground:            tm.Colors.Foreground,
		CursorColor:           tm.Colors.Cursor,
		MaxScrollbackBytes:    encBytes,
		MaxScrollbackRows:     encRows,
	}
	return h, nil
}

func (h TerminalHeader) validate() error {
	if h.Columns == 0 || h.Rows == 0 {
		return ErrInvalidDimensions
	}
	if h.ScrollingRegionTop > h.ScrollingRegionBottom ||
		h.ScrollingRegionBottom >= h.Rows ||
		h.ScrollingRegionLeft > h.ScrollingRegionRight ||
		h.ScrollingRegionRight >= h.Columns {
		return ErrInvalidScrollingRegion
	}
	if h.ScreenCount != 1 && h.ScreenCount != 2 {
		return ErrInvalidScreenCount
	}
	if h.ActiveScreenKey == screen.Alternate && h.ScreenCount != 2 {
		return ErrInvalidActiveScreenKey
	}
	if h.HasPreviousCP && !validScalar(h.PreviousCodepoint) {
		return ErrInvalidPreviousCodepoint
	}
	if (h.MaxScrollbackBytes != nil && *h.MaxScrollbackBytes == math.MaxUint64) ||
		(h.MaxScrollbackRows != nil && *h.MaxScrollbackRows == math.MaxUint64) {
		return ErrInvalidScrollbackLimit
	}
	return nil
}

func encodeOptionalBool(v *bool) byte {
	if v == nil {
		return 0
	}
	if *v {
		return 2
	}
	return 1
}

func decodeOptionalBool(b byte) *bool {
	switch b {
	case 1:
		return boolPtr(false)
	case 2:
		return boolPtr(true)
	default:
		return nil
	}
}

func encodeBoolByte(v bool) byte {
	if v {
		return 1
	}
	return 0
}

func encodeRGB(c color.RGB, w *bytes.Buffer) error {
	var buf [3]byte
	buf[0], buf[1], buf[2] = c.R, c.G, c.B
	return writeBytes(w, buf[:])
}

func decodeRGB(r io.Reader) (color.RGB, error) {
	var buf [3]byte
	if err := readSmall(r, buf[:]); err != nil {
		return color.RGB{}, err
	}
	return color.RGB{R: buf[0], G: buf[1], B: buf[2]}, nil
}

func encodeDynamicRGB(v color.DynamicRGB, w *bytes.Buffer) error {
	var buf [8]byte
	if v.HasDefault {
		buf[0] = 1
		buf[1], buf[2], buf[3] = v.Default.R, v.Default.G, v.Default.B
	}
	if v.HasOverride {
		buf[4] = 1
		buf[5], buf[6], buf[7] = v.Override.R, v.Override.G, v.Override.B
	}
	return writeBytes(w, buf[:])
}

func decodeDynamicRGB(r io.Reader) (color.DynamicRGB, error) {
	var buf [8]byte
	if err := readSmall(r, buf[:]); err != nil {
		return color.DynamicRGB{}, err
	}
	var res color.DynamicRGB
	if buf[0] == 1 {
		res.HasDefault = true
		res.Default = color.RGB{R: buf[1], G: buf[2], B: buf[3]}
	}
	if buf[4] == 1 {
		res.HasOverride = true
		res.Override = color.RGB{R: buf[5], G: buf[6], B: buf[7]}
	}
	return res, nil
}

func encodeScrollbackLimit(v int) (*uint64, error) {
	if v == math.MaxInt {
		return nil, nil
	}
	if v < 0 {
		return nil, ErrInvalidScrollbackLimit
	}
	u := uint64(v)
	if u == math.MaxUint64 {
		return nil, ErrInvalidScrollbackLimit
	}
	return &u, nil
}

func decodeOptionalLimit(raw uint64) *uint64 {
	if raw == math.MaxUint64 {
		return nil
	}
	return &raw
}

func nativeScrollbackLimit(v *uint64) *int {
	if v == nil {
		return nil
	}
	clamped := min(*v, uint64(math.MaxInt-1))
	n := int(clamped)
	return &n
}

func (h TerminalHeader) encode(w *bytes.Buffer) error {
	if err := h.validate(); err != nil {
		return err
	}

	if err := writeU16(w, h.Columns); err != nil {
		return err
	}
	if err := writeU16(w, h.Rows); err != nil {
		return err
	}
	if err := writeU32(w, h.WidthPx); err != nil {
		return err
	}
	if err := writeU32(w, h.HeightPx); err != nil {
		return err
	}
	if err := writeU16(w, h.ScrollingRegionTop); err != nil {
		return err
	}
	if err := writeU16(w, h.ScrollingRegionBottom); err != nil {
		return err
	}
	if err := writeU16(w, h.ScrollingRegionLeft); err != nil {
		return err
	}
	if err := writeU16(w, h.ScrollingRegionRight); err != nil {
		return err
	}

	if err := writeByte(w, byte(h.StatusDisplay)); err != nil {
		return err
	}
	if err := writeU16(w, uint16(h.ActiveScreenKey)); err != nil {
		return err
	}
	if err := writeU16(w, h.ScreenCount); err != nil {
		return err
	}
	var prev uint32 = math.MaxUint32
	if h.HasPreviousCP {
		prev = h.PreviousCodepoint
	}
	if err := writeU32(w, prev); err != nil {
		return err
	}

	if err := writeByte(w, encodeBoolByte(h.CursorIsDefault)); err != nil {
		return err
	}
	if err := writeByte(w, byte(h.CursorDefaultStyle)); err != nil {
		return err
	}
	if err := writeByte(w, encodeOptionalBool(h.CursorDefaultBlink)); err != nil {
		return err
	}

	if err := writeByte(w, byte(h.ShellRedraw)); err != nil {
		return err
	}
	if err := writeByte(w, encodeBoolByte(h.ModifyOtherKeys2)); err != nil {
		return err
	}
	if err := writeByte(w, byte(h.MouseEvent)); err != nil {
		return err
	}
	if err := writeByte(w, byte(h.MouseFormat)); err != nil {
		return err
	}
	if err := writeByte(w, encodeOptionalBool(h.MouseShiftCapture)); err != nil {
		return err
	}
	if err := writeByte(w, byte(h.MouseShape)); err != nil {
		return err
	}
	if err := writeByte(w, encodeBoolByte(h.PasswordInput)); err != nil {
		return err
	}

	for _, ms := range [3]mode.Set{h.CurrentModes, h.SavedModes, h.DefaultModes} {
		if err := writeU64(w, uint64(ms)&terminalModeMask); err != nil {
			return err
		}
	}

	if err := encodeDynamicRGB(h.Background, w); err != nil {
		return err
	}
	if err := encodeDynamicRGB(h.Foreground, w); err != nil {
		return err
	}
	if err := encodeDynamicRGB(h.CursorColor, w); err != nil {
		return err
	}

	maxBytes := uint64(math.MaxUint64)
	if h.MaxScrollbackBytes != nil {
		maxBytes = *h.MaxScrollbackBytes
	}
	if err := writeU64(w, maxBytes); err != nil {
		return err
	}
	maxRows := uint64(math.MaxUint64)
	if h.MaxScrollbackRows != nil {
		maxRows = *h.MaxScrollbackRows
	}
	return writeU64(w, maxRows)
}

func decodeTerminalHeader(r io.Reader) (TerminalHeader, error) {
	cols, err := readU16(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	rows, err := readU16(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	widthPx, err := readU32(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	heightPx, err := readU32(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	regTop, err := readU16(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	regBottom, err := readU16(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	regLeft, err := readU16(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	regRight, err := readU16(r)
	if err != nil {
		return TerminalHeader{}, err
	}

	statusRaw, err := readByte(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	statusDisplay := ansi.StatusDisplayMain
	if statusRaw <= uint8(ansi.StatusDisplayStatusLine) {
		statusDisplay = ansi.StatusDisplay(statusRaw)
	}

	activeKeyRaw, err := readU16(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	screenCount, err := readU16(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	prevRaw, err := readU32(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	var prevCP uint32
	var hasPrev bool
	if prevRaw != math.MaxUint32 && validScalar(prevRaw) {
		prevCP = prevRaw
		hasPrev = true
	}

	cursorDefRaw, err := readByte(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	cursorIsDefault := cursorDefRaw != 0

	cursorStyleRaw, err := readByte(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	cursorDefaultStyle := screen.CursorBlock
	if cursorStyleRaw <= uint8(screen.CursorBlockHollow) {
		cursorDefaultStyle = screen.CursorStyle(cursorStyleRaw)
	}

	cursorBlinkRaw, err := readByte(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	cursorDefaultBlink := decodeOptionalBool(cursorBlinkRaw)

	redrawRaw, err := readByte(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	shellRedraw := osc.RedrawTrue
	if redrawRaw <= uint8(osc.RedrawLast) {
		shellRedraw = osc.Redraw(redrawRaw)
	}

	mok2Raw, err := readByte(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	modifyOtherKeys2 := mok2Raw == 1

	meRaw, err := readByte(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	mouseEvent := mouse.EventNone
	if meRaw <= uint8(mouse.EventAny) {
		mouseEvent = mouse.Event(meRaw)
	}

	mfRaw, err := readByte(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	mouseFormat := mouse.FormatX10
	if mfRaw <= uint8(mouse.FormatSGRPixels) {
		mouseFormat = mouse.Format(mfRaw)
	}

	mscRaw, err := readByte(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	mouseShiftCapture := decodeOptionalBool(mscRaw)

	msRaw, err := readByte(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	mouseShape := mouse.Text
	if msRaw <= uint8(mouse.ZoomOut) {
		mouseShape = mouse.Shape(msRaw)
	}

	pwRaw, err := readByte(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	passwordInput := pwRaw == 1

	var modes [3]mode.Set
	for i := range modes {
		raw, err := readU64(r)
		if err != nil {
			return TerminalHeader{}, err
		}
		modes[i] = mode.Set(raw & terminalModeMask)
	}

	bg, err := decodeDynamicRGB(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	fg, err := decodeDynamicRGB(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	cc, err := decodeDynamicRGB(r)
	if err != nil {
		return TerminalHeader{}, err
	}

	maxBytesRaw, err := readU64(r)
	if err != nil {
		return TerminalHeader{}, err
	}
	maxRowsRaw, err := readU64(r)
	if err != nil {
		return TerminalHeader{}, err
	}

	if cols == 0 || rows == 0 {
		return TerminalHeader{}, ErrInvalidDimensions
	}
	if screenCount != 1 && screenCount != 2 {
		return TerminalHeader{}, ErrInvalidScreenCount
	}

	// Programs cannot set a region of one row, and scrolling relies on that.
	// The source keeps one.
	if regTop > regBottom || regBottom >= rows || regTop == regBottom && rows > 1 {
		regTop, regBottom = 0, rows-1
	}
	if regLeft > regRight || regRight >= cols {
		regLeft, regRight = 0, cols-1
	}

	activeKey := screen.Primary
	if activeKeyRaw <= uint16(screen.Alternate) {
		cand := screen.Key(activeKeyRaw)
		if cand != screen.Alternate || screenCount == 2 {
			activeKey = cand
		}
	}

	return TerminalHeader{
		Columns:               cols,
		Rows:                  rows,
		WidthPx:               widthPx,
		HeightPx:              heightPx,
		ScrollingRegionTop:    regTop,
		ScrollingRegionBottom: regBottom,
		ScrollingRegionLeft:   regLeft,
		ScrollingRegionRight:  regRight,
		StatusDisplay:         statusDisplay,
		ActiveScreenKey:       activeKey,
		ScreenCount:           screenCount,
		PreviousCodepoint:     prevCP,
		HasPreviousCP:         hasPrev,
		CursorIsDefault:       cursorIsDefault,
		CursorDefaultStyle:    cursorDefaultStyle,
		CursorDefaultBlink:    cursorDefaultBlink,
		ShellRedraw:           shellRedraw,
		ModifyOtherKeys2:      modifyOtherKeys2,
		MouseEvent:            mouseEvent,
		MouseFormat:           mouseFormat,
		MouseShiftCapture:     mouseShiftCapture,
		MouseShape:            mouseShape,
		PasswordInput:         passwordInput,
		CurrentModes:          modes[0],
		SavedModes:            modes[1],
		DefaultModes:          modes[2],
		Background:            bg,
		Foreground:            fg,
		CursorColor:           cc,
		MaxScrollbackBytes:    decodeOptionalLimit(maxBytesRaw),
		MaxScrollbackRows:     decodeOptionalLimit(maxRowsRaw),
	}, nil
}

type decodedTerminalPayload struct {
	header   TerminalHeader
	tabstops *tabstops.Stops
	palette  *color.DynamicPalette
	pwd      string
	title    string
}

func encodeTerminalPayload(
	h TerminalHeader,
	ts *tabstops.Stops,
	pal *color.DynamicPalette,
	pwd, title string,
	w *bytes.Buffer,
) error {
	if err := h.validate(); err != nil {
		return err
	}
	if ts.Cols() != int(h.Columns) {
		return ErrInvalidTabStops
	}
	if uint64(len(pwd)) > math.MaxUint32 || uint64(len(title)) > math.MaxUint32 {
		return ErrStringTooLong
	}
	orig := pal.Original()
	mask := pal.Mask()
	for i := range 256 {
		if !mask.IsSet(uint8(i)) && orig[i] != pal.Current[i] {
			return ErrInvalidPalette
		}
	}

	if err := h.encode(w); err != nil {
		return err
	}

	tabstopLen := (int(h.Columns) + 7) / 8
	for byteIdx := range tabstopLen {
		var raw byte
		for bit := range 8 {
			col := byteIdx*8 + bit
			if col >= int(h.Columns) {
				break
			}
			if ts.Get(col) {
				raw |= 1 << bit
			}
		}
		if err := writeByte(w, raw); err != nil {
			return err
		}
	}

	for i := range 256 {
		if err := encodeRGB(orig[i], w); err != nil {
			return err
		}
	}
	var maskBytes [32]byte
	for byteIdx := range 32 {
		var raw byte
		for bit := range 8 {
			if mask.IsSet(uint8(byteIdx*8 + bit)) {
				raw |= 1 << bit
			}
		}
		maskBytes[byteIdx] = raw
	}
	if err := writeBytes(w, maskBytes[:]); err != nil {
		return err
	}
	for i := range 256 {
		if mask.IsSet(uint8(i)) {
			if err := encodeRGB(pal.Current[i], w); err != nil {
				return err
			}
		}
	}

	if err := writeU32(w, uint32(len(pwd))); err != nil {
		return err
	}
	if err := writeString(w, pwd); err != nil {
		return err
	}
	if err := writeU32(w, uint32(len(title))); err != nil {
		return err
	}
	return writeString(w, title)
}

func decodeTerminalPayload(r io.Reader) (decodedTerminalPayload, error) {
	h, err := decodeTerminalHeader(r)
	if err != nil {
		return decodedTerminalPayload{}, err
	}

	ts := tabstops.New(int(h.Columns), 0)
	tabstopLen := (int(h.Columns) + 7) / 8
	for byteIdx := range tabstopLen {
		raw, err := readByte(r)
		if err != nil {
			return decodedTerminalPayload{}, err
		}
		for bit := range 8 {
			col := byteIdx*8 + bit
			if col < int(h.Columns) && raw&(1<<bit) != 0 {
				ts.Set(col)
			}
		}
	}

	var original color.Palette
	for i := range 256 {
		c, err := decodeRGB(r)
		if err != nil {
			return decodedTerminalPayload{}, err
		}
		original[i] = c
	}
	var overrideMask [32]byte
	if err := readSmall(r, overrideMask[:]); err != nil {
		return decodedTerminalPayload{}, err
	}

	pal := color.NewDynamicPalette(&original)
	for i := range 256 {
		if overrideMask[i/8]&(1<<(i%8)) != 0 {
			c, err := decodeRGB(r)
			if err != nil {
				return decodedTerminalPayload{}, err
			}
			pal.Set(uint8(i), c)
		}
	}

	pwdLen, err := readU32(r)
	if err != nil {
		return decodedTerminalPayload{}, err
	}
	pwdBytes, err := readSizedBytes(r, pwdLen)
	if err != nil {
		return decodedTerminalPayload{}, err
	}

	titleLen, err := readU32(r)
	if err != nil {
		return decodedTerminalPayload{}, err
	}
	titleBytes, err := readSizedBytes(r, titleLen)
	if err != nil {
		return decodedTerminalPayload{}, err
	}

	return decodedTerminalPayload{
		header:   h,
		tabstops: ts,
		palette:  pal,
		pwd:      string(pwdBytes),
		title:    string(titleBytes),
	}, nil
}

func encodeTerminal(tm *terminal.Terminal, dst *recordWriter) error {
	h, err := terminalHeaderFromTerminal(tm)
	if err != nil {
		return err
	}
	payload := dst.begin(TagTerminal)
	if err := encodeTerminalPayload(h, tm.Tabstops, tm.Colors.Palette, tm.Pwd, tm.Title, payload); err != nil {
		dst.cancel()
		return err
	}
	return dst.finish()
}

func decodeTerminal(r io.Reader, hdr RecordHeader) (*terminal.Terminal, error) {
	if hdr.Tag != TagTerminal {
		return nil, ErrUnexpectedRecordTag
	}
	rr := newRecordReader(r, hdr)
	payload, err := decodeTerminalPayload(rr.payloadReader())
	if err != nil {
		return nil, err
	}
	if err := rr.finish(); err != nil {
		return nil, err
	}

	h := payload.header
	defaultBlink := true
	if h.CursorDefaultBlink != nil {
		defaultBlink = *h.CursorDefaultBlink
	}
	defaultModes := h.DefaultModes
	tm, err := terminal.New(terminal.Options{
		Cols:               int(h.Columns),
		Rows:               int(h.Rows),
		MaxScrollbackBytes: nativeScrollbackLimit(h.MaxScrollbackBytes),
		MaxScrollbackLines: nativeScrollbackLimit(h.MaxScrollbackRows),
		Background:         h.Background,
		Foreground:         h.Foreground,
		CursorColor:        h.CursorColor,
		Palette:            payload.palette.Original(),
		Modes:              &defaultModes,
		DefaultCursorShape: h.CursorDefaultStyle,
		DefaultCursorBlink: defaultBlink,
	})
	if err != nil {
		return nil, ErrInvalidDimensions
	}
	tm.Colors.Palette = payload.palette

	if h.ScreenCount == 2 {
		zero := 0
		tm.Screens.GetInit(screen.Alternate, screen.Options{
			Cols:               int(h.Columns),
			Rows:               int(h.Rows),
			MaxScrollbackBytes: &zero,
		})
	}
	tm.Screens.Switch(h.ActiveScreenKey)

	tm.WidthPx = h.WidthPx
	tm.HeightPx = h.HeightPx
	tm.Region = point.Region{
		Top:    int(h.ScrollingRegionTop),
		Bottom: int(h.ScrollingRegionBottom),
		Left:   int(h.ScrollingRegionLeft),
		Right:  int(h.ScrollingRegionRight),
	}
	tm.StatusDisplay = h.StatusDisplay
	if h.HasPreviousCP {
		tm.PreviousChar = h.PreviousCodepoint
	} else {
		tm.PreviousChar = 0
	}
	tm.Cursor = terminal.Cursor{
		IsDefault:    h.CursorIsDefault,
		DefaultShape: h.CursorDefaultStyle,
		DefaultBlink: defaultBlink,
	}
	tm.Modes = mode.State{
		Values:  h.CurrentModes,
		Saved:   h.SavedModes,
		Default: h.DefaultModes,
	}
	tm.Flags.ShellRedrawsPrompt = h.ShellRedraw
	tm.Flags.ModifyOtherKeys2 = h.ModifyOtherKeys2
	tm.Flags.MouseEvent = h.MouseEvent
	tm.Flags.MouseFormat = h.MouseFormat
	if h.MouseShiftCapture == nil {
		tm.Flags.MouseShiftCapture = terminal.ShiftCaptureUnset
	} else if *h.MouseShiftCapture {
		tm.Flags.MouseShiftCapture = terminal.ShiftCaptureTrue
	} else {
		tm.Flags.MouseShiftCapture = terminal.ShiftCaptureFalse
	}
	tm.Flags.PasswordInput = h.PasswordInput
	tm.MouseShape = h.MouseShape
	tm.Pwd = payload.pwd
	tm.Title = payload.title
	tm.Tabstops = payload.tabstops

	tm.Screens.Active().Pages.AssertIntegrity()
	return tm, nil
}
