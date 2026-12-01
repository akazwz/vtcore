package graphics

import (
	"errors"
	"testing"
)

func is[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func isErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

// cmd parses a command by bytes, and checks that it is the same at once.
func cmd(t *testing.T, s string) Command {
	t.Helper()
	p := NewCommandParser(1024 * 1024)
	for _, c := range []byte(s) {
		isErr(t, p.Feed(c), nil)
	}
	c, err := p.Complete()
	isErr(t, err, nil)
	c2, err := ParseCommand(s)
	isErr(t, err, nil)
	is(t, c2.Control, c.Control)
	is(t, c2.Quiet, c.Quiet)
	is(t, string(c2.Data), string(c.Data))
	return c
}

func control[T Control](t *testing.T, s string) T {
	t.Helper()
	c, ok := cmd(t, s).Control.(T)
	if !ok {
		t.Fatalf("%T", c)
	}
	return c
}

func cmdErr(t *testing.T, s string, want error) {
	t.Helper()
	_, err := ParseCommand(s)
	isErr(t, err, want)
}

// zig: terminal/kitty/graphics_command.zig: transmission command
func TestTransmission(t *testing.T) {
	v := control[Transmit](t, "f=24,s=10,v=20")
	is(t, v.Transmission, Transmission{Format: RGB, Width: 10, Height: 20})
}

// zig: terminal/kitty/graphics_command.zig: transmission command with transient hint
func TestTransmissionTransient(t *testing.T) {
	v := control[Transmit](t, "f=24,s=10,v=20,N=1")
	is(t, v.Transmission, Transmission{Format: RGB, Width: 10, Height: 20, Transient: true})
}

// zig: terminal/kitty/graphics_command.zig: feedSlice matches per-byte feed
func TestFeedSlice(t *testing.T) {
	c := cmd(t, "f=24,s=10,v=20;aGVsbG8gd29ybGQ=")
	is(t, c.Control.(Transmit).Width, 10)
	is(t, string(c.Data), "hello world")
}

// zig: terminal/kitty/graphics_command.zig: feedSlice across slice boundaries
func TestFeedSlices(t *testing.T) {
	p := NewCommandParser(1024 * 1024)
	for _, s := range []string{"f=24,s=10", ",v=20;aGVsbG8g", "d29ybGQ="} {
		isErr(t, p.FeedSlice([]byte(s)), nil)
	}
	c, err := p.Complete()
	isErr(t, err, nil)
	is(t, c.Control.(Transmit).Height, 20)
	is(t, string(c.Data), "hello world")
}

// zig: terminal/kitty/graphics_command.zig: feedSlice respects max_bytes
func TestFeedSliceLimit(t *testing.T) {
	p := NewCommandParser(4)
	isErr(t, p.FeedSlice([]byte("f=24;ab")), nil)
	isErr(t, p.FeedSlice([]byte("cde")), ErrTooLong)
}

// zig: terminal/kitty/graphics_command.zig: transmission ignores 'm' if medium is not direct
func TestMoreChunksIgnored(t *testing.T) {
	v := control[Transmit](t, "a=t,t=t,m=1")
	is(t, v.Medium, TemporaryFile)
	is(t, v.MoreChunks, false)
}

// zig: terminal/kitty/graphics_command.zig: transmission respects 'm' if medium is direct
func TestMoreChunks(t *testing.T) {
	v := control[Transmit](t, "a=t,t=d,m=1")
	is(t, v.Medium, Direct)
	is(t, v.MoreChunks, true)
}

// zig: terminal/kitty/graphics_command.zig: query command
func TestQuery(t *testing.T) {
	c := cmd(t, "i=31,s=1,v=1,a=q,t=d,f=24;QUFBQQ")
	is(t, c.Control.(Query).Transmission, Transmission{
		Identifiers: Identifiers{ImageID: 31}, Format: RGB, Width: 1, Height: 1,
	})
	is(t, string(c.Data), "AAAA")
}

// zig: terminal/kitty/graphics_command.zig: display command
func TestDisplay(t *testing.T) {
	is(t, control[Display](t, "a=p,U=1,i=31,c=80,r=120"), Display{
		Identifiers: Identifiers{ImageID: 31}, Columns: 80, Rows: 120, Virtual: true,
	})
}

// zig: terminal/kitty/graphics_command.zig: delete command
func TestDelete(t *testing.T) {
	is(t, control[Delete](t, "a=d,d=p,x=3,y=4"), Delete{What: DeleteAtCell, X: 3, Y: 4})
}

// zig: terminal/kitty/graphics_command.zig: no control data
func TestNoControlData(t *testing.T) {
	c := cmd(t, ";QUFBQQ")
	is(t, c.Control.(Transmit).Transmission, Transmission{Format: RGBA})
	is(t, string(c.Data), "AAAA")
}

// zig: terminal/kitty/graphics_command.zig: ignore unknown keys (long)
func TestUnknownLongKeys(t *testing.T) {
	v := control[Transmit](t, "f=24,s=10,v=20,hello=world")
	is(t, v.Transmission, Transmission{Format: RGB, Width: 10, Height: 20})
}

// zig: terminal/kitty/graphics_command.zig: ignore unknown keys (non-letter)
func TestUnknownKeys(t *testing.T) {
	v := control[Transmit](t, "f=24,s=10,v=20,!=1")
	is(t, v.Transmission, Transmission{Format: RGB, Width: 10, Height: 20})
}

// zig: terminal/kitty/graphics_command.zig: ignore very long values
func TestLongValues(t *testing.T) {
	v := control[Transmit](t, "f=24,s=10,v=2000000000000000000000000000000000000000")
	is(t, v.Transmission, Transmission{Format: RGB, Width: 10})
}

// zig: terminal/kitty/graphics_command.zig: ensure very large negative values don't get skipped
func TestLargeNegative(t *testing.T) {
	is(t, control[Display](t, "a=p,i=1,z=-2000000000"), Display{
		Identifiers: Identifiers{ImageID: 1}, Z: -2000000000,
	})
}

// zig: terminal/kitty/graphics_command.zig: ensure proper overflow error for u32
func TestOverflowUint32(t *testing.T) { cmdErr(t, "a=p,i=10000000000", ErrOverflow) }

// zig: terminal/kitty/graphics_command.zig: ensure proper overflow error for i32
func TestOverflowInt32(t *testing.T) { cmdErr(t, "a=p,i=1,z=-9999999999", ErrOverflow) }

// zig: terminal/kitty/graphics_command.zig: all i32 values
func TestInt32(t *testing.T) {
	is(t, control[Display](t, "a=p,i=1,z=-1").Z, -1)
	is(t, control[Display](t, "a=p,i=1,H=-1").HorizontalOffset, -1)
	is(t, control[Display](t, "a=p,i=1,V=-1").VerticalOffset, -1)
}

func response(t *testing.T, r Response, want string) {
	t.Helper()
	is(t, string(r.Append(nil)), want)
}

// zig: terminal/kitty/graphics_command.zig: response: encode nothing without ID or image number
func TestResponseNothing(t *testing.T) { response(t, Response{}, "") }

// zig: terminal/kitty/graphics_command.zig: response: encode with only image id
func TestResponseID(t *testing.T) { response(t, Response{ID: 4}, "\x1b_Gi=4;OK\x1b\\") }

// zig: terminal/kitty/graphics_command.zig: response: encode with only image number
func TestResponseNumber(t *testing.T) { response(t, Response{ImageNumber: 4}, "\x1b_GI=4;OK\x1b\\") }

// zig: terminal/kitty/graphics_command.zig: response: encode with image ID and number
func TestResponseBoth(t *testing.T) {
	response(t, Response{ID: 12, ImageNumber: 4}, "\x1b_Gi=12,I=4;OK\x1b\\")
}

func rangeOf(t *testing.T, s string, data bool, first, last uint32) {
	t.Helper()
	is(t, control[Delete](t, s), Delete{What: DeleteRange, Data: data, X: first, Y: last})
}

// zig: terminal/kitty/graphics_command.zig: delete range command 1
func TestDeleteRange1(t *testing.T) { rangeOf(t, "a=d,d=r,x=3,y=4", false, 3, 4) }

// zig: terminal/kitty/graphics_command.zig: delete range command 2
func TestDeleteRange2(t *testing.T) { rangeOf(t, "a=d,d=R,x=5,y=11", true, 5, 11) }

// zig: terminal/kitty/graphics_command.zig: delete range command 3
func TestDeleteRange3(t *testing.T) { rangeOf(t, "a=d,d=R,x=5,y=4", true, 5, 4) }

// zig: terminal/kitty/graphics_command.zig: delete range command 4
func TestDeleteRange4(t *testing.T) { rangeOf(t, "a=d,d=R,x=5", true, 5, 0) }

// zig: terminal/kitty/graphics_command.zig: delete range command 5
func TestDeleteRange5(t *testing.T) { rangeOf(t, "a=d,d=R,y=5", true, 0, 5) }

// zig: terminal/kitty/graphics_command.zig: delete range command 6
func TestDeleteRange6(t *testing.T) { rangeOf(t, "a=d,d=r", false, 0, 0) }

// zig: terminal/kitty/graphics_command.zig: unknown format value is deferred to execution
func TestUnknownFormat(t *testing.T) {
	v := control[Transmit](t, "a=t,f=42,i=31,s=1,v=1")
	is(t, v.FormatUnknown, true)
	is(t, v.ImageID, 31)
}

// zig: terminal/kitty/graphics_command.zig: zero format value is rgba
func TestZeroFormat(t *testing.T) {
	v := control[Transmit](t, "a=t,f=0,i=31,s=1,v=1")
	is(t, v.FormatUnknown, false)
	is(t, v.Format, RGBA)
}

// zig: terminal/kitty/graphics_command.zig: known format values are not unknown
func TestKnownFormats(t *testing.T) {
	for s, f := range map[string]Format{"f=24": RGB, "f=32": RGBA, "f=100": PNG} {
		v := control[Transmit](t, s)
		is(t, v.FormatUnknown, false)
		is(t, v.Format, f)
	}
}

// zig: terminal/kitty/graphics_command.zig: quiet value above two suppresses all responses
func TestQuietAboveTwo(t *testing.T) { is(t, cmd(t, "a=t,q=3,i=31,s=1,v=1").Quiet, QuietFailures) }

// zig: terminal/kitty/graphics_command.zig: cursor movement value above one moves the cursor
func TestCursorMovement(t *testing.T) { is(t, control[Display](t, "a=p,i=31,C=2").KeepCursor, false) }

// zig: terminal/kitty/graphics_command.zig: virtual placement value above one is virtual
func TestVirtualAboveOne(t *testing.T) { is(t, control[Display](t, "a=p,i=31,U=2").Virtual, true) }

// zig: terminal/kitty/graphics_command.zig: animation frame composition value above one alpha blends
func TestFrameMode(t *testing.T) { is(t, control[FrameLoading](t, "a=f,i=31,X=2").Mode, AlphaBlend) }

// zig: terminal/kitty/graphics_command.zig: animation compose value above one overwrites
func TestComposeMode(t *testing.T) {
	is(t, control[FrameComposition](t, "a=c,i=31,C=2").Mode, Overwrite)
}

// zig: terminal/kitty/graphics_command.zig: animation control action above three is ignored
func TestAnimationAction(t *testing.T) {
	is(t, control[AnimationControl](t, "a=a,i=31,s=4").Action, NoAnimationAction)
}

// zig: terminal/kitty/graphics_command.zig: unknown flag key values still fail parsing
func TestUnknownFlags(t *testing.T) {
	for _, s := range []string{"a=z,i=31", "a=d,d=w,i=31", "a=t,t=q,i=31", "a=t,o=q,i=31"} {
		cmdErr(t, s, ErrInvalidFormat)
	}
}

// The rest is not from Ghostty.

func TestAllKeys(t *testing.T) {
	ids := Identifiers{1, 2, 3}
	tr := Transmission{
		Identifiers: ids, Format: PNG, Medium: SharedMemory, Width: 4, Height: 5, Size: 6, Offset: 7,
		Compression: Zlib, Transient: true,
	}
	const trs = "i=1,I=2,p=3,f=100,t=s,s=4,v=5,S=6,O=7,o=z,N=3"
	is(t, control[Transmit](t, trs).Transmission, tr)
	is(t, control[Query](t, "a=q,"+trs).Transmission, tr)
	is(t, control[Transmit](t, "N=2,t=f"), Transmit{Transmission{Format: RGBA, Medium: File}})

	d := Display{
		Identifiers: ids, X: 4, Y: 5, Width: 6, Height: 7, XOffset: 8, YOffset: 9, Columns: 10,
		Rows: 11, KeepCursor: true, Virtual: true, ParentID: 12, ParentPlacementID: 13,
		HorizontalOffset: -14, VerticalOffset: -15, Z: -16,
	}
	const ds = "i=1,I=2,p=3,x=4,y=5,w=6,h=7,X=8,Y=9,c=10,r=11,C=1,U=1,P=12,Q=13,H=-14,V=-15,z=-16"
	is(t, control[Display](t, "a=p,"+ds), d)

	both := control[TransmitAndDisplay](t, "a=T,s=4,v=5,f=24,"+ds)
	is(t, both.Transmission, Transmission{Identifiers: ids, Format: RGB, Width: 4, Height: 5})
	is(t, both.Display, d)

	f := control[FrameLoading](t, "a=f,x=8,y=9,c=10,r=11,z=-12,X=1,Y=305419896,"+trs)
	is(t, f, FrameLoading{
		Transmission: tr, X: 8, Y: 9, Base: 10, Edit: 11, Gap: -12, Mode: Overwrite,
		Background: Background{0x12, 0x34, 0x56, 0x78},
	})
	is(t, control[FrameComposition](t, "a=c,i=1,I=2,p=3,c=4,r=5,x=6,y=7,w=8,h=9,X=10,Y=11,C=1"), FrameComposition{
		Identifiers: ids, Dest: 4, Source: 5, X: 6, Y: 7, Width: 8, Height: 9, Left: 10, Top: 11, Mode: Overwrite,
	})
	is(t, control[FrameComposition](t, "a=c").Mode, AlphaBlend)
	is(t, control[AnimationControl](t, "a=a,i=1,I=2,p=3,s=1,r=4,z=-5,c=6,v=7"), AnimationControl{
		Identifiers: ids, Action: StopAnimation, Frame: 4, Gap: -5, Current: 6, Loops: 7,
	})
	for s, a := range map[string]AnimationAction{"s=0": 0, "s=2": RunAndWait, "s=3": RunAnimation} {
		is(t, control[AnimationControl](t, "a=a,"+s).Action, a)
	}
}

func TestIdentifiers(t *testing.T) {
	for _, a := range "qtTpdfac" {
		c := cmd(t, "i=1,I=2,p=3,a="+string(a))
		is(t, c.Control.identifiers(), Identifiers{1, 2, 3})
		tr, ok := c.Transmission()
		is(t, ok, a == 'q' || a == 't' || a == 'T' || a == 'f')
		if ok {
			is(t, tr.ImageID, 1)
		}
		d, ok := c.Display()
		is(t, ok, a == 'p' || a == 'T')
		if ok {
			is(t, d.ImageID, 1)
		}
	}
}

func TestDeleteWhat(t *testing.T) {
	for i, c := range "aincfpqrxyz" {
		d := Delete{What: DeleteWhat(i), Identifiers: Identifiers{1, 2, 3}, X: 4, Y: 5, Z: -6, Frame: 7}
		const s = ",i=1,I=2,p=3,x=4,y=5,z=-6,r=7"
		is(t, control[Delete](t, "a=d,d="+string(c)+s), d)
		d.Data = true
		is(t, control[Delete](t, "a=d,d="+string(c-32)+s), d)
	}
	is(t, control[Delete](t, "a=d"), Delete{})
}

func TestQuiet(t *testing.T) {
	for s, q := range map[string]Quiet{"i=1": QuietNone, "q=0": QuietNone, "q=1": QuietOK, "q=2": QuietFailures, "q=99": QuietFailures} {
		is(t, cmd(t, s).Quiet, q)
	}
}

func TestParseInt(t *testing.T) {
	for s, want := range map[string]uint32{
		"0": 0, "00012": 12, "+5": 5, "-0": 0, "1_0": 10, "4294967295": 4294967295, "1__0": 10, "-00": 0,
	} {
		v, err := parseInt([]byte(s), false)
		isErr(t, err, nil)
		is(t, v, want)
	}
	for s, want := range map[string]int32{"2147483647": 2147483647, "-2147483648": -2147483648, "+7": 7, "-1_0": -10} {
		v, err := parseInt([]byte(s), true)
		isErr(t, err, nil)
		is(t, int32(v), want)
	}
	for _, s := range []string{"", "+", "-", "_1", "1_", "1a", "1.", "--1", "+-1", "_", ":", "/"} {
		_, err := parseInt([]byte(s), false)
		isErr(t, err, ErrInvalidFormat)
	}
	for s, signed := range map[string]bool{"4294967296": false, "-1": false, "2147483648": true, "-2147483649": true} {
		_, err := parseInt([]byte(s), signed)
		isErr(t, err, ErrOverflow)
	}
}

func TestInvalidCommands(t *testing.T) {
	for s, want := range map[string]error{
		"": ErrInvalidFormat, "a": ErrInvalidFormat, "a=1,b": ErrInvalidFormat, "i=1,": ErrInvalidFormat,
		"hello=1,": ErrInvalidFormat, "i=": ErrInvalidFormat, "i=;": ErrInvalidFormat, "i=ab": ErrInvalidFormat,
		"i=1,;QQ": nil, "abcdefghijklmno": ErrInvalidFormat, "i=1,abcdefghijklmno": ErrInvalidFormat, "=1": nil, "a=256": ErrInvalidFormat, "a=d,d=256": ErrInvalidFormat,
		"t=256": ErrInvalidFormat, "o=256": ErrInvalidFormat, "i=1;Q": ErrInvalidData, "i=1;Q*": ErrInvalidData,
		"hello=1": nil, "a=1": ErrInvalidFormat, "hello=world;QQ": nil, "abcdefghijklmn=1": nil,
		// A digit is a number, so it is not the character.
		"a=116": nil,
	} {
		_, err := ParseCommand(s)
		if !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", s, err, want)
		}
	}
}

