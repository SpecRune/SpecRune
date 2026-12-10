# Review ledger

> 模式：inline（本会话无派发工具，检查与修复都在主会话做）。inline: weaker freshness——每一轮从本账本
> 与最终 diff 重新走一遍清单，不沿用上一轮的对话记忆。

## Findings

### F1 · major · core/internal/ui/env.go:172
Evidence: `isTerminalFile` 经 `f.Fd()` 取描述符。`os.File.Fd` 的文档写明「On Unix systems this will
cause the SetDeadline methods to stop working if they are called on f after Fd returns」。
`req:core/error-handling#degradation-contract` 把「超时必须真正取消 I/O」列为硬约束，载体是 stdio 文件
的 deadline：`setStdioWriteDeadline(a.Stdout, …)`（`core/internal/cli/hookserve.go:92`、
`core/internal/cli/codex_hook.go:228`）。`a.ui()` / `a.uiErr()` 会对 `a.Stdout` / `a.Stderr` 做终端判定
（`core/internal/cli/cli.go:59-80`）。今天 hook 路径恰好不调 `a.ui()`，所以没有现成的回归；但被替换掉的
`Stat()` 是纯查询，新实现带着「让同一文件的 deadline 静默失效」的副作用，任何人往后在 hook 路径上加一行
`a.uiErr().Warn` 就会踩中，而且只在 Unix 上发作。
- R1 open: 改用 `f.SyscallConn()` + `Control`（不进阻塞模式、不动 poller、不影响 deadline），并加一条
  管道测试：判定之后 `SetReadDeadline` 仍然生效。该测试在 Unix 上对「换回 `Fd()`」的变异敏感，Windows 上
  不敏感，须在 WSL 复核。
- Fix1 fixed: `isTerminalFile` 改为 `f.SyscallConn()` + `conn.Control(func(fd uintptr) { … term.IsTerminal(fd) })`；
  新增 `core/internal/ui/terminal_unix_test.go`（`//go:build unix`）的 `TestIsTerminalKeepsDeadlineWorking`，
  用未到期的读 deadline（hook-serve 写超时的形态）。Windows 的 `os.Pipe` 不支持 deadline
  （`SetReadDeadline` 返回 `os.ErrNoDeadline`），该平台表达不出场景，所以按平台分文件而不是 `t.Skip`。
- R2 verified: 修复前在 Linux 上该用例红（10 s 超时「Read 没有按期返回」），修复后绿（0.20 s）；Windows 上
  `git grep "\.Fd()" core/` 零命中；发布矩阵五个目标的 `go vet ./internal/ui/ ./internal/cli/` 全过
  （unix 文件在 darwin / linux 上可编译）；真机 Windows verify 与真控制台对照重跑结果不变。

### F2 · major · .specrune/spec/core/directory-structure.md:39-40、core/internal/specrune/dirstructure_test.go:17
Evidence: 两处仍写「TTY 判据 `isTerminalFile` 在 `ui` 与 `cli` 各存一份」。实现已合成一份
（`cli.isTerminal` 删除，`cli` 经 `ui.IsTerminal` 调用），`core/ui-guidelines.md#scope-and-boundaries` 已
改成「只有一份」。同一事实三处说法不一致，违反 AC4「规范位置改到与实现一致」。
- R1 open: 两处改为「终端判定只有一份，在 `ui`；`cli` 经 `ui.IsTerminal` 调它，导入方向 `cli→ui` 已在
  `TestInternalImportDirection` 的允许表里」。允许表本身不变。
- Fix1 fixed: `core/directory-structure.md` 导入方向一段与 `dirstructure_test.go:17` 注释已改，允许表未动。
- R2 verified: `git grep "各存一份" core/ .specrune/spec/` 只剩 `ui-guidelines.md` 里否定旧说法的那一处；
  `TestInternalImportDirection` 通过；`specrune specs --check` 通过。

### F3 · minor · core/internal/ui/env.go:160-165
Evidence: 导出的 `IsTerminal` 的文档注释没有写「非 `*os.File` 一律判否」（同文件 `isTTY` 的注释写了），
也没有说明它不改文件的 poller 状态（F1 修完后的新保证）。导出函数的契约应自足。
- R1 open: 补全注释。
- Fix1 fixed: `IsTerminal` 的文档注释补了「非 `*os.File` 一律判否」与「不改文件的 poller 状态」。
- R2 verified: `core/internal/ui/env.go` 的注释与实现一致。

