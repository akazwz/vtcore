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
| 来源版本 | Ghostty `5d1dc626`（2026-12-15，libghostty-vt 1.1.1），从 `b1341f00` 升级于 2026-12-16。比上一版多：win32-input-mode 的按键编码、XTQMODKEYS 和 DECRQSS `>4m`、DECDSR 的回答（没有的硬件也回答）；分块传的图片先按存储上限拒绝；三击选整行（带缩进）；点击移动光标时宽字符算一次；命令运行中清屏不把屏幕推进回滚 |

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

正式测量在哪台机器、怎么串行，见 AGENTS.md 验收第 5 条（amd64、arm64 各有固定的测量机器）。

## 性能（2026-12-10）

条件：amd64 Linux 机器（Xeon Platinum 8259CL），Go 1.27.5，`GOAMD64=v1`，`page.SlowChecks` 关；`bench_test.go` 的 22 项。改前（`9ebbd22`）改后两个测试二进制在同一个核上逐项交替，每项 12 轮（`-benchtime=1s`），8 项一组分在核 32–39 上同时跑；取中位数，Mann-Whitney U 检验。同一节点上有别的编译任务，交替抵消漂移，但绝对值和 terminal-rs 的 `docs/bench.md`（核 12–15）的 Go 数有出入，所以“与 Rust 的比值”按 bench.md 的 Go 数乘以这里的改后/改前换算。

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

- PGO（用 22 项各自的 CPU 剖析合并成的 profile 编，6 轮）：写入 7–14%、`RenderStateUpdatePartial` 16%、`RenderRowCells/Cell` 46%、`AppendCell` 22% 更快，`ReadCompressedScrollback/Text` 慢 3.4%，其余不显著。它多内联的是渲染的取色取样式、`appendRowText`、render 的 `buildRow`、SGR 的 `commitStyle`、`Style.WithAttribute`，没有去虚化。库不放 `default.pgo`（只对 main 包生效），由使用方用自己的真实负载采。
- `GOAMD64=v3`（6 轮）：各项在 -1.8% 到 +1.5% 之间，16 项差异不显著。库不设它。
- `GOEXPERIMENT=simd`：按函数、按架构实测，只留下 arm64 的 `Widen`、arm64 和 amd64 的 `Low32`，见下一节和 port.md 的“SIMD”。

试过、没有保留的：`store`（逐格写 ASCII）8 格一组展开，`WriteASCII` 快 1.3%，`WriteSGRHeavy` 慢 3.5%，`TUIFrame`、`WriteTUIRedraw` 慢约 2%。

到了 Go 的边界的地方：

- 逐格的类型转换循环（ASCII 写进格子、格子转线上格式）：Rust 自动向量化，Go 编译器不向量化。开了实验的构建里 `simd/archsimd` 能写（arm64 的 `Widen`、两个架构的 `Low32`），默认构建只能用一次 8 字节的写法；会提前退出的扫描用 archsimd 也没有赢，见 port.md 的“SIMD”。
- 快照解码的时间约四分之一是新页的清零：Go 的 `make` 对回收来的大块内存总要清零，没有公开的不清零分配（`bytealg.MakeNoZero` 是运行时内部的）；Rust 的 `vec![0; n]` 走 `alloc_zeroed`，大块直接拿内核清好的页。
- 写入路径的差距分散在每段文字的固定开销上（`stream.Handler` 接口调用不能内联、每次打印的批次准备）：算法和 Rust 相同，没有单一热点，PGO 能收回一部分。
- `RenderRow.Cell` 返回字符串，非 ASCII 的格子必须分配；缓存会让并发的读者互相写。

还没做的，按收益排：

1. 查找每敲一个字都把整个回滚重新格式化一遍（剩余时间的大半）。按页缓存格式化后的文字和坐标（与关键词无关，按节点和序号失效）可以让逐字输入只剩匹配，但这是来源没有的结构，要设计失效条件。
2. 坐标表每个字节 16 B（`point.Coordinate` 是两个 int），格式化的写入量大半在它；改成紧凑类型牵涉全库。
3. 快照解码每页约 5 次分配是切片式页的结构（Rust 一页一块）。
4. WASM 比原生慢 4–5.5 倍（2026-12-06 在 M1 Max 上测），各项比例接近，没有发现只在 WASM 上慢的单项。

复现：`go test -run '^$' -bench . -benchmem .`（满回滚的那几项每次准备要几秒）。

## 性能第二轮：UTF-8 解码与 SIMD（2026-12-10）

条件：改前是 `922c70b`，改后是这一批；“simd 构建”是同一份改后代码加 `GOEXPERIMENT=simd`。Mac（Apple 芯片，单核串行）和amd64（Xeon Platinum 8259CL，核 32–39，`GOAMD64=v1`）各自把几个测试二进制逐项交替跑 12 轮（`-benchtime=1s`），取中位数，Mann-Whitney U 检验，p<0.05 算显著。Go/Rust 是amd64 上同轮交替跑的 terminal-rs 的 vt 测得的耗时比。Mac 一列的 `stream.decode` 是拆成两个函数之前的版本，拆分只动了这一个函数，在三个平台上另测过（见下）。

