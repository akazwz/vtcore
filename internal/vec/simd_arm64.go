//go:build goexperiment.simd

package vec

import (
	"simd/archsimd"
)

// Neon is always there on arm64.
func haveSIMD() bool { return true }

// MinLen is the length from which the SIMD versions are used.
const MinLen = 32

func extendHi8ToUint16(v archsimd.Uint8x16) archsimd.Uint16x8 { return v.HiToLo().ExtendLo8ToUint16() }

func extendHi4ToUint32(v archsimd.Uint16x8) archsimd.Uint32x4 { return v.HiToLo().ExtendLo4ToUint32() }

func extendHi2ToUint64(v archsimd.Uint32x4) archsimd.Uint64x2 { return v.HiToLo().ExtendLo2ToUint64() }

// widenSIMD widens groups of sixteen bytes and returns how many it did. It
// shifts them as 16 bits, two shifts a group, so shift is at most 8; the
// vector of the shift is made once (a shift by a count is a USHL by a vector,
// which the compiler would make again in each group).
func widenSIMD(dst []uint64, src []byte, shift uint, or uint64) int {
	dst = dst[:len(src)]
	o := archsimd.BroadcastUint64x2(or)
	sh := archsimd.BroadcastInt16x8(int16(shift))
	i := 0
	for ; i+16 <= len(src); i += 16 {
		v := archsimd.LoadUint8x16(src[i : i+16])
		d := dst[i : i+16 : i+16]
		for k, h := range [2]archsimd.Uint16x8{v.ExtendLo8ToUint16().Shift(sh), extendHi8ToUint16(v).Shift(sh)} {
			a, b := h.ExtendLo4ToUint32(), extendHi4ToUint32(h)
			e := d[8*k : 8*k+8 : 8*k+8]
			a.ExtendLo2ToUint64().Or(o).Store(e[0:2])
			extendHi2ToUint64(a).Or(o).Store(e[2:4])
			b.ExtendLo2ToUint64().Or(o).Store(e[4:6])
			extendHi2ToUint64(b).Or(o).Store(e[6:8])
		}
	}
	return i
}

// lo32 is the low halves of four words (UZP1).
func lo32(s []uint64) archsimd.Uint32x4 {
	s = s[:4:4]
	return archsimd.LoadUint64x2(s[0:2]).ReshapeToUint32s().ConcatEven(archsimd.LoadUint64x2(s[2:4]).ReshapeToUint32s())
}

// low32SIMD does groups of eight words and returns how many. A step does
// sixteen, from windows whose bounds are checked once.
func low32SIMD(dst []byte, src []uint64) int {
	n := len(src) &^ 7
	dst = dst[:4*n]
	i := 0
	for ; i+16 <= n; i += 16 {
		s := (*[16]uint64)(src[i : i+16])
		d := (*[64]byte)(dst[4*i : 4*i+64])
		lo32(s[0:4]).ReshapeToUint8s().Store(d[0:16])
		lo32(s[4:8]).ReshapeToUint8s().Store(d[16:32])
		lo32(s[8:12]).ReshapeToUint8s().Store(d[32:48])
		lo32(s[12:16]).ReshapeToUint8s().Store(d[48:64])
	}
	if i < n {
		s := (*[8]uint64)(src[i : i+8])
		d := (*[32]byte)(dst[4*i : 4*i+32])
		lo32(s[0:4]).ReshapeToUint8s().Store(d[0:16])
		lo32(s[4:8]).ReshapeToUint8s().Store(d[16:32])
	}
	return n
}

// commonPrefixSIMD is not used (FastCommonPrefix): comparing match lengths
// with Neon made compressing pages slower.
func commonPrefixSIMD(a, b []byte) int { return 0 }

// maskBits is all ones in the elements where m is true.
func maskBits(m archsimd.Mask32x4) archsimd.Uint32x4 { return m.ToInt32x4().ToBits() }

// decode3SIMD does groups of four sequences. Each loads 16 bytes.
func decode3SIMD(dst []uint32, src []byte) int {
	order := archsimd.LoadUint8x16Array(&[16]uint8{2, 1, 0, 255, 5, 4, 3, 255, 8, 7, 6, 255, 11, 10, 9, 255})
	fixed, form := archsimd.BroadcastUint32x4(0xF0C0C0), archsimd.BroadcastUint32x4(0xE08080)
	lead, leadD := archsimd.BroadcastUint32x4(0xF000), archsimd.BroadcastUint32x4(0xD000)
	mid, low := archsimd.BroadcastUint32x4(0xFC0), archsimd.BroadcastUint32x4(0x3F)
	zero := archsimd.BroadcastUint32x4(0)
	n := 0
	for len(src) >= 16 && len(dst) >= 4 {
		// The three bytes of each, the first one highest.
		x := archsimd.LoadUint8x16Array((*[16]uint8)(src)).LookupOrZero(order).ReshapeToUint32s()
		l := x.ShiftAllRight(4).And(lead)
		bad := maskBits(x.And(fixed).NotEqual(form).Or(l.Equal(zero)).Or(l.Equal(leadD)))
		if bad.ReduceMax() != 0 {
			break
		}
		l.Or(x.ShiftAllRight(2).And(mid)).Or(x.And(low)).StoreArray((*[4]uint32)(dst))
		src, dst = src[12:], dst[4:]
		n += 4
	}
	return n
}

// widenPairsSIMD does groups of four.
func widenPairsSIMD(dst []uint64, src []uint32, shift uint, or, second uint64) int {
	o, t := archsimd.BroadcastUint64x2(or), archsimd.BroadcastUint64x2(second)
	sh := archsimd.BroadcastInt32x4(int32(shift))
	n := 0
	for len(src) >= 4 && len(dst) >= 8 {
		v := archsimd.LoadUint32x4Array((*[4]uint32)(src)).Shift(sh)
		a, b := v.ExtendLo2ToUint64().Or(o), extendHi2ToUint64(v).Or(o)
		d := (*[8]uint64)(dst)
		a.InterleaveLo(t).StoreArray((*[2]uint64)(d[0:2]))
		a.InterleaveHi(t).StoreArray((*[2]uint64)(d[2:4]))
		b.InterleaveLo(t).StoreArray((*[2]uint64)(d[4:6]))
		b.InterleaveHi(t).StoreArray((*[2]uint64)(d[6:8]))
		src, dst = src[4:], dst[8:]
		n += 4
	}
	return n
}

// countAnyBitSIMD does groups of eight.
func countAnyBitSIMD(s []uint32, bits uint32) int {
	m := archsimd.BroadcastUint32x4(bits)
	zero := archsimd.BroadcastUint32x4(0)
	n := 0
	for len(s) >= 8 {
		v := (*[8]uint32)(s)
		a := archsimd.LoadUint32x4Array((*[4]uint32)(v[0:4])).And(m).Equal(zero)
		b := archsimd.LoadUint32x4Array((*[4]uint32)(v[4:8])).And(m).Equal(zero)
		if maskBits(a.Or(b)).ReduceMax() != 0 {
			break
		}
		s = s[8:]
		n += 8
	}
	return n
}
