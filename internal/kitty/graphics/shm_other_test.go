//go:build !darwin

package graphics

import (
	"fmt"
	"os"
	"testing"
)

// createSharedMemory creates it like shm_open of Linux.
func createSharedMemory(t *testing.T, data []byte) string {
	t.Helper()
	name := fmt.Sprintf("vtcore-test-shm-%d", os.Getpid())
	path := "/dev/shm/" + name
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { os.Remove(path) })
	_, err = f.Write(data)
	isErr(t, err, nil)
	isErr(t, f.Close(), nil)
	return name
}

func TestSharedMemorySlashes(t *testing.T) {
	if !sharedMemorySupported {
		t.Skip("no shared memory")
	}
	for _, name := range []string{"//", ".", "..", "/.", "a/b", "../etc/passwd"} {
		loadErr(t, rgb(1, 1, SharedMemory), name, AllLimits(""), ErrInvalidData)
	}
	name := createSharedMemory(t, []byte{1, 2, 3})
	load(t, rgb(1, 1, SharedMemory), "//"+name, AllLimits(""))
}
