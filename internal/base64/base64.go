// Ported from Ghostty src/simd/base64.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package base64 decodes base64 as the protocols of terminals need it.
package base64

import "errors"

// ErrInvalid means that the input is not valid.
var ErrInvalid = errors.New("base64: invalid input")

const (
	space   = 64
	invalid = 0xFF
)

// values are the values of characters.
var values = func() (t [256]byte) {
	for i := range t {
		t[i] = invalid
	}
	for i, c := range "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/" {
		t[c] = byte(i)
	}
	for _, c := range " \t\n\f\r" {
		t[c] = space
	}
	return t
}()

// MaxLen is the number of bytes that input can decode to.
func MaxLen[T string | []byte](in T) int {
	n := len(in)
	for range 2 {
		if n > 0 && in[n-1] == '=' {
			n--
		}
	}
	return n/4*3 + max(n%4-1, 0)
}

// Append decodes input. White space is skipped. The padding can be missing, but
// if it is there it must be complete. Bits that are left are ignored.
//
// This is what the source does with SIMD, which is its default. Without SIMD it
// does not allow white space, and accepts any number of = at the end.
func Append[T string | []byte](dst []byte, in T) ([]byte, error) {
	// Remove the padding.
	n, pad := len(in), 0
	trim := func() {
		for n > 0 && values[in[n-1]] == space {
			n--
		}
	}
	trim()
	for pad < 2 && n > 0 && in[n-1] == '=' {
		n--
		pad++
		if pad == 1 {
			trim()
		}
	}

	i := 0
	for {
		for ; n-i >= 4; i += 4 {
			a, b, c, d := values[in[i]], values[in[i+1]], values[in[i+2]], values[in[i+3]]
			if a|b|c|d >= space {
				break
			}
			dst = append(dst, a<<2|b>>4, b<<4|c>>2, c<<6|d)
		}

		// A group with white space, or the last one.
		var g [4]byte
		idx := 0
		for ; idx < 4 && i < n; i++ {
			v := values[in[i]]
			if v > space {
				return dst, ErrInvalid
			}
			if v < space {
				g[idx] = v
				idx++
			}
		}
		if idx == 4 {
			dst = append(dst, g[0]<<2|g[1]>>4, g[1]<<4|g[2]>>2, g[2]<<6|g[3])
			continue
		}
		if idx == 1 || pad > 0 && idx+pad != 4 {
			return dst, ErrInvalid
		}
		switch idx {
		case 2:
			dst = append(dst, g[0]<<2|g[1]>>4)
		case 3:
			dst = append(dst, g[0]<<2|g[1]>>4, g[1]<<4|g[2]>>2)
		}
		return dst, nil
	}
}

// AppendStrict decodes input as in RFC 4648: there must be no white space and
// no other characters, and the padding must be complete. If unpadded is true,
// it can be missing.
func AppendStrict[T string | []byte](dst []byte, in T, unpadded bool) ([]byte, error) {
	n, pad := len(in), 0
	if n > 0 && in[n-1] == '=' {
		pad++
	}
	if n > 1 && in[n-2] == '=' {
		pad++
	}
	switch {
	case !unpadded || pad > 0:
		if n%4 != 0 {
			return dst, ErrInvalid
		}
	case n%4 == 1:
		return dst, ErrInvalid
	}

	// White space makes it shorter.
	want := n/4*3 + max(n%4-1, 0) - pad
	out, err := Append(dst, in)
	if err != nil || len(out)-len(dst) != want {
		return dst, ErrInvalid
	}
	return out, nil
}

// Decoder decodes one payload in chunks that are split anywhere, as
// [AppendStrict]. A chunk that ends after padding ends the payload, so that
// programs can also pad every chunk.
type Decoder struct {
	carry [4]byte
	n     int
}

// MaxLen is the number of bytes that a chunk of a length can decode to.
func (d *Decoder) MaxLen(n int) int { return (d.n + n) / 4 * 3 }

// Feed decodes a chunk. It keeps an incomplete group for the next one.
func (d *Decoder) Feed(dst, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return dst, nil
	}
	out := dst
	if d.n > 0 {
		take := min(4-d.n, len(in))
		for i, c := range in[:take] {
			if !validPartial(d.n+i, c) {
				return dst, ErrInvalid
			}
		}
		copy(d.carry[d.n:], in[:take])
		d.n += take
		in = in[take:]
		if d.n < 4 {
			return dst, nil
		}
		d.n = 0
		var err error
		if out, err = AppendStrict(out, d.carry[:], false); err != nil {
			return dst, err
		}
		if d.carry[3] == '=' && len(in) > 0 {
			return dst, ErrInvalid
		}
	}

	// This also checks that padding is only at the end.
	bulk := in[:len(in)-len(in)%4]
	out, err := AppendStrict(out, bulk, false)
	if err != nil {
		return dst, err
	}
	tail := in[len(bulk):]
	if len(bulk) > 0 && bulk[len(bulk)-1] == '=' {
		if len(tail) > 0 {
			return dst, ErrInvalid
		}
		return out, nil
	}
	for i, c := range tail {
		if !validPartial(i, c) {
			return dst, ErrInvalid
		}
	}
	d.n = copy(d.carry[:], tail)
	return out, nil
}

// validPartial reports whether a character is valid in an incomplete group.
// Padding can only be in the last two places.
func validPartial(i int, c byte) bool { return values[c] < space || i >= 2 && c == '=' }

// Finish ends the payload. It is an error if a group is incomplete.
func (d *Decoder) Finish() error {
	defer func() { *d = Decoder{} }()
	if d.n != 0 {
		return ErrInvalid
	}
	return nil
}

// FinishUnpadded ends a payload that can end without padding, and decodes the
// last group.
func (d *Decoder) FinishUnpadded(dst []byte) ([]byte, error) {
	defer func() { *d = Decoder{} }()
	return AppendStrict(dst, d.carry[:d.n], true)
}