| 基准 | Mac 改前 | Mac 改后 | 变化 | simd 构建 | amd64 改前 | amd64 改后 | 变化 | simd 构建 | Go/Rust（默认 / simd） |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| WriteASCII | 7.00 µs | 4.92 µs | -29.67% | -33.27% | 15.55 µs | 10.11 µs | -35.03% | -38.38% | 1.11 / 1.05 |
| WriteUTF8Wide | 22.53 µs | 19.50 µs | -13.44% | -13.87% | 43.41 µs | 38.37 µs | -11.61% | -9.98% | 1.40 / 1.42 |
| WriteSGRHeavy | 28.02 µs | 20.90 µs | -25.39% | -25.23% | 62.64 µs | 42.20 µs | -32.64% | -31.91% | 1.25 / 1.26 |
| RenderStateUpdatePartial | 157.7 ns | 132.9 ns | -15.76% | -16.55% | 370.1 ns | 315.4 ns | -14.79% | -15.95% | 1.30 / 1.28 |
| RenderRowCells/Cell | 12.01 µs | 12.08 µs | +0.58% | +0.68% | 27.63 µs | 27.61 µs | -0.05%（不显著） | +26.70% | 1.50 / 1.90 |
| RenderRowCells/AppendCell | 8.57 µs | 8.58 µs | +0.16%（不显著） | +0.04%（不显著） | 15.81 µs | 15.80 µs | -0.09%（不显著） | +15.73% | 0.81 / 0.94 |
| SnapshotEncodeDecode | 182.77 µs | 187.51 µs | +2.59% | +3.52% | 302.56 µs | 298.40 µs | -1.37%（不显著） | -2.23%（不显著） | 0.81 / 0.81 |
| WriteSmallChunks/15 | 13.24 ms | 8.81 ms | -33.44% | -33.87% | 39.25 ms | 28.01 ms | -28.65% | -27.45% | 1.06 / 1.07 |
| WriteSmallChunks/4096 | 9.28 ms | 6.16 ms | -33.66% | -34.43% | 29.15 ms | 20.02 ms | -31.31% | -29.87% | 1.02 / 1.04 |
| WriteScrollbackFull | 4.70 ms | 3.73 ms | -20.65% | -23.05% | 11.61 ms | 8.91 ms | -23.23% | -23.40% | 1.16 / 1.16 |
| WriteTUIRedraw/Whole | 1.10 ms | 952.25 µs | -13.26% | -13.08% | 2.33 ms | 1.97 ms | -15.26% | -14.84% | 1.15 / 1.16 |
| WriteTUIRedraw/15 | 1.48 ms | 1.30 ms | -12.35% | -13.06% | 3.13 ms | 2.68 ms | -14.27% | -1.58% | 1.16 / 1.34 |
| TUIFrame | 202.20 µs | 183.79 µs | -9.10% | -9.03% | 449.04 µs | 405.17 µs | -9.77% | -9.64% | 1.33 / 1.33 |
| SnapshotEncodeFull | 1.50 ms | 1.50 ms | +0.39% | -4.98% | 2.49 ms | 2.62 ms | +5.14%（不显著） | -6.75%（不显著） | 1.07 / 0.95 |
| SnapshotDecodeFull/Plain | 2.84 ms | 2.86 ms | +0.75% | +0.75% | 7.73 ms | 8.22 ms | +6.32%（不显著） | +4.43%（不显著） | 1.32 / 1.29 |
| SnapshotDecodeFull/CompressHistory | 7.61 ms | 7.61 ms | +0.03%（不显著） | +0.45% | 16.14 ms | 16.34 ms | +1.26%（不显著） | -3.86%（不显著） | 1.37 / 1.30 |
| ReadCompressedScrollback/Snapshot | 3.58 ms | 3.59 ms | +0.25% | -1.83% | 6.73 ms | 6.73 ms | -0.09%（不显著） | -3.66% | 1.18 / 1.13 |
| ReadCompressedScrollback/Text | 4.36 ms | 4.36 ms | +0.01%（不显著） | +0.21%（不显著） | 9.43 ms | 9.27 ms | -1.68%（不显著） | +0.60%（不显著） | 0.98 / 1.00 |
| ReadCompressedScrollback/SelectedText | 4.23 ms | 4.23 ms | +0.02%（不显著） | -0.13%（不显著） | 10.03 ms | 10.06 ms | +0.35%（不显著） | +0.49%（不显著） | 1.21 / 1.21 |
| CompressScrollback | 4.67 ms | 4.68 ms | +0.17%（不显著） | +0.18%（不显著） | 9.11 ms | 9.17 ms | +0.68%（不显著） | +1.51%（不显著） | 1.23 / 1.24 |
| SearchTyping | 65.09 ms | 65.87 ms | +1.21% | +0.81%（不显著） | 160.87 ms | 158.89 ms | -1.24%（不显著） | -0.87%（不显著） | 1.15 / 1.16 |
| SearchOutput | 106.36 µs | 105.97 µs | -0.37%（不显著） | -0.28%（不显著） | 202.21 µs | 202.75 µs | +0.27%（不显著） | +0.37%（不显著） | 0.83 / 0.83 |

Go/Rust 耗时比的几何平均：改前 1.27，改后 1.14（默认构建），1.16（simd 构建）；`AppendCell`、`SnapshotEncodeDecode`、`ReadCompressedScrollback/Text`、`SearchOutput` 比 Rust 快。