// After a key that is not valid, the source ignores all keys.
func TestKeysAfterLongKey(t *testing.T) {
	is(t, control[Transmit](t, "s=1,hello=1,v=2").Transmission, Transmission{Format: RGBA, Width: 1})
	is(t, control[Transmit](t, "s=1,v=200000000000,i=3").Transmission, Transmission{Format: RGBA, Width: 1})
	is(t, control[Transmit](t, "s=1,,v=2,i=3").Transmission, Transmission{Format: RGBA, Width: 1})
	// The longest value is valid.
	is(t, control[Display](t, "a=p,z=-2147483648,i=3").ImageID, 3)
	is(t, control[Transmit](t, "i=+0000000001,s=1").Width, 1)
	is(t, control[Transmit](t, "i=+00000000001,s=1").Width, 0)
}

func TestResponseAll(t *testing.T) {
	r := Response{ID: 1, ImageNumber: 2, PlacementID: 3, Frame: 4, Message: "EINVAL: x"}
	response(t, r, "\x1b_Gi=1,I=2,p=3,r=4;EINVAL: x\x1b\\")
	is(t, r.OK(), false)
	is(t, r.Empty(), false)
	response(t, Response{ImageNumber: 2, Frame: 4}, "\x1b_GI=2,r=4;OK\x1b\\")
	response(t, Response{PlacementID: 2, Frame: 4}, "")
	is(t, Response{}.OK(), true)
	is(t, Response{ImageNumber: 1}.Empty(), false)
}

func TestFeedLimit(t *testing.T) {
	p := NewCommandParser(4)
	for _, c := range []byte("i=1;QUFB") {
		isErr(t, p.Feed(c), nil)
	}
	isErr(t, p.Feed('Q'), ErrTooLong)
	p = NewCommandParser(4)
	isErr(t, p.FeedSlice([]byte("i=1;QUFB")), nil)
	isErr(t, p.FeedSlice(nil), nil)
	isErr(t, p.FeedSlice([]byte("Q")), ErrTooLong)
}
