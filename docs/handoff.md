# 交接（2026-12-02）

写给接手移植的 agent。项目规则见仓库根目录的 `AGENTS.md`，方案、顺序和所有已定的决定见 [port.md](port.md)。动手前先读这两份。本文件只记录当前进度和下一步；做完一项就更新这里，旧进度直接替换，不往后追加。

## 进度

| 层 | 状态 |
| --- | --- |
| 1–6 | 完成 |
| 7 snapshot、render | 未开始（下一步） |
| 8 input（按键、鼠标编码） | 完成：`internal/input`，提交 `12f00ac` |
| 8 根包的输入接口 | 完成：`AppendKey`、`AppendMouse`、`Paste`、`Focus`，提交 `2291065` |
| 8 SelectionGesture | 完成：`internal/gesture`，提交 `c7f82f4` |
| 8 search | 完成：`internal/search`（`terminal/search/terminal.zig` 剩第 7 个依赖 `snapshot` 的测试，以 `// zig-pending:` 暂挂，待第 7 层 `snapshot` 完成后补上并转 `ported`） |

`terminal/search/Thread.zig` 与 `terminal/StringMap.zig` 在来源 `libghostty-vt` 构建中均不启用，已登记为 `excluded`。

## 下一步顺序

1. **第 7 层 `render.zig`**：1668 行代码，63 个测试。先做它，因为 `snapshot/kitty.zig` 依赖 `terminal/render`。
2. **第 7 层 `snapshot/`**：16 个文件（约 6.5k 行代码），用于序列化和恢复终端状态。完成后顺手把 `internal/search/terminal_test.go` 的第 7 个测试 `feed after complete discovers prepended snapshot history` 补上，将 6 处 `// zig-pending:` 改为 `// zig:`，并将 `terminal/search/terminal.zig` 标为 `ported`。
3. **根包公开接口**：补齐选择、手势、搜索、快照、图片、剪贴板。现状见 port.md 的“公开接口”。

## 做法

- 每个移植的测试上方写 `// zig: <src 下的路径>: <测试名>`。同名的测试只写一行；不移植的测试写进 `docs/port/skipped.tsv`，写明原因。
- 文件未移完、部分测试已先移植时写 `// zig-pending:`，移完再转 `// zig:` 并登记 `status.tsv`。
- 不为通过而改期望值。确认翻译忠实、实现结果却不同时，先查实现；确实是来源的缺陷，就登记到 port.md 的“疑似来源缺陷”。
- 来源按编译目标区分平台的地方，Go 改成选项。来源在所有平台都跑的测试，两种取值各跑一遍。参考 `internal/input/helpers_test.go` 的 `expectKeyAll`。
- 来源会崩溃的整数越界，Go 里改成夹紧，并登记差异、加用例。
- 每完成一个模块，在 `.local/` 临时副本上跑变异检查并清理副本（脚本里传 `stdin=subprocess.DEVNULL` 和 `timeout`）；提交前必跑 `go vet ./...`、`go test ./...`、`go run ./internal/portcheck .local/ghostty`。
- 不在用户的 Mac 上跑基准测试和长时间任务。`go test ./...` 几十秒，可以跑。
