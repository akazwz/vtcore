package vtcore

import (
	"cmp"
	"iter"
	"slices"
	"time"

	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/screen"
)

// DefaultKittyImageLimit is the default per-screen Kitty graphics storage limit (10 MB).
const DefaultKittyImageLimit = screen.DefaultKittyImageLimit

// ImageFormat is the pixel format of a Kitty graphics image.
type ImageFormat = graphics.Format

// Pixel formats.
const (
	ImageGray      = graphics.Gray
	ImageGrayAlpha = graphics.GrayAlpha
	ImageRGB       = graphics.RGB
	ImageRGBA      = graphics.RGBA
	ImagePNG       = graphics.PNG
)

// ImageLimits controls which Kitty graphics transmission mediums beyond direct
// inline data are permitted, and with Read, how their data is had: a copy of a
// terminal on another machine is handed what the original read.
type ImageLimits = graphics.Limits

// PNGImage is the decoded RGBA output returned by a [PNGDecoder].
type PNGImage = graphics.PNGImage

// PNGDecoder decodes PNG bytes into unpremultiplied RGBA pixels.
type PNGDecoder = graphics.PNGDecoder

// Image is a Kitty graphics image stored on the active screen.
type Image struct {
	ID, Number    uint32
	Width, Height uint32
	Format        ImageFormat
	Generation    uint64

	// Pending is true when pixel data has not yet been loaded (for example,
	// during incremental snapshot restoration).
	Pending bool

	// Data is a copy of the currently displayed frame's decoded pixel bytes,
	// or nil when Pending is true.
	Data []byte
}

// ImagePlacement describes where a Kitty graphics image is placed on the active screen.
type ImagePlacement struct {
	ImageID     uint32
	PlacementID uint32

	// Position is the anchor cell in the requested [Area]. HasPosition is false
	// for virtual placements or placements whose anchor falls outside the area.
	Position    Point
	HasPosition bool

	Virtual  bool
	Relative bool

	// OffsetX and OffsetY are pixel offsets from the top-left of the anchor cell.
	OffsetX, OffsetY uint32

	// SourceX, SourceY, SourceWidth, SourceHeight define the cropped source rectangle.
	SourceX, SourceY          uint32
	SourceWidth, SourceHeight uint32

	// Columns and Rows are the target display size in cells (0 means auto).
	Columns, Rows uint32

	// Z is the stacking order (< 0 behind text, >= 0 in front of text).
	Z int32
}

func imageFromInternal(img *graphics.Image) Image {
	rd := img.RenderData()
	var data []byte
	if b, ok := rd.Bytes(); ok {
		data = append([]byte(nil), b...)
	}
	return Image{
		ID:         img.ID,
		Number:     img.Number,
		Width:      img.Width,
		Height:     img.Height,
		Format:     img.Format,
		Generation: img.Generation,
		Pending:    rd.Pending(),
		Data:       data,
	}
}

// ImagesGeneration returns a monotonic counter incremented whenever the active
// screen's Kitty graphics images or placements change.
func (t *Terminal) ImagesGeneration() uint64 {
	return t.terminal.Screen().KittyImages.Dirty()
}

// AdvanceImageAnimations advances all playing Kitty graphics animations on the
// active screen to monotonic clock elapsed (in milliseconds precision). It
// returns the delay until the next frame change, or ok=false if no animations
// are playing.
func (t *Terminal) AdvanceImageAnimations(elapsed time.Duration) (nextDelay time.Duration, ok bool) {
	if elapsed < 0 {
		elapsed = 0
	}
	delayMs, active := t.terminal.Screen().KittyImages.AnimationTick(uint64(elapsed / time.Millisecond))
	if !active {
		return 0, false
	}
	return time.Duration(delayMs) * time.Millisecond, true
}

// Image returns the Kitty graphics image with the given ID on the active screen.
func (t *Terminal) Image(id uint32) (Image, bool) {
	img := t.terminal.Screen().KittyImages.ImageByID(id)
	if img == nil {
		return Image{}, false
	}
	return imageFromInternal(img), true
}

