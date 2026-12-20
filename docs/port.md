# 移植方案

来源：Ghostty `5d1dc626f6e6ca98cf6187042837c4c6ca1996f9` 的 libghostty-vt。逐文件的代码行、测试数、状态和依赖见 [port/files.md](port/files.md)，由工具生成。

## 取来源

源码只放在被忽略的 `.local/`，不提交：

```sh
mkdir -p .local/ghostty && cd .local/ghostty && git init
git remote add origin https://github.com/ghostty-org/ghostty.git
git fetch --depth 1 origin 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9
git checkout FETCH_HEAD
```

要取全部目录：比对用的官方库也从这里构建，`build.zig` 用到 `src/build`、`pkg` 等。

## 测试怎么对账

- 每个移植的测试上方写 `// zig: <src 下的文件>: <测试名>`。没有名字的测试按文件里的顺序叫 `(anonymous N)`。
- 不移植的测试写进 `port/skipped.tsv`，每条写原因。
- 文件整个移植完，才在 `port/status.tsv` 标 `ported`；不移植的标 `excluded`。没列出的就是未开始。
- `go run ./internal/portcheck .local/ghostty` 核对。已移植的文件里有一个测试既没移植也没登记，或者名字对不上、重复、同时登记，都会失败。加 `-write` 更新 `files.md`。
- 文件没移完、但里面的某个测试已经能移植时，注释写 `// zig-pending:`，其余相同。它不参加对账，文件仍是未完成；文件移完那天改成 `// zig:`。
- 来源没覆盖、我们自己补的测试放 `extra_test.go`，不写 `zig:` 注释。
- 不为通过而改期望值。来源测试依赖 Zig 的部分（分配失败、C 接口布局）可以去掉，去掉了什么写在测试上方或 `skipped.tsv`。

对账只能保证“没有漏掉测试”，不能保证“翻译得对”。后者靠下面的比对工具，以及每一层完成时在临时副本里改坏实现、确认测试会失败。

## 顺序

按依赖从下往上，每层都是完整的，不写占位。

| 层 | 内容 | 状态 |
| --- | --- | --- |
| 1 | 控制码解析：UTF-8、状态机、SGR、全部 OSC、颜色 | 完成 |
| 2 | Unicode：宽度、字素簇，含表的生成 | 完成 |
| 3 | 页内存：offset、hash map、ref counted set、bitmap allocator、style、hyperlink、page | 完成 |
| 4 | PageList、point（连同它用到的 compress）、Tabstops、highlight、Selection、Screen、ScreenSet，以及 Screen 必需的 ansi、charsets、Kitty 键盘状态、Kitty 图片的存储、formatter 的前三层 | 完成 |
| 5 | modes、csi、设备报告、stream（连同 stream_continuation）、DCS、APC、Kitty 图片；Kitty 剪贴板、拖放 | 完成 |
| 6 | Terminal、stream_terminal，连同粘贴和 TerminalFormatter；根包的公开接口 | 完成 |
| 7 | snapshot、render（compress 随 PageList 完成） | 完成 |
| 8 | search、SelectionGesture、input（按键、鼠标编码） | 完成 |

`dcs.zig` 依赖 tmux 控制模式的入口，只去掉这一支。`apc/glyph` 依赖 `font/opentype/glyf.zig` 的解码，已列进对账范围并移植；`font/Glyph.zig` 是绘制，只取用到的字段，登记为不移植。

`stream_terminal.zig` 直接持有剪贴板、拖放、粘贴的状态，它的测试也覆盖它们，所以三者随第 6 层移植。它还用 `terminfo` 回答 XTGETTCAP：`src/terminfo` 不在取回的范围里，用 `git show` 读出，能力表和回答搬到 `internal/terminfo`，编码成 terminfo 源文件的部分不移植，也不在对账范围。

input 只移植 libghostty-vt 导出的部分（`lib_vt.zig` 的 `input`）：按键、修饰键、按键编码、鼠标的动作和按钮、鼠标编码，都在 `internal/input`。`key_mods.zig` 的 `RemapSet` 是应用的 `key-remap` 配置，`mouse.zig` 的滚动修饰、惯性、压感是应用处理滚动和触控板用的，都不导出，不移植，测试登记在 `skipped.tsv`。鼠标编码要把像素换成格子，用到 `src/renderer/size.zig` 的尺寸和坐标换算：它不在取回的范围里，用 `git show` 读出，只搬用到的部分到 `internal/input/size.go`，不在对账范围，它的坐标换算用例放进 `extra_test.go`。

来源在编译时按目标平台决定 macOS 的行为（option 键是否算 alt、command 键不输入文字）。Go 里由 `KeyOptions.MacOS` 决定：按键来自哪种键盘，由嵌入方说了算，终端内核可能与键盘不在同一台机器上。来源只在 macOS 上跑的测试设 `MacOS`；其余测试来源在所有平台都跑，Go 里两种取值各跑一遍。

search 移植为 `internal/search`（`Active`、`PageList`、`Viewport`、`Screen`、`Terminal` 及内部滑动窗口 `slidingWindow`）。`search/Thread.zig` 在来源的 `libghostty-vt` 构建中本身是 `void`（它依赖应用的 `xev` 事件循环、定时器与全局锁），因此不移植；`search.Terminal` 已把访问终端的 `Feed`/`Select` 与不访问终端的 `Tick`/`ViewportMatches`/`Status` 拆开，调用方按需同步驱动或自行起 goroutine 配合锁使用。

### 测试和循环引用

`terminal` 引用 `screen` 和 `graphics`，它们自己的测试不能引用 `terminal`。来源里用 Terminal 的测试这样跑：formatter 和 xt_checksum 的测试放在 `internal/terminal`；图片的测试留在 `graphics`，由外部测试包 `graphics_test` 在 `init` 里提供一个真正的终端，`term` 的滚动、清屏、插入删除行、擦历史都由它执行。`screen` 自己补的测试仍用简易的控制码解释器。

图片存储的方法在来源里要整个 `Screen` 或 `Terminal`，只用到它的 `pages`、尺寸、光标和滚动区。Go 里传 `*pagelist.List` 或 `graphics.View`（这几样的值），执行命令时用接口 `graphics.Terminal`，所以 `graphics` 不依赖 `screen`。

## 流的动作

来源的处理器用编译期的动作标签分发。Go 里 `stream.Handler` 是接口，一个动作一个方法，只差参数的合并（擦除、保护模式、键盘标志等）；`stream.Nop` 供嵌入。可选的 `stream.RawHandler` 对应来源的 `vtRaw`：先拿到解析器的原始动作，可以跳过，这时不走快路径。来源可选的 `vtPrintAscii` 在 Go 里是必需的 `PrintASCII`。

流的快路径直接改解析器的状态，这些方法放在 `internal/parser/fast.go`，只给 `stream` 用。测试把每个输入用三种方式跑一遍：整段、逐字节、全部走状态表。

## 内存布局

来源的一页是一整块 mmap 内存，内部用偏移互相引用，格子和行都是打包的 64 位整数。Go 里保留“页”和打包格式，把整块内存换成几个**不含指针的切片**：

| 内容 | Go 类型 |
| --- | --- |
| 行、格子 | `[]Row`、`[]Cell`，底层都是 `uint64` |
| 字素 | `[]uint32` 加位图分配器 |
| 字符串（链接等） | `[]byte` 加位图分配器 |
| 样式、链接 | 带引用计数的值类型切片，用编号引用，编号表是开放寻址 |
| 字素表、链接表 | 键是格子下标的开放寻址表，键、值、元数据各一个切片，不用 Go 的 map |

这样 GC 只扫描页头里的几个切片，不扫描格子。行里的偏移改为第一个格子的下标，其余位与来源相同。

来源到处传行和格子的指针，再用指针减页首得到偏移。Go 里格子用“行指针加列号”表示，不做指针运算，不用 `unsafe`。唯一的例外是页的原始字节（压缩前的序列化，见“页压缩”）：在小端机器上整段拷贝行、格子等字切片的内存（`page.wordBytes`，`unsafe.Slice` 把字切片看成字节，不涉及对齐，字里没有指针），比逐字转换快很多；大端机器逐字转换，两条路径的对照测试是 `TestWordsAreCopiedAsConverted`。

**按字节算的布局照来源保留**（`page.Layout`）：能放多少行、放多少样式、历史上限、快照格式都由它决定，“这一页放不下”的判定因此和来源一致，不能换成无上限的切片。它只是计算，实际内存是各个切片，大小相近。三处按常数固定，不随平台变：

- 系统页按 4096 字节取整。来源用目标平台的大小，只有 macOS arm64 是 16384。固定后各平台的容量相同；与 macOS arm64 上的官方库比对时，页的行数会不同。
- 缓存行按 128 字节，与来源在 amd64、arm64 上的值相同。
- Zig 的类型大小写死：样式项 32 字节、链接项 48 字节、字素表的值 16 字节。按来源要求的 Zig 0.17.0 的编译器源码推导，推导见下；没有编译来源实测。

三个大小的推导。规则出自 Zig 0.17.0：整数的对齐是字节数向上取到 2 的幂，再与目标的 `cMaxIntAlignment` 取小（`lib/std/zig/target.zig` 的 `intAlignment`；amd64、arm64 都是 16，见 `lib/std/Target.zig`）；`packed struct` 的大小和对齐等于它的底层整数（`src/Type.zig`）；普通结构体的字段按对齐从大到小排，逐个对齐后放置，末尾补齐到最大对齐（`src/Sema/type_resolution.zig` 的 `resolveStructLayout`）；带标签的联合是“标签加最大的分支”补齐到最大对齐（同文件 `resolveUnionLayout`）。

| 类型 | 推导 |
| --- | --- |
| 样式项 | `Style` 是 `packed struct(u128)`：16 字节、对齐 16。元数据 `{bucket, psl, ref}` 是三个 `u16`：6 字节、对齐 2。16 + 6 = 22，补齐到 16 的倍数：**32**，对齐 16 |
| 字素表的值 | `Offset(u21).Slice` 是 `{offset: packed struct(u32), len: usize}`：8 + 4 = 12，补齐到 8 的倍数：**16**，对齐 8 |
| 链接项 | `PageEntry.Id` 是联合，最大的分支是 16 字节的 `Slice`，标签 1 字节：17，补齐为 24。`uri` 是 16 字节，`PageEntry` 共 40 字节、对齐 8。40 + 6 = 46，补齐到 8 的倍数：**48**，对齐 8 |

样式的散列 `std.hash.int(u64)` 已与 Zig 0.17.0 的 `lib/std/hash.zig` 核对：就是 mx3 的混合函数，常数和移位一致。标准库自带的向量 `int(1) = 0x71894DE00D9981F` 写进了测试。

完整性检查 `VerifyIntegrity` 在测试里每次修改后都跑（`page.SlowChecks`），正式构建关闭，与来源的调试构建相同。

## 位置：节点加坐标

来源里有三种裸指针：`Pin` 里的节点指针、`Screen.Cursor` 缓存的行和格子指针、以及“指针加序号”的外部引用。Go 里：

| 来源 | Go |
| --- | --- |
| 节点 `*List.Node` | `*pagelist.Node`，堆对象，由 GC 管理。节点从链表移除后清空它的页和前后指针，再用它的页会立刻崩溃，不会读到别的页 |
| `Pin`（节点、y、x） | 值类型 `pagelist.Pin{Node, Y, X, Garbage}`，未登记的只在链表不变时有效 |
| 跟踪的 `*Pin` | `*Pin`，由 `List` 登记。登记表按加入顺序遍历，移除时用最后一个补位，与来源的 `AutoArrayHashMap` 一样 |
| 行指针、格子指针 | 不保存。任何跨越 `List` 调用的地方只存 `Pin` 或“节点加 y、x”，用时现取 `node.Page().Row(y)` 和 `Cell(row, x)`。`Screen` 的光标也这样：只存一个跟踪的 `*Pin` |
| 外部引用（搜索等） | 节点指针加 `Serial`，用 `NodeIsValid` 核对。页的坐标含义变了就换新的序号，`Reset` 推进 epoch |

理由：一页的存储会被换掉（增加容量、压紧、压缩后恢复、重用），Go 里旧的行指针不会悬空，但会写到没人看的旧切片上，**丢失写入且不报错**，比来源崩溃更难发现。所以禁止保存，而不是“记得刷新”。取行和格子只是两次切片下标；热路径可以在**不调用 `List` 的一段代码内**持有 `*Page`、`*Row`。

页移动只有几种，全部在 `List` 里统一改登记的 pin，分散的代码不自己改：

- 整页换成另一页（增加容量、压紧）：`movePins(旧, 新)`。
- 一段行移到另一页（拆页、加宽时回填和分页）：`moveRowPins(旧, 起, 止, 新, 新的起点)`。
- 行上移、整页删除、裁剪历史、重排：各自的规则照来源（是否标 `Garbage`、x 是否清零都不同），写在对应函数里。

`SlowChecks` 打开时，每次公开的修改之后检查全部登记的 pin 都落在链表内的有效行列上。

### Screen 的光标

来源的 `Screen.Cursor` 除了跟踪的 pin，还缓存行指针和格子指针，每次页变动后由 `cursorReload` 等重新取。Go 的 `screen.Cursor` **只存跟踪的 `*Pin` 和 x、y**，没有缓存，也就没有失效问题：

