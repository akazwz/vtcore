package graphics

import (
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var getFinalPathNameByHandle = syscall.NewLazyDLL("kernel32.dll").NewProc("GetFinalPathNameByHandleW")

// openNonblock is a flag for opening files without waiting.
const openNonblock = 0

// filePath returns the canonical path of an open file.
func filePath(f *os.File) (string, error) {
	c, err := f.SyscallConn()
	if err != nil {
		return "", err
	}
	buf := make([]uint16, 260)
	for {
		var n uintptr
		var callErr error
		err := c.Control(func(h uintptr) {
			// The flags are FILE_NAME_NORMALIZED and VOLUME_NAME_DOS.
			n, _, callErr = getFinalPathNameByHandle.Call(
				h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
		})
		switch {
		case err != nil:
			return "", err
		case n == 0:
			return "", callErr
		case int(n) >= len(buf):
			buf = make([]uint16, n+1)
			continue
		}
		p := syscall.UTF16ToString(buf[:n])
		// Other paths keep the prefix, and are not on a drive.
		if rest, ok := strings.CutPrefix(p, `\\?\`); ok && isDriveAbsolute(rest) {
			return rest, nil
		}
		return p, nil
	}
}

const sharedMemorySupported = false

func withSharedMemory(string, func(int64) (int, int, error)) ([]byte, error) {
	return nil, ErrUnsupportedMedium
}
