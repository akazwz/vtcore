package clipboard

import (
	"encoding/base64"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/clipboard"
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
	m, ok, err := ParseMetadata(s)
	if !ok || err != nil {
		t.Fatalf("%q: %v %v", s, ok, err)
	}
	return m
}

func dropped(t *testing.T, list ...string) {
	t.Helper()
	for _, s := range list {
		if _, ok, err := ParseMetadata(s); ok || err != nil {
			t.Fatalf("%q: %v %v", s, ok, err)
		}
	}
}

func invalid(t *testing.T, list ...string) {
	t.Helper()
	for _, s := range list {
		if _, _, err := ParseMetadata(s); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q: %v", s, err)
		}
	}
}

// zig: terminal/kitty/clipboard_command.zig: metadata: empty is dropped
func TestMetadataEmpty(t *testing.T) { dropped(t, "") }

// zig: terminal/kitty/clipboard_command.zig: metadata: record without = is dropped
func TestMetadataNoValue(t *testing.T) { dropped(t, "type=read:bare", "bare:type=read") }

// zig: terminal/kitty/clipboard_command.zig: metadata: missing or unknown type is dropped
func TestMetadataNoType(t *testing.T) { dropped(t, "loc=primary", "type=bobr", "type=") }

// zig: terminal/kitty/clipboard_command.zig: metadata: duplicate keys keep the last occurrence
func TestMetadataDuplicate(t *testing.T) {
	eq(t, parse(t, "type=bobr:type=read").Op, osc.ClipboardRead)
	dropped(t, "type=read:type=bobr")
}

// zig: terminal/kitty/clipboard_command.zig: metadata: basic read
func TestMetadataRead(t *testing.T) { eq(t, parse(t, "type=read"), Metadata{Op: osc.ClipboardRead}) }

// zig: terminal/kitty/clipboard_command.zig: metadata: unknown keys ignored
func TestMetadataUnknownKey(t *testing.T) {
	eq(t, parse(t, "type=read:bobr=kurwa").Op, osc.ClipboardRead)
}

// zig: terminal/kitty/clipboard_command.zig: metadata: loc
func TestMetadataLocation(t *testing.T) {
	eq(t, parse(t, "type=read:loc=primary").Location, clipboard.Primary)
	eq(t, parse(t, "type=read:loc=bobr").Location, clipboard.Standard)
}

// zig: terminal/kitty/clipboard_command.zig: metadata: id sanitized
func TestMetadataID(t *testing.T) {
	eq(t, parse(t, "type=read:id=abc-123_x.Y+z").ID, "abc-123_x.Y+z")
	eq(t, parse(t, "type=read:id=*4 2*").ID, "42")
}

// zig: terminal/kitty/clipboard_command.zig: metadata: id truncated to max
func TestMetadataLongID(t *testing.T) {
	eq(t, len(parse(t, "type=read:id="+strings.Repeat("a", maxIDLen+100)).ID), maxIDLen)
}

// zig: terminal/kitty/clipboard_command.zig: metadata: mime decoded
func TestMetadataMIME(t *testing.T) {
	eq(t, parse(t, "type=wdata:mime=dGV4dC9wbGFpbg==").MIME, "text/plain")
}

// zig: terminal/kitty/clipboard_command.zig: metadata: invalid mime base64 reported
// zig: terminal/kitty/clipboard_command.zig: metadata: invalid mime utf8 reported
func TestMetadataInvalidMIME(t *testing.T) {
	for _, s := range []string{
		"type=wdata:mime=!!!",
		"type=wdata:mime=dGV4dC9wbGFpbg",
		"type=wdata:mime=dGV4dC9wbGFpbg=!",
		"type=wdata:mime=dGV4dC9w\nbGFpbg==",
		"type=wdata:mime=//4=",
	} {
		invalid(t, s)
		op, ok := ParseOperation(s)
		eq(t, ok, true)
		eq(t, op, osc.ClipboardWdata)
	}
}

// zig: terminal/kitty/clipboard_command.zig: metadata: pw and name
func TestMetadataPassword(t *testing.T) {
	m := parse(t, "type=read:pw=c2VjcmV0:name=YXBw")
	eq(t, m.Password, "secret")
	eq(t, m.Name, "app")
}

// zig: terminal/kitty/clipboard_command.zig: metadata: over-long name reported
func TestMetadataLongName(t *testing.T) {
	encoded := func(n int) string {
		return base64.StdEncoding.EncodeToString([]byte(strings.Repeat("n", n)))
	}
	invalid(t, "type=read:name="+encoded(maxNameLen+1))

	// The source only tests this one.
	eq(t, len(parse(t, "type=read:name="+encoded(maxNameLen)).Name), maxNameLen)
	eq(t, len(parse(t, "type=read:mime="+encoded(maxMIMELen)).MIME), maxMIMELen)
	invalid(t, "type=read:mime="+encoded(maxMIMELen+1))
	eq(t, len(parse(t, "type=read:pw="+encoded(maxPasswordLen)).Password), maxPasswordLen)
	eq(t, parse(t, "type=read:pw="+encoded(maxPasswordLen+1)).Password, "")
	invalid(t, "type=read:pw=!!!")
}