- 取当前行和格：`Cursor.Row()`、`Cursor.Cell()`，从 pin 现取。一次是“节点、页、行切片、格子切片”几次读取，没有遍历。
- 热路径（连续写格子）不逐格定位：先用 `Cursor.Page()`、`Page.Row`、`Page.Cells` 取一次，在**一段不会换页存储的代码内**持有 `*Page`、`*Row`、`[]Cell`，按列号写完一整段，再用 `CursorRight` 等一次性移动光标。这些变量不放进任何结构体，不跨函数返回保存。
- 会换页存储、因而之后必须重新取的调用：`IncreaseCapacity`、`ManualStyleUpdate`、`SetAttribute(s)`、`StartHyperlink`、`CursorSetHyperlink`、`AppendGrapheme`、`SetGraphemes`、`CursorCopy`、`ClonePartialRowGrowCapacity`，一切可能换页的光标移动（上、下、绝对、滚动），以及 `Resize`、`Reset`、擦除。只在本行内左右移动、`ClearCells`、`SplitCellBoundary`、写格子不换存储。
- 光标的样式编号和链接编号只在光标所在的页里有意义。页变了有两种处理，与来源相同：旧页还在时走 `changePin`（先从旧页释放，再加到新页），旧页已经没了时走 `pageReplaced`（不碰旧页，直接加到新页）。哪些操作属于哪一种写在各函数里。
- 来源在 `splitForCapacity` 里临时把 pin 指回已移走的行，靠旧的行指针标脏。Go 没有旧指针，改为不标已不存在的那一行，只标新行。
- 来源的 `cursorCopy` 复制光标时连对方的行指针一起复制，于是随后标脏的是对方屏幕的行，自己的旧行没有标。Go 按光标 pin 标自己的旧行（见“疑似来源缺陷”）。

`SlowChecks` 打开时 `Screen.AssertIntegrity` 核对 x、y 与 pin 一致，样式和链接编号在所在页里有引用。

节点可以重用（裁剪历史时把第一页变成最后一页），因此指针相等不代表同一页，必须连同序号比较，这与来源相同。

## 页压缩

来源压缩整块 `Page.memory`，保留虚拟地址，用 `madvise` 丢掉物理页，恢复时原地解码。Go 没有“保留地址、丢掉内容”的操作，换成：

- **压缩什么**：一页的全部切片（行、格子、样式表和项、链接表和项、字符串和字素及其位图、两个哈希表的元数据、键、值），按固定顺序写成小端字节，再用 LZ4 块格式压缩（`internal/lz4`，逐函数移植）。`Page` 结构本身（大小、容量、脏标记、各集合的计数）不压缩，留在节点里，所以行数、列数、容量不用恢复就能读。
- **怎样释放**：编码成功且更小之后，把那些切片置空，由 GC 回收；物理内存何时还给系统由 Go 运行时的 scavenger 决定，不主动调用 `debug.FreeOSMemory`。编码只保留恰好大小的一份拷贝。
- **怎样恢复**：只有要改页面时才恢复：`Node.Page()` 发现是压缩状态就按容量重新分配切片、解码、丢掉编码。`*Page` 的地址不变，只有切片换了。只读的地方一律用 `Node.PagePreservingState` 和 `Pin.ReadRow`、`ReadCell`、`ReadCells`（`Pin.Style`、`Grapheme`、`Dirty` 本来就只读，也走它）：压缩页解码成一份副本，节点保持压缩。副本放在列表的两页内存里轮流复用（`readCache`，按节点和编码认出同一页，最近用过的两页一直有效），用弱引用持有，读完没人用就由 GC 回收，所以不读的列表不占解压的内存。拿着副本、同时让别人去读的地方（根包 `Row.Cells` 把控制权交给调用方）看 `Node.ReadGeneration`，变了就重新取。
- **临时缓冲**：原始字节、输出和 16 KiB 散列表放在 `sync.Pool`，GC 时释放；解码同样借用它。来源从页池借缓冲。
- **不划算就不压**：编码加上一个切片头要严格小于序列化后的原始字节数，与来源的判定相同，只是结构开销换成 Go 的切片头。
- **恢复失败**：只可能是程序错误，与来源一样崩溃。
- **不存在的失败**：`unsupported`（平台不能回收）、`decommit` 失败、分配失败在 Go 里都没有；`Compress` 只返回“还有”和“完成”。

页池：来源有定长的页池并预热 4 个。Go 里“池”只保留两层含义：一是**记账**，布局不超过标准大小的页都按一个标准项计入 `pageSize`，其余按实际布局，裁剪、上限、压紧的判定因此与来源一致；二是**重用存储**，预计马上会再要一页时（行数上限裁剪、重排、字节上限裁剪）把旧页的切片按新容量清零重用，最多留 4 页。来源交还系统的情形（`reclaim`）在 Go 里直接丢给 GC。没有预热，也没有“只占地址不占内存”的空闲项，所以 `MemoryUsage` 不含 `virtual_bytes`。

## 图片从哪里读

Kitty 图片协议有四种传输方式。命令来自不可信的终端输出，所以**默认只允许直接传输**（数据在命令里）。其余三种都要读调用方机器上的东西，由嵌入终端的程序逐项打开：`graphics.Limits` 的零值全关，`File`、`TemporaryFile`（连同 `TempDir`）、`SharedMemory` 各自独立。库自己不读环境变量，不猜临时目录，也不会因为某种方式可用就打开它。

| 方式 | 打开后允许什么 | 校验 |
| --- | --- | --- |
| 直接 | 命令里的数据，可分块 | 累计不超过 400 MiB |
| 文件 | 进程能读的普通文件，相对路径按进程的当前目录 | 见下 |
| 临时文件 | 同上，另要在临时目录里、路径含 `tty-graphics-protocol`。读完删除 | 见下 |
| 共享内存 | 进程能打开的 POSIX 共享内存，名字原样交给系统。打开成功后一律删除名字 | 名字非空、不是 `/`、不超过 255 字节、不含 NUL |

文件的校验按来源：先打开，再从**打开的句柄**取得规范路径，用它判断，避免检查与打开之间被替换。

- 非 Windows：路径不能含 NUL。规范路径不能在 `/proc/`、`/sys/`、`/dev/` 下，`/dev/shm/` 除外。
- Windows：打开之前检查原始路径，拒绝 UNC、设备命名空间、NT 命名空间、保留设备名；打开之后要求规范路径是带盘符的本地路径，再查一遍。
- 必须是普通文件。`S` 是要读的确切字节数，不够就失败；没有 `S` 就读到末尾。两种都不超过 400 MiB。
- 临时目录：`/tmp`、`/dev/shm`（macOS 另加 `/private/tmp`）始终算，再加 `TempDir` 和它解析符号链接之后的路径。按路径分隔符判断包含，`/tmp-x` 不在 `/tmp` 里。
- 临时文件通过目录和名字检查之后，不论后面成功与否都删除。

| 平台 | 句柄的规范路径 | 共享内存 |
| --- | --- | --- |
| Linux | 读 `/proc/self/fd/N` | 打开 `/dev/shm/名字`，与 glibc 的 `shm_open` 相同：去掉开头的斜杠，其余不能有斜杠，不跟随符号链接。用 `pread` 读，不映射 |
| macOS | `fcntl(F_GETPATH)` | `shm_open`、`shm_unlink` 系统调用。只能映射，不能 `read`；macOS 的共享内存只能设一次大小，映射期间不会变短 |
| Windows | `GetFinalPathNameByHandleW` | 不支持，与来源相同 |
| 其他 | 不支持，文件和临时文件一律失败 | 不支持 |

都用标准库的 `syscall`，不用 cgo。这几个平台文件用到 `unsafe` 传缓冲区指针。

大小和其他上限按来源：宽高各不超过 10000，编码前后的数据都不超过 400 MiB，一条命令的 base64 负载默认不超过 65 MiB，一个屏幕的图片默认不超过 10 MB（`screen.DefaultKittyImageLimit`，来源库构建的默认值）。zlib 必须恰好用完输入、校验和正确。

**PNG 由调用方提供解码函数**，与来源的库构建相同：`Storage.DecodePNG` 为空时，PNG 以“不支持”回应，其余照常。函数会收到解码后字节数的上限。库不引用 `image/png`。

### 与来源不同的地方

| 差异 | 原因 |
| --- | --- |
| 打开文件时加 `O_NONBLOCK` | 来源打开 FIFO 会一直等写入方，终端输出可以借此卡住调用方。普通文件不受影响 |
| 有 `S` 时先比较文件大小再分配 | 来源先按 `S` 分配，最多 400 MiB。结果相同 |
| zlib 不按声明的宽高预先分配 | 同上：几十字节的命令可以让来源先分配 400 MiB |
| Linux 共享内存用 `pread` | 来源映射，另一方缩短对象时会收到 SIGBUS |

## 编译期计算换成什么

| 来源 | Go |
| --- | --- |
| 小表（状态转换表、默认调色板） | 包初始化时用普通函数算，代码和来源逐行对应 |
| OSC 编号状态 | 由编号清单在初始化时生成前缀状态机，来源是手写枚举；测试逐个状态核对 |
| X11 颜色 | 嵌入 `rgb.txt`，首次用到时解析 |
| Unicode 表 | `go generate ./internal/unicode` 从 Unicode 数据生成 `tables.go` 并提交。数据是 18.0.0，与来源锁定的 uucode（`1fb73433bba5d93366c57f23ff2e9d7939746500`）自带的文件、unicode.org 的文件逐字节相同；推导规则照 uucode 的 `components.zig` 和来源的 `uucode_config.zig`。数据原文压缩后放在 `internal/unicode/ucd/`，只有生成器和测试会引用，读取时核对 SHA-256 |
| 按类型、按选项展开的函数 | 热路径手写或代码生成，其余用普通参数 |

## SIMD

来源用到 SIMD 的是：扫描到控制码为止并解码 UTF-8、找字节、数码点、码点宽度、base64。Go 这边试过把按字节、按格子的热循环改用 SIMD，**只保留端到端实测更快的**，按函数、按架构选：

| 函数 | 用在 | arm64（Neon） | amd64（AVX2） | wasm |
|---|---|---|---|---|
| `vec.Widen` | 把一段 ASCII 写成格子（`page.StoreBytes`） | 用 | 不用 | 不用 |
| `vec.Low32` | 快照编码 4 字节宽度的行：取每格的低 32 位 | 用 | 用 | 不用 |
| `vec.CommonPrefix` | LZ4 压缩时长匹配向前延伸（`lz4.matchEnd`）：32 字节一比 | 不用 | 用 | 不用 |
| `crc32c` 的 PMULL 折叠 | 快照的校验和（256 字节以上） | 用 | 不用（标准库已是三路 SSE4.2） | 不用 |

代码在 `internal/vec`。每个函数有一个不用 SIMD 的版本（`swar.go`），开了实验（`GOEXPERIMENT=simd`）时 amd64、arm64 另有 SIMD 版本（`simd_amd64.go`、`simd_arm64.go`，都带 `//go:build goexperiment.simd`）。用不用由每个架构的常量 `vec.FastXxx`（`fast_amd64.go`、`fast_arm64.go`）决定，默认构建和 wasm 都是 false（`generic.go`）；调用处按它分支，false 时编出的代码和不开实验时相同。amd64 运行时还要查 `archsimd.X86.AVX2()`（`GOAMD64=v1` 不保证有）。

短输入不进 SIMD：调用处只在长度至少 `vec.MinLen`（32）时才调用 vec，更短的用调用处原来的写法（多数内联，没有调用）。vec 的导出函数做不到可内联：Go 的内联器给每个不能内联的调用记约 57 的开销，包装里分两个调用就超出 80 的预算。

测试：每个函数（含不用 SIMD 的版本本身）和逐元素的写法做随机对照，长度和位置覆盖向量宽度的前后；默认构建、simd 构建都跑（arm64 在本机，amd64 在 Linux 机器，js/wasm 用 node：`GOOS=js GOARCH=wasm` 要精简环境变量，否则 node 报命令行和环境太长）。变异检查（simd 构建）：arm64 的 SIMD 版本 8 个、amd64 3 个、调用处和 UTF-8 解码的快路径 8 个，除一个等价变异（`low32SIMD` 少报几格，由后面的标量收尾按同样的值重写）外全部被测试抓到；amd64 去掉 VZEROUPPER 的变异由 `TestUpperBitsAreCleared` 抓到。`CommonPrefix`（amd64 的 256 位版本、标量版本和 `lz4.matchEnd` 的接法）另有 7 个变异，全部被抓到。

### 试过、没有留下的

以 Mac（Apple 芯片）为准：同一份代码编两份，simd 构建里只差某个函数开不开（对照是同为 simd 构建、全部不开），单核交替 12 轮，Mann-Whitney 检验，2026-12-10。amd64 在 Linux 机器（Xeon Platinum 8259CL，核 32–39），wasm 在 amd64 机器上的 node（`node:wasi`）里，方法相同。表里是开了之后显著变慢的项（p<0.05）；只要有一项，这个函数在这个架构上就不用。

