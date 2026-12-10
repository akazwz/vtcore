// Ported from Ghostty src/terminal/compress/Page.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import (
	"encoding/binary"
	"errors"
	"slices"
	"sync"

	"github.com/akazwz/vtcore/internal/lz4"
)

// compressedOverhead is the memory of a compressed page besides the encoded
// bytes: their slice header.
const compressedOverhead = 24

// ErrScratchTooSmall means that the scratch buffer is smaller than
// [RequiredScratch].
var ErrScratchTooSmall = errors.New("page: scratch buffer is too small")

// RequiredScratch returns the largest buffer that can hold a useful compressed
// form of rawLen bytes. It is smaller than the bound of the codec: more than
// that does not save memory.
func RequiredScratch(rawLen int) int {
	if rawLen > lz4.MaxInputSize {
		return 0
	}
	return max(0, rawLen-compressedOverhead-1)
}

type compressBuffers struct {
	raw, scratch []byte
	table        lz4.HashTable
}

// The buffers are shared, so that repeated compression does not allocate. The
// garbage collector frees them when they are idle.
var compressPool = sync.Pool{New: func() any { return new(compressBuffers) }}

func sized(b []byte, n int) []byte {
	if cap(b) < n {
		return make([]byte, n)
	}
	return b[:n]
}

// Compress returns a compressed copy of the contents, which [Page.Discard] and
// [Page.Restore] use. ok is false if it would not save memory. The page does
// not change.
//
// The copy does not include what is in the Page itself, such as the size, the
// capacity, and the counters of the sets.
func (p *Page) Compress() (encoded []byte, ok bool) {
	b := compressPool.Get().(*compressBuffers)
	defer compressPool.Put(b)

	b.raw = p.appendRaw(b.raw[:0])
	n := RequiredScratch(len(b.raw))
	b.scratch = sized(b.scratch, n)
	encoded, err := compressRaw(b.raw, b.scratch, &b.table)
	return encoded, err == nil && encoded != nil
}

// compressRaw returns nil if compressing would not save memory.
func compressRaw(raw, scratch []byte, table *lz4.HashTable) ([]byte, error) {
	n := RequiredScratch(len(raw))
	if len(scratch) < n {
		return nil, ErrScratchTooSmall
	}
	if n == 0 {
		return nil, nil
	}
	n, err := lz4.Compress(raw, scratch[:n], table)
	if err != nil {
		// The buffer ends where there is nothing to save anymore.
		return nil, nil
	}
	return append([]byte(nil), scratch[:n]...), nil
}

// Discard drops the contents, so that the garbage collector can free them.
// Until [Page.Restore] only the size, the capacity, and the dirty flag may be
// used.
func (p *Page) Discard() {
	p.rows, p.cells = nil, nil
	p.Styles.table, p.Styles.items = nil, nil
	p.Hyperlinks.table, p.Hyperlinks.items = nil, nil
	p.strings.bitmap, p.strings.buf = nil, nil
	p.graphemes.bitmap, p.graphemes.buf = nil, nil
	p.graphemeMap.drop()
	p.hyperlinkMap.drop()
}

func (m *hashMap[V]) drop() { m.metadata, m.keys, m.values = nil, nil, nil }

// Restore brings the contents back after [Page.Discard]. If it returns an
// error, the page stays discarded.
func (p *Page) Restore(encoded []byte) error {
	return p.restore(encoded, p)
}

