// Ported from Ghostty src/terminal/snapshot/screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"errors"
	"io"
	"math"
	"testing"

	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/charset"
	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/kitty"
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/sgr"
)

func testScreenCharsetState() screen.CharsetState {
	return screen.CharsetState{
		Charsets: [4]charset.Charset{
			charset.G0: charset.UTF8,
			charset.G1: charset.ASCII,
			charset.G2: charset.British,
			charset.G3: charset.DECSpecial,
		},
		GL:             charset.G1,
		GR:             charset.G3,
		SingleShift:    charset.G2,
		HasSingleShift: true,
	}
}

func testScreenHeader() ScreenHeader {
	return ScreenHeader{
		Key:         screen.Alternate,
		PageCount:   0x0203,
		HistoryRows: 0x0102030405060708,
		CursorX:     0x0405,
		CursorY:     0x0607,
		CursorStyle: screen.CursorBlockHollow,
		CursorFlags: CursorFlags{
			PendingWrap:             true,
			SemanticContent:         page.SemanticPromptContent,
			SemanticContentClearEOL: true,
		},
		CursorPen: page.Style{
			Fg:        0,
			Bg:        page.PaletteColor(0x7f),
			Underline: page.RGBColor(color.RGB{R: 0x12, G: 0x34, B: 0x56}),
			Flags: page.Bold | page.Italic | page.Faint | page.Blink |
				page.Inverse | page.Invisible | page.Strikethrough | page.Overline |
				page.UnderlineFlags(sgr.UnderlineCurly),
		},
		HyperlinkImplicitID: 0x0a0b0c0d,
		Charset:             testScreenCharsetState(),
		ProtectedMode:       ansi.ProtectedDEC,
		KittyKeyboard: KittyKeyboardState{
			Index: 7,
			Flags: [8]kitty.Flags{
				kitty.Disambiguate,
				kitty.ReportEvents,
				kitty.ReportAlternates,
				kitty.ReportAll,
				kitty.ReportAssociated,
				kitty.AllFlags,
				0,
				kitty.Disambiguate | kitty.ReportAssociated,
			},
		},
		SemanticClick:      screen.SemanticClick{Kind: screen.ClickKeys, Keys: osc.ClickSmartVertical},
		SavedCursorPresent: true,
	}
}

func testScreenSavedCursor() SavedCursorPayload {
	return SavedCursorPayload{
		X:   0x0102,
		Y:   0x0304,
		Pen: page.Style{},
		Flags: SavedCursorFlags{
			Protected:   true,
			PendingWrap: true,
			Origin:      true,
		},
		Charset: testScreenCharsetState(),
	}
}

func zeroIntPtr() *int { z := 0; return &z }

func countListPages(l *pagelist.List) int {
	n := 0
	for node := l.First(); node != nil; node = node.Next() {
		n++
	}
	return n
}

func writeTestStringToScreen(s *screen.Screen, str string) {
	c := &s.Cursor
	for _, r := range str {
		if r == '\n' {
			if c.Y+1 < s.Pages.Rows() {
				s.CursorDown(1)
			} else {
				s.CursorDownScroll()
			}
			s.CursorHorizontalAbsolute(0)
			c.PendingWrap = false
			continue
		}
		if c.PendingWrap {
			c.Row().SetWrap(true)
			if c.Y+1 < s.Pages.Rows() {
				s.CursorDown(1)
			} else {
				s.CursorDownScroll()
			}
			s.CursorHorizontalAbsolute(0)
			c.Row().SetWrapContinuation(true)
			c.PendingWrap = false
		}
		c.Row().SetBlank(false)
		cell := page.NewCell(uint32(r))
		cell.SetProtected(c.Protected)
		cell.SetSemanticContent(c.SemanticContent)
		if c.StyleID != 0 {
			c.Page().Styles.Use(c.StyleID)
			cell.SetStyleID(c.StyleID)
			c.Row().SetStyled(true)
		}
		*c.Cell() = cell
		if c.HyperlinkID != 0 {
			c.Page().Hyperlinks.Use(c.HyperlinkID)
			if err := c.Page().SetHyperlink(c.Row(), c.X, c.HyperlinkID); err != nil {
				panic(err)
			}
		}
		if c.X+1 < s.Pages.Cols() {
			s.CursorRight(1)
		} else {
			c.PendingWrap = true
		}
	}
}

// zig: terminal/snapshot/screen.zig: SCREEN header golden encoding and decoding
func TestScreenHeaderGoldenEncodingAndDecoding(t *testing.T) {
	fixture := mustLoadFixture(t, "screen-header-v1.hex")
	h := testScreenHeader()

	var buf bytes.Buffer
	if err := h.encode(&buf); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "screen-header-v1.hex", fixture, buf.Bytes())
	if len(fixture) != screenHeaderLen {
		t.Fatalf("fixture len = %d, want %d", len(fixture), screenHeaderLen)
	}

	got, err := decodeScreenHeader(&oneByteReader{r: bytes.NewReader(fixture)})
	if err != nil {
		t.Fatal(err)
	}
	if got != h {
		t.Fatalf("decoded header mismatch:\ngot  %+v\nwant %+v", got, h)
	}
}

