// Ported from Ghostty src/terminal/kitty/graphics_command.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

import (
	"errors"
	"fmt"
	"math"

	"github.com/akazwz/vtcore/internal/base64"
)

// Errors of [CommandParser].
var (
	ErrInvalidFormat = errors.New("graphics: invalid command")
	ErrTooLong       = errors.New("graphics: command is too long")
	// ErrInvalidData is also an error of loading images.
	ErrInvalidData = errors.New("graphics: invalid data")
)

// keys has the values of the keys of a command, which are ASCII letters. Values
// are a single character or an integer, where negative ones are the bits of an
// int32.
type keys struct {
	values  [52]uint32
	present uint64
}

func keyIndex(key byte) (i int, ok bool) {
	switch {
	case key >= 'a' && key <= 'z':
		return int(key - 'a'), true
	case key >= 'A' && key <= 'Z':
		return int(key-'A') + 26, true
	}
	return 0, false
}

// get returns a value, or 0.
func (k *keys) get(key byte) uint32 {
	v, _ := k.lookup(key)
	return v
}

func (k *keys) lookup(key byte) (v uint32, ok bool) {
	i, ok := keyIndex(key)
	if !ok || k.present&(1<<i) == 0 {
		return 0, false
	}
	return k.values[i], true
}

// char returns a value that must be a character.
func (k *keys) char(key, def byte) (byte, error) {
	v, ok := k.lookup(key)
	if !ok {
		return def, nil
	}
	if v > math.MaxUint8 {
		return 0, ErrInvalidFormat
	}
	return byte(v), nil
}

func (k *keys) put(key byte, v uint32) {
	if i, ok := keyIndex(key); ok {
		k.values[i] = v
		k.present |= 1 << i
	}
}

// CommandParser parses a command of the protocol. Use [NewCommandParser].
type CommandParser struct {
	keys keys

	// buf is a key or value. The longest value is an integer with a sign.
	buf [11]byte
	n   int
	key byte

	data  []byte
	limit int

	state commandState
}

type commandState uint8

const (
	stateKey commandState = iota
	stateKeyIgnore
	stateValue
	stateValueIgnore
	stateData
)

// NewCommandParser returns a parser with a limit of the bytes of the payload.
// Real payloads are longer than the 4096 bytes that the specification says.
func NewCommandParser(limit int) *CommandParser { return &CommandParser{limit: limit} }

// ParseCommand parses a command without the G at the start.
func ParseCommand(s string) (Command, error) {
	p := NewCommandParser(1024 * 1024)
	if err := p.FeedSlice([]byte(s)); err != nil {
		return Command{}, err
	}
	return p.Complete()
}

// Feed parses a byte. The first one is after the G. After an error the parser
// must not be used.
func (p *CommandParser) Feed(c byte) error {
	switch p.state {
	case stateKey:
		switch c {
		case '=':
			// All keys are a single character.
			if p.n == 1 {
				p.key = p.buf[0]
				p.state = stateValue
			} else {
				p.state = stateValueIgnore
			}
			p.n = 0
		case ';':
			// There are no keys.
			p.state = stateData
		default:
			p.accumulate(c, stateKeyIgnore)
		}

	case stateKeyIgnore:
		if c == '=' {
			p.state = stateValueIgnore
		}

	case stateValue:
		switch c {
		case ',':
			return p.finish(stateKey)
		case ';':
			return p.finish(stateData)
		default:
			p.accumulate(c, stateValueIgnore)
		}

	case stateValueIgnore:
		switch c {
		case ',':
			p.state = stateKeyIgnore
		case ';':
			p.state = stateData
		}

	case stateData:
		if len(p.data) >= p.limit {
			return ErrTooLong
		}
		p.data = append(p.data, c)
	}
	return nil
}

