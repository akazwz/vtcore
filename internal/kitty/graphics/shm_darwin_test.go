package graphics

import (
	"fmt"
	"os"
	"syscall"
	"testing"
	"unsafe"
)

func createSharedMemory(t *testing.T, data []byte) string {
	t.Helper()
	// Sandboxed programs can only create names like this, up to 31 bytes.
	name := fmt.Sprintf("vtcore.test/shm-%d", os.Getpid())
	p, err := syscall.BytePtrFromString(name)
	isErr(t, err, nil)
	fd, _, errno := syscall.Syscall(syscall.SYS_SHM_OPEN, uintptr(unsafe.Pointer(p)),
		syscall.O_RDWR|syscall.O_CREAT|syscall.O_EXCL, 0o600)
	if errno == syscall.EACCES || errno == syscall.EPERM || errno == syscall.ENOSYS {
		t.Skip(errno)
	}
	is(t, errno, 0)
	t.Cleanup(func() { syscall.Syscall(syscall.SYS_SHM_UNLINK, uintptr(unsafe.Pointer(p)), 0, 0) })
	defer syscall.Close(int(fd))
	isErr(t, syscall.Ftruncate(int(fd), int64(len(data))), nil)
	m, err := syscall.Mmap(int(fd), 0, len(data), syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	isErr(t, err, nil)
	copy(m, data)
	isErr(t, syscall.Munmap(m), nil)
	return name
}
