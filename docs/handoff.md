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

条件：宁波 wuyu-ngb-01（Xeon Platinum 8259CL），Go 1.27.5，`GOAMD64=v1`，`page.SlowChecks` 关；`bench_test.go` 的 22 项。改前（`9ebbd22`）改后两个测试二进制在同一个核上逐项交替，每项 12 轮（`-benchtime=1s`），8 项一组分在核 32–39 上同时跑；取中位数，Mann-Whitney U 检验。同一节点上有别的编译任务，交替抵消漂移，但绝对值和 terminal-rs 的 `docs/bench.md`（核 12–15）的 Go 数有出入，所以“与 Rust 的比值”按 bench.md 的 Go 数乘以这里的改后/改前换算。

| 基准 | 改前 | 改后 | 变化 | 分配次数 改前 → 改后 | Go/Rust 耗时比 改前 → 改后 |
| --- | --- | --- | --- | --- | --- |
| WriteASCII | 21.07 µs | 15.58 µs | -26.0% | 0 → 0 | 2.06 → 1.52 |
| WriteUTF8Wide | 45.85 µs | 43.59 µs | -4.9% | 0 → 0 | 1.53 → 1.45 |
| WriteSGRHeavy | 77.74 µs | 63.33 µs | -18.5% | 0 → 0 | 2.08 → 1.69 |
| RenderStateUpdatePartial | 400.4 ns | 370.7 ns | -7.4% | 0 → 0 | 1.49 → 1.38 |
| RenderRowCells/Cell | 51.24 µs | 27.58 µs | -46.2% | 644 → 115 | 2.50 → 1.35 |
| RenderRowCells/AppendCell | 36.36 µs | 15.79 µs | -56.6% | 0 → 0 | 1.57 → 0.68 |
| SnapshotEncodeDecode | 363.0 µs | 296.4 µs | -18.3% | 801 → 115 | 2.20 → 1.79 |
| WriteSmallChunks/15 | 41.35 ms | 37.86 ms | -8.4% | 0 → 0 | 1.64 → 1.51 |
| WriteSmallChunks/4096 | 32.64 ms | 29.38 ms | -10.0% | 0 → 0 | 1.50 → 1.35 |
| WriteScrollbackFull | 13.99 ms | 11.54 ms | -17.5% | 0 → 0 | 1.86 → 1.53 |
| WriteTUIRedraw/Whole | 2.66 ms | 2.33 ms | -12.3% | 0 → 0 | 1.44 → 1.26 |
| WriteTUIRedraw/15 | 3.50 ms | 3.14 ms | -10.3% | 0 → 0 | 1.42 → 1.28 |
| TUIFrame | 537.1 µs | 449.4 µs | -16.3% | 0 → 0 | 1.63 → 1.36 |
| SnapshotEncodeFull | 4.32 ms | 2.35 ms | -45.7% | 773 → 6（310 KB → 208 B） | 2.17 → 1.18 |
| SnapshotDecodeFull/Plain | 15.27 ms | 7.35 ms | -51.9% | 1931 → 1135 | 3.01 → 1.45 |
| SnapshotDecodeFull/CompressHistory | 26.67 ms | 15.31 ms | -42.6% | 1980 → 1184 | 2.15 → 1.24 |
| ReadCompressedScrollback/Snapshot | 10.54 ms | 6.75 ms | -35.9% | 773 → 6 | 1.77 → 1.13 |
| ReadCompressedScrollback/Text | 74.28 ms | 9.28 ms | -87.5% | 1,391,610 → 36 | 7.21 → 0.90 |
| ReadCompressedScrollback/SelectedText | 19.41 ms | 9.34 ms | -51.9% | 82 → 78 | 2.17 → 1.04 |
| CompressScrollback | 11.94 ms | 9.23 ms | -22.7% | 42 → 42 | 1.62 → 1.25 |
| SearchTyping | 289.6 ms | 154.3 ms | -46.7% | 202,024 → 201,823（93.2 → 86.7 MB） | 2.03 → 1.08 |
| SearchOutput | 578.8 µs | 201.5 µs | -65.2% | 66 → 65 | 2.25 → 0.78 |

22 项都变快，没有一项变慢。这一轮里 `WriteSmallChunks/4096` 的 p 是 0.078、`WriteASCII` 的改前偏高，两项另跑了 20 轮：-14.0% 和 -20.6%，p<0.001（`WriteUTF8Wide` -4.8%，p=0.008）。Go/Rust 耗时比的几何平均 1.99 → 1.25；三项（`AppendCell`、`ReadCompressedScrollback/Text`、`SearchOutput`）比 Rust 快。