// FeedSlice parses bytes. It is the same as Feed for each, but faster.
func (p *CommandParser) FeedSlice(b []byte) error {
	for i, c := range b {
		if p.state == stateData {
			b = b[i:]
			if len(p.data)+len(b) > p.limit {
				return ErrTooLong
			}
			p.data = append(p.data, b...)
			return nil
		}
		if err := p.Feed(c); err != nil {
			return err
		}
	}
	return nil
}

// Complete returns the command.
func (p *CommandParser) Complete() (Command, error) {
	switch p.state {
	case stateKey, stateKeyIgnore:
		// Something like "a=1,b".
		return Command{}, ErrInvalidFormat
	case stateValue:
		// There is no payload.
		if err := p.finish(stateData); err != nil {
			return Command{}, err
		}
	}

	control, err := p.control()
	if err != nil {
		return Command{}, err
	}

	// Like in Kitty, larger values are the same.
	quiet := Quiet(min(p.keys.get('q'), uint32(QuietFailures)))

	data, err := base64.Append(p.data[:0], p.data)
	if err != nil {
		return Command{}, ErrInvalidData
	}
	return Command{Control: control, Quiet: quiet, Data: data}, nil
}

func (p *CommandParser) control() (Control, error) {
	k := &p.keys
	action, err := k.char('a', 't')
	if err != nil {
		return nil, err
	}
	switch action {
	case 'q':
		t, err := parseTransmission(k)
		return Query{t}, err
	case 't':
		t, err := parseTransmission(k)
		return Transmit{t}, err
	case 'T':
		t, err := parseTransmission(k)
		return TransmitAndDisplay{t, parseDisplay(k)}, err
	case 'p':
		return parseDisplay(k), nil
	case 'd':
		return parseDelete(k)
	case 'f':
		return parseFrameLoading(k)
	case 'a':
		return parseAnimationControl(k), nil
	case 'c':
		return parseFrameComposition(k), nil
	}
	return nil, ErrInvalidFormat
}

func (p *CommandParser) accumulate(c byte, overflow commandState) {
	if p.n == len(p.buf) {
		p.state = overflow
		p.n = 0
		return
	}
	p.buf[p.n] = c
	p.n++
}

// finish ends a value.
func (p *CommandParser) finish(next commandState) error {
	p.state = next
	s := p.buf[:p.n]
	p.n = 0
	if len(s) == 1 && (s[0] < '0' || s[0] > '9') {
		p.keys.put(p.key, uint32(s[0]))
		return nil
	}
	signed := p.key == 'z' || p.key == 'H' || p.key == 'V'
	v, err := parseInt(s, signed)
	if err != nil {
		return err
	}
	p.keys.put(p.key, v)
	return nil
}

// parseInt parses an integer as the standard library of Zig does, with an
// optional sign and underscores between digits.
func parseInt(s []byte, signed bool) (uint32, error) {
	lo, hi := int64(0), int64(math.MaxUint32)
	if signed {
		lo, hi = math.MinInt32, math.MaxInt32
	}
	sign := int64(1)
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		if s[0] == '-' {
			sign = -1
		}
		s = s[1:]
	}
	if len(s) == 0 || s[0] == '_' || s[len(s)-1] == '_' {
		return 0, ErrInvalidFormat
	}
	v := int64(0)
	for _, c := range s {
		if c == '_' {
			continue
		}
		if c < '0' || c > '9' {
			return 0, ErrInvalidFormat
		}
		v = v*10 + sign*int64(c-'0')
		if v < lo || v > hi {
			return 0, ErrOverflow
		}
	}
	return uint32(v), nil
}

// ErrOverflow means that an integer is too large.
var ErrOverflow = errors.New("graphics: integer is too large")

// Response is a response to a command.
type Response struct {
	ID          uint32
	ImageNumber uint32
	PlacementID uint32

	// Frame is the number of a frame, from 1. It is how programs learn the
	// number of a new frame.
	Frame uint32

	// Message is an error, or empty.
	Message string
}

