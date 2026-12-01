package graphics

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"
)

const (
	fGetPath = 50   // F_GETPATH
	maxPath  = 1024 // MAXPATHLEN
)

// openNonblock is a flag for opening files without waiting.
const openNonblock = syscall.O_NONBLOCK

// filePath returns the canonical path of an open file.
func filePath(f *os.File) (string, error) {
	var buf [maxPath]byte
	c, err := f.SyscallConn()
	if err != nil {
		return "", err
	}
	var errno syscall.Errno
	err = c.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_FCNTL, fd, fGetPath, uintptr(unsafe.Pointer(&buf[0])))
	})
	if err != nil {
		return "", err
	}
	if errno != 0 {
		return "", errno
	}
	n := bytes.IndexByte(buf[:], 0)
	if n < 0 {
		return "", ErrInvalidData
	}
	return string(buf[:n]), nil
}

const sharedMemorySupported = true

// withSharedMemory opens shared memory, removes its name, and reads the part
// that f returns for a size.
func withSharedMemory(name string, f func(size int64) (start, end int, err error)) ([]byte, error) {
	p, err := syscall.BytePtrFromString(name)
	if err != nil {
		return nil, ErrInvalidData
	}
	fd, _, errno := syscall.Syscall(syscall.SYS_SHM_OPEN, uintptr(unsafe.Pointer(p)), syscall.O_RDONLY, 0)
	if errno != 0 {
		return nil, ErrInvalidData
	}
	defer syscall.Close(int(fd))
	defer syscall.Syscall(syscall.SYS_SHM_UNLINK, uintptr(unsafe.Pointer(p)), 0, 0)

	var st syscall.Stat_t
	if err := syscall.Fstat(int(fd), &st); err != nil {
		return nil, ErrInvalidData
	}
	start, end, err := f(st.Size)
	if err != nil {
		return nil, err
	}
	// It can not be read otherwise. The size can only be set once, so it does
	// not get smaller while it is mapped.
	m, err := syscall.Mmap(int(fd), 0, int(st.Size), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, ErrInvalidData
	}
	defer syscall.Munmap(m)
	return bytes.Clone(m[start:end]), nil
}
