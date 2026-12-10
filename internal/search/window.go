// Ported from Ghostty src/terminal/search/sliding_window.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package search implements incremental, case-insensitive substring search over
// terminal pages, viewports, screens and terminals.
package search

import (
	"encoding/binary"
	"math/bits"
	"slices"

	"github.com/akazwz/vtcore/internal/formatter"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

type direction uint8

const (
	dirForward direction = iota
	dirReverse
)

type windowMeta struct {
	node    *pagelist.Node
	serial  uint64
	rows    int
	cellMap []point.Coordinate
}

type appendResult struct {
	contentLen     int
	lastRowWrapped bool
}

// slidingWindow searches page nodes incrementally while pruning already
// searched pages and retaining enough overlap for cross-page matches.
type slidingWindow struct {
	data       circBuf[byte]
	meta       circBuf[windowMeta]
	chunkBuf   []pagelist.FlatChunk
	dataOffset int
	needle     []byte
	direction  direction
	overlapBuf []byte

	// text and spareMaps are reused for the pages that are appended: text
	// for the formatted page, which is copied into data, and spareMaps for
	// the cell maps of pages that were pruned. A search formats every page
	// of the scrollback, and without them most of its time went to the
	// garbage collector.
	text      []byte
	spareMaps [][]point.Coordinate

	// mapLen is the length of the cell map of the last page. A map for the
	// next page starts with that room: pages of a scrollback are much alike,
	// and a map that grows from nothing allocates about twice its size.
	mapLen int
}

// maxSpareMaps is the most cell maps kept for reuse. A window holds a few
// pages at a time.
const maxSpareMaps = 8

func newSlidingWindow(dir direction, needle string) slidingWindow {
	n := []byte(needle)
	if dir == dirReverse {
		slices.Reverse(n)
	}
	return slidingWindow{
		needle:     n,
		direction:  dir,
		overlapBuf: make([]byte, len(n)*2),
	}
}

func (w *slidingWindow) clearAndRetainCapacity() {
	for i := range w.meta.len() {
		w.spareMap(w.meta.at(i).cellMap)
	}
	w.meta.clear()
	w.data.clear()
	w.dataOffset = 0
}

// next returns the next match as a flattened highlight whose Chunks slice
// aliases internal storage and is valid until the next call to next or append.
func (w *slidingWindow) next() (pagelist.FlatHighlight, bool) {
	if len(w.needle) == 0 {
		return pagelist.FlatHighlight{}, false
	}

	dataLen := w.data.len()
	if dataLen < len(w.needle) {
		return pagelist.FlatHighlight{}, false
	}
	s := w.data.slices(w.dataOffset, dataLen-w.dataOffset)

	if idx := indexIgnoreCaseASCII(s[0], w.needle); idx >= 0 {
		return w.highlight(idx, len(w.needle)), true
	}

	if len(s[0]) > 0 && len(s[1]) > 0 {
		prefixLen := min(len(s[0]), len(w.needle)-1)
		prefix := s[0][len(s[0])-prefixLen:]
		suffixLen := min(len(s[1]), len(w.needle)-1)
		suffix := s[1][:suffixLen]
		overlapLen := prefixLen + suffixLen
		assert(overlapLen <= len(w.overlapBuf))
		copy(w.overlapBuf[:prefixLen], prefix)
		copy(w.overlapBuf[prefixLen:overlapLen], suffix)

		if idx := indexIgnoreCaseASCII(w.overlapBuf[:overlapLen], w.needle); idx >= 0 {
			return w.highlight(len(s[0])-prefixLen+idx, len(w.needle)), true
		}
	}

	if idx := indexIgnoreCaseASCII(s[1], w.needle); idx >= 0 {
		return w.highlight(len(s[0])+idx, len(w.needle)), true
	}

	// Single-byte needles need no overlap retention.
	if len(w.needle) == 1 {
		w.clearAndRetainCapacity()
		w.assertIntegrity()
		return pagelist.FlatHighlight{}, false
	}

	// Retain len(needle)-1 bytes for future cross-page overlap.
	neededTotal := len(w.needle) - 1
	saved := 0
	keptFromEnd := 0
	found := false
	for rev := 0; rev < w.meta.len(); rev++ {
		m := w.meta.at(w.meta.len() - 1 - rev)
		needed := neededTotal - saved
		if len(m.cellMap) >= needed {
			w.dataOffset = len(m.cellMap) - needed
			keptFromEnd = rev + 1
			found = true
			break
		}
		saved += len(m.cellMap)
	}
	if found {
		pruneCount := w.meta.len() - keptFromEnd
		if pruneCount > 0 {
			pruneDataLen := 0
			for i := 0; i < pruneCount; i++ {
				pruneDataLen += len(w.meta.at(i).cellMap)
			}
			w.deleteOldestMeta(pruneCount)
			w.data.deleteOldest(pruneDataLen)
		}
	} else {
		assert(saved < len(w.needle)-1)
	}

	w.dataOffset = w.data.len() - len(w.needle) + 1
	w.assertIntegrity()
	return pagelist.FlatHighlight{}, false
}

func (w *slidingWindow) highlight(startOffset, length int) pagelist.FlatHighlight {
	start := startOffset + w.dataOffset
	end := start + length - 1
	assert(start < w.data.len() && start+length <= w.data.len())

	w.chunkBuf = w.chunkBuf[:0]
	var result pagelist.FlatHighlight

	var (
		crossPageEndRows int
		brStart          = -1
		brConsumed       int
		pruneMeta        int
		pruneData        int
		metaConsumed     int
		foundStart       bool
	)

	for i := 0; i < w.meta.len(); i++ {
		m := w.meta.at(i)
		priorConsumed := metaConsumed
		metaConsumed += len(m.cellMap)

		metaI := start - priorConsumed
		if metaI >= len(m.cellMap) {
			continue
		}

		foundStart = true
		pruneMeta = i
		pruneData = priorConsumed

		endI := end - priorConsumed
		if endI < len(m.cellMap) {
			startMap := m.cellMap[metaI]
			endMap := m.cellMap[endI]
			result.TopX = startMap.X
			result.BottomX = endMap.X
			w.chunkBuf = append(w.chunkBuf, pagelist.FlatChunk{
				Node:   m.node,
				Serial: m.serial,
				Start:  startMap.Y,
				End:    endMap.Y + 1,
			})
		} else {
			startMap := m.cellMap[metaI]
			result.TopX = startMap.X
			w.chunkBuf = append(w.chunkBuf, pagelist.FlatChunk{
				Node:   m.node,
				Serial: m.serial,
				Start:  startMap.Y,
				End:    m.rows,
			})
			brStart = i + 1
			brConsumed = metaConsumed
		}
		break
	}
	assert(foundStart)

	if brStart >= 0 {
		foundEnd := false
		for i := brStart; i < w.meta.len(); i++ {
			m := w.meta.at(i)
			metaI := end - brConsumed
			if metaI >= len(m.cellMap) {
				w.chunkBuf = append(w.chunkBuf, pagelist.FlatChunk{
					Node:   m.node,
					Serial: m.serial,
					Start:  0,
					End:    m.rows,
				})
				brConsumed += len(m.cellMap)
				continue
			}

			endMap := m.cellMap[metaI]
			result.BottomX = endMap.X
			crossPageEndRows = m.rows
			w.chunkBuf = append(w.chunkBuf, pagelist.FlatChunk{
				Node:   m.node,
				Serial: m.serial,
				Start:  0,
				End:    endMap.Y + 1,
			})
			foundEnd = true
			break
		}
		assert(foundEnd)
	}

	w.dataOffset = start - pruneData + 1

	if pruneMeta > 0 {
		assert(w.meta.at(pruneMeta).node == w.chunkBuf[0].Node)
		w.deleteOldestMeta(pruneMeta)
		assert(pruneData > 0)
		w.data.deleteOldest(pruneData)
	}

	if w.direction == dirReverse {
		if len(w.chunkBuf) > 1 {
			slices.Reverse(w.chunkBuf)
			w.chunkBuf[0].Start = w.chunkBuf[0].End - 1
			w.chunkBuf[0].End = crossPageEndRows
			last := len(w.chunkBuf) - 1
			w.chunkBuf[last].End = w.chunkBuf[last].Start + 1
			w.chunkBuf[last].Start = 0
		} else {
			startY := w.chunkBuf[0].Start
			w.chunkBuf[0].Start = w.chunkBuf[0].End - 1
			w.chunkBuf[0].End = startY + 1
		}
		result.TopX, result.BottomX = result.BottomX, result.TopX
	}

	result.Chunks = w.chunkBuf
	return result
}

func (w *slidingWindow) append(node *pagelist.Node) appendResult {
	pg := node.PagePreservingState()
	lastRowWrapped := pg.Row(int(pg.Size.Rows) - 1).Wrap()
	return w.appendPage(node, pg, lastRowWrapped)
}

func (w *slidingWindow) appendIfWrapped(node *pagelist.Node) (appendResult, bool) {
	pg := node.PagePreservingState()
	lastRowWrapped := pg.Row(int(pg.Size.Rows) - 1).Wrap()
	if !lastRowWrapped {
		return appendResult{}, false
	}
	return w.appendPage(node, pg, lastRowWrapped), true
}

// deleteOldestMeta deletes the n oldest pages of meta, and keeps their cell
// maps for reuse.
func (w *slidingWindow) deleteOldestMeta(n int) {
	for i := range min(n, w.meta.len()) {
		w.spareMap(w.meta.at(i).cellMap)
	}
	w.meta.deleteOldest(n)
}

// spareMap keeps the cell map of a page that is no longer in the window for
// another page.
func (w *slidingWindow) spareMap(m []point.Coordinate) {
	if cap(m) > 0 && len(w.spareMaps) < maxSpareMaps {
		w.spareMaps = append(w.spareMaps, m[:0])
	}
}

// takeMap returns an empty cell map, with room if one was kept.
func (w *slidingWindow) takeMap() []point.Coordinate {
	n := len(w.spareMaps)
	if n == 0 {
		return nil
	}
	m := w.spareMaps[n-1]
	w.spareMaps[n-1] = nil
	w.spareMaps = w.spareMaps[:n-1]
	return m
}

func (w *slidingWindow) appendPage(node *pagelist.Node, pg *page.Page, lastRowWrapped bool) appendResult {
	meta := windowMeta{
		node:    node,
		serial:  node.Serial(),
		rows:    int(pg.Size.Rows),
		cellMap: w.takeMap(),
	}
	if cap(meta.cellMap) < w.mapLen {
		meta.cellMap = make([]point.Coordinate, 0, w.mapLen)
	}

	f := formatter.NewPage(pg, formatter.Options{
		Format: formatter.Plain,
		Unwrap: true,
		Trim:   true,
	})
	f.Points = &meta.cellMap
	written, _ := f.Append(w.text[:0])
	assert(len(meta.cellMap) == len(written))
	w.mapLen = len(meta.cellMap) + 1
	// written is copied into data below; its memory is for the next page.
	defer func() { w.text = written[:0] }()

	if !lastRowWrapped {
		written = append(written, '\n')
		last := point.Coordinate{}
		if len(meta.cellMap) > 0 {
			last = meta.cellMap[len(meta.cellMap)-1]
		}
		meta.cellMap = append(meta.cellMap, last)
	}

	if len(written) == 0 {
		w.spareMap(meta.cellMap)
		w.assertIntegrity()
		return appendResult{contentLen: 0, lastRowWrapped: lastRowWrapped}
	}

	if w.direction == dirReverse {
		slices.Reverse(written)
		slices.Reverse(meta.cellMap)
	}

	w.data.ensureUnusedCapacity(len(written))
	w.meta.ensureUnusedCapacity(1)
	if cap(w.chunkBuf) < w.meta.cap() {
		w.chunkBuf = make([]pagelist.FlatChunk, 0, w.meta.cap())
	}

	w.data.appendSlice(written)
	w.meta.append(meta)

	w.assertIntegrity()
	return appendResult{
		contentLen:     len(written),
		lastRowWrapped: lastRowWrapped,
	}
}

// testChangeNeedle replaces the needle with another of the exact same length.
func (w *slidingWindow) testChangeNeedle(needle string) {
	assert(len(needle) == len(w.needle))
	copy(w.needle, needle)
}

func (w *slidingWindow) assertIntegrity() {
	if !page.SlowChecks {
		return
	}
	dataLen := 0
	for i := 0; i < w.meta.len(); i++ {
		dataLen += len(w.meta.at(i).cellMap)
	}
	assert(dataLen == w.data.len())
	assert(w.data.len() == 0 || w.dataOffset < w.data.len())
}

func asciiLower(b byte) byte {
	if 'A' <= b && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

// indexIgnoreCaseASCII finds needle in haystack using ASCII-only case folding,
// matching Zig's std.ascii.findIgnoreCase so byte lengths always match.
//
// Eight starts are tested at a time for the first byte: a letter in either
// case, another byte as it is. Each candidate is then compared in full.
func indexIgnoreCaseASCII(haystack, needle []byte) int {
	n := len(needle)
	if n == 0 {
		return 0
	}
	if n > len(haystack) {
		return -1
	}
	first := asciiLower(needle[0])
	var fold uint64
	if 'a' <= first && first <= 'z' {
		fold = 0x20 * ones
	}
	want := uint64(first) * ones
	limit := len(haystack) - n
	i := 0
	for ; i+8 <= limit+1; i += 8 {
		v := (binary.LittleEndian.Uint64(haystack[i:]) | fold) ^ want
		// The high bit of each byte that is zero, and maybe of others after
		// one that is 1: those are tested and fail.
		for m := (v - ones) &^ v & (0x80 * ones); m != 0; m &= m - 1 {
			if k := i + bits.TrailingZeros64(m)/8; matchesAt(haystack[k:k+n], needle) {
				return k
			}
		}
	}
	for ; i <= limit; i++ {
		if asciiLower(haystack[i]) == first && matchesAt(haystack[i:i+n], needle) {
			return i
		}
	}
	return -1
}

const ones = 0x0101010101010101

// matchesAt reports whether a and needle, of the same length, are equal under
// ASCII case folding.
func matchesAt(a, needle []byte) bool {
	a = a[:len(needle)]
	for j, c := range needle {
		if asciiLower(a[j]) != asciiLower(c) {
			return false
		}
	}
	return true
}

// equalIgnoreCaseASCII reports whether a and b are equal under ASCII-only case folding.
func equalIgnoreCaseASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if asciiLower(a[i]) != asciiLower(b[i]) {
			return false
		}
	}
	return true
}
