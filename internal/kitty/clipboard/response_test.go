package clipboard

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/clipboard"
	"github.com/akazwz/vtcore/internal/osc"
)

// zig: terminal/kitty/clipboard_response.zig: response: basic status packet
// zig: terminal/kitty/clipboard_response.zig: response: id echo and terminator
// zig: terminal/kitty/clipboard_response.zig: response: key order type,status,loc,id,mime,pw and payload
func TestResponse(t *testing.T) {
	for _, c := range []struct {
		r    Response
		want string
	}{
		{Response{Op: osc.ClipboardWrite, Status: osc.StatusDONE}, "\x1b]5522;type=write:status=DONE\x1b\\"},
		{
			Response{Op: osc.ClipboardWrite, Status: osc.StatusEPERM, ID: "42", Terminator: osc.BEL},
			"\x1b]5522;type=write:status=EPERM:id=42\x07",
		},
		{
			Response{
				Op: osc.ClipboardRead, Status: osc.StatusDATA, Primary: true, ID: "x", MIME: "text/plain",
				Password: "otp", Payload: []byte("Ghostty"),
			},
			"\x1b]5522;type=read:status=DATA:loc=primary:id=x:mime=dGV4dC9wbGFpbg==:pw=b3Rw;R2hvc3R0eQ==\x1b\\",
		},
	} {
		eq(t, string(c.r.Append(nil)), c.want)
	}
}

// success is the response to a read with some packets in it.
func success(packets ...string) string {
	s := "\x1b]5522;type=read:status=OK\x1b\\"
	for _, p := range packets {
		s += "\x1b]5522;type=read:status=DATA:mime=" + p + "\x1b\\"
	}
	return s + "\x1b]5522;type=read:status=DONE\x1b\\"
}

// zig: terminal/kitty/clipboard_response.zig: read success: empty request is OK then DONE
// zig: terminal/kitty/clipboard_response.zig: read success: targets listing with text
// zig: terminal/kitty/clipboard_response.zig: read success: targets listing joins multiple types
// zig: terminal/kitty/clipboard_response.zig: read success: empty targets listing packet still sent
// zig: terminal/kitty/clipboard_response.zig: read success: data chunks under requested mime
// zig: terminal/kitty/clipboard_response.zig: read success: each representation carries its own data
// zig: terminal/kitty/clipboard_response.zig: read success: no data packets for empty clipboard
// zig: terminal/kitty/clipboard_response.zig: read success: paste event carries pw in every packet
func TestReadSuccess(t *testing.T) {
	content := func(mime, data string) clipboard.Content {
		return clipboard.Content{MIME: mime, Data: []byte(data)}
	}
	for _, c := range []struct {
		s    ReadSuccess
		want string
	}{
		{
			ReadSuccess{ID: "7"},
			"\x1b]5522;type=read:status=OK:id=7\x1b\\\x1b]5522;type=read:status=DONE:id=7\x1b\\",
		},
		{ReadSuccess{List: true, Available: []string{"text/plain"}}, success("Lg==;dGV4dC9wbGFpbgo=")},
		{
			ReadSuccess{List: true, Available: []string{"text/plain", "image/png"}},
			success("Lg==;dGV4dC9wbGFpbiBpbWFnZS9wbmcK"),
		},
		{ReadSuccess{List: true}, success("Lg==")},
		{
			ReadSuccess{Contents: []clipboard.Content{content("text/plain", "Ghostty")}},
			success("dGV4dC9wbGFpbg==;R2hvc3R0eQ=="),
		},
		{
			ReadSuccess{Contents: []clipboard.Content{
				content("text/plain", "hello"),
				content("image/png", "\x89PNG\r\n\x1a\n"),
			}},
			success("dGV4dC9wbGFpbg==;aGVsbG8=", "aW1hZ2UvcG5n;iVBORw0KGgo="),
		},
		{ReadSuccess{Contents: []clipboard.Content{content("text/plain", "")}}, success()},
		{
			ReadSuccess{List: true, Password: "otp", Available: []string{"text/plain"}},
			"\x1b]5522;type=read:status=OK:pw=b3Rw\x1b\\" +
				"\x1b]5522;type=read:status=DATA:mime=Lg==:pw=b3Rw;dGV4dC9wbGFpbgo=\x1b\\" +
				"\x1b]5522;type=read:status=DONE:pw=b3Rw\x1b\\",
		},
	} {
		eq(t, string(c.s.Append(nil)), c.want)
	}
}

// zig: terminal/kitty/clipboard_response.zig: read success: chunking at read_chunk_size
func TestReadSuccessChunks(t *testing.T) {
	data := []byte(strings.Repeat("z", readChunkSize+1))
	s := string(ReadSuccess{Contents: []clipboard.Content{{MIME: "text/plain", Data: data}}}.Append(nil))
	const packet = "dGV4dC9wbGFpbg==;"
	eq(t, s, success(packet+base64.StdEncoding.EncodeToString(data[:readChunkSize]), packet+"eg=="))
}

// zig: terminal/kitty/clipboard_response.zig: paste event: pw in every packet, listing of every type
// zig: terminal/kitty/clipboard_response.zig: paste event: primary is reported only on the OK packet
// zig: terminal/kitty/clipboard_response.zig: paste event: empty listing packet is still sent
func TestPasteEvent(t *testing.T) {
	eq(t, string(PasteEvent{Password: "otp", Available: []string{"text/plain", "image/png"}}.Append(nil)),
		"\x1b]5522;type=read:status=OK:pw=b3Rw\x1b\\"+
			"\x1b]5522;type=read:status=DATA:mime=Lg==:pw=b3Rw;dGV4dC9wbGFpbiBpbWFnZS9wbmcK\x1b\\"+
			"\x1b]5522;type=read:status=DONE:pw=b3Rw\x1b\\")
	eq(t, string(PasteEvent{Primary: true, Password: "otp", Available: []string{"text/plain"}, Terminator: osc.BEL}.Append(nil)),
		"\x1b]5522;type=read:status=OK:loc=primary:pw=b3Rw\x07"+
			"\x1b]5522;type=read:status=DATA:mime=Lg==:pw=b3Rw;dGV4dC9wbGFpbgo=\x07"+
			"\x1b]5522;type=read:status=DONE:pw=b3Rw\x07")
	eq(t, string(PasteEvent{Password: "otp"}.Append(nil)),
		"\x1b]5522;type=read:status=OK:pw=b3Rw\x1b\\"+
			"\x1b]5522;type=read:status=DATA:mime=Lg==:pw=b3Rw\x1b\\"+
			"\x1b]5522;type=read:status=DONE:pw=b3Rw\x1b\\")
}