// zig: terminal/snapshot/screen.zig: native enum values used by the SCREEN format
func TestScreenNativeEnumValues(t *testing.T) {
	if screen.Primary != 0 || screen.Alternate != 1 {
		t.Fatalf("screen keys mismatch")
	}
	if screen.CursorBar != 0 || screen.CursorBlock != 1 || screen.CursorUnderline != 2 || screen.CursorBlockHollow != 3 {
		t.Fatalf("cursor styles mismatch")
	}
	if page.SemanticOutput != 0 || page.SemanticInput != 1 || page.SemanticPromptContent != 2 {
		t.Fatalf("semantic contents mismatch")
	}
	if charset.UTF8 != 0 || charset.ASCII != 1 || charset.British != 2 || charset.DECSpecial != 3 {
		t.Fatalf("charsets mismatch")
	}
	if charset.G0 != 0 || charset.G1 != 1 || charset.G2 != 2 || charset.G3 != 3 {
		t.Fatalf("slots mismatch")
	}
	if ansi.ProtectedOff != 0 || ansi.ProtectedISO != 1 || ansi.ProtectedDEC != 2 {
		t.Fatalf("protected modes mismatch")
	}
	if screen.ClickNone != 0 || screen.ClickEvents != 1 || screen.ClickKeys != 2 {
		t.Fatalf("click kinds mismatch")
	}
	if osc.ClickAbsolute != 0 || osc.ClickRelative != 1 {
		t.Fatalf("click events mismatch")
	}
	if osc.ClickLine != 0 || osc.ClickMultiple != 1 || osc.ClickConservativeVertical != 2 || osc.ClickSmartVertical != 3 {
		t.Fatalf("clicks mismatch")
	}
}

// zig: terminal/snapshot/screen.zig: cursor, Kitty, and saved cursor flag bit layouts
func TestScreenFlagBitLayouts(t *testing.T) {
	cursorCases := []struct {
		v    CursorFlags
		want byte
	}{
		{CursorFlags{PendingWrap: true}, 1 << 0},
		{CursorFlags{Protected: true}, 1 << 1},
		{CursorFlags{SemanticContent: page.SemanticInput}, 1 << 2},
		{CursorFlags{SemanticContent: page.SemanticPromptContent}, 2 << 2},
		{CursorFlags{SemanticContentClearEOL: true}, 1 << 4},
	}
	for i, tc := range cursorCases {
		got, err := tc.v.toByte()
		if err != nil || got != tc.want {
			t.Fatalf("cursor case %d: got (%#x, %v) want %#x", i, got, err, tc.want)
		}
	}

	if kitty.Disambiguate != 1<<0 || kitty.ReportEvents != 1<<1 || kitty.ReportAlternates != 1<<2 ||
		kitty.ReportAll != 1<<3 || kitty.ReportAssociated != 1<<4 {
		t.Fatalf("kitty flags mismatch")
	}

	savedCases := []struct {
		v    SavedCursorFlags
		want byte
	}{
		{SavedCursorFlags{Protected: true}, 1 << 0},
		{SavedCursorFlags{PendingWrap: true}, 1 << 1},
		{SavedCursorFlags{Origin: true}, 1 << 2},
	}
	for i, tc := range savedCases {
		got, err := tc.v.toByte()
		if err != nil || got != tc.want {
			t.Fatalf("saved case %d: got (%#x, %v) want %#x", i, got, err, tc.want)
		}
	}
}

// zig: terminal/snapshot/screen.zig: header encoding rejects invalid state
func TestScreenHeaderEncodingRejectsInvalidState(t *testing.T) {
	var buf bytes.Buffer

	h := testScreenHeader()
	h.CursorFlags.reserved = 1
	if err := h.encode(&buf); !errors.Is(err, ErrInvalidCursorFlags) {
		t.Fatalf("invalid cursor flags: got %v", err)
	}

	h = testScreenHeader()
	h.KittyKeyboard.Index = 8
	if err := h.encode(&buf); !errors.Is(err, ErrInvalidKittyKeyboardIndex) {
		t.Fatalf("invalid kitty index: got %v", err)
	}

	h = testScreenHeader()
	h.KittyKeyboard.Flags[3] = 1 << 5
	if err := h.encode(&buf); !errors.Is(err, ErrInvalidKittyKeyboardFlags) {
		t.Fatalf("invalid kitty flags: got %v", err)
	}
}

// zig: terminal/snapshot/screen.zig: header decoding rejects structural values
func TestScreenHeaderDecodingRejectsStructuralValues(t *testing.T) {
	var raw [screenHeaderLen]byte
	raw[0] = 2
	_, err := decodeScreenHeader(bytes.NewReader(raw[:]))
	if !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("got %v, want ErrInvalidKey", err)
	}
}

