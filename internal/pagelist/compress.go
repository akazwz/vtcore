// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"github.com/akazwz/vtcore/internal/point"
)

// compressionState is the progress of [List.CompressStep].
//
// The position is a generation, which is safe if nodes are destroyed or
// reused. If it is not found, the next step starts from the beginning.
//
// After all pages were looked at, there is another pass, until one compresses
// nothing. This catches pages that were decompressed in between.
type compressionState struct {
	// didCompress is set if a page was compressed in the current pass.
	didCompress bool

	// verifying is set after the first pass.
	verifying bool

	// activitySerial changes when there may be more to compress. It has 48
	// bits and wraps around.
	activitySerial uint64

	// lastSerial is the generation of the last page that was looked at, if
	// hasLast is set.
	lastSerial uint64
	hasLast    bool

	// nextSerial is the next generation at the time of the last step. If there
	// is a page at or above it before the position, it is new.
	nextSerial uint64
}

func (s *compressionState) markActivity() {
	s.activitySerial = (s.activitySerial + 1) & (1<<48 - 1)
}

// reset discards the progress.
func (s *compressionState) reset() { *s = compressionState{activitySerial: s.activitySerial} }

// CompressionActivity returns a value that changes when there may be more to
// compress. It has 48 bits.
func (l *List) CompressionActivity() uint64 { return l.compression.activitySerial }

// compressionIterator iterates over the pages that are only history and not
// visible. It does not use their contents.
type compressionIterator struct {
	current, active             *Node
	viewportFirst, viewportLast *Node
}

func newCompressionIterator(l *List) compressionIterator {
	bottom, _ := l.BottomRight(point.Viewport)
	return compressionIterator{
		current:       l.pages.first,
		active:        l.TopLeft(point.Active).Node,
		viewportFirst: l.TopLeft(point.Viewport).Node,
		viewportLast:  bottom.Node,
	}
}

func (it *compressionIterator) next() *Node {
	for it.current != it.active {
		n := it.current
		if n != it.viewportFirst {
			it.current = n.next
			return n
		}
		for it.current != it.active && it.current != it.viewportLast {
			it.current = it.current.next
		}
		if it.current != it.active {
			it.current = it.current.next
		}
	}
	return nil
}

func (it *compressionIterator) done() bool { return it.current == it.active }

// compressMaxInspected is the number of pages that a step looks at.
const compressMaxInspected = 8

// CompressStep compresses at most one page of the scrollback that is not
// visible and has no active rows. It reports whether there may be more.
// Compression is slow, so this should be done while idle, until
// [List.CompressionActivity] does not change.
func (l *List) CompressStep() (more bool) {
	s := &l.compression
	it := newCompressionIterator(l)
	if s.hasLast {
		// Find the last page. If it is gone, or there is a new page before it,
		// start again.
		n := it.next()
		for n != nil && n.serial < s.nextSerial && n.serial != s.lastSerial {
			n = it.next()
		}
		if n == nil || n.serial >= s.nextSerial {
			s.lastSerial, s.hasLast = 0, false
			it = newCompressionIterator(l)
		}
	}
	s.nextSerial = l.pageSerial

	for range compressMaxInspected {
		n := it.next()
		if n == nil {
			break
		}
		s.lastSerial, s.hasLast = n.serial, true
		if n.Compressed() {
			continue
		}
		if compressNode(n) {
			s.didCompress = true
		}
		break
	}
	if !it.done() {
		return true
	}

	if !s.verifying || s.didCompress {
		s.reset()
		s.verifying = true
		return true
	}
	s.reset()
	return false
}

// CompressDrain calls [List.CompressStep] until there is nothing left.
func (l *List) CompressDrain() {
	for l.CompressStep() {
	}
}

// CompressAll compresses each page once, like [List.CompressStep].
func (l *List) CompressAll() {
	it := newCompressionIterator(l)
	for n := it.next(); n != nil; n = it.next() {
		if !n.Compressed() {
			compressNode(n)
		}
	}
	l.compression.reset()
}

// compressNode compresses a page. It returns false and does nothing if that
// would not save memory.
func compressNode(n *Node) bool {
	if n.Compressed() {
		return false
	}
	encoded, ok := n.page.Compress()
	if !ok {
		return false
	}
	n.page.Discard()
	n.encoded = encoded
	return true
}

// MemoryStats is the memory of the pages of a list. It does not include nodes,
// the headers of pages, and the pages that are kept for reuse.
type MemoryStats struct {
	ResidentPages   int
	CompressedPages int

	// RawBytes are the bytes of the layouts of all pages.
	RawBytes int

	// ResidentRawBytes are the ones of pages that are not compressed.
	ResidentRawBytes int

	// DecommittedRawBytes are the ones of compressed pages.
	DecommittedRawBytes int

	// ResidentBackingBytes is what pages count for that is not compressed.
	// This can be more than ResidentRawBytes, because pooled pages can have a
	// smaller layout.
	ResidentBackingBytes int

	// EncodedBytes are the bytes of compressed pages.
	EncodedBytes int
}

// EstimatedResidentBytes estimates the memory that is used.
func (s MemoryStats) EstimatedResidentBytes() int { return s.ResidentBackingBytes + s.EncodedBytes }

// EstimatedSavings estimates the memory that compression saves.
func (s MemoryStats) EstimatedSavings() int { return max(0, s.DecommittedRawBytes-s.EncodedBytes) }

// MemoryStats returns the memory of the pages. This traverses the pages and
// does not decompress them.
func (l *List) MemoryStats() MemoryStats {
	var s MemoryStats
	for n := l.pages.first; n != nil; n = n.next {
		raw := n.page.TotalSize()
		backing := n.size()
		assert(backing >= raw)
		s.RawBytes += raw
		if n.Compressed() {
			s.CompressedPages++
			s.DecommittedRawBytes += raw
			s.ResidentBackingBytes += backing - raw
			s.EncodedBytes += len(n.encoded)
		} else {
			s.ResidentPages++
			s.ResidentRawBytes += raw
			s.ResidentBackingBytes += backing
		}
	}
	return s
}

// MemoryUsage is the memory of a list.
type MemoryUsage struct {
	Pages           int
	ResidentBytes   int // see [MemoryStats.EstimatedResidentBytes]
	CompressedPages int
	CompressedBytes int // a part of ResidentBytes
}

// MemoryUsage returns the memory of the list. This traverses the pages and
// does not decompress them.
func (l *List) MemoryUsage() MemoryUsage {
	s := l.MemoryStats()
	return MemoryUsage{
		Pages:           s.ResidentPages + s.CompressedPages,
		ResidentBytes:   s.EstimatedResidentBytes(),
		CompressedPages: s.CompressedPages,
		CompressedBytes: s.EncodedBytes,
	}
}

// CompressForTest compresses a page, even one that is in use, and reports
// whether it did. It is for tests of other packages that must see a page in a
// state that the list itself does not make.
func (n *Node) CompressForTest() bool { return compressNode(n) }
