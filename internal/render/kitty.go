// Ported from Ghostty src/terminal/render.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package render

import (
	"cmp"
	"math"
	"slices"

	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/terminal"
)

// ImageProtocol identifies which image protocol produced an [ImagePlacement].
type ImageProtocol uint8

const (
	ImageProtocolKitty ImageProtocol = iota
)

// ImageLayer is where an image is drawn relative to cell backgrounds and text.
type ImageLayer uint8

const (
	ImageLayerBelowBackground ImageLayer = iota
	ImageLayerBelowText
	ImageLayerAboveText
)

// ImageLayerFromZ returns the layer corresponding to a Kitty graphics z-index.
func ImageLayerFromZ(z int32) ImageLayer {
	switch {
	case z < math.MinInt32/2:
		return ImageLayerBelowBackground
	case z < 0:
		return ImageLayerBelowText
	default:
		return ImageLayerAboveText
	}
}

// KittyPlacementKind describes how a Kitty graphics placement was positioned.
type KittyPlacementKind uint8

const (
	KittyVirtual KittyPlacementKind = iota
	KittyRelative
	KittyFixed
)

// KittyPlacement holds Kitty-specific fields of an [ImagePlacement].
type KittyPlacement struct {
	Kind        KittyPlacementKind
	PlacementID uint32
}

// ImagePlacement describes one image rectangle to draw relative to the viewport.
type ImagePlacement struct {
	Protocol        ImageProtocol
	Kitty           KittyPlacement
	ImageID         uint32
	ImageGeneration uint64
	Layer           ImageLayer
	Z               int32
	X, Y            int32
	Cols, Rows      uint32
	OffsetX         uint32
	OffsetY         uint32
	Width, Height   uint32
	SourceX         uint32
	SourceY         uint32
	SourceWidth     uint32
	SourceHeight    uint32
	// Pending: the image's pixels are not here yet (a snapshot's, which
	// follow it); where it goes is known, what it shows is not.
	Pending bool
}

// PlaceholderState tracks resolution of a Kitty placeholder cell run.
type PlaceholderState uint8

const (
	PlaceholderStale PlaceholderState = iota
	PlaceholderHidden
	PlaceholderVisible
)

// PlaceholderGeometry holds resolved draw geometry for a visible placeholder run.
type PlaceholderGeometry struct {
	ImageGeneration uint64
	OffsetX         uint32
	OffsetY         uint32
	Width, Height   uint32
	SourceX         uint32
	SourceY         uint32
	SourceWidth     uint32
	SourceHeight    uint32
	Pending         bool
}

// Placeholder is a run of neighboring Kitty graphics placeholder cells in one row.
type Placeholder struct {
	X, Width    int
	ImageID     uint32
	PlacementID uint32
	Row, Col    uint32

	State     PlaceholderState
	HasTarget bool
	Target    graphics.PlacementKey
	Geometry  PlaceholderGeometry
}

// ImagePlacementIterator iterates over all visible image placements captured by
// the last update (virtual placeholder runs first, then fixed/relative placements).
type ImagePlacementIterator struct {
	rows          []Row
	viewportYBase int
	placed        []ImagePlacement
	y             int
	i             int
}

// Next returns the next visible [ImagePlacement].
func (it *ImagePlacementIterator) Next() (ImagePlacement, bool) {
	for it.y < len(it.rows) {
		runs := it.rows[it.y].Placeholders
		for it.i < len(runs) {
			run := &runs[it.i]
			it.i++
			if run.State != PlaceholderVisible {
				continue
			}
			g := run.Geometry
			return ImagePlacement{
				Protocol: ImageProtocolKitty,
				Kitty: KittyPlacement{
					Kind:        KittyVirtual,
					PlacementID: run.PlacementID,
				},
				ImageID:         run.ImageID,
				ImageGeneration: g.ImageGeneration,
				Layer:           ImageLayerBelowText,
				Z:               -1,
				X:               int32(run.X),
				Y:               int32(it.viewportYBase + it.y),
				Cols:            uint32(run.Width),
				Rows:            1,
				OffsetX:         g.OffsetX,
				OffsetY:         g.OffsetY,
				Width:           g.Width,
				Height:          g.Height,
				SourceX:         g.SourceX,
				SourceY:         g.SourceY,
				SourceWidth:     g.SourceWidth,
				SourceHeight:    g.SourceHeight,
				Pending:         g.Pending,
			}, true
		}
		it.y++
		it.i = 0
	}

	if it.i >= len(it.placed) {
		return ImagePlacement{}, false
	}
	p := it.placed[it.i]
	it.i++
	return p, true
}

