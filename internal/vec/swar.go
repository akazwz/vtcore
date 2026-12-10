package vec

import "encoding/binary"

// widenScalar is Widen one byte at a time.
func widenScalar(dst []uint64, src []byte, shift uint, or uint64) {
	dst = dst[:len(src)]
	for i, c := range src {
		dst[i] = uint64(c)<<shift | or
	}
}

// low32Scalar is Low32 two words at a time.
func low32Scalar(dst []byte, src []uint64) {
	dst = dst[:4*len(src)]
	for len(src) >= 2 {
		binary.LittleEndian.PutUint64(dst, uint64(uint32(src[0]))|src[1]<<32)
		src, dst = src[2:], dst[8:]
	}
	if len(src) == 1 {
		binary.LittleEndian.PutUint32(dst, uint32(src[0]))
	}
}
