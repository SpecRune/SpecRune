# 实施计划：终端判定不再认空设备，自动升级日志有上限

契约以 `prd.md`（R1–R5）与 `design.md`（D1–D5）为准；本文件只管顺序、验证和回滚。行号写于规划时（revision `7d550d5a`），动手前按符号名重新定位。

## 开工前检查

- [ ] 基线：`cd core && go test ./... -count=1` 先知道改之前红在哪（Windows 上偶发 `Access is denied`，单独重跑那一个包）。
- [ ] 机器上没有残留的 `specrune.exe update --yes` 进程（`Get-CimInstance Win32_Process -Filter "Name='specrune.exe'"`），否则它握着 `bin/specrune.exe` 与 `auto-update.log`。
- [ ] `golangci-lint` 在 PATH 上（`task lint` 缺它即失败）。
- [ ] 写 Go 前按 `use-modern-go` 的当前版本指引（`core/go.mod`：`go 1.27`，`toolchain go1.27.3`）。
- [ ] 读 `design.md`「规范」表里列的目标文件原文，确认落点没有重复段落。

## 顺序清单

每步结束都要能编译、相关测试全绿，再进下一步。

### S1 判定：先写红（TDD）

- [ ] `core/internal/ui/env_test.go` 加 `TestIsTerminalRejectsCharacterDevices`：`os.OpenFile(os.DevNull, os.O_RDONLY, 0)` 判非终端；同文件里一个普通临时文件判非终端；`bytes.Reader` 判非终端。用例注释写明它刻意不覆盖「真终端判为终端」（`req:guides/testing-guidelines#assertion-choice`），那一半走 S5 的真机手测。
- [ ] `core/internal/cli/lifecycle_test.go` 仿 `TestUpdateMigrationNonInteractiveFallsBackToBackup`（`:498-521`）加 `TestUpdateNullDeviceStdinFallsBackToBackup`：唯一差别是 `app.Stdin` 换成 `os.DevNull` 打开的 `*os.File`。
- [ ] 跑红并留证据：
  - `cd core && go test ./internal/ui/ -run TestIsTerminalRejectsCharacterDevices -count=1 -v` → 断言失败（实际 true）。
  - `cd core && go test ./internal/cli/ -run 'TestUpdateNullDeviceStdinFallsBackToBackup$' -count=1 -v -timeout 20s` → 超时，goroutine 栈落在 huh / bubbletea 的渲染循环。把栈顶几行记进 `review.md` 或会话记录。
  只对这一条用例观察超时；超时会让 `strings.Builder` 一直吃 `ESC[J`，20 秒足够看到原因，不要拖长。

### S2 判定：换判据、合成一份

- [ ] `core/go.mod`：`go get github.com/charmbracelet/x/term@v0.2.2`（只把它从 indirect 挪到 direct，版本不变），`go mod tidy` 后确认 diff 只有这一处归类变化。
- [ ] `core/internal/ui/env.go`：`isTerminalFile` 改成经 `SyscallConn().Control` 取描述符后调 `term.IsTerminal`（不用 `f.Fd()`：它会让同一文件之后的 deadline 失效，而 `hook-serve` 的超时压在 stdio 的 deadline 上）；新增导出 `IsTerminal(r any) bool`；`:147` 注释里指向不存在的 `isTerminalWriter` 的句子改掉。`isTTY` / `isTTYReader` 保留为薄包装。
- [ ] 新增 `core/internal/ui/terminal_unix_test.go`（`//go:build unix`）：`TestIsTerminalKeepsDeadlineWorking`，`os.Pipe` 判定之后未到期的读 deadline 仍触发。Windows 的匿名管道不支持 deadline，这个场景在那边表达不出来，所以不进 `env_test.go`。
- [ ] `core/internal/cli/workflow.go` 删 `isTerminal`（`:271-281`）；`core/internal/cli/prompt.go:22-24` 的 `stdinInteractive` 与 `workflow.go:92` 改调 `ui.IsTerminal`。
- [ ] `core/internal/cli/prompt_test.go` 加 `TestStdinInteractiveRejectsNullDevice`：`App{Stdin: <NUL 的 *os.File>}` → false。
- [ ] 验证：S1 的三条用例转绿；`git grep -n "ModeCharDevice" core/` 零命中；`cd core && go test ./internal/ui/ ./internal/cli/ -count=1`。

### S3 `update` 的冲突路径回归

- [ ] `core/internal/cli/lifecycle_test.go` 加 `TestUpdateNullDeviceStdinSkipsConflicts`：夹具照 `TestUpdateDetectsUserModification`（`:75`）做出一个被用户改过的受管文件，`Stdin` 用 `NUL`，`app.cmdUpdate([]string{"--yes"})` 返回 nil；断言该文件内容未变、stderr 含「有冲突文件被跳过」、stdout 与 stderr 都不含 `ESC[`、`.version` 被推进。
- [ ] 验证：`cd core && go test ./internal/cli/ -run 'TestUpdate' -count=1`。

### S4 日志轮转：先写红

- [ ] `core/internal/cli/autoupdate_test.go` 加三条，沿用 `TestAutoUpdateSpawnsProjectAndOutdatedPlugins`（`:112`）的夹具与 `startAutoUpdateProcess` 测试缝：
  - `TestAutoUpdateLogRotatesWhenOversize`：预置超过 `autoUpdateLogCap` 的 `auto-update.log`（内容 `old`）与一份 `.log.1`（内容 `older`）；触发；断言 `.log.1` 内容为 `old`，新日志以本次摘要头开头。
  - `TestAutoUpdateLogBelowCapIsAppended`：预置小于上限的日志；触发；断言日志以旧内容开头、没有产生 `.1`。
  - `TestAutoUpdateLogRotationFailureStillSpawns`：让 `.log.1` 是一个目录（Windows 与 Unix 上 rename 文件覆盖目录都失败）；触发；断言 spawn 缝被调用、旧日志末尾追加了本次摘要。
