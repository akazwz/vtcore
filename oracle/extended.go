package oracle

/*
#include <ghostty/vt.h>
#include <stdlib.h>
#include <string.h>

static GhosttyResult oracle_encode_key(
    GhosttyTerminal term,
    GhosttyKeyAction action,
    GhosttyKey key,
    GhosttyMods mods,
    GhosttyMods consumed,
    uint32_t unshifted_cp,
    const char* utf8,
    size_t utf8_len,
    bool win32_input,
    GhosttyKeyEventWin32 win32,
    uint8_t* out_buf,
    size_t out_cap,
    size_t* out_written
) {
    GhosttyKeyEncoder enc = NULL;
    GhosttyResult r = ghostty_key_encoder_new(NULL, &enc);
    if (r != GHOSTTY_SUCCESS) return r;
    r = ghostty_key_encoder_set_from_terminal(enc, term);
    if (r != GHOSTTY_SUCCESS) {
        ghostty_key_encoder_free(enc);
        return r;
    }

    GhosttyKeyEvent ev = NULL;
    r = ghostty_key_event_new(NULL, &ev);
    if (r != GHOSTTY_SUCCESS) {
        ghostty_key_encoder_free(enc);
        return r;
    }
    ghostty_key_event_set_action(ev, action);
    ghostty_key_event_set_key(ev, key);
    ghostty_key_event_set_mods(ev, mods);
    ghostty_key_event_set_consumed_mods(ev, consumed);
    ghostty_key_event_set_unshifted_codepoint(ev, unshifted_cp);
    if (utf8_len > 0) {
        GhosttyString s = { .ptr = (const uint8_t*)utf8, .len = utf8_len };
        ghostty_key_event_set_utf8(ev, s);
    }
    r = ghostty_key_encoder_set(enc, GHOSTTY_KEY_ENCODER_OPT_WIN32_INPUT, &win32_input);
    if (r == GHOSTTY_SUCCESS) r = ghostty_key_event_set_win32(ev, win32);
    if (r != GHOSTTY_SUCCESS) {
        ghostty_key_event_free(ev);
        ghostty_key_encoder_free(enc);
        return r;
    }

    r = ghostty_key_encoder_encode(enc, ev, out_buf, out_cap, out_written);
    ghostty_key_event_free(ev);
    ghostty_key_encoder_free(enc);
    return r;
}

static GhosttyResult oracle_mouse_encoder_setup(
    GhosttyMouseEncoder enc,
    GhosttyTerminal term,
    uint32_t sw, uint32_t sh,
    uint32_t cw, uint32_t ch,
    bool any_pressed
) {
    GhosttyResult r = ghostty_mouse_encoder_set_from_terminal(enc, term);
    if (r != GHOSTTY_SUCCESS) return r;
    GhosttyMouseEncoderSize sz;
    memset(&sz, 0, sizeof(sz));
    sz.size = sizeof(sz);
    sz.screen_width = sw;
    sz.screen_height = sh;
    sz.cell_width = cw;
    sz.cell_height = ch;
    r = ghostty_mouse_encoder_set(enc, GHOSTTY_MOUSE_ENCODER_OPT_SIZE, &sz);
    if (r != GHOSTTY_SUCCESS) return r;
    r = ghostty_mouse_encoder_set(enc, GHOSTTY_MOUSE_ENCODER_OPT_ANY_BUTTON_PRESSED, &any_pressed);
    if (r != GHOSTTY_SUCCESS) return r;
    bool track = true;
    return ghostty_mouse_encoder_set(enc, GHOSTTY_MOUSE_ENCODER_OPT_TRACK_LAST_CELL, &track);
}

static GhosttyResult oracle_encode_mouse(
    GhosttyMouseEncoder enc,
    GhosttyTerminal term,
    uint32_t sw, uint32_t sh,
    uint32_t cw, uint32_t ch,
    bool any_pressed,
    GhosttyMouseAction action,
    int button,
    GhosttyMods mods,
    float x, float y,
    uint8_t* out_buf,
    size_t out_cap,
    size_t* out_written
) {
    GhosttyResult r = oracle_mouse_encoder_setup(enc, term, sw, sh, cw, ch, any_pressed);
    if (r != GHOSTTY_SUCCESS) return r;
    GhosttyMouseEvent ev = NULL;
    r = ghostty_mouse_event_new(NULL, &ev);
    if (r != GHOSTTY_SUCCESS) return r;
    ghostty_mouse_event_set_action(ev, action);
    if (button > 0) {
        ghostty_mouse_event_set_button(ev, (GhosttyMouseButton)button);
    } else {
        ghostty_mouse_event_clear_button(ev);
    }
    ghostty_mouse_event_set_mods(ev, mods);
    GhosttyMousePosition pos = { .x = x, .y = y };
    ghostty_mouse_event_set_position(ev, pos);
    r = ghostty_mouse_encoder_encode(enc, ev, out_buf, out_cap, out_written);
    ghostty_mouse_event_free(ev);
    return r;
}

static GhosttyResult oracle_set_kitty_limit(GhosttyTerminal term, uint64_t limit) {
    return ghostty_terminal_set(term, GHOSTTY_TERMINAL_OPT_KITTY_IMAGE_STORAGE_LIMIT, &limit);
}

static GhosttyResult oracle_kitty_image_info(
    GhosttyTerminal term,
    uint32_t id,
    uint32_t* out_w,
    uint32_t* out_h,
    uint8_t** out_pixels,
    size_t* out_len
) {
    GhosttyKittyGraphics kg = NULL;
    GhosttyResult r = ghostty_terminal_get(term, GHOSTTY_TERMINAL_DATA_KITTY_GRAPHICS, &kg);
    if (r != GHOSTTY_SUCCESS || !kg) return GHOSTTY_NO_VALUE;
    GhosttyKittyGraphicsImage img = ghostty_kitty_graphics_image(kg, id);
    if (!img) return GHOSTTY_NO_VALUE;
    if ((r = ghostty_kitty_graphics_image_get(img, GHOSTTY_KITTY_GRAPHICS_IMAGE_DATA_WIDTH, out_w)) != GHOSTTY_SUCCESS) return r;
    if ((r = ghostty_kitty_graphics_image_get(img, GHOSTTY_KITTY_GRAPHICS_IMAGE_DATA_HEIGHT, out_h)) != GHOSTTY_SUCCESS) return r;
    GhosttyString pixels = {0};
    r = ghostty_kitty_graphics_image_get(img, GHOSTTY_KITTY_GRAPHICS_IMAGE_DATA_PIXELS, &pixels);
    if (r != GHOSTTY_SUCCESS) return r;
    *out_pixels = (uint8_t*)pixels.ptr;
    *out_len = pixels.len;
    return GHOSTTY_SUCCESS;
}

static GhosttyResult oracle_search_count(GhosttyTerminal term, const char* needle, size_t needle_len, size_t* out_total, size_t* out_vp) {
    GhosttySearch s = NULL;
    GhosttyResult r = ghostty_search_new(NULL, &s, term);
    if (r != GHOSTTY_SUCCESS) return r;
    GhosttyString ns = { .ptr = (const uint8_t*)needle, .len = needle_len };
    r = ghostty_search_set(s, GHOSTTY_SEARCH_OPT_NEEDLE, &ns);
    if (r != GHOSTTY_SUCCESS) {
        ghostty_search_free(s);
        return r;
    }
    r = ghostty_search_run(s);
    if (r != GHOSTTY_SUCCESS) {
        ghostty_search_free(s);
        return r;
    }
    r = ghostty_search_get(s, GHOSTTY_SEARCH_DATA_TOTAL_MATCHES, out_total);
    if (r != GHOSTTY_SUCCESS) {
        ghostty_search_free(s);
        return r;
    }
    GhosttySelectionBuffer vp = {0};
    r = ghostty_search_get(s, GHOSTTY_SEARCH_DATA_VIEWPORT_MATCHES, &vp);
    if (r == GHOSTTY_SUCCESS || r == GHOSTTY_OUT_OF_SPACE) {
        *out_vp = vp.len;
        r = GHOSTTY_SUCCESS;
    }
    ghostty_search_free(s);
    return r;
}

static GhosttyResult oracle_select_word_text(
    GhosttyTerminal term,
    uint16_t x,
    uint16_t y,
    uint8_t** out_ptr,
    size_t* out_len
) {
    GhosttyPoint pt;
    memset(&pt, 0, sizeof(pt));
    pt.tag = GHOSTTY_POINT_TAG_ACTIVE;
    pt.value.coordinate.x = x;
    pt.value.coordinate.y = y;

    GhosttyGridRef ref;
    memset(&ref, 0, sizeof(ref));
    GhosttyResult r = ghostty_terminal_grid_ref(term, pt, &ref);
    if (r != GHOSTTY_SUCCESS) return r;

    uint32_t space = ' ';
    GhosttyTerminalSelectWordOptions opts;
    memset(&opts, 0, sizeof(opts));
    opts.size = sizeof(opts);
    opts.ref = ref;
    opts.boundary_codepoints = &space;
    opts.boundary_codepoints_len = 1;

    GhosttySelection sel;
    memset(&sel, 0, sizeof(sel));
    r = ghostty_terminal_select_word(term, &opts, &sel);
    if (r != GHOSTTY_SUCCESS) return r;

    GhosttyFormatter fmt = NULL;
    r = ghostty_formatter_terminal_new(NULL, &fmt, term);
    if (r != GHOSTTY_SUCCESS) return r;
    r = ghostty_formatter_set(fmt, GHOSTTY_FORMATTER_OPT_SELECTION, &sel);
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

func cKeyAction(a vtcore.KeyAction) C.GhosttyKeyAction {
	switch a {
	case vtcore.Release:
		return C.GHOSTTY_KEY_ACTION_RELEASE
	case vtcore.Repeat:
		return C.GHOSTTY_KEY_ACTION_REPEAT
	default:
		return C.GHOSTTY_KEY_ACTION_PRESS
	}
}

func (g *Ghostty) EncodeKey(ev vtcore.KeyEvent, win32Input bool) ([]byte, error) {
	var buf [256]byte
	var written C.size_t
	var utf8Ptr *C.char
	if len(ev.UTF8) > 0 {
		utf8Ptr = (*C.char)(unsafe.Pointer(unsafe.StringData(ev.UTF8)))
	}
	r := C.oracle_encode_key(
		g.term,
		cKeyAction(ev.Action),
		C.GhosttyKey(ev.Key),
		C.GhosttyMods(ev.Mods),
		C.GhosttyMods(ev.ConsumedMods),
		C.uint32_t(ev.UnshiftedCodepoint),
		utf8Ptr,
		C.size_t(len(ev.UTF8)),
		C.bool(win32Input),
		C.GhosttyKeyEventWin32{
			virtual_key:      C.uint16_t(ev.Win32.VirtualKey),
			scan_code:        C.uint16_t(ev.Win32.ScanCode),
			extended:         C.bool(ev.Win32.Extended),
			has_unicode_char: C.bool(ev.Win32.HasUnicodeChar),
			unicode_char:     C.uint16_t(ev.Win32.UnicodeChar),
		},
		(*C.uint8_t)(unsafe.Pointer(&buf[0])),
		C.size_t(len(buf)),
		&written,
	)
	if r != C.GHOSTTY_SUCCESS {
		return nil, fmt.Errorf("oracle_encode_key: %d", r)
	}
	return append([]byte(nil), buf[:written]...), nil
}

type GhosttyMouseEncoder struct {
	enc     C.GhosttyMouseEncoder
	pressed uint16
}

func NewGhosttyMouseEncoder() (*GhosttyMouseEncoder, error) {
	var enc C.GhosttyMouseEncoder
	if r := C.ghostty_mouse_encoder_new(nil, &enc); r != C.GHOSTTY_SUCCESS {
		return nil, fmt.Errorf("mouse_encoder_new: %d", r)
	}
	return &GhosttyMouseEncoder{enc: enc}, nil
}

func (m *GhosttyMouseEncoder) Close() {
	if m.enc != nil {
		C.ghostty_mouse_encoder_free(m.enc)
		m.enc = nil
	}
}

func (m *GhosttyMouseEncoder) Encode(g *Ghostty, sw, sh, cw, ch int, ev vtcore.MouseEvent) ([]byte, error) {
	if ev.Button > vtcore.ButtonNone && ev.Button < vtcore.ButtonUnknown {
		bit := uint16(1) << ev.Button
		switch ev.Action {
		case vtcore.MousePress:
			m.pressed |= bit
		case vtcore.MouseRelease:
			m.pressed &^= bit
		}
	}
	var buf [128]byte
	var written C.size_t
	r := C.oracle_encode_mouse(
		m.enc,
		g.term,
		C.uint32_t(sw), C.uint32_t(sh),
		C.uint32_t(cw), C.uint32_t(ch),
		C.bool(m.pressed != 0),
		C.GhosttyMouseAction(ev.Action),
		C.int(ev.Button),
		C.GhosttyMods(ev.Mods),
		C.float(ev.X), C.float(ev.Y),
		(*C.uint8_t)(unsafe.Pointer(&buf[0])),
		C.size_t(len(buf)),
		&written,
	)
	if r != C.GHOSTTY_SUCCESS {
		return nil, fmt.Errorf("oracle_encode_mouse: %d", r)
	}
	return append([]byte(nil), buf[:written]...), nil
}

func (g *Ghostty) SetKittyLimit(limit uint64) error {
	if r := C.oracle_set_kitty_limit(g.term, C.uint64_t(limit)); r != C.GHOSTTY_SUCCESS {
		return fmt.Errorf("set_kitty_limit: %d", r)
	}
	return nil
}

func (g *Ghostty) KittyImage(id uint32) (w, h uint32, pixels []byte, ok bool) {
	var cw, ch C.uint32_t
	var ptr *C.uint8_t
	var length C.size_t
	if r := C.oracle_kitty_image_info(g.term, C.uint32_t(id), &cw, &ch, &ptr, &length); r != C.GHOSTTY_SUCCESS {
		return 0, 0, nil, false
	}
	if ptr != nil && length > 0 {
		pixels = C.GoBytes(unsafe.Pointer(ptr), C.int(length))
	}
	return uint32(cw), uint32(ch), pixels, true
}

func (g *Ghostty) SearchCount(needle string) (total, viewport int, err error) {
	var cTotal, cVP C.size_t
	var ptr *C.char
	if len(needle) > 0 {
		ptr = (*C.char)(unsafe.Pointer(unsafe.StringData(needle)))
	}
	if r := C.oracle_search_count(g.term, ptr, C.size_t(len(needle)), &cTotal, &cVP); r != C.GHOSTTY_SUCCESS {
		return 0, 0, fmt.Errorf("oracle_search_count: %d", r)
	}
	return int(cTotal), int(cVP), nil
}

func (g *Ghostty) SelectWordText(x, y int) (string, error) {
	var ptr *C.uint8_t
	var length C.size_t
	if r := C.oracle_select_word_text(g.term, C.uint16_t(x), C.uint16_t(y), &ptr, &length); r != C.GHOSTTY_SUCCESS {
		return "", fmt.Errorf("oracle_select_word_text: %d", r)
	}
	if ptr == nil || length == 0 {
		return "", nil
	}
	defer C.free(unsafe.Pointer(ptr))
	return C.GoStringN((*C.char)(unsafe.Pointer(ptr)), C.int(length)), nil
}