改了什么：

- UTF-8 解码（`stream.decode`）：ASCII 一次 8 字节展宽；完整的 2 字节序列和第二字节不受限的 3 字节序列（E0、ED 之外）直接拼出码点，和 Rust 的写法相同。`WriteUTF8Wide` 在 Mac 上 -13.4%，amd64 -11.6%，wasm -9.2%。非 ASCII 的循环放在单独的 `decodeText` 里，所有文字都要经过的 `decode` 只剩找 ESC 和 `isASCII`：不拆时 wasm 上 `WriteSGRHeavy` +0.9%、`WriteScrollbackFull` +1.6%（对 c690d75，24 轮，p<0.05），拆开后都不显著。
- SIMD：只在实测更快的地方用（arm64 的 `Widen`、arm64 和 amd64 的 `Low32`），试过的其他写法和数字见 port.md 的“SIMD”。查找改回 c690d75 的写法。

没有修掉的显著差异，都是机器码不变的项（逐函数比对过汇编，默认构建里只有 `stream.decode` 不同）：

- Mac 上 `SnapshotEncodeDecode` +2.6%（下一节的复用页解决了）、`SearchTyping` +1.2%、`SnapshotDecodeFull/Plain` +0.75%、`SnapshotEncodeFull` +0.4%、`ReadCompressedScrollback/Snapshot` +0.25%：上一批 c690d75 同一轮里是 +2.0%、+1.0%、+0.75%、+0.55%、+0.17%，而这些路径的代码在 c690d75 和这一批里都没变。`SnapshotEncodeDecode` 查过（已证实）：时间约 97% 在运行时（GC、madvise、调度），vtcore 自己的函数约 2.5%、两边相同，每次操作的分配完全相同（911 KB、121 次）；堆停在 4 MB 的下限，每两次操作就 GC 一次，c690d75 在同样 20000 次里多 GC 79 次（+0.9%）；`GOGC=400` 时差距降到 0.4%，在噪声内；amd64 上没有差别。推断是 GC 和 madvise 的节奏随二进制布局变化，不是代码变慢；让它少分配（下一批：解码快照时回收旧屏幕的页）才是机制上的解法。
- Mac 上 `RenderRowCells/Cell` +0.58%（c690d75 是 0.00%），在拆分 `decode` 之后的一轮里是 -0.11%（不显著）；`WriteSmallChunks/15`、`/4096` 和 c690d75 直接比慢 1.4%、1.8%（两轮都如此；对 922c70b 是 -33%、-34%）。这两项走到的代码只有 `decode` 不同，而它的 ASCII 路径（`seq` 输出全是 ASCII）和 c690d75 的指令几乎一样（多存一个寄存器），推断是布局。
- amd64 上和 c690d75 直接比，`WriteASCII` +5.5%、`WriteScrollbackFull` +2.9%、`WriteSmallChunks/15` +0.9%（24 轮，p<0.005；对 922c70b 仍是 -35%、-23%、-29%）。剖析（固定 40 万次）多出的时间在 `printNarrow`（420 → 630 ms），`CursorMarkDirty`、`Printable` 也各多一点，这些函数的机器码一字不差，只是 `decode` 变大让 `printNarrow` 的起点从 64 字节内偏移 32 挪到了 0（已证实）。Mac 上同样的比较是 +0.17%（不显著），wasm 上是 +0.15%（不显著）。推断是 Cascade Lake 对代码对齐敏感（Skylake 系的 JCC 微码缓解让跨 32 字节边界的跳转不进 uop 缓存），Go 的编译器不做这类对齐，库里没有可靠的办法控制。

## 性能第三轮：复用页、查表、少调用（2026-12-10）

条件同上一节（改前 `922c70b`，12 轮交替）；改后是这一批。WebAssembly（amd64 机器上的 node）对上一批 `9972b36` 比。