// RestoreClone returns a page with the contents of a discarded page, which
// stays discarded.
func (p *Page) RestoreClone(encoded []byte) (*Page, error) {
	c := *p
	if err := p.restore(encoded, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// RestoreCloneInto is like [Page.RestoreClone], but puts the contents into dst
// and uses its memory where it is large enough. dst must not be p. If it
// returns an error, dst has no contents.
func (p *Page) RestoreCloneInto(encoded []byte, dst *Page) error {
	assert(dst != p)
	dst.Recycle(p.capacity)
	memory := *dst
	*dst = *p
	return p.restoreWith(encoded, &memory, dst)
}

func (p *Page) restore(encoded []byte, dst *Page) error {
	return p.restoreWith(encoded, New(p.capacity), dst)
}

// restoreWith decodes the contents into fresh, a page with the capacity of p,
// and gives its memory to dst.
func (p *Page) restoreWith(encoded []byte, fresh, dst *Page) error {
	b := compressPool.Get().(*compressBuffers)
	defer compressPool.Put(b)

	b.raw = sized(b.raw, fresh.rawSize())
	if err := lz4.Decompress(encoded, b.raw); err != nil {
		return err
	}
	fresh.readRaw(b.raw)

	dst.rows, dst.cells = fresh.rows, fresh.cells
	dst.Styles.table, dst.Styles.items = fresh.Styles.table, fresh.Styles.items
	dst.Hyperlinks.table, dst.Hyperlinks.items = fresh.Hyperlinks.table, fresh.Hyperlinks.items
	dst.strings.bitmap, dst.strings.buf = fresh.strings.bitmap, fresh.strings.buf
	dst.graphemes.bitmap, dst.graphemes.buf = fresh.graphemes.bitmap, fresh.graphemes.buf
	dst.graphemeMap.adopt(&fresh.graphemeMap)
	dst.hyperlinkMap.adopt(&fresh.hyperlinkMap)
	return nil
}

func (m *hashMap[V]) adopt(o *hashMap[V]) {
	m.metadata, m.keys, m.values = o.metadata, o.keys, o.values
}

// The raw form is all slices in a fixed order, in little endian. It only
// exists in memory.

var le = binary.LittleEndian

const (
	rawStyleItem     = 20
	rawHyperlinkItem = 27
)

func (p *Page) rawSize() int {
	n := 8*(len(p.rows)+len(p.cells)) +
		2*len(p.Styles.table) + rawStyleItem*len(p.Styles.items) +
		2*len(p.Hyperlinks.table) + rawHyperlinkItem*len(p.Hyperlinks.items) +
		8*len(p.strings.bitmap) + len(p.strings.buf) +
		8*len(p.graphemes.bitmap) + 4*len(p.graphemes.buf)
	n += len(p.graphemeMap.metadata) * (1 + 4 + 8)
	n += len(p.hyperlinkMap.metadata) * (1 + 4 + 2)
	return n
}

func (p *Page) appendRaw(b []byte) []byte {
	n := p.rawSize()
	start := len(b)
	b = slices.Grow(b, n)[:start+n]
	w := b[start:]

	w = putUint64s(w, p.rows)
	w = putUint64s(w, p.cells)

	w = putUint16s(w, p.Styles.table)
	for i := range p.Styles.items {
		it := &p.Styles.items[i]
		v := w[:rawStyleItem]
		le.PutUint32(v[0:], uint32(it.value.Fg))
		le.PutUint32(v[4:], uint32(it.value.Bg))
		le.PutUint32(v[8:], uint32(it.value.Underline))
		le.PutUint16(v[12:], uint16(it.value.Flags))
		le.PutUint16(v[14:], it.bucket)
		le.PutUint16(v[16:], it.psl)
		le.PutUint16(v[18:], it.ref)
		w = w[rawStyleItem:]
	}

	w = putUint16s(w, p.Hyperlinks.table)
	for i := range p.Hyperlinks.items {
		it := &p.Hyperlinks.items[i]
		v := w[:rawHyperlinkItem]
		v[0] = 0
		if it.value.explicit {
			v[0] = 1
		}
		putSpan(v[1:], it.value.id)
		le.PutUint32(v[9:], it.value.implicit)
		putSpan(v[13:], it.value.uri)
		le.PutUint16(v[21:], it.bucket)
		le.PutUint16(v[23:], it.psl)
		le.PutUint16(v[25:], it.ref)
		w = w[rawHyperlinkItem:]
	}

	w = putUint64s(w, p.strings.bitmap)
	w = w[copy(w, p.strings.buf):]
	w = putUint64s(w, p.graphemes.bitmap)
	w = putUint32s(w, p.graphemes.buf)

	w = w[copy(w, p.graphemeMap.metadata):]
	w = putUint32s(w, p.graphemeMap.keys)
	for _, s := range p.graphemeMap.values {
		putSpan(w, s)
		w = w[8:]
	}
	w = w[copy(w, p.hyperlinkMap.metadata):]
	w = putUint32s(w, p.hyperlinkMap.keys)
	w = putUint16s(w, p.hyperlinkMap.values)
	assert(len(w) == 0)
	return b
}

// The functions below write and read slices of words. Each uses as many bytes
// from the front of b as it needs, and returns the rest. The raw form is little
// endian, which is the memory of the words on little-endian machines (amd64,
// arm64, wasm): there a slice is copied as its bytes at once, see wordBytes.
// Elsewhere the words are converted one by one; the length of b in the
// condition of the loop lets the compiler leave out the bounds checks.

func putUint16s[T ~uint16](b []byte, s []T) []byte {
	assert(len(b) >= 2*len(s))
	if nativeLittleEndian {
		return b[copy(b, wordBytes(s)):]
	}
	for i := 0; i < len(s) && len(b) >= 2; i++ {
		le.PutUint16(b, uint16(s[i]))
		b = b[2:]
	}
	return b
}

func putUint32s[T ~uint32](b []byte, s []T) []byte {
	assert(len(b) >= 4*len(s))
	if nativeLittleEndian {
		return b[copy(b, wordBytes(s)):]
	}
	for i := 0; i < len(s) && len(b) >= 4; i++ {
		le.PutUint32(b, uint32(s[i]))
		b = b[4:]
	}
	return b
}

func putUint64s[T ~uint64](b []byte, s []T) []byte {
	assert(len(b) >= 8*len(s))
	if nativeLittleEndian {
		return b[copy(b, wordBytes(s)):]
	}
	for i := 0; i < len(s) && len(b) >= 8; i++ {
		le.PutUint64(b, uint64(s[i]))
		b = b[8:]
	}
	return b
}

func getUint16s[T ~uint16](b []byte, s []T) []byte {
	assert(len(b) >= 2*len(s))
	if nativeLittleEndian {
		return b[copy(wordBytes(s), b):]
	}
	for i := 0; i < len(s) && len(b) >= 2; i++ {
		s[i] = T(le.Uint16(b))
		b = b[2:]
	}
	return b
}

func getUint32s[T ~uint32](b []byte, s []T) []byte {
	assert(len(b) >= 4*len(s))
	if nativeLittleEndian {
		return b[copy(wordBytes(s), b):]
	}
	for i := 0; i < len(s) && len(b) >= 4; i++ {
		s[i] = T(le.Uint32(b))
		b = b[4:]
	}
	return b
}

func getUint64s[T ~uint64](b []byte, s []T) []byte {
	assert(len(b) >= 8*len(s))
	if nativeLittleEndian {
		return b[copy(wordBytes(s), b):]
	}
	for i := 0; i < len(s) && len(b) >= 8; i++ {
		s[i] = T(le.Uint64(b))
		b = b[8:]
	}
	return b
}

func putSpan(b []byte, s span) {
	le.PutUint32(b[0:4], s.off)
	le.PutUint32(b[4:8], s.n)
}

func getSpan(b []byte) span { return span{le.Uint32(b[0:4]), le.Uint32(b[4:8])} }

// readRaw fills a page of the same capacity.
func (p *Page) readRaw(b []byte) {
	b = getUint64s(b, p.rows)
	b = getUint64s(b, p.cells)

	b = getUint16s(b, p.Styles.table)
	for i := range p.Styles.items {
		it := &p.Styles.items[i]
		v := b[:rawStyleItem]
		it.value.Fg = Color(le.Uint32(v[0:]))
		it.value.Bg = Color(le.Uint32(v[4:]))
		it.value.Underline = Color(le.Uint32(v[8:]))
		it.value.Flags = StyleFlags(le.Uint16(v[12:]))
		it.bucket, it.psl, it.ref = le.Uint16(v[14:]), le.Uint16(v[16:]), le.Uint16(v[18:])
		b = b[rawStyleItem:]
	}

	b = getUint16s(b, p.Hyperlinks.table)
	for i := range p.Hyperlinks.items {
		it := &p.Hyperlinks.items[i]
		v := b[:rawHyperlinkItem]
		it.value.explicit = v[0] != 0
		it.value.id = getSpan(v[1:])
		it.value.implicit = le.Uint32(v[9:])
		it.value.uri = getSpan(v[13:])
		it.bucket, it.psl, it.ref = le.Uint16(v[21:]), le.Uint16(v[23:]), le.Uint16(v[25:])
		b = b[rawHyperlinkItem:]
	}

	b = getUint64s(b, p.strings.bitmap)
	b = b[copy(p.strings.buf, b):]
	b = getUint64s(b, p.graphemes.bitmap)
	b = getUint32s(b, p.graphemes.buf)

	b = b[copy(p.graphemeMap.metadata, b):]
	b = getUint32s(b, p.graphemeMap.keys)
	for i := range p.graphemeMap.values {
		p.graphemeMap.values[i] = getSpan(b)
		b = b[8:]
	}
	b = b[copy(p.hyperlinkMap.metadata, b):]
	b = getUint32s(b, p.hyperlinkMap.keys)
	b = getUint16s(b, p.hyperlinkMap.values)
	assert(len(b) == 0)
}
