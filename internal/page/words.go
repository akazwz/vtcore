package page

import (
	"encoding/binary"
	"unsafe"
)

// nativeLittleEndian reports whether words are in memory as in the raw form of
// a page.
var nativeLittleEndian = binary.NativeEndian.Uint16([]byte{1, 0}) == 1

// wordBytes returns the memory of a slice of words as bytes. It is the one
// use of unsafe in the page model: the raw form of a page is mostly its cells
// and rows, and a copy of their memory is many times faster than a conversion
// word by word. Viewing words as bytes needs no alignment, and the words have
// no pointers.
func wordBytes[T ~uint16 | ~uint32 | ~uint64](s []T) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(s))), len(s)*int(unsafe.Sizeof(T(0))))
}

// PutCells writes the cells to dst as words in little-endian order.
func PutCells(dst []byte, cells []Cell) {
	if nativeLittleEndian {
		copy(dst[:8*len(cells)], wordBytes(cells))
		return
	}
	for i, c := range cells {
		binary.LittleEndian.PutUint64(dst[8*i:], uint64(c))
	}
}