### F4 · minor · .specrune/spec/core/ui-guidelines.md#scope-and-boundaries
Evidence: design D2「交互与否只看 stdin，不看 stdout（`specrune update | tee` 仍可交互）」是跨任务的长期
规则，13 个调用点与既有测试都建立在它上面，规范里没有这一句。
- R1 open: 补一句口径与理由（与 F2 的规范修复一并落；写规范使本轮不能 green，由下一轮验证）。
- Promote: D2「交互判定口径只看 stdin」→ `req:core/ui-guidelines#scope-and-boundaries`
- Fix1 fixed: `ui-guidelines.md#scope-and-boundaries` 补了两条：只看 stdin（`| tee` 仍可交互）、不改 poller
  状态（`SyscallConn` 的理由）；`#test-assertions` 补两条新用例。
- R2 verified: 规范正文 10816 B，`TestSpecCheckGateSpecFilesFitMaxFileBytes` 通过。

### F5 · nit · core/internal/cli/autoupdate_test.go
Evidence: 新增的 `readAutoUpdateLogForTest` 与同文件既有的四处直接 `os.ReadFile(autoUpdateLogPath(root))`
并存，两种读法。
- R1 deferred: 不为统一读法去改四条既有测试；后续有人动那四条时再收。

## Rounds

### Round 1 — 2026-12-10
Diff: working tree vs HEAD（`core/go.mod`、`core/internal/ui/{env,env_test}.go`、
`core/internal/cli/{prompt,prompt_test,workflow,autoupdate,autoupdate_test,lifecycle_test}.go`、
`.specrune/spec/{cli-contract,engineering,upgrade-contract,core/ui-guidelines,guides/logging-guidelines}.md`）
Reviewer: main session（inline）
Candidate: red
Verdict: red
New: F1, F2, F3, F4, F5
Verified: none
Notes:
- 门禁：`go test ./... -count=1` Windows 293 s 全过、WSL 41 s 全过；`go vet ./...` 通过；`task lint`
  （`go fix -diff` + `golangci-lint run`）0 issues；`specrune specs --check` 通过；`TestSpecCheckGate*` 全过。
- 判定（R1）：TDD 红——`TestIsTerminalRejectsCharacterDevices` 断言失败（`env_test.go:111`）；
  `TestUpdateNullDeviceStdinFallsBackToBackup` 20 s 超时，goroutine 8 停在
  `bubbletea/v2@v2.0.2/tea.go:726 eventLoop` ← `huh/v2@v2.0.3/form.go:707` ← `ui.(*Env).Select` ←
  `cli.(*App).chooseOption` ← `cmdUpdate.func1`（`ExecuteMigrations` 回调）。换判据后两者转绿。
  产品代码 `git grep "ModeCharDevice" core/` 零命中（只剩 `env_test.go:106` 的夹具前提检查）。
- 轮转（R3）：`TestAutoUpdateLogRotatesWhenOversize` 先红（`.log.1` 仍是 6 字节的旧内容）后绿。
  变异四个全被杀：M1 轮转移到摘要之后 → 2 条红；M2 上限差一（`cap+1`）→ RotatesWhenOversize 红；
  M3 不调用轮转 → RotatesWhenOversize 红；M4 改名失败时截断日志 → RotationFailureStillSpawns 红。
  边界：恰好 256 KiB 轮转，差一字节不轮转。
- 真机（Windows）：注入版本串的构建（`v0.13.0-22-g7d550d5a`）在仓库副本上
  `update --yes < NUL > log 2>&1` 0 秒退出、日志零 `ESC[`、`.version` 推进；对照（空文件 stdin）输出
  逐字节相同。修复前同一实验 21 秒未退出、1308 个 `ESC`。
- 真机（真控制台对照，隐藏控制台窗口）：`update`（无 `--yes`，`stdin_redirected=False`）停在
  `继续？ [Y/n]` 等待输入；`init` 停在一屏预览「回车接受 / 输序号改单项 / q 取消」。同一二进制
  `< NUL`：`update` 退出 1「拒绝在非交互 shell…」，`init` 退出 1「缺少开发者身份」。真终端仍判终端。
