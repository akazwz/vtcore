# 移植方案

来源：Ghostty `b1341f00af6736b0da3c204acfdee27f9ab80a67` 的 libghostty-vt。逐文件的代码行、测试数、状态和依赖见 [port/files.md](port/files.md)，由工具生成。

## 取来源

源码只放在被忽略的 `.local/`，不提交：

```sh
mkdir -p .local/ghostty && cd .local/ghostty && git init
git remote add origin https://github.com/ghostty-org/ghostty.git
git sparse-checkout set src/terminal src/simd src/unicode src/input src/lib src/os src/datastruct src/font include
git fetch --depth 1 --filter=blob:none origin b1341f00af6736b0da3c204acfdee27f9ab80a67
git checkout FETCH_HEAD
```

## 测试怎么对账

- 每个移植的测试上方写 `// zig: <src 下的文件>: <测试名>`。没有名字的测试按文件里的顺序叫 `(anonymous N)`。
- 不移植的测试写进 `port/skipped.tsv`，每条写原因。
- 文件整个移植完，才在 `port/status.tsv` 标 `ported`；不移植的标 `excluded`。没列出的就是未开始。
- `go run ./internal/portcheck .local/ghostty` 核对。已移植的文件里有一个测试既没移植也没登记，或者名字对不上、重复、同时登记，都会失败。加 `-write` 更新 `files.md`。
- 来源没覆盖、我们自己补的测试放 `extra_test.go`，不写 `zig:` 注释。
- 不为通过而改期望值。来源测试依赖 Zig 的部分（分配失败、C 接口布局）可以去掉，去掉了什么写在测试上方或 `skipped.tsv`。

对账只能保证“没有漏掉测试”，不能保证“翻译得对”。后者靠下面的比对工具，以及每一层完成时在临时副本里改坏实现、确认测试会失败。

## 顺序

按依赖从下往上，每层都是完整的，不写占位。

| 层 | 内容 | 状态 |
| --- | --- | --- |
| 1 | 控制码解析：UTF-8、状态机、SGR、全部 OSC、颜色 | 完成 |
| 2 | Unicode：宽度、字素簇，含表的生成 | 完成 |
| 3 | 页内存：offset、hash map、ref counted set、bitmap allocator、style、hyperlink、page | 未开始 |
| 4 | PageList、point、Tabstops、Selection、Screen、ScreenSet | 未开始 |
| 5 | modes、ansi、csi、charsets、设备报告、stream、DCS、APC、Kitty 协议 | 未开始 |
| 6 | Terminal、stream_terminal、continuation | 未开始 |
| 7 | snapshot、compress、formatter、render | 未开始 |
| 8 | search、SelectionGesture、input（按键、鼠标、粘贴编码） | 未开始 |

`dcs.zig` 依赖 tmux 控制模式的入口，移植时只去掉这一支。`apc/glyph` 依赖 `font/Glyph.zig` 和 `font/opentype/glyf.zig` 的数据结构，到第 5 层时把需要的部分列进范围。

## 内存布局

来源的一页是一整块 mmap 内存，内部用偏移互相引用，格子和行都是打包的 64 位整数。Go 里保留“页”和打包格式，把整块内存换成几个**不含指针的切片**：

| 内容 | Go 类型 |
| --- | --- |
| 行、格子 | `[]Row`、`[]Cell`，底层都是 `uint64` |
| 字素 | `[]uint32` 加位图分配器 |
| 字符串（链接等） | `[]byte` 加位图分配器 |
| 样式、链接 | 值类型切片，用编号引用 |
| 字素表、链接表 | 键值都是整数的开放寻址表，不用 Go 的 map |

这样 GC 只扫描页头里的几个切片，不扫描格子。行里的偏移改为格子切片的下标。

容量和扩容规则照来源：来源的测试和快照格式都依赖“这一页放不下”的判定，不能换成无上限的切片。`Cell`、`Row` 的位布局与来源一致，比对和快照可以直接用。

