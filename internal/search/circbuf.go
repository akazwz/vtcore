// Ported from Ghostty src/datastruct/circ_buf.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("search: assertion failed")
	}
}

// circBuf is a ring buffer with exact storage capacity matching Ghostty's CircBuf.
type circBuf[T any] struct {
	storage    []T
	head, tail int
	full       bool
}

func (b *circBuf[T]) cap() int { return len(b.storage) }

func (b *circBuf[T]) len() int {
	if len(b.storage) == 0 {
		return 0
	}
	if b.full {
		return len(b.storage)
	}
	if b.head >= b.tail {
		return b.head - b.tail
	}
	return len(b.storage) - (b.tail - b.head)
}

func (b *circBuf[T]) storageOffset(idx int) int {
	if b.tail+idx < len(b.storage) {
		return b.tail + idx
	}
	return b.tail + idx - len(b.storage)
}

func (b *circBuf[T]) at(idx int) *T {
	return &b.storage[b.storageOffset(idx)]
}

func (b *circBuf[T]) clear() {
	clear(b.storage)
	b.head = 0
	b.tail = 0
	b.full = len(b.storage) == 0
}

func (b *circBuf[T]) ensureUnusedCapacity(amount int) {
	newCap := b.len() + amount
	if newCap <= b.cap() {
		return
	}
	b.resize(newCap)
}

func (b *circBuf[T]) resize(size int) {
	prevLen := b.len()
	next := make([]T, size)
	retained := min(prevLen, size)
	if retained > 0 {
		s := b.slices(0, retained)
		n := copy(next, s[0])
		copy(next[n:], s[1])
	}
	b.storage = next
	b.tail = 0
	if size == 0 || retained == size {
		b.head = 0
	} else {
		b.head = retained
	}
	b.full = retained == size
}

func (b *circBuf[T]) append(v T) {
	assert(!b.full && len(b.storage) > 0)
	b.storage[b.head] = v
	b.head++
	if b.head >= len(b.storage) {
		b.head = 0
	}
	b.full = b.head == b.tail
}

func (b *circBuf[T]) appendSlice(s []T) {
	if len(s) == 0 {
		return
	}
	dst := b.slices(b.len(), len(s))
	copy(dst[0], s[:len(dst[0])])
	copy(dst[1], s[len(dst[0]):])
}

func (b *circBuf[T]) deleteOldest(n int) {
	assert(n <= len(b.storage))
	if n == 0 {
		return
	}
	amount := min(b.len(), n)
	s := b.slices(0, amount)
	clear(s[0])
	clear(s[1])

	untilEnd := len(b.storage) - b.tail
	if amount < untilEnd {
		b.tail += amount
	} else {
		b.tail = amount - untilEnd
	}
	b.full = false
}

// slices returns up to two contiguous views starting at offset with sliceLen
// elements. If offset+sliceLen exceeds len(), head is advanced to cover it.
func (b *circBuf[T]) slices(offset, sliceLen int) [2][]T {
	if sliceLen == 0 {
		return [2][]T{}
	}
	c := b.cap()
	assert(offset <= c && sliceLen <= c-offset)

	endOffset := offset + sliceLen
	if endOffset > b.len() {
		b.advance(endOffset - b.len())
	}

	startIdx := b.storageOffset(offset)
	endIdx := b.storageOffset(endOffset - 1)
	if endIdx >= startIdx {
		return [2][]T{b.storage[startIdx : endIdx+1], b.storage[0:0]}
	}
	return [2][]T{b.storage[startIdx:], b.storage[:endIdx+1]}
}

func (b *circBuf[T]) advance(amount int) {
	assert(amount <= len(b.storage)-b.len())
	untilEnd := len(b.storage) - b.head
	if amount < untilEnd {
		b.head += amount
	} else {
		b.head = amount - untilEnd
	}
	if b.full {
		b.tail = b.head
	}
	b.full = b.head == b.tail
}