- 真机（WSL）：`go test ./...` 全过；Linux 构建 `update --yes < /dev/null` 0 秒退出、零 `ESC`、
  `.version` 推进。发行版 `v0.13.0` linux 对照：同一命令不挂死，但 `update`（无 `--yes`）打印
  `[Y/n]`、`init` 进预览后「已取消，未写入任何文件」却退出 0——误判在 Unix 上同样成立，只是空设备
  读得到 EOF。已回写 prd / design / research。
- Scope：无越界。`engineering.md` 的直接依赖数从 6 更正为 8，是同一行的事实更正（`klauspost/compress`
  是既有的登记遗漏，`charmbracelet/x/term` 是本任务提为直接依赖）。
- 顺带确认：实验脚本运行时本会话环境没有 `SPECRUNE_REPO`，真实仓库没有 `.backup-*`、`.version` 未动。

### Round 2 — 2026-12-10
Diff: working tree vs HEAD，在 Round 1 的基础上多了 `core/internal/ui/terminal_unix_test.go`、
`core/internal/specrune/dirstructure_test.go` 的注释，以及 `.specrune/spec/core/directory-structure.md`、
`ui-guidelines.md` 的追加；`env.go` 的 `isTerminalFile` 换成 `SyscallConn`。本轮没有编辑代码、规范或
任务工件，只写本账本。
Reviewer: main session（inline，从账本与最终 diff 重新走清单）
Candidate: green
Verdict: green
New: none
Verified: F1, F2, F3, F4
Notes:
- 决策提升：D1（判定只有一份、字符设备位不是判据）与 D2（只看 stdin）已在
  `req:core/ui-guidelines#scope-and-boundaries`；D4（日志上限与轮转）已在
  `req:upgrade-contract#auto-update-actions` 与 `req:guides/logging-guidelines#two-output-streams`；D3、D5
  是「不做」的决定，规范里已有的条款（同一版本失败不重试）覆盖，不另写。
- 门禁（最终代码）：`go test ./... -count=1` Windows 293 s 全过；WSL 全量 72 s 全过，另跑 cli 包
  `-count=2` 113 s 全过；`go vet ./...` Windows 与 Linux 通过，发布矩阵五个目标交叉 `go vet` 通过；
  `task lint` 0 issues；`specrune specs --check` 通过；`TestSpecCheckGate*` 通过。
- **一次未复现的失败，如实记录**：WSL 全量第一次在 cli 包报 FAIL（67 s），当时输出未保存；同一份代码随后
  单包、全量、`-count=2` 共四次通过。同机此前一次失败是链接器 `no space left on device`——WSL 的 `/tmp`
  是 2 GB tmpfs，当时 96% 满，占位的是 14 个 `/tmp/go-build*` 残留目录（Go 工具的临时工作区，不是本任务
  产物，未删除）。之后的验证把 `TMPDIR` / `GOTMPDIR` 重定向到家目录下的临时目录完成，跑完即删。
  该失败没有定位到具体用例。
- 真机（修复后的最终二进制 `v0.13.0-22-g7d550d5a`）：Windows `update --yes < NUL` 0 s 退出、零 `ESC[`、
  `.version` 推进，对照（空文件）逐字节相同；真控制台对照里 `update` 仍停在 `继续？ [Y/n]`、`init` 仍停在
  一屏预览，`< NUL` 时分别报「拒绝在非交互 shell…」与「缺少开发者身份」；Linux `update --yes < /dev/null`
  0 s 退出、零 `ESC[`、`.version` 推进，`init`（身份取自环境变量）真正完成初始化。
- 实验脚本：`.specrune/.runtime/repro-update-nul.ps1`（修复前）、`repro-update-nul-verify.ps1`（修复后）、
  `repro-tty-parity.ps1`（真控制台对照）、`mutate-rotation.ps1`（轮转变异）。都只在 `%TEMP%` 的仓库副本里
  跑并自行清理。
- 更正（同轮，写完即核）：F4 的 R2 行里「正文 10816 B」应为 11406 B；F2 的 R2 行里「只剩 `ui-guidelines.md`
  里否定旧说法的那一处」应为零命中——`git grep "各存一份" core/ .specrune/spec/` 没有任何命中。
  两处是核对前的笔误，结论不变。
