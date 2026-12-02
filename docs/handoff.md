# 交接（2026-12-02）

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

## 做法

- 每个移植的测试上方写 `// zig: <src 下的路径>: <测试名>`。同名的测试只写一行；不移植的测试写进 `docs/port/skipped.tsv`，写明原因。
- 文件未移完、部分测试已先移植时写 `// zig-pending:`，移完再转 `// zig:` 并登记 `status.tsv`。
- 不为通过而改期望值。确认翻译忠实、实现结果却不同时，先查实现；确实是来源的缺陷，就登记到 port.md 的“疑似来源缺陷”。
- 来源按编译目标区分平台的地方，Go 改成选项。来源在所有平台都跑的测试，两种取值各跑一遍。参考 `internal/input/helpers_test.go` 的 `expectKeyAll`。
- 来源会崩溃的整数越界，Go 里改成夹紧，并登记差异、加用例。
- 每完成一个模块，在 `.local/` 临时副本上跑变异检查并清理副本（脚本里传 `stdin=subprocess.DEVNULL` 和 `timeout`）；提交前必跑 `go vet ./...`、`go test ./...`、`go run ./internal/portcheck .local/ghostty`。
- 不在用户的 Mac 上跑基准测试和长时间任务。`go test ./...` 几十秒，可以跑。
