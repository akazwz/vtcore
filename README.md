# vtcore

A pure Go terminal core. It interprets terminal output and keeps the screen
state, scrollback, and modes, and can snapshot and restore them.

- No cgo and no dependencies outside the standard library.
- Reading the screen and scrollback, reflow, incremental render state,
  selection, search, binary snapshots, Kitty graphics, and the encoding of
  keys, mouse events and pastes.
- Compared with the official `libghostty-vt`, in the separate
  module `oracle/`.

## Usage

```sh
go get github.com/akazwz/vtcore
```

```go
o := vtcore.DefaultOptions(80, 24)
o.Events.Reply = func(b []byte) { pty.Write(b) } // answers to the program
t, err := vtcore.New(o)
if err != nil {
	return err
}
t.Write(output) // what the program wrote
fmt.Println(t.Text(vtcore.Active))
```

It needs Go 1.27.5 or later and a 64-bit platform or WebAssembly. A terminal is not safe for concurrent use. The
package documentation and [example_test.go](example_test.go) have more.

With `GOEXPERIMENT=simd`, some loops use SIMD on amd64 and arm64. The API of
that experiment changes between Go releases; that build is tested with Go 1.27.

## Origin

vtcore is a Go port of `libghostty-vt` from
[Ghostty](https://github.com/ghostty-org/ghostty), pinned to commit
`5d1dc626f6e6ca98cf6187042837c4c6ca1996f9`. It is not affiliated with or endorsed by the Ghostty project.
Ghostty's MIT license is in [third_party/ghostty/LICENSE](third_party/ghostty/LICENSE).

The X11 color table is under the license in
[third_party/x11-rgb/COPYING](third_party/x11-rgb/COPYING).

The blending of image pixels is ported from [Wuffs](https://github.com/google/wuffs),
whose license is in [third_party/wuffs/LICENSE-MIT](third_party/wuffs/LICENSE-MIT).

The table of the scan codes of keys is from Chromium, whose license is in
[third_party/chromium/LICENSE](third_party/chromium/LICENSE).

The Unicode tables are generated from the Unicode Character Database, with the
rules of uucode. Their licenses are in
[third_party/unicode/LICENSE](third_party/unicode/LICENSE) and
[third_party/uucode/LICENSE.md](third_party/uucode/LICENSE.md).

The UTF-8 decoder is based on Bjoern Hoehrmann's, whose license is in
[third_party/uucode/licenses/LICENSE_Bjoern_Hoehrmann](third_party/uucode/licenses/LICENSE_Bjoern_Hoehrmann).
Tables of the key encodings are from [foot](https://codeberg.org/dnkl/foot),
whose license is in [third_party/foot/LICENSE](third_party/foot/LICENSE).

## Verification

`go test ./...` runs the tests, most of them ported from Ghostty. Two more
checks need the pinned Ghostty source in `.local/ghostty` (see
[docs/port.md](docs/port.md)):

```sh
# Every test of the source is ported, or listed with the reason it is not.
go run ./internal/portcheck .local/ghostty

# Compare with the official library, built with the Zig that mise.toml pins.
mise install
mise exec -- zig build --build-file .local/ghostty/build.zig -Demit-lib-vt -Dapp-runtime=none -Doptimize=ReleaseFast --prefix "$PWD/.local/libghostty-vt"
(cd oracle && go test -count=1 ./...)
```

## Scope

- Control sequence parsing
- Screen, scrollback, and reflow
- Unicode width and grapheme handling
- Modes and replies to terminal queries
- Snapshots and formatting
- Search, selection, images, and input encoding

Opening terminals, drawing, sessions, and networking are out of scope.
