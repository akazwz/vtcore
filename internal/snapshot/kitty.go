// Ported from Ghostty src/terminal/snapshot/kitty.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"bytes"
	"cmp"
	"errors"
	"io"
	"math"
	"slices"

	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/point"
	"github.com/akazwz/vtcore/internal/screen"
)

// ErrUnexpectedKittyKey means a Kitty graphics record names an unknown or mismatched screen key.
var ErrUnexpectedKittyKey = errors.New("snapshot: unexpected kitty screen key")

func encodeKittyKey(w *bytes.Buffer, key screen.Key) error {
	return writeU16(w, uint16(key))
}

func decodeKittyKey(r io.Reader) (screen.Key, error) {
	raw, err := readU16(r)
	if err != nil {
		return 0, err
	}
	if raw > uint16(screen.Alternate) {
		return 0, ErrUnexpectedKittyKey
	}
	return screen.Key(raw), nil
}

func encodeKittyFormat(f graphics.Format) byte {
	switch f {
	case graphics.RGB:
		return 0
	case graphics.RGBA:
		return 1
	case graphics.PNG:
		return 2
	case graphics.GrayAlpha:
		return 3
	case graphics.Gray:
		return 4
	default:
		return 1
	}
}

func decodeKittyFormat(raw byte) (graphics.Format, bool) {
	switch raw {
	case 0:
		return graphics.RGB, true
	case 1:
		return graphics.RGBA, true
	case 2:
		return graphics.PNG, true
	case 3:
		return graphics.GrayAlpha, true
	case 4:
		return graphics.Gray, true
	default:
		return 0, false
	}
}

func encodeKittyCompression(c graphics.Compression) byte {
	switch c {
	case graphics.NoCompression:
		return 0
	case graphics.Zlib:
		return 1
	default:
		return 0
	}
}

func decodeKittyCompression(raw byte) (graphics.Compression, bool) {
	switch raw {
	case 0:
		return graphics.NoCompression, true
	case 1:
		return graphics.Zlib, true
	default:
		return 0, false
	}
}

func kittyImageFlagsByte(img *graphics.Image) byte {
	var b byte
	if img.Transient {
		b |= 1 << 0
	}
	if img.ImplicitID {
		b |= 1 << 1
	}
	return b
}

func kittyImageLen(width, height uint32, format graphics.Format) (int, bool) {
	if width == 0 || height == 0 || format == graphics.PNG {
		return 0, false
	}
	var bpp uint64
	switch format {
	case graphics.Gray:
		bpp = 1
	case graphics.GrayAlpha:
		bpp = 2
	case graphics.RGB:
		bpp = 3
	case graphics.RGBA:
		bpp = 4
	default:
		return 0, false
	}
	pixels := uint64(width) * uint64(height)
	if pixels > uint64(math.MaxInt)/bpp {
		return 0, false
	}
	return int(pixels * bpp), true
}

type kittyRootPin struct {
	node    *pagelist.Node
	ordinal uint32
	y, x    uint16
}

type plannedPlacement struct {
	key       graphics.PlacementKey
	placement graphics.Placement
	depth     uint32
	root      *kittyRootPin
}

func comparePlacementKey(a, b graphics.PlacementKey) int {
	if c := cmp.Compare(a.Image, b.Image); c != 0 {
		return c
	}
	var aTag, bTag uint8
	if a.ID.External {
		aTag = 1
	}
	if b.ID.External {
		bTag = 1
	}
	if c := cmp.Compare(aTag, bTag); c != 0 {
		return c
	}
	return cmp.Compare(a.ID.ID, b.ID.ID)
}

type payloadStage uint8

const (
	stageViewport payloadStage = iota
	stageHistory
	stageRemaining
)

type plannedPayload struct {
	image      *graphics.Image
	frame      uint32
	stage      payloadStage
	node       *pagelist.Node
	ordinal    uint32
	displayed  bool
	imageIndex uint32
}

func (p plannedPayload) bytes() []byte {
	b, ok := p.image.FrameData(p.frame)
	if !ok {
		panic("snapshot: planned payload missing frame data")
	}
	return b
}

func comparePlannedPayload(a, b plannedPayload) int {
	if c := cmp.Compare(a.stage, b.stage); c != 0 {
		return c
	}
	if a.ordinal != b.ordinal {
		return cmp.Compare(b.ordinal, a.ordinal) // descending (newest history page first)
	}
	if a.displayed != b.displayed {
		if a.displayed {
			return -1
		}
		return 1
	}
	if c := cmp.Compare(a.imageIndex, b.imageIndex); c != 0 {
		return c
	}
	return cmp.Compare(a.frame, b.frame)
}

type kittyScreenPlan struct {
	screen         *screen.Screen
	key            screen.Key
	images         []*graphics.Image
	resident       []plannedPlacement
	history        []plannedPlacement
	historyNext    int
	firstResident  uint32
	payloads       []plannedPayload
	historyStart   int
	historyEnd     int
	payloadNext    int
}