| 写法 | arm64（Mac） | amd64（amd64） | wasm（node） |
|---|---|---|---|
| `TextLen`：找控制码或非 ASCII（`stream.Printable`），arm64 先用 UMAXV 判断 32 字节里有没有，有了才定位 | `WriteSmallChunks/4096` +7.0%、`/15` +1.4%、`WriteUTF8Wide` +1.0% | 和下面三个一起开：`WriteUTF8Wide` +7.7%、`SmallChunks/4096` +5.3%、`WriteASCII` +2.9%、`WriteSGRHeavy` +2.3% | 和其他扫描一起：见下 |
| `ASCIILen`：`stream.isASCII` | （在 Widen 之上）`WriteSGRHeavy` +4.3%、`TUIRedraw/Whole` +2.6%、`TUIFrame` +1.9% | 同上 | |
| `ASCII32`：UTF-8 解码时把一段 ASCII 展宽成码点 | （在 Widen 之上）`WriteUTF8Wide` +4.7% | 同上 | |
| `Widen` | 用（`WriteASCII` -4.9%、`WriteScrollbackFull` -3.3%，没有变慢的项） | 同上 | |
| `IndexFold`：查找时跳过没有首字母的位置，命中后回到原来的写法 | `SearchTyping` +4.0%、`SearchOutput` +1.7% | `SearchTyping` +2.1%、`SearchOutput` +2.0% | |
| `CommonLen`：LZ4 的匹配长度（每个匹配都调用） | `CompressScrollback` +37%、`CompressHistory` +22%（较早的一版，和其他扫描一起开） | 不显著（`CompressScrollback` +3.1%，p=0.29），没有变快 | `CompressScrollback` +21.5% |
| `CommonPrefix`：同上，但只在第一个字之后还相等的长匹配上调用（压缩主循环改写之后，见 handoff 的“性能第四轮”） | 没有重写：archsimd 在 arm64 上没有掩码转位图，只能异或后搬回通用寄存器判断，和标量一次 `LDP` 两个字的指令数相当 | 用。256 位（一次比较加 VPMOVMSKB，返回前 VZEROUPPER）：页的微基准 6.35 → 5.90 ms；128 位两次比较（像 Rust 的 SSE2，不用清上半部分）6.04 ms | 不用 |
| `Used`、`LastNonZero`：行尾的空格子和所有格子的或（快照编码） | 微基准里标量最快（80 格 17.8 对 20.9 ns） | `ReadCompressedScrollback/SelectedText` +3.6% | |
| `Run32`：快照解码 4 字节宽度的行，同一样式的 8 格一组直接展宽 | `SnapshotDecodeFull/Plain` +7.3%；只在上一组已是同样式时才进：仍 +3.1% | +4.4%；加了门槛后各项不显著，没有变快 | +13.6%；加了门槛 +7.0% |
| `Low32` | 用（`SnapshotEncodeFull` -4.9%、`ReadCompressedScrollback/Snapshot` -2.2%） | 用（-9.6%、-4.3%，24 轮） | 写不出：archsimd 在 wasm 上没有窄化和字节重排 |

规律：

- **扫描类（会提前退出的循环）输。** 微基准里长输入 SIMD 快得多（arm64 上 `TextLen` 4096 字节 398 → 138 ns），但终端输出里一段文字通常只有几十字节，往往很快就遇到控制码或非 ASCII；多一次调用、向量和通用寄存器之间来回搬，加上 arm64 没有掩码转位图（只能 UMAXV 判断，再 SHRN 定位），短输入上都是净亏。“先判断有没有、命中再定位”在长输入上最快，短输入上更慢。
- **整段处理、不提前退出的循环里，只有每次处理的量大、调用处少的赢**：`Low32` 一行一次调用；`Widen` 在 arm64 上用 16 位移位、移位向量提到循环外（`ShiftAllLeft` 每组都会重新广播移位量）。`Run32` 遇到样式变化就要退出，行里样式变化多时，每组一次调用就亏了。
- 快照里 1 字节、2 字节宽度的行在基准里只占约 0.3%（全是 4 字节和 8 字节宽度），它们的窄化、展宽在微基准里 Neon 快 2–5 倍，但没有基准受益，没有写进代码。
- wasm（V8）的 128 位 SIMD 在所有试过的函数上都比 SWAR 慢，长输入也慢，不只是调用的开销；wasm 上一次调用又比原生贵约 4 倍。V8 把 wasm 的 SIMD 编得更好时可以按同样的方法重测：`simd_arm64.go` 是 128 位的写法，wasm 上除 `ConcatEven` 外都能照编。

查找原来的写法（c690d75）在开 SIMD 那一版被改成先调 `vec.IndexFold`，默认构建里也多了一层调用，arm64 上 `SearchTyping` 比 922c70b 慢 2.1%（p<0.001）；现已改回，同样 12 轮下 +0.3%（p=0.21，不显著），wasm 上 +0.01%。

### LZ4 压缩在默认构建里的上限

`lz4.Compress` 和 terminal-rs 的算法相同、输出逐字节相同。每个序列的固定开销已经去掉（循环里不再调用函数，见 handoff 的“性能第五轮”）之后，默认构建（`GOAMD64=v1`、不开实验）剩下的差距在长匹配的逐字比较：标量每 32 字节要 8 次 8 字节读，Rust 自动向量化成 SSE2，两次 16 字节读加 PCMPEQB、PMOVMSKB。amd64 上页数据的微基准，Go 6.30 ms、Rust 5.88 ms；同一循环在 simd 构建里换成 256 位比较（`vec.CommonPrefix`）是 5.90 ms，和 Rust 持平，所以差的就是这一个循环的向量化。标量的其他写法都试过、没有更快：数组指针去掉检查 6.29 ms（arm64 上慢约 3%）；先按 64/128/256 字节调用标准库的 `memequal`（AVX2 汇编）跳过相等的块 7.05/6.55/6.52 ms；把整个比较内联进主循环 6.53 ms（寄存器不够，循环变量回到栈上）。Go 编译器不向量化，默认构建没有别的办法；使用方用 simd 构建。端到端（amd64核 2，对 Rust 交替 12 轮）：默认构建 `CompressScrollback` 1.07、`CompressHistory` 1.13，simd 构建 1.005、1.07；M1 Pro 上改后快 11.9%、6.8%（默认构建 12 轮），simd 构建 10.1%、6.3%（只跑了 4 轮，p=0.03）；`CompressHistory` 在 simd 构建里剩下的 7% 在快照解码一侧（分配和 GC，Go 每次 1166 次分配、Rust 751 次），不在压缩。

### amd64 上要注意的三件事

1. **用过 256 位寄存器后要清上半部分。** Go 1.27.5 的编译器不会在 archsimd 的 256 位代码之后插 VZEROUPPER。上半部分“脏”着时，Intel 上每条写寄存器的 SSE 指令都要等它（假依赖），而 Go 到处用 SSE（X15 是零寄存器，结构体用 MOVUPS 拷贝），于是一次调用让整个进程变慢。`vec` 在 amd64 上每个函数分两层，外层在返回前调 `archsimd.ClearAVXUpperBits()`（文档说以后编译器可能自己插）；`TestUpperBitsAreCleared` 另编一份带符号的测试二进制再反汇编，检查用了这些寄存器的 `xxxSIMD` 函数都有 VZEROUPPER（`go test` 运行的二进制去掉了符号表）。amd64 的 `xxxSIMD` 标了 `//go:noinline`：内联进调用处后，清除就散在调用者里，测试找不到它；它们只处理至少 32 字节的输入，多一次调用无所谓。
2. **不用 512 位寄存器。** Ice Lake 之前的 Intel 执行 512 位指令后会降频几毫秒。amd64（Xeon Platinum 8259CL，Cascade Lake）上 `Widen`、`ASCII32` 用 AVX-512 时，写入类基准比只用 256 位时慢 9–17%。
3. **运行时的异步抢占弄脏上半部分（Go 的问题，库里改不了）。** 见下一节。

### 运行时问题：开 simd 后异步抢占不清上半部分

位置：Go 1.27.5 `src/runtime/preempt_amd64.s`。`#ifdef GOEXPERIMENT_simd` 时，异步抢占保存、恢复向量寄存器按 CPU 选 AVX-512（`saveAVX512`/`restoreAVX512`，用 `VMOVDQU64` 存取 Z0–Z31 和 K0–K7）或 AVX2（`restoreAVX2`，`VMOVDQU` 存取 Y0–Y15），恢复之后都没有 VZEROUPPER。被抢占的协程恢复后 CPU 处在上半部分脏的状态，直到下一次有人执行 VZEROUPPER（运行时的大块 memmove/memclr 会）。不开 simd 时只存取 X0–X15（`MOVUPS`），没有这个问题。另外，开 simd 后运行时的 map 哈希改用 archsimd 写的 AES（`internal/runtime/maps/memhash_aes_simd.go`），只用 128 位。

影响（amd64 Cascade Lake，同一份代码只差开不开 simd，同核交替 12 轮）：完全不调用 `vec` 的 `RenderRowCells/Cell` 慢 27%、`AppendCell` 慢 16%，两者的汇编逐字相同；两边都加 `GODEBUG=asyncpreemptoff=1` 后差距消失（-0.1%、-0.03%）。写入类基准在 simd 构建下同样变慢（见 handoff 的性能一节），其中一部分是它。只有 AVX2 的 Intel 机器走 `restoreAVX2`，同样不清，推断也受影响，没有实测。arm64（Neon）、wasm 不涉及。AMD 的处理器对脏的上半部分没有 SSE 假依赖（推断，未在 AMD 上测）。

复现：

```sh
go test -c -o none.test .
GOEXPERIMENT=simd go test -c -o simd.test .
# 同一核上交替跑，各 12 轮以上
taskset -c 32 ./none.test -test.run '^$' -test.bench '^BenchmarkRenderRowCells$/^Cell$'
taskset -c 32 ./simd.test -test.run '^$' -test.bench '^BenchmarkRenderRowCells$/^Cell$'
# 对照：两边都加 GODEBUG=asyncpreemptoff=1，差距应消失
```

Go 修好后怎么验证：看 `preempt_amd64.s` 的 `restoreAVX512`、`restoreAVX2` 之后有没有 VZEROUPPER（或者运行时改成不在 simd 实验下存取 Y/Z 寄存器），再在带 AVX-512 的 Intel 上跑上面的复现：simd 构建的 `RenderRowCells/Cell` 和默认构建在噪声内一致，就是修好了。届时 handoff 里 simd 构建在 amd64 上的数字要重测。没有向 Go 报告（2026-12-10 用户定）。

### 实验特性的风险

`simd` 和 `simd/archsimd` 都要 `GOEXPERIMENT=simd`，API 还不稳定，Go 升级时类型名、方法名、CPU 特性的查法都可能变（Go 1.27 发布说明）。带 `goexperiment.simd` 标签的文件要随之调整；默认构建不依赖它，不受影响。升级 Go 后至少跑：四个目标（darwin/arm64、linux/amd64、wasip1/wasm、js/wasm）上 `GOEXPERIMENT=simd go vet ./...`（wasm 不编 SIMD 文件，但使用方可能用开了 simd 的构建），arm64 和 amd64 上两种构建的 `go test ./internal/vec ./internal/terminal ./internal/snapshot`，以及上面的复现。它们是纯 Go 加编译器内建函数，不需要 cgo，`CGO_ENABLED=0` 和 c-archive 照常能编。

使用方的选择（2026-12-10 用户定）：所有平台统一开 simd。vtcore 在 arm64 上用 Neon 的 `Widen`、`Low32`，amd64 上用 AVX2 的 `Low32`，wasm 上不用 SIMD（见上）；amd64 受上面的运行时问题影响，开 simd 后不调用 vec 的代码也变慢。

## 按 profile 编译（PGO）与内联

vtcore 自己不带 `default.pgo`，使用方的 WASM 客户端用自己的 profile 编译（`wasm/default.pgo`），其他平台的库以后可能也用。PGO 会把热的调用内联，而内联不总是更快：

- **`formatter.(*pageRun).plainASCII` 不内联（`//go:noinline`）。** 用使用方的 profile 编译时它被内联进 `PageFormatter.Append`（page.go 的纯文本快路径），查找变慢：M1 Pro 上 `SearchOutput` +4.8%、`SearchTyping` +2.7%，使用方原生客户端库的 `FindTyping` +14%。机制（已证实，看两份汇编）：`Append` 在调用处有约二十个值放在寄存器里，Go 的寄存器分配不会为一个循环把它们挪开，而是在循环头把循环要用的寄存器原来装的值重新装回，每一圈都执行：内联后 arm64 上每个格子多三次从栈读（循环里有 `append` 的 `growslice` 调用时是五次，加上把 n 存回栈）。不内联时调用处一次性存好它们，循环独占全部寄存器。另外先 `slices.Grow` 再按下标写，循环里不再调用任何东西，每个格子也少一次存 n。
- 结果（各 12 轮交替，Mann-Whitney；对改前、不开 PGO）：

  | 基准 | 平台 | 改前开 PGO | 改后 | 改后开 PGO |
  | --- | --- | --- | --- | --- |
  | SearchOutput | M1 Pro（arm64） | +4.80% | -11.29% | -13.20% |
  | SearchTyping | M1 Pro（arm64） | +2.72% | -7.77% | -10.90% |
  | SearchOutput | amd64（amd64） | +1.80% | -4.15% | -4.06% |
  | SearchTyping | amd64（amd64） | -1.40% | -2.88% | -3.59% |
  | SearchOutput | wasm（amd64 node） | -4.20% | -22.54% | -21.19% |
  | SearchTyping | wasm（amd64 node） | -3.60% | -19.50% | -20.55% |
  | TUIFrame | M1 Pro（arm64） | -9.92% | +0.19% | -9.81% |
  | TUIFrame | amd64（amd64） | -10.11% | -0.03%（不显著） | -10.24% |

  PGO 对 `TUIFrame` 的收益（约 -10%）不受影响。

