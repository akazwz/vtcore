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

	// ImageID, Frame, and Bytes describe the payload for SnapshotProgressImage.
	ImageID uint32
	Frame   uint32
	Bytes   int
}

// EncodeSnapshot writes a complete binary snapshot of the terminal (including
// active screens, scrollback history, Kitty images, and any pending parser
// continuation) to w.
func (t *Terminal) EncodeSnapshot(w io.Writer) error {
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
	})
}

// PackSnapshot returns the snapshot in snap with the pixels of its Kitty
// graphics images packed for a network: each image's rows filtered as PNG's
// Sub filter does, an opaque image's alpha left out, and DEFLATE, in records
// of vtcore's own (a photo of 3456x2234 takes 7.75 MB in place of 30.9 MB).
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