// zig: terminal/snapshot/screen.zig: header decoding normalizes unknown semantic values
func TestScreenHeaderDecodingNormalizesUnknownSemanticValues(t *testing.T) {
	var raw [screenHeaderLen]byte
	raw[16] = 4    // Unknown cursor style.
	raw[17] = 0xFF // Known flags + unknown semantic + reserved bits.
	raw[18] = 3    // Unknown cursor fg color kind.
	raw[39] = 0xD0 // Invalid single shift (5) + reserved bit.
	raw[40] = 3    // Unknown protected mode.
	raw[41] = 8    // Out-of-range kitty keyboard index.
	for i := 42; i < 50; i++ {
		raw[i] = 0xFF
	}
	raw[50] = 3 // Unknown semantic-click kind.
	raw[51] = 0xFF
	raw[52] = 2 // Noncanonical true.

	d, err := decodeScreenHeader(bytes.NewReader(raw[:]))
	if err != nil {
		t.Fatal(err)
	}
	if d.CursorStyle != screen.CursorBlock || d.CursorPen != (page.Style{}) {
		t.Fatalf("cursor style/pen mismatch")
	}
	if !d.CursorFlags.PendingWrap || !d.CursorFlags.Protected ||
		d.CursorFlags.SemanticContent != page.SemanticOutput ||
		!d.CursorFlags.SemanticContentClearEOL || d.CursorFlags.reserved != 0 {
		t.Fatalf("cursor flags mismatch: %+v", d.CursorFlags)
	}
	if d.Charset.HasSingleShift || d.Charset.GR != charset.G0 {
		t.Fatalf("charset mismatch: %+v", d.Charset)
	}
	if d.ProtectedMode != ansi.ProtectedOff {
		t.Fatalf("protected mode = %v", d.ProtectedMode)
	}
	if d.KittyKeyboard.Index != 0 {
		t.Fatalf("kitty index = %d", d.KittyKeyboard.Index)
	}
	for i, f := range d.KittyKeyboard.Flags {
		if f != kitty.AllFlags {
			t.Fatalf("kitty flags[%d] = %#x, want %#x", i, f, kitty.AllFlags)
		}
	}
	if d.SemanticClick.Kind != screen.ClickNone || !d.SavedCursorPresent {
		t.Fatalf("click/saved mismatch")
	}

	for _, invalid := range [][2]byte{{0, 1}, {1, 2}, {2, 4}} {
		var r [screenHeaderLen]byte
		r[50], r[51] = invalid[0], invalid[1]
		sd, err := decodeScreenHeader(bytes.NewReader(r[:]))
		if err != nil {
			t.Fatal(err)
		}
		if sd.SemanticClick.Kind != screen.ClickNone {
			t.Fatalf("invalid click %v decoded as %+v", invalid, sd.SemanticClick)
		}
	}
}

// zig: terminal/snapshot/screen.zig: header decoding rejects every truncation
func TestScreenHeaderDecodingRejectsEveryTruncation(t *testing.T) {
	fixture := mustLoadFixture(t, "screen-header-v1.hex")
	for l := range screenHeaderLen {
		_, err := decodeScreenHeader(bytes.NewReader(fixture[:l]))
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("len=%d: got %v, want ErrUnexpectedEOF", l, err)
		}
	}
}

// zig: terminal/snapshot/screen.zig: native SCREEN payload omits absent optional state
func TestScreenNativePayloadOmitsAbsentOptionalState(t *testing.T) {
	s := screen.New(screen.Options{Cols: 2, Rows: 2, MaxScrollbackBytes: zeroIntPtr()})
	var buf bytes.Buffer
	if err := encodeScreenPayload(s, screen.Primary, 1, &buf); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != screenHeaderLen+1 {
		t.Fatalf("len = %d, want %d", buf.Len(), screenHeaderLen+1)
	}

	r := bytes.NewReader(buf.Bytes())
	h, err := decodeScreenHeader(r)
	if err != nil {
		t.Fatal(err)
	}
	if h.Key != screen.Primary || h.PageCount != 1 || h.HistoryRows != 0 || h.SavedCursorPresent {
		t.Fatalf("header mismatch: %+v", h)
	}
	link, err := decodeCursorHyperlink(r)
	if err != nil || link != nil {
		t.Fatalf("cursor hyperlink = (%+v, %v), want (nil, nil)", link, err)
	}
}

// zig: terminal/snapshot/screen.zig: saved cursor golden encoding and decoding
func TestScreenSavedCursorGoldenEncodingAndDecoding(t *testing.T) {
	fixture := mustLoadFixture(t, "screen-saved-cursor-v1.hex")
	sc := testScreenSavedCursor()

	var buf bytes.Buffer
	if err := sc.encode(&buf); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "screen-saved-cursor-v1.hex", fixture, buf.Bytes())
	if len(fixture) != screenSavedCursorLen {
		t.Fatalf("fixture len = %d, want %d", len(fixture), screenSavedCursorLen)
	}

	got, err := decodeSavedCursor(&oneByteReader{r: bytes.NewReader(fixture)})
	if err != nil {
		t.Fatal(err)
	}
	if got != sc {
		t.Fatalf("got %+v, want %+v", got, sc)
	}
}

