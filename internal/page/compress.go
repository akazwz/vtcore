// Ported from Ghostty src/terminal/compress/Page.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import (
	"encoding/binary"
	"errors"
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
	if n := p.rawSize(); cap(b) < n {
		b = make([]byte, 0, n)
	}
	for _, v := range p.rows {
		b = le.AppendUint64(b, uint64(v))
	}
	for _, v := range p.cells {
		b = le.AppendUint64(b, uint64(v))
	}

	b = appendUint16s(b, p.Styles.table)
	for i := range p.Styles.items {
		it := &p.Styles.items[i]
		b = le.AppendUint32(b, uint32(it.value.Fg))
		b = le.AppendUint32(b, uint32(it.value.Bg))
		b = le.AppendUint32(b, uint32(it.value.Underline))
		b = le.AppendUint16(b, uint16(it.value.Flags))
		b = appendUint16s(b, []uint16{it.bucket, it.psl, it.ref})
	}

	b = appendUint16s(b, p.Hyperlinks.table)
	for i := range p.Hyperlinks.items {
		it := &p.Hyperlinks.items[i]
		explicit := byte(0)
		if it.value.explicit {
			explicit = 1
		}
		b = append(b, explicit)
		b = appendSpan(b, it.value.id)
		b = le.AppendUint32(b, it.value.implicit)
		b = appendSpan(b, it.value.uri)
		b = appendUint16s(b, []uint16{it.bucket, it.psl, it.ref})
	}

	b = appendUint64s(b, p.strings.bitmap)
	b = append(b, p.strings.buf...)
	b = appendUint64s(b, p.graphemes.bitmap)
	b = appendUint32s(b, p.graphemes.buf)

	b = append(b, p.graphemeMap.metadata...)
	b = appendUint32s(b, p.graphemeMap.keys)
	for _, s := range p.graphemeMap.values {
		b = appendSpan(b, s)
	}
	b = append(b, p.hyperlinkMap.metadata...)
	b = appendUint32s(b, p.hyperlinkMap.keys)
	return appendUint16s(b, p.hyperlinkMap.values)
}

func appendUint16s(b []byte, s []uint16) []byte {
	for _, v := range s {
		b = le.AppendUint16(b, v)
	}
	return b
}

func appendUint32s(b []byte, s []uint32) []byte {
	for _, v := range s {
		b = le.AppendUint32(b, v)
	}
	return b
}

func appendUint64s(b []byte, s []uint64) []byte {
	for _, v := range s {
		b = le.AppendUint64(b, v)
	}
	return b
}

func appendSpan(b []byte, s span) []byte {
	return le.AppendUint32(le.AppendUint32(b, s.off), s.n)
}

// rawReader reads the raw form. The size of it is known, so there are no
// errors.
type rawReader []byte

func (r *rawReader) bytes(n int) []byte {
	b := (*r)[:n]
	*r = (*r)[n:]
	return b
}

func (r *rawReader) u16() uint16 { return le.Uint16(r.bytes(2)) }
func (r *rawReader) u32() uint32 { return le.Uint32(r.bytes(4)) }
func (r *rawReader) u64() uint64 { return le.Uint64(r.bytes(8)) }
func (r *rawReader) span() span  { return span{r.u32(), r.u32()} }

func (r *rawReader) u16s(s []uint16) {
	for i := range s {
		s[i] = r.u16()
	}
}

func (r *rawReader) u32s(s []uint32) {
	for i := range s {
		s[i] = r.u32()
	}
}

func (r *rawReader) u64s(s []uint64) {
	for i := range s {
		s[i] = r.u64()
	}
}

// readRaw fills a page of the same capacity.
func (p *Page) readRaw(b []byte) {
	r := rawReader(b)
	for i, v := 0, r.bytes(8*len(p.rows)); i < len(p.rows); i++ {
		p.rows[i] = Row(le.Uint64(v[8*i:]))
	}
	for i, v := 0, r.bytes(8*len(p.cells)); i < len(p.cells); i++ {
		p.cells[i] = Cell(le.Uint64(v[8*i:]))
	}

	r.u16s(p.Styles.table)
	for i := range p.Styles.items {
		it := &p.Styles.items[i]
		it.value.Fg = Color(r.u32())
		it.value.Bg = Color(r.u32())
		it.value.Underline = Color(r.u32())
		it.value.Flags = StyleFlags(r.u16())
		it.bucket, it.psl, it.ref = r.u16(), r.u16(), r.u16()
	}

	r.u16s(p.Hyperlinks.table)
	for i := range p.Hyperlinks.items {
		it := &p.Hyperlinks.items[i]
		it.value.explicit = r.bytes(1)[0] != 0
		it.value.id = r.span()
		it.value.implicit = r.u32()
		it.value.uri = r.span()
		it.bucket, it.psl, it.ref = r.u16(), r.u16(), r.u16()
	}

	r.u64s(p.strings.bitmap)
	copy(p.strings.buf, r.bytes(len(p.strings.buf)))
	r.u64s(p.graphemes.bitmap)
	r.u32s(p.graphemes.buf)

	copy(p.graphemeMap.metadata, r.bytes(len(p.graphemeMap.metadata)))
	r.u32s(p.graphemeMap.keys)
	for i := range p.graphemeMap.values {
		p.graphemeMap.values[i] = r.span()
	}
	copy(p.hyperlinkMap.metadata, r.bytes(len(p.hyperlinkMap.metadata)))
	r.u32s(p.hyperlinkMap.keys)
	r.u16s(p.hyperlinkMap.values)
	assert(len(r) == 0)
}