复现（换 profile 或升级 Go 后重跑；同核交替至少 12 轮）：

```sh
go test -c -o nopgo.test .
go test -c -pgo=<使用方>/wasm/default.pgo -o pgo.test .
go build -pgo=<使用方>/wasm/default.pgo -gcflags='github.com/akazwz/vtcore/internal/formatter=-m' ./internal/formatter 2>&1 | grep plainASCII
# 两个 test 二进制交替跑 SearchOutput、SearchTyping、TUIFrame，开 PGO 的不应比不开的慢
```

## 还比 Rust 慢的写入项（2026-12-10）

amd64（Xeon Platinum 8259CL）上，`39496c3` 对 terminal-rs 的 vt：`WriteSGRHeavy` 1.25、`WriteUTF8Wide` 1.25、`TUIFrame` 约 1.15–1.18（之后的比值见下面“最终比值”）。下面是查到的和试过的，都在amd64单核上量。

**指令数和 IPC（`perf stat`，每次操作）：**

| 基准 | Go 指令 | Rust 指令 | 差 | Go 周期 | Rust 周期 | 差 |
| --- | --- | --- | --- | --- | --- | --- |
| WriteUTF8Wide | 377k | 332k | +13.5% | 106k | 86k | +22.7% |
| WriteSGRHeavy | 400k | 357k | +11.9% | 130k | 108k | +19.9% |

差距一半是多执行的指令，一半是 IPC 低（3.55 对 3.84，3.08 对 3.31）。按函数分（`perf record -e instructions`）：

- WriteUTF8Wide：解码两边相当（Go 92k，Rust 97k）；差在写格子，Go 236k、Rust 189k（`mixedRow` 及其周边对 `print_slice`）。
- WriteSGRHeavy：写格子相当（127k 对 129k）；CSI 解析 Go 多 30k（`CSIParams`、`untilGround`、`escapes`、`endCSI` 各自是函数，Rust 把 `csi_params` 等内联进 `until_ground`），SGR 样式 Go 多 22k（`sgr.Next` 和 `WithAttribute` 各是一次调用，Rust 把迭代器的 `next` 和 `with_attribute` 内联进 `set_attributes`）。

**已证实：约四成是没有内联。** 不改代码、只用这三项基准自己的 CPU profile 做 PGO（PGO 提高热调用的内联预算），12 轮交替：`WriteSGRHeavy` -9.3%、`WriteUTF8Wide` -6.6%、`TUIFrame` -6.3%，比值变成 1.13、1.17、1.10。Go 的内联预算（80 个节点）放不下这些函数，Go 的内部 ABI 没有被调用者保存的寄存器，循环里每次调用都要把活着的值存到栈上再取回。库不能带 PGO profile（`go build` 只读主包的 `default.pgo`），这部分只有使用方用 PGO 编译时才拿得到。

**手工去掉调用：** CSI 的入口字节和参数一次处理完（`Parser.StartCSIParams`，`untilGround` 不再为入口、参数各转一圈状态分派），12 轮交替保留了：`WriteSGRHeavy` amd64 -3.6%、M1 Pro -3.7%，`WriteScrollbackFull` -2.5%、-3.8%，`TUIFrame` -1.2%、-1.4%；amd64 `WriteASCII` +1.1% 是布局（它跑到的函数两份机器码逐字相同，它不经过 `untilGround`），M1 Pro 上持平。下面几种量过没有更快（8 轮交替，对当时的 HEAD），没有保留：

| 做法 | 结果 |
| --- | --- |
| SGR：单个参数的属性查表（`NextSimple`，内联进循环），`Style` 按指针就地改 | `WriteSGRHeavy` +0.7%，指令 +4.5k/次：就地改每个属性都读改写内存，原来按值在寄存器里 |
| 文字找 ESC：前 8 字节先按字比较，再调 `IndexByte` | SGR -0.9%，`WriteASCII` +0.55%，`TUIFrame` +0.3% |
| `mixedRow`：上一个字符和计数按值传、`r.cells` 提到参数 | `WriteUTF8Wide` +1.1%，`TUIFrame` +4.7% |
| `mixedRow`：循环里不调用（样式不同时退出循环，由外层 `swapStyle` 后续上） | `WriteUTF8Wide` +0.1%（不显著），`TUIFrame` +5.2% |
| `scanRow`：取键的函数值换成移位和掩码的表达式（消掉每格一次间接调用） | `TUIFrame` +3.6% |

`TUIFrame` 对布局敏感，无关的改动常让它变 ±4%。

**剩下的差距按指令种类分（`StartCSIParams` 之后，amd64核 38）。** 读写次数是硬件计数（`mem_inst_retired.all_loads`、`all_stores`），调用和边界检查是按指令采样（`perf record -e instructions:u`）、把每个采样地址对回反汇编后数的：`call`/`ret`，以及跳向 `runtime.panicIndex` 一类调用（Rust 是 `ud2`）的条件跳转。每次操作：

| 基准 | 指令 Go / Rust | 周期 Go / Rust | 读 Go / Rust | 写 Go / Rust | call+ret Go / Rust | 边界检查跳转 Go / Rust |
| --- | --- | --- | --- | --- | --- | --- |
| WriteUTF8Wide | 377k / 332k | 106k / 86k | 81k / 72k | 40k / 25k | 3.0k / 1.7k | 5.4k / 0 |
| WriteSGRHeavy | 387k / 357k | 125k / 103k | 83k / 82k | 54k / 47k | 11.6k / 5.7k | 3.3k / 0 |
| TUIFrame | 2909k / 2536k | 1095k / 945k | 670k / 547k | 457k / 399k | 90k / 16k | 见“还比 Rust 慢的写入项”：每格约 20 次调用 Rust 全内联（已证实一部分），写和边界检查（推断）；M1 上 `AppendCell` 一侧已收回，剩下的没有再拆 |

逐项对到机制上（边界检查每次连同前面的比较算两条指令）：

- **WriteUTF8Wide**（指令差 45k）：多出的写 15k，几乎都在 `mixedRow`：按采样，`mixedRow` 每个字符写 23 次，Rust 的 `print_slice` 6.8 次。一部分是每圈经指针写回批的状态（上一个字符、计数：`mov %r15,(%r9)`、`mov %r11w,0x8(%r9)`）：Go 不把循环里地址不变的内存提升到寄存器，LLVM 的 LICM 会；另一部分是热路径上的溢出写：循环里冷路径有调用时，溢出要放在支配那条路径上重装的位置，就落在了热路径上。边界检查约 11k，调用 1.3k。合计约 27k，六成。读没有多在栈上（栈读 Go 33k、Rust 40k），所以“循环头每圈重装”在这一项不是主因。
- **WriteSGRHeavy**（指令差 29k）：调用多一倍（每个 SGR 序列约 23 次对 11 次：`sgr.Next`、`WithAttribute`、`endCSI`、`escapes` 都超出内联预算），call+ret 6k；写多 6k；边界检查约 6.6k。合计约 19k，三分之二；读两边持平。
- **TUIFrame**（指令差 373k）：调用是 Rust 的 5.6 倍，每次操作多约 37k 次调用，每格约 20 次：`AppendCell`、`Style.set`、`fillStyle`、`scanRow` 的取键都是调用，Rust 把它们全内联进 `tui_frame`（三分之一的采样在这一个函数里）。call+ret 74k、边界检查约 42k、写多 58k，合计约 174k，接近一半；另有读多 124k，按采样不在栈上，没有归到具体机制。

**判断（amd64，Go 1.27.5）：**

- **已证实是 Go 编译器的上限：内联。** 同一份代码只放宽热调用的内联预算（PGO）就快 6–9%，四成差距；库带不了 profile；手工合并调用试了六种，只有 CSI 一种更快（-3.6%），其余合进来的值又被溢出到栈上或写回内存（下一条）。
- **推断是 Go 编译器的上限：循环里的内存和溢出。** Go 的 SSA 不做循环内内存到寄存器的提升（LICM scalar promotion），溢出的位置受冷路径上的调用牵制，内部 ABI 没有被调用者保存的寄存器。按上表，它们和调用、边界检查一起解释了 UTF8Wide 六成、SGR 三分之二、TUIFrame 一半的多余指令。“推断”是因为这是按指令数归因，没有逐项改掉再量。
- **没有试过的写法：边界检查。** Go 的检查只有 `prove` 能证明下标在范围内时才消掉，Rust 的热路径上一个也没有。可以试先切好长度的切片（`s = s[:n]`）和提示性的 `_ = s[n-1]`，按上表最多值 2–4% 的指令。这一项不算上限。
- **还没有对上的：** TUIFrame 硬件计数多 124k 次读，但按指令采样，带内存读的指令两边相当（Go 约 650k、Rust 约 700k），所以多出的读不是多出的指令。下一个要查的机制是一条指令读多次的块拷贝和清零（`runtime.memmove`、`memclrNoHeapPointers` 里的向量指令和 `rep movs`）；另外三项的 IPC 都低一些（多出的周期比多出的指令还多），原因未查。按协调的要求，这一轮到此为止，不再改写。

复现：`.local` 下的 `mix.sh`（每个基准的 `perf stat` 和按指令种类分类）、`classify.py`（采样地址对回 `objdump` 的反汇编，位置无关的 Rust 二进制按 mmap 基址和文本段的虚拟地址差换算），都已随工作树删除；方法如上，重做只需 `perf record -e instructions:u` 加 `perf script -F ip --show-mmap-events`。

## M1 上的差距（2026-12-10）

上一轮的表里，M1 Pro 上有六项比 amd64 差得多（`AppendCell`、`Cell`、`SnapshotEncodeDecode`、`SnapshotEncodeFull`、`ReadCompressedScrollback/Snapshot`、`TUIFrame`）。这一轮在 M1 Pro 上用 `sample(1)` 剖析 Go 和 Rust，把每个函数的自身时间按每次操作折成微秒，对照着看。Go 的 pprof 在 macOS 上不能用：89% 的采样落在 `runtime.kevent`（刚做完系统调用的线程），热循环一次都采不到。

**CRC32C（快照的校验和），已证实是主要原因。** 上一轮的结论“不是 CRC”只核对了两边都用硬件指令，没有核对并行度：
- Go 1.27.5 标准库 `hash/crc32` 在 arm64 上是一条串行的 `CRC32CX` 依赖链（`crc32_arm64.s`），M1 上 8.6 GB/s；amd64 上标准库是三路交错的 SSE4.2。
- terminal-rs 两个平台都是三路（`crates/vt/src/snapshot/crc.rs`）。
- 改前 `SnapshotEncodeFull` 里 CRC 占 Go 0.59 ms、Rust 0.27 ms；`ReadCompressedScrollback/Snapshot` 里占 0.58 ms 和 0.20 ms。

现在走 `internal/crc32c`，256 字节以上分两种构建：
- **simd 构建**用 PMULL 折叠：`archsimd` 的 `CarrylessMultiplyEven/Odd`，8 条 128 位通道、每步 128 字节，最后 16 字节用 slicing-by-8 表收尾。8 条通道必须写成 8 个变量，因为向量的数组会留在内存里。微基准 44.8 GB/s（4 KiB：100 ns 对标准库 483 ns）。
- **默认构建**把 504 字节分成三段 168 字节，依次调用标准库，靠乱序执行让三条链重叠，再用移位表合并：12.9 GB/s。段长试过 64、512、1344 字节，分别是 9.2、10.4、9.3 GB/s。
- 两种构建里都是只有 arm64 走这条路，别的架构直接调标准库，`Update` 内联后和原来的代码相同。

**格子的扫描和打包**（`SnapshotEncodeFull`、`ReadCompressedScrollback/Snapshot`）：
- `page.Used` 原来把 8 格的或写成一条链，编译器照写的顺序算，每次或都要等前一次。现在写成树，每步 16 格，从一个只查一次边界的窗口取。
- arm64 的 `vec.low32SIMD` 原来每个向量查四次边界，现在每步 16 个字只查一次。
- lz4 的 `copyMatch` 在周期是 1、2、4、8 字节，或者 offset 至少 16 字节时，每步拷 16 字节：原来每 8 字节 9 到 15 条指令，大半是边界检查。

**读渲染行的格子**（`AppendCell`、`TUIFrame`）：
- `AppendCell` 对纯 ASCII 的格子（没有样式、背景、别的码点，`page.Cell.PlainASCII`）不调用任何函数。三个字符串字段已经为空时就不再写：写字符串要查写屏障。
- 其余的格子不再先把整个 80 字节的 `Cell` 清零，直接调用 `Style.set`。
- `Style.set` 改成没有分支：TUI 的一帧里颜色的种类逐格变化，按颜色分支的话分支预测不住。
- 渲染状态找相同样式的连续格子时，用掩码比较，不再每格调用一个函数值（Go 内联不了函数值的调用）。

