// Ported from Ghostty src/terminal/snapshot/snapshot.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package snapshot

import (
	"errors"
	"io"
	"math"

	"github.com/akazwz/vtcore/internal/kitty/graphics"
	"github.com/akazwz/vtcore/internal/page"
	"github.com/akazwz/vtcore/internal/pagelist"
	"github.com/akazwz/vtcore/internal/screen"
	"github.com/akazwz/vtcore/internal/terminal"
)

var (
	// ErrDuplicateScreen means more than one SCREEN record named the same screen key.
	ErrDuplicateScreen = errors.New("snapshot: duplicate screen")

	// ErrDecoderNotReady means Decoder.Next was called before Decoder.Ready succeeded.
	ErrDecoderNotReady = errors.New("snapshot: decoder not ready")

	// ErrDecoderFailed means a prior Decoder call failed and invalidated stream position.
	ErrDecoderFailed = errors.New("snapshot: decoder failed")

	// ErrUnexpectedHistoryKey means a HISTORY record named a screen key not declared by TERMINAL.
	ErrUnexpectedHistoryKey = errors.New("snapshot: unexpected history screen key")

	// ErrDuplicateHistory means more than one HISTORY record named the same screen key.
	ErrDuplicateHistory = errors.New("snapshot: duplicate history")

	// ErrTrailingData means DecodeExact encountered extra bytes after the FINISH record.
	ErrTrailingData = errors.New("snapshot: trailing data after finish")
)

// EncodeOptions configures Encode.
type EncodeOptions struct {
	Continuation Continuation
	// Payloads, if not nil, takes the records of the images' pixels in place
	// of the snapshot: each is appended, its Pixels the terminal's own, not
	// copied, and its Record nil. The snapshot is then as Split leaves it. The
	// terminal does not write those pixels again (graphics.Image.ShareFrame).
	Payloads *[]Payload
}

var allScreenKeys = [2]screen.Key{screen.Primary, screen.Alternate}

// Encode writes a complete terminal snapshot to dst.
func Encode(dst io.Writer, tm *terminal.Terminal, opts EncodeOptions) error {
	if err := validateContinuation(opts.Continuation); err != nil {
		return err
	}

	rw := newRecordWriter(dst)
	defer rw.release()
	rw.payloads = opts.Payloads

	var kittyPlans [2]*kittyScreenPlan
	for _, key := range allScreenKeys {
		if s := tm.Screens.Get(key); s != nil {
			kittyPlans[key] = newKittyScreenPlan(s, key)
		}
	}

	// 1. Envelope
	if err := encodeEnvelope(dst); err != nil {
		return err
	}

	// 2. TERMINAL
	if err := encodeTerminal(tm, &rw); err != nil {
		return err
	}

	// 3. Each SCREEN + optional KITTY_IMAGE_STORAGE
	for _, key := range allScreenKeys {
		s := tm.Screens.Get(key)
		if s == nil {
			continue
		}
		if err := encodeScreen(s, key, &rw); err != nil {
			return err
		}
		if plan := kittyPlans[key]; plan != nil {
			if err := plan.encodeStorage(&rw); err != nil {
				return err
			}
		}
	}

	// 4. CONTINUATION
	if err := encodeContinuation(opts.Continuation, &rw); err != nil {
		return err
	}

	// 5. READY
	if err := encodeCheckpoint(CheckpointReady, &rw); err != nil {
		return err
	}

	activeKey := tm.Screens.ActiveKey()
	otherKey := screen.Alternate
	if activeKey == screen.Alternate {
		otherKey = screen.Primary
	}

	// 6. Viewport Kitty payloads for active screen
	if plan := kittyPlans[activeKey]; plan != nil {
		if err := plan.encodeViewportPayloads(&rw); err != nil {
			return err
		}
	}

	// 7. Each screen's HISTORY (with per-page placements and history payloads)
	for _, key := range allScreenKeys {
		s := tm.Screens.Get(key)
		if s == nil {
			continue
		}
		if err := encodeHistory(s, key, &rw, kittyPlans[key]); err != nil {
			return err
		}
	}

	// 8. Inactive viewport payloads, then remaining payloads (active first, then other)
	if plan := kittyPlans[otherKey]; plan != nil {
		if err := plan.encodeViewportPayloads(&rw); err != nil {
			return err
		}
	}
	if plan := kittyPlans[activeKey]; plan != nil {
		if err := plan.encodeRemainingPayloads(&rw); err != nil {
			return err
		}
	}
	if plan := kittyPlans[otherKey]; plan != nil {
		if err := plan.encodeRemainingPayloads(&rw); err != nil {
			return err
		}
	}

	// 9. FINISH
	return encodeCheckpoint(CheckpointFinish, &rw)
}