// zig: terminal/snapshot/screen.zig: saved cursor encoding rejects and decoding normalizes invalid state
func TestScreenSavedCursorRejectsAndNormalizesInvalidState(t *testing.T) {
	sc := testScreenSavedCursor()
	sc.Flags.reserved = 1
	var buf bytes.Buffer
	if err := sc.encode(&buf); !errors.Is(err, ErrInvalidSavedCursorFlags) {
		t.Fatalf("got %v, want ErrInvalidSavedCursorFlags", err)
	}

	var inv [screenSavedCursorLen]byte
	inv[4] = 3     // Unknown fg color kind.
	inv[20] = 0xF9 // Protected + reserved bits.
	inv[22] = 0xD0 // Invalid single shift + reserved bit.
	d, err := decodeSavedCursor(bytes.NewReader(inv[:]))
	if err != nil {
		t.Fatal(err)
	}
	if d.Pen != (page.Style{}) || !d.Flags.Protected || d.Flags.PendingWrap || d.Flags.Origin ||
		d.Flags.reserved != 0 || d.Charset.HasSingleShift || d.Charset.GR != charset.G0 {
		t.Fatalf("decoded saved cursor mismatch: %+v", d)
	}
}

// zig: terminal/snapshot/screen.zig: saved cursor decoding rejects every truncation
func TestScreenSavedCursorDecodingRejectsEveryTruncation(t *testing.T) {
	fixture := mustLoadFixture(t, "screen-saved-cursor-v1.hex")
	for l := range screenSavedCursorLen {
		_, err := decodeSavedCursor(bytes.NewReader(fixture[:l]))
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("len=%d: got %v, want ErrUnexpectedEOF", l, err)
		}
	}
}

// zig: terminal/snapshot/screen.zig: cursor hyperlink null encoding and decoding
func TestScreenCursorHyperlinkNullEncodingAndDecoding(t *testing.T) {
	var buf bytes.Buffer
	if err := encodeCursorHyperlink(nil, &buf); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "\x00" {
		t.Fatalf("encoded = %q", buf.String())
	}
	got, err := decodeCursorHyperlink(bytes.NewReader(buf.Bytes()))
	if err != nil || got != nil {
		t.Fatalf("got (%+v, %v), want (nil, nil)", got, err)
	}
}

// zig: terminal/snapshot/screen.zig: framed native SCREEN and PAGE sequence
func TestScreenFramedNativeScreenAndPageSequence(t *testing.T) {
	s := screen.New(screen.Options{Cols: 8, Rows: 8, MaxScrollbackBytes: zeroIntPtr()})
	s.CursorAbsolute(7, 6)
	s.Cursor.Shape = screen.CursorBlockHollow
	s.Cursor.PendingWrap = true
	s.Cursor.Protected = false
	s.Cursor.SemanticContent = page.SemanticPromptContent
	s.Cursor.SemanticContentClearEOL = true
	s.Cursor.Style = testScreenHeader().CursorPen
	s.Cursor.HyperlinkImplicitID = 0x0a0b0c0d
	s.Charset = testScreenCharsetState()
	s.ProtectedMode = ansi.ProtectedDEC
	s.KittyKeyboard.Restore(7, testScreenHeader().KittyKeyboard.Flags)
	s.SemanticPrompt = screen.SemanticPrompt{
		Seen:  true,
		Click: screen.SemanticClick{Kind: screen.ClickKeys, Keys: osc.ClickSmartVertical},
	}
	s.SavedCursor = &screen.SavedCursor{
		X:           0x0102,
		Y:           0x0304,
		Style:       page.Style{},
		Protected:   true,
		PendingWrap: true,
		Origin:      true,
		Charset:     testScreenCharsetState(),
	}
	s.StartHyperlink("cursor-uri", "", false)

	var dst bytes.Buffer
	dst.WriteString("prefix")
	rw := newRecordWriter(&dst)
	if err := encodeScreen(s, screen.Alternate, &rw); err != nil {
		t.Fatal(err)
	}
	if dst.String()[:6] != "prefix" {
		t.Fatalf("prefix corrupted")
	}

	r := bytes.NewReader(dst.Bytes()[6:])
	hdr, err := nextHeader(r)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeScreen(r, hdr, screen.Options{Cols: 8, Rows: 8, MaxScrollbackBytes: zeroIntPtr()})
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Key != screen.Alternate {
		t.Fatalf("key = %v, want Alternate", decoded.Key)
	}
	rs := decoded.Screen
	if !rs.NoScrollback() || rs.Cursor.X != 7 || rs.Cursor.Y != 6 ||
		rs.Cursor.Shape != screen.CursorBlockHollow || !rs.Cursor.PendingWrap ||
		rs.Cursor.SemanticContent != page.SemanticPromptContent ||
		rs.Cursor.Style != testScreenHeader().CursorPen || rs.Cursor.StyleID == 0 ||
		rs.Cursor.HyperlinkImplicitID != 0x0a0b0c0e {
		t.Fatalf("restored cursor mismatch")
	}
	if rs.Cursor.Hyperlink == nil || rs.Cursor.Hyperlink.Explicit ||
		rs.Cursor.Hyperlink.Implicit != 0x0a0b0c0d || rs.Cursor.Hyperlink.URI != "cursor-uri" {
		t.Fatalf("restored cursor hyperlink mismatch: %+v", rs.Cursor.Hyperlink)
	}
	if rs.SavedCursor == nil || rs.SavedCursor.X != 7 || rs.SavedCursor.Y != 7 ||
		!rs.SavedCursor.Protected || !rs.SavedCursor.PendingWrap || !rs.SavedCursor.Origin {
		t.Fatalf("restored saved cursor mismatch: %+v", rs.SavedCursor)
	}
	if rs.Charset.Charsets[charset.G1] != charset.ASCII || rs.ProtectedMode != ansi.ProtectedDEC ||
		rs.KittyKeyboard.Index() != 7 || !rs.SemanticPrompt.Seen ||
		rs.SemanticPrompt.Click != (screen.SemanticClick{Kind: screen.ClickKeys, Keys: osc.ClickSmartVertical}) {
		t.Fatalf("restored screen state mismatch")
	}

	// Normal writes use restored page-local style & hyperlink IDs.
	writeTestStringToScreen(rs, "Z")
	pin, ok := rs.Pages.Pin(point.Active.At(0, 7))
	if !ok {
		t.Fatalf("active (0,7) missing")
	}
	written := pin.Cell()
	if written.Codepoint() != 'Z' || written.StyleID() != rs.Cursor.StyleID ||
		written.SemanticContent() != page.SemanticPromptContent {
		t.Fatalf("written cell mismatch")
	}
	if id, ok := pin.Node.Page().LookupHyperlink(pin.Row(), pin.X); !ok || id != rs.Cursor.HyperlinkID {
		t.Fatalf("written hyperlink mismatch: (%d, %v) vs %d", id, ok, rs.Cursor.HyperlinkID)
	}
	if r.Len() != 0 {
		t.Fatalf("trailing bytes: %d", r.Len())
	}
}

