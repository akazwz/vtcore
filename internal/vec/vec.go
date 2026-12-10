// Package vec has loops over bytes and cells that SIMD can make faster. Each
// function has a version without SIMD, and one with SIMD for amd64 and arm64
// when the experiment simd is on (GOEXPERIMENT=simd). The version with SIMD is
// used on an architecture only where it measured faster end to end (FastXxx);
// on WebAssembly none is. Both give the same results; the tests compare them
// with loops over the elements. docs/port.md has the measurements, and the
// functions that were tried and are not here.
//
// simd is an experiment: its API can change with Go. Only the files with the
// build tag goexperiment.simd use it, and builds without the experiment do not
// depend on it.
package vec