// DecodeOptions configures snapshot decoding.
type DecodeOptions struct {
	MaxContinuationBytes   int
	CompressHistory        bool
	KittyImageStorageLimit *int

	// KittyImageLimits and DecodePNG are given to the restored screens'
	// image storages before their images are restored, so that an image that
	// was being loaded goes on loading with them.
	KittyImageLimits graphics.Limits
	DecodePNG        graphics.PNGDecoder
}

// Decoded holds the restored Terminal and metadata produced at READY or full Decode.
type Decoded struct {
	Terminal     *terminal.Terminal
	Continuation Continuation
	HistoryRows  map[screen.Key]uint64
	Kitty        [2]KittyCounts
}

// ProgressKind discriminates Progress events returned by Decoder.Next.
type ProgressKind uint8

const (
	ProgressPageKind ProgressKind = iota
	ProgressImageKind
)

// Progress reports one history page or Kitty image payload consumed by Decoder.Next.
type Progress struct {
	Kind  ProgressKind
	Page  ProgressPage
	Image ProgressImage
}

// ProgressPage describes one history PAGE record processed by Decoder.Next.
type ProgressPage struct {
	Key       screen.Key
	Rows      int
	Remaining uint32
}

// ProgressImage describes one KITTY_IMAGE_PAYLOAD record processed by Decoder.Next.
type ProgressImage struct {
	Key     screen.Key
	ImageID uint32
	Frame   uint32
	Bytes   int
}

type decoderState uint8

const (
	decoderStart decoderState = iota
	decoderHistory
	decoderFinished
	decoderFailed
)

type historySequence struct {
	key       screen.Key
	remaining uint32
	apply     bool
}

// Decoder incrementally restores a snapshot: Ready decodes through READY, and
// Next streams history pages and Kitty image payloads through FINISH.
type Decoder struct {
	source io.Reader
	state  decoderState

	generations      map[screen.Key]uint
	kittyGenerations map[screen.Key]uint64
	routed           [2]bool
	pending          int
	current          *historySequence
	cols             int
	pageOpts         HistoryDecodeOptions

	pendingHeader *RecordHeader
	pendingErr    error
}

// NewDecoder returns an incremental snapshot decoder reading from r.
func NewDecoder(r io.Reader) *Decoder {
	return &Decoder{source: &scratchReader{r: r}, state: decoderStart}
}