// zig: terminal/snapshot/screen.zig: SCREEN encodes the minimal complete-page active suffix
func TestScreenEncodesMinimalCompletePageActiveSuffix(t *testing.T) {
	probe := screen.New(screen.Options{Cols: 80, Rows: 1, MaxScrollbackBytes: zeroIntPtr()})
	pageRows := int(probe.Pages.TopLeft(point.Screen).Node.Capacity().Rows)
	screenRows := pageRows + 1

	s := screen.New(screen.Options{Cols: 80, Rows: screenRows})
	s.CursorAbsolute(0, screenRows-1)
	for range screenRows {
		writeTestStringToScreen(s, "\n")
	}
	if countListPages(s.Pages) != 3 {
		t.Fatalf("totalPages = %d, want 3", countListPages(s.Pages))
	}

	activeTop := s.Pages.TopLeft(point.Active)
	historical := s.Pages.TopLeft(point.Screen).Node
	mixed := historical.Next()
	newest := mixed.Next()
	if activeTop.Node != mixed || activeTop.Y != 1 || newest.Next() != nil {
		t.Fatalf("unexpected page layout")
	}

	for _, m := range []struct {
		n  *page.Page
		cp uint32
	}{
		{historical.Page(), 'A'},
		{mixed.Page(), 'B'},
		{newest.Page(), 'C'},
	} {
		row, cell := m.n.RowAndCell(0, 0)
		*cell = page.NewCell(m.cp)
		row.SetBlank(false)
	}

	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	if err := encodeScreen(s, screen.Primary, &rw); err != nil {
		t.Fatal(err)
	}

	src := bytes.NewReader(dst.Bytes())
	rr, err := initRecordReader(src)
	if err != nil {
		t.Fatal(err)
	}
	if rr.header.Tag != TagScreen {
		t.Fatalf("tag = %v", rr.header.Tag)
	}
	sh, err := decodeScreenHeader(rr.payloadReader())
	if err != nil {
		t.Fatal(err)
	}
	wantHist := uint64(s.Pages.TotalRows() - s.Pages.Rows())
	if sh.Key != screen.Primary || sh.PageCount != 2 || sh.HistoryRows != wantHist || sh.SavedCursorPresent {
		t.Fatalf("screen header mismatch: %+v", sh)
	}
	if link, err := decodeCursorHyperlink(rr.payloadReader()); err != nil || link != nil {
		t.Fatalf("cursor link mismatch")
	}
	if err := rr.finish(); err != nil {
		t.Fatal(err)
	}

	pHdr1, err := nextHeader(src)
	if err != nil {
		t.Fatal(err)
	}
	decMixed, err := decodePage(src, pHdr1)
	if err != nil {
		t.Fatal(err)
	}
	if _, c := decMixed.RowAndCell(0, 0); c.Codepoint() != 'B' {
		t.Fatalf("mixed marker = %#x, want 'B'", c.Codepoint())
	}

	pHdr2, err := nextHeader(src)
	if err != nil {
		t.Fatal(err)
	}
	decNewest, err := decodePage(src, pHdr2)
	if err != nil {
		t.Fatal(err)
	}
	if _, c := decNewest.RowAndCell(0, 0); c.Codepoint() != 'C' {
		t.Fatalf("newest marker = %#x, want 'C'", c.Codepoint())
	}
	if src.Len() != 0 {
		t.Fatalf("trailing bytes: %d", src.Len())
	}

	restoreSrc := bytes.NewReader(dst.Bytes())
	rhdr, err := nextHeader(restoreSrc)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeScreen(restoreSrc, rhdr, screen.Options{Cols: 80, Rows: screenRows})
	if err != nil {
		t.Fatal(err)
	}
	rs := decoded.Screen
	if decoded.Key != screen.Primary || decoded.HistoryRows != wantHist || countListPages(rs.Pages) != 2 {
		t.Fatalf("restored screen summary mismatch")
	}
	restoredTop := rs.Pages.TopLeft(point.Active)
	if restoredTop.Y != 1 || rs.Pages.TotalRows()-rs.Pages.Rows() != 1 ||
		decoded.HistoryRows <= uint64(rs.Pages.TotalRows()-rs.Pages.Rows()) {
		t.Fatalf("restored active top / history mismatch")
	}
	if _, c := rs.Pages.TopLeft(point.Screen).Node.Page().RowAndCell(0, 0); c.Codepoint() != 'B' {
		t.Fatalf("restored mixed marker mismatch")
	}
	if _, c := rs.Pages.TopLeft(point.Screen).Node.Next().Page().RowAndCell(0, 0); c.Codepoint() != 'C' {
		t.Fatalf("restored newest marker mismatch")
	}

	writeTestStringToScreen(rs, "\n")
	rs.Pages.AssertIntegrity()
	rs.AssertIntegrity()
	if restoreSrc.Len() != 0 {
		t.Fatalf("trailing bytes on restore: %d", restoreSrc.Len())
	}
}

