// Ported from Ghostty src/terminal/search/viewport.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package search

import (
	"slices"

	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
)

// Viewport searches for a substring within the pages covering the viewport,
// caching a fingerprint so unchanged viewports are not re-searched.
type Viewport struct {
	window      slidingWindow
	fingerprint viewportFingerprint

	// TrackActiveDirty enables active-area dirty tracking. When false
	// (default), a viewport overlapping the active area is always re-searched.
	// When true, an overlapping viewport is only re-searched when ActiveDirty
	// is true, which Update resets to false.
	TrackActiveDirty bool
	ActiveDirty      bool
}

// NewViewport initializes a viewport search for needle.
func NewViewport(needle string) *Viewport {
	return &Viewport{
		window: newSlidingWindow(dirForward, needle),
	}
}

// Reset clears the fingerprint and window so the next Update always re-searches.
func (v *Viewport) Reset() {
	v.fingerprint.clearAndRetainCapacity()
	v.window.clearAndRetainCapacity()
}

// Needle returns the needle this search is using.
func (v *Viewport) Needle() string {
	assert(v.window.direction == dirForward)
	return string(v.window.needle)
}

// Update refreshes the sliding window if the viewport changed (or overlaps a
// dirty active area). Returns true if a re-search is needed.
func (v *Viewport) Update(list *pagelist.List) bool {
	if !v.fingerprint.update(list) {
		checkActive := true
		if v.TrackActiveDirty {
			if !v.ActiveDirty {
				checkActive = false
			} else {
				v.ActiveDirty = false
			}
		}

		overlapsActive := false
		if checkActive {
			activeTL := list.TopLeft(point.Active)
			activeBR, _ := list.BottomRight(point.Active)
			for _, entry := range v.fingerprint.entries {
				if entry.node == activeTL.Node || entry.node == activeBR.Node {
					overlapsActive = true
					break
				}
			}
		}

		if !overlapsActive {
			return false
		}
	}

	if v.TrackActiveDirty {
		v.ActiveDirty = false
	}

	v.window.clearAndRetainCapacity()

	entries := v.fingerprint.entries
	if len(entries) == 0 {
		return true
	}

	overlapLen := max(0, len(v.window.needle)-1)
	added := 0
	for node := entries[0].node.Prev(); node != nil; node = node.Prev() {
		appended, ok := v.window.appendIfWrapped(node)
		if !ok {
			break
		}
		added += appended.contentLen
		if added >= overlapLen {
			break
		}
	}

	var endAppend appendResult
	for _, entry := range entries {
		endAppend = v.window.append(entry.node)
	}

	if endAppend.lastRowWrapped {
		end := entries[len(entries)-1].node
		added = 0
		for node := end.Next(); node != nil; node = node.Next() {
			appended := v.window.append(node)
			added += appended.contentLen
			if added >= overlapLen {
				break
			}
			if !appended.lastRowWrapped {
				break
			}
		}
	}

	return true
}

// Next returns the next match in the viewport window.
func (v *Viewport) Next() (pagelist.FlatHighlight, bool) {
	return v.window.next()
}

type fingerprintEntry struct {
	node   *pagelist.Node
	serial uint64
}

type viewportFingerprint struct {
	entries []fingerprintEntry
}

func (f *viewportFingerprint) clearAndRetainCapacity() {
	f.entries = f.entries[:0]
}

func (f *viewportFingerprint) update(pages *pagelist.List) bool {
	if cap(f.entries) < pages.Rows() {
		f.entries = slices.Grow(f.entries, pages.Rows()-len(f.entries))
	}

	oldLen := len(f.entries)
	changed := false

	i := 0
	it := pages.PageIterator(pagelist.RightDown, point.Point{Tag: point.Viewport}, nil)
	for chunk, ok := it.Next(); ok; chunk, ok = it.Next() {
		entry := fingerprintEntry{
			node:   chunk.Node,
			serial: chunk.Node.Serial(),
		}
		if !changed {
			changed = i >= oldLen ||
				f.entries[i].node != entry.node ||
				f.entries[i].serial != entry.serial
		}
		if i < len(f.entries) {
			f.entries[i] = entry
		} else {
			f.entries = append(f.entries, entry)
		}
		i++
	}

	f.entries = f.entries[:i]
	return changed || i != oldLen
}
