# specrune update --yes 在非 TTY 下挂死并无限写日志

## Goal

自动跟随升级拉起的 `specrune update --yes` 在没有终端的进程里能跑完并退出：冲突文件跳过、待确认迁移按备份执行、`.specrune/.version` 推进，和规范 `req:upgrade-contract#auto-update-actions` 写的一样。根因是 CLI 把空设备（Windows 的 `NUL`、Unix 的 `/dev/null`）当成了终端，这个判定是全 CLI 共用的，一并修正；`auto-update.log` 加大小上限与轮转，失控的子进程不再有无限大的落盘面。已发布的 v0.13.0 在 Windows 上每个项目、每个 CLI 版本都会留下一个挂死进程和一份只增不减的日志；在 Linux / macOS 上同一个误判让 `specrune init`（身份来自环境变量、不带旗标）在非交互 shell 里进了预览又被 EOF 取消——退出 0 却什么都没初始化。本任务让这两种形态都停止发生。

**跑通也算失败**：

- 只在 `update --yes` 这一条路径上加特判（比如带 `--yes` 就不进交互）——`init`、`import`、`workflow`、追踪模式切换在 stdin 是 `NUL` 时仍然会误入交互表单。
- 给子进程另传一个「非交互」环境变量来绕过，错误的判定原样留着——两处表达同一个事实，迟早再分叉。
- 只加日志轮转不修挂死——磁盘不会被写满，但升级永远不完成，`specrune.exe` 在挂死期间锁住不能重建。
- 顺手改掉 `--yes` 在真终端里的语义（让它连逐项询问也跳过），或者把 stdout 也算进交互判定（`specrune update | tee` 会从「能交互」退化成「跳过」）——这两条是产品行为变更，不在本任务范围，做了算越界。

## 与既有决策的关系

- **兑现** `req:upgrade-contract#auto-update-actions`：「`update --yes` 非交互下冲突跳过、迁移按备份执行」与 `req:core/ui-guidelines#validation-error-matrix`：「`Select` 的 `in` 非 TTY 返回 -1，绝不挂住等输入」。两条契约原文不动，本任务让实现追上。
- **保留** `req:upgrade-contract#auto-update-trigger` 的去重：失败不重试同一版本，`started` 状态只靠 `.version` 推进补成 `completed`。挂死过一次的项目不会自愈，靠换到修复后的 CLI 版本自然恢复，不新增超时重试。
- **修订** `req:core/ui-guidelines#scope-and-boundaries`：「TTY 判据各存一份」改为只有一份。
- **登记** `req:guides/logging-guidelines#two-output-streams` 留的口子：「真的出现第三个受众时……在本节补落盘位置与轮转策略」——`auto-update.log` 就是那个日志，补上。

## Confirmed Facts

完整调查见 `research/update-nul-stdin-hang.md`，以下是决定需求的几条。

### 判定：字符设备被当成终端

- `core/internal/ui/env.go:161-167` 的 `isTerminalFile` 与 `core/internal/cli/workflow.go:271-281` 的 `isTerminal` 同判据：`Stat().Mode()&os.ModeCharDevice != 0`。`env.go:147` 注释提到的 `cli` 侧 `isTerminalWriter` 已不存在。
- 探针实测（Windows 11）：`os.OpenFile(os.DevNull)` 的 mode 是 `Dcrw-rw-rw-`，两份实现都返回 true。`/dev/null` 同理。
- 正确判据是「句柄上能做终端操作」。依赖图里已有 `github.com/charmbracelet/x/term v0.2.2`（indirect，经 lipgloss 进入发布二进制），`term.IsTerminal(fd uintptr) bool` 的 Windows 实现是 `GetConsoleMode` 成败。标准库没有同类 API。

### detached 子进程的 stdin 恒为空设备

- `startDetachedAutoUpdate`（`core/internal/cli/autoupdate.go:718-740`）不设 `cmd.Stdin`，`os/exec` 的语义是子进程从空设备读；stdout、stderr 都是日志文件句柄。

