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

## 性能（2026-12-10）

条件：宁波 wuyu-ngb-01（Xeon Platinum 8259CL），Go 1.27.5，`GOAMD64=v1`，`page.SlowChecks` 关；`bench_test.go` 的 22 项。改前（`9ebbd22`）改后两个测试二进制在同一个核上逐项交替，每项 12 轮（`-benchtime=1s`），8 项一组分在核 32–39 上同时跑；取中位数，Mann-Whitney U 检验。另一颗 CPU 的同一节点上有别的编译任务（1 分钟负载约 5），交替抵消漂移，但绝对值和 terminal-rs 的 `docs/bench.md`（核 12–15）的 Go 数相差 -2% 到 +18%，所以“与 Rust 的比值”按 bench.md 的 Go 数乘以这里的改后/改前换算。

| 基准 | 改前 | 改后 | 变化 | 分配次数 改前 → 改后 | Go/Rust 耗时比 改前 → 改后 |
| --- | --- | --- | --- | --- | --- |
| WriteASCII | 19.56 µs | 15.38 µs | -21.4% | 0 → 0 | 2.06 → 1.62 |
| WriteUTF8Wide | 45.84 µs | 43.39 µs | -5.3% | 0 → 0 | 1.53 → 1.45 |
| WriteSGRHeavy | 77.55 µs | 61.73 µs | -20.4% | 0 → 0 | 2.08 → 1.66 |
| RenderStateUpdatePartial | 401.3 ns | 370.0 ns | -7.8% | 0 → 0 | 1.49 → 1.37 |
| RenderRowCells/Cell | 51.22 µs | 30.63 µs | -40.2% | 644 → 115 | 2.50 → 1.50 |
| RenderRowCells/AppendCell | 36.34 µs | 20.39 µs | -43.9% | 0 → 0 | 1.57 → 0.88 |
| SnapshotEncodeDecode | 361.3 µs | 342.1 µs | -5.3% | 801 → 468 | 2.20 → 2.08 |
| WriteSmallChunks/15 | 41.02 ms | 37.57 ms | -8.4% | 0 → 0 | 1.64 → 1.51 |
| WriteSmallChunks/4096 | 32.40 ms | 29.26 ms | -9.7% | 0 → 0 | 1.50 → 1.35 |
| WriteScrollbackFull | 13.94 ms | 11.55 ms | -17.2% | 0 → 0 | 1.86 → 1.54 |
| WriteTUIRedraw/Whole | 2.66 ms | 2.33 ms | -12.3% | 0 → 0 | 1.44 → 1.26 |
| WriteTUIRedraw/15 | 3.49 ms | 3.14 ms | -9.8% | 0 → 0 | 1.42 → 1.28 |
| TUIFrame | 537.6 µs | 452.0 µs | -15.9% | 0 → 0 | 1.63 → 1.37 |
| SnapshotEncodeFull | 4.21 ms | 4.00 ms | -5.0% | 773 → 66 | 2.17 → 2.07 |
| SnapshotDecodeFull/Plain | 15.35 ms | 7.59 ms | -50.5% | 1931 → 1847 | 3.01 → 1.49 |
| SnapshotDecodeFull/CompressHistory | 26.69 ms | 17.24 ms | -35.4% | 1980 → 1896 | 2.15 → 1.39 |
| ReadCompressedScrollback/Snapshot | 10.52 ms | 9.36 ms | -11.1% | 773 → 66 | 1.77 → 1.57 |
| ReadCompressedScrollback/Text | 74.87 ms | 10.55 ms | -85.9% | 1,391,610 → 36 | 7.21 → 1.02 |
| ReadCompressedScrollback/SelectedText | 19.56 ms | 11.04 ms | -43.6% | 82 → 79 | 2.17 → 1.22 |
| CompressScrollback | 11.99 ms | 10.46 ms | -12.7% | 42 → 43（GC 时机；关掉 GC 两边都是 41） | 1.62 → 1.41 |
| SearchTyping | 289.1 ms | 153.0 ms | -47.1% | 202,024 → 201,823（93.2 → 86.7 MB） | 2.03 → 1.08 |
| SearchOutput | 575.4 µs | 200.6 µs | -65.1% | 66 → 65 | 2.25 → 0.79 |

22 项全部变快（p<0.02）。Go/Rust 耗时比的几何平均 1.99 → 1.37。

改了什么（做法和理由见 port.md 的实现差异表和“SIMD”）：

