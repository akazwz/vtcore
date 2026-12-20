// Ported from Ghostty src/terminal/kitty/graphics_exec.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

import (
	"errors"
	"slices"

	"github.com/akazwz/vtcore/internal/pagelist"
)

// Terminal is what commands need of a terminal.
type Terminal interface {
	View() View

	// Images is the storage of the active screen.
	Images() *Storage

	// CursorPin is the cell of the cursor.
	CursorPin() pagelist.Pin

	// Index moves the cursor down, and scrolls at the bottom.
	Index()

	// SetCursorX moves the cursor in its row, and does not leave a wrap
	// pending.
	SetCursorX(x int)

	// ImageEdit is called before a command works on the pixels or the frames
	// of a stored image, whatever comes of it: a frame loaded into it or
	// edited, a composition, frames deleted. What such a command does
	// depends on the pixels; with them pending, it changes nothing. The
	// image is told by its ID and its transmission (Image.Transmission).
	ImageEdit(id uint32, transmission uint64)
}

// Execute runs a command. ok is false if there is no response. The response can
// be an error.
func Execute(t Terminal, c Command) (_ Response, ok bool) {
	// Then the terminal acts as if it did not know the protocol.
	if !t.Images().Enabled() {
		return Response{}, false
	}

	quiet := c.Quiet
	e := executor{t, t.Images()}
	r := e.run(c, &quiet)
	switch {
	case quiet == QuietFailures, quiet == QuietOK && r.OK():
		return Response{}, false
	case r.Empty() && quiet == QuietNone:
		return Response{}, false
	}
	return r, true
}

type executor struct {
	t Terminal
	s *Storage
}

func (e executor) run(c Command, quiet *Quiet) Response {
	if ids := c.Control.identifiers(); ids.ImageID > 0 && ids.ImageNumber > 0 {
		return responseTo(ids).fail("EINVAL: image ID and number are mutually exclusive")
	}

	switch control := c.Control.(type) {
	case Query:
		return e.query(c, control.Transmission)
	case Display:
		return e.display(control)
	case Delete:
		// This also ends a load.
		e.abandon()
		if control.What == DeleteFrames {
			if img := e.s.Image(control.ImageID, control.ImageNumber); img != nil {
				e.t.ImageEdit(img.ID, img.Transmission)
			}
		}
		e.s.Delete(e.t.View(), control)
		return Response{}
	case AnimationControl:
		return e.controlAnimation(control)
	case FrameComposition:
		return e.compose(control)
	}

	// Only direct data comes in chunks, so anything else is a new load. This is
	// what Kitty does.
	t, _ := c.Transmission()
	if e.s.loading != nil && t.Medium != Direct {
		e.abandon()
	}

	// Chunks use the setting of the first one, unless they have their own.
	if l := e.s.loading; l != nil {
		if c.Quiet == QuietNone {
			*quiet = l.quiet
		} else {
			l.quiet = c.Quiet
		}
	}

	if f, ok := c.Control.(FrameLoading); ok {
		return e.transmitFrame(c, f)
	}
	return e.transmit(c, t)
}

func responseTo(i Identifiers) Response {
	return Response{ID: i.ImageID, ImageNumber: i.ImageNumber, PlacementID: i.PlacementID}
}

func (r Response) fail(message string) Response {
	r.Message = message
	return r
}

// query loads an image and discards it.
func (e executor) query(c Command, t Transmission) Response {
	// Without an ID there is no response.
	if t.ImageID == 0 {
		return Response{}.fail("EINVAL: image ID required")
	}
	r := responseTo(t.Identifiers)
	l, err := NewLoadingImage(c, e.s.Limits, e.s.DecodePNG)
	if err == nil {
		_, err = l.complete()
	}
	return r.failWith(err)
}

// transmit loads an image, and displays it if the command says so.
func (e executor) transmit(c Command, t Transmission) Response {
	r := responseTo(t.Identifiers)
	if l := e.s.loading; l != nil {
		// It is complete in the way it was started, also if chunks do not
		// repeat that.
		if l.frame != nil {
			return e.transmitFrame(c, FrameLoading{})
		}
		r = l.response
	}

	img, display, more, err := e.load(c, t)
	switch {
	case err != nil:
		return r.failWith(err)
	case more:
		return Response{}
	}
	if display != nil {
		d := *display
		d.ImageID = img.ID
		r = e.display(d)
	}
	if img.ImplicitID {
		return Response{}
	}
	r.ID = img.ID
	return r
}