| 基准 | Mac 改前 | Mac 改后 | 变化 | simd 构建 | amd64 改前 | amd64 改后 | 变化 | simd 构建 | Go/Rust（默认 / simd） |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| WriteASCII | 7.00 µs | 4.91 µs | -29.90% | -33.38% | 15.57 µs | 10.12 µs | -35.05% | -38.16% | 1.11 / 1.06 |
| WriteUTF8Wide | 22.44 µs | 17.00 µs | -24.25% | -24.46% | 43.47 µs | 34.36 µs | -20.95% | -20.63% | 1.25 / 1.25 |
| WriteSGRHeavy | 27.92 µs | 20.87 µs | -25.25% | -25.15% | 62.75 µs | 41.84 µs | -33.33% | -31.64% | 1.24 / 1.27 |
| RenderStateUpdatePartial | 157.2 ns | 126.3 ns | -19.68% | -20.99% | 369.7 ns | 293.4 ns | -20.64% | -22.48% | 1.21 / 1.18 |
| RenderRowCells/Cell | 12.02 µs | 11.67 µs | -2.88% | -2.51% | 27.59 µs | 26.72 µs | -3.19% | +24.23% | 1.45 / 1.86 |
| RenderRowCells/AppendCell | 8.54 µs | 8.57 µs | +0.39% | +1.08% | 15.80 µs | 15.77 µs | -0.16% | +15.98% | 0.80 / 0.93 |
| SnapshotEncodeDecode | 186.09 µs | 137.14 µs | -26.30% | -26.49% | 298.32 µs | 239.31 µs | -19.78% | -21.02% | 0.66 / 0.65 |
| WriteSmallChunks/15 | 13.27 ms | 8.82 ms | -33.58% | -34.82% | 38.70 ms | 27.40 ms | -29.18% | -27.55% | 1.03 / 1.05 |
| WriteSmallChunks/4096 | 9.31 ms | 6.14 ms | -34.05% | -34.35% | 29.60 ms | 19.47 ms | -34.20% | -31.05% | 0.97 / 1.02 |
| WriteScrollbackFull | 4.70 ms | 3.71 ms | -21.16% | -23.70% | 11.57 ms | 8.81 ms | -23.86% | -24.12% | 1.15 / 1.14 |
| WriteTUIRedraw/Whole | 1.10 ms | 944.93 µs | -13.90% | -13.33% | 2.32 ms | 1.98 ms | -15.01% | -15.08% | 1.16 / 1.15 |
| WriteTUIRedraw/15 | 1.48 ms | 1.30 ms | -12.19% | -12.38% | 3.12 ms | 2.69 ms | -14.04% | -1.78% | 1.17 / 1.33 |
| TUIFrame | 201.40 µs | 183.27 µs | -9.00% | -8.80% | 449.29 µs | 404.42 µs | -9.99% | -9.67% | 1.33 / 1.33 |
| SnapshotEncodeFull | 1.50 ms | 1.50 ms | -0.32%（不显著） | -5.11% | 2.53 ms | 2.60 ms | +2.58%（不显著） | -8.65%（不显著） | 1.08 / 0.96 |
| SnapshotDecodeFull/Plain | 2.85 ms | 2.84 ms | -0.46%（不显著） | -0.58% | 7.69 ms | 7.47 ms | -2.83% | -3.09%（不显著） | 1.21 / 1.20 |
| SnapshotDecodeFull/CompressHistory | 7.59 ms | 7.59 ms | -0.00%（不显著） | -0.05%（不显著） | 15.87 ms | 16.31 ms | +2.79% | +2.28%（不显著） | 1.39 / 1.38 |
| ReadCompressedScrollback/Snapshot | 3.60 ms | 3.60 ms | +0.04%（不显著） | -1.98% | 6.78 ms | 6.73 ms | -0.78%（不显著） | -4.94% | 1.19 / 1.14 |
| ReadCompressedScrollback/Text | 4.36 ms | 4.34 ms | -0.54% | -0.45% | 9.43 ms | 9.35 ms | -0.85%（不显著） | -0.30%（不显著） | 0.98 / 0.99 |
| ReadCompressedScrollback/SelectedText | 4.20 ms | 4.22 ms | +0.34%（不显著） | -0.03%（不显著） | 9.84 ms | 9.85 ms | +0.12%（不显著） | +0.52%（不显著） | 1.19 / 1.19 |
| CompressScrollback | 4.67 ms | 4.67 ms | +0.03%（不显著） | -0.03%（不显著） | 9.21 ms | 9.27 ms | +0.61%（不显著） | -1.42%（不显著） | 1.26 / 1.24 |
| SearchTyping | 65.40 ms | 65.28 ms | -0.18%（不显著） | +0.34%（不显著） | 156.44 ms | 156.89 ms | +0.29%（不显著） | +0.46%（不显著） | 1.15 / 1.15 |
| SearchOutput | 106.20 µs | 105.81 µs | -0.37% | -0.59% | 202.25 µs | 203.86 µs | +0.80%（不显著） | +0.03%（不显著） | 0.84 / 0.83 |

Go/Rust 耗时比的几何平均 1.11（默认构建）、1.13（simd 构建）；比 Rust 快的 5 项：`AppendCell`、`SnapshotEncodeDecode`、`WriteSmallChunks/4096`、`ReadCompressedScrollback/Text`、`SearchOutput`。wasm 对上一批：`WriteUTF8Wide` -16.1%、`SnapshotEncodeDecode` -19.6%、`RenderRowCells/Cell` -6.4%、`RenderStateUpdatePartial` -1.9%、`AppendCell` -0.9%，没有显著变慢的项。

改了什么：

- 解码快照时，新建终端带的屏幕被快照里的屏幕替换，它的页交给页表构建器复用（`pagelist.Builder.Reuse`），不再成为垃圾、再重新分配：`SnapshotEncodeDecode` Mac -26%、amd64 -20%、wasm -20%。上一节里 Mac 上 +2.6% 的那一项（GC 节奏）就此解决。
- Unicode 属性表补到 2 的幂（stage2 32768、stage3 32 项，生成器 `pad`），查表用掩码代替边界检查。
- 渲染状态更新时 8 行一组先求或再判断是否都干净（`groupRowsClean`）：`RenderStateUpdatePartial` -5%。
- 写入混合样式的行时，样式没变就不调用 `swapStyle`（本机单测 `WriteUTF8Wide` 21.1 → 18.7 µs）。和上一条合起来，`WriteUTF8Wide` 对上一批 Mac -12.6%、amd64 -10.5%。
- `RenderRow.Cell` 对 BMP 内的单个字符从一张只读的 192 KiB 表里切出字符串，不分配（第一次用到时才建表）：这一批里只有它碰 `RenderRowCells/Cell`，-3%。