### 挂死路径与实测

- `cmdUpdate`（`core/internal/cli/lifecycle.go:187`）里 `--yes` 只跳过 `:448` 的总确认；`:488` 的待确认迁移与 `:550` 的冲突六选一在「交互」下仍会问，后者经 `ui.Env.Select`（`core/internal/ui/prompt.go:98-99`）构造 huh 表单。表单从 `NUL` 读不到 EOF，渲染循环每帧写一个 `ESC[J`，不退出。
- 发行版 `v0.13.0` 二进制在仓库副本上实测：`update --yes < NUL > log` 21 秒未退出，日志每 3 秒增长约 540 B，尾部全是 `ESC[J`，`.version` 停在 `v0.12.1`；同一命令把 stdin 换成空的普通文件，3 秒内退出，两个冲突文件被跳过并告警，`.version` 变成 `v0.13.0`，日志零转义序列。
- Linux（WSL）上同一误判成立但后果不同：发行版 `update`（无 `--yes`）`< /dev/null` 会打印 `[Y/n]`、`init < /dev/null` 会进预览——都只可能在判为终端时发生；空设备在 Unix 上读到 EOF，表单随即退出，所以不挂死。代价换成另一种：`init`（身份取自 `SPECRUNE_DEVELOPER`）「已取消，未写入任何文件」却退出 0。数据见 research §4.1。
- v0.13.0..HEAD（22 个提交）没有提交动过这两处判定或 spawn/日志段。

### 连带后果

- `auto-update.log` 以 `O_APPEND` 打开（`autoupdate.go:514`、`:722`），无大小检查、无轮转；子进程直接持有句柄。
- 状态文件 `started` 只靠 `.version` 推进补完成（`:415-426`），宿主每轮把「升级已启动」回显进易变段。本仓库现在就是：`.state/auto-update.json` 记 `result: started`、`lastRunAt: 2026-12-10T09:52:24+08:00`，`.version` 是 `v0.12.1`。
- 会话 #149、#150 与本机记忆各记过一次同一现象的不同侧面（挂死进程、`< NUL` 会让 CLI 打开交互界面），都当环境规避处理，没有立项。

### 修判定的波及面

`stdinInteractive()` 共 13 个调用点，`ui.Checkbox` / `ui.Select` 是表单入口，清单见 research §6。每个调用点在非交互下都已有兜底（报错、默认动作或跳过加告警）。口径只看 stdin；TS 侧用 Node 的 `stdout.isTTY`，不受影响。

### 测试现状

所有构造 `App` 的测试都用 `Stdin: strings.NewReader("")`，靠「非 `*os.File`」判非终端；「`*os.File` 且是字符设备」没有用例。`req:guides/testing-guidelines#assertion-choice` 规定真机 TTY 边界不进单测。

### 规范与依赖登记

| 位置 | 现在的说法 |
|---|---|
| `core/ui-guidelines.md:24-25` | TTY 判据在 `ui` 与 `cli` 各存一份以避开依赖环 |
| `core/ui-guidelines.md:117` | `Select` 的 `in` 非 TTY → -1，绝不挂住 |
| `cli-contract.md:264-272` | 判定必须发生在构造表单之前（正文余量 1219 B） |
| `upgrade-contract.md:131-133`、`:152` | `update --yes` 的非交互语义；日志追加到 `auto-update.log` |
| `guides/logging-guidelines.md:21-22` | 第三个受众出现时登记日志落盘与轮转 |
| `engineering.md:25`、`:50`、`:66` | 直接依赖登记 6 个（`core/go.mod` 实际 7 个）；依赖原则 |

## 拆分决定

单任务，`decompose_reason` 见 task.json。判定、回归测试、日志轮转与规范同步是对同一个事故的五处落点；只合并不拆分，验收 5 条、交付物 3 项，未超阈值。

## Requirements

### R1 终端判定只有一份，且不再认空设备