**SnapshotEncodeDecode：GC 周期，已证实。** 这一项每次操作解码出一个新终端（约 424 KB，其中一页 365 KB）再丢掉：
- Rust 在 drop 时就释放；Go 要等 GC 发现它们是垃圾。
- M1 Pro 上平均每 4.6 次操作一次 GC（`gctrace`：5000 次 1092 次），每次的墙钟约 0.16 ms，摊到每次操作约 35 µs。
- 少了 GC 就接近 Rust：`GOGC=off GOMEMLIMIT=256MiB`（2 万次操作只 36 次 GC）时 89.7 µs，默认时 131 µs，Rust 79 µs。
- GOMAXPROCS 越大越慢（1：111 µs，4：115 µs，8：125 µs，10：131 µs）。推断空闲 P 上的 GC 工作线程和唤醒（`sample` 里的 `__psynch_cvsignal`、预抢占信号 `__pthread_kill`/`_sigtramp`）占了这部分。
- 剩下的约 10 µs 是推断，没有拆开量：Go 分配大对象的路径本身就贵。对照的微基准（`.local/gcmicro`）里，每次分配 365 KB、写一遍、丢掉，Go 18 µs，C 的 malloc 加 memset 加 free 是 7.7 µs，Go 复用同一块内存 7.7 µs；amd64 上是 30、9–12、11 µs，比例相近。所以分配本身在 darwin 上不比 Linux 更差，M1 上的差距来自 GC 周期的次数乘每次的固定开销。
- 任务里提到的 darwin `madvise` 路径没有得到证实：`madvise` 在 `sample` 里每次操作只有 0.9 µs。

### 试过、没有留下的

- **lz4 解码时 `ip` 传值、恢复压缩页时不先清零目标**（复用的内存反正会被 `readRaw` 全部写过）：`sample` 里 `memclr` 不见了，但 M1 上 `ReadCompressedScrollback/Snapshot` 3134 → 3129 µs，没有变化。推断目标页第一次被写到的代价只是从 `memclr` 挪到了 `readRaw`、`memmove` 身上。没有提交。
- **把 `Cell` 拆成可内联的快路径加慢路径**：
  - 快路径只处理纯 ASCII，也要 109 的内联代价，超过 80 的预算：调用慢路径一次就记约 57。
  - 拆成两个不内联的函数后更慢（7082 对 6565 ns）：慢路径的 80 字节结果先写进临时位置，再拷进返回槽，Go 没有返回值优化。
- **`Cell` 里直接判断 ASCII，不调 `cellText`**：6781 对 6562 ns，更慢，原因没有查。`Cell` 保持一个函数，只换了没有分支的 `Style.set`（12 轮里持平）。

## 最终比值（2026-12-11，`e3b701e`）

Go/Rust 耗时比，小于 1 是 Go 快。vtcore `e3b701e`（默认构建 / `GOEXPERIMENT=simd`；测的是变基前的 `7929717`，代码相同，只是不含 `b81842f` 的压缩改动），terminal-rs `c382c6d`（`cargo bench`，benches/vt.rs）。

- **M1 Pro**（Apple M1 Pro，单核串行，单核独占）是参照：Go 改前、Go 改后和 Rust 逐项交替，**只跑了 3 轮**。机器上有三个 agent 排队等锁，协调方要求就此收尾。其中 14 项（快照 7 项、`Cell`、`AppendCell`、`TUIFrame`、`RenderStateUpdatePartial`、`SearchOutput`，加对照 `WriteASCII`、`WriteSGRHeavy`）是 3 轮，其余 8 项只有 2 轮。3 轮时 Mann-Whitney 的下限是 p=0.10，到不了 0.05；表里改善的各项都是改后每一轮都快于改前每一轮。
- **amd64**（Xeon Platinum 8259CL，核 32–39 各跑一部分基准，`GOAMD64=v1`）：Go 改后和 Rust 交替 12 轮。simd 构建一列是同机另一组 12 轮（改前对改后）的中位数除以 Rust 的中位数。
- `SnapshotDecodeFull/CompressHistory`、`CompressScrollback` 两行沿用压缩那边（`b81842f`）的数和说明：这一批测量时还没有那次压缩的改动。几何平均里这两项用的是这一批测到的、改动前的压缩。
- **wasm** 一列仍是 `03bb6d3` 的比值，方法见上一版。这一批对改前在 amd64 机器上的 node 上交替 12 轮：`AppendCell` -16.0%、`TUIFrame` -5.9%、`ReadCompressedScrollback` 三项 -3.1% 到 -4.1%。`WriteUTF8Wide` 在 12 轮里 +1.3%（p=0.026），单独复核 24 轮是 +0.56%（p=0.45，不显著）。没有别的显著变慢的项。

| 基准 | M1 Pro | amd64 | wasm（amd64） | 还大于 1 的原因 |
| --- | --- | --- | --- | --- |
| WriteASCII | 1.14 / 1.08 | 1.05 / 1.13 | 2.83 | 逐格的类型转换循环 Rust 自动向量化，Go 不向量化（simd 构建用 archsimd 补回一部分）；Cascade Lake 对代码对齐敏感（见 handoff“性能第二轮”） |
| WriteUTF8Wide | 1.23 / 1.22 | 1.23 / 1.25 | 3.39 | 见上一节：内联（已证实约四成），循环里的写和溢出、边界检查（推断） |
| WriteSGRHeavy | 1.31 / 1.31 | 1.22 / 1.22 | 3.33 | 同上 |
| RenderStateUpdatePartial | 1.19 / 1.19 | 1.14 / 1.17 | 3.23 | 未查 |
| RenderRowCells/Cell | 1.14 / 1.14 | 0.74 / 0.84 | — | 每格一次不能内联的调用，80 字节的结果经内存返回：只处理纯 ASCII 的快路径也要 109 的内联代价，超过 80 的预算（已证实，`-m=2`）；Rust 整个内联进循环 |
| RenderRowCells/AppendCell | 1.05 / 1.05 | 0.69 / 0.69 | — |  |
| SnapshotEncodeDecode | 1.65 / 1.59 | 0.66 / 0.65 | — | M1 上是 GC 周期：每 4.6 次操作一次、每次约 0.16 ms 墙钟（已证实，见上一节）；少了 GC 时 89.7 µs 对 Rust 79 µs，剩下的推断是大对象分配 |
| WriteSmallChunks/15 | 1.09 / 1.10 | 1.07 / 1.10 | 2.90 | 每段文字的固定开销（`stream.Handler` 接口调用不能内联、每次打印的批次准备），没有单一热点 |
| WriteSmallChunks/4096 | 0.90 / 0.90 | 0.98 / 0.99 | 2.45 | 同上 |
| WriteScrollbackFull | 1.21 / 1.18 | 1.06 / 1.13 | 3.17 | 同 WriteASCII，加上滚动时新页的清零 |
| WriteTUIRedraw/Whole | 1.27 / 1.26 | 1.13 / 1.13 | 3.04 | 同 SGR、UTF8Wide（写入路径的调用和内联） |
| WriteTUIRedraw/15 | 1.30 / 1.30 | 1.16 / 1.33 | 3.25 | 同上；amd64 simd 构建 +15%，推断是 Go 运行时异步抢占后不做 `VZEROUPPER`，开 simd 后 Intel 上不走 SIMD 的代码也变慢（使用方的开发记录里记过） |
| TUIFrame | 1.32 / 1.32 | 1.14 / 1.14 | 3.19 | 见“还比 Rust 慢的写入项”：每格约 20 次调用 Rust 全内联（已证实一部分），写和边界检查（推断）；M1 上 `AppendCell` 一侧已收回，剩下的没有再拆 |
| SnapshotEncodeFull | 1.53 / 0.98 | 1.08 / 0.95 | — | 默认构建：CRC 只能三段调用标准库（12.9 GB/s，Rust 三路约 20 GB/s），Go 没有 CRC32C 的内建函数，不写汇编交错不了（Go 标准库的上限）；网格的扫描和打包 M1 上仍比 Rust 的 `encode_grid` 多约 300 µs，没有再拆 |
| SnapshotDecodeFull/Plain | 1.04 / 0.94 | 1.24 / 1.23 | 1.94 | 新页的清零：Go 的 `make` 对回收来的大块内存总要清零，没有公开的不清零分配；Rust 的 `alloc_zeroed` 直接拿内核清好的页。每页约 5 次分配（切片式的页） |
| SnapshotDecodeFull/CompressHistory | 1.15 / 1.15 | 1.29 / 1.27 | 2.32 | 同上，加 lz4 压缩。`03bb6d3` 之后压缩改了（见下面“LZ4 压缩在默认构建里的上限”）：本项改前改后 M1 Pro -6.8%（simd 构建 -6.3%）、amd64 -8.9%（-12.1%），amd64 上对 Rust 另量 1.13（1.07）；M1 Pro 上没有另量对 Rust 的比值，按改前改后的变化推算约 1.07 |
| ReadCompressedScrollback/Snapshot | 1.34 / 1.16 | 1.15 / 1.12 | — | 同上，加 lz4 解压：两边算法相同，M1 上 Go 慢约 25%，推断是边界检查和 `copyMatch` 不能内联，没有再拆 |
| ReadCompressedScrollback/Text | 0.87 / 0.87 | 1.00 / 1.02 | — | |
| ReadCompressedScrollback/SelectedText | 1.00 / 1.00 | 1.11 / 1.11 | — | 未查 |
| CompressScrollback | 1.12 / 1.12 | 1.27 / 1.27 | — | lz4 压缩。`03bb6d3` 之后压缩改了（同上）：M1 Pro -11.9%（simd 构建 -10.1%）、amd64 -13.9%（-20.4%），amd64 上对 Rust 另量 1.07（1.005）；M1 Pro 推算约 0.99 |
| SearchTyping | 0.97 / 0.97 | 1.12 / 1.13 | — | amd64 上未查 |
| SearchOutput | 0.89 / 0.89 | 0.79 / 0.80 | — | |

几何平均：M1 Pro 1.15（simd 构建 1.11；改前 1.20、1.19），amd64 1.04（1.06；改前 1.07、1.08），wasm 17 项 2.99（`03bb6d3`）；其中 5 项是 wasm 才有的负载，不在表里：`FillScrollback` 3.51、`SnapshotReload10` 2.37、`Feed/seq15` 3.45、`Feed/tui15` 3.93、`Feed/log4096` 3.19。比 Rust 快的：M1 Pro 4 项（simd 构建 6 项），amd64 5 项，wasm 没有。

**两台机器分歧很大的几项**（`AppendCell`、`Cell`、`SnapshotEncodeDecode`、`SnapshotEncodeFull`、`ReadCompressedScrollback/Snapshot`、`TUIFrame`）在上一节“M1 上的差距”里剖析过。上一版说“不是 CRC”，这是错的：那时只核对了两边都用硬件指令，没有核对并行度。

**这一批在amd64 simd 构建上变慢的项**（12 轮，p<0.05）：
- `WriteASCII` +7.1%：它走的函数（terminal、stream、parser、vec、screen、page 的写入部分）改前改后的机器码逐条相同，只有地址不同（已证实，`go tool objdump` 去掉地址后逐行比）。同一机器的默认构建是 -6.7%。归因于代码对齐是推断，见 handoff“性能第二轮”里的 Cascade Lake。
- `WriteUTF8Wide` +1.4%、`RenderStateUpdatePartial` +0.7%、`SearchOutput` +0.3%：默认构建上分别是 -1.1%、-2.1%、-0.6%。
- `Cell` +0.9%：默认构建 -0.6%，M1 Pro 持平。它调用的 `Style.set` 改成了没有分支的写法，这一项可能是真的；没有再拆。
- `ReadCompressedScrollback/Text` +3.7%：默认构建 +2.7%，不显著。同一条解压路径上的 `SelectedText` 是 -5.3%，推断是布局。

**wasm 的 2–4 倍**：Go 的 wasm 后端把 Go 的栈放在线性内存里（`REG_SP`），每个调用之后插一个恢复点、函数入口按 `PC_B` 用 `br_table` 分派，为的是在没有栈切换的 wasm 上做 goroutine 切换（`cmd/internal/obj/wasm/wasmobj.go`，Go 1.27.5）；也没有 wasm 的 SIMD128（`simd/archsimd` 不支持 wasm）。Rust 编成的是普通的 wasm 函数，值在 wasm 的局部变量里。机制在源码里已证实；它占差距的多少没有量（wasm 没有 CPU 剖析器），所以是推断的 Go 编译器上限。

**上限清单：**