改了什么（做法和理由见 port.md 的实现差异表和“SIMD”）：

- 根包 `Text`、`Row.Text` 直接读页里的格子；`RenderRow.Cell`、`AppendCell` 直接读原始格子，宽度查表，只在格子有样式或背景时才调用读样式的函数（调用本身就超出内联预算），ASCII 的单字符字符串取自一个常量串的切片，不分配。
- 快照编码：负载写 `*bytes.Buffer`（不经接口，不逃逸）；`page.Used` 从行首一遍读完一行，同时得出非空长度和所有格子的或；几个格子拼成一个 64 位字一次存；负载缓冲用 `sync.Pool` 留给下一份快照。
- 快照解码：4 字节和 8 字节一格的行，普通格子（无链接、码点低于 0x8000）直接拼出，样式引用按段一次加；小字段经读取器自带的 64 字节暂存区读（`readSmall`），不让调用方的小数组逃逸；页内存的读取零拷贝。
- 页的原始字节：小端机器整段拷贝字切片的内存（`unsafe.Slice`，页模型里唯一的 `unsafe`），大端逐字转换；LZ4 的散列表倍增复制清空、匹配长度 32 字节一比。
- `NodeIsValid` 不遍历链表。
- 纯文本格式化的直通路径跨过单个空格，行尾空格子 8 个一组数；查找的首字母候选 8 字节一看；坐标表按上一页长度预留。
- 写入：找控制码、找小于 0x10 的字节 8 字节一看；宽度只有 1、2，除法改移位；`sgr.Attribute` 去掉没人读的未知参数，放得进寄存器；打印批次的行结构就地填写，不按值返回。

编译选项和实验（同一份改后代码，逐项交替）：

- PGO（用 22 项各自的 CPU 剖析合并成的 profile 编，6 轮）：写入 7–14%、`RenderStateUpdatePartial` 16%、`RenderRowCells/Cell` 46%、`AppendCell` 22% 更快，`ReadCompressedScrollback/Text` 慢 3.4%，其余不显著。它多内联的是渲染的取色取样式、`appendRowText`、render 的 `buildRow`、SGR 的 `commitStyle`、`Style.WithAttribute`，没有去虚化。库不放 `default.pgo`（只对 main 包生效），由使用方（latch 的 `cmd/latch`）用自己的真实负载采。
- `GOAMD64=v3`（6 轮）：各项在 -1.8% 到 +1.5% 之间，16 项差异不显著。库不设它。
- `GOEXPERIMENT=simd`：见 port.md 的“SIMD”，没有保留。

试过、没有保留的：`store`（逐格写 ASCII）8 格一组展开，`WriteASCII` 快 1.3%，`WriteSGRHeavy` 慢 3.5%，`TUIFrame`、`WriteTUIRedraw` 慢约 2%。

到了 Go 的边界的地方：

- 逐格的类型转换循环（ASCII 写进格子、格子转线上格式）：Rust 自动向量化，Go 编译器不向量化；`simd/archsimd` 是实验包，只有 amd64 能把比较结果转成位图。
- 快照解码的时间约四分之一是新页的清零：Go 的 `make` 对回收来的大块内存总要清零，没有公开的不清零分配（`bytealg.MakeNoZero` 是运行时内部的）；Rust 的 `vec![0; n]` 走 `alloc_zeroed`，大块直接拿内核清好的页。
- 写入路径的差距分散在每段文字的固定开销上（`stream.Handler` 接口调用不能内联、每次打印的批次准备）：算法和 Rust 相同，没有单一热点，PGO 能收回一部分。
- `RenderRow.Cell` 返回字符串，非 ASCII 的格子必须分配；缓存会让并发的读者互相写。

还没做的，按收益排：

1. 查找每敲一个字都把整个回滚重新格式化一遍（剩余时间的大半）。按页缓存格式化后的文字和坐标（与关键词无关，按节点和序号失效）可以让逐字输入只剩匹配，但这是来源没有的结构，要设计失效条件。
2. 坐标表每个字节 16 B（`point.Coordinate` 是两个 int），格式化的写入量大半在它；改成紧凑类型牵涉全库。
3. 快照解码每页约 5 次分配是切片式页的结构（Rust 一页一块）。
4. WASM 比原生慢 4–5.5 倍（2026-12-06 在 M1 Max 上测），各项比例接近，没有发现只在 WASM 上慢的单项。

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