// ImagePlacementIterator returns an iterator over all image placements found by
// the last update. It reads only State-owned memory.
func (s *State) ImagePlacementIterator() ImagePlacementIterator {
	rng := s.RowDataRange()
	return ImagePlacementIterator{
		rows:          s.RowData[rng.Start:rng.End],
		viewportYBase: s.ViewportY(rng.Start),
		placed:        s.kitty.placed,
	}
}

// ImagePlacementsGeneration returns a counter that changes whenever an update
// may have changed the output of [State.ImagePlacementIterator].
func (s *State) ImagePlacementsGeneration() uint64 {
	return s.kitty.placementsGeneration
}

type kittyData struct {
	generation uint64
	widthPx    uint32
	heightPx   uint32
	rows, cols int
	dirty      uint64
	stale      bool

	roots          []kittyRoot
	virtualAnchors uint32
	chunks         []kittyChunk
	placed         []ImagePlacement
	placedPrev     []ImagePlacement
	keyBuf         []graphics.PlacementKey

	placementsGeneration uint64
}

type kittyAnchorKind uint8

const (
	anchorPin kittyAnchorKind = iota
	anchorVirtual
)

type kittyAnchor struct {
	kind    kittyAnchorKind
	virtual graphics.PlacementKey
	pin     *pagelist.Pin
}

type kittyRoot struct {
	anchor           kittyAnchor
	horizontalOffset int32
	verticalOffset   int32
	placement        ImagePlacement
}

type kittyChunk struct {
	node  *pagelist.Node
	start int
	index int
}

func (s *State) updateKitty(t *terminal.Terminal, redraw, anyDirty bool) {
	storage := t.Screens.Active().KittyImages
	rootsStale := s.kitty.generation != storage.Generation() ||
		s.kitty.widthPx != t.WidthPx ||
		s.kitty.heightPx != t.HeightPx ||
		(redraw && (s.kitty.rows != s.Rows || s.kitty.cols != s.Cols))

	if !rootsStale && !s.kitty.stale {
		if len(s.kitty.roots) == 0 {
			return
		}
		if !redraw && s.kitty.dirty == storage.Dirty() &&
			!(anyDirty && s.kitty.virtualAnchors > 0) {
			return
		}
	}

	s.updateKittySlow(t, rootsStale)
}

func (s *State) updateKittySlow(t *terminal.Terminal, rootsStale bool) {
	storage := t.Screens.Active().KittyImages
	if rootsStale {
		s.kitty.generation = storage.Generation()
		s.kitty.widthPx = t.WidthPx
		s.kitty.heightPx = t.HeightPx
		s.kitty.rows = s.Rows
		s.kitty.cols = s.Cols
		s.rebuildRoots(t)
	}

	runsChanged := s.kitty.stale
	if rootsStale || s.kitty.stale {
		s.kitty.stale = false
		cellWidth := t.WidthPx / uint32(s.Cols)
		cellHeight := t.HeightPx / uint32(s.Rows)
		rng := s.RowDataRange()
		for idx := rng.Start; idx < rng.End; idx++ {
			r := &s.RowData[idx]
			for i := range r.Placeholders {
				run := &r.Placeholders[i]
				if !rootsStale && run.State != PlaceholderStale {
					continue
				}
				runsChanged = true
				resolvePlaceholder(storage, r.Pin, run, cellWidth, cellHeight)
			}
		}
	}

	s.placeRoots()
	s.kitty.dirty = storage.Dirty()

	if runsChanged || !slices.Equal(s.kitty.placed, s.kitty.placedPrev) {
		s.kitty.placementsGeneration++
	}
}

