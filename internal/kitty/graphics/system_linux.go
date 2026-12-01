//go:build linux && !android

package graphics

import (
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// openNonblock is a flag for opening files without waiting.
const openNonblock = syscall.O_NONBLOCK

// filePath returns the canonical path of an open file.
func filePath(f *os.File) (string, error) {
	return os.Readlink("/proc/self/fd/" + strconv.Itoa(int(f.Fd())))
}

const sharedMemorySupported = true

// withSharedMemory opens shared memory, removes its name, and reads the part
// that f returns for a size. It opens it like shm_open of glibc.
func withSharedMemory(name string, f func(size int64) (start, end int, err error)) ([]byte, error) {
	name = strings.TrimLeft(name, "/")
	if name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
		return nil, ErrInvalidData
	}
	path := "/dev/shm/" + name
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|openNonblock, 0)
	if err != nil {
		return nil, ErrInvalidData
	}
	defer file.Close()
	defer os.Remove(path)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrInvalidData
	}
	start, end, err := f(info.Size())
	if err != nil {
		return nil, err
	}
	// Reading can not fail with a signal if it is truncated, unlike a mapping.
	b := make([]byte, end-start)
	if n, err := file.ReadAt(b, int64(start)); n < len(b) || err != nil && !errors.Is(err, io.EOF) {
		return nil, ErrInvalidData
	}
	return b, nil
}
