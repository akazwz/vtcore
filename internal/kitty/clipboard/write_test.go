package clipboard

import (
	"fmt"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/clipboard"
)

type tx struct {
	*Transaction
	t *testing.T
}

func newTx(t *testing.T, maxSize int) tx {
	return tx{NewTransaction(Metadata{ID: "42"}, maxSize), t}
}

// put adds data as pairs of a type and a payload.
func (x tx) put(pairs ...string) tx {
	x.t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		eq(x.t, x.Data(pairs[i], pairs[i+1]), nil)
	}
	return x
}

func (x tx) fails(err error, mime, payload string) {
	x.t.Helper()
	eq(x.t, x.Data(mime, payload), err)
}

// commit returns pairs of a type and data.
func (x tx) commit() (pairs []string) {
	x.t.Helper()
	list, err := x.Commit()
	eq(x.t, err, nil)
	for _, c := range list {
		pairs = append(pairs, c.MIME, string(c.Data))
	}
	return pairs
}

const (
	plain = "text/plain"
	hello = "SGVsbG8="
	world = "V29ybGQ="
)

// zig: terminal/kitty/clipboard_write.zig: write: basic transaction
func TestWrite(t *testing.T) {
	x := newTx(t, MaxWriteSize).put(plain, "R2hvc3R0eQ==")
	eq(t, x.commit(), []string{plain, "Ghostty"})
	eq(t, x.ID, "42")
	eq(t, x.Location, clipboard.Standard)
}

// zig: terminal/kitty/clipboard_write.zig: write: chunked data accumulates
func TestWriteChunks(t *testing.T) {
	eq(t, newTx(t, 100).put(plain, hello, plain, world).commit(), []string{plain, "HelloWorld"})
}

// zig: terminal/kitty/clipboard_write.zig: write: multiple mimes in order
func TestWriteMIMEs(t *testing.T) {
	eq(t, newTx(t, 100).put(plain, "YQ==", "text/html", "Yg==").commit(), []string{plain, "a", "text/html", "b"})
}

// zig: terminal/kitty/clipboard_write.zig: write: reused mime overwrites
func TestWriteReplace(t *testing.T) {
	eq(t, newTx(t, 100).put(plain, "YQ==", "text/html", "Yg==", plain, "Yw==").commit(),
		[]string{plain, "c", "text/html", "b"})
}

// zig: terminal/kitty/clipboard_write.zig: write: invalid base64 chunk aborts the transaction
// zig: terminal/kitty/clipboard_write.zig: write: data after padding within one chunk aborts
func TestWriteInvalid(t *testing.T) {
	for _, s := range []string{"!!!", "SGVs!!!bG8=", "\nZGF0YSB3aXRoIGEgbmV3bGluZQ==", "Z29vZA==bW9yZQ=="} {
		newTx(t, 100).fails(ErrInvalid, plain, s)
	}
	newTx(t, 100).put(plain, "Z29vZA==").fails(ErrInvalid, plain, "SGVs!!!bG8=")
}

// zig: terminal/kitty/clipboard_write.zig: write: chunks split one base64 stream at arbitrary boundaries
func TestWriteSplit(t *testing.T) {
	const encoded = "c29tZSBkYXRh"
	for _, split := range [][]int{{3, 7}, {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}} {
		x := newTx(t, 100)
		prev := 0
		for _, end := range append(split, len(encoded)) {
			x.put(plain, encoded[prev:end])
			prev = end
		}
		eq(t, x.commit(), []string{plain, "some data"})
	}
}

// zig: terminal/kitty/clipboard_write.zig: write: incorrectly padded stream aborts at commit
func TestWritePaddingCommit(t *testing.T) {
	_, err := newTx(t, 100).put(plain, "SGVsbG8").Commit()
	eq(t, err, ErrInvalid)
}

// zig: terminal/kitty/clipboard_write.zig: write: incorrectly padded stream aborts at MIME switch
func TestWritePaddingSwitch(t *testing.T) {
	newTx(t, 100).put(plain, "SGVsbG8").fails(ErrInvalid, "text/html", "PGI+aGk8L2I+")
}