- [ ] 跑红：`cd core && go test ./internal/cli/ -run 'TestAutoUpdateLog' -count=1 -v`。

### S5 日志轮转：实现

- [ ] `core/internal/cli/autoupdate.go`：加 `autoUpdateLogCap` 常量与 `rotateAutoUpdateLog`；`runAutoUpdate` 在 `writeAutoUpdateLog(…)`（`:378`）之前调用一次。
- [ ] 验证：S4 三条转绿；`cd core && go test ./internal/cli/ -run 'AutoUpdate|HookServe' -count=1`（既有读日志的四处断言 `:159`、`:310`、`:668`、`:847` 不受影响）。

### S6 规范

- [ ] `.specrune/spec/core/ui-guidelines.md`：`#scope-and-boundaries` 的「各存一份」改为一份，补「只看 stdin」与「不改 poller 状态」两条；`#validation-error-matrix` 补空设备一行；`#test-assertions` 补两条新用例。
- [ ] `.specrune/spec/core/directory-structure.md` 导入方向一段与 `core/internal/specrune/dirstructure_test.go:17` 的注释：「各存一份」改为一份、方向 `cli→ui`。
- [ ] `.specrune/spec/upgrade-contract.md#auto-update-actions`：`update --yes` 一条点明 stdin 是空设备；日志一条补上限、轮转、失败降级。
- [ ] `.specrune/spec/guides/logging-guidelines.md#two-output-streams`：登记 `auto-update.log`。
- [ ] `.specrune/spec/engineering.md#go-engineering-constraints`：直接依赖数更正，依赖选型表加终端判定一行。
- [ ] `.specrune/spec/cli-contract.md` 交互组件段：加「含空设备」半句，改完复核正文不超 24576 B；放不下就不动。
- [ ] 验证：`specrune specs --check`；`cd core && go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`。

### S7 收口与真机验证

- [ ] 全量门禁：`cd core && go test ./... -count=1`、`go vet ./...`、`task lint`。
- [ ] WSL：`wsl -e bash -c "cd /mnt/c/Users/jiasui/Documents/Repos/SpecRune/core && go test ./... -count=1"`；并在 WSL 里对仓库副本跑一次 `specrune update --yes < /dev/null > log 2>&1`，确认退出与 `.version` 推进。
- [ ] Windows 真机复现转绿：`task build` 产物（或 `go build -ldflags "-X main.version=$(git describe --tags)"`）替换 `.specrune/.runtime/repro-update-nul.ps1` 里的 `$exe`，跑 A 组：10 秒内退出、`.version` 等于工具版本、日志 `ESC` 计数 0。
- [ ] 真终端正向手测：新开一个控制台窗口（`Start-Process pwsh -ArgumentList …`，不用当前的非交互会话）跑一段脚本，把结果写文件——`specrune update` 在有冲突文件的项目副本上应出现六选一表单（按 Esc 取消即可，不落盘）；`specrune init` 在空目录里应进入一屏预览（`q` 取消）。命令与结果记进 `review.md`。
- [ ] 逐条核对 `prd.md` 的 Acceptance Criteria 并写验收证据。

## 风险文件

| 文件 | 风险 | 处置 |
|---|---|---|
| `core/internal/ui/env.go` | 样式降级与交互判定共用 `isTerminalFile`，改坏会让真终端掉色或掉符号；取描述符的方式带副作用会破坏 `hook-serve` 的 deadline | S7 的真终端手测同时看颜色与符号；`TestResolveMatrix`、`TestNonTTYOutputHasZeroANSI` 保持全绿；描述符只经 `SyscallConn` 取，`terminal_unix_test.go` 在 WSL 上必须跑过 |
| `core/internal/cli/workflow.go` | 删函数后 `workflow.go:92` 的报错分支漏改会编译失败 | 编译即暴露；`go vet ./...` |
| `core/internal/cli/autoupdate.go` | 轮转插错位置（放在 spawn 之后）会让本轮子进程写进被改名的旧文件 | 轮转只在 `writeAutoUpdateLog` 之前调用一次，S4 的断言检查「子进程输出进入新日志」 |
| `core/go.mod` | `go mod tidy` 顺带改动无关行 | tidy 后看 diff，只接受 `charmbracelet/x/term` 的归类变化 |
| `.specrune/spec/cli-contract.md` | 正文余量只有 1219 B | 改完用 `TestSpecCheckGateSpecFilesFitMaxFileBytes` 把关，超了就撤回这处改动 |
| `.specrune/spec/core/ui-guidelines.md`、`engineering.md` | 被 `req:` 引用的锚点 | 只改条目文字，标题与 `{#…}` 不动 |

## 回滚点

- 整体一个提交，revert 即回滚；没有持久状态需要迁移。
- S2、S5 各自是独立的可提交单元：判定修正单独 revert 后 `update --yes` 重新挂死；日志轮转单独 revert 后日志回到无上限。
- 复现实验只在 `%TEMP%` 的仓库副本里跑，脚本结束自行清理；不碰本仓库工作区与全局技能目录。
