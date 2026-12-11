//go:build !arm64

package crc32c

import "hash/crc32"

// haveFast tells whether Update has a way of its own: not here.
const haveFast = false

const fastMin = 1 << 62

func fast(crc uint32, p []byte) uint32 { return crc32.Update(crc, table, p) }