| 机制 | 涉及的项 | 程度 |
| --- | --- | --- |
| 内联预算（80 个节点）放不下热调用，库带不了 PGO profile | SGR、UTF8Wide、TUIFrame、TUIRedraw、SmallChunks、`Cell` | 已证实（PGO 不改代码收回约四成；手工合并调用六种只有一种更快） |
| 循环里不把内存提升到寄存器（无 LICM scalar promotion）；冷路径的调用把溢出写拖到热路径；内部 ABI 没有被调用者保存的寄存器 | UTF8Wide、SGR、TUIFrame | 推断（按指令种类归因，没有逐项改掉再量） |
| 不自动向量化逐格的循环 | WriteASCII、WriteScrollbackFull | 推断（simd 构建用 archsimd 补回一部分，默认构建不能用） |
| `make` 总要清零，没有公开的不清零分配 | 快照解码、WriteScrollbackFull | 已证实（handoff“性能第二轮”：解码时间约四分之一是清零） |
| wasm 后端的栈在线性内存里、每个调用一个恢复点；没有 SIMD128 | 全部 wasm 项 | 机制已证实，占比推断 |
| GC 回收丢掉的结果：Rust 在 drop 时释放，Go 每 4.6 次操作一个 GC 周期，darwin 上每次约 0.16 ms 墙钟 | M1 上的 `SnapshotEncodeDecode` | 已证实（`gctrace`；GC 很少时 89.7 µs 对 131 µs）；剩下约 10 µs 归到大对象分配是推断 |
| 标准库的 CRC32C 在 arm64 上是单链，默认构建里不能用 SIMD 或汇编交错 | 默认构建的快照编码、解码 | 已证实（三段调用标准库 12.9 GB/s，PMULL 44.8 GB/s，Rust 三路约 20 GB/s） |
| 运行时异步抢占后不做 `VZEROUPPER` | amd64的 simd 构建（TUIRedraw/15 +15%、Cell +12%） | 机制已证实（Go 运行时 `preempt_amd64.s`，使用方的开发记录里记过 Intel 上的代价）；这两项归到它是推断 |

**不算上限、还没查的：**
- M1 上 `TUIFrame` 剩下的约 40 µs；
- 快照编码里网格的扫描和打包（M1 上比 Rust 的 `encode_grid` 多约 300 µs，推断有一部分是内存带宽）；
- lz4 解压的主循环（M1 上慢约 25%）。

这三项都是协调方要求收尾时停下的，不是查过之后认定的上限。另外：两台机器上的 `RenderStateUpdatePartial`、`ReadCompressedScrollback/SelectedText`；amd64的 `SearchTyping`。lz4 压缩那两项归压缩那边。

## 公开接口

实现都在 `internal/`，根包 `vtcore` 只有值类型、迭代器和回调。现在有：

| 内容 | 接口 |
| --- | --- |
| 写入 | `Terminal.Write`，`io.Writer`，任意切分，总是处理完、没有错误 |
| 改尺寸 | `Terminal.Resize(Size)`，尺寸不合法返回 `ErrInvalidSize` 且什么都不变 |
| 读屏幕 | `Rows(Area)` 给出 `Row`，`Row.Cells()` 给出值类型 `Cell`；`Text`、`Cursor`、`Mode`、`Palette`、标题、工作目录、程序选的鼠标指针形状 `MouseShape`（编号同 Ghostty 的 C 接口，`String` 给 CSS 名）；视口滚动、`Scrollbar`、`ScrollRow`、`ScrollPrompt` |
| 回复和事件 | `Events` 结构的函数字段：`Reply`、响铃、标题、工作目录、通知、改尺寸请求、暂停绘制、重置、`ClipboardWrite`、`ClipboardRead`、`Drop`、`Drag`。空字段什么都不做（剪贴板读默认拒绝、写默认忽略）。`ClipboardRead` 可以先回答 `ClipboardPending`，之后用 `Terminal.AnswerClipboardRead(id, 结果)` 回答（请求的 `ID` 每个终端递增，至多 16 个等待） |
| 输入 | `AppendKey`（按程序要的协议编码按键，`Keyboard` 说明键盘是否 Mac 的）、`AppendMouse`（按程序要的模式和格式编码鼠标，`Mouse` 记着窗口像素尺寸、内边距、上次报告的格子和按下的按钮）；`Paste`、`Focus`、`SetVisible`、`DropInput`、`DragInput` 改终端状态，经 `Reply` 发出；`PromptClick` 给出在提示符里点击移动光标要发的字节（照 Ghostty 应用的 `Surface.maybePromptClick`，是否普通点击由调用方判断）。键、修饰键、按钮是 `internal/input` 的别名，键常量由 `keys.go` 列出，测试核对与内部一致 |
| 选择与手势 | `Select`、`SelectWord`、`SelectLine`、`SelectOutput`、`SelectAll`、`ClearSelection`、`HasSelection`、`Selection`、`SelectedRange`、`SelectedText`；`SelectionGesture`（点击/双击/三击/拖拽/自动滚动/Force Click） |
| 搜索 | `NewSearch`、`Search`（`Feed`、`Tick`、`Run`、`Status`、`Matches`、`ViewportMatches`、`Select`、`SelectedMatch`、`Close`） |
| 应用的身份 | `Options.Name`（XTVERSION）、`TerminfoName`（XTGETTCAP 的 TN）、`Attributes`（DA1/DA2/DA3）、`GraphemeClusters`（mode 2027 默认开，重置后也开，同 Ghostty 应用的默认）；`Terminfo` 给出 XTGETTCAP 依据的 terminfo 源码 |
| 颜色与外观 | `Options.Colors` 与 `SetColors(Colors)` 设默认前景、背景、光标色和调色板（nil 为未设：查询不回答；调色板 nil 为 xterm 默认）；程序用 OSC 4/10/11/12 改过的保留，重置回到新的默认；`DefaultColors` 读回默认值。`SetColorScheme(ColorScheme)` 回答 `CSI ? 996 n`，变化时若程序开了 mode 2031 经 `Reply` 推送 `CSI ? 997 ; Ps n`（对应来源里由界面层在外观变化时发送的报告）。`GeneratePalette` 按主题的 16 色和前景、背景在 CIELAB 里插值生成 256 色 |
| 增量渲染 | `NewRenderState`、`RenderState`（`Update`、`Clean`、`Dirty`、`Row`、`AllRows`、`Colors`、`Cursor`、`SetOverscan`、`ImagePlacementsGeneration`） |
| 快照 | `Terminal.EncodeSnapshot`、`DecodeSnapshot`、`NewSnapshotDecoder`（`Ready` + `Next` 增量恢复历史和图片负载，自动保留和回放未完成控制序列的 continuation）；`SplitSnapshot` 把图片像素从快照里拿出来另发（`SnapshotImage`：`Record`、`RecordHead`、`Pack`，`EncodeSnapshotSplit` 交出的还带图的传输号 `Transmission`），`Terminal.EncodeSnapshotSplit` 直接编出不含像素的快照、交出像素本身（不拷贝），解码器的 `Apply` 收一条像素记录、`Fill` 用调用方已有的像素补上、`Pending` 问某一帧是否还在等、等多少字节 |
| 图片的像素 | `Terminal.ImageFrames` 列出两屏图片中像素已在的每一帧（不拷贝）；`Events.ImageEdit` 在命令动一张已存图片的像素或帧之前告知是哪一张（屏、id、传输号；合成、编辑帧、删帧，像素未到时这些命令会失败） |
| 图片与字形 | `Options.KittyImageLimit`（默认 0 禁用，按需设 `DefaultKittyImageLimit` 开启）、`ImageLimits`（默认只允许直接传输）、`DecodePNG`；`Image`、`Images`、`ImagePlacements`、`ImagesGeneration`。`Options.EnableGlyphs`（默认关闭）开启后可通过 `Glyph`、`GlyphCodepoints`、`ClearGlyphs` 读取自定义字形 |

- **并发**：不并发安全，读也不行；调用方用一把锁包住所有方法以及 `Rows` 的结果的使用。事件在 `Write`、`Resize` 里同步调用，这时锁已经拿着，可以读终端；再调用 `Write` 或 `Resize` 会立刻崩溃，而不是悄悄重入。
- `Row` 只在终端改变之前有效。`Cell` 是拷贝，随时有效。
- 粘贴默认只支持纯文本；剪贴板回调为空时写入忽略、读取按来源拒绝；图片上限默认为 0、字形协议默认关闭，均需由调用方显式打开。
- `XTVERSION` 在根包回答 `vtcore`。`internal/terminal` 没有配置时与来源一样回答 `libghostty`。
- `CSI 18 t` 等在像素大小未知时报告 0。