// Ready decodes through the READY marker and returns the renderable terminal.
func (d *Decoder) Ready(opts DecodeOptions) (*Decoded, error) {
	if d.state != decoderStart {
		panic("snapshot: Decoder.Ready called more than once")
	}
	fail := true
	defer func() {
		if fail {
			d.state = decoderFailed
		}
	}()

	r := d.source
	if err := decodeEnvelope(r); err != nil {
		return nil, err
	}

	termHdr, err := nextHeader(r)
	if err != nil {
		return nil, err
	}
	tm, err := decodeTerminal(r, termHdr)
	if err != nil {
		return nil, err
	}

	screenCount := 1
	if tm.Screens.Get(screen.Alternate) != nil {
		screenCount = 2
	}

	primary := tm.Screens.Get(screen.Primary)
	expBytes, expLines := primary.Pages.Limits()
	screenOpts := screen.Options{
		Cols:             tm.Cols,
		Rows:             tm.Rows,
		KittyImageLimit:  opts.KittyImageStorageLimit,
		KittyImageLimits: opts.KittyImageLimits,
		DecodePNG:        opts.DecodePNG,
	}
	if expBytes != math.MaxInt {
		b := expBytes
		screenOpts.MaxScrollbackBytes = &b
	}
	if expLines != math.MaxInt {
		l := expLines
		screenOpts.MaxScrollbackLines = &l
	}

	var routed [2]bool
	historyRows := make(map[screen.Key]uint64, screenCount)
	hdr, err := nextHeader(r)
	if err != nil {
		return nil, err
	}
	for range screenCount {
		// The screens that the terminal was made with are replaced: their
		// pages are used again. A screen is replaced once.
		ds, err := decodeScreenReusing(r, hdr, screenOpts, func(k screen.Key) *screen.Screen {
			if routed[k] {
				return nil
			}
			return tm.Screens.Get(k)
		})
		if err != nil {
			return nil, err
		}
		if tm.Screens.Get(ds.Key) == nil {
			return nil, ErrUnexpectedScreenKey
		}
		if routed[ds.Key] {
			return nil, ErrDuplicateScreen
		}
		// A screen can have pages of other widths until it is resized, but what
		// reads a terminal, such as a renderer, relies on one.
		for n := ds.Screen.Pages.First(); n != nil; n = n.Next() {
			if n.Cols() != tm.Cols {
				return nil, ErrPageColumns
			}
		}
		routed[ds.Key] = true
		historyRows[ds.Key] = ds.HistoryRows
		tm.Screens.Replace(ds.Key, ds.Screen)

		hdr, err = nextHeader(r)
		if err != nil {
			return nil, err
		}
		if hdr.Tag == TagKittyImageStorage {
			if err := decodeKittyStorage(r, hdr, ds.Key, tm.Screens.Get(ds.Key)); err != nil {
				return nil, err
			}
			hdr, err = nextHeader(r)
			if err != nil {
				return nil, err
			}
		}
	}

	// Switching screens ends the hyperlink of the cursor and relies on that the
	// other screen has none.
	for _, key := range allScreenKeys {
		if s := tm.Screens.Get(key); s != nil && key != tm.Screens.ActiveKey() {
			s.EndHyperlink()
		}
	}

	cont, err := decodeContinuation(r, hdr, opts.MaxContinuationBytes)
	if err != nil {
		return nil, err
	}

	readyHdr, err := nextHeader(r)
	if err != nil {
		return nil, err
	}
	if err := decodeCheckpoint(CheckpointReady, r, readyHdr); err != nil {
		return nil, err
	}

	generations := make(map[screen.Key]uint, screenCount)
	kittyGens := make(map[screen.Key]uint64, screenCount)
	var kittyCounts [2]KittyCounts
	for _, key := range allScreenKeys {
		s := tm.Screens.Get(key)
		if s == nil {
			continue
		}
		generations[key] = tm.Screens.Generation(key)
		kittyGens[key] = s.KittyImages.Generation()
		kittyCounts[key] = kittyCountsFromStorage(s.KittyImages)
	}

	d.generations = generations
	d.kittyGenerations = kittyGens
	d.routed = [2]bool{}
	d.pending = screenCount
	d.current = nil
	d.cols = tm.Cols
	d.pageOpts = HistoryDecodeOptions{Compress: opts.CompressHistory}
	d.pendingHeader = nil
	d.pendingErr = nil
	d.state = decoderHistory
	fail = false

	return &Decoded{
		Terminal:     tm,
		Continuation: cont,
		HistoryRows:  historyRows,
		Kitty:        kittyCounts,
	}, nil
}

// Next decodes one history page or Kitty image payload, returning nil when FINISH is reached.
func (d *Decoder) Next(tm *terminal.Terminal) (*Progress, error) {
	switch d.state {
	case decoderStart:
		return nil, ErrDecoderNotReady
	case decoderFailed:
		return nil, ErrDecoderFailed
	case decoderFinished:
		return nil, nil
	}
	fail := true
	defer func() {
		if fail {
			d.state = decoderFailed
		}
	}()

	for {
		hdr, err := d.takeHeader()
		if err != nil {
			return nil, err
		}

		if hdr.Tag == TagKittyImagePayload || hdr.Tag == TagKittyImagePackedPayload {
			prog, err := d.nextPayload(tm, hdr)
			if err != nil {
				return nil, err
			}
			fail = false
			return prog, nil
		}

		if d.current != nil {
			if d.current.remaining > 0 {
				prog, err := d.nextPage(tm, d.current, hdr)
				if err != nil {
					return nil, err
				}
				fail = false
				return prog, nil
			}
			d.current = nil
		}

		if d.pending == 0 {
			if err := decodeCheckpoint(CheckpointFinish, d.source, hdr); err != nil {
				return nil, err
			}
			if page.SlowChecks {
				for key := range d.generations {
					if s := tm.Screens.Get(key); s != nil {
						s.Pages.AssertIntegrity()
						s.AssertIntegrity()
					}
				}
			}
			d.state = decoderFinished
			fail = false
			return nil, nil
		}

		d.pending--
		var manifest historyDecoder
		if err := manifest.init(d.source, hdr); err != nil {
			return nil, err
		}
		key := manifest.header.Key
		if _, declared := d.generations[key]; !declared {
			return nil, ErrUnexpectedHistoryKey
		}
		if d.routed[key] {
			return nil, ErrDuplicateHistory
		}
		d.routed[key] = true
		d.current = &historySequence{
			key:       key,
			remaining: manifest.header.PageCount,
			apply:     true,
		}
	}
}

