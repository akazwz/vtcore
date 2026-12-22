// Ported from Ghostty src/terminal/snapshot/terminal.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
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
	"github.com/akazwz/vtcore/internal/color"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/mouse"
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/tabstops"
	"github.com/akazwz/vtcore/internal/terminal"
)

func testTerminalHeader() TerminalHeader {
	cur := mode.Set(1 << mode.DisableKeyboard)
	saved := mode.Set(1 << mode.InBandSizeReports)
	def := cur | mode.Set(1<<mode.InBandSizeReports)

	return TerminalHeader{
		Columns:               0x0102,
		Rows:                  0x0304,
		WidthPx:               0x05060708,
		HeightPx:              0x090a0b0c,
		ScrollingRegionTop:    1,
		ScrollingRegionBottom: 2,
		ScrollingRegionLeft:   3,
		ScrollingRegionRight:  4,
		StatusDisplay:         ansi.StatusDisplayStatusLine,
		ActiveScreenKey:       screen.Alternate,
		ScreenCount:           2,
		PreviousCodepoint:     'A',
		HasPreviousCP:         true,
		CursorIsDefault:       true,
		CursorDefaultStyle:    screen.CursorBlockHollow,
		CursorDefaultBlink:    boolPtr(true),
		ShellRedraw:           osc.RedrawLast,
		ModifyOtherKeys2:      true,
		MouseEvent:            mouse.EventAny,
		MouseFormat:           mouse.FormatSGRPixels,
		MouseShiftCapture:     boolPtr(false),
		MouseShape:            mouse.ZoomOut,
		PasswordInput:         true,
		CurrentModes:          cur,
		SavedModes:            saved,
		DefaultModes:          def,
		Background: color.DynamicRGB{
			HasDefault: true,
			Default:    color.RGB{R: 1, G: 2, B: 3},
		},
		Foreground: color.DynamicRGB{
			HasOverride: true,
			Override:    color.RGB{R: 4, G: 5, B: 6},
		},
		CursorColor: color.DynamicRGB{
			HasDefault:  true,
			Default:     color.RGB{R: 7, G: 8, B: 9},
			HasOverride: true,
			Override:    color.RGB{R: 10, G: 11, B: 12},
		},
		MaxScrollbackBytes: nil,
		MaxScrollbackRows:  u64Ptr(0x0102030405060708),
	}
}

func equalTerminalHeaders(a, b TerminalHeader) bool {
	eqBoolPtr := func(x, y *bool) bool {
		if x == nil || y == nil {
			return x == y
		}
		return *x == *y
	}
	eqU64Ptr := func(x, y *uint64) bool {
		if x == nil || y == nil {
			return x == y
		}
		return *x == *y
	}
	if !eqBoolPtr(a.CursorDefaultBlink, b.CursorDefaultBlink) ||
		!eqBoolPtr(a.MouseShiftCapture, b.MouseShiftCapture) ||
		!eqU64Ptr(a.MaxScrollbackBytes, b.MaxScrollbackBytes) ||
		!eqU64Ptr(a.MaxScrollbackRows, b.MaxScrollbackRows) {
		return false
	}
	a.CursorDefaultBlink, b.CursorDefaultBlink = nil, nil
	a.MouseShiftCapture, b.MouseShiftCapture = nil, nil
	a.MaxScrollbackBytes, b.MaxScrollbackBytes = nil, nil
	a.MaxScrollbackRows, b.MaxScrollbackRows = nil, nil
	return a == b
}

// zig: terminal/snapshot/terminal.zig: TERMINAL mode bit layout
func TestTerminalModeBitLayout(t *testing.T) {
	if uint64(1)<<mode.DisableKeyboard != 1<<0 {
		t.Fatalf("DisableKeyboard bit mismatch")
	}
	if uint64(1)<<mode.ReportVisibility != 1<<40 {
		t.Fatalf("ReportVisibility bit mismatch")
	}
	if uint64(1)<<mode.InBandSizeReports != 1<<41 {
		t.Fatalf("InBandSizeReports bit mismatch")
	}
	if uint64(1)<<mode.KittyPasteEvents != 1<<42 {
		t.Fatalf("KittyPasteEvents bit mismatch")
	}
	if uint64(1)<<mode.Win32Input != 1<<43 || terminalModeMask != 1<<44-1 {
		t.Fatalf("Win32Input bit mismatch")
	}
}