// display displays an image.
func (e executor) display(d Display) Response {
	if d.ImageID == 0 && d.ImageNumber == 0 {
		return Response{}.fail("EINVAL: image ID or number required")
	}
	r := responseTo(d.Identifiers)
	if d.Virtual && d.ParentID > 0 {
		return r.fail("EINVAL: virtual placement cannot refer to a parent")
	}
	img := e.s.Image(d.ImageID, d.ImageNumber)
	if img == nil {
		return r.fail("ENOENT: image not found")
	}
	r.ID = img.ID

	v := e.t.View()
	p := Placement{
		OffsetX: d.XOffset, OffsetY: d.YOffset,
		SourceX: d.X, SourceY: d.Y, SourceWidth: d.Width, SourceHeight: d.Height,
		Columns: d.Columns, Rows: d.Rows,
		Z: d.Z,
	}
	switch {
	case d.Virtual:
	case d.ParentID == 0:
		// The pin does not move with the cursor.
		p.Pin = v.Pages.TrackPin(e.t.CursorPin())
	default:
		var child *PlacementKey
		if d.PlacementID > 0 {
			child = &PlacementKey{img.ID, PlacementID{External: true, ID: d.PlacementID}}
		}
		parent, err := e.s.ResolveParent(v.Pages, child, d.ParentID, d.ParentPlacementID)
		if err != nil {
			return r.fail(parentErrors[err])
		}
		p.Relative = &Relative{parent, d.HorizontalOffset, d.VerticalOffset}
	}

	x, y := p.CellOffset(v.Geometry)
	if v.cellWidth() > 0 {
		p.OffsetX = x
	}
	if v.cellHeight() > 0 {
		p.OffsetY = y
	}
	if err := e.s.AddPlacement(v.Pages, img.ID, d.PlacementID, p); err != nil {
		p.untrack(v.Pages)
		return r.failWith(err)
	}
	if p.Pin != nil && !d.KeepCursor {
		e.moveCursor(v, p, img)
	}
	return r
}

var parentErrors = map[error]string{
	ErrParentImageNotFound:     "ENOPARENT: parent image not found",
	ErrParentPlacementNotFound: "ENOPARENT: parent placement not found",
	ErrSelfParent:              "EINVAL: placement cannot be its own parent",
	ErrCycle:                   "ECYCLE: parent chain creates a cycle",
	ErrTooDeep:                 "ETOODEEP: parent chain too deep",
	ErrAncestorNotFound:        "ENOENT: parent chain ancestor not found",
}

// moveCursor moves the cursor to the cell after the last one of a placement.
func (e executor) moveCursor(v View, p Placement, img *Image) {
	cols, rows := p.GridSize(img, v.Geometry)
	x := p.Pin.X + int(cols)
	wraps := x >= v.Cols
	down := max(int(rows)-1, 0)
	if wraps {
		down++
	}

	// A program can ask for very many rows. Like in Kitty, the region is
	// scrolled by no more than a screen.
	limit := v.Rows
	if r := v.Region; v.CursorY >= r.Top && v.CursorY <= r.Bottom &&
		v.CursorX >= r.Left && v.CursorX <= r.Right {
		limit += r.Bottom - v.CursorY
	}
	for range min(down, limit) {
		e.t.Index()
	}

	// Like in Kitty, it wraps only once.
	if wraps {
		x = 0
	}
	e.t.SetCursorX(x)
}