// Images yields all Kitty graphics images stored on the active screen, ordered by ID.
func (t *Terminal) Images() iter.Seq[Image] {
	return func(yield func(Image) bool) {
		imgs := t.terminal.Screen().KittyImages.Images()
		ids := make([]uint32, 0, len(imgs))
		for id := range imgs {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			if !yield(imageFromInternal(imgs[id])) {
				return
			}
		}
	}
}

// ImagePlacements yields all Kitty graphics placements on the active screen,
// ordered by (ImageID, PlacementID), with anchor coordinates mapped into area a.
func (t *Terminal) ImagePlacements(a Area) iter.Seq[ImagePlacement] {
	return func(yield func(ImagePlacement) bool) {
		if int(a) >= len(areas) {
			return
		}
		sc := t.terminal.Screen()
		st := sc.KittyImages
		tag := areas[a]
		pls := st.Placements()
		keys := make([]graphics.PlacementKey, 0, len(pls))
		for k := range pls {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, func(x, y graphics.PlacementKey) int {
			if c := cmp.Compare(x.Image, y.Image); c != 0 {
				return c
			}
			if x.ID.External != y.ID.External {
				if x.ID.External {
					return 1
				}
				return -1
			}
			return cmp.Compare(x.ID.ID, y.ID.ID)
		})
		for _, k := range keys {
			p := pls[k]
			var pid uint32
			if k.ID.External {
				pid = k.ID.ID
			}
			out := ImagePlacement{
				ImageID:      k.Image,
				PlacementID:  pid,
				Virtual:      p.Virtual(),
				Relative:     p.Relative != nil,
				OffsetX:      p.OffsetX,
				OffsetY:      p.OffsetY,
				SourceX:      p.SourceX,
				SourceY:      p.SourceY,
				SourceWidth:  p.SourceWidth,
				SourceHeight: p.SourceHeight,
				Columns:      p.Columns,
				Rows:         p.Rows,
				Z:            p.Z,
			}
			if p.Pin != nil {
				if pt, ok := sc.Pages.PointFromPin(tag, *p.Pin); ok {
					out.Position = Point{Area: a, X: pt.X, Y: pt.Y}
					out.HasPosition = true
				}
			}
			if !yield(out) {
				return
			}
		}
	}
}

// ImageFrame is a frame of a stored Kitty graphics image whose pixels are
// there.
type ImageFrame struct {
	// AltScreen is true for an image of the alternate screen.
	AltScreen bool
	ImageID   uint32
	// Transmission tells the image apart from others that have its ID before
	// or after it: one transmitted again has another.
	Transmission uint64
	// Frame is 1 for the image itself, 2 and on for its animation's frames.
	Frame uint32
	// Pixels are the terminal's own, as long as it does not change: read
	// them only.
	Pixels []byte
}

// ImageFrames yields the frames of the Kitty graphics images of both screens
// whose pixels are there, the primary screen's first, by image ID and frame.
// Nothing is copied.
func (t *Terminal) ImageFrames() iter.Seq[ImageFrame] {
	return func(yield func(ImageFrame) bool) {
		for _, key := range [...]screen.Key{screen.Primary, screen.Alternate} {
			s := t.terminal.Screens.Get(key)
			if s == nil {
				continue
			}
			imgs := s.KittyImages.Images()
			ids := make([]uint32, 0, len(imgs))
			for id := range imgs {
				ids = append(ids, id)
			}
			slices.Sort(ids)
			for _, id := range ids {
				img := imgs[id]
				n := uint32(1)
				if img.Animation != nil {
					n = uint32(img.Animation.FrameCount())
				}
				for frame := uint32(1); frame <= n; frame++ {
					px, ok := img.FrameData(frame)
					if !ok {
						continue
					}
					if !yield(ImageFrame{
						AltScreen:    key == screen.Alternate,
						ImageID:      id,
						Transmission: img.Transmission,
						Frame:        frame,
						Pixels:       px,
					}) {
						return
					}
				}
			}
		}
	}
}