// zig: terminal/snapshot/terminal.zig: TERMINAL header golden encoding and decoding
func TestTerminalHeaderGoldenEncodingAndDecoding(t *testing.T) {
	fixture := mustLoadFixture(t, "terminal-header-v1.hex")
	h := testTerminalHeader()

	var buf bytes.Buffer
	if err := h.encode(&buf); err != nil {
		t.Fatal(err)
	}
	expectFixtureEqual(t, fixtureBytes, "terminal-header-v1.hex", fixture, buf.Bytes())
	if len(fixture) != terminalHeaderLen {
		t.Fatalf("fixture len = %d, want %d", len(fixture), terminalHeaderLen)
	}

	got, err := decodeTerminalHeader(&oneByteReader{r: bytes.NewReader(fixture)})
	if err != nil {
		t.Fatal(err)
	}
	if !equalTerminalHeaders(got, h) {
		t.Fatalf("decoded header mismatch:\ngot  %+v\nwant %+v", got, h)
	}

	for l := range terminalHeaderLen {
		_, err := decodeTerminalHeader(bytes.NewReader(fixture[:l]))
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("len=%d: got %v, want ErrUnexpectedEOF", l, err)
		}
	}
}

// zig: terminal/snapshot/terminal.zig: TERMINAL header encoding rejects noncanonical values
func TestTerminalHeaderEncodingRejectsNoncanonicalValues(t *testing.T) {
	h := testTerminalHeader()
	h.Columns = 0
	var buf bytes.Buffer
	if err := h.encode(&buf); !errors.Is(err, ErrInvalidDimensions) || buf.Len() != 0 {
		t.Fatalf("zero cols: err=%v len=%d", err, buf.Len())
	}

	h = testTerminalHeader()
	h.MaxScrollbackBytes = u64Ptr(math.MaxUint64)
	buf.Reset()
	if err := h.encode(&buf); !errors.Is(err, ErrInvalidScrollbackLimit) || buf.Len() != 0 {
		t.Fatalf("max u64 limit: err=%v len=%d", err, buf.Len())
	}
}

// zig: terminal/snapshot/terminal.zig: TERMINAL header decoding rejects structural values
func TestTerminalHeaderDecodingRejectsStructuralValues(t *testing.T) {
	fixture := mustLoadFixture(t, "terminal-header-v1.hex")

	invDim := append([]byte(nil), fixture...)
	invDim[0], invDim[1] = 0, 0
	if _, err := decodeTerminalHeader(bytes.NewReader(invDim)); !errors.Is(err, ErrInvalidDimensions) {
		t.Fatalf("zero dim: got %v", err)
	}

	invScreens := append([]byte(nil), fixture...)
	invScreens[23] = 3
	if _, err := decodeTerminalHeader(bytes.NewReader(invScreens)); !errors.Is(err, ErrInvalidScreenCount) {
		t.Fatalf("screen count 3: got %v", err)
	}
}

// zig: terminal/snapshot/terminal.zig: TERMINAL header decoding normalizes semantic values
func TestTerminalHeaderDecodingNormalizesSemanticValues(t *testing.T) {
	orig := mustLoadFixture(t, "terminal-header-v1.hex")
	th := testTerminalHeader()
	fx := append([]byte(nil), orig...)

	fx[20] = 2
	fx[21] = 2
	fx[22] = 0
	fx[29] = 2
	fx[30] = 4
	fx[31] = 3
	fx[32] = 3
	fx[33] = 2
	fx[34] = 5
	fx[35] = 5
	fx[36] = 3
	fx[37] = 34
	fx[38] = 2
	fx[44] = 4 // Reserved mode bits
	fx[63] = 2 // Unknown bg default presence
	fx[68] = 1 // Nonzero absent bg override byte
	fx[72] = 0xAA
	fx[14], fx[15] = 0x04, 0x03                             // Invalid vertical scrolling region
	fx[25], fx[26], fx[27], fx[28] = 0x00, 0xD8, 0x00, 0x00 // Surrogate previous cp

	d, err := decodeTerminalHeader(bytes.NewReader(fx))
	if err != nil {
		t.Fatal(err)
	}
	if d.StatusDisplay != ansi.StatusDisplayMain || d.ActiveScreenKey != screen.Primary ||
		d.ScrollingRegionTop != 0 || d.ScrollingRegionBottom != th.Rows-1 ||
		d.ScrollingRegionLeft != th.ScrollingRegionLeft || d.ScrollingRegionRight != th.ScrollingRegionRight ||
		d.HasPreviousCP || !d.CursorIsDefault || d.CursorDefaultStyle != screen.CursorBlock ||
		d.CursorDefaultBlink != nil || d.ShellRedraw != osc.RedrawTrue || d.ModifyOtherKeys2 ||
		d.MouseEvent != mouse.EventNone || d.MouseFormat != mouse.FormatX10 ||
		d.MouseShiftCapture != nil || d.MouseShape != mouse.Text || d.PasswordInput ||
		!d.CurrentModes.Has(mode.DisableKeyboard) ||
		d.Background != (color.DynamicRGB{}) ||
		d.Foreground.HasDefault || !d.Foreground.HasOverride ||
		d.Foreground.Override != (color.RGB{R: 4, G: 5, B: 6}) {
		t.Fatalf("normalized header mismatch: %+v", d)
	}

	// Horizontal scrolling axis normalized independently.
	invHoriz := append([]byte(nil), orig...)
	invHoriz[18], invHoriz[19] = 0x02, 0x01
	hd, err := decodeTerminalHeader(bytes.NewReader(invHoriz))
	if err != nil {
		t.Fatal(err)
	}
	if hd.ScrollingRegionTop != th.ScrollingRegionTop || hd.ScrollingRegionBottom != th.ScrollingRegionBottom ||
		hd.ScrollingRegionLeft != 0 || hd.ScrollingRegionRight != th.Columns-1 {
		t.Fatalf("horizontal normalization mismatch: %+v", hd)
	}

	// Alternate cannot be active when screen_count == 1.
	missingAlt := append([]byte(nil), orig...)
	missingAlt[23] = 1
	ad, err := decodeTerminalHeader(bytes.NewReader(missingAlt))
	if err != nil {
		t.Fatal(err)
	}
	if ad.ActiveScreenKey != screen.Primary {
		t.Fatalf("active screen key = %v, want Primary", ad.ActiveScreenKey)
	}

	largestFinite := uint64(math.MaxUint64 - 1)
	if got := nativeScrollbackLimit(&largestFinite); got == nil || *got != math.MaxInt-1 {
		t.Fatalf("largest finite limit = %v, want %d", got, math.MaxInt-1)
	}
}

