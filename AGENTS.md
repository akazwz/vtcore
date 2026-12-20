# vtcore

Go 写的终端内核，移植自 Ghostty 的 libghostty-vt。

## 边界

- 只管：解析控制码，维护屏幕、历史、折行、模式、终端问答、快照、格式化、搜索、选择、图片、按键编码。
- 不管：开 PTY、绘制、会话、网络。
- 保持纯 Go，库本身不引入 cgo。与官方 libghostty 比对的测试单独放一个 Go 模块。
- 是通用库：代码、注释、测试、基准、文档和提交说明里不写任何使用方的名字，按能力说（“使用方”“宿主程序”）。已有的旧提法不追改（2026-12-20 用户定）。

## 移植

- 实现只认一个主来源，锁定 Ghostty 提交 `5d1dc626f6e6ca98cf6187042837c4c6ca1996f9`。升级时单独提交，并同步移植它改动的测试。
- 不移植 C 接口层、tmux 部分、界面、字体和绘制。
- 公开接口按 Go 的习惯设计，不照搬 C 接口。
- 搬用任何外部代码或测试前先核对许可证，并把许可证放进 `third_party/`。

- 方案、顺序和布局决定见 `docs/port.md`。移植前先读，改了决定就改它。当前进度和下一步见 `docs/handoff.md`。
- 测试对账：`go run ./internal/portcheck .local/ghostty`，提交前必须通过。

## 验收

1. 移植的测试全部通过。改写或不移植的测试，逐条记录原因。
2. 与同一提交的官方库逐格比对一致，包括光标和模式；有意不同的，写明理由、加测试并登记到例外清单。
3. 性能数字注明测试条件，没测过的不下结论。
4. 性能不许退步，也不许比 Rust 慢（2026-12-10 用户定，与 terminal-rs 的“不许比 Go 慢”对称）：`bench_test.go` 的每一项基准，默认构建（`GOAMD64=v1`、不开实验特性）、`GOEXPERIMENT=simd` 构建（latch 在所有平台上用它）和使用方会用的 PGO 构建，都不比 terminal-rs 的 vt 慢，也不比改动之前慢（超出测量噪声即算）。比 Rust 慢或退步的项要查清根因并修掉，不以“移植时就这样”“Rust 有自动向量化”“只差几个百分点”为由放过；确属语言或运行时上限的，要把各种合理的 Go 写法都试过，在 `docs/handoff.md` 里写明每种写法的实测数字和依据。带 `goexperiment.simd` 标签的代码改动后，两种构建的测试都要跑（见 `docs/port.md` 的“SIMD”）。
5. 性能在哪里测（2026-12-10 用户定）：amd64 在宁波 wuyu-ngb-01 上用 `taskset` 绑核 32–39；arm64 在 m1pro（Apple M1 Pro）：测试二进制在主 Mac 上编好（`go test -c`，默认构建和 `GOEXPERIMENT=simd` 各一份；Rust 用 `cargo bench --no-run`，大的编译走调度入口 `--mode work`），用 `rsync -rlp --checksum` 拷到 `m1pro:~/.cache/terminal-bench/vtcore-<任务>/`，每次测量都经 `/usr/bin/lockf ~/.cache/terminal-bench/.lock` 串行（几个 Agent 共用这台机器）。m1pro 上不装任何东西，wasm 用从主 Mac 拷过去的 node；用完删掉自己的任务目录。主 Mac 只编译，不跑基准。比较的两边在同一台机器上逐项交替测，不同机器的数不直接比。
