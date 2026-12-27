package vtcore

import (
	"errors"
	"io"
	"math"

	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/snapshot"
	"github.com/akazwz/vtcore/internal/stream"
	"github.com/akazwz/vtcore/internal/terminal"
)

// Snapshot errors.
var (
	ErrContinuationDisabled    = stream.ErrContinuationDisabled
	ErrContinuationUnavailable = stream.ErrContinuationUnavailable
)

// SnapshotDecodeOptions configures [DecodeSnapshot] and [SnapshotDecoder.Ready].
type SnapshotDecodeOptions struct {
	// MaxContinuationBytes is the maximum parser continuation payload accepted
	// from the snapshot. 0 rejects non-ground continuations.
	MaxContinuationBytes int

	// CompressHistory compresses restored history pages when supported.
	CompressHistory bool

	// ContinuationMaxBytes configures continuation tracking on the restored
	// terminal (for subsequent [Terminal.EncodeSnapshot] calls).
	ContinuationMaxBytes int

	// CellWidth and CellHeight are the pixel size of a cell for a snapshot
	// that has none (one of a terminal whose cell size was not known), 0 if
	// unknown. A snapshot that has one keeps it: its images were placed in
	// it, and [Terminal.Size] reports it.
	CellWidth, CellHeight int

	// KittyImageLimit, ImageLimits, and DecodePNG configure Kitty graphics on
	// the restored terminal.
	KittyImageLimit int
	ImageLimits     ImageLimits
	DecodePNG       PNGDecoder

	// EnableGlyphs, Name, TerminfoName, and Attributes are as in [Options]:
	// what the application is, which a snapshot does not carry, as the
	// application that restores it may be another.
	EnableGlyphs bool
	Name         string
	TerminfoName string
	Attributes   *DeviceAttributes

	// ShellRedrawsPrompt is as in [Options], but only from the next full reset
	// on: until then the restored terminal goes on with what the snapshot has.
	ShellRedrawsPrompt bool

	// Events are attached to the restored terminal.
	Events Events
}

// DefaultSnapshotDecodeOptions returns decode options with a 64 KiB
// continuation limit.
func DefaultSnapshotDecodeOptions() SnapshotDecodeOptions {
	return SnapshotDecodeOptions{
		MaxContinuationBytes: 64 * 1024,
		ContinuationMaxBytes: 64 * 1024,
	}
}

// SnapshotProgressKind identifies what a [SnapshotDecoder.Next] step restored.
type SnapshotProgressKind uint8

// Snapshot progress kinds.
const (
	SnapshotProgressPage SnapshotProgressKind = iota
	SnapshotProgressKittyPayload
)

// SnapshotProgress reports one incremental restoration step from
// [SnapshotDecoder.Next].
type SnapshotProgress struct {
	Kind SnapshotProgressKind

	// AltScreen is true when the restored item belongs to the alternate screen.
	AltScreen bool

	// Rows is the number of rows prepended for SnapshotProgressPage (0 if dropped).
	Rows int

	// ImageID, Frame, and Bytes describe the payload for SnapshotProgressKittyPayload.
	ImageID uint32
	Frame   uint32
	Bytes   int
}

// EncodeSnapshot writes a complete binary snapshot of the terminal (including
// active screens, scrollback history, Kitty images, and any pending parser
// continuation) to w.
func (t *Terminal) EncodeSnapshot(w io.Writer) error {
	return t.encodeSnapshot(w, nil)
}

// EncodeSnapshotSplit writes the snapshot as [SplitSnapshot] leaves it, without
// the pixels of its Kitty graphics images, and returns those as SplitSnapshot
// does: the text of a terminal goes ahead of its pictures, and they are not
// copied while whatever writes to the terminal waits. Their [SnapshotImage]
// Pixels are the terminal's own, which it never writes again: a program that
// works on a frame later works on a copy, made then. So they can be read,
// packed and sent apart from the terminal, while it goes on. Like a write, it
// is not called while the terminal is read.
func (t *Terminal) EncodeSnapshotSplit(w io.Writer) ([]SnapshotImage, error) {
	payloads := []snapshot.Payload{}
	if err := t.encodeSnapshot(w, &payloads); err != nil {
		return nil, err
	}
	return snapshotImages(payloads), nil
}

