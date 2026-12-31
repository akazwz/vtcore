package page

import (
	"unsafe"

	"github.com/akazwz/vtcore/internal/vec"
)

// StoreBytes sets each cell to template with a codepoint of src. template must
// not have a codepoint, and there must be a cell for each byte.
//
// A cell is a uint64, so the cells are passed to [vec.Widen] as such, which
// writes them with SIMD.
func StoreBytes(cells []Cell, src []byte, template Cell) {
	cells = cells[:len(src)]
	vec.Widen(Words(cells), src, cellContentShift, uint64(template))
}

// Words returns the cells as the words they are, for package vec. The words
// are the cells: writing them writes the cells.
func Words(cells []Cell) []uint64 {
	return unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(cells))), len(cells))
}

// StoreWide writes wide characters: their cells are wide with the codepoint, and
// tail. It returns how many it wrote, see [vec.WidenPairs].
func StoreWide(cells []Cell, cps []uint32, wide, tail Cell) int {
	return vec.WidenPairs(Words(cells), cps, cellContentShift, uint64(wide), uint64(tail))
}