func newKittyScreenPlan(s *screen.Screen, key screen.Key) *kittyScreenPlan {
	st := s.KittyImages
	if st == nil || (len(st.Images()) == 0 && st.Loading() == nil) {
		return nil
	}

	images := make([]*graphics.Image, 0, len(st.Images()))
	for _, img := range st.Images() {
		images = append(images, img)
	}
	slices.SortFunc(images, func(a, b *graphics.Image) int {
		if c := cmp.Compare(a.Generation, b.Generation); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})

	ordinals := make(map[*pagelist.Node]uint32)
	firstResNode := s.Pages.TopLeft(point.Active).Node
	var firstResident uint32
	var ord uint32
	for n := s.Pages.First(); n != nil; n = n.Next() {
		if n == firstResNode {
			firstResident = ord
		}
		ordinals[n] = ord
		ord++
	}

	var resident, history []plannedPlacement
	for k, p := range st.Placements() {
		pl, ok := planKittyPlacement(st, ordinals, k, p)
		if !ok {
			continue
		}
		if pl.root != nil && pl.root.ordinal < firstResident {
			history = append(history, pl)
		} else {
			resident = append(resident, pl)
		}
	}
	slices.SortFunc(resident, func(a, b plannedPlacement) int {
		if c := cmp.Compare(a.depth, b.depth); c != 0 {
			return c
		}
		return comparePlacementKey(a.key, b.key)
	})
	slices.SortFunc(history, func(a, b plannedPlacement) int {
		if a.root.ordinal != b.root.ordinal {
			return cmp.Compare(b.root.ordinal, a.root.ordinal)
		}
		if c := cmp.Compare(a.depth, b.depth); c != 0 {
			return c
		}
		return comparePlacementKey(a.key, b.key)
	})

	payloads := planKittyPayloads(s, images, resident, history)
	historyStart := len(payloads)
	for i, pl := range payloads {
		if pl.stage != stageViewport {
			historyStart = i
			break
		}
	}
	historyEnd := len(payloads)
	for i := historyStart; i < len(payloads); i++ {
		if payloads[i].stage != stageHistory {
			historyEnd = i
			break
		}
	}

	return &kittyScreenPlan{
		screen:        s,
		key:           key,
		images:        images,
		resident:      resident,
		history:       history,
		firstResident: firstResident,
		payloads:      payloads,
		historyStart:  historyStart,
		historyEnd:    historyEnd,
		payloadNext:   historyStart,
	}
}

func planKittyPlacement(
	st *graphics.Storage,
	ordinals map[*pagelist.Node]uint32,
	key graphics.PlacementKey,
	p graphics.Placement,
) (plannedPlacement, bool) {
	var depth uint32
	cur := p
	placements := st.Placements()
	for {
		if cur.Relative != nil {
			depth++
			if int(depth) > len(placements) {
				return plannedPlacement{}, false
			}
			parent, ok := placements[cur.Relative.Parent]
			if !ok {
				return plannedPlacement{}, false
			}
			cur = parent
			continue
		}
		if cur.Pin == nil {
			return plannedPlacement{
				key:       key,
				placement: p,
				depth:     depth,
				root:      nil,
			}, true
		}
		if cur.Pin.Garbage {
			return plannedPlacement{}, false
		}
		ord, ok := ordinals[cur.Pin.Node]
		if !ok {
			return plannedPlacement{}, false
		}
		return plannedPlacement{
			key:       key,
			placement: p,
			depth:     depth,
			root: &kittyRootPin{
				node:    cur.Pin.Node,
				ordinal: ord,
				y:       uint16(cur.Pin.Y),
				x:       uint16(cur.Pin.X),
			},
		}, true
	}
}

func planKittyPayloads(
	s *screen.Screen,
	images []*graphics.Image,
	resident []plannedPlacement,
	history []plannedPlacement,
) []plannedPayload {
	type where struct {
		stage   payloadStage
		node    *pagelist.Node
		ordinal uint32
	}
	placed := make(map[uint32]where)

	groups := []struct {
		items []plannedPlacement
		stage payloadStage
	}{
		{resident, stageRemaining},
		{history, stageHistory},
	}
	for _, g := range groups {
		for _, pl := range g.items {
			var cand where
			if pl.root == nil {
				cand = where{stage: stageViewport}
			} else {
				pin := pagelist.Pin{
					Node: pl.root.node,
					Y:    int(pl.root.y),
					X:    int(pl.root.x),
				}
				if _, ok := s.Pages.PointFromPin(point.Viewport, pin); ok {
					cand = where{stage: stageViewport}
				} else if g.stage == stageHistory {
					cand = where{stage: stageHistory, node: pl.root.node, ordinal: pl.root.ordinal}
				} else {
					cand = where{stage: stageRemaining}
				}
			}
			prev, exists := placed[pl.key.Image]
			if !exists || cand.stage < prev.stage {
				placed[pl.key.Image] = cand
			}
		}
	}

	var result []plannedPayload
	for idx, img := range images {
		w, ok := placed[img.ID]
		if !ok {
			w = where{stage: stageRemaining}
		}
		displayed := uint32(1)
		frameCount := uint32(1)
		if img.Animation != nil {
			displayed = uint32(img.Animation.Current + 1)
			frameCount = uint32(len(img.Animation.Frames) + 1)
		}
		for frame := uint32(1); frame <= frameCount; frame++ {
			if _, present := img.FrameData(frame); !present {
				continue
			}
			result = append(result, plannedPayload{
				image:      img,
				frame:      frame,
				stage:      w.stage,
				node:       w.node,
				ordinal:    w.ordinal,
				displayed:  frame == displayed,
				imageIndex: uint32(idx),
			})
		}
	}
	slices.SortFunc(result, comparePlannedPayload)
	return result
}