- 根包 `Text`、`Row.Text` 直接读页里的格子；`RenderRow.Cell`、`AppendCell` 直接读原始格子，样式只在有编号时读，ASCII 的单字符字符串取自一个常量串的切片，不分配。
- 快照：负载编码写 `*bytes.Buffer`（不经接口，不逃逸），网格整行追加；解码 4 字节一格的行 8 格一组，样式引用按段一次加；页内存的读取零拷贝。
- 页的原始字节整段读写、无边界检查；LZ4 的散列表倍增复制清空、匹配长度 32 字节一比。
- `NodeIsValid` 不遍历链表。
- 纯文本格式化的直通路径跨过单个空格，行尾空格子 8 个一组数；查找的首字母候选 8 字节一看；坐标表按上一页长度预留。
- 写入：找控制码、找小于 0x10 的字节 8 字节一看；宽度只有 1、2，除法改移位；`sgr.Attribute` 去掉没人读的未知参数，放得进寄存器；打印批次的行结构就地填写，不按值返回。

`GOAMD64=v3`（同一份改后代码，6 轮交替）：各项在 -1.8% 到 +1.5% 之间，16 项差异不显著，其余 6 项的差别也在噪声量级。库不设它，由使用方决定。

还没做的，按收益排：

1. 查找每敲一个字都把整个回滚重新格式化一遍（剩余时间的大半）。按页缓存格式化后的文字和坐标（与关键词无关，按节点和序号失效）可以让逐字输入只剩匹配，但这是来源没有的结构，要设计失效条件。
2. 坐标表每个字节 16 B（`point.Coordinate` 是两个 int），格式化的写入量大半在它；改成紧凑类型牵涉全库。
3. 快照编码（Go/Rust 2.07）：时间在逐行扫描格子的宽度、样式位和逐格写线上格式；解码每页约 5 次分配是切片式页的结构（Rust 一页一块）。
4. 写入路径：满回滚时回收页要清零整页（来源相同，Rust 试过去掉又退回）；SGR 解析、`newBatch` 的模式判断每次打印都做一次。
5. WASM 比原生慢 4–5.5 倍（2026-12-06 在 M1 Max 上测），各项比例接近，没有发现只在 WASM 上慢的单项。

复现：`go test -run '^$' -bench . -benchmem .`（满回滚的那几项每次准备要几秒）。

## 只读访问不解压回滚（2026-12-09）

以前快照编码、格式化（全选复制、`Text`）、`Rows`、按提示符滚动、选词选行这些只读的路径用 `Node.Page()`，一读就把整个回滚永久解压。latch 只在终端有输出后才重新压缩，十个满回滚的终端压缩后 8 MB，重连一次（每个终端编码一份快照）又回到约 158 MB。现在只有要改页面的路径才解压，只读的地方读一份副本（`PagePreservingState`、`Pin.ReadRow`/`ReadCell`/`ReadCells`），副本在列表的两页内存里轮流复用，读完由 GC 回收。见 port.md 的“页压缩”和差异表。

`BenchmarkReadCompressedScrollback`：120x40、16 MiB 满回滚，先压缩，每次读之前不计时地重新压缩。条件：Apple M1 Max，Go 1.27.5，改前改后两个测试二进制交替跑 2 轮，每组 10 次读、`-count 2`（n=4）。

| 读一次压缩的回滚 | 改前 | 改后 |
| --- | --- | --- |
| 快照编码 | 7.2–7.3 ms，分配 16.4 MB，读完常驻 15.9 MiB | 6.7–6.9 ms，0.4 MB，0.38 MiB（只剩活动区） |
| 全选取文本 | 10.7–10.8 ms，24.2 MB | 10.0–10.1 ms，8.6 MB |
| `Text(All)` | 32.8–33.1 ms，33.7 MB | 34.3–34.7 ms，18.3 MB |
| `SnapshotEncodeFull`（没压缩的回滚） | 2.37–2.41 ms | 2.38–2.41 ms |

`Text(All)` 慢约 5%：根包的 `Row` 只有 pin，每行的 `Wrapped`、`Cells` 各查一次读缓存（命中要取弱引用），`Cells` 每格还要看副本有没有被换掉（`ReadGeneration`）。每格都重新取页时是 54 ms。

## 做法

- 每个移植的测试上方写 `// zig: <src 下的路径>: <测试名>`。同名的测试只写一行；不移植的测试写进 `docs/port/skipped.tsv`，写明原因。
- 文件未移完、部分测试已先移植时写 `// zig-pending:`，移完再转 `// zig:` 并登记 `status.tsv`。
- 不为通过而改期望值。确认翻译忠实、实现结果却不同时，先查实现；确实是来源的缺陷，就登记到 port.md 的“疑似来源缺陷”。
- 来源按编译目标区分平台的地方，Go 改成选项。来源在所有平台都跑的测试，两种取值各跑一遍。参考 `internal/input/helpers_test.go` 的 `expectKeyAll`。
- 来源会崩溃的整数越界，Go 里改成夹紧，并登记差异、加用例。
- 每完成一个模块，在 `.local/` 临时副本上跑变异检查并清理副本（脚本里传 `stdin=subprocess.DEVNULL` 和 `timeout`）；提交前必跑 `go vet ./...`、`go test ./...`、`go run ./internal/portcheck .local/ghostty`。
- 不在用户的 Mac 上跑基准测试和长时间任务。`go test ./...` 几十秒，可以跑。
