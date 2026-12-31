package oracle

/*
#cgo CFLAGS: -I${SRCDIR}/../.local/libghostty-vt/include -DGHOSTTY_STATIC
#cgo LDFLAGS: ${SRCDIR}/../.local/libghostty-vt/lib/libghostty-vt.a

#include <ghostty/vt.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
    uint8_t* ptr;
    size_t len;
    size_t cap;
} OracleBuf;

static void oracle_write_pty(GhosttyTerminal term, void* userdata, const uint8_t* data, size_t len) {
    (void)term;
    OracleBuf* buf = (OracleBuf*)userdata;
    if (!buf || len == 0) return;
    if (buf->len + len > buf->cap) {
        size_t new_cap = buf->cap == 0 ? 256 : buf->cap * 2;
        while (new_cap < buf->len + len) new_cap *= 2;
        uint8_t* next = (uint8_t*)realloc(buf->ptr, new_cap);
        if (!next) return;
        buf->ptr = next;
        buf->cap = new_cap;
    }
    memcpy(buf->ptr + buf->len, data, len);
    buf->len += len;
}

static GhosttyResult oracle_terminal_setup(GhosttyTerminal term, OracleBuf* buf, size_t cont_max, bool disable_kitty) {
    GhosttyResult r;
    r = ghostty_terminal_set(term, GHOSTTY_TERMINAL_OPT_USERDATA, buf);
    if (r != GHOSTTY_SUCCESS) return r;
    r = ghostty_terminal_set(term, GHOSTTY_TERMINAL_OPT_WRITE_PTY, (const void*)oracle_write_pty);
    if (r != GHOSTTY_SUCCESS) return r;
    r = ghostty_terminal_set(term, GHOSTTY_TERMINAL_OPT_CONTINUATION_MAX_BYTES, &cont_max);
    if (r != GHOSTTY_SUCCESS) return r;
    if (disable_kitty) {
        uint64_t zero = 0;
        r = ghostty_terminal_set(term, GHOSTTY_TERMINAL_OPT_KITTY_IMAGE_STORAGE_LIMIT, &zero);
    }
    return r;
}

static GhosttyResult oracle_get_mode(GhosttyTerminal term, uint16_t num, bool ansi, bool* out) {
    GhosttyTerminalModeConfig cfg;
    cfg.mode = ghostty_mode_new(num, ansi);
    cfg.value = false;
    GhosttyResult r = ghostty_terminal_get(term, GHOSTTY_TERMINAL_DATA_MODE, &cfg);
    if (r == GHOSTTY_SUCCESS) *out = cfg.value;
    return r;
}

static GhosttyResult oracle_get_render_cursor(GhosttyRenderState st, GhosttyRenderStateCursor* out) {
    memset(out, 0, sizeof(*out));
    out->size = sizeof(*out);
    return ghostty_render_state_get(st, GHOSTTY_RENDER_STATE_DATA_CURSOR, out);
}

static GhosttyResult oracle_snapshot_encode(GhosttyTerminal term, uint8_t** out_ptr, size_t* out_len) {
    return ghostty_snapshot_encode_alloc(term, NULL, out_ptr, out_len);
}

static GhosttyResult oracle_snapshot_decode(const uint8_t* data, size_t len, size_t max_cont, GhosttyTerminal* out_term) {
    GhosttySnapshotDecoder dec = NULL;
    GhosttyResult r = ghostty_snapshot_decoder_new_buf(NULL, &dec, data, len);
    if (r != GHOSTTY_SUCCESS) return r;
    r = ghostty_snapshot_decoder_set(dec, GHOSTTY_SNAPSHOT_DECODER_OPT_MAX_CONTINUATION_BYTES, &max_cont);
    if (r != GHOSTTY_SUCCESS) {
        ghostty_snapshot_decoder_free(dec);
        return r;
    }
    bool retain = true;
    r = ghostty_snapshot_decoder_set(dec, GHOSTTY_SNAPSHOT_DECODER_OPT_RETAIN_CONTINUATION, &retain);
    if (r != GHOSTTY_SUCCESS) {
        ghostty_snapshot_decoder_free(dec);
        return r;
    }
    r = ghostty_snapshot_decoder_decode(dec, out_term);
    ghostty_snapshot_decoder_free(dec);
    return r;
}

static GhosttyResult oracle_cell_utf8(GhosttyRenderStateRowCells cells, uint8_t* ptr, size_t cap, size_t* out_len) {
    GhosttyBuffer buf;
    buf.ptr = ptr;
    buf.cap = cap;
    buf.len = 0;
    GhosttyResult r = ghostty_render_state_row_cells_get(cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_GRAPHEMES_UTF8, &buf);
    *out_len = buf.len;
    return r;
}

static GhosttyResult oracle_format_plain(GhosttyTerminal term, uint8_t** out_ptr, size_t* out_len) {
    GhosttyFormatter fmt = NULL;
    GhosttyResult r = ghostty_formatter_terminal_new(NULL, &fmt, term);
    if (r != GHOSTTY_SUCCESS) return r;
    bool unwrap = true;
    r = ghostty_formatter_set(fmt, GHOSTTY_FORMATTER_OPT_UNWRAP, &unwrap);
    if (r != GHOSTTY_SUCCESS) {
        ghostty_formatter_free(fmt);
        return r;
    }
    r = ghostty_formatter_format_alloc(fmt, NULL, out_ptr, out_len);
    ghostty_formatter_free(fmt);
    return r;
}
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/akazwz/vtcore"
)

// Ghostty wraps an official libghostty-vt terminal instance for differential testing.
type Ghostty struct {
	term C.GhosttyTerminal
	rs   C.GhosttyRenderState
	buf  *C.OracleBuf
}

func NewGhostty(cols, rows int) (*Ghostty, error) {
	var term C.GhosttyTerminal
	if r := C.ghostty_terminal_new(nil, &term, C.uint16_t(cols), C.uint16_t(rows)); r != C.GHOSTTY_SUCCESS {
		return nil, fmt.Errorf("ghostty_terminal_new: %d", r)
	}
	return wrapGhostty(term, true)
}

func wrapGhostty(term C.GhosttyTerminal, disableKitty bool) (*Ghostty, error) {
	buf := (*C.OracleBuf)(C.calloc(1, C.sizeof_OracleBuf))
	if r := C.oracle_terminal_setup(term, buf, 64*1024, C.bool(disableKitty)); r != C.GHOSTTY_SUCCESS {
		C.free(unsafe.Pointer(buf))
		C.ghostty_terminal_free(term)
		return nil, fmt.Errorf("oracle_terminal_setup: %d", r)
	}
	var rs C.GhosttyRenderState
	if r := C.ghostty_render_state_new(nil, &rs); r != C.GHOSTTY_SUCCESS {
		C.free(unsafe.Pointer(buf))
		C.ghostty_terminal_free(term)
		return nil, fmt.Errorf("ghostty_render_state_new: %d", r)
	}
	return &Ghostty{term: term, rs: rs, buf: buf}, nil
}

func (g *Ghostty) Close() {
	if g.rs != nil {
		C.ghostty_render_state_free(g.rs)
		g.rs = nil
	}
	if g.term != nil {
		C.ghostty_terminal_free(g.term)
		g.term = nil
	}
	if g.buf != nil {
		if g.buf.ptr != nil {
			C.free(unsafe.Pointer(g.buf.ptr))
		}
		C.free(unsafe.Pointer(g.buf))
		g.buf = nil
	}
}

func (g *Ghostty) Write(p []byte) {
	if len(p) == 0 {
		return
	}
	C.ghostty_terminal_vt_write(g.term, (*C.uint8_t)(unsafe.Pointer(&p[0])), C.size_t(len(p)))
}

func (g *Ghostty) Resize(cols, rows int) error {
	if r := C.ghostty_terminal_resize(g.term, C.uint16_t(cols), C.uint16_t(rows), 0, 0); r != C.GHOSTTY_SUCCESS {
		return fmt.Errorf("ghostty_terminal_resize: %d", r)
	}
	return nil
}

func (g *Ghostty) TakeReply() []byte {
	if g.buf == nil || g.buf.len == 0 {
		return nil
	}
	out := C.GoBytes(unsafe.Pointer(g.buf.ptr), C.int(g.buf.len))
	g.buf.len = 0
	return out
}

func (g *Ghostty) Title() string {
	var s C.GhosttyString
	if r := C.ghostty_terminal_get(g.term, C.GHOSTTY_TERMINAL_DATA_TITLE, unsafe.Pointer(&s)); r != C.GHOSTTY_SUCCESS || s.len == 0 {
		return ""
	}
	return C.GoStringN((*C.char)(unsafe.Pointer(s.ptr)), C.int(s.len))
}

func (g *Ghostty) AltScreen() bool {
	var sc C.GhosttyTerminalScreen
	if r := C.ghostty_terminal_get(g.term, C.GHOSTTY_TERMINAL_DATA_ACTIVE_SCREEN, unsafe.Pointer(&sc)); r != C.GHOSTTY_SUCCESS {
		return false
	}
	return sc == C.GHOSTTY_TERMINAL_SCREEN_ALTERNATE
}

func (g *Ghostty) Scrollbar() vtcore.Scrollbar {
	var sb C.GhosttyTerminalScrollbar
	if r := C.ghostty_terminal_get(g.term, C.GHOSTTY_TERMINAL_DATA_SCROLLBAR, unsafe.Pointer(&sb)); r != C.GHOSTTY_SUCCESS {
		return vtcore.Scrollbar{}
	}
	return vtcore.Scrollbar{
		Total:  int(sb.total),
		Offset: int(sb.offset),
		Len:    int(sb.len),
	}
}

func (g *Ghostty) Mode(num int, ansi bool) (bool, bool) {
	var val C.bool
	if r := C.oracle_get_mode(g.term, C.uint16_t(num), C.bool(ansi), &val); r != C.GHOSTTY_SUCCESS {
		return false, false
	}
	return bool(val), true
}

func (g *Ghostty) Cursor() (vtcore.Cursor, error) {
	var x, y C.uint16_t
	var pendingWrap, visible C.bool
	if r := C.ghostty_terminal_get(g.term, C.GHOSTTY_TERMINAL_DATA_CURSOR_X, unsafe.Pointer(&x)); r != C.GHOSTTY_SUCCESS {
		return vtcore.Cursor{}, fmt.Errorf("cursor_x: %d", r)
	}
	if r := C.ghostty_terminal_get(g.term, C.GHOSTTY_TERMINAL_DATA_CURSOR_Y, unsafe.Pointer(&y)); r != C.GHOSTTY_SUCCESS {
		return vtcore.Cursor{}, fmt.Errorf("cursor_y: %d", r)
	}
	if r := C.ghostty_terminal_get(g.term, C.GHOSTTY_TERMINAL_DATA_CURSOR_PENDING_WRAP, unsafe.Pointer(&pendingWrap)); r != C.GHOSTTY_SUCCESS {
		return vtcore.Cursor{}, fmt.Errorf("pending_wrap: %d", r)
	}
	if r := C.ghostty_terminal_get(g.term, C.GHOSTTY_TERMINAL_DATA_CURSOR_VISIBLE, unsafe.Pointer(&visible)); r != C.GHOSTTY_SUCCESS {
		return vtcore.Cursor{}, fmt.Errorf("visible: %d", r)
	}

	if r := C.ghostty_render_state_update(g.rs, g.term); r != C.GHOSTTY_SUCCESS {
		return vtcore.Cursor{}, fmt.Errorf("render_state_update: %d", r)
	}
	var rc C.GhosttyRenderStateCursor
	if r := C.oracle_get_render_cursor(g.rs, &rc); r != C.GHOSTTY_SUCCESS {
		return vtcore.Cursor{}, fmt.Errorf("render_cursor: %d", r)
	}

	shape := vtcore.CursorBlock
	switch rc.visual_style {
	case C.GHOSTTY_CURSOR_STYLE_BAR:
		shape = vtcore.CursorBar
	case C.GHOSTTY_CURSOR_STYLE_UNDERLINE:
		shape = vtcore.CursorUnderline
	}

	return vtcore.Cursor{
		X:           int(x),
		Y:           int(y),
		PendingWrap: bool(pendingWrap),
		Visible:     bool(visible),
		Blinking:    bool(rc.blinking),
		Shape:       shape,
	}, nil
}

// RowSnapshot captures one viewport row's cells and wrap flag for exact comparison.
type RowSnapshot struct {
	Wrapped bool
	Cells   []vtcore.Cell
}

func colorFromC(c C.GhosttyStyleColor) vtcore.Color {
	switch C.GhosttyStyleColorTag(c.tag) {
	case C.GHOSTTY_STYLE_COLOR_PALETTE:
		idx := *(*C.uint8_t)(unsafe.Pointer(&c.value))
		return vtcore.Color{Kind: vtcore.ColorPalette, Index: uint8(idx)}
	case C.GHOSTTY_STYLE_COLOR_RGB:
		rgb := *(*C.GhosttyColorRgb)(unsafe.Pointer(&c.value))
		return vtcore.Color{Kind: vtcore.ColorRGB, RGB: vtcore.RGB{R: uint8(rgb.r), G: uint8(rgb.g), B: uint8(rgb.b)}}
	default:
		return vtcore.Color{}
	}
}

func styleFromC(s C.GhosttyStyle) vtcore.Style {
	flags := s.flags
	ul := vtcore.Underline((flags & C.GHOSTTY_STYLE_UNDERLINE_MASK) >> C.GHOSTTY_STYLE_UNDERLINE_SHIFT)
	return vtcore.Style{
		Fg:             colorFromC(s.fg_color),
		Bg:             colorFromC(s.bg_color),
		Underline:      ul,
		UnderlineColor: colorFromC(s.underline_color),
		Bold:           flags&C.GHOSTTY_STYLE_FLAG_BOLD != 0,
		Italic:         flags&C.GHOSTTY_STYLE_FLAG_ITALIC != 0,
		Faint:          flags&C.GHOSTTY_STYLE_FLAG_FAINT != 0,
		Blink:          flags&C.GHOSTTY_STYLE_FLAG_BLINK != 0,
		Inverse:        flags&C.GHOSTTY_STYLE_FLAG_INVERSE != 0,
		Invisible:      flags&C.GHOSTTY_STYLE_FLAG_INVISIBLE != 0,
		Strikethrough:  flags&C.GHOSTTY_STYLE_FLAG_STRIKETHROUGH != 0,
		Overline:       flags&C.GHOSTTY_STYLE_FLAG_OVERLINE != 0,
	}
}

func (g *Ghostty) ViewportRows() ([]RowSnapshot, error) {
	// A state of its own each time: one that is updated can miss that a blank
	// row does not wrap anymore, see ClearRows in docs/port.md.
	C.ghostty_render_state_free(g.rs)
	g.rs = nil
	if r := C.ghostty_render_state_new(nil, &g.rs); r != C.GHOSTTY_SUCCESS {
		return nil, fmt.Errorf("render_state_new: %d", r)
	}
	if r := C.ghostty_render_state_update(g.rs, g.term); r != C.GHOSTTY_SUCCESS {
		return nil, fmt.Errorf("render_state_update: %d", r)
	}
	var it C.GhosttyRenderStateRowIterator
	if r := C.ghostty_render_state_row_iterator_new(nil, &it); r != C.GHOSTTY_SUCCESS {
		return nil, fmt.Errorf("row_iterator_new: %d", r)
	}
	defer C.ghostty_render_state_row_iterator_free(it)

	if r := C.ghostty_render_state_get(g.rs, C.GHOSTTY_RENDER_STATE_DATA_ROW_ITERATOR, unsafe.Pointer(&it)); r != C.GHOSTTY_SUCCESS {
		return nil, fmt.Errorf("get row_iterator: %d", r)
	}

	var cells C.GhosttyRenderStateRowCells
	if r := C.ghostty_render_state_row_cells_new(nil, &cells); r != C.GHOSTTY_SUCCESS {
		return nil, fmt.Errorf("row_cells_new: %d", r)
	}
	defer C.ghostty_render_state_row_cells_free(cells)

	var utf8Buf [256]byte
	var rows []RowSnapshot
	for bool(C.ghostty_render_state_row_iterator_next(it)) {
		var rawRow C.GhosttyRow
		if r := C.ghostty_render_state_row_get(it, C.GHOSTTY_RENDER_STATE_ROW_DATA_RAW, unsafe.Pointer(&rawRow)); r != C.GHOSTTY_SUCCESS {
			return nil, fmt.Errorf("row_get raw: %d", r)
		}
		var wrapped C.bool
		if r := C.ghostty_row_get(rawRow, C.GHOSTTY_ROW_DATA_WRAP, unsafe.Pointer(&wrapped)); r != C.GHOSTTY_SUCCESS {
			return nil, fmt.Errorf("row_get wrap: %d", r)
		}
		if r := C.ghostty_render_state_row_get(it, C.GHOSTTY_RENDER_STATE_ROW_DATA_CELLS, unsafe.Pointer(&cells)); r != C.GHOSTTY_SUCCESS {
			return nil, fmt.Errorf("row_get cells: %d", r)
		}

		var rowCells []vtcore.Cell
		for bool(C.ghostty_render_state_row_cells_next(cells)) {
			var rawCell C.GhosttyCell
			if r := C.ghostty_render_state_row_cells_get(cells, C.GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_RAW, unsafe.Pointer(&rawCell)); r != C.GHOSTTY_SUCCESS {
				return nil, fmt.Errorf("cells_get raw: %d", r)
			}
			var wide C.GhosttyCellWide
			if r := C.ghostty_cell_get(rawCell, C.GHOSTTY_CELL_DATA_WIDE, unsafe.Pointer(&wide)); r != C.GHOSTTY_SUCCESS {
				return nil, fmt.Errorf("cell_get wide: %d", r)
			}
			var st C.GhosttyStyle
			if r := C.ghostty_render_state_row_cells_get(cells, C.GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_STYLE, unsafe.Pointer(&st)); r != C.GHOSTTY_SUCCESS {
				return nil, fmt.Errorf("cells_get style: %d", r)
			}

			var out vtcore.Cell
			switch wide {
			case C.GHOSTTY_CELL_WIDE_NARROW:
				out.Width = 1
			case C.GHOSTTY_CELL_WIDE_WIDE:
				out.Width = 2
			}
			out.Style = styleFromC(st)

			// Handle bg-only cells (content_tag bg_color_palette / bg_color_rgb).
			var ctag C.GhosttyCellContentTag
			if r := C.ghostty_cell_get(rawCell, C.GHOSTTY_CELL_DATA_CONTENT_TAG, unsafe.Pointer(&ctag)); r == C.GHOSTTY_SUCCESS {
				switch ctag {
				case C.GHOSTTY_CELL_CONTENT_BG_COLOR_PALETTE:
					var idx C.GhosttyColorPaletteIndex
					if C.ghostty_cell_get(rawCell, C.GHOSTTY_CELL_DATA_COLOR_PALETTE, unsafe.Pointer(&idx)) == C.GHOSTTY_SUCCESS {
						out.Style.Bg = vtcore.Color{Kind: vtcore.ColorPalette, Index: uint8(idx)}
					}
				case C.GHOSTTY_CELL_CONTENT_BG_COLOR_RGB:
					var rgb C.GhosttyColorRgb
					if C.ghostty_cell_get(rawCell, C.GHOSTTY_CELL_DATA_COLOR_RGB, unsafe.Pointer(&rgb)) == C.GHOSTTY_SUCCESS {
						out.Style.Bg = vtcore.Color{Kind: vtcore.ColorRGB, RGB: vtcore.RGB{R: uint8(rgb.r), G: uint8(rgb.g), B: uint8(rgb.b)}}
					}
				}
			}

			var utf8Len C.size_t
			if r := C.oracle_cell_utf8(cells, (*C.uint8_t)(unsafe.Pointer(&utf8Buf[0])), C.size_t(len(utf8Buf)), &utf8Len); r == C.GHOSTTY_SUCCESS && utf8Len > 0 {
				out.Text = string(utf8Buf[:utf8Len])
			} else if r == C.GHOSTTY_OUT_OF_SPACE && utf8Len > 0 {
				big := make([]byte, utf8Len)
				if C.oracle_cell_utf8(cells, (*C.uint8_t)(unsafe.Pointer(&big[0])), C.size_t(len(big)), &utf8Len) == C.GHOSTTY_SUCCESS {
					out.Text = string(big[:utf8Len])
				}
			}

			rowCells = append(rowCells, out)
		}
		rows = append(rows, RowSnapshot{Wrapped: bool(wrapped), Cells: rowCells})
	}
	return rows, nil
}

func (g *Ghostty) PlainText() (string, error) {
	var ptr *C.uint8_t
	var length C.size_t
	if r := C.oracle_format_plain(g.term, &ptr, &length); r != C.GHOSTTY_SUCCESS {
		return "", fmt.Errorf("oracle_format_plain: %d", r)
	}
	if ptr == nil || length == 0 {
		return "", nil
	}
	defer C.free(unsafe.Pointer(ptr))
	return C.GoStringN((*C.char)(unsafe.Pointer(ptr)), C.int(length)), nil
}

func (g *Ghostty) EncodeSnapshot() ([]byte, error) {
	var ptr *C.uint8_t
	var length C.size_t
	if r := C.oracle_snapshot_encode(g.term, &ptr, &length); r != C.GHOSTTY_SUCCESS {
		return nil, fmt.Errorf("oracle_snapshot_encode: %d", r)
	}
	if ptr == nil {
		return nil, nil
	}
	defer C.free(unsafe.Pointer(ptr))
	return C.GoBytes(unsafe.Pointer(ptr), C.int(length)), nil
}

func DecodeGhosttySnapshot(data []byte) (*Ghostty, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty snapshot")
	}
	var term C.GhosttyTerminal
	if r := C.oracle_snapshot_decode((*C.uint8_t)(unsafe.Pointer(&data[0])), C.size_t(len(data)), 64*1024, &term); r != C.GHOSTTY_SUCCESS {
		return nil, fmt.Errorf("oracle_snapshot_decode: %d", r)
	}
	return wrapGhostty(term, false)
}
