//go:build unix

package graphics

import (
	"path/filepath"
	"syscall"
	"testing"
)

// The source waits for a writer.
func TestFIFO(t *testing.T) {
	p := filepath.Join(dirOf(t), tempName)
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Skip(err)
	}
	loadErr(t, rgb(1, 1, File), p, fileOnly, ErrInvalidData)
	exists(t, p, true)
}