func (s *State) placeRoots() {
	s.kitty.placed, s.kitty.placedPrev = s.kitty.placedPrev, s.kitty.placed
	s.kitty.placed = s.kitty.placed[:0]
	if len(s.kitty.roots) == 0 {
		return
	}

	rng := s.RowDataRange()
	captured := s.RowData[rng.Start:rng.End]
	capturedLen := len(captured)
	viewportYBase := s.ViewportY(rng.Start)

	s.kitty.chunks = s.kitty.chunks[:0]
	if int(s.kitty.virtualAnchors) < len(s.kitty.roots) {
		for i := range captured {
			pin := captured[i].Pin
			if i > 0 && captured[i-1].Pin.Node == pin.Node {
				continue
			}
			s.kitty.chunks = append(s.kitty.chunks, kittyChunk{
				node:  pin.Node,
				start: pin.Y,
				index: i,
			})
		}
	}

	for _, root := range s.kitty.roots {
		p := root.placement

		var originX, originY int64
		switch root.anchor.kind {
		case anchorVirtual:
			key := root.anchor.virtual
			found := false
			for y := range captured {
				for _, run := range captured[y].Placeholders {
					if !run.HasTarget || run.Target != key {
						continue
					}
					if !found {
						originX = int64(run.X)
						originY = int64(y)
						found = true
					} else {
						originX = min(originX, int64(run.X))
						originY = min(originY, int64(y))
					}
				}
			}
			if !found {
				continue
			}

		case anchorPin:
			pin := root.anchor.pin
			if pin.Garbage {
				continue
			}
			y, ok := rowIndexOfPin(s.kitty.chunks, *pin, capturedLen, p.Rows, root.verticalOffset)
			if !ok {
				continue
			}
			originX = int64(pin.X)
			originY = int64(y)
		}

		x := originX + int64(root.horizontalOffset)
		y := originY + int64(root.verticalOffset)
		if y+int64(p.Rows)-1 < 0 || y >= int64(capturedLen) {
			continue
		}
		if x+int64(p.Cols)-1 < 0 || x >= int64(s.Cols) {
			continue
		}

		vy := int64(viewportYBase) + y
		if x < math.MinInt32 || x > math.MaxInt32 || vy < math.MinInt32 || vy > math.MaxInt32 {
			continue
		}

		positioned := p
		positioned.X = int32(x)
		positioned.Y = int32(vy)
		s.kitty.placed = append(s.kitty.placed, positioned)
	}
}

func rowIndexOfPin(
	chunks []kittyChunk,
	pin pagelist.Pin,
	capturedLen int,
	rows uint32,
	verticalOffset int32,
) (int, bool) {
	if len(chunks) == 0 {
		return 0, false
	}

	for _, c := range chunks {
		if c.node != pin.Node {
			continue
		}
		return c.index + pin.Y - c.start, true
	}

	reach := int(rows) - 1 + max(0, int(verticalOffset))
	first := chunks[0]
	bottom := first.index - first.start - 1
	for n := first.node.Prev(); n != nil; n = n.Prev() {
		if bottom < -reach {
			break
		}
		top := bottom - (n.Rows() - 1)
		if n == pin.Node {
			return top + pin.Y, true
		}
		bottom = top - 1
	}

	if verticalOffset >= 0 {
		return 0, false
	}
	last := chunks[len(chunks)-1]
	top := last.index - last.start + last.node.Rows()
	for n := last.node.Next(); n != nil; n = n.Next() {
		if top+int(verticalOffset) >= capturedLen {
			break
		}
		if n == pin.Node {
			return top + pin.Y, true
		}
		top += n.Rows()
	}

	return 0, false
}

func comparePlacementKey(a, b graphics.PlacementKey) int {
	if c := cmp.Compare(a.Image, b.Image); c != 0 {
		return c
	}
	if a.ID.External != b.ID.External {
		if a.ID.External {
			return -1
		}
		return 1
	}
	return cmp.Compare(a.ID.ID, b.ID.ID)
}

func (s *State) rebuildRoots(t *terminal.Terminal) {
	storage := t.Screens.Active().KittyImages
	s.kitty.roots = s.kitty.roots[:0]
	s.kitty.virtualAnchors = 0

	placements := storage.Placements()
	if len(placements) == 0 {
		return
	}

	// Collect and sort keys so root ordering is deterministic across rebuilds
	// despite Go's randomized map iteration order.
	s.kitty.keyBuf = s.kitty.keyBuf[:0]
	for k := range placements {
		s.kitty.keyBuf = append(s.kitty.keyBuf, k)
	}
	if len(s.kitty.keyBuf) > 1 {
		slices.SortFunc(s.kitty.keyBuf, comparePlacementKey)
	}

	for _, key := range s.kitty.keyBuf {
		p := placements[key]
		var root kittyRoot
		switch {
		case p.Pin != nil:
			tmpl, ok := placementTemplate(storage, t, key, p, KittyFixed)
			if !ok {
				continue
			}
			root = kittyRoot{
				anchor:    kittyAnchor{kind: anchorPin, pin: p.Pin},
				placement: tmpl,
			}

		case p.Relative != nil:
			chain, ok := storage.ResolveChain(*p.Relative)
			if !ok {
				continue
			}
			tmpl, ok := placementTemplate(storage, t, key, p, KittyRelative)
			if !ok {
				continue
			}
			var anchor kittyAnchor
			if chain.Root.Virtual() {
				anchor = kittyAnchor{kind: anchorVirtual, virtual: chain.RootKey}
			} else {
				assert(chain.Root.Pin != nil)
				anchor = kittyAnchor{kind: anchorPin, pin: chain.Root.Pin}
			}
			root = kittyRoot{
				anchor:           anchor,
				horizontalOffset: chain.H,
				verticalOffset:   chain.V,
				placement:        tmpl,
			}

		default:
			// Virtual placements are reported via per-row placeholder runs.
			continue
		}

		s.kitty.roots = append(s.kitty.roots, root)
		if root.anchor.kind == anchorVirtual {
			s.kitty.virtualAnchors++
		}
	}
}

