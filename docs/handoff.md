# 交接（2026-12-06）

写给接手移植的 agent。项目规则见仓库根目录的 `AGENTS.md`，方案、顺序和所有已定的决定见 [port.md](port.md)。动手前先读这两份。本文件只记录当前进度和下一步；做完一项就更新这里，旧进度直接替换，不往后追加。

## 进度

| 层 | 状态 |
| --- | --- |
| 1–6 | 完成 |
| 7 render | 完成：`internal/render` |
| 7 snapshot | 完成：`internal/snapshot`（16 个文件全部移植，提交 `bbcb73e`、`d493be7`、`d5f6a17`） |
| 8 input（按键、鼠标编码） | 完成：`internal/input`，提交 `12f00ac` |
| 8 根包的输入接口 | 完成：`AppendKey`、`AppendMouse`、`Paste`、`Focus`，提交 `2291065` |
| 8 SelectionGesture | 完成：`internal/gesture`，提交 `c7f82f4` |
| 8 search | 完成：`internal/search`（含 `terminal/search/terminal.zig` 第 7 个快照历史测试，全仓 0 pending） |
| 根包公开接口 | 完成：写入、改尺寸、读屏幕/滚动条、事件/剪贴板/拖放、输入、选择与手势、搜索、增量渲染（含高亮、超链接、图片放置）、快照、Kitty 图片与动画帧推进、自定义字形；含 [example_test.go](../example_test.go)、[integration_test.go](../integration_test.go) 与 [bench_test.go](../bench_test.go) |
| `oracle/` 官方库比对 | 完成：通过 `mise.toml` 声明 `zig 0.17.0` 构建锁定提交 `libghostty-vt`，独立 Go 模块 `oracle/` 覆盖核心控制码、宽字符/Emoji、Resize 重排、PTY 回写、历史全文本、双向快照互解、按键/鼠标编码、Kitty 图片、选词/搜索、对抗畸形控制码、Vim/htop/流式 CLI 仿真会话以及 `FuzzOracleDifferential`（6s / 128k 次覆盖率引导模糊执行零差异） |

`terminal/search/Thread.zig` 与 `terminal/StringMap.zig` 在来源 `libghostty-vt` 构建中均不启用，已登记为 `excluded`。

## 复现官方库比对与性能基准

```sh
mise install
mise exec -- zig build --build-file .local/ghostty/build.zig -Demit-lib-vt -Dapp-runtime=none -Doptimize=ReleaseFast --prefix "$(pwd)/.local/libghostty-vt"
cd oracle && go test -count=1 -v ./...
# 可选长时间模糊比对：
cd oracle && go test -fuzz=FuzzOracleDifferential -fuzztime=60s ./...
# 可选性能基准测试（请在空闲机器上跑）：
go test -run=^$ -bench=. -benchmem -count=5 .
```

## 性能（2026-12-06）

条件：Apple M1 Max，Go 1.27.4，`page.SlowChecks` 关；终端按 latch 的选项建（`latchOptions`：回滚 16 MiB、延续 256 KiB），回滚先写满。改前改后两个测试二进制交替跑 4 轮、每轮 `-count 2`（n=8），benchstat p<0.05。WASM 一栏是 `GOOS=wasip1` 的测试二进制在 node 26 的 WASI 里跑，3 轮。

| 基准（latch 的用法） | 改前 | 改后 |
| --- | --- | --- |
| `SearchTyping`：满回滚里逐字输入 8 个字母，每个前缀一次完整查找 | 323 ms，分配 1.7 GiB | 136 ms，89 MiB |
| 同上，WASM | 1672 ms | 751 ms |
| `SearchOutput`：查找开着时写一行再追上 | 901 µs，4.9 MiB | 360 µs，26 KiB |
| `SnapshotDecodeFull/Plain`（120x40 满回滚，约 5 MB） | 7.49 ms，26.7 MiB，17.8k 次分配 | 6.95 ms，16.3 MiB，1.9k 次 |
| `SnapshotDecodeFull/CompressHistory` | 14.0 ms，29.0 MiB | 13.5 ms，18.5 MiB |
| `SnapshotEncodeFull` | 2.47 ms，16.6k 次分配 | 2.35 ms，773 次 |
| `WriteSmallChunks/15`（`seq` 输出按 15 字节写） | 72.2 MiB/s，198 ns/次 | 74.5 MiB/s，192 ns/次 |
| `WriteScrollbackFull`（彩色日志，4 KiB 一写） | 171 MiB/s | 178 MiB/s |
| `WriteTUIRedraw/Whole`（120x40 备用屏全屏重画） | 77.0 MiB/s | 78.5 MiB/s |
| `TUIFrame`（写一帧、`RenderState.Update`、读脏行每格） | 241 µs | 238 µs |

改了什么：搜索的滑动窗口复用格式化缓冲和坐标表、纯文本格式化的 ASCII 直通路径（见 port.md 的实现差异表）；快照解码跨页复用暂存缓冲和编号映射表，编解码每行的行头不再逃逸；`Screen.AssertIntegrity` 拆成可内联的判断，检查关闭时不再付调用。

还没做的，按收益排：

1. 查找每敲一个字都把整个回滚重新格式化一遍（剩余时间的约 70%）。按页缓存格式化后的文字和坐标（与关键词无关，按节点和序号失效）可以让逐字输入只剩匹配，但这是来源没有的结构，要设计失效条件。
2. 坐标表每个字节 16 B（`point.Coordinate` 是两个 int），格式化的写入量大半在它；改成紧凑类型牵涉全库。
3. 写入路径没有超过 15% 的单点：`seq` 每行的成本在打印批次准备（`batch.begin`、`printSlice` 的模式判断）和换行滚屏（满回滚时回收页要清零整页，来源相同）；TUI 重画在 SGR 解析和样式集合（`page.Set` 查找约 8%）。
4. `RenderRow.AppendCell` 逐格把内部样式转成公开 `Style`（每格约 8–12 ns）。按样式段给出的接口能省掉，但要 latch 改用；在共享的行上加缓存会让并发只读出现数据竞争，没做。
5. WASM 比原生慢 4–5.5 倍，各项比例接近，没有发现只在 WASM 上慢的单项。

复现：`go test -run '^$' -bench 'Search|Snapshot|Write|TUIFrame|Compress' -benchmem .`（基准在 `bench_test.go`，满回滚的那几项每次准备要几秒）。

## 做法

- 每个移植的测试上方写 `// zig: <src 下的路径>: <测试名>`。同名的测试只写一行；不移植的测试写进 `docs/port/skipped.tsv`，写明原因。
- 文件未移完、部分测试已先移植时写 `// zig-pending:`，移完再转 `// zig:` 并登记 `status.tsv`。
- 不为通过而改期望值。确认翻译忠实、实现结果却不同时，先查实现；确实是来源的缺陷，就登记到 port.md 的“疑似来源缺陷”。
- 来源按编译目标区分平台的地方，Go 改成选项。来源在所有平台都跑的测试，两种取值各跑一遍。参考 `internal/input/helpers_test.go` 的 `expectKeyAll`。
- 来源会崩溃的整数越界，Go 里改成夹紧，并登记差异、加用例。
- 每完成一个模块，在 `.local/` 临时副本上跑变异检查并清理副本（脚本里传 `stdin=subprocess.DEVNULL` 和 `timeout`）；提交前必跑 `go vet ./...`、`go test ./...`、`go run ./internal/portcheck .local/ghostty`。
- 不在用户的 Mac 上跑基准测试和长时间任务。`go test ./...` 几十秒，可以跑。