func (p *kittyScreenPlan) encodeStorage(dst *recordWriter) error {
	st := p.screen.KittyImages
	w := dst.begin(TagKittyImageStorage)
	if err := encodeKittyKey(w, p.key); err != nil {
		dst.cancel()
		return err
	}
	if err := writeU32(w, st.NextImageCounter()); err != nil {
		dst.cancel()
		return err
	}
	if err := writeU32(w, st.NextPlacementCounter()); err != nil {
		dst.cancel()
		return err
	}
	if err := writeU32(w, uint32(len(p.images))); err != nil {
		dst.cancel()
		return err
	}
	if err := writeU32(w, uint32(len(p.resident))); err != nil {
		dst.cancel()
		return err
	}
	if err := writeByte(w, encodeBoolByte(st.Loading() != nil)); err != nil {
		dst.cancel()
		return err
	}
	for _, img := range p.images {
		if err := encodeKittyImage(w, img); err != nil {
			dst.cancel()
			return err
		}
	}
	for _, pl := range p.resident {
		if err := encodeKittyPlacement(w, pl, true, p.firstResident); err != nil {
			dst.cancel()
			return err
		}
	}
	if loading := st.Loading(); loading != nil {
		if err := encodeKittyLoading(w, loading); err != nil {
			dst.cancel()
			return err
		}
	}
	return dst.finish()
}

func (p *kittyScreenPlan) encodeViewportPayloads(dst *recordWriter) error {
	for _, pl := range p.payloads[:p.historyStart] {
		if err := encodeKittyPayload(dst, p.key, pl); err != nil {
			return err
		}
	}
	return nil
}

func (p *kittyScreenPlan) encodeRemainingPayloads(dst *recordWriter) error {
	if p.payloadNext != p.historyEnd {
		panic("snapshot: history payloads not fully emitted")
	}
	for _, pl := range p.payloads[p.historyEnd:] {
		if err := encodeKittyPayload(dst, p.key, pl); err != nil {
			return err
		}
	}
	return nil
}

func (p *kittyScreenPlan) encodePagePlacements(node *pagelist.Node, dst *recordWriter) error {
	start := p.historyNext
	end := start
	for end < len(p.history) && p.history[end].root.node == node {
		end++
	}
	if end > start {
		p.historyNext = end
		w := dst.begin(TagKittyImagePagePlacements)
		if err := encodeKittyKey(w, p.key); err != nil {
			dst.cancel()
			return err
		}
		if err := writeU32(w, uint32(end-start)); err != nil {
			dst.cancel()
			return err
		}
		for _, pl := range p.history[start:end] {
			if err := encodeKittyPlacement(w, pl, false, 0); err != nil {
				dst.cancel()
				return err
			}
		}
		if err := dst.finish(); err != nil {
			return err
		}
	}

	for p.payloadNext < p.historyEnd && p.payloads[p.payloadNext].node == node {
		if err := encodeKittyPayload(dst, p.key, p.payloads[p.payloadNext]); err != nil {
			return err
		}
		p.payloadNext++
	}
	return nil
}

func encodeKittyImage(w *bytes.Buffer, img *graphics.Image) error {
	if err := writeU32(w, img.ID); err != nil {
		return err
	}
	if err := writeU32(w, img.Number); err != nil {
		return err
	}
	if err := writeU32(w, img.Width); err != nil {
		return err
	}
	if err := writeU32(w, img.Height); err != nil {
		return err
	}
	if err := writeByte(w, encodeKittyFormat(img.Format)); err != nil {
		return err
	}
	if err := writeByte(w, kittyImageFlagsByte(img)); err != nil {
		return err
	}
	if err := writeU64(w, uint64(img.Data.Len())); err != nil {
		return err
	}

	anim := img.Animation
	if anim == nil {
		return writeByte(w, 0)
	}
	if err := writeByte(w, 1); err != nil {
		return err
	}
	var stateByte byte
	switch anim.State {
	case graphics.Loading:
		stateByte = 1
	case graphics.Running:
		stateByte = 2
	}
	if err := writeByte(w, stateByte); err != nil {
		return err
	}
	if err := writeU32(w, anim.MaxLoops); err != nil {
		return err
	}
	if err := writeU32(w, anim.Loop); err != nil {
		return err
	}
	if err := writeU32(w, uint32(anim.Current)); err != nil {
		return err
	}
	if err := writeU32(w, anim.RootGap); err != nil {
		return err
	}
	if err := writeU32(w, uint32(len(anim.Frames))); err != nil {
		return err
	}
	for _, f := range anim.Frames {
		if err := writeU32(w, f.Gap); err != nil {
			return err
		}
		if err := writeU64(w, uint64(f.StorageSize())); err != nil {
			return err
		}
	}
	return nil
}

func encodePlacementKey(w *bytes.Buffer, key graphics.PlacementKey) error {
	if err := writeU32(w, key.Image); err != nil {
		return err
	}
	var tag byte
	if key.ID.External {
		tag = 1
	}
	if err := writeByte(w, tag); err != nil {
		return err
	}
	return writeU32(w, key.ID.ID)
}