内部的 `terminal.Handler` 是完整的：来源的 `Effects` 是函数字段，参数里没有处理器（闭包自己带）。剪贴板的回答在来源里是调用 `reply`，为的是内存的有效期；Go 里是回调的返回值，零值是拒绝，与来源“没有回答”相同。因此“回答两次”不存在。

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
| OSC 22 不带名字时，程序在报告鼠标就回到箭头（`default`），否则回到文字光标；完全重置回到文字光标 | 照 Ghostty 应用（`termio/stream_handler.zig` 的 `mouse_shape_reset` 和 `fullReset`），根包是给应用用的；libghostty-vt（`stream_terminal.zig`）总是文字光标，重置不动它。用例 `TestMouseShape` |
| 剪贴板读可以晚些回答：回调返回 `clipboard.Pending`，之后 `Handler.AnswerClipboardRead(id, 结果)` 写出与当场回答逐字节相同的回复（要记住的授权也在这时记下）。记下回答要的：位置、结束符；OSC 5522 还有元数据的 id、请求的类型、是否要列表、密码。至多 16 个等待，再来的当场回答（5522 为 `EBUSY`，OSC 52 为空），不调回调、不用掉一次性授权；完全重置不丢掉等待的读 | libghostty-vt 只能在回调里同步回答，没回答就当空剪贴板或 `EPERM`；Ghostty 应用读剪贴板、问过人之后才回答（`Surface.zig` 的 `completeClipboardReadOSC52`、`completeKittyClipboardRead`），重置也不丢请求。用例 `TestClipboardReadAnsweredLater`（每种请求和结果，与当场回答对照）、`TestClipboardReadsThatWait`、`TestClipboardReadGrantedLater`、`TestKittyReadPending` |
| OSC 命令返回拷贝 | Go 里避免引用会被改写的缓冲区 |
| 颜色的幂、立方根用 `float64` 计算再转 `float32`，并阻止乘加合并 | 各平台结果一致；与来源可能差最后一位，待比对 |
| OSC 52 等命令结束后释放超过 64 KiB 的缓冲区 | 来源由分配器释放 |
| 重排或移行时，一行需要的样式、链接或字素比一整页能放的还多，就丢掉放不下的，文字保留 | 来源在重排时崩溃（`moveLastRowToNewPage` 的 `@panic`），移行时也是丢掉。用例 `TestReflowRowAboveMaximumCapacity` |
| 字素表、链接表和链接集合用别的散列函数 | 来源在 WebAssembly 上也不用 Wyhash；顺序不可见。样式的散列照来源，已核对 |
| 压缩的是按切片序列化的字节，不是整块内存 | 见“页压缩”。编码长度与来源不同，只影响内存统计 |
| 快照多一种记录：打包的图片像素（标签 `0x7601`，`internal/snapshot/pack.go`），`PackSnapshot` 把原样的像素记录换成它，解码器两种都认 | 来源的快照里图片是解码后的原样像素：Retina 屏上一张全屏照片 30.9 MB，经网络的连接用 DEFLATE 最快档也还有 13.7 MB、服务端每张约 195 ms（2026-12-19，M1 Pro）。每行按 PNG 的 Sub 滤波、不透明图去掉 alpha 再 DEFLATE 后是 7.75 MB，和它的 PNG 一样大；打包 105 ms，编 PNG 最快档要 486 ms，解开 111 ms。滤波一次四个像素、按字整体算（`subfilter.go`），逐字节时滤波 9 ms、还原 13 ms（M1 Max），比 DEFLATE 一张白底图还慢。编码器照来源，从不写这种记录，默认输出和来源逐字节相同；`PackSnapshot` 是对字节的变换，使用方可以在终端的锁外做。来源的规矩是新记录要能跳过，跳过它图就一直等像素，所以只给知道它的解码器（使用方的观看者）用；来源的解码器读它，文字照常，图是空的。terminal-rs 要做同样的记录和变换。用例 `TestAPackedSnapshotRestoresTheSame`、`TestSubFilterRoundTrips`、`TestAPackedPayloadThatDoesNotFitIsRefused` |
| 快照的图片像素可以拆出来另发（`SplitSnapshot`，`internal/snapshot/split.go`）：拆出的头只到 `READY` 之后的历史，不含像素记录（标签 9 和 `0x7601`）；解码器 `Apply` 收一条像素记录，`Fill` 收调用方从别处拿到的像素，`Pending` 问一帧还等多少字节 | 来源的快照一次带全所有像素，观看者要等几 MB 的图片都到了才看得见文字；拆开后文字先到，像素随后按流量控制分块到，观看者已有的（按内容的散列）不再发。头本身就是一份合法的快照（来源的解码器读它，图片一直等像素），像素记录与原快照里的逐字节相同，`Apply` 的规则与 `Next` 里收像素的一样：图片还在、传输号不晚于 `READY`、帧还在等、长度相等才收，否则拒绝且什么都不变；没有像素记录的快照原样返回不拷贝。`EncodeSnapshotSplit` 编出的头与拆出的逐字节相同，交出的记录也相同（`RecordHead` 加像素就是整条记录）。terminal-rs 要做同样的拆分、编码和三个方法。用例 `TestASplitSnapshotRestoresTheSame`、`TestASnapshotEncodedSplitIsTheSnapshotSplit` |
| `EncodeSnapshotSplit` 交出去的像素，终端此后不再写：之后合成、编辑帧时先拷一份，写进副本（`Image.ShareFrame` 记下交出，`writableFrame` 写前拷贝；记号跟着缓冲走，删掉帧 1、帧 2 补上来时一起带过去） | 来源原地改像素。交出去不拷贝，使用方（它的发送方）就能在终端锁外读、算散列、打包、分块发，终端照常往下走；只有交出后真被改的那一帧拷一次，没被改的从不拷。要是在锁里把像素拷进快照，一张全屏照片 31 MB 热内存 3 ms、冷内存 19 ms，都挡在观看者的文字前面。terminal-rs 要有同样的保证（例如像素放在 `Arc<[u8]>` 里，写前 `Arc::make_mut`）。用例 `TestASnapshotEncodedSplitIsTheSnapshotSplit`（四种改法：改图片本身、改动画帧、合成进一帧、删掉帧 1 后再改补上来的那帧；去掉拷贝或删帧时不带记号都会失败） |
| `Terminal.ImageFrames` 列出像素已在的帧（帧 1 是图片本身，2 起是动画的帧），`Events.ImageEdit(altScreen, id, transmission)` 在 `a=f`、`a=c`、`a=d` 的 `d=f/F` 动到一张已存图片时调用，不管命令成不成；`EncodeSnapshotSplit` 交出的每帧像素带它那张图的传输号（`SnapshotImage.Transmission`） | 使用方（它的服务端）要知道观看者那边哪些像素可以不再发：同一张图的像素没被改过就是同一份，按（屏、id、传输号、帧、改动次数）记散列，只在被改时重算。合成和编辑帧在来源里原地改像素，`generation` 不一定变，靠它判断会发出旧图；这几条命令在像素未到的图上会失败（`EINVAL: image data incomplete`，与来源相同），所以拆开发像素时，动到某张图的输出要等它的像素先到。只按 id 认不够：程序用同一个 id 重传之后再改，改的是新图，等的却会是旧图欠着的像素（可能几 MB，到了又作废），所以事件和交出的像素都带传输号（存储里的全局计数，同一份图不变，重传必换，从不复用）。一次传完的 `a=f` 只告知一次。terminal-rs 要有同样的事件和枚举。用例 `TestImageFramesAreThoseThere`、`TestImageEditIsToldOfWorkOnPixels` |
| 渲染状态给出像素未到的图片的摆放，标为 `Pending`（固定、相对和占位符的都给，位置照常算） | 来源的渲染状态只给画得出来的摆放，像素未到的整个略过。拆开发像素后观看者要知道哪里有一张还没到的图，并且明确什么都不画、不保留同一 id 的旧纹理（来源渲染器的规矩，`renderer/image.zig`），像素到了下一帧照常带来；完成后 `generation` 不变（照来源，`PendingImage.complete` 保持它）。用例 `TestKittyPendingImageIsPlacedPendingAndZeroCellSizeSkipped` |
| `PendingImage.CompleteFrame` 补的是当前帧、图片换了 `generation` 时，正在往这张图里分块传的帧（`loading`）跟着换成新的 `generation` | 来源在这里不改正在传的帧：快照时有一帧传到一半、显示的那帧像素随后才到，补上像素后剩下的块到了，`completeFrame` 按 `generation` 认定图片已被换掉，整帧作废，程序收到错误。图片没有换，只是像素到了。用例 `TestAFrameBeingLoadedOutlivesThePixelsOfTheFrameShown`（没有这处修改时失败） |
| `pagelist` 只能在 64 位平台编译 | 一页最大 4 GiB，按 `int` 计算。来源在 wasm32 上也能用 |
| 没有 `PageList.diagram` | 来源里只有注释掉的调试代码用它 |
| 系统页大小固定为 4096 | 见“内存布局” |
| 只读的遍历不解压压缩页：格式化（`ListFormatter`，也就是 `SelectionString`）、根包的 `Rows`/`Text`、`List.Clone` 读源页、提示符遍历和按语义取范围、选词选行选输出和调整选区、校验和、链接所在的格 | 来源在这些地方用 `node.page()`，一次只读操作（全选复制、按提示符滚动）就把整个回滚永久解压；使用方只在有输出后才重新压缩，安静的终端就一直占着解压的内存。快照编码和搜索来源本来就用 `pagePreservingState`。用例 `TestReadingKeepsScrollbackCompressed`、`TestReadingLeavesPagesCompressed`；`TestCompressionRestoresThroughPageAccess` 的最后一步（克隆后源页仍压缩）因此与来源相反 |
| `PagePreservingState` 解码到列表复用的两页内存，不是每次新分配 | 来源每次向调用方的分配器要一页、用完释放；Go 里那是满回滚几十页的垃圾。用例 `TestReadingUsesTheMemoryOfTwoPages`、`TestRestoreCloneIntoReusesTheMemory` |
| 增加容量、压紧、拆页、重排里 pin 的归属比较节点，不比较页 | 来源在拆页和重排拆行时取 `node.page()` 比较，会顺带把无关的压缩页解压。结果相同，不解压 |
| 缩小列数和行数不再分两处设上限 | 来源的 `resizeWithoutReflow` 在不重排时自己设，重排时由外层设；Go 统一由 `Resize` 设 |
| 没有 `Builder.deinit`、`PageList.deinit`、`MemoryPool` 共享 | 由 GC 回收 |
| `highlight.zig` 的三种范围放在 `pagelist` 里（`Highlight`、`TrackedHighlight`、`FlatHighlight`） | 它们只由 pin 组成，跟踪属于 `List`；`List.SemanticHighlight` 返回其中一种，单独成包会循环引用 |
| `formatter` 没有来源那条按样式成段的快速路径，输出追加到 `[]byte`；另有一条只给纯文本（无码点替换）的直通路径：连续的窄格可见 ASCII（中间夹着的单个空格或空格子也算）直接成段复制字节和坐标，行尾的空格子 8 个一组数出 | 来源的快速路径省的是逐格调用 writer，Go 里没有 writer。直通路径是给搜索的：它每次都把整个回滚格式化一遍。两条路径对照测试 `TestPlainASCIIRunsMatchTheGeneralPath` |
| 搜索的滑动窗口复用格式化缓冲，并留下被裁掉的页的坐标表（至多 8 份）给下一页；新的坐标表按上一页的长度预留 | 来源每页向分配器要新内存；Go 里这些是垃圾，查找时耗时大半在 GC。从空开始倍增的坐标表总共要分配约两倍于它的内存。结果不变 |
| `NodeIsValid` 直接比较节点的列表和序号，不遍历链表 | 来源遍历整个链表找这个节点，满回滚时查找每页都要走一遍。节点移出列表时被清零（`List` 指针为空），重用时换新序号，所以比较等价；`SlowChecks` 打开时仍遍历并核对两者一致 |
| 根包的 `Text`、`Row.Text` 直接读页里的格子拼文字（`appendRowText`），不逐格生成公开的 `Cell` | 结果相同，满回滚的 `Text` 从一百多万次分配降到几十次。对照测试 `TestTextIsTheTextOfTheCells`、`TestRowTextOfAPage` 用 `Row.Cells` 逐格拼出期望 |
| 快照的负载编码函数写进 `*bytes.Buffer`，不是 `io.Writer`；网格整行追加到缓冲的空余容量里，几个格子拼成一个 64 位字一次存 | 传给接口的栈上小数组会逃逸，每写一个整数就是一次分配。只有最外层写给调用方的 `io.Writer` |
| 快照解码的小读取（记录头、颜色、整数）经读取器自带的 64 字节暂存区（`readSmall`）；记录头的 CRC 前缀逐字节查表 | 解码函数接收 `io.Reader`，调用方的小数组传给它就逃逸，256 色调色板每色一次分配。不改各函数的签名，也不预读调用方的流 |
| 快照解码 4 字节一格的行时，8 格一组：都是普通码点、同一样式的一组直接拼出格子，样式引用按段一次加上；8 字节一格的行逐格判断，没有链接、码点低于 0x8000 的直接拼出（`decodeRowEight`）；其余与 `applyCell` 相同 | 来源逐格解码。对照测试 `TestRowOfFourByteCellsIsDecodedAsCellByCell`、`TestRowOfEightByteCellsIsDecodedAsCellByCell` 用随机长度的行核对格子、行标记和引用计数 |
| 快照编码的负载缓冲用 `sync.Pool` 留给下一份快照，超过 8 MiB 的不留 | 每条记录先整条攒好再写，每份快照都要把缓冲重新长到最大一页那么大 |
| `RenderRow.Cell`、`AppendCell` 的宽度查表，只在格子有样式或背景时才调用 `fillStyle` | 多数格子两者都没有；一个会调用别的函数的函数超出内联预算，所以判断写在两处调用方里 |
| `sgr.Attribute` 不带未知属性的参数（来源的 `unknown.full`、`partial`） | 来源只用它们写日志，Go 没有日志（见上）。去掉后一个属性放得进寄存器，按值返回、传参不再经过内存 |
| 页的原始字节（压缩前）按切片整段读写，偏移显式写出；小端机器整段拷贝内存 | 来源压缩整块内存。逐字段经 `rawReader` 读写时每个值都要检查边界；见“内存布局”的 `unsafe` 例外 |
| 快照解码时，页负载的暂存缓冲和样式、链接的编号映射表（各 64K 项）放在 `sync.Pool` 里跨页复用；映射表还回时只清用过的项 | 来源每页分配；一个满回滚的快照有几十页 |
| 光标不缓存行和格指针 | 见“Screen 的光标” |
| 光标换到样式已满的页、同时带着链接时，样式和链接都保留 | 来源在这种情况下崩溃，见“疑似来源缺陷”。用例 `TestChangePageNoRoom` |
| `cursorCopy` 失败时样式退到默认，编号为 0 | 来源恢复成已经释放的编号。用例 `TestCursorCopyNoRoom` |
| `Resize`、滚动、设置光标没有错误返回；样式、链接、字素仍会返回 `ErrOutOfSpace` | 没有分配失败 |
| `Screen.Resize` 的 `PromptRedraw` 是自己的枚举，零值是不重画 | `osc.Redraw` 的零值是重画 |
| 没有日志 | 来源对不支持的输入写日志。Go 里忽略，行为相同 |
| `decode`（UTF-8 到控制码为止）、找字节的 SIMD 版是自己的（`internal/vec`），base64 没有 SIMD 版 | 见“SIMD”。行为照默认的 SIMD 构建 |
| base64 跳过空白、要求填充完整 | 来源默认用 simdutf，就是这样；没有 SIMD 时它不跳过空白、忽略填充。逐条对照 simdutf 的标量代码，测试 `TestLoose` |
| `RawHandler.Raw` 只返回是否跳过 | 来源的 `vtRaw` 还能返回错误，等于跳过 |
| 延续没有写入失败和分配失败 | 追加到切片 |
| DECRQSS 的值由 `dcs.Settings` 传入 | 来源传整个 Terminal |
| 宽窄混排的快路径逐格移动样式引用 | 来源先数后加，减少加减次数。结果相同，两条路径的对照测试核对引用计数 |
| 扫描格子、写一段格子的 SIMD 版要 `GOEXPERIMENT=simd`，默认构建一次看 8 个 | 见“SIMD” |
| `Terminal.resize` 只会因尺寸不合法失败 | 没有分配失败，也就没有重建备用屏、退回主屏那几步 |
| 光标默认是否闪烁只有是和否 | 来源多一个“由程序默认”，它就是闪烁 |
| 标题和工作目录是字符串，没有时是空串 | 来源是带结尾零的缓冲区 |
| `TerminalFormatter` 写 OSC 7 时没有结尾的零字节 | 见“疑似来源缺陷” |
| 粘贴的随机密码直接用 `crypto/rand` | 它不会失败 |
| 拖放的类型列表是字符串切片，接受列表不改成用零分隔 | 来源为了不分配；查询结果相同 |
| Kitty 图片的 `Response.Message` 为空表示 OK | 不必比较字符串 |
| glyph 的 `Entry.Constraint` 只有用到的尺寸、对齐和边距 | 其余是绘制的默认值 |
| 占位格的图片没有像素、网格为 0 时不画 | 来源把 NaN 转成整数，调试构建崩溃 |
| 图片怎样从文件和共享内存读 | 见“图片从哪里读” |
| 没有 `StringMap` | `SelectionString` 直接接受 `PinMap`；来源的正则搜索依赖 C 库 oniguruma，libghostty-vt 构建本身也关闭它，调用方可直接对返回的字符串和 `PinMap` 用标准库 `regexp` |
| macOS 的按键行为由 `KeyOptions.MacOS` 决定，不按编译目标 | 见第 8 层的说明。来源在 iOS 上只有 modifyOtherKeys 去掉 option 的那一处按 macOS 处理，其余按其他平台；Go 里 iOS 设了 `MacOS` 就全部按 macOS |
| 没有 `KeyEvent.bindingHash`、`Key.imguiKey`、`Mods.keys`、修饰键别名 | 只给快捷键绑定和界面用 |
| 鼠标“没有按钮”是零值 `ButtonNone`，`ButtonUnknown` 排在最后 | 来源用可空的按钮，未知按钮是 0。零值的事件与来源的默认事件相同 |
| 鼠标位置换算时格子尺寸为 0 当作 1 像素，格子数、格子坐标夹到 65535 以内，像素坐标夹到 32 位以内，NaN 当作 0；UTF-8 格式的坐标落在代理区（第 55264 列起）时写 U+FFFD | 来源把浮点数直接转成整数，越界时调试构建崩溃；代理区编码失败走 `unreachable`。用例 `TestMouseClamp` |
| `SelectionGesture` 放在独立包 `internal/gesture`（类型 `gesture.Selection`）；没有 `deinit`，丢弃前调 `Reset` 释放跟踪的 pin；时间用 `time.Time` 零值代表无时间、`RepeatInterval` 用 `time.Duration`；`Press.Behaviors == nil` 代表默认行为；公开字段改为 `Count()`、`Dragged()`、`Autoscroll()` 方法；`validatedLeftClickPin` 未导出 | 避免 `terminal` 循环依赖；Go 用标准时间类型和值语义 |
| 没有 `search.Thread`；`internal/search` 没有分配失败返回和公开的 `deinitListInvalid`，改用 `Close`（`Terminal.Close` 接受可为 `nil` 的终端）释放跟踪的 pin；ASCII 忽略大小写匹配与来源 `std.ascii.findIgnoreCase` 一致 | `Thread` 在来源的 `libghostty-vt` 构建中为 `void`，依赖应用事件循环；Go 无显式分配器，只折叠 ASCII 以保持字节与格子下标一一对应 |
| `internal/render` 行内格子拆为不含指针的 `RawCells`、`Styles` 切片与按行复用的 `graphemeBuf`，不设 `ArenaAllocator`；`rebuildRoots` 对放置键排序后再构建根表 | Go 中避免每帧分配和 GC 扫描格子；排序消除 Go map 随机遍历顺序对 `ImagePlacementsGeneration` 的干扰 |
| 引用计数超过 65535 时崩溃 | 来源的调试构建也崩溃，发布构建未定义 |