func (t *Terminal) encodeSnapshot(w io.Writer, payloads *[]snapshot.Payload) error {
	var cont []byte
	b, err := t.stream.AppendContinuation(nil)
	if err != nil {
		if !errors.Is(err, stream.ErrContinuationDisabled) || !t.stream.Ground() {
			return err
		}
	} else {
		cont = b
	}
	return snapshot.Encode(w, t.terminal, snapshot.EncodeOptions{
		Continuation: snapshot.Continuation{Bytes: cont},
		Payloads:     payloads,
	})
}

// PackSnapshot returns the snapshot in snap with the pixels of its Kitty
// graphics images packed for a network: each image's rows filtered as PNG's
// Sub filter does, an opaque image's alpha left out, and DEFLATE, in records
// of vtcore's own.
// [DecodeSnapshot] and [SnapshotDecoder] read them; Ghostty's decoders skip
// them, and the images stay pending. The rest is as it was; with nothing to
// pack, the result is snap itself. It is a function of the bytes alone, so it
// runs apart from the terminal, holding up nothing that writes to it.
func PackSnapshot(snap []byte) ([]byte, error) {
	return snapshot.Pack(snap)
}

func finishDecodedSnapshot(d *snapshot.Decoded, opts SnapshotDecodeOptions) *Terminal {
	cellW, cellH := snapshotCellSize(d.Terminal, opts)
	t := wrapTerminal(d.Terminal, Options{
		Size: Size{
			Cols:       d.Terminal.Cols,
			Rows:       d.Terminal.Rows,
			CellWidth:  cellW,
			CellHeight: cellH,
		},
		ContinuationMaxBytes: opts.ContinuationMaxBytes,
		KittyImageLimit:      opts.KittyImageLimit,
		ImageLimits:          opts.ImageLimits,
		DecodePNG:            opts.DecodePNG,
		EnableGlyphs:         opts.EnableGlyphs,
		Name:                 opts.Name,
		TerminfoName:         opts.TerminfoName,
		Attributes:           opts.Attributes,
		ShellRedrawsPrompt:   opts.ShellRedrawsPrompt,
		Events:               opts.Events,
	})
	for _, key := range [...]screen.Key{screen.Primary, screen.Alternate} {
		if sc := d.Terminal.Screens.Get(key); sc != nil {
			sc.KittyImages.Limits = opts.ImageLimits
			sc.KittyImages.DecodePNG = opts.DecodePNG
		}
	}
	if len(d.Continuation.Bytes) > 0 {
		t.stream.NextSlice(d.Continuation.Bytes)
	}
	return t
}

// snapshotCellSize is the pixel size of a cell of a restored terminal: the one
// the snapshot was taken at (its size in pixels over its cells), which its
// Kitty images are placed in, else the options'. The size in pixels is made to
// agree with it, as [Terminal.Resize] does: what Size reports and what images
// are placed in are one.
func snapshotCellSize(tm *terminal.Terminal, opts SnapshotDecodeOptions) (w, h int) {
	if tm.Cols > 0 && tm.Rows > 0 {
		w, h = int(tm.WidthPx)/tm.Cols, int(tm.HeightPx)/tm.Rows
		if w > 0 && h > 0 {
			return w, h
		}
	}
	w, h = opts.CellWidth, opts.CellHeight
	if w > 0 && h > 0 {
		tm.WidthPx = uint32(min(uint64(tm.Cols)*uint64(w), math.MaxUint32))
		tm.HeightPx = uint32(min(uint64(tm.Rows)*uint64(h), math.MaxUint32))
	}
	return w, h
}