// zig: terminal/kitty/clipboard_command.zig: metadata: empty name
func TestMetadataEmptyName(t *testing.T) { eq(t, parse(t, "type=read:pw=c2VjcmV0:name=").Name, "") }

// zig: terminal/kitty/clipboard_command.zig: read prompt exemption: only requests without data types
func TestReadPromptExempt(t *testing.T) {
	eq(t, ReadPromptExempt(0), true)
	eq(t, ReadPromptExempt(1), false)
}

// zig: terminal/kitty/clipboard_command.zig: payload: mime iterator
func TestDecodeMIMEs(t *testing.T) {
	list, err := DecodeMIMEs("dGV4dC9wbGFpbiAgdGV4dC9odG1sCnRleHQvdXJpLWxpc3Q=")
	eq(t, err, nil)
	eq(t, list, []string{"text/plain", "text/html", "text/uri-list"})
}

// zig: terminal/kitty/clipboard_command.zig: payload: invalid base64
// zig: terminal/kitty/clipboard_command.zig: payload: decoded text must be valid utf8
func TestDecodeMIMEsInvalid(t *testing.T) {
	for _, s := range []string{"!!!", "dGV4dC9wbGFpbg", "dGV4dC9w\nbGFpbg==", "/w=="} {
		_, err := DecodeMIMEs(s)
		eq(t, err, ErrInvalid)
	}
}

// zig: terminal/kitty/clipboard_grants.zig: grants: basic grant and use
func TestGrants(t *testing.T) {
	var g Grants
	eq(t, g.Use("pw1", DirectionRead), false)
	g.Grant("pw1", DirectionRead, false)
	eq(t, g.Use("pw1", DirectionRead), true)
	eq(t, g.Use("pw1", DirectionRead), true)
	eq(t, g.Use("pw1", DirectionWrite), false)
}

// zig: terminal/kitty/clipboard_grants.zig: grants: one-time consumed on check
func TestGrantsOneTime(t *testing.T) {
	var g Grants
	g.Grant("otp", DirectionRead, true)
	eq(t, g.Use("otp", DirectionRead), true)
	eq(t, g.Use("otp", DirectionRead), false)
}

// zig: terminal/kitty/clipboard_grants.zig: grants: one-time consumed even on direction mismatch
func TestGrantsOneTimeOtherDirection(t *testing.T) {
	var g Grants
	g.Grant("otp", DirectionRead, true)
	eq(t, g.Use("otp", DirectionWrite), false)
	eq(t, g.Use("otp", DirectionRead), false)
}

// zig: terminal/kitty/clipboard_grants.zig: grants: directions are independent
func TestGrantsDirections(t *testing.T) {
	var g Grants
	g.Grant("pw", DirectionRead, false)
	g.Grant("pw", DirectionWrite, false)
	eq(t, g.Use("pw", DirectionRead), true)
	eq(t, g.Use("pw", DirectionWrite), true)
}

// zig: terminal/kitty/clipboard_grants.zig: grants: capacity evicts the oldest
func TestGrantsFull(t *testing.T) {
	var g Grants
	name := func(i int) string { return "pw" + strings.Repeat("x", i) }
	for i := range maxGrants + 1 {
		g.Grant(name(i), DirectionRead, false)
	}
	eq(t, g.Use(name(0), DirectionRead), false)
	eq(t, g.Use(name(1), DirectionRead), true)
	eq(t, g.Use(name(maxGrants), DirectionRead), true)
}

// zig: terminal/kitty/clipboard_grants.zig: generateOtp: length and alphabet with a real Io
func TestGeneratePassword(t *testing.T) {
	s := GeneratePassword()
	eq(t, len(s), passwordLen)
	eq(t, strings.Trim(s, passwordAlphabet), "")
	eq(t, GeneratePassword() == s, false)
}

func encode(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// The source does not test the limit of passwords.
func TestGrantsLength(t *testing.T) {
	var g Grants
	long := strings.Repeat("a", maxPasswordLen)
	g.Grant(long, DirectionRead, false)
	g.Grant(long+"a", DirectionRead, false)
	g.Grant("", DirectionRead, false)
	eq(t, g.Use(long, DirectionRead), true)
	eq(t, g.Use(long+"a", DirectionRead), false)
	eq(t, len(g.entries), 1)
}