跟踪的位置（pin）在来源里是指针。Go 里是指向 pin 结构的指针，由 PageList 登记，页移动时统一更新。

## 编译期计算换成什么

| 来源 | Go |
| --- | --- |
| 小表（状态转换表、默认调色板） | 包初始化时用普通函数算，代码和来源逐行对应 |
| OSC 编号状态 | 由编号清单在初始化时生成前缀状态机，来源是手写枚举；测试逐个状态核对 |
| X11 颜色 | 嵌入 `rgb.txt`，首次用到时解析 |
| Unicode 表 | `go generate ./internal/unicode` 从 Unicode 数据生成 `tables.go` 并提交。数据是 18.0.0，与来源锁定的 uucode（`1fb73433bba5d93366c57f23ff2e9d7939746500`）自带的文件、unicode.org 的文件逐字节相同；推导规则照 uucode 的 `components.zig` 和来源的 `uucode_config.zig`。数据原文压缩后放在 `internal/unicode/ucd/`，只有生成器和测试会引用，读取时核对 SHA-256 |
| 按类型、按选项展开的函数 | 热路径手写或代码生成，其余用普通参数 |

## SIMD

来源用到 SIMD 的是：扫描到控制码为止并解码 UTF-8、找字节、数码点、码点宽度、base64。每个都写两份：

- `xxx_scalar.go`：普通写法，默认使用，`//go:build !goexperiment.simd`
- `xxx_simd.go`：用标准库 `simd`，`//go:build goexperiment.simd`

两份有同一组测试，另加随机输入的对照测试。只有实测更快才保留 SIMD 版；Go 1.27 的 `simd` 仍是实验特性，默认构建不能依赖它。

## 公开接口

现在的包都在 `internal/`。根包 `vtcore` 在第 6 层出现，按 Go 的习惯设计：

- `Terminal` 实现 `io.Writer`，不并发安全，由调用方加锁。
- 读屏幕用迭代器和值类型，不暴露页和指针。
- 对外的事件（标题、通知、剪贴板、状态、要写回 PTY 的回复）用一个带方法的接口或回调结构，未实现的方法有默认行为。
- 命令里的字符串是拷贝，不引用解析器的缓冲区。

码点在内部用 `uint32`：来源是 21 位整数，字素和格子里也这样存。

没有显式分配器：来源里“没有分配器”“分配失败”的分支都不存在。来自不可信输入的长度上限全部保留。

## 比对工具

放在独立的 Go 模块 `oracle/`（自己的 `go.mod`，允许 cgo），主模块不依赖它。

1. 从锁定的提交用 Zig 构建 `libghostty-vt`，只在 CI 或用户批准时构建。官方 Go 绑定能对上这个提交就用绑定，否则直接用 C 头文件。
2. 输入分三类：来源测试里的字节串、录制的真实会话（Vim、Claude Code、中文、Emoji、反复改尺寸）、按控制码语法生成的随机输入。
3. 每个输入按随机切分喂给两边，每一步比较：全部格子的内容和样式、光标、模式、滚动区域、历史、标题、写回 PTY 的字节，以及快照互相解码的结果。
4. 不一致时自动缩小输入，留作固定用例。
5. 有意不同的写进 `oracle/exceptions.tsv`，写明理由和对应测试；例外只能匹配到具体的输入和字段。

## 与来源的已知差异

| 差异 | 原因 |
| --- | --- |
| 没有 C 接口、tmux 控制模式 | 不在范围内 |
| OSC 命令返回拷贝 | Go 里避免引用会被改写的缓冲区 |
| 颜色的幂、立方根用 `float64` 计算再转 `float32`，并阻止乘加合并 | 各平台结果一致；与来源可能差最后一位，待比对 |
| OSC 52 等命令结束后释放超过 64 KiB 的缓冲区 | 来源由分配器释放 |