func encodeKittyPlacement(w *bytes.Buffer, pl plannedPlacement, isStorage bool, firstResident uint32) error {
	p := pl.placement
	if err := encodePlacementKey(w, pl.key); err != nil {
		return err
	}
	switch {
	case p.Pin != nil:
		if err := writeByte(w, 0); err != nil {
			return err
		}
		if isStorage {
			if err := writeU16(w, uint16(pl.root.ordinal-firstResident)); err != nil {
				return err
			}
		}
		if err := writeU16(w, uint16(p.Pin.Y)); err != nil {
			return err
		}
		if err := writeU16(w, uint16(p.Pin.X)); err != nil {
			return err
		}
	case p.Relative != nil:
		if err := writeByte(w, 2); err != nil {
			return err
		}
		if err := encodePlacementKey(w, p.Relative.Parent); err != nil {
			return err
		}
		if err := writeU32(w, uint32(p.Relative.H)); err != nil {
			return err
		}
		if err := writeU32(w, uint32(p.Relative.V)); err != nil {
			return err
		}
	default:
		if err := writeByte(w, 1); err != nil {
			return err
		}
	}

	for _, v := range [9]uint32{
		p.OffsetX, p.OffsetY,
		p.SourceX, p.SourceY,
		p.SourceWidth, p.SourceHeight,
		p.Columns, p.Rows,
		uint32(p.Z),
	} {
		if err := writeU32(w, v); err != nil {
			return err
		}
	}
	return nil
}

func encodeKittyLoading(w *bytes.Buffer, loading *graphics.LoadingImage) error {
	snap := loading.Snapshot()
	img := &snap.Image
	if err := writeU32(w, img.ID); err != nil {
		return err
	}
	if err := writeU32(w, img.Number); err != nil {
		return err
	}
	if err := writeU32(w, img.Width); err != nil {
		return err
	}
	if err := writeU32(w, img.Height); err != nil {
		return err
	}
	if err := writeByte(w, encodeKittyFormat(img.Format)); err != nil {
		return err
	}
	if err := writeByte(w, encodeKittyCompression(img.Compression)); err != nil {
		return err
	}
	if err := writeByte(w, kittyImageFlagsByte(img)); err != nil {
		return err
	}
	if err := writeByte(w, byte(snap.Quiet)); err != nil {
		return err
	}
	for _, v := range [4]uint32{snap.Response.ID, snap.Response.ImageNumber, snap.Response.PlacementID, snap.Response.Frame} {
		if err := writeU32(w, v); err != nil {
			return err
		}
	}

	if d := snap.Display; d != nil {
		if err := writeByte(w, 1); err != nil {
			return err
		}
		for _, v := range [11]uint32{
			d.ImageID, d.ImageNumber, d.PlacementID,
			d.X, d.Y, d.Width, d.Height,
			d.XOffset, d.YOffset, d.Columns, d.Rows,
		} {
			if err := writeU32(w, v); err != nil {
				return err
			}
		}
		if err := writeByte(w, encodeBoolByte(d.KeepCursor)); err != nil {
			return err
		}
		if err := writeByte(w, encodeBoolByte(d.Virtual)); err != nil {
			return err
		}
		for _, v := range [5]uint32{
			d.ParentID, d.ParentPlacementID,
			uint32(d.HorizontalOffset), uint32(d.VerticalOffset),
			uint32(d.Z),
		} {
			if err := writeU32(w, v); err != nil {
				return err
			}
		}
	} else {
		if err := writeByte(w, 0); err != nil {
			return err
		}
	}

	if f := snap.FrameCmd; f != nil {
		t := f.Transmission
		if err := writeByte(w, 1); err != nil {
			return err
		}
		if err := writeByte(w, encodeKittyFormat(t.Format)); err != nil {
			return err
		}
		if err := writeByte(w, byte(t.Medium)); err != nil {
			return err
		}
		for _, v := range [7]uint32{
			t.Width, t.Height, t.Size, t.Offset,
			t.ImageID, t.ImageNumber, t.PlacementID,
		} {
			if err := writeU32(w, v); err != nil {
				return err
			}
		}
		if err := writeByte(w, encodeKittyCompression(t.Compression)); err != nil {
			return err
		}
		if err := writeByte(w, encodeBoolByte(t.MoreChunks)); err != nil {
			return err
		}
		var usage uint32
		if t.Transient {
			usage = 1
		}
		if err := writeU32(w, usage); err != nil {
			return err
		}
		for _, v := range [5]uint32{f.X, f.Y, f.Base, f.Edit, uint32(f.Gap)} {
			if err := writeU32(w, v); err != nil {
				return err
			}
		}
		if err := writeByte(w, byte(f.Mode)); err != nil {
			return err
		}
		bg := uint32(f.Background.A) | uint32(f.Background.B)<<8 | uint32(f.Background.G)<<16 | uint32(f.Background.R)<<24
		if err := writeU32(w, bg); err != nil {
			return err
		}
	} else {
		if err := writeByte(w, 0); err != nil {
			return err
		}
	}

	if err := writeU32(w, uint32(len(snap.Data))); err != nil {
		return err
	}
	return writeBytes(w, snap.Data)
}

func encodeKittyPayload(dst *recordWriter, key screen.Key, pl plannedPayload) error {
	data := pl.bytes()
	if dst.payloads != nil {
		pl.image.ShareFrame(pl.frame)
		*dst.payloads = append(*dst.payloads, Payload{Key: key, Image: pl.image.ID, Frame: pl.frame, Transmission: pl.image.Transmission, Pixels: data,
			size: packSize{pl.image.Width, pl.image.Height}})
		return nil
	}
	return dst.whole(TagKittyImagePayload, payloadPrefix(key, pl.image.ID, pl.frame, len(data)), data)
}

