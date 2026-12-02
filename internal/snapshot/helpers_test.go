package snapshot

import (
	"errors"
	"io"

	"github.com/akazwz/vtcore/internal/page"
)

func init() {
	page.SlowChecks = true
	page.StdCapacity.GraphemeBytes = 512
}

// oneByteReader forces callers to handle short reads of at most one byte at a time.
type oneByteReader struct {
	r io.Reader
}

func (o *oneByteReader) Read(p []byte) (int, error) {
	if len(p) > 1 {
		p = p[:1]
	}
	return o.r.Read(p)
}

var errWriteFailed = errors.New("snapshot test: write failed")

// fixedCapWriter writes into a fixed buffer and fails once capacity is exceeded.
type fixedCapWriter struct {
	buf []byte
	n   int
}

func (w *fixedCapWriter) Write(p []byte) (int, error) {
	if len(p) > len(w.buf)-w.n {
		return 0, errWriteFailed
	}
	n := copy(w.buf[w.n:], p)
	w.n += n
	return n, nil
}