// transmitFrame loads a frame of an animation.
func (e executor) transmitFrame(c Command, f FrameLoading) Response {
	if l := e.s.loading; l != nil {
		t, _ := c.Transmission()
		if l.frame == nil {
			return e.transmit(c, t)
		}
		if err := e.checkLoadLimit(c.Data); err != nil {
			return l.response.failWith(err)
		}
		if err := l.addData(c.Data); err != nil {
			return l.response.failWith(err)
		}
		if t.MoreChunks {
			return Response{}
		}
		e.s.loading = nil
		return e.completeFrame(l, false)
	}

	t := f.Transmission
	r := responseTo(t.Identifiers)
	r.Frame = f.Edit
	if t.ImageID == 0 && t.ImageNumber == 0 {
		return r.fail("EINVAL: image ID or number required")
	}
	img := e.s.Image(t.ImageID, t.ImageNumber)
	if img == nil {
		return r.fail("ENOENT: image not found")
	}
	r.ID = img.ID
	e.t.ImageEdit(img.ID, img.Transmission)

	l, err := NewLoadingImage(c, e.s.Limits, e.s.DecodePNG)
	if err != nil {
		return r.failWith(err)
	}
	l.frame = &frameContext{f, img.Generation}
	l.response.ID = img.ID
	if t.MoreChunks {
		if len(l.data) > e.s.limit {
			return r.failWith(ErrNoSpace)
		}
		e.s.loading = l
		return Response{}
	}
	return e.completeFrame(l, true)
}

// completeFrame adds a loaded frame to its image. told: the command that
// started the load told of the work on its image (ImageEdit), and ends it.
func (e executor) completeFrame(l *LoadingImage, told bool) Response {
	r := l.response
	f := l.frame.cmd

	// The image can be gone, or another one.
	img := e.s.Image(l.image.ID, l.image.Number)
	if img == nil || img.Generation != l.frame.generation {
		return r.fail("ENOENT: image not found")
	}
	if !told {
		e.t.ImageEdit(img.ID, img.Transmission)
	}
	if img.Data.Pending() {
		return r.fail("EINVAL: image data incomplete")
	}

	frame, err := l.complete()
	if err != nil {
		return r.failWith(err)
	}
	// Its position does not matter, because it is clipped, like in Kitty.
	if frame.Width > img.Width || frame.Height > img.Height {
		return r.fail("EINVAL: frame dimensions exceed image")
	}
	pixels, _ := frame.Data.Bytes()
	src := canvas{pixels, int(frame.Width), int(frame.Height)}
	if frame.Format != RGBA {
		src.pixels = toRGBA(frame.Format, pixels)
	}
	e.s.toRGBA(img)
	a := animationOf(img)

	// Every other number is a new frame.
	count := uint32(a.FrameCount())
	number := f.Edit
	if number == 0 || number > count+1 {
		number = count + 1
	}
	r.Frame = number
	dst := canvas{width: int(img.Width), height: int(img.Height)}

	if number <= count {
		// The size does not change, so nothing is reserved.
		var ok bool
		if dst.pixels, ok = img.writableFrame(number); !ok {
			return r.fail("EINVAL: frame data incomplete")
		}
		if f.Gap != 0 {
			a.SetGap(int(number-1), uint32(max(f.Gap, 0)))
		}
		dst.compose(src, f.X, f.Y, f.Mode)
		if int(number-1) == a.Current {
			a.Shown = false
			e.s.markImageChanged(img)
		} else {
			e.s.MarkMutated()
		}
		return r
	}

	gap := uint32(max(f.Gap, 0))
	if f.Gap == 0 {
		gap = DefaultGap
	}
	var base []byte
	if f.Base > 0 {
		var ok bool
		if base, ok = img.FrameData(f.Base); !ok {
			return r.fail("EINVAL: base frame not found")
		}
	}
	n := dst.width * dst.height * 4
	if err := e.s.ReserveAnimation(e.t.View().Pages, img.ID, n); err != nil {
		return r.fail("ENOSPC: animation frame storage full")
	}
	if f.Base > 0 {
		dst.pixels = slices.Clone(base)
	} else {
		dst.pixels = make([]byte, n)
		fillBackground(dst.pixels, f.Background)
	}
	dst.compose(src, f.X, f.Y, f.Mode)
	a.Frames = append(a.Frames, Frame{Data: dst.pixels, Gap: gap})
	e.s.MarkMutated()
	return r
}

// animationOf returns the animation of an image.
func animationOf(i *Image) *Animation {
	if i.Animation == nil {
		i.Animation = &Animation{}
	}
	return i.Animation
}