// zig: terminal/snapshot/terminal.zig: TERMINAL payload round trip
func TestTerminalPayloadRoundTrip(t *testing.T) {
	th := testTerminalHeader()
	ts := tabstops.New(int(th.Columns), 0)
	ts.Set(0)
	ts.Set(8)
	ts.Set(int(th.Columns) - 1)

	pal := color.NewDynamicPalette(color.Default)
	pal.Set(0, color.RGB{R: 1, G: 2, B: 3})
	pal.Set(255, color.RGB{R: 4, G: 5, B: 6})

	var buf bytes.Buffer
	if err := encodeTerminalPayload(th, ts, pal, "file:///tmp/example", "snapshot title", &buf); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	tabstopLen := (int(th.Columns) + 7) / 8
	if b[terminalHeaderLen] != 0x01 || b[terminalHeaderLen+1] != 0x01 || b[terminalHeaderLen+tabstopLen-1] != 0x02 {
		t.Fatalf("tabstop bytes mismatch")
	}
	palMaskOff := terminalHeaderLen + tabstopLen + 256*3
	if b[palMaskOff] != 0x01 || b[palMaskOff+31] != 0x80 {
		t.Fatalf("palette mask bytes mismatch")
	}

	decoded, err := decodeTerminalPayload(&oneByteReader{r: bytes.NewReader(b)})
	if err != nil {
		t.Fatal(err)
	}
	if !equalTerminalHeaders(decoded.header, th) {
		t.Fatalf("header mismatch")
	}
	for col := range int(th.Columns) {
		if decoded.tabstops.Get(col) != ts.Get(col) {
			t.Fatalf("tabstop col %d mismatch", col)
		}
	}
	if *decoded.palette.Original() != *pal.Original() || decoded.palette.Current != pal.Current || decoded.palette.Mask() != pal.Mask() {
		t.Fatalf("palette mismatch")
	}
	if decoded.pwd != "file:///tmp/example" || decoded.title != "snapshot title" {
		t.Fatalf("strings mismatch: %q %q", decoded.pwd, decoded.title)
	}
}

// zig: terminal/snapshot/terminal.zig: TERMINAL payload rejects noncanonical state
func TestTerminalPayloadRejectsNoncanonicalState(t *testing.T) {
	th := testTerminalHeader()
	ts := tabstops.New(int(th.Columns)-1, 0)
	pal := color.NewDynamicPalette(color.Default)

	var buf bytes.Buffer
	if err := encodeTerminalPayload(th, ts, pal, "", "", &buf); !errors.Is(err, ErrInvalidTabStops) || buf.Len() != 0 {
		t.Fatalf("tabstops mismatch: err=%v len=%d", err, buf.Len())
	}

	ts = tabstops.New(int(th.Columns), 0)
	pal.Current[7] = color.RGB{R: 1, G: 2, B: 3}
	if err := encodeTerminalPayload(th, ts, pal, "", "", &buf); !errors.Is(err, ErrInvalidPalette) || buf.Len() != 0 {
		t.Fatalf("palette mismatch: err=%v len=%d", err, buf.Len())
	}
}

