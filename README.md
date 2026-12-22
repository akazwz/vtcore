# vtcore

A pure Go terminal core. It interprets terminal output and keeps the screen
state, scrollback, and modes, and can snapshot and restore them.

**Status:** Core `libghostty-vt` functionality is ported to pure Go with public
APIs for writing, resizing, reading the screen/scrollbar, incremental render
state, replies and events (including clipboard and drag-and-drop), key/mouse/
paste/focus input, selection and gestures, incremental search, binary snapshots
(one-shot and incremental), Kitty graphics, and custom glyphs.

Differential tests against the pinned official `libghostty-vt` live in the
separate `oracle/` module so the main module remains pure Go without cgo.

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