func snapshotInternalDecodeOpts(opts SnapshotDecodeOptions) snapshot.DecodeOptions {
	imgLimit := max(opts.KittyImageLimit, 0)
	return snapshot.DecodeOptions{
		MaxContinuationBytes:   opts.MaxContinuationBytes,
		CompressHistory:        opts.CompressHistory,
		KittyImageStorageLimit: &imgLimit,
		KittyImageLimits:       opts.ImageLimits,
		DecodePNG:              opts.DecodePNG,
	}
}

// DecodeSnapshot decodes a complete snapshot from r and returns the restored
// [Terminal]. Any trailing bytes after FINISH are left unread on r.
func DecodeSnapshot(r io.Reader, opts SnapshotDecodeOptions) (*Terminal, error) {
	d, err := snapshot.Decode(r, snapshotInternalDecodeOpts(opts))
	if err != nil {
		return nil, err
	}
	return finishDecodedSnapshot(d, opts), nil
}

// SnapshotDecoder restores a snapshot incrementally: call [SnapshotDecoder.Ready]
// to obtain a live renderable terminal immediately, then loop [SnapshotDecoder.Next]
// to load scrollback history and Kitty image payloads in the background.
type SnapshotDecoder struct {
	inner *snapshot.Decoder
}

// NewSnapshotDecoder creates an incremental decoder reading from r.
func NewSnapshotDecoder(r io.Reader) *SnapshotDecoder {
	return &SnapshotDecoder{inner: snapshot.NewDecoder(r)}
}

// Ready decodes through the READY checkpoint and returns a usable [Terminal].
func (d *SnapshotDecoder) Ready(opts SnapshotDecodeOptions) (*Terminal, error) {
	dec, err := d.inner.Ready(snapshotInternalDecodeOpts(opts))
	if err != nil {
		return nil, err
	}
	return finishDecodedSnapshot(dec, opts), nil
}

// Next decodes one remaining history page or Kitty image payload and applies it
// to t. It returns (nil, nil) once the FINISH marker has been consumed.
func (d *SnapshotDecoder) Next(t *Terminal) (*SnapshotProgress, error) {
	p, err := d.inner.Next(t.terminal)
	if err != nil || p == nil {
		return nil, err
	}
	switch p.Kind {
	case snapshot.ProgressImageKind:
		return &SnapshotProgress{
			Kind:      SnapshotProgressKittyPayload,
			AltScreen: p.Image.Key == screen.Alternate,
			ImageID:   p.Image.ImageID,
			Frame:     p.Image.Frame,
			Bytes:     p.Image.Bytes,
		}, nil
	default:
		return &SnapshotProgress{
			Kind:      SnapshotProgressPage,
			AltScreen: p.Page.Key == screen.Alternate,
			Rows:      p.Page.Rows,
		}, nil
	}
}

// SnapshotImage is the pixels of a frame of a Kitty graphics image that
// [SplitSnapshot] left out of a snapshot, for [SnapshotDecoder.Apply].
type SnapshotImage struct {
	// AltScreen is true for an image of the alternate screen.
	AltScreen bool
	ImageID   uint32
	// Frame is 1 for the image itself, 2 and on for its animation's frames.
	Frame uint32
	// Transmission is the image's ([ImageFrame.Transmission], the one
	// [Events.ImageEdit] tells) of [Terminal.EncodeSnapshotSplit]: output
	// that works on another image with its ID does not need these pixels.
	// 0 of [SplitSnapshot], as a snapshot does not say.
	Transmission uint64
	// Pixels are the frame's pixels as the terminal keeps them; nil when the
	// snapshot had them packed ([PackSnapshot]). Of [Terminal.EncodeSnapshotSplit]
	// they are the terminal's own memory, which it does not write again.
	Pixels []byte

	payload snapshot.Payload
}

