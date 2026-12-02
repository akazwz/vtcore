# 交接（2026-12-01）

写给接手移植的 agent。项目规则见仓库根目录的 `AGENTS.md`，方案、顺序和所有已定的决定见 [port.md](port.md)。动手前先读这两份。本文件只记录当前进度和下一步；做完一项就更新这里，旧进度直接替换，不往后追加。

## 进度

| 层 | 状态 |
| --- | --- |
| 1–6 | 完成 |
| 7 snapshot、render | 未开始 |
| 8 input（按键、鼠标编码） | 完成：`internal/input`，提交 `12f00ac` |
| 8 根包的输入接口 | 完成：`AppendKey`、`AppendMouse`、`Paste`、`Focus`，提交 `2291065` |
| 8 SelectionGesture | 进行中，见下 |
| 8 search | 未开始 |

`go run ./internal/portcheck .local/ghostty` 在 `2291065` 时通过：已移植 125 个文件，遗漏 0 个。来源在被忽略的 `.local/ghostty`，取法见 port.md 的“取来源”。

## 进行中：SelectionGesture

来源 `src/terminal/SelectionGesture.zig`，2134 行，36 个测试，测试从第 1126 行开始。

已有的：`internal/gesture/gesture.go` 已经写完，`go vet` 能过。**它还没有测试，也没有提交**（未跟踪文件）。接手后先把它从头到尾对照来源读一遍，再写测试。

已定的写法：

- 单独成包 `internal/gesture`，原因是它要用 `terminal.Terminal` 滚动视口；`terminal` 不依赖它。
- 类型叫 `gesture.Selection`。来源公开的字段 `left_click_count`、`left_click_dragged`、`left_drag_autoscroll` 改成方法 `Count()`、`Dragged()`、`Autoscroll()`。
- 时间用 `time.Time`，零值表示没有时间（对应来源的 null）；`RepeatInterval` 用 `time.Duration`。来源测试里的 `std.math.maxInt(u64)` 换成 `math.MaxInt64`。
- `Press.Behaviors` 为 nil 时表示 `DefaultBehaviors`。`Release.Pin` 为 nil 时表示来源的 null。
- 来源的 `?Selection` 返回值改成 `(screen.Selection, ok bool)`。
- 来源 `Screen.SelectLine` 的默认值是“去掉默认空白、按语义边界断行”，Go 的 `screen.SelectLine` 零值不是这样，所以要显式写出，见 `defaultLine`。`.whitespace = null` 对应 `Whitespace: nil`，`SemanticBoundary` 仍为 true。
- 没有 `deinit`：Go 里丢弃之前调用 `Reset`。来源测试 “deinit untracks pin” 改用 `Reset` 测“跟踪的 pin 被释放”，并在测试上方写明原因。
- 来源 `validatedLeftClickPin` 是公开的，Go 里是未导出的 `clickPin`。如果做公开接口时需要它，再导出。

剩下的步骤：

1. 移植 36 个测试，放到 `internal/gesture/gesture_test.go`。来源的辅助函数 `testPress`、`testDrag`、`testAutoscrollTick`、`testPin`、`testDragSelection`、`testDragSelectionIsNull` 在第 942–1124 行，照样写成 Go 辅助函数。建终端的方式参考 `internal/terminal` 的测试辅助函数 `helpers_test.go`。
2. 在 `docs/port/status.tsv` 加一行：`terminal/SelectionGesture.zig ported internal/gesture/gesture.go <备注>`。然后跑 `go run ./internal/portcheck -write .local/ghostty` 重新生成 `files.md`。
3. 在 port.md 的“与来源的已知差异”里登记上面这些写法，并把第 8 层的状态改掉。
4. 做一轮变异检查：在 `.local/` 下复制一份仓库，逐处改坏 `gesture.go`，确认测试都会失败；漏掉的情况补测试；做完删掉副本。可以照搬 input 用过的做法：一个 Python 脚本列出若干“原文 → 改坏后”的替换，每处跑一次 `go test ./internal/gesture/`。**注意命令里不要留任何会等待标准输入的东西**，上次一个多余的 `cat` 让检查挂了 36 分钟。
5. `go vet ./...`、`go test ./...`、portcheck 全部通过后提交。

## 之后的顺序

1. **search**：8 个文件，约 1.9k 行（`search/` 目录和 `search.zig`）。`Thread.zig` 是后台搜索线程，先读它，再决定用 goroutine 还是同步接口，把决定写进 port.md。port.md 记着一个待定项：`StringMap` 的正则搜索在来源里用 oniguruma，“随搜索决定”。
2. **第 7 层**：snapshot（`snapshot/` 下 15 个文件，约 6.5k 行，用于序列化和恢复终端状态）和 render（`render.zig`，1.7k 行，63 个测试）。
3. **根包公开接口**：还缺选择、手势、搜索、快照、图片、剪贴板。现状写在 port.md 的“公开接口”一节。

## 做法

- 每个移植的测试上方写 `// zig: <src 下的路径>: <测试名>`。同名的测试只写一行；不移植的测试写进 `docs/port/skipped.tsv`，写明原因。
- 不为通过而改期望值。确认翻译忠实、实现结果却不同时，先查实现；确实是来源的缺陷，就登记到 port.md 的“疑似来源缺陷”。
- 来源按编译目标区分平台的地方，Go 改成选项。来源在所有平台都跑的测试，两种取值各跑一遍。参考 `internal/input/helpers_test.go` 的 `expectKeyAll`。
- 来源会崩溃的整数越界，Go 里改成夹紧，并登记差异、加用例。
- 机械的测试翻译可以交给子 agent：给它来源行号、Go 实现的名字对照和平台规则。它交回后要自己抽查翻译，并跑 portcheck。
- 不在用户的 Mac 上跑基准测试和长时间任务。`go test ./...` 几十秒，可以跑。