// controlAnimation controls an animation. There is no response to a success.
// The settings are applied in the order of Kitty, and invalid ones are ignored.
func (e executor) controlAnimation(c AnimationControl) Response {
	r := responseTo(c.Identifiers)
	if c.ImageID == 0 && c.ImageNumber == 0 {
		return r.fail("EINVAL: image ID or number required")
	}
	img := e.s.Image(c.ImageID, c.ImageNumber)
	if img == nil {
		return r.fail("ENOENT: image not found")
	}
	a := animationOf(img)
	count := uint32(a.FrameCount())

	// This is the only way for the root frame to have a gap.
	if c.Frame != 0 && c.Frame <= count && c.Gap != 0 {
		a.SetGap(int(c.Frame-1), uint32(max(c.Gap, 0)))
		e.s.MarkMutated()
	}
	if c.Current != 0 && c.Current <= count && int(c.Current-1) != a.Current {
		a.Current = int(c.Current - 1)
		a.Shown = false
		e.s.markImageChanged(img)
	}
	if c.Action != NoAnimationAction {
		old := a.State
		a.State = map[AnimationAction]AnimationState{
			StopAnimation: Stopped, RunAndWait: Loading, RunAnimation: Running,
		}[c.Action]
		if old == Stopped && a.State != Stopped {
			a.Shown = false
		}
		a.Loop = 0
		e.s.MarkMutated()
	}
	if c.Loops != 0 {
		a.MaxLoops = c.Loops - 1
		e.s.MarkMutated()
	}
	return Response{}
}

// compose composes a part of a frame onto another. The root frame is also there
// without an animation.
func (e executor) compose(c FrameComposition) Response {
	r := responseTo(c.Identifiers)
	if c.ImageID == 0 && c.ImageNumber == 0 {
		return r.fail("EINVAL: image ID or number required")
	}
	img := e.s.Image(c.ImageID, c.ImageNumber)
	if img == nil {
		return r.fail("ENOENT: image not found")
	}
	r.ID = img.ID
	e.t.ImageEdit(img.ID, img.Transmission)
	if img.Data.Pending() {
		return r.fail("EINVAL: image data incomplete")
	}
	if _, ok := img.FrameData(c.Source); !ok {
		return r.fail("ENOENT: source frame not found")
	}
	if _, ok := img.FrameData(c.Dest); !ok {
		return r.fail("ENOENT: destination frame not found")
	}

	// Unlike when loading, nothing is clipped.
	width, height := uint64(c.Width), uint64(c.Height)
	if width == 0 {
		width = uint64(img.Width)
	}
	if height == 0 {
		height = uint64(img.Height)
	}
	outside := func(x, y uint32) bool {
		return uint64(x)+width > uint64(img.Width) || uint64(y)+height > uint64(img.Height)
	}
	if outside(c.X, c.Y) {
		return r.fail("EINVAL: destination rectangle out of bounds")
	}
	if outside(c.Left, c.Top) {
		return r.fail("EINVAL: source rectangle out of bounds")
	}
	overlaps := func(a, b uint32, n uint64) bool {
		return uint64(max(a, b)) < uint64(min(a, b))+n
	}
	if c.Source == c.Dest && overlaps(c.Left, c.X, width) && overlaps(c.Top, c.Y, height) {
		return r.fail("EINVAL: source and destination rectangles overlap")
	}

	e.s.toRGBA(img)
	// The destination first: a copy of it, if it was handed out, is what the
	// source is too when they are one frame.
	dst, _ := img.writableFrame(c.Dest)
	src, _ := img.FrameData(c.Source)
	size := canvas{width: int(img.Width), height: int(img.Height)}
	to, from := size, size
	to.pixels, from.pixels = dst, src
	to.composePart(from, int(width), int(height), int(c.Left), int(c.Top), int(c.X), int(c.Y), c.Mode)

	current := 0
	if img.Animation != nil {
		current = img.Animation.Current
	}
	if int(c.Dest-1) == current {
		e.s.markImageChanged(img)
	} else {
		e.s.MarkMutated()
	}
	return r
}