// payloadPrefix is what a TagKittyImagePayload record has before the pixels.
func payloadPrefix(key screen.Key, image, frame uint32, n int) []byte {
	var b bytes.Buffer
	_ = encodeKittyKey(&b, key)
	_ = writeU32(&b, image)
	_ = writeU32(&b, frame)
	_ = writeU64(&b, uint64(n))
	return b.Bytes()
}

// KittyCounts reports the images and pending pixel bytes restored at READY for one screen.
type KittyCounts struct {
	Images       uint32
	PendingBytes uint64
}

func kittyCountsFromStorage(st *graphics.Storage) KittyCounts {
	var res KittyCounts
	if st == nil {
		return res
	}
	for _, img := range st.Images() {
		res.Images++
		if img.Data.Pending() {
			res.PendingBytes += uint64(img.Data.Len())
		}
		if img.Animation != nil {
			for _, f := range img.Animation.Frames {
				if f.Pending() {
					res.PendingBytes += uint64(f.PendingLen)
				}
			}
		}
	}
	return res
}

func decodeKittyStorage(r io.Reader, hdr RecordHeader, key screen.Key, s *screen.Screen) error {
	if hdr.Tag != TagKittyImageStorage {
		return ErrUnexpectedRecordTag
	}
	rr := newRecordReader(r, hdr)
	pr := rr.payloadReader()

	recKey, err := decodeKittyKey(pr)
	if err != nil {
		return err
	}
	if recKey != key {
		return ErrUnexpectedKittyKey
	}

	nextImgID, err := readU32(pr)
	if err != nil {
		return err
	}
	nextPlacingID, err := readU32(pr)
	if err != nil {
		return err
	}
	imgCount, err := readU32(pr)
	if err != nil {
		return err
	}
	placingCount, err := readU32(pr)
	if err != nil {
		return err
	}
	loadingPresent, err := readByte(pr)
	if err != nil {
		return err
	}

	for range imgCount {
		di, err := decodeKittyImageEntry(pr)
		if err != nil {
			return err
		}
		di.restore(s)
	}

	var nodes []*pagelist.Node
	for n := s.Pages.First(); n != nil; n = n.Next() {
		nodes = append(nodes, n)
	}
	for range placingCount {
		dp, err := decodeKittyPlacementEntry(pr, true)
		if err != nil {
			return err
		}
		dp.restore(s, nodes, nil, 0, false)
	}

	if loadingPresent != 0 {
		if err := decodeKittyLoading(pr, hdr.PayloadLen, s.KittyImages); err != nil {
			return err
		}
	}
	if err := rr.finish(); err != nil {
		return err
	}
	s.KittyImages.SetCounters(nextImgID, nextPlacingID)
	return nil
}

type decodedKittyImage struct {
	image graphics.Image
	anim  *graphics.Animation
	valid bool
}