// zig: terminal/snapshot/terminal.zig: TERMINAL payload ignores tab-stop padding
func TestTerminalPayloadIgnoresTabStopPadding(t *testing.T) {
	th := testTerminalHeader()
	ts := tabstops.New(int(th.Columns), 0)
	pal := color.NewDynamicPalette(color.Default)
	pal.Set(1, color.RGB{R: 1, G: 2, B: 3})

	var buf bytes.Buffer
	if err := encodeTerminalPayload(th, ts, pal, "pwd", "title", &buf); err != nil {
		t.Fatal(err)
	}
	raw := append([]byte(nil), buf.Bytes()...)
	tabstopLen := (int(th.Columns) + 7) / 8
	raw[terminalHeaderLen+tabstopLen-1] |= 1 << 7

	d, err := decodeTerminalPayload(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	for col := range int(th.Columns) {
		if d.tabstops.Get(col) != ts.Get(col) {
			t.Fatalf("tabstop col %d mismatch", col)
		}
	}
}

// zig: terminal/snapshot/terminal.zig: TERMINAL record encodes native terminal state
func TestTerminalRecordEncodesNativeTerminalState(t *testing.T) {
	maxB, maxL := 12_345, 67
	tm, err := terminal.New(terminal.Options{
		Cols:               10,
		Rows:               3,
		MaxScrollbackBytes: &maxB,
		MaxScrollbackLines: &maxL,
	})
	if err != nil {
		t.Fatal(err)
	}
	tm.WidthPx = 800
	tm.HeightPx = 600
	tm.Region = point.Region{Top: 1, Bottom: 2, Left: 2, Right: 8}
	tm.StatusDisplay = ansi.StatusDisplayStatusLine
	tm.PreviousChar = 'X'
	tm.Cursor = terminal.Cursor{
		IsDefault:    false,
		DefaultShape: screen.CursorUnderline,
		DefaultBlink: true,
	}
	tm.Flags.ShellRedrawsPrompt = osc.RedrawLast
	tm.Flags.ModifyOtherKeys2 = true
	tm.Flags.MouseEvent = mouse.EventButton
	tm.Flags.MouseFormat = mouse.FormatSGR
	tm.Flags.MouseShiftCapture = terminal.ShiftCaptureTrue
	tm.Flags.PasswordInput = true
	tm.MouseShape = mouse.Pointer
	tm.Modes.Values |= 1 << mode.DisableKeyboard
	tm.Modes.Saved |= 1 << mode.InBandSizeReports
	tm.Modes.Default |= 1 << mode.BracketedPaste
	tm.Colors.Background = color.DynamicRGB{
		HasDefault:  true,
		Default:     color.RGB{R: 1, G: 2, B: 3},
		HasOverride: true,
		Override:    color.RGB{R: 4, G: 5, B: 6},
	}
	tm.Colors.Palette.Set(7, color.RGB{R: 7, G: 8, B: 9})
	tm.Tabstops.Reset(0)
	tm.Tabstops.Set(1)
	tm.Tabstops.Set(9)
	tm.Pwd = "file:///tmp/native"
	tm.Title = "native title"

	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	if err := encodeTerminal(tm, &rw); err != nil {
		t.Fatal(err)
	}

	r := bytes.NewReader(dst.Bytes())
	hdr, err := nextHeader(r)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := decodeTerminal(r, hdr)
	if err != nil {
		t.Fatal(err)
	}

	if rs.Cols != 10 || rs.Rows != 3 || rs.WidthPx != 800 || rs.HeightPx != 600 ||
		rs.Region != tm.Region || rs.StatusDisplay != tm.StatusDisplay ||
		rs.Screens.ActiveKey() != screen.Primary || rs.Screens.Get(screen.Alternate) != nil ||
		rs.PreviousChar != 'X' || rs.Cursor != tm.Cursor ||
		rs.Flags.ShellRedrawsPrompt != tm.Flags.ShellRedrawsPrompt ||
		rs.Flags.ModifyOtherKeys2 != tm.Flags.ModifyOtherKeys2 ||
		rs.Flags.MouseEvent != tm.Flags.MouseEvent ||
		rs.Flags.MouseFormat != tm.Flags.MouseFormat ||
		rs.Flags.MouseShiftCapture != tm.Flags.MouseShiftCapture ||
		rs.Flags.PasswordInput != tm.Flags.PasswordInput ||
		rs.MouseShape != tm.MouseShape ||
		rs.Modes != tm.Modes ||
		rs.Colors.Background != tm.Colors.Background ||
		*rs.Colors.Palette.Original() != *tm.Colors.Palette.Original() ||
		rs.Colors.Palette.Current != tm.Colors.Palette.Current ||
		rs.Colors.Palette.Mask() != tm.Colors.Palette.Mask() ||
		!rs.Tabstops.Get(1) || !rs.Tabstops.Get(9) ||
		rs.Pwd != "file:///tmp/native" || rs.Title != "native title" {
		t.Fatalf("restored terminal mismatch")
	}
	gotB, gotL := rs.Screens.Active().Pages.Limits()
	if gotB != 12_345 || gotL != 67 {
		t.Fatalf("limits = (%d, %d), want (12345, 67)", gotB, gotL)
	}
}

// zig: terminal/snapshot/terminal.zig: TERMINAL record declares an initialized alternate screen
func TestTerminalRecordDeclaresInitializedAlternateScreen(t *testing.T) {
	tm, err := terminal.New(terminal.Options{Cols: 10, Rows: 3})
	if err != nil {
		t.Fatal(err)
	}
	tm.SwitchScreen(screen.Alternate)

	var dst bytes.Buffer
	rw := newRecordWriter(&dst)
	if err := encodeTerminal(tm, &rw); err != nil {
		t.Fatal(err)
	}

	r := bytes.NewReader(dst.Bytes())
	hdr, err := nextHeader(r)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := decodeTerminal(r, hdr)
	if err != nil {
		t.Fatal(err)
	}

	prim := rs.Screens.Get(screen.Primary)
	alt := rs.Screens.Get(screen.Alternate)
	if rs.Screens.ActiveKey() != screen.Alternate || rs.Screens.Active() != alt || prim == alt ||
		alt.Pages.Cols() != 10 || alt.Pages.Rows() != 3 {
		t.Fatalf("alternate screen mismatch")
	}
	altB, _ := alt.Pages.Limits()
	if altB != 0 {
		t.Fatalf("alternate max bytes = %d, want 0", altB)
	}
}

// zig: terminal/snapshot/terminal.zig: TERMINAL payload failure emits no incomplete record
func TestTerminalPayloadFailureEmitsNoIncompleteRecord(t *testing.T) {
	tm, err := terminal.New(terminal.Options{Cols: 10, Rows: 3})
	if err != nil {
		t.Fatal(err)
	}
	var dst bytes.Buffer
	dst.WriteString("prefix")
	rw := newRecordWriter(&dst)

	tm.Colors.Palette.Current[7] = color.RGB{R: 1, G: 2, B: 3}
	if err := encodeTerminal(tm, &rw); !errors.Is(err, ErrInvalidPalette) {
		t.Fatalf("got %v, want ErrInvalidPalette", err)
	}
	if dst.String() != "prefix" {
		t.Fatalf("dst = %q, want %q", dst.String(), "prefix")
	}
}

// zig: terminal/snapshot/terminal.zig: TERMINAL record decoding rejects malformed input transactionally
func TestTerminalRecordDecodingRejectsMalformedInputTransactionally(t *testing.T) {
	var wrongBuf bytes.Buffer
	wrw := newRecordWriter(&wrongBuf)
	_ = wrw.begin(TagScreen)
	_ = wrw.finish()
	wr := bytes.NewReader(wrongBuf.Bytes())
	whdr, _ := nextHeader(wr)
	if _, err := decodeTerminal(wr, whdr); !errors.Is(err, ErrUnexpectedRecordTag) {
		t.Fatalf("wrong tag: got %v", err)
	}

	tm, err := terminal.New(terminal.Options{Cols: 10, Rows: 3})
	if err != nil {
		t.Fatal(err)
	}
	tm.Pwd = "pwd"
	tm.Title = "title"

	var enc bytes.Buffer
	rw := newRecordWriter(&enc)
	if err := encodeTerminal(tm, &rw); err != nil {
		t.Fatal(err)
	}

	for l := range enc.Len() {
		r := bytes.NewReader(enc.Bytes()[:l])
		hdr, err := nextHeader(r)
		if err != nil {
			continue
		}
		if _, err := decodeTerminal(r, hdr); err == nil {
			t.Fatalf("len=%d unexpectedly succeeded", l)
		}
	}
}

func u64Ptr(v uint64) *uint64 { return &v }