// zig: terminal/snapshot/screen.zig: SCREEN restoration normalizes invalid cursor positions
func TestScreenRestorationNormalizesInvalidCursorPositions(t *testing.T) {
	s := screen.New(screen.Options{Cols: 2, Rows: 2, MaxScrollbackBytes: zeroIntPtr()})
	cases := []struct {
		x, y            uint16
		pendingWrap     bool
		wantX, wantY    int
		wantPendingWrap bool
	}{
		{math.MaxUint16, math.MaxUint16, true, 1, 1, true},
		{0, 0, true, 0, 0, true},
	}
	for i, tc := range cases {
		var dst bytes.Buffer
		rw := newRecordWriter(&dst)
		h := screenHeaderFromScreen(s, screen.Primary, 1)
		h.CursorX = tc.x
		h.CursorY = tc.y
		h.CursorFlags.PendingWrap = tc.pendingWrap
		h.SavedCursorPresent = false

		p := rw.begin(TagScreen)
		_ = h.encode(p)
		_ = writeByte(p, 0)
		_ = rw.finish()
		_ = encodePage(s.Pages.TopLeft(point.Active).Node.Page(), &rw)

		r := bytes.NewReader(dst.Bytes())
		hdr, _ := nextHeader(r)
		d, err := decodeScreen(r, hdr, screen.Options{Cols: 2, Rows: 2, MaxScrollbackBytes: zeroIntPtr()})
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if d.Screen.Cursor.X != tc.wantX || d.Screen.Cursor.Y != tc.wantY || d.Screen.Cursor.PendingWrap != tc.wantPendingWrap {
			t.Fatalf("case %d: got (%d,%d,%v) want (%d,%d,%v)",
				i, d.Screen.Cursor.X, d.Screen.Cursor.Y, d.Screen.Cursor.PendingWrap, tc.wantX, tc.wantY, tc.wantPendingWrap)
		}
		d.Screen.AssertIntegrity()
	}
}

// zig: terminal/snapshot/screen.zig: SCREEN validates pending wrap against a mixed-width cursor page
func TestScreenValidatesPendingWrapAgainstMixedWidthCursorPage(t *testing.T) {
	s := screen.New(screen.Options{Cols: 8, Rows: 1, MaxScrollbackBytes: zeroIntPtr()})
	narrow := page.New(page.Capacity{Cols: 4, Rows: 1})

	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	h := screenHeaderFromScreen(s, screen.Primary, 1)
	h.CursorX = 3
	h.CursorY = 0
	h.CursorFlags.PendingWrap = true
	h.SavedCursorPresent = false
	p := rw.begin(TagScreen)
	_ = h.encode(p)
	_ = writeByte(p, 0)
	_ = rw.finish()
	_ = encodePage(narrow, &rw)

	r := bytes.NewReader(dst.Bytes())
	hdr, _ := nextHeader(r)
	d, err := decodeScreen(r, hdr, screen.Options{Cols: 8, Rows: 1, MaxScrollbackBytes: zeroIntPtr()})
	if err != nil {
		t.Fatal(err)
	}
	if d.Screen.Cursor.Pin.Node.Cols() != 4 || d.Screen.Cursor.X != 3 || !d.Screen.Cursor.PendingWrap {
		t.Fatalf("mixed-width cursor mismatch")
	}
	d.Screen.AssertIntegrity()
}