1. `core/internal/ui` 导出唯一的终端判定（接收 `io.Reader` / `io.Writer` 形态均可），实现改为经 `SyscallConn` 取描述符后调 `term.IsTerminal`；不用 `f.Fd()`，它会让同一个文件之后的 deadline 失效，而 `hook-serve` 的超时正压在 stdio 的 deadline 上。非 `*os.File` 仍判否。`core/internal/cli/workflow.go` 的 `isTerminal` 删除，`stdinInteractive` 与 `workflow.go:92` 改调 `ui` 的导出函数。
2. `NUL`、`/dev/null`、普通文件、管道、`bytes.Reader` 一律非终端；真实控制台与伪终端仍是终端。
3. 判定口径不变：交互与否只看 stdin。样式降级仍只看各自的输出流。

### R2 `update --yes` 在空设备 stdin 下跑完退出

- 不新增特判。R1 生效后，待确认迁移落回「先备份再执行」，冲突文件落回「跳过并告警」，`.version` 推进，输出不含 `ESC[`。其余 12 个调用点同样受益，不逐个加判断。

### R3 `auto-update.log` 有上限

1. 每次触发（写摘要、spawn 之前）检查日志大小；达到上限（默认 256 KiB）就把 `auto-update.log` 改名为 `auto-update.log.1`，只保留这一代。
2. 轮转失败（Windows 下文件被残留进程占用导致改名失败）不阻断本次触发，照常追加。日志只服务排障，不进状态文件。

### R4 规范与依赖登记

1. `core/ui-guidelines.md`：判据改为一份并写明「字符设备不是终端」；错误矩阵补空设备一行。
2. `upgrade-contract.md#auto-update-actions`：日志一条补上限、轮转与失败降级；点明子进程 stdin 是空设备。
3. `guides/logging-guidelines.md`：登记 `auto-update.log` 的落盘位置与轮转策略。
4. `engineering.md`：直接依赖登记更正为实际数量，`charmbracelet/x/term` 入表（终端判定一行）。`cli-contract.md` 的交互组件段若需要改动，控制在既有余量内，否则只在 `ui-guidelines` 落内容并保持 `cli-contract` 的既有 `req:` 指针。

### R5 测试

- 判定：空设备、普通文件、`bytes.Reader` 三种输入判非终端（ui 包与 cli 包各一条，后者直接驱动 `stdinInteractive`）。unix 上另有一条：判定之后 `os.Pipe` 的读 deadline 仍生效（Windows 的匿名管道不支持 deadline，该用例只在 unix 编译）。
- 回归：`TestUpdateMigrationNonInteractiveFallsBackToBackup` 的同形用例把 `Stdin` 换成 `os.DevNull` 打开的 `*os.File`，断言回落到备份执行并留下 `.backup`；冲突路径同样一条，断言跳过、告警、无 `ESC[`。
- 轮转：超限触发改名且只留一代；未超限不动；改名失败时本次触发照常写入。
- 真终端正向用例按 `req:guides/testing-guidelines#assertion-choice` 不进单测，真机手测并把证据记进 `review.md`。

## Acceptance Criteria

- [x] `stdin` 是 `NUL`（Windows）或 `/dev/null`（Linux）时，`stdinInteractive()`、`ui.Select`、`ui.Checkbox` 都判为非终端；普通文件、管道、`bytes.Reader` 同样判否；仓库里终端判定只剩一份实现（产品代码里 `git grep "ModeCharDevice" core/` 零命中，只剩测试里的夹具前提检查）。
- [x] 用注入版本串的构建产物重跑复现：在含两个冲突文件的仓库副本上 `update --yes < NUL > log 2>&1` 在 10 秒内退出，`.specrune/.version` 等于工具版本，日志里 `ESC[` 计数为 0；Windows 与 Linux（WSL）各跑一次。
- [x] `auto-update.log` 达到 256 KiB 后的下一次触发把它改名为 `auto-update.log.1`（旧的 `.1` 被覆盖），本次摘要写进新建的空日志；日志被占用导致改名失败时触发照常完成。
- [x] research §8 表列出的规范位置改到与实现一致（判定一份、空设备非终端、日志上限与轮转、依赖登记），`specrune specs --check` 通过，`TestSpecCheckGateSpecFilesFitMaxFileBytes` 与 `TestSpecCheckGateActiveManifestsFitBudget` 通过。
- [x] `go test ./... -count=1` 在 Windows 与 WSL 全过，`go vet ./...`、`task lint` 无新增告警；在真实终端里手测 `specrune update`（有冲突文件时仍进入交互，停在总确认）与 `specrune init`（仍进一屏预览），结果记进 `review.md`。

