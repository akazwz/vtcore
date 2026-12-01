//go:build !darwin && !windows && (!linux || android)

package graphics

import "os"

// openNonblock is a flag for opening files without waiting.
const openNonblock = 0

// filePath would return the canonical path of an open file, but there is no way
// to find it, so no files are read.
func filePath(*os.File) (string, error) { return "", ErrUnsupportedMedium }

const sharedMemorySupported = false

func withSharedMemory(string, func(int64) (int, int, error)) ([]byte, error) {
	return nil, ErrUnsupportedMedium
}
