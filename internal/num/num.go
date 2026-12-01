// Ported from Ghostty src/lib/parse_int.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package num parses the integers found in terminal protocols.
package num

import "errors"

// Errors returned by the parse functions.
var (
	ErrSyntax = errors.New("num: invalid digit")
	ErrRange  = errors.New("num: value out of range")
)

// Uint parses ASCII digits in the given base. Unlike [strconv.ParseUint] it
// never accepts a sign, a prefix, or digit separators. max is the largest
// value allowed.
func Uint[S ~string | ~[]byte](s S, base, max uint64) (uint64, error) {
	if len(s) == 0 {
		return 0, ErrSyntax
	}
	var n uint64
	for i := 0; i < len(s); i++ {
		d := digit(s[i])
		if d >= base {
			return 0, ErrSyntax
		}
		if d > max || n > (max-d)/base {
			return 0, ErrRange
		}
		n = n*base + d
	}
	return n, nil
}

// Int32 parses a decimal int32 with an optional leading sign.
func Int32(s string) (int32, error) {
	neg := false
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	if neg {
		n, err := Uint(s, 10, 1<<31)
		return int32(-int64(n)), err
	}
	n, err := Uint(s, 10, 1<<31-1)
	return int32(n), err
}

func digit(c byte) uint64 {
	switch {
	case c >= '0' && c <= '9':
		return uint64(c - '0')
	case c >= 'a' && c <= 'z':
		return uint64(c-'a') + 10
	case c >= 'A' && c <= 'Z':
		return uint64(c-'A') + 10
	}
	return 255
}