### 验收证据（2026-12-10，工作提交 `c6dcd09f`、`1b586c38`）

- 第 1 条：`TestIsTerminalRejectsCharacterDevices`（ui）、`TestStdinInteractiveRejectsNullDevice`（cli）在 Windows 与 WSL 通过；`ui.Select` / `ui.Checkbox` 经同一个 `isTerminalFile`。`git grep "ModeCharDevice" core/` 只剩 `core/internal/ui/env_test.go:106` 的夹具前提检查；`cli.isTerminal` 已删除，`git grep "\.Fd()" core/` 零命中。
- 第 2 条：Windows——`.specrune/.runtime/repro-update-nul-verify.ps1` 用 `v0.13.0-22-g7d550d5a` 构建跑 `< NUL`：0 秒退出、日志零 `ESC[`、`.version` 变成 `v0.13.0-22-g7d550d5a`，对照组（空文件）输出逐字节相同；修复前同一实验 21 秒未退出、1308 个 `ESC`。WSL——Linux 构建同形实验 `exit=0 esc=0 version=v0.13.0-22-g7d550d5a`。
- 第 3 条：`TestAutoUpdateLogRotatesWhenOversize`（恰好 256 KiB 即轮转、覆盖旧 `.1`）、`TestAutoUpdateLogBelowCapIsAppended`（差一字节不轮转）、`TestAutoUpdateLogRotationFailureStillSpawns`（`.1` 位置被目录占住时 spawn 照常）全过；四个变异全被杀（`review.md` Round 1）。
- 第 4 条：`ui-guidelines.md`、`upgrade-contract.md`、`logging-guidelines.md`、`engineering.md`，加上 `directory-structure.md` 与 `cli-contract.md`（审查 F2 发现的遗漏）已改；`specrune specs --check` 通过，`TestSpecCheckGate*` 全过。
- 第 5 条：`go test ./... -count=1` Windows 293 秒全过、WSL 72 秒全过（另 cli 包 `-count=2` 113 秒全过）；`go vet ./...` Windows 与 Linux 通过，发布矩阵五个目标交叉 vet 通过；`task lint` 0 issues。真控制台对照（隐藏控制台窗口，`stdin_redirected=False`）：`update` 停在 `继续？ [Y/n]`，`init` 停在一屏预览；同一二进制 `< NUL` 分别退出 1。六选一在总确认之后、同一判定，未单独观察。
- 未验证：WSL 全量第一次在 cli 包报过一次 FAIL（输出未保存），同代码随后四次通过，未定位到用例（`review.md` Round 2）。

## 交付物

1. 终端判定修正：`core/internal/ui`（唯一实现）与 `core/internal/cli/{prompt,workflow}.go`（改调），及 ui、cli 两包的判定与 `update` 回归测试。
2. `auto-update.log` 轮转：`core/internal/cli/autoupdate.go` 及测试。
3. 规范同步：`.specrune/spec/` 的 `core/ui-guidelines.md`、`upgrade-contract.md`、`guides/logging-guidelines.md`、`engineering.md`（`cli-contract.md` 仅在余量允许时动）。

## Out of Scope