// replaced returns the ID of the image that a load replaces, or 0. Only a load
// with an ID of the program does, and not one of a frame.
func (l *LoadingImage) replaced() uint32 {
	if l.frame != nil || l.image.Number > 0 || l.image.ImplicitID {
		return 0
	}
	return l.image.ID
}

// deleteReplaced deletes an image with its placements, because a load with its
// ID has ended. Images that have only placements relative to these are deleted,
// too.
func (e executor) deleteReplaced(id uint32) {
	if id != 0 {
		e.s.Delete(e.t.View(), Delete{
			Identifiers: Identifiers{ImageID: id}, What: DeleteByID, Data: true,
		})
	}
}

// abandon ends a load. The image that it would have replaced is deleted.
func (e executor) abandon() {
	if l := e.s.loading; l != nil {
		e.s.loading = nil
		e.deleteReplaced(l.replaced())
	}
}

// checkLoadLimit abandons the load in progress if a chunk does not fit in the
// limit of the storage. Otherwise a load that never ends could hold up to maxSize
// bytes whatever the limit is, which is only checked for a complete image.
func (e executor) checkLoadLimit(chunk []byte) error {
	l := e.s.loading
	if l == nil || len(l.data)+len(chunk) <= e.s.limit {
		return nil
	}
	e.abandon()
	return ErrNoSpace
}

// load loads an image. If more is true, there are more chunks.
//
// The image with the same ID is deleted with its placements. This happens when
// the load ends, in any way, so that the old image is displayed until then.
func (e executor) load(c Command, t Transmission) (_ Image, _ *Display, more bool, _ error) {
	if err := e.checkLoadLimit(c.Data); err != nil {
		return Image{}, nil, false, err
	}
	l := e.s.loading
	if l != nil {
		if err := l.addData(c.Data); err != nil {
			// The load goes on.
			e.deleteReplaced(l.replaced())
			return Image{}, nil, false, err
		}
		if t.MoreChunks {
			return l.image, nil, true, nil
		}
		e.s.loading = nil
	} else {
		var err error
		if l, err = NewLoadingImage(c, e.s.Limits, e.s.DecodePNG); err != nil {
			e.deleteReplaced(t.ImageID)
			return Image{}, nil, false, err
		}
	}

	if l.image.ID == 0 {
		l.image.ImplicitID = l.image.Number == 0
		l.image.ID = e.s.NextImageID(l.image.ImplicitID)
	}
	if t.MoreChunks {
		if len(l.data) > e.s.limit {
			e.deleteReplaced(l.replaced())
			return Image{}, nil, false, ErrNoSpace
		}
		e.s.loading = l
		return l.image, nil, true, nil
	}

	replaced := l.replaced()
	img, err := l.complete()
	e.deleteReplaced(replaced)
	if err != nil {
		return Image{}, nil, false, err
	}
	if err := e.s.AddImage(e.t.View().Pages, img); err != nil {
		return Image{}, nil, false, err
	}
	return img, l.display, false, nil
}

// failWith returns the response for an error, or itself for nil.
func (r Response) failWith(err error) Response {
	if err == nil {
		return r
	}
	for _, e := range errorMessages {
		if errors.Is(err, e.err) {
			return r.fail(e.message)
		}
	}
	panic(err)
}

// knownError says whether err is one of those answered (errorMessages).
func knownError(err error) bool {
	for _, e := range errorMessages {
		if errors.Is(err, e.err) {
			return true
		}
	}
	return false
}

var errorMessages = []struct {
	err     error
	message string
}{
	{ErrNoSpace, "ENOMEM: out of memory"},
	{ErrInsufficientData, "ENODATA: insufficient data"},
	{ErrInvalidData, "EINVAL: invalid data"},
	{ErrDecompressionFailed, "EINVAL: decompression failed"},
	{ErrTemporaryFileNotInTempDir, "EINVAL: temporary file not in temp dir"},
	{ErrTemporaryFileNotNamedCorrectly, "EINVAL: temporary file not named correctly"},
	{ErrUnsupportedFormat, "EINVAL: unsupported format"},
	{ErrUnsupportedMedium, "EINVAL: unsupported medium"},
	{ErrDimensionsRequired, "EINVAL: dimensions required"},
	{ErrDimensionsTooLarge, "EINVAL: dimensions too large"},
}