func decodeKittyImageEntry(r io.Reader) (decodedKittyImage, error) {
	id, err := readU32(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	num, err := readU32(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	w, err := readU32(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	h, err := readU32(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	fmtRaw, err := readByte(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	flags, err := readByte(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	dataLen, err := readU64(r)
	if err != nil {
		return decodedKittyImage{}, err
	}

	format, fmtOK := decodeKittyFormat(fmtRaw)
	valid := false
	if id != 0 && fmtOK {
		if expected, ok := kittyImageLen(w, h, format); ok && uint64(expected) == dataLen {
			valid = true
		}
	}
	if !fmtOK {
		format = graphics.RGBA
	}
	pendingLen := 0
	if valid {
		pendingLen = int(dataLen)
	}

	res := decodedKittyImage{
		image: graphics.Image{
			ID:         id,
			Number:     num,
			Width:      w,
			Height:     h,
			Format:     format,
			Data:       graphics.PendingData(pendingLen),
			Transient:  flags&(1<<0) != 0,
			ImplicitID: flags&(1<<1) != 0,
		},
		valid: valid,
	}

	animPresent, err := readByte(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	if animPresent == 0 {
		return res, nil
	}

	stateRaw, err := readByte(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	animState := graphics.Stopped
	switch stateRaw {
	case 1:
		animState = graphics.Loading
	case 2:
		animState = graphics.Running
	}
	maxLoops, err := readU32(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	curLoop, err := readU32(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	curIdx, err := readU32(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	rootGap, err := readU32(r)
	if err != nil {
		return decodedKittyImage{}, err
	}
	frameCount, err := readU32(r)
	if err != nil {
		return decodedKittyImage{}, err
	}

	anim := &graphics.Animation{
		State:    animState,
		MaxLoops: maxLoops,
		Loop:     curLoop,
		RootGap:  rootGap,
	}
	frameLen, frameOK := kittyImageLen(w, h, graphics.RGBA)
	for range frameCount {
		gap, err := readU32(r)
		if err != nil {
			return decodedKittyImage{}, err
		}
		fLen, err := readU64(r)
		if err != nil {
			return decodedKittyImage{}, err
		}
		if !valid {
			continue
		}
		if !frameOK || frameLen == 0 || fLen != uint64(frameLen) {
			valid = false
			continue
		}
		anim.Frames = append(anim.Frames, graphics.Frame{
			Gap:        gap,
			PendingLen: frameLen,
		})
	}
	if int(curIdx) <= len(anim.Frames) {
		anim.Current = int(curIdx)
	}
	res.anim = anim
	res.valid = valid
	return res, nil
}

func (d *decodedKittyImage) restore(s *screen.Screen) {
	if !d.valid {
		return
	}
	st := s.KittyImages
	baseLen := d.image.Data.Len()
	frameBytes := 0
	if d.anim != nil {
		frameBytes = d.anim.FrameBytes()
	}
	if baseLen+frameBytes > st.Limit() {
		return
	}
	if _, err := st.AddPendingImage(s.Pages, d.image); err != nil {
		return
	}
	if d.anim == nil {
		return
	}
	if frameBytes > 0 {
		if err := st.ReserveAnimation(s.Pages, d.image.ID, frameBytes); err != nil {
			return
		}
	}
	st.ImageByID(d.image.ID).Animation = d.anim
}

type placementLocKind uint8

const (
	locPin placementLocKind = iota
	locVirtual
	locRelative
	locInvalid
)

type decodedKittyPlacement struct {
	key       graphics.PlacementKey
	hasKey    bool
	locKind   placementLocKind
	pinPage   uint16
	pinY      uint16
	pinX      uint16
	rel       graphics.Relative
	placement graphics.Placement
}

func decodePlacementKey(r io.Reader) (graphics.PlacementKey, bool, error) {
	imgID, err := readU32(r)
	if err != nil {
		return graphics.PlacementKey{}, false, err
	}
	tag, err := readByte(r)
	if err != nil {
		return graphics.PlacementKey{}, false, err
	}
	id, err := readU32(r)
	if err != nil {
		return graphics.PlacementKey{}, false, err
	}
	if tag != 0 && tag != 1 {
		return graphics.PlacementKey{}, false, nil
	}
	ext := tag == 1
	if ext && id == 0 {
		return graphics.PlacementKey{}, false, nil
	}
	return graphics.PlacementKey{
		Image: imgID,
		ID:    graphics.PlacementID{External: ext, ID: id},
	}, true, nil
}

func decodeKittyPlacementEntry(r io.Reader, isStorage bool) (decodedKittyPlacement, error) {
	key, hasKey, err := decodePlacementKey(r)
	if err != nil {
		return decodedKittyPlacement{}, err
	}
	dp := decodedKittyPlacement{key: key, hasKey: hasKey, locKind: locInvalid}

	locByte, err := readByte(r)
	if err != nil {
		return decodedKittyPlacement{}, err
	}
	switch locByte {
	case 0:
		dp.locKind = locPin
		if isStorage {
			dp.pinPage, err = readU16(r)
			if err != nil {
				return decodedKittyPlacement{}, err
			}
		}
		dp.pinY, err = readU16(r)
		if err != nil {
			return decodedKittyPlacement{}, err
		}
		dp.pinX, err = readU16(r)
		if err != nil {
			return decodedKittyPlacement{}, err
		}
	case 1:
		if isStorage {
			dp.locKind = locVirtual
		}
	case 2:
		parent, ok, err := decodePlacementKey(r)
		if err != nil {
			return decodedKittyPlacement{}, err
		}
		hOff, err := readU32(r)
		if err != nil {
			return decodedKittyPlacement{}, err
		}
		vOff, err := readU32(r)
		if err != nil {
			return decodedKittyPlacement{}, err
		}
		if ok {
			dp.locKind = locRelative
			dp.rel = graphics.Relative{Parent: parent, H: int32(hOff), V: int32(vOff)}
		}
	}

	var vals [9]uint32
	for i := range vals {
		vals[i], err = readU32(r)
		if err != nil {
			return decodedKittyPlacement{}, err
		}
	}
	dp.placement = graphics.Placement{
		OffsetX:      vals[0],
		OffsetY:      vals[1],
		SourceX:      vals[2],
		SourceY:      vals[3],
		SourceWidth:  vals[4],
		SourceHeight: vals[5],
		Columns:      vals[6],
		Rows:         vals[7],
		Z:            int32(vals[8]),
	}
	return dp, nil
}

func (d decodedKittyPlacement) restore(
	s *screen.Screen,
	storageNodes []*pagelist.Node,
	singleNode *pagelist.Node,
	readyGen uint64,
	checkGen bool,
) {
	if !d.hasKey {
		return
	}
	st := s.KittyImages
	img := st.ImageByID(d.key.Image)
	if img == nil {
		return
	}
	if checkGen && img.Transmission > readyGen {
		return
	}
	if _, exists := st.Placements()[d.key]; exists {
		return
	}

	p := d.placement
	switch d.locKind {
	case locInvalid:
		return
	case locVirtual:
	case locRelative:
		if _, ok := st.Placements()[d.rel.Parent]; !ok {
			return
		}
		rel := d.rel
		p.Relative = &rel
	case locPin:
		var node *pagelist.Node
		if singleNode != nil {
			node = singleNode
		} else if int(d.pinPage) < len(storageNodes) {
			node = storageNodes[d.pinPage]
		} else {
			return
		}
		if int(d.pinY) >= node.Rows() || int(d.pinX) >= node.Cols() {
			return
		}
		p.Pin = s.Pages.TrackPin(pagelist.Pin{
			Node: node,
			Y:    int(d.pinY),
			X:    int(d.pinX),
		})
	}

	if !st.RestorePlacement(d.key, p) {
		if p.Pin != nil {
			s.Pages.UntrackPin(p.Pin)
		}
	}
}

func decodeKittyLoading(r io.Reader, payloadLen uint32, st *graphics.Storage) error {
	id, err := readU32(r)
	if err != nil {
		return err
	}
	num, err := readU32(r)
	if err != nil {
		return err
	}
	w, err := readU32(r)
	if err != nil {
		return err
	}
	h, err := readU32(r)
	if err != nil {
		return err
	}
	fmtRaw, err := readByte(r)
	if err != nil {
		return err
	}
	compRaw, err := readByte(r)
	if err != nil {
		return err
	}
	flags, err := readByte(r)
	if err != nil {
		return err
	}
	quietRaw, err := readByte(r)
	if err != nil {
		return err
	}
	var resp [4]uint32
	for i := range resp {
		resp[i], err = readU32(r)
		if err != nil {
			return err
		}
	}

	format, fmtOK := decodeKittyFormat(fmtRaw)
	comp, compOK := decodeKittyCompression(compRaw)
	valid := fmtOK && compOK && quietRaw <= 2

	dispPresent, err := readByte(r)
	if err != nil {
		return err
	}
	var display *graphics.Display
	if dispPresent != 0 {
		var u [11]uint32
		for i := range u {
			u[i], err = readU32(r)
			if err != nil {
				return err
			}
		}
		cm, err := readByte(r)
		if err != nil {
			return err
		}
		if cm > 1 {
			valid = false
		}
		virt, err := readByte(r)
		if err != nil {
			return err
		}
		var tail [5]uint32
		for i := range tail {
			tail[i], err = readU32(r)
			if err != nil {
				return err
			}
		}
		d := graphics.Display{
			Identifiers:       graphics.Identifiers{ImageID: u[0], ImageNumber: u[1], PlacementID: u[2]},
			X:                 u[3],
			Y:                 u[4],
			Width:             u[5],
			Height:            u[6],
			XOffset:           u[7],
			YOffset:           u[8],
			Columns:           u[9],
			Rows:              u[10],
			KeepCursor:        cm == 1,
			Virtual:           virt != 0,
			ParentID:          tail[0],
			ParentPlacementID: tail[1],
			HorizontalOffset:  int32(tail[2]),
			VerticalOffset:    int32(tail[3]),
			Z:                 int32(tail[4]),
		}
		display = &d
	}

	framePresent, err := readByte(r)
	if err != nil {
		return err
	}
	var frameCmd *graphics.FrameLoading
	if framePresent != 0 {
		tfRaw, err := readByte(r)
		if err != nil {
			return err
		}
		tf, ok := decodeKittyFormat(tfRaw)
		if !ok {
			valid = false
			tf = graphics.RGBA
		}
		tmRaw, err := readByte(r)
		if err != nil {
			return err
		}
		if tmRaw > 3 {
			valid = false
			tmRaw = 0
		}
		var tVals [7]uint32
		for i := range tVals {
			tVals[i], err = readU32(r)
			if err != nil {
				return err
			}
		}
		tcRaw, err := readByte(r)
		if err != nil {
			return err
		}
		tc, ok := decodeKittyCompression(tcRaw)
		if !ok {
			valid = false
			tc = graphics.NoCompression
		}
		more, err := readByte(r)
		if err != nil {
			return err
		}
		usage, err := readU32(r)
		if err != nil {
			return err
		}
		var fVals [5]uint32
		for i := range fVals {
			fVals[i], err = readU32(r)
			if err != nil {
				return err
			}
		}
		compMode, err := readByte(r)
		if err != nil {
			return err
		}
		if compMode > 1 {
			valid = false
			compMode = 0
		}
		bgRaw, err := readU32(r)
		if err != nil {
			return err
		}
		f := graphics.FrameLoading{
			Transmission: graphics.Transmission{
				Identifiers: graphics.Identifiers{ImageID: tVals[4], ImageNumber: tVals[5], PlacementID: tVals[6]},
				Format:      tf,
				Medium:      graphics.Medium(tmRaw),
				Width:       tVals[0],
				Height:      tVals[1],
				Size:        tVals[2],
				Offset:      tVals[3],
				Compression: tc,
				MoreChunks:  more != 0,
				Transient:   usage&1 != 0,
			},
			X:    fVals[0],
			Y:    fVals[1],
			Base: fVals[2],
			Edit: fVals[3],
			Gap:  int32(fVals[4]),
			Mode: graphics.CompositionMode(compMode),
			Background: graphics.Background{
				A: uint8(bgRaw),
				B: uint8(bgRaw >> 8),
				G: uint8(bgRaw >> 16),
				R: uint8(bgRaw >> 24),
			},
		}
		frameCmd = &f
	}

	dataLen, err := readU32(r)
	if err != nil {
		return err
	}
	if dataLen > payloadLen {
		return io.ErrUnexpectedEOF
	}
	data := make([]byte, dataLen)
	if err := readFull(r, data); err != nil {
		return err
	}

	if !valid || !st.Enabled() {
		return nil
	}

	var imgGen uint64
	if frameCmd != nil {
		if img := st.Image(id, num); img != nil {
			imgGen = img.Generation
		}
	}
	snap := graphics.LoadingSnapshot{
		Image: graphics.Image{
			ID:          id,
			Number:      num,
			Width:       w,
			Height:      h,
			Format:      format,
			Compression: comp,
			Transient:   flags&(1<<0) != 0,
			ImplicitID:  flags&(1<<1) != 0,
		},
		Data:     data,
		Display:  display,
		FrameCmd: frameCmd,
		Quiet:    graphics.Quiet(quietRaw),
		Response: graphics.Response{
			ID:          resp[0],
			ImageNumber: resp[1],
			PlacementID: resp[2],
			Frame:       resp[3],
		},
	}
	restored, err := graphics.RestoreLoading(snap, imgGen, st.DecodePNG)
	if err != nil {
		return nil
	}
	st.SetLoading(restored)
	return nil
}

type kittyPayloadTarget struct {
	screen   *screen.Screen
	readyGen uint64
}

type kittyPayloadResult struct {
	key     screen.Key
	imageID uint32
	frame   uint32
	bytes   int
}

func decodeKittyPayload(r io.Reader, hdr RecordHeader, targets map[screen.Key]kittyPayloadTarget) (kittyPayloadResult, error) {
	packed := hdr.Tag == TagKittyImagePackedPayload
	if hdr.Tag != TagKittyImagePayload && !packed {
		return kittyPayloadResult{}, ErrUnexpectedRecordTag
	}
	rr := newRecordReader(r, hdr)
	pr := rr.payloadReader()

	key, err := decodeKittyKey(pr)
	if err != nil {
		return kittyPayloadResult{}, err
	}
	imgID, err := readU32(pr)
	if err != nil {
		return kittyPayloadResult{}, err
	}
	frame, err := readU32(pr)
	if err != nil {
		return kittyPayloadResult{}, err
	}
	decodedLen, err := readU64(pr)
	if err != nil {
		return kittyPayloadResult{}, err
	}
	var width, bpp int
	var flags byte
	if packed {
		if width, bpp, flags, err = packedLayout(pr, decodedLen); err != nil {
			return kittyPayloadResult{}, err
		}
	}

	res := kittyPayloadResult{key: key, imageID: imgID, frame: frame}

	target, hasTarget := targets[key]
	var ticket graphics.PendingImage
	var matched bool
	if hasTarget {
		var n int
		ticket, n, matched = target.pendingFrame(imgID, frame)
		matched = matched && uint64(n) == decodedLen
	}

	if !matched {
		if _, err := io.Copy(io.Discard, pr); err != nil {
			return kittyPayloadResult{}, err
		}
		if err := rr.finish(); err != nil {
			return kittyPayloadResult{}, err
		}
		return res, nil
	}

	data := make([]byte, decodedLen)
	if packed {
		err = unpack(pr, data, width, bpp, flags)
	} else {
		err = readFull(pr, data)
	}
	if err != nil {
		return kittyPayloadResult{}, err
	}
	if err := rr.finish(); err != nil {
		return kittyPayloadResult{}, err
	}

	if target.complete(ticket, frame, data) {
		res.bytes = len(data)
	}
	return res, nil
}

// pendingFrame finds a frame of an image the snapshot had, 1 for the image
// itself, whose pixels are pending: ok is false when the frame came, or the
// image is gone or another; n is the length of its pixels.
func (t kittyPayloadTarget) pendingFrame(image, frame uint32) (_ graphics.PendingImage, n int, ok bool) {
	img := t.screen.KittyImages.ImageByID(image)
	if img == nil || img.Transmission > t.readyGen {
		return graphics.PendingImage{}, 0, false
	}
	ticket := graphics.PendingImage{ID: image, Transmission: img.Transmission}
	switch {
	case frame == 0:
	case frame == 1:
		if img.Data.Pending() {
			return ticket, img.Data.Len(), true
		}
	default:
		if img.Animation != nil && int(frame-2) < len(img.Animation.Frames) {
			if f := img.Animation.Frames[frame-2]; f.Pending() {
				return ticket, f.PendingLen, true
			}
		}
	}
	return graphics.PendingImage{}, 0, false
}

// complete gives a pending frame its pixels.
func (t kittyPayloadTarget) complete(ticket graphics.PendingImage, frame uint32, data []byte) bool {
	if frame == 1 {
		return ticket.Complete(t.screen.KittyImages, data)
	}
	return ticket.CompleteFrame(t.screen.KittyImages, frame, data)
}

type kittyPageTarget struct {
	screen   *screen.Screen
	page     *pagelist.Node
	readyGen uint64
}

func decodeKittyPagePlacements(r io.Reader, hdr RecordHeader, key screen.Key, target *kittyPageTarget) error {
	if hdr.Tag != TagKittyImagePagePlacements {
		return ErrUnexpectedRecordTag
	}
	rr := newRecordReader(r, hdr)
	pr := rr.payloadReader()

	recKey, err := decodeKittyKey(pr)
	if err != nil {
		return err
	}
	if recKey != key {
		return ErrUnexpectedKittyKey
	}
	count, err := readU32(pr)
	if err != nil {
		return err
	}
	for range count {
		dp, err := decodeKittyPlacementEntry(pr, false)
		if err != nil {
			return err
		}
		if target != nil {
			dp.restore(target.screen, nil, target.page, target.readyGen, true)
		}
	}
	return rr.finish()
}