- `started` 状态的超时重试或自愈：规范写明失败不重试同一版本；换到修复后的 CLI 版本会自然重新触发。
- detached 子进程的看门狗、超时，或 Windows 下用管道给子进程输出限流：根因修掉后没有失控的写入者。
- 检测或清理机器上残留的 v0.13.0 挂死进程（产品化进 `doctor`）：升级到修复版前手工结束即可，本机现在没有残留。
- 发布修复版：v0.13.0 用户要拿到修复需要一个 patch release，走发布流程，不在本任务。
- `--yes` 语义扩展；交互判定纳入 stdout；TS 侧 TTY 判定（Node 的 `isatty` 是对的）。
- `init` 非交互路径的其它行为（#150 提过的「非 TTY 下取消后仍打印已初始化」，未核实是否仍在，另立项）。

## Open Questions

无阻塞项。两个默认值写在 design 决策摘要里，用户可改：

1. 日志上限 256 KiB、保留一代。
2. 终端判定用 `charmbracelet/x/term`（已在依赖图），不自己写平台分文件。

## Risks

- **判定变严是可见的行为变化**：(a) 真终端里故意 `< NUL` 跑交互命令的用户，从「弹出交互界面」变成「走非交互路径」，那本来就是误判；(b) Linux / macOS 上 `specrune init < /dev/null`（无旗标）从「预览后取消、退出 0、未写入」变成「按非交互路径执行」——有身份就真初始化，没有就报「缺少开发者身份」。(b) 是纠正：旧行为报成功却什么都没做。
- **MSYS / mintty（Git Bash 默认终端）**：stdin 是管道，改前改后都判非终端，没有回退，也没有改善。
- **轮转对被占用的日志无效**：旧版挂死进程还在时 `auto-update.log` 改不了名，本次照常追加；修复版不产生新的挂死进程，这种并存只出现在升级过渡期。
- **直接依赖多一个**：`charmbracelet/x/term` 从 indirect 变 direct，依赖树与 `go.sum` 不变，`engineering.md` 的登记数字要跟着改。

## Coverage taxonomy

| 类别 | 状态 | 落点 |
|---|---|---|
| Goal & scope | covered | Goal、反目标、Out of Scope |
| Domain & data | covered | 终端判定的输入形态（R1.2）、日志文件与 `.1` 两代（R3）、状态文件不变 |
| Interaction & states | covered | `update` 三处交互点在非交互下的动作（R2）、`started` 状态不动（保留去重） |
| Non-functional quality | covered | 磁盘不再被日志写满、exe 不再被长期占用、无新增常驻面或网络面 |
| Integration & dependencies | covered | `os/exec` 对空 stdin 的语义、`charmbracelet/x/term` 的平台实现、依赖登记（R4.4） |
| Edge cases & failure handling | covered | 轮转改名失败降级（R3.2）、日志不存在或未超限不动、13 个调用点的既有兜底 |
| Constraints & trade-offs | covered | 单任务理由、判定口径只看 stdin、真终端正向用例走手测 |
| Completion signals | covered | Acceptance Criteria 五条、R5 测试清单 |

## Implicit requirements sweep

| 项 | 判定 | 说明 |
|---|---|---|
| 崩溃时不丢不重的数据 | applied | 日志只服务排障，轮转丢的是上一代；状态文件、`.version`、备份的写入路径不变 |
| 敏感 / 个人数据 | not-applying | 日志内容仍是命令行与子进程输出，没有新增数据种类 |
| 权限 | applied | 子进程环境仍固定 `SPECRUNE_AUTO_UPDATE=0`；不新增写盘目录，`.state/` 仍在 `.gitignore` |
| 审计痕迹 | applied | 每次触发的摘要仍先于 spawn 写入日志；轮转保留上一代 |
| 失败时用户看到什么 | applied | 冲突被跳过时 stderr 告警（既有文案）；轮转失败静默，日志照常可读 |
| 谁依赖现状 | applied | 依赖「`NUL` 被判终端」的只有误入交互这一种结果，没有调用方依赖它；真终端行为不变 |
| 无障碍 / 本地化 / 合规 | not-applying | 没有新增界面或文案语言 |