// Append appends the response. It is nothing if there is no ID and no number.
func (r Response) Append(b []byte) []byte {
	if r.Empty() {
		return b
	}
	b = append(b, "\x1b_G"...)
	sep := ""
	for _, v := range []struct {
		key string
		v   uint32
	}{{"i", r.ID}, {"I", r.ImageNumber}, {"p", r.PlacementID}, {"r", r.Frame}} {
		if v.v > 0 {
			b = fmt.Appendf(b, "%s%s=%d", sep, v.key, v.v)
			sep = ","
		}
	}
	message := r.Message
	if r.OK() {
		message = "OK"
	}
	return fmt.Appendf(b, ";%s\x1b\\", message)
}

// OK reports whether it is not an error.
func (r Response) OK() bool { return r.Message == "" }

// Empty reports whether there is nothing to respond to.
func (r Response) Empty() bool { return r.ID == 0 && r.ImageNumber == 0 }

// Command is a command of the protocol.
type Command struct {
	Control Control
	Quiet   Quiet

	// Data is the payload, decoded from base64.
	Data []byte
}

// Quiet is which responses are suppressed.
type Quiet uint8

const (
	QuietNone     Quiet = iota
	QuietOK             // no success
	QuietFailures       // nothing
)

// Control is what a command does: [Query], [Transmit], [TransmitAndDisplay],
// [Display], [Delete], [FrameLoading], [AnimationControl], or
// [FrameComposition].
type Control interface {
	identifiers() Identifiers
}

// Identifiers are the identifiers in a command. 0 is none.
type Identifiers struct{ ImageID, ImageNumber, PlacementID uint32 }

func parseIdentifiers(k *keys) Identifiers {
	return Identifiers{k.get('i'), k.get('I'), k.get('p')}
}

func (i Identifiers) identifiers() Identifiers { return i }

// Query loads an image without keeping it.
type Query struct{ Transmission }

// Transmit loads an image.
type Transmit struct{ Transmission }

// TransmitAndDisplay loads an image and displays it.
type TransmitAndDisplay struct {
	Transmission Transmission
	Display      Display
}

func (t TransmitAndDisplay) identifiers() Identifiers { return t.Transmission.Identifiers }

// Transmission returns how the data is transmitted, if it is.
func (c Command) Transmission() (_ Transmission, ok bool) {
	switch c := c.Control.(type) {
	case Query:
		return c.Transmission, true
	case Transmit:
		return c.Transmission, true
	case TransmitAndDisplay:
		return c.Transmission, true
	case FrameLoading:
		return c.Transmission, true
	}
	return Transmission{}, false
}

// Display returns how the image is displayed, if it is.
func (c Command) Display() (_ Display, ok bool) {
	switch c := c.Control.(type) {
	case Display:
		return c, true
	case TransmitAndDisplay:
		return c.Display, true
	}
	return Display{}, false
}

// Transmission is how an image is transmitted.
type Transmission struct {
	Identifiers // i, I, p

	Format Format // f
	// FormatUnknown is set for another format. Format has no meaning then. It
	// is an error when the image is loaded, so that there can be a response.
	FormatUnknown bool

	Medium        Medium      // t
	Width, Height uint32      // s, v
	Size, Offset  uint32      // S, O
	Compression   Compression // o

	// MoreChunks says that the data continues in another command. m
	MoreChunks bool

	// Transient is a hint that the image is only used for a short time. N
	Transient bool
}

// Medium is where the data is.
type Medium uint8

const (
	Direct Medium = iota // in the command
	File
	TemporaryFile
	SharedMemory
)

// bytesPerPixel is the size of a pixel, not for PNG.
func (f Format) bytesPerPixel() int {
	switch f {
	case Gray:
		return 1
	case GrayAlpha:
		return 2
	case RGB:
		return 3
	case RGBA:
		return 4
	}
	panic("graphics: no size of a pixel")
}

