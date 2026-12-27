package snapshot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/terminal"
)

// pageRecord is a PAGE record with a header changed by edit.
func pageRecord(t *testing.T, src *page.Page, edit func(*PageHeader)) []byte {
	t.Helper()
	var payload bytes.Buffer
	if err := encodePagePayload(src, &payload); err != nil {
		t.Fatal(err)
	}
	h, err := decodePageHeader(bytes.NewReader(payload.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	edit(&h)
	var head bytes.Buffer
	if err := h.encode(&head); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	writeRawRecord(&out, uint16(TagPage), append(head.Bytes(), payload.Bytes()[pageHeaderLen:]...))
	return out.Bytes()
}

func readPageRecord(b []byte) (*page.Page, error) {
	r := bytes.NewReader(b)
	hdr, err := nextHeader(r)
	if err != nil {
		return nil, err
	}
	var dec pageDecoder
	if err := dec.init(r, hdr); err != nil {
		return nil, err
	}
	p := page.New(dec.capacity())
	return p, dec.decode(p)
}

// A terminal is not restored with a page of another width, on the screen or in
// the history: it would fail when it is drawn.
func TestAPageOfOtherColumnsIsRefused(t *testing.T) {
	o := terminal.DefaultOptions(200, 2)
	o.MaxScrollbackBytes = nil
	tm, err := terminal.New(o)
	if err != nil {
		t.Fatal(err)
	}
	for range 1000 {
		if err := tm.PrintString("history\n"); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := Encode(&buf, tm, EncodeOptions{}); err != nil {
		t.Fatal(err)
	}
	pages := 0
	for at := EnvelopeLen; at < buf.Len(); {
		b := bytes.Clone(buf.Bytes())
		hdr, err := decodeRecordHeader(bytes.NewReader(b[at:]))
		if err != nil {
			t.Fatal(err)
		}
		payload := b[at+RecordHeaderLen:][:hdr.PayloadLen]
		if hdr.Tag == TagPage {
			pages++
			payload[0]++ // the columns
			var rec bytes.Buffer
			writeRawRecord(&rec, uint16(TagPage), payload)
			copy(b[at:], rec.Bytes())
			if _, err := Decode(bytes.NewReader(b), DecodeOptions{}); !errors.Is(err, ErrPageColumns) {
				t.Errorf("page %d: got %v, want ErrPageColumns", pages, err)
			}
		}
		at += RecordHeaderLen + len(payload)
	}
	if pages < 2 {
		t.Errorf("%d pages, want one with history", pages)
	}
}

// A header alone cannot claim much more memory than the payload can fill.
func TestAPageHeaderDoesNotClaimGigabytes(t *testing.T) {
	src := page.New(page.NewCapacity(4, 2))
	src.Size = page.Size{Cols: 4, Rows: 2}
	for _, c := range []struct {
		name string
		edit func(*PageHeader)
		err  error
	}{
		{"strings", func(h *PageHeader) { h.StringCapacityBytes = 0xFF000000 }, nil},
		{"graphemes", func(h *PageHeader) { h.GraphemeCapacityBytes = 0x10000000 }, nil},
		{"rows", func(h *PageHeader) { h.Rows = 0xFFFF; h.StringCapacityBytes = 1 << 24 }, io.ErrUnexpectedEOF},
	} {
		b := pageRecord(t, src, c.edit)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := readPageRecord(b)
		runtime.ReadMemStats(&after)
		if !errors.Is(err, c.err) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.err)
		}
		if n := after.TotalAlloc - before.TotalAlloc; n > 32<<20 {
			t.Errorf("%s: allocated %d MiB for %d bytes", c.name, n>>20, len(b))
		}
	}
}

// What a large page really has is all restored, though its capacity is limited.
func TestALargePageLosesNothing(t *testing.T) {
	const cols, rows = 80, 40
	c := page.NewCapacity(cols, rows)
	c.HyperlinkBytes = 65535 / hyperlinkItemSize * hyperlinkItemSize
	c.HyperlinkCells = cols * rows
	c.StringBytes = 64 << 20
	c.GraphemeBytes = 64 << 20
	src := page.New(c)
	src.Size = page.Size{Cols: cols, Rows: rows}
	for y := range rows {
		row := src.Row(y)
		for x := range cols {
			src.Cells(row)[x] = page.NewCell('a')
			for k := range 1 + (x+y)%9 {
				if err := src.AppendGrapheme(row, x, uint32(0x300+k)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	const links = 600
	for i := range links {
		// Lengths that do not fill the words of the bitmap.
		uri := fmt.Sprintf("http://%d/%s", i, strings.Repeat("u", 1100+i))
		id, err := src.InsertHyperlink(page.Hyperlink{Explicit: true, ID: fmt.Sprint(i), URI: uri})
		if err != nil {
			t.Fatal(err)
		}
		if err := src.SetHyperlink(src.Row(i/cols), i%cols, id); err != nil {
			t.Fatal(err)
		}
	}

	b := pageRecord(t, src, func(*PageHeader) {})
	got, err := readPageRecord(b)
	if err != nil {
		t.Fatal(err)
	}
	if c := got.Capacity(); c.StringBytes >= 64<<20 || c.GraphemeBytes >= 64<<20 {
		t.Errorf("not limited: %+v", c)
	}
	if err := got.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}
	// The capacities differ, the rest of the payload does not.
	var a, z bytes.Buffer
	if err := errors.Join(encodePagePayload(src, &a), encodePagePayload(got, &z)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes()[pageHeaderLen:], z.Bytes()[pageHeaderLen:]) {
		t.Error("the restored page differs")
	}
}

// A screen that is not shown has no open hyperlink, as after a switch, whatever
// the snapshot says: switching to it relies on that.
func TestAHiddenScreenHasNoOpenHyperlink(t *testing.T) {
	tm, err := terminal.New(terminal.DefaultOptions(8, 2))
	if err != nil {
		t.Fatal(err)
	}
	tm.SwitchScreen(screen.Alternate)
	hidden := tm.Screens.Get(screen.Primary)
	if err := hidden.StartHyperlink("http://a", "", false); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Encode(&buf, tm, EncodeOptions{}); err != nil {
		t.Fatal(err)
	}
	d, err := Decode(&buf, DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if id := d.Terminal.Screens.Get(screen.Primary).Cursor.HyperlinkID; id != 0 {
		t.Errorf("hyperlink %d", id)
	}
	d.Terminal.SwitchScreen(screen.Primary)
}

// A region of one row, which programs cannot set, becomes the whole screen.
func TestARegionOfOneRowIsNotRestored(t *testing.T) {
	tm, err := terminal.New(terminal.DefaultOptions(8, 4))
	if err != nil {
		t.Fatal(err)
	}
	tm.Region.Top, tm.Region.Bottom = 2, 2
	var buf bytes.Buffer
	if err := Encode(&buf, tm, EncodeOptions{}); err != nil {
		t.Fatal(err)
	}
	d, err := Decode(&buf, DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r := d.Terminal.Region; r.Top != 0 || r.Bottom != 3 {
		t.Errorf("rows %d to %d", r.Top, r.Bottom)
	}
	for range 6 {
		d.Terminal.Linefeed()
	}
}

// The references of a style are counted to 65535. A page with more cells of it
// is restored, and the style stays when the cells go.
func TestAPageHasMoreCellsOfAStyleThanAreCounted(t *testing.T) {
	const cols, rows = 1000, 70
	src := page.New(page.NewCapacity(cols, rows))
	src.Size = page.Size{Cols: cols, Rows: rows}
	bold := page.Style{Flags: page.Bold}
	id, err := src.Styles.Add(bold)
	if err != nil {
		t.Fatal(err)
	}
	for y := range rows {
		row := src.Row(y)
		for x := range cols {
			c := page.NewCell('a')
			c.SetStyleID(id)
			src.Cells(row)[x] = c
		}
		row.SetStyled(true)
		src.Styles.UseMultiple(id, cols)
	}
	got, err := readPageRecord(pageRecord(t, src, func(*PageHeader) {}))
	if err != nil {
		t.Fatal(err)
	}
	if err := got.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}
	var a, z bytes.Buffer
	if err := errors.Join(encodePagePayload(src, &a), encodePagePayload(got, &z)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), z.Bytes()) {
		t.Error("the restored page differs")
	}
	for id = range got.Styles.All {
		break
	}
	for y := range rows {
		got.ClearCells(got.Row(y), 0, cols, 0)
	}
	if err := got.VerifyIntegrity(); err != nil {
		t.Fatal(err)
	}
	if s := *got.Styles.Get(id); s != bold {
		t.Errorf("style = %+v", s)
	}
}

// The pixels that an image being loaded says it has are not allocated before
// they are there.
func TestAnUnfinishedImageDoesNotClaimGigabytes(t *testing.T) {
	b := make([]byte, 38, 142) // no display and no frame
	b = binary.LittleEndian.AppendUint32(b, 0xF0000000)
	b = append(b, make([]byte, 100)...)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err := decodeKittyLoading(bytes.NewReader(b), graphics.NewStorage())
	runtime.ReadMemStats(&after)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("got %v", err)
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > 1<<20 {
		t.Errorf("allocated %d MiB", n>>20)
	}
}