测试和变异：`TestBuilderReusesTheMemoryOfAList`、`TestTablesArePowersOfTwo`、`TestCellTextIsTheCodepoints`；变异 7 个抓到 6 个，`reuse unpooled`（复用不是来自池的页）是等价变异：Go 版的页由几块切片组成，`Recycle` 按需重新分配，什么页都能按任何容量回收，这个检查只决定留不留非标准大小的页。

没有修掉的显著差异：

- amd64 上 `SnapshotDecodeFull/CompressHistory` +2.8%（8 核同时跑时 24 轮是 +6.8%，p<0.001）。已证实是复用页造成的：只关掉复用、其余相同的一份，单核交替时和上一批一样。已证实只在 `GOGC=100`、`-benchtime 1s`（约 70 次）时出现：同一核上跑 800 次时只差 +0.3%，`GOGC=400` 时复用反而快约 1%；Mac 上 0.00%，wasm 上 -0.96%。推断是复用改变了短跑里堆增长和 GC 的时机（关掉复用时这一项在 13.6 和 14.0 ms 两档之间跳，开着时总在 14.0），不是解码变慢。
- Mac 上 `AppendCell` +0.39%（simd 构建 +1.08%）：它的指令和上一批逐条相同，只有全局变量的偏移不同；amd64 上 -0.16%，wasm 上 -0.9%。推断是布局。

## 性能第四轮：读格子、PGO、CSI（2026-12-10）

条件：amd64 在 Linux 机器（核 32–39），arm64 在 M1 Pro（Apple M1 Pro，单核串行）；改前改后逐项交替 12 轮，Mann-Whitney。

- **`RenderRow.Cell` 写进返回值本身**（具名返回值）。原来先在局部变量里建一个 80 字节的 `Cell`，清零，最后整块拷进返回槽；返回槽本身也要清零。`RenderRowCells/Cell` amd64 -50%、M1 Pro -43%。
- **`Style.set` 按字段写进目标**，取代返回 `Style` 再拷贝。`Style` 有 24 个字段，超过寄存器 ABI 的 9 个整数寄存器，`styleOf` 经内存返回、逐字节写；紧接着的拷贝用 16 字节的 `movups` 读，写入缓冲转发不了，要等写入落到缓存：amd64 上 `fillStyle` 四分之三的采样在三条 `movups` 上。`TUIFrame` amd64 -11%（Go/Rust 1.29 → 约 1.15）、M1 Pro -1.4%（M1 上这类转发失败代价小）；`AppendCell` amd64 -6.7%、M1 Pro -0.9%。
- 其余基准在噪声内。amd64 simd 构建的 `RenderStateUpdatePartial` +2.3% 是布局：它走的函数两份机器码逐字相同（只有它不调用的 `RenderState.Cursor` 变了），M1 Pro 上两种构建都 -1%。
- **`plainASCII` 不内联**，见 `docs/port.md` 的“按 profile 编译（PGO）与内联”（提交 `6b275a5`）。
- **CSI 的入口和参数一次处理完**（`Parser.StartCSIParams`）：`WriteSGRHeavy` amd64 -3.6%、M1 Pro -3.7%，`WriteScrollbackFull` -2.5%、-3.8%。
- 还比 Rust 慢的三项（SGR、UTF8Wide、TUIFrame）按指令种类归因、哪些算 Go 编译器的上限，见 `docs/port.md` 的“还比 Rust 慢的写入项”；各项的最终比值见同文件的“最终比值”。
- **最终比值**（`03bb6d3`，12 轮交替）：Go/Rust 几何平均 M1 Pro 1.20、amd64 1.07、wasm 2.99；表、每项还大于 1 的原因和上限清单在 `docs/port.md` 的“最终比值”。M1 Pro 上有六项比 amd64 差得多（`AppendCell`、`Cell`、两项快照编码、`ReadCompressedScrollback/Snapshot`、`TUIFrame`），没有剖析，是下一步要查的。

## 性能第五轮：LZ4 压缩（2026-12-10）

改前是 `8849a58`。`CompressScrollback`（把满回滚逐页压缩）和 `SnapshotDecodeFull/CompressHistory`（解码快照时压缩历史）的时间大半在 `lz4.Compress`。两边的算法相同、输出逐字节相同（terminal-rs 的 lz4 是从这里移过去的），差别在写法。

找到的机制（amd64 perf，同样 300 次 `CompressScrollback`）：一次压缩 16 MB 页数据有 17.4 万个序列，字面量合计只有 2.8 万字节，匹配平均 92 字节，68% 短于 32 字节。所以时间花在每个序列的固定开销上，不在逐字节比较上。Go 每个序列调用三个函数（`matchBegin`、`matchEnd`、`encoder.sequence`），Go 的调用约定没有被调用者保存的寄存器，循环里活着的变量在每次调用前后存取栈，`encoder.op` 每写一个字节都回写内存；Rust 全部内联在一个循环里。改前 Go 的 lz4 样本是 Rust 的 1.49 倍（6909 对 4640）。只去掉 `matchEnd` 的边界检查不显著（另一个 agent 试过，8 轮 +2.8%、+1.1%），也是这个原因。

