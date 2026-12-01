package dnd

import (
	"encoding/base64"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/dnd"
	"github.com/akazwz/vtcore/internal/osc"
)

func eq(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func parse(t *testing.T, s string) Metadata {
	t.Helper()
	m, ok := ParseMetadata(s)
	if !ok {
		t.Fatalf("%q is not valid", s)
	}
	return m
}

// zig: terminal/kitty/dnd_command.zig: Metadata: empty
// zig: terminal/kitty/dnd_command.zig: Metadata: all keys
// zig: terminal/kitty/dnd_command.zig: Metadata: case-sensitive coordinate keys
// zig: terminal/kitty/dnd_command.zig: Metadata: negative coordinates
// zig: terminal/kitty/dnd_command.zig: Metadata: trailing separator accepted
// zig: terminal/kitty/dnd_command.zig: Metadata: u32 boundary accepted
func TestMetadata(t *testing.T) {
	for s, want := range map[string]Metadata{
		"":                                     {},
		"t=m:m=1:i=3:o=2:x=10:y=5:X=320:Y=200": {EventStatus, true, 3, 2, 10, 5, 320, 200},
		"x=10:Y=200":                           {X: 10, PixelY: 200},
		"t=m:x=-1:y=-1":                        {Type: EventStatus, X: -1, Y: -1},
		"t=a:":                                 {Type: EventRegister},
		"i=4294967295":                         {ClientID: math.MaxUint32},
		// The source does not test these.
		"x=4294967295:y=-4294967295": {X: -1, Y: 1},
		"m=0":                        {},
		"m=2":                        {More: true},
	} {
		eq(t, parse(t, s), want)
	}
}

// zig: terminal/kitty/dnd_command.zig: Metadata: all event types
func TestMetadataTypes(t *testing.T) {
	for _, e := range []EventType{
		EventRegister, EventUnregister, EventStatus, EventDrop, EventRequest, EventRequestError, EventOffer,
		EventPresent, EventStartDrag, EventDrag, EventDragError, EventRemoteData, EventQuery,
	} {
		eq(t, parse(t, "t="+string(rune(e))).Type, e)
	}
	valid := 0
	for c := range 256 {
		if EventType(c).valid() {
			valid++
		}
	}
	eq(t, valid, 13)
}

// zig: terminal/kitty/dnd_command.zig: Metadata: malformed inputs rejected
func TestMetadataInvalid(t *testing.T) {
	for _, s := range []string{
		"t=z", "z=1", "x10", "x=notanumber", "x=-", "i=4294967296", "i=99999999999", "x=1z", "t=a: x=1",
		"t = a", "t", "t=", "x=", "t=r:x=", "x=1:t=", "i=-1", "o=-1", "m=-1", "t=ab", "x=12345678901",
	} {
		if _, ok := ParseMetadata(s); ok {
			t.Errorf("%q", s)
		}
	}
}

// zig: terminal/kitty/dnd_command.zig: Request: classification
func TestRequest(t *testing.T) {
	for s, want := range map[string]Request{
		"t=r:o=2":     {Operation: dnd.Move},
		"t=r:o=9":     {Operation: dnd.None},
		"t=r:o=1":     {Operation: dnd.Copy},
		"t=r:x=2":     {Kind: RequestMIME, MIME: 2},
		"t=r:x=1:y=3": {Kind: RequestURI, MIME: 1, URI: 3},
		"t=r:Y=2:x=1": {Kind: RequestDir, Handle: 2, Entry: 1},
	} {
		eq(t, NewRequest(parse(t, s)), want)
	}
}

// zig: terminal/kitty/dnd_command.zig: Chunking: reassembly reuses first chunk metadata
func TestChunking(t *testing.T) {
	var c Chunking
	eq(t, c.Apply(parse(t, "t=m:o=1:m=1")), Metadata{Type: EventStatus, Operation: 1, More: true})
	eq(t, c.Active, true)
	eq(t, c.Apply(parse(t, "t=q:o=2:m=1")), Metadata{Type: EventStatus, Operation: 1, More: true})
	eq(t, c.Active, true)
	eq(t, c.Apply(parse(t, "t=q:m=0")), Metadata{Type: EventStatus, Operation: 1})
	eq(t, c.Active, false)
}

// zig: terminal/kitty/dnd_command.zig: Chunking: unchunked commands pass through
func TestChunkingOne(t *testing.T) {
	var c Chunking
	eq(t, c.Apply(parse(t, "t=q")), Metadata{Type: EventQuery})
	eq(t, c.Active, false)
}

// zig: terminal/kitty/dnd_response.zig: encode: bare message
// zig: terminal/kitty/dnd_response.zig: encode: bare message with client id
// zig: terminal/kitty/dnd_response.zig: encode: plain payload single chunk
func TestMessage(t *testing.T) {
	eq(t, string(appendMessage(nil, "t=q", 0, "", false, osc.ST)), "\x1b]72;t=q\x1b\\")
	eq(t, string(appendMessage(nil, "t=q", 7, "", false, osc.ST)), "\x1b]72;t=q:i=7\x1b\\")
	eq(t, string(appendMessage(nil, "t=m:x=1:y=2", 0, "text/plain ", false, osc.ST)),
		"\x1b]72;t=m:x=1:y=2:m=0;text/plain \x1b\\")

	// The source does not test chunks of text.
	long := strings.Repeat("a", maxChunkPlain)
	eq(t, string(appendMessage(nil, "t=m", 0, long+"b", false, osc.BEL)),
		"\x1b]72;t=m:m=1;"+long+"\x07\x1b]72;t=m:m=0;b\x07")
}

// zig: terminal/kitty/dnd_response.zig: encode: base64 payload chunking
func TestMessageChunks(t *testing.T) {
	data := strings.Repeat("A", maxChunkRaw+1)
	first := base64.StdEncoding.EncodeToString([]byte(data[:maxChunkRaw]))
	eq(t, len(first), 4096)
	eq(t, string(appendMessage(nil, "t=r:x=1", 3, data, true, osc.ST)),
		"\x1b]72;t=r:x=1:i=3:m=1;"+first+"\x1b\\\x1b]72;t=r:x=1:i=3:m=0;QQ==\x1b\\")
}

// zig: terminal/kitty/dnd_response.zig: encodeError: with and without description
func TestError(t *testing.T) {
	eq(t, string(appendError(nil, 'R', requestKeys{x: 2}, 0, ErrnoENOENT, "drop data request index out of bounds", osc.ST)),
		"\x1b]72;t=R:x=2:m=0;ENOENT:drop data request index out of bounds\x1b\\")
	eq(t, string(appendError(nil, 'E', requestKeys{}, 5, ErrnoEPERM, "", osc.ST)), "\x1b]72;t=E:i=5:m=0;EPERM\x1b\\")
}

// zig: terminal/kitty/dnd_response.zig: RequestKeys: only non-zero keys written
func TestRequestKeys(t *testing.T) {
	eq(t, requestKeys{}.String(), "")
	eq(t, requestKeys{1, 2, 3}.String(), ":x=1:y=2:Y=3")
	eq(t, requestKeys{Y: 4}.String(), ":Y=4")
}

// Lists are split when they are read, and have only one separator.
//
// zig: terminal/dnd.zig: MimeList iterates either separator
func TestMIMEList(t *testing.T) {
	eq(t, mimeList([]byte("text/plain image/png ")), []string{"text/plain", "image/png"})
	eq(t, len(mimeList(nil)), 0)
}