func parseTransmission(k *keys) (Transmission, error) {
	t := Transmission{
		Identifiers: parseIdentifiers(k),
		Format:      RGBA,
		Width:       k.get('s'),
		Height:      k.get('v'),
		Size:        k.get('S'),
		Offset:      k.get('O'),
		Transient:   k.get('N')&1 != 0,
	}

	switch k.get('f') {
	case 24:
		t.Format = RGB
	case 0, 32:
	case 100:
		t.Format = PNG
	default:
		t.FormatUnknown = true
	}

	c, err := k.char('t', 'd')
	if err != nil {
		return t, err
	}
	switch c {
	case 'd':
		// Like in Kitty, m is ignored otherwise. mpv needs that.
		t.MoreChunks = k.get('m') > 0
	case 'f':
		t.Medium = File
	case 't':
		t.Medium = TemporaryFile
	case 's':
		t.Medium = SharedMemory
	default:
		return t, ErrInvalidFormat
	}

	if _, ok := k.lookup('o'); ok {
		c, err := k.char('o', 0)
		if err != nil || c != 'z' {
			return t, ErrInvalidFormat
		}
		t.Compression = Zlib
	}
	return t, nil
}

// Display displays an image.
type Display struct {
	Identifiers // i, I, p

	X, Y             uint32 // x, y
	Width, Height    uint32 // w, h
	XOffset, YOffset uint32 // X, Y
	Columns, Rows    uint32 // c, r

	// KeepCursor does not move the cursor. C
	KeepCursor bool

	// Virtual is for placeholders. U
	Virtual bool

	ParentID, ParentPlacementID      uint32 // P, Q
	HorizontalOffset, VerticalOffset int32  // H, V

	Z int32 // z
}

func parseDisplay(k *keys) Display {
	return Display{
		Identifiers:       parseIdentifiers(k),
		X:                 k.get('x'),
		Y:                 k.get('y'),
		Width:             k.get('w'),
		Height:            k.get('h'),
		XOffset:           k.get('X'),
		YOffset:           k.get('Y'),
		Columns:           k.get('c'),
		Rows:              k.get('r'),
		KeepCursor:        k.get('C') == 1,
		Virtual:           k.get('U') != 0,
		ParentID:          k.get('P'),
		ParentPlacementID: k.get('Q'),
		HorizontalOffset:  int32(k.get('H')),
		VerticalOffset:    int32(k.get('V')),
		Z:                 int32(k.get('z')),
	}
}

// FrameLoading loads a frame of an animation. The identifiers are those of the
// image.
type FrameLoading struct {
	Transmission

	// X and Y are where the data is in the frame. x, y
	X, Y uint32

	// Base is the number of the frame that a new frame starts with, from 1. If
	// it is 0, the new frame starts with Background. c
	Base uint32

	// Edit is the number of the frame that is changed, from 1. With another
	// number there is a new frame. r
	Edit uint32

	// Gap is the time until the next frame in milliseconds. 0 is the default
	// for a new frame, and no change otherwise. A negative one is for frames
	// that are not displayed. z
	Gap int32

	Mode       CompositionMode // X
	Background Background      // Y
}

// Background is a color.
type Background struct{ R, G, B, A uint8 }

func parseFrameLoading(k *keys) (FrameLoading, error) {
	t, err := parseTransmission(k)
	bg := k.get('Y')
	f := FrameLoading{
		Transmission: t,
		X:            k.get('x'),
		Y:            k.get('y'),
		Base:         k.get('c'),
		Edit:         k.get('r'),
		Gap:          int32(k.get('z')),
		Background:   Background{uint8(bg >> 24), uint8(bg >> 16), uint8(bg >> 8), uint8(bg)},
	}
	// Here only 1 overwrites, like in Kitty.
	if k.get('X') == 1 {
		f.Mode = Overwrite
	}
	return f, err
}