改了什么：

- `Compress` 的输出用局部变量写，不经 `encoder`；字面量少于 15 的序列（几乎全部）当场写 token、字面量、偏移和长度的扩展字节，只有字面量多的才调用 `encoder.sequence`。
- 匹配向前延伸时先在循环里比较 minMatch 之后的第一个字（多数匹配在这里结束），只有更长的才调用 `matchEnd`。
- 往回延伸只在前一个字节相等时才调用 `matchBegin`（17.4 万个序列里一共只往回延伸了 59 字节）。Rust 在这里每个序列都跑一遍准备代码，占它压缩时间的 19%。
- simd 构建的 amd64 上，`matchEnd` 把长匹配交给 `vec.CommonPrefix`：一次比较 32 字节（VPCMPEQB 加 VPMOVMSKB），返回前 VZEROUPPER。arm64 和 wasm 不用（port.md 的“SIMD”）。
- 新测试 `TestCompressIsTheReference`：按包文档的算法逐字节写一个参照压缩器，对几百个像页面的输入（空格子长串、重复的格子、远近不同的复制、超过 64 KiB 的距离）比对块逐字节相同，输出小一个字节时报 `ErrOutputTooSmall`。改前改后的代码都和它一致。

页的微基准（真实页数据 16 MB，amd64核 2，4 轮，噪声 0.2% 以内）：改前 7.64 ms；只内联短序列 6.79；扩展字节也内联 6.30（采用）；`matchEnd` 也整段内联 6.53；候选位置改成 Rust 那样按距离算 6.50、再加内层查找循环 6.79；`matchEnd` 用数组指针 6.29（arm64 上慢约 3%，没用）；先按 64/128/256 字节调 `memequal`（标准库的 AVX2 汇编）跳过相等的块 7.05/6.55/6.52；simd 构建加 128 位比较 6.04，256 位 5.90。Rust 同样的数据 5.88。

交替轮数：amd64、wasm、M1 Pro 默认构建各 12 轮，M1 Pro simd 构建只跑了 4 轮（机器锁排队的人多，按协调要求提前结束，第 4 轮只跑了受影响的项和三项对照）。（amd64 8 核同时跑，核 0–7；wasm 在 amd64 机器上的 node；Mac 是 M1 Pro，单核串行，每轮拿一次机器锁）：

| 基准 | amd64 默认 | amd64 simd | wasm 默认 | wasm simd | M1 Pro 默认 | M1 Pro simd |
| --- | --- | --- | --- | --- | --- | --- |
| CompressScrollback | 9.10 → 7.84 ms，-13.9% | 9.20 → 7.32 ms，-20.4% | -28.9% | -28.6% | 4.64 → 4.09 ms，-11.9% | 4.64 → 4.17 ms，-10.1%（4 轮） |
| SnapshotDecodeFull/CompressHistory | 16.20 → 14.76 ms，-8.9% | 16.29 → 14.32 ms，-12.1% | -13.7% | -13.7% | 7.48 → 6.97 ms，-6.8% | 7.48 → 7.00 ms，-6.3%（4 轮） |

amd64、wasm 和 M1 Pro 默认构建都是 p<0.0001，M1 Pro simd 构建 p=0.03（4 轮全部改后更快）。perf stat（amd64，100 次 `CompressScrollback`，整个进程，含不计时的准备）：指令 1.33e10 → 1.16e10（simd 构建 1.07e10），L1 读 2.72e9 → 2.35e9（2.11e9），即每次少约 1700 万条指令、370 万次读（simd 构建 2600 万、610 万）。Go/Rust 耗时比（amd64核 2 上和 terminal-rs 的 vt 逐项交替 12 轮）：

| 基准 | 默认构建 改前 → 改后 | simd 构建 改前 → 改后 |
| --- | --- | --- |
| CompressScrollback | 1.26 → 1.07 | 1.27 → 1.005 |
| SnapshotDecodeFull/CompressHistory | 1.23 → 1.13 | 1.23 → 1.07 |

其余 20 项显著变化的（p<0.05）都是代码没变的项：

- amd64默认构建 `WriteASCII` -5.2%、`WriteSGRHeavy` +1.6%，simd 构建 `WriteASCII` +5.4%、`WriteSGRHeavy` -1.8%、`RenderStateUpdatePartial` +0.9%，两种构建的 `WriteTUIRedraw` 一快一慢（±0.5%）。已证实：`printNarrow`、`stream.decode`、`Terminal.Print`、`render.(*State).Update` 在改前改后的二进制里逐条指令相同，只是 lz4 变大后它们的起点相对 64 字节的偏移在 0 和 32 之间翻了（默认构建 0 → 32，simd 构建 32 → 0），变化方向随之相反，和第二轮记下的 Cascade Lake 对代码对齐敏感一致。
- wasm 默认构建 `WriteASCII` +0.48%（p=0.010），simd 构建 `ReadCompressedScrollback/Text` +3.8%、`WriteTUIRedraw/15` +0.7%：各复测 24 轮，-0.16%、-1.3%（p=0.86）、+0.09%（p=0.66），没有复现。
- M1 Pro 默认构建 `SearchTyping` +2.2%、`SnapshotDecodeFull/Plain` +1.1%、`ReadCompressedScrollback/Text` +0.5%，`WriteSmallChunks/15` -0.7%、`TUIFrame` -0.5% 等（p<0.02）：已证实 arm64 的改前改后二进制里，除 `lz4.Compress` 和一个测试函数外，1770 个函数逐条指令相同（只差地址立即数），起点整体后移 16 字节。M1 Pro simd 构建（4 轮，每边 n=4，Mann-Whitney 能到的最小 p 是 0.03）只有 `WriteSGRHeavy` +1.2%（p=0.03），两个二进制里同样只有 `lz4.Compress` 不同；`SearchTyping` 在这里是 -0.1%。