func (d *Decoder) takeHeader() (RecordHeader, error) {
	if d.pendingErr != nil {
		err := d.pendingErr
		d.pendingErr = nil
		return RecordHeader{}, err
	}
	if d.pendingHeader != nil {
		h := *d.pendingHeader
		d.pendingHeader = nil
		return h, nil
	}
	return nextHeader(d.source)
}

func (d *Decoder) restoredScreen(tm *terminal.Terminal, key screen.Key) *screen.Screen {
	s := tm.Screens.Get(key)
	if s == nil {
		return nil
	}
	gen, ok := d.generations[key]
	if !ok || tm.Screens.Generation(key) != gen {
		return nil
	}
	return s
}

func (d *Decoder) nextPayload(tm *terminal.Terminal, hdr RecordHeader) (*Progress, error) {
	return d.payload(tm, d.source, hdr)
}

// payload applies the payload record of hdr, read from r.
func (d *Decoder) payload(tm *terminal.Terminal, r io.Reader, hdr RecordHeader) (*Progress, error) {
	targets := make(map[screen.Key]kittyPayloadTarget, len(d.generations))
	for key := range d.generations {
		if t, ok := d.payloadTarget(tm, key); ok {
			targets[key] = t
		}
	}
	res, err := decodeKittyPayload(r, hdr, targets)
	if err != nil {
		return nil, err
	}
	if _, declared := d.generations[res.key]; !declared {
		return nil, ErrUnexpectedKittyKey
	}
	return &Progress{
		Kind: ProgressImageKind,
		Image: ProgressImage{
			Key:     res.key,
			ImageID: res.imageID,
			Frame:   res.frame,
			Bytes:   res.bytes,
		},
	}, nil
}

func (d *Decoder) nextPage(tm *terminal.Terminal, seq *historySequence, hdr RecordHeader) (*Progress, error) {
	var dest *screen.Screen
	if seq.apply && tm.Cols == d.cols {
		dest = d.restoredScreen(tm, seq.key)
	}

	seq.remaining--
	var applied *screen.Screen
	var rows int
	if dest == nil {
		seq.apply = false
		if err := discardPage(d.source, hdr); err != nil {
			return nil, err
		}
	} else {
		r, err := decodeHistoryPage(d.source, hdr, dest, d.pageOpts)
		if err != nil {
			if errors.Is(err, pagelist.ErrMaxSizeExceeded) || errors.Is(err, pagelist.ErrMaxLinesExceeded) {
				seq.apply = false
			} else {
				return nil, err
			}
		} else {
			applied = dest
			rows = r
		}
	}

	prog := &Progress{
		Kind: ProgressPageKind,
		Page: ProgressPage{
			Key:       seq.key,
			Rows:      rows,
			Remaining: seq.remaining,
		},
	}

	following, err := nextHeader(d.source)
	if err != nil {
		d.pendingErr = err
		return prog, nil
	}
	if following.Tag == TagKittyImagePagePlacements {
		var target *kittyPageTarget
		if applied != nil {
			target = &kittyPageTarget{
				screen:   applied,
				page:     applied.Pages.First(),
				readyGen: d.kittyGenerations[seq.key],
			}
		}
		if err := decodeKittyPagePlacements(d.source, following, seq.key, target); err != nil {
			return nil, err
		}
		return prog, nil
	}

	d.pendingHeader = &following
	return prog, nil
}

// Decode restores a complete snapshot through FINISH, leaving any trailing bytes unread.
func Decode(r io.Reader, opts DecodeOptions) (*Decoded, error) {
	dec := NewDecoder(r)
	res, err := dec.Ready(opts)
	if err != nil {
		return nil, err
	}
	for {
		prog, err := dec.Next(res.Terminal)
		if err != nil {
			return nil, err
		}
		if prog == nil {
			break
		}
	}
	return res, nil
}

// DecodeExact restores a complete snapshot and requires EOF immediately after FINISH.
func DecodeExact(r io.Reader, opts DecodeOptions) (*Decoded, error) {
	res, err := Decode(r, opts)
	if err != nil {
		return nil, err
	}
	var one [1]byte
	n, err := r.Read(one[:])
	if n > 0 {
		return nil, ErrTrailingData
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return res, nil
}