## 疑似来源缺陷

移植时发现、没有改的行为。Go 与来源一致，有的用例固定了现在的行为。升级来源或比对时再看。

| 位置 | 现象 | 触发条件 | 用例 |
| --- | --- | --- | --- |
| `PageList.eraseRow` | 无条件 `fixupViewport(1)`：被删的行在视口所钉的行或其下方时，缓存的视口偏移也减 1，与实际不符（调试构建断言失败） | 视口钉在历史里、偏移已缓存，再删视口处或下方的行。来源目前只在没有历史时调用它，视口总是活动区 | `TestEraseRowBelowViewport` |
| `Pin.isBetween` | 首尾在同一页、被测的 pin 与尾同行但不同于首行时，不比较列，超出尾列也算在内 | 多行范围的最后一行 | `TestPinBetween` |
| `Pin.isBetween` | 首尾在不同页时，与首同行的 pin 一律算不在内 | 跨页范围的第一行 | `TestPinBetween` |
| `PromptIterator.nextLeftUp` | 提示的开头已被裁掉、一直是续行直到屏幕顶或上限时，返回起点所在的行，不是最上面的续行；没有提示行时返回的却是最上面的续行 | 向上跳转、历史顶端是续行 | `TestPromptIteratorLimits` |
| `PageList.split`、重排的 `moveLastRowToNewPage` | 比较 pin 归属时调用 `node.page()`，把所有跟踪 pin 所在的压缩页解压 | 有 pin 在压缩页里 | 无，Go 不解压 |
| `Screen.cursorChangePin` | 新页的样式已满、光标又有链接时：加样式会增加容量，增加容量的 `cursorPageReplaced` 已经把链接加到新页并记在光标上；随后这里把 `cursor.hyperlink` 置空再调用 `startHyperlink`，里面的 `endHyperlink` 看到编号不为 0 而指针为空，解包空指针 | 光标带样式和链接，移到样式集已满的页 | `TestChangePageNoRoom`，Go 已避开 |
| `Screen.cursorCopy` | 复制光标时连对方的行指针一起复制，接着移动光标时标脏的是对方屏幕的行，自己的旧行没有标 | 两个屏幕之间复制光标 | `TestCursorCopy`，Go 标自己的旧行 |
| `Screen.cursorCopy` | 样式加不进去时整个恢复旧光标，包括已经释放的样式编号 | 页的样式到上限且只有一行 | `TestCursorCopyNoRoom`，Go 退到默认样式 |
| `Screen.commitStyle` | 注释说失败时恢复旧样式。真的没有空间时，旧样式已释放，也加不回去，总是退到默认样式 | 页的样式到上限且不能再拆 | `TestSetAttributesNoRoom`，Go 相同 |
| `Screen.cursorSetHyperlink` | 为了判断字符串空间分配了一段却不释放，指望页马上被换掉；随后增加容量若返回 `OutOfSpace`，这段空间就漏了 | 页到上限 | 无，Go 试完就释放 |
| `Screen.clone` | 光标不在范围内时放到第一页左上角、坐标记 (0, 0)。范围的行数多于活动区时，左上角在历史里，坐标与位置不一致（调试构建断言失败） | 复制含历史、不含光标行的大范围 | `TestCloneState`，Go 相同 |
| `ImageStorage.setLimit(0)` | `dirty` 归零再加一；它的注释说从不归零，消费者可能看到重复的值 | 关闭图片 | 无，Go 相同 |
| `PageFormatter.appendBlankPoints` | 一串空白变成空格时，坐标从最后一格往前排，第一个空格对应最后一个空白格 | 两个以上连续空白 | `TestFormatPageBlankPoints`，Go 相同 |
| `highlight.Flattened.init` | 返回值写了不存在的字段 `end_x`，有人调用就编译失败；现在没有调用者 | 调用它 | 无，Go 按 `bot_x` 实现 |
| `Stream.csiDispatch` 的 `K` | 参数要小于 3，所以 `EL 4`（`right_unless_pending_wrap`）永远不会分发，虽然动作和枚举都有 | `CSI 4 K` | `TestCSI`，Go 相同 |
| `Parser`（DCS 的参数）与流的快路径 | 快路径用“或 1”记有没有数字，状态表用 8 位计数，256 位数字时回绕。同一个 CSI 走不同路径结果不同 | 一个参数恰好 256 位数字，且经过 `vtRaw` 以外的状态表路径 | `TestLongParams`、`TestParamDigitCounterWraps`，Go 相同 |
| `graphics_command.Parser` | 一个键不合法或值太长后，`,` 进入“忽略键”的状态，后面所有的键都被忽略 | `hello=1,i=5` 里的 `i` | `TestKeysAfterLongKey`，Go 相同 |
| `LoadingImage.readFile` | 打开 FIFO 会一直等写入方 | 打开了文件传输，路径是 FIFO | `TestFIFO`，Go 不等 |
| `LoadingImage.decompressZlib`、`readFile` | 按命令里声明的宽高或 `S` 先分配，最多 400 MiB | 几十字节的命令 | 无，Go 不先分配 |
| `LoadingImage.readSharedMemory` | 映射后对方缩短对象，读取时收到 SIGBUS | Linux，打开了共享内存 | 无，Go 用 `pread` |
| `graphics_exec.completeAnimationFrame` | 用 `generation` 判断图片是否被换掉，而它在显示的帧变化时也会变（`transmission` 才只随传输变）。分块传帧期间动画播放一帧，这一帧就报“image not found” | 正在播放的动画再分块传帧 | `TestExecFrameReplaced`，Go 相同 |
| `ImageStorage.deleteAnimationFrame` | 删除的下标按“根帧之后的帧”算，却与以根帧为 0 的当前下标比较，差一：删当前帧不刷新，删它后面那一帧反而当作删了当前帧 | 删除第 2 帧及以后的帧 | `TestDeleteFrames`，Go 相同 |
| `ImageStorage.convertImageToRgba` | 转成 RGBA 后占用变大，不检查上限 | 上限附近的 RGB 图片变成动画 | 无，Go 相同 |
| `graphics_unicode.renderPlacement` | 浮点误差使本应为 0 的大小略大于 0，返回宽或高为 0 而不是“不画” | 恰好从图片末尾开始的格子 | `TestRenderRuns`，Go 相同 |
| `TerminalFormatter`，`extra.pwd` | 直接写 `terminal.pwd.items`，它包含结尾的零，OSC 7 的内容后面多一个 NUL | 有工作目录时 | `TestFormatTerminalPwd`，Go 没有 |
| `Terminal.print`，扩宽成宽字符 | 放不下又没有开自动换行时，已经先把光标左移，不打印就返回，光标停在移动后的位置 | 关闭换行、最后一列的窄字符后跟 VS16 | `TestFitzpatrickSkinToneWidensANarrowBaseLikeVS16`，Go 相同 |
| `Handler.resize` | 报告模式 2048 只在给了像素尺寸时发；启用该模式时却由 `size` 回调决定，没有像素也会报 0 | 不知道像素大小的嵌入方 | `TestReply`，Go 相同 |
| `Handler.windowTitle` | 按字节截到 1024，可能切开一个 UTF-8 字符 | 很长的标题 | `TestTitleChanged`，Go 相同 |
| `kitty.dnd` 的 `resetDrop`、`unregister` | 注销后请求编号从 1 重新开始，旧请求的迟到回答可能答到新注册的请求上，与“编号从不重用”的说明不符 | 注销后马上再注册、拖放、请求 | 无，Go 相同 |
| `ActiveSearch.update` | `SlidingWindow` 方向为 `.forward`（它的说明要求按链表顺序追加），却从 `list.pages.last` 逆序向前追加页，再在后面追加上一页软折行的页。活动区跨两页时，跨页的匹配在窗口里不连续，找不到；回滚区搜索从活动区第一页开始、跳过起点在这页的匹配，也不找它，直到这页离开活动区。活动区的结果也不再从上到下，`matches` 和无回滚屏幕的剪枝都假定它有序。追加的软折行页里的匹配回滚区搜索也有，算两次。用官方库核对过（80 列第一页 592 行，`a\nb` 跨页时 0 个，软折行页里的匹配 3 个而不是 2 个） | 活动区跨两页；或活动区从一页的第一行开始、上一页最后一行软折行 | `TestActiveMatchAcrossItsPages`、`TestActiveMatchesOnTwoPagesAreInOrder`、`TestActiveLeavesTheHistoryItsMatches`，Go 按链表顺序只追加活动区所在的页：起点在第一页及以后的匹配归活动区，之前的归回滚区。上游 main 仍存在，未报告；在 Ghostty 里这样改之后，`sliding_window.zig` 的 `data.len() - needle.len + 1` 在剪枝后恰好剩 `needle.len - 1` 字节时会在调试构建里下溢，要一并改成 `data.len() + 1 - needle.len`（Go 的写法不受影响） |
| `ScreenSearch.tickHistory` | 跳过起点在活动区第一页的匹配时，比较的是被跟踪的 `start_pin.node`（`screen.zig:475`）。tick 不读屏幕，用的是上次 feed 时取到的页；改大小重排后链表把这个 pin 挪到新页，tick 就不再跳过旧页上的匹配，把活动区已有的又当回滚区结果加一遍，匹配数翻倍。只读过代码，没在官方库上运行核实 | 改大小后先 tick、后 feed | `TestTickAfterAResizeCountsNoMatchTwice`，Go 在每次拿到屏幕时（创建、`ReloadActive`、`Feed`，以及 `Terminal.Feed` 里不需要 feed 的屏幕）记下 pin 所在的页，tick 和它比较 |
| `ReflowCursor.writeCell`（`PageList.zig:2398`） | 只有背景色的格子按“没有样式和其他数据”整格复制，宽度也照抄；vtcore 的成段复制（`canRun`）对它们只查了样式，没查超链接。终端自己产生的确实如此，但快照能给它们样式、超链接和宽度（`snapshot/page.zig` 的夹具就有一个带样式和超链接的背景色格子），整格复制后新页里样式编号指向不存在的样式、超链接格没有数据，调试构建的完整性检查失败；宽的背景色格子落在行尾时也不变成行尾占位。只读过代码，没在官方库上运行核实 | 从快照恢复了带样式、超链接或宽度的背景色格子，之后改列数 | `TestReflowKeepsWhatABackgroundCellHas`（逐格和成段两条路径），Go 只在格子什么都没带时整格或成段复制，否则和文字走同一条路、保留背景色 |
| `snapshot/screen.zig` 恢复光标（`screen.zig:458`） | 光标的“行尾清除”标志照快照恢复，不看语义内容；终端只在输入之后设它，`Terminal.index` 断言输出时没有它（`Terminal.zig:3053`）。快照里写着“输出 + 行尾清除”时，恢复后下一次换行断言失败。只读过代码，没在官方库上运行核实 | 改坏的快照，之后换行 | `TestRestoredOutputCursorDoesNotClearToTheEndOfTheLine`，Go 恢复时语义内容是输出就不带这个标志 |
| `PageList.resizeCols` | 重排解开的折行多到总行数少于活动区时，逐行 `grow()` 补到一屏，之后才把落进活动区的视口 pin 改回活动区；补行时视口还是 pin，下面的行不够一屏，调试构建的完整性检查失败（`ViewportPinInsufficientRows`）。结束后的状态是对的。同一种中间状态，`resizeWithoutReflow` 加行时暂停了检查。用 Ghostty 的调试构建核对过 | 视口钉在历史里，加列后全部行少于一屏 | `TestReflowUnwrapsBelowAScreenWithAViewportPin`，Go 补行到视口改回活动区之间暂停检查。上游 main 仍存在，未报告（#15236 由 #15237 修的是加行时的同类问题，没覆盖这里） |