到了 Go 的边界的地方：默认构建里 `CompressHistory` 还慢 13%，剩下的在长匹配的逐字比较：标量每 32 字节 8 次读，Rust 用 SSE2 两次 16 字节读；同一循环在 simd 构建里换成 256 位比较后和 Rust 持平（页微基准 5.90 对 5.88 ms），上面列的标量写法都没有更快。Go 编译器不向量化，默认构建（`GOAMD64=v1`、不开实验）没有别的办法；使用方用 simd 构建。`CompressHistory` 在 simd 构建里还慢 7%，在解码一侧（分配和 GC：Go 每次 1166 次分配，Rust 751 次），不在这一轮。

测试和变异：变异 17 个全部被测试抓到（lz4 的 10 个、vec 标量 2 个在默认构建；amd64 的 SIMD 路径和 `matchEnd` 的接法 5 个在 simd 构建，含去掉 VZEROUPPER，由 `TestUpperBitsAreCleared` 抓到）。js/wasm 下 `internal/kitty/graphics` 读文件的测试在 amd64 机器上的 node 里失败，改前同样失败，和这一轮无关。

## 只读访问不解压回滚（2026-12-09）

以前快照编码、格式化（全选复制、`Text`）、`Rows`、按提示符滚动、选词选行这些只读的路径用 `Node.Page()`，一读就把整个回滚永久解压。使用方只在终端有输出后才重新压缩，十个满回滚的终端压缩后 8 MB，重连一次（每个终端编码一份快照）又回到约 158 MB。现在只有要改页面的路径才解压，只读的地方读一份副本（`PagePreservingState`、`Pin.ReadRow`/`ReadCell`/`ReadCells`），副本在列表的两页内存里轮流复用，读完由 GC 回收。见 port.md 的“页压缩”和差异表。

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

## 升级到 Ghostty 5d1dc626 的性能（2026-12-16）

根包 22 项基准，改前 `e0c4e45`，两个测试二进制交替 6 轮，取中位数：

| 几何平均 改后/改前 | 默认构建 | simd 构建 |
| --- | --- | --- |
| M1 Pro | 1.002 | 0.999 |
| amd64（核 32、34） | 0.998 | 0.996 |

amd64 没有一项变慢超过 1.1%。M1 Pro 上六轮不重叠地变慢的有默认构建 `RenderRowCells/AppendCell` +6.3%、两种构建的 `CompressScrollback` +1.6% 和 `CompressHistory` +0.9%、simd 构建的 `SearchOutput` +1.7% 等。已证实不是代码变慢：升级前后 1765 个共有的函数里只有改过的 21 个指令不同，这些基准都不经过它们；用 `-ldflags=-randlayout=1..8` 各排一遍，8 种布局的平均差在 -0.7% 到 +0.3% 之间，同一份代码换布局自己就差到 7%（`CompressHistory` 没有单独复测，它慢的部分是同一个 LZ4 函数，推断同因）。

上一步 `e0c4e45`（改前 `33be3a6`）当时没有在amd64测，这次补上：默认构建几何平均 0.993，simd 构建 1.003。simd 构建的 `WriteASCII` +5.4%、默认构建 -5.9%：`printNarrow`、`Print`、`stream.decode` 逐条指令相同，`printNarrow` 的起点相对 64 字节的偏移一个从 32 变成 0，一个从 0 变成 32，和 2026-12-10 记下的现象相同。

## 快照里的图打包（2026-12-19）

`PackSnapshot` 和打包记录的解码（891c68a、b2a4a3f、569b856，见 port.md“与来源的已知差异”）。M1 Pro，改前 `94d3cab`，交替 8 轮取中位数；另编一个对照：改前的代码只多链接 `compress/flate`（不调用）。

| 基准 | 构建 | 改前 → 改后 | 对照 → 改后 |
| --- | --- | --- | --- |
| `SnapshotDecodeFull/Plain` | 默认 / simd | +0.0% / +0.6% | -0.4% / +0.3% |
| `SnapshotDecodeFull/CompressHistory` | 默认 / simd | +0.7% / +1.0% | +1.1% / +1.1% |
| `SnapshotEncodeDecode` | 默认 / simd | +0.3% / -0.2% | -0.3% / -0.3% |

没有图的快照解码只多走一次标签比较（`Known`、`Next`），约占 0.03%。`CompressHistory` 的 1%：它的时间在 `lz4.Compress`、`lz4.matchEnd`、`decodeRowFour`、`styleRun.cell`，这四个函数改前、对照、改后逐条指令相同（去掉地址后比），对照里它们相对 64 字节的起点和改前一样、时间也一样，改后都挪了 16 字节（32 → 16、48 → 32、48 → 32、16 → 0），已证实是位置，不是代码，和前几轮记下的现象相同。