// zig: terminal/snapshot/screen.zig: SCREEN resizes a decoded max-width page to a narrow width
func TestScreenResizesDecodedMaxWidthPageToNarrowWidth(t *testing.T) {
	s := screen.New(screen.Options{Cols: 8, Rows: 1, MaxScrollbackBytes: zeroIntPtr()})
	wide := page.New(page.Capacity{Cols: math.MaxUint16, Rows: 215})

	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	h := screenHeaderFromScreen(s, screen.Primary, 1)
	h.CursorX = 0
	h.CursorY = 0
	h.SavedCursorPresent = false
	p := rw.begin(TagScreen)
	_ = h.encode(p)
	_ = writeByte(p, 0)
	_ = rw.finish()
	_ = encodePage(wide, &rw)

	r := bytes.NewReader(dst.Bytes())
	hdr, _ := nextHeader(r)
	d, err := decodeScreen(r, hdr, screen.Options{Cols: 8, Rows: 1, MaxScrollbackBytes: zeroIntPtr()})
	if err != nil {
		t.Fatal(err)
	}
	d.Screen.Resize(screen.Resize{Cols: 2, Rows: 1})
	d.Screen.AssertIntegrity()
}

// zig: terminal/snapshot/screen.zig: SCREEN clamps a decoded saved cursor to terminal dimensions
func TestScreenClampsDecodedSavedCursorToTerminalDimensions(t *testing.T) {
	s := screen.New(screen.Options{Cols: 2, Rows: 2, MaxScrollbackBytes: zeroIntPtr()})
	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	h := screenHeaderFromScreen(s, screen.Primary, 1)
	h.SavedCursorPresent = true
	p := rw.begin(TagScreen)
	_ = h.encode(p)
	_ = (SavedCursorPayload{
		X:     math.MaxUint16,
		Y:     math.MaxUint16,
		Flags: SavedCursorFlags{PendingWrap: true},
	}).encode(p)
	_ = writeByte(p, 0)
	_ = rw.finish()
	_ = encodePage(s.Pages.TopLeft(point.Active).Node.Page(), &rw)

	r := bytes.NewReader(dst.Bytes())
	hdr, _ := nextHeader(r)
	d, err := decodeScreen(r, hdr, screen.Options{Cols: 2, Rows: 2, MaxScrollbackBytes: zeroIntPtr()})
	if err != nil {
		t.Fatal(err)
	}
	if d.Screen.SavedCursor == nil || d.Screen.SavedCursor.X != 1 || d.Screen.SavedCursor.Y != 1 || !d.Screen.SavedCursor.PendingWrap {
		t.Fatalf("saved cursor = %+v", d.Screen.SavedCursor)
	}
}

// zig: terminal/snapshot/screen.zig: SCREEN restoration rejects invalid and incomplete sequences
func TestScreenRestorationRejectsInvalidAndIncompleteSequences(t *testing.T) {
	s := screen.New(screen.Options{Cols: 2, Rows: 2, MaxScrollbackBytes: zeroIntPtr()})
	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	if err := encodeScreen(s, screen.Primary, &rw); err != nil {
		t.Fatal(err)
	}

	for l := range dst.Len() {
		r := bytes.NewReader(dst.Bytes()[:l])
		hdr, err := nextHeader(r)
		if err != nil {
			continue
		}
		if _, err := decodeScreen(r, hdr, screen.Options{Cols: 2, Rows: 2, MaxScrollbackBytes: zeroIntPtr()}); err == nil {
			t.Fatalf("len=%d unexpectedly succeeded", l)
		}
	}

	// Empty PAGE sequence rejected.
	var emptyBuf bytes.Buffer
	erw := newRecordWriter(&emptyBuf)
	ep := erw.begin(TagScreen)
	_ = screenHeaderFromScreen(s, screen.Primary, 0).encode(ep)
	_ = writeByte(ep, 0)
	_ = erw.finish()

	er := bytes.NewReader(emptyBuf.Bytes())
	ehdr, _ := nextHeader(er)
	if _, err := decodeScreen(er, ehdr, screen.Options{Cols: 2, Rows: 2, MaxScrollbackBytes: zeroIntPtr()}); !errors.Is(err, ErrInvalidPageCount) {
		t.Fatalf("empty sequence got %v, want ErrInvalidPageCount", err)
	}
}

// zig: terminal/snapshot/screen.zig: SCREEN sequence failure preserves preceding bytes
func TestScreenSequenceFailurePreservesPrecedingBytes(t *testing.T) {
	s := screen.New(screen.Options{Cols: 2, Rows: 2, MaxScrollbackBytes: zeroIntPtr()})
	fw := &fixedCapWriter{buf: make([]byte, 6)}
	_, _ = fw.Write([]byte("prefix"))
	rw := newRecordWriter(fw)
	if err := encodeScreen(s, screen.Primary, &rw); !errors.Is(err, errWriteFailed) {
		t.Fatalf("got %v, want errWriteFailed", err)
	}
	if string(fw.buf[:fw.n]) != "prefix" {
		t.Fatalf("buffer = %q, want %q", fw.buf[:fw.n], "prefix")
	}
}

