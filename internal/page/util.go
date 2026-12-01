package page

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("page: assertion failed")
	}
}

// alignForward rounds n up to a multiple of a, a power of two.
func alignForward(n, a int) int { return (n + a - 1) &^ (a - 1) }

// alignBackward rounds n down to a multiple of a, a power of two.
func alignBackward(n, a int) int { return n &^ (a - 1) }

func divCeil(n, d int) int { return (n + d - 1) / d }