// zig: terminal/kitty/clipboard_write.zig: write: independently padded chunks accumulate
func TestWritePaddedChunks(t *testing.T) {
	eq(t, newTx(t, 100).put(plain, "Z29vZA==", plain, "bW9yZQ==").commit(), []string{plain, "goodmore"})
}

// zig: terminal/kitty/clipboard_write.zig: write: aliases resolve at commit
func TestWriteAlias(t *testing.T) {
	x := newTx(t, 100).put(plain, "R2hvc3R0eQ==")
	eq(t, x.Alias(plain, "VEVYVCBVVEY4X1NUUklORw=="), nil)
	eq(t, x.commit(), []string{plain, "Ghostty", "TEXT", "Ghostty", "UTF8_STRING", "Ghostty"})
}

// zig: terminal/kitty/clipboard_write.zig: write: repeated alias updates do not grow memory
func TestWriteAliasRepeated(t *testing.T) {
	x := newTx(t, 0)
	target := strings.Repeat("x", maxMIMELen)
	for range 1000 {
		eq(t, x.Alias(target, "YQ=="), nil)
	}
	eq(t, x.aliases, []alias{{"a", target}})
}

// zig: terminal/kitty/clipboard_write.zig: write: alias payload must be valid utf8
func TestWriteAliasInvalid(t *testing.T) { eq(t, newTx(t, 100).Alias(plain, "/w=="), ErrInvalid) }

// zig: terminal/kitty/clipboard_write.zig: write: alias without data target is dropped
func TestWriteAliasNoData(t *testing.T) {
	x := newTx(t, 100)
	eq(t, x.Alias(plain, "VEVYVA=="), nil)
	eq(t, len(x.commit()), 0)
}

// zig: terminal/kitty/clipboard_write.zig: write: text over limit rejects transaction
// zig: terminal/kitty/clipboard_write.zig: write: text crossing limit across chunks rejects transaction
// zig: terminal/kitty/clipboard_write.zig: write: data exactly at limit is accepted
// zig: terminal/kitty/clipboard_write.zig: write: non-text under limit is unaffected
// zig: terminal/kitty/clipboard_write.zig: write: non-text over limit rejects transaction
// zig: terminal/kitty/clipboard_write.zig: write: total data across MIME types is limited
func TestWriteLimit(t *testing.T) {
	newTx(t, 8).fails(ErrTooLarge, plain, "SGVsbG9Xb3JsZA==")
	newTx(t, 8).put(plain, hello).fails(ErrTooLarge, plain, world)
	eq(t, newTx(t, 5).put(plain, hello).commit(), []string{plain, "Hello"})
	eq(t, newTx(t, 8).put("image/png", "iVBORw==").commit(), []string{"image/png", "\x89PNG"})
	newTx(t, 8).fails(ErrTooLarge, "image/png", "SGVsbG9Xb3JsZA==")
	newTx(t, 8).put(plain, hello).fails(ErrTooLarge, "image/png", world)
}

// The source does not test the limits of types and aliases, and aliases of
// aliases.
func TestWriteCounts(t *testing.T) {
	x := newTx(t, 1000)
	for i := range maxWriteMIMEs + 1 {
		x.put(fmt.Sprint("m", i), "YQ==")
	}
	// The data of a type that was ignored does not go to another one.
	x.put("m0", "Yg==")
	pairs := x.commit()
	eq(t, len(pairs), 2*maxWriteMIMEs)
	eq(t, pairs[:4], []string{"m0", "b", "m1", "a"})

	x = newTx(t, 1000).put(plain, "YQ==")
	var names []byte
	for i := range maxWriteAliases + 1 {
		names = fmt.Appendf(names, "a%d ", i)
	}
	eq(t, x.Alias(plain, encode(string(names))), nil)
	eq(t, len(x.commit()), 2*(1+maxWriteAliases))

	x = newTx(t, 1000).put(plain, "YQ==", "b", "Yg==")
	eq(t, x.Alias(plain, encode("x")), nil)
	eq(t, x.Alias("x", encode("y b "+strings.Repeat("z", maxMIMELen+1))), nil)
	eq(t, x.commit(), []string{plain, "a", "b", "a", "x", "a", "y", "a"})
}