图本身（`SnapshotImages`，simd 构建，3456×2234）：照片打包 109 ms 成 8.0 MB、解开 115 ms，原样编码 2.7 ms、解码 2.8 ms；白底图表打包 14.1 ms、解开 13.7 ms。滤波逐字节时（891c68a）白底图打包 22 ms、解开 22 ms。

## M1 上的差距（2026-12-11）

M1 Pro 上用 `sample(1)` 剖析了上一轮六项比 amd64 差得多的基准，详细机制见 port.md 的“M1 上的差距”，比值见“最终比值”。

- **CRC32C**：标准库在 arm64 上是单链。simd 构建改用 PMULL 折叠，默认构建三段重叠。`SnapshotEncodeFull` simd 构建 -34.7%。
- **网格扫描和 lz4 `copyMatch`**：每步 16 个。
- **`AppendCell` 快路径、无分支 `Style.set`**：`AppendCell` -21%，`TUIFrame` -6.5%。
- **测量轮数**：M1 Pro 只跑了 3 轮（三个 agent 排队等锁，协调方要求收尾），amd64 12 轮。几何平均 M1 Pro 1.20 → 1.15（simd 构建 1.19 → 1.11），amd64 1.07 → 1.04。
- **上限**：`SnapshotEncodeDecode` 在 M1 上是 GC 周期，已证实；`Cell` 是内联预算，已证实；默认构建的 CRC 是标准库单链，已证实。
- **没查完、不算上限**：`TUIFrame` 的剩余部分、网格打包、lz4 解压主循环。
- **没提交的尝试**：lz4 `ip` 传值和恢复时不清零（M1 上测不出差别）、拆分 `Cell`（更慢）。

## 快照的像素另发（2026-12-19）

`SplitSnapshot`、`Terminal.EncodeSnapshotSplit`（像素不拷贝，交出去的终端不再写：写前拷贝）、`SnapshotImage.RecordHead`、`SnapshotDecoder.Apply`/`Fill`/`Pending`、`ImageFrames`、`Events.ImageEdit`，渲染状态给出像素未到的摆放（`Pending`），`CompleteFrame` 时正在传的帧跟着换 generation（见 port.md“与来源的已知差异”）。编码器把图的记录直接写进快照，不再先写进一块和它一样大的暂存缓冲。

M1 Pro，改前 `5fba8bd`，根包基准交替 4 轮取中位数：

- 带一张全屏照片（30.9 MB）编快照：默认构建 4.34 → 3.21 ms（-26%），simd 构建 2.78 → 1.66 ms（-40%），省掉的是暂存缓冲的增长和多拷的一遍。不带像素编（`EncodeSplit`，观看者的文字等的就是它）5 µs。
- 超出 ±0.5% 的：默认构建 `WriteScrollbackFull` +1.9%、`WriteSGRHeavy` +1.5%、`SnapshotImages/Plain/Decode` +1.2%（两边范围重叠）、`SearchOutput` +0.5%、`SnapshotImages/Photo/DecodePacked` +0.5%；simd 构建 `WriteSmallChunks/4096` +2.4%（改后 5 轮里散到 5.97–6.28 ms）、`WriteSmallChunks/15` +0.8%、`SnapshotImages/Photo/Decode` +0.7%、`Photo/DecodePacked` +0.9%、`WriteASCII` +0.5%，`RenderRowCells/Cell` -0.8%。
- 写入路径的机器码没变（已证实）：`parser`、`terminal`、`screen`、`sgr`、`stream`、`page`、`pagelist` 七个包两种构建各 702 个函数，去掉地址和相对偏移后比，只有 `Handler.APCEnd`（多传 `ImageEdit`）和 `kittyTerminal` 的 29 个转接方法不同，后者只在执行图片命令时走到。`Handler` 272 → 280 字节，仍在 288 字节的分配档。
- 第一版（还没有写时复制和直接写记录）测过同样的现象：`-ldflags=-randlayout=1..8` 各排一遍、每种交替 2 轮，`WriteSGRHeavy` 平均 -0.5% / +0.1%（默认 / simd），`RenderStateUpdatePartial` -0.0% / +0.1%，`WriteScrollbackFull` +0.1% / +0.2%，同一份代码换布局自己就差到 2–5.6%；另编一个去掉写入路径上 `ImageEdit` 接线的对照，在默认构建上和改前持平，在 simd 构建上反而更慢（`WriteASCII` +2.4%、`WriteSmallChunks/4096` +2.7%）：同样的改动两种构建往相反的方向变，和 2026-12-16、12-10 记下的相同。推断是 `-randlayout` 不重排的那部分布局（只读数据和初始化时的堆）随代码量变，不是代码变慢；这一轮出界的项换了一批（第一版是 `WriteSGRHeavy`、`RenderStateUpdatePartial`、`WriteSmallChunks/15`），也合这个推断。
- 解码多的是每张图几次函数调用（纳秒级），差的是几十微秒（照片解码 4.4 ms 的 1%），两种构建方向也不一致，推断同上。