// Record is the snapshot's record of the pixels: [SnapshotImage.RecordHead] and
// Pixels. Of [Terminal.EncodeSnapshotSplit] it is made, a copy of the pixels.
func (i *SnapshotImage) Record() []byte { return i.payload.Whole() }

// RecordHead is the record up to the pixels: the record is RecordHead and
// Pixels after it, to send without a copy of the pixels in one record. Of a
// packed record it is the record.
func (i *SnapshotImage) RecordHead() []byte { return i.payload.Head() }

// Pack returns the record with the pixels packed for a network, as
// [PackSnapshot] packs them, or [SnapshotImage.Record] when that is no
// smaller. Like PackSnapshot it holds up nothing that writes to the terminal.
func (i *SnapshotImage) Pack() ([]byte, error) { return i.payload.Pack() }

// SplitSnapshot returns the snapshot in snap with the pixels of its Kitty
// graphics images left out, and the pixels, a frame at a time, in the order
// the snapshot had them: those on screen first. Decoded, the rest is the
// terminal at once, with its images pending; [SnapshotDecoder.Apply] gives an
// image the pixels of a frame when they come, so the text of a terminal need
// not wait for its pictures. head is snap itself when it has no pixels; the
// pixels are of snap.
func SplitSnapshot(snap []byte) (head []byte, images []SnapshotImage, err error) {
	head, payloads, err := snapshot.Split(snap)
	if err != nil {
		return nil, nil, err
	}
	return head, snapshotImages(payloads), nil
}

func snapshotImages(payloads []snapshot.Payload) []SnapshotImage {
	images := make([]SnapshotImage, len(payloads))
	for i, p := range payloads {
		images[i] = SnapshotImage{
			AltScreen:    p.Key == screen.Alternate,
			ImageID:      p.Image,
			Frame:        p.Frame,
			Transmission: p.Transmission,
			Pixels:       p.Pixels,
			payload:      p,
		}
	}
	return images
}

// Apply gives an image of the snapshot the pixels of a frame that
// [SplitSnapshot] left out of it, a [SnapshotImage.Record] or its packed
// [SnapshotImage.Pack], as [SnapshotDecoder.Next] does those in it: if the
// image is still the one the snapshot had, and the frame still pending. Else
// it changes nothing, and the progress reports no bytes. It can be called once
// Ready returned, after the history too. A record that does not read is an
// error and changes nothing.
func (d *SnapshotDecoder) Apply(t *Terminal, record []byte) (*SnapshotProgress, error) {
	p, err := d.inner.Apply(t.terminal, record)
	if err != nil {
		return nil, err
	}
	return &SnapshotProgress{
		Kind:      SnapshotProgressKittyPayload,
		AltScreen: p.Image.Key == screen.Alternate,
		ImageID:   p.Image.ImageID,
		Frame:     p.Image.Frame,
		Bytes:     p.Image.Bytes,
	}, nil
}

// Pending reports how many bytes of pixels a frame of an image of the
// snapshot still waits for, frame 1 being the image itself: ok is false when
// they came, or the image is gone or another.
func (d *SnapshotDecoder) Pending(t *Terminal, altScreen bool, imageID, frame uint32) (n int, ok bool) {
	return d.inner.Pending(t.terminal, screenKey(altScreen), imageID, frame)
}

// Fill gives a pending frame of an image of the snapshot pixels the caller
// already has, as [SnapshotDecoder.Apply] gives it those of a record: false,
// and nothing changed, unless [SnapshotDecoder.Pending] reports len(pixels).
// The terminal keeps pixels, and may draw into them later.
func (d *SnapshotDecoder) Fill(t *Terminal, altScreen bool, imageID, frame uint32, pixels []byte) bool {
	return d.inner.Fill(t.terminal, screenKey(altScreen), imageID, frame, pixels)
}

func screenKey(alt bool) screen.Key {
	if alt {
		return screen.Alternate
	}
	return screen.Primary
}