// zig: terminal/snapshot/screen.zig: SCREEN decode ignores an invalid cursor hyperlink
func TestScreenDecodeIgnoresInvalidCursorHyperlink(t *testing.T) {
	s := screen.New(screen.Options{Cols: 1, Rows: 1, MaxScrollbackBytes: zeroIntPtr()})
	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	h := testScreenHeader()
	h.Key = screen.Primary
	h.PageCount = 1
	h.CursorX = 0
	h.CursorY = 0
	h.CursorFlags.PendingWrap = false
	h.SavedCursorPresent = false

	p := rw.begin(TagScreen)
	_ = h.encode(p)
	_ = writeByte(p, 1) // implicit
	_ = writeU32(p, 1)
	_ = writeU32(p, 0) // empty URI
	_ = rw.finish()
	_ = encodePage(s.Pages.TopLeft(point.Active).Node.Page(), &rw)

	r := bytes.NewReader(dst.Bytes())
	hdr, _ := nextHeader(r)
	d, err := decodeScreen(r, hdr, screen.Options{Cols: 1, Rows: 1})
	if err != nil {
		t.Fatal(err)
	}
	if d.Screen.Cursor.Hyperlink != nil {
		t.Fatalf("cursor hyperlink = %+v, want nil", d.Screen.Cursor.Hyperlink)
	}
}

// zig: terminal/snapshot/screen.zig: SCREEN decode ignores a PAGE with an empty hyperlink URI
func TestScreenDecodeIgnoresPageWithEmptyHyperlinkURI(t *testing.T) {
	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	h := testScreenHeader()
	h.Key = screen.Primary
	h.PageCount = 1
	h.CursorX = 0
	h.CursorY = 0
	h.CursorFlags.PendingWrap = false
	h.SavedCursorPresent = false

	sp := rw.begin(TagScreen)
	_ = h.encode(sp)
	_ = writeByte(sp, 0)
	_ = rw.finish()

	pp := rw.begin(TagPage)
	_ = (PageHeader{
		Columns:                1,
		Rows:                   1,
		HyperlinkCount:         1,
		StyleCapacity:          16,
		HyperlinkCapacityBytes: 512,
	}).encode(pp)
	_ = writeU16(pp, 1)
	_ = writeByte(pp, 1)
	_ = writeU32(pp, 1)
	_ = writeU32(pp, 0)
	_ = writeByte(pp, 0x30)
	_ = writeU16(pp, 1)
	_ = writeU64(pp, makeWireCell(wireCellSpec{content: 'A', hyperlink: true, hyperlinkID: 1}))
	_ = writeU32(pp, 0)
	_ = rw.finish()

	r := bytes.NewReader(dst.Bytes())
	hdr, _ := nextHeader(r)
	d, err := decodeScreen(r, hdr, screen.Options{Cols: 1, Rows: 1})
	if err != nil {
		t.Fatal(err)
	}
	if d.Screen.Cursor.Cell().Codepoint() != 'A' || d.Screen.Cursor.Cell().Hyperlink() {
		t.Fatalf("cursor cell mismatch")
	}
	d.Screen.Resize(screen.Resize{Cols: 2, Rows: 1})
	if d.Screen.Cursor.Cell().Hyperlink() {
		t.Fatalf("cell should remain unlinked after resize")
	}
}

// zig: terminal/snapshot/screen.zig: SCREEN encoding preserves a compressed suffix page
func TestScreenEncodingPreservesACompressedSuffixPage(t *testing.T) {
	s := screen.New(screen.Options{Cols: 8, Rows: 2, MaxScrollbackBytes: zeroIntPtr()})
	top := s.Pages.TopLeft(point.Active)
	_, c := top.RowAndCell()
	*c = page.NewCell('A')

	// The list only compresses history. This models a change of that.
	node := top.Node
	if !node.CompressForTest() {
		t.Fatal("the page was not compressed")
	}

	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	if err := encodeScreen(s, screen.Primary, &rw); err != nil {
		t.Fatal(err)
	}
	// Encoding reads a copy and does not change the page.
	if !node.Compressed() {
		t.Fatal("encoding decompressed the page")
	}

	src := bytes.NewReader(dst.Bytes())
	hdr, err := nextHeader(src)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeScreen(src, hdr, screen.Options{Cols: 8, Rows: 2, MaxScrollbackBytes: zeroIntPtr()})
	if err != nil {
		t.Fatal(err)
	}
	if _, c := decoded.Screen.Pages.TopLeft(point.Active).RowAndCell(); c.Codepoint() != 'A' {
		t.Fatalf("decoded cell = %#x, want 'A'", c.Codepoint())
	}
}