func placementTemplate(
	storage *graphics.Storage,
	t *terminal.Terminal,
	key graphics.PlacementKey,
	p graphics.Placement,
	kind KittyPlacementKind,
) (ImagePlacement, bool) {
	img := storage.ImageByID(key.Image)
	if img == nil {
		return ImagePlacement{}, false
	}

	geo := graphics.Geometry{
		Cols:   t.Cols,
		Rows:   t.Rows,
		Width:  t.WidthPx,
		Height: t.HeightPx,
	}
	cols, rows := p.GridSize(img, geo)
	if cols == 0 || rows == 0 {
		return ImagePlacement{}, false
	}
	destW, destH := p.PixelSize(img, geo)
	if destW == 0 || destH == 0 {
		return ImagePlacement{}, false
	}
	offX, offY := p.CellOffset(geo)
	src := p.SourceRect(img)

	var placementID uint32
	if key.ID.External {
		placementID = key.ID.ID
	}
	return ImagePlacement{
		Protocol: ImageProtocolKitty,
		Kitty: KittyPlacement{
			Kind:        kind,
			PlacementID: placementID,
		},
		ImageID:         key.Image,
		ImageGeneration: img.Generation,
		Layer:           ImageLayerFromZ(p.Z),
		Z:               p.Z,
		Cols:            cols,
		Rows:            rows,
		OffsetX:         offX,
		OffsetY:         offY,
		Width:           destW,
		Height:          destH,
		SourceX:         src.X,
		SourceY:         src.Y,
		SourceWidth:     src.Width,
		SourceHeight:    src.Height,
		Pending:         img.RenderData().Pending(),
	}, true
}

func resolvePlaceholder(
	storage *graphics.Storage,
	rowPin pagelist.Pin,
	run *Placeholder,
	cellWidth, cellHeight uint32,
) {
	run.State = PlaceholderHidden
	run.HasTarget = false
	run.Target = graphics.PlacementKey{}

	targetKey, targetPlacement, ok := storage.PlaceholderTarget(run.ImageID, run.PlacementID)
	if !ok {
		return
	}
	run.HasTarget = true
	run.Target = targetKey

	img := storage.ImageByID(run.ImageID)
	if img == nil {
		return
	}
	if cellWidth == 0 || cellHeight == 0 {
		return
	}

	pin := rowPin
	pin.X = run.X
	vr := graphics.VirtualRun{
		Pin:         pin,
		ImageID:     run.ImageID,
		PlacementID: run.PlacementID,
		Col:         run.Col,
		Row:         run.Row,
		Width:       uint32(run.Width),
		Height:      1,
	}
	rp, err := vr.Render(targetPlacement, img, cellWidth, cellHeight)
	if err != nil {
		return
	}
	if rp.DestWidth == 0 || rp.DestHeight == 0 {
		return
	}

	run.Geometry = PlaceholderGeometry{
		ImageGeneration: img.Generation,
		OffsetX:         rp.OffsetX,
		OffsetY:         rp.OffsetY,
		Width:           rp.DestWidth,
		Height:          rp.DestHeight,
		SourceX:         rp.Source.X,
		SourceY:         rp.Source.Y,
		SourceWidth:     rp.Source.Width,
		SourceHeight:    rp.Source.Height,
		Pending:         img.RenderData().Pending(),
	}
	run.State = PlaceholderVisible
}

type placeholderDecoder struct {
	list   *[]Placeholder
	stale  *bool
	hasRun bool
	run    graphics.IncompleteRun
	start  int
	end    int
}

func (d *placeholderDecoder) feed(x int, style page.Style, cps []uint32) {
	curr := graphics.NewIncompleteRun(style, cps)
	if d.hasRun {
		if x == d.end && d.run.Append(curr) {
			d.end++
			return
		}
		d.flush()
	}
	d.run = curr.Start()
	d.hasRun = true
	d.start = x
	d.end = x + 1
}

func (d *placeholderDecoder) flush() {
	if !d.hasRun {
		return
	}
	d.hasRun = false
	*d.stale = true
	*d.list = append(*d.list, Placeholder{
		X:           d.start,
		Width:       int(d.run.Width),
		ImageID:     d.run.ImageID(),
		PlacementID: d.run.PlacementID(),
		Row:         d.run.Row(),
		Col:         d.run.Col(),
		State:       PlaceholderStale,
	})
}