// FrameComposition composes a part of a frame onto another.
type FrameComposition struct {
	Identifiers // i, I, p

	// Dest and Source are numbers of frames, from 1. c, r
	Dest, Source uint32

	X, Y          uint32 // in the destination; x, y
	Width, Height uint32 // 0 is all; w, h
	Left, Top     uint32 // in the source; X, Y

	Mode CompositionMode // C
}

func parseFrameComposition(k *keys) FrameComposition {
	f := FrameComposition{
		Identifiers: parseIdentifiers(k),
		Dest:        k.get('c'),
		Source:      k.get('r'),
		X:           k.get('x'),
		Y:           k.get('y'),
		Width:       k.get('w'),
		Height:      k.get('h'),
		Left:        k.get('X'),
		Top:         k.get('Y'),
	}
	// Here everything but 0 overwrites, like in Kitty.
	if k.get('C') != 0 {
		f.Mode = Overwrite
	}
	return f
}

// AnimationControl controls an animation. Values that are 0 or not valid are
// ignored.
type AnimationControl struct {
	Identifiers // i, I, p

	Action AnimationAction // s

	// Frame is the number of the frame whose gap is set, from 1. r
	Frame uint32
	// Gap is in milliseconds. A negative one is for frames that are not
	// displayed. z
	Gap int32

	// Current is the number of the frame to display, from 1. c
	Current uint32

	// Loops is 1 for an infinite animation, and otherwise one more than the
	// number of loops. v
	Loops uint32
}

// AnimationAction is an action on an animation.
type AnimationAction uint8

const (
	NoAnimationAction AnimationAction = iota
	StopAnimation
	RunAndWait
	RunAnimation
)

func parseAnimationControl(k *keys) AnimationControl {
	a := AnimationControl{
		Identifiers: parseIdentifiers(k),
		Frame:       k.get('r'),
		Gap:         int32(k.get('z')),
		Current:     k.get('c'),
		Loops:       k.get('v'),
	}
	if s := k.get('s'); s <= uint32(RunAnimation) {
		a.Action = AnimationAction(s)
	}
	return a
}

// Delete deletes images or placements.
type Delete struct {
	Identifiers // i, I, p

	What DeleteWhat

	// Data also deletes images that have no placements left.
	Data bool

	X, Y  uint32 // x, y
	Z     int32  // z
	Frame uint32 // r
}

// DeleteWhat is what is deleted. The comments have the fields that are used.
type DeleteWhat uint8

const (
	DeleteAll        DeleteWhat = iota // visible placements
	DeleteByID                         // ImageID, PlacementID
	DeleteNewest                       // ImageNumber, PlacementID
	DeleteAtCursor                     //
	DeleteFrames                       // ImageID, ImageNumber, Frame
	DeleteAtCell                       // X, Y
	DeleteAtCellAndZ                   // X, Y, Z
	DeleteRange                        // images from X to Y
	DeleteColumn                       // X
	DeleteRow                          // Y
	DeleteZ                            // Z
)

func parseDelete(k *keys) (Delete, error) {
	d := Delete{
		Identifiers: parseIdentifiers(k),
		X:           k.get('x'),
		Y:           k.get('y'),
		Z:           int32(k.get('z')),
		Frame:       k.get('r'),
	}
	c, err := k.char('d', 'a')
	if err != nil {
		return d, err
	}
	if c >= 'A' && c <= 'Z' {
		d.Data = true
		c += 'a' - 'A'
	}
	what, ok := map[byte]DeleteWhat{
		'a': DeleteAll, 'i': DeleteByID, 'n': DeleteNewest, 'c': DeleteAtCursor,
		'f': DeleteFrames, 'p': DeleteAtCell, 'q': DeleteAtCellAndZ, 'r': DeleteRange,
		'x': DeleteColumn, 'y': DeleteRow, 'z': DeleteZ,
	}[c]
	if !ok {
		return d, ErrInvalidFormat
	}
	d.What = what
	return d, nil
}

// CompositionMode is how pixels are composed.
type CompositionMode uint8

const (
	AlphaBlend CompositionMode = iota
	Overwrite
)
