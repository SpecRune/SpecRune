# 设计：终端判定不再认空设备，自动升级日志有上限

## 结论

挂死的根因是一个判据：`ModeCharDevice`。空设备（`NUL`、`/dev/null`）是字符设备，于是被当成终端，CLI 以为有人在敲键盘。把判据换成「句柄上能做终端操作」，全 CLI 的 13 个交互入口一次修正，`update --yes` 自然落回规范写好的非交互动作。日志另加一道按大小的轮转，作为子进程再次失控时的减害。

```
宿主钩子 ─▶ hook-serve ─▶ spawn <exe> update --yes        （stdin = NUL，stdout/stderr = auto-update.log）
                                  │
                                  ▼
                         stdinInteractive()
              ┌────────────────────┴────────────────────┐
        现在：NUL 的 mode 带             改后：GetConsoleMode(NUL) 失败
        ModeCharDevice → true                  → false
              │                                      │
              ▼                                      ▼
   冲突六选一 ui.Select → huh 表单       冲突跳过 + 告警，迁移按备份执行
   从 NUL 读不到 EOF，每帧写 ESC[J                 │
   不退出；.version 不推进；                 写 .version，退出
   状态停在 started；日志无限增长                 │
                                                 ▼
                                  下一轮 hook：started → completed
```

## 架构与边界

| 层 | 改动 | 不变 |
|---|---|---|
| `core/internal/ui` | 终端判定的唯一实现换成 `term.IsTerminal`；对外导出 `IsTerminal` | `Env` 的样式降级矩阵、`Checkbox` / `Select` 的非交互短路位置（仍在构造表单之前） |
| `core/internal/cli` | 删掉自己那份 `isTerminal`，`stdinInteractive` 与 `workflow.go` 改调 `ui.IsTerminal` | 13 个调用点的非交互兜底、`confirmPrompt` 的 EOF 语义 |
| `core/internal/cli/autoupdate.go` | 写摘要、spawn 之前轮转一次日志 | spawn 方式、状态文件、锁、去重、`SPECRUNE_AUTO_UPDATE=0` |
| `core/go.mod` | `github.com/charmbracelet/x/term` 从 indirect 提为 direct | 模块图与 `go.sum`（该模块本就在发布二进制里） |
| 规范 | 四份规范的对应条款（见「规范」） | 锚点 |

边界没有移动：`ui` 仍不依赖 `cli`，合并方向是 `cli` → `ui`（`cli/prompt.go` 已经 import `ui`，不成环）；判定口径仍是「stdin 是不是终端」。

## 终端判定

```go
// core/internal/ui/env.go

// IsTerminal 报告 r 是否直连终端：只有 *os.File 且句柄上能做终端操作才算。
// 字符设备位不是判据——NUL 与 /dev/null 都是字符设备，exec.Cmd 不设 Stdin 时
// 子进程拿到的正是它。
func IsTerminal(r any) bool {
	f, ok := r.(*os.File)
	return ok && isTerminalFile(f)
}

func isTerminalFile(f *os.File) bool {
	conn, err := f.SyscallConn()
	if err != nil {
		return false
	}
	terminal := false
	_ = conn.Control(func(fd uintptr) { terminal = term.IsTerminal(fd) })
	return terminal
}
```

- 描述符经 `SyscallConn` 取，不用 `f.Fd()`：后者的文档契约是「调用之后同一文件的 SetDeadline 失效」，2026-12-10 在 Linux 上实测成立（未到期的读 deadline 不再触发）。`hook-serve` 的超时正压在 stdio 的 deadline 上，一个纯查询不能带这种副作用。

- `isTTY(w io.Writer)`、`isTTYReader(r io.Reader)` 保留为类型收窄的薄包装，内部仍走 `isTerminalFile`，三处调用点不用改签名。
- `core/internal/cli/workflow.go` 删 `isTerminal`；`prompt.go:22` 改成 `a.Stdin != nil && ui.IsTerminal(a.Stdin)`，`workflow.go:92` 改成 `!ui.IsTerminal(a.Stdin)`。`env.go:147` 那句指向不存在的 `isTerminalWriter` 的注释一并改掉。
- `charmbracelet/x/term` 的 Windows 实现是 `windows.GetConsoleMode` 成败，Unix 是 termios ioctl。huh / bubbletea / lipgloss 自己判终端用的也是这个包，「我们判它是终端」与「表单库认为自己在终端里」从此同源，不会出现两边结论相反的组合。

| 输入形态 | 现在 | 改后 |
|---|---|---|
| 真实控制台（conhost、Windows Terminal、VS Code 终端）、Unix 伪终端 | 终端 | 终端 |
| `NUL`、`/dev/null`、`/dev/zero` 等字符设备 | **终端（错）** | 非终端 |
| 同上，在 Linux / macOS 的后果 | 误入表单后读到 EOF 退出，`init` 表现为「已取消」却退出 0 | 走非交互路径 |
| 普通文件、管道（含 `echo y \| specrune …`、`< 空文件`） | 非终端 | 非终端 |
| `bytes.Reader`、`strings.Builder` 等非 `*os.File` | 非终端 | 非终端 |
| MSYS / mintty（stdin 是管道） | 非终端 | 非终端 |

## `update` 在非交互下的动作（不新增代码）

R1 生效后，`cmdUpdate` 三个交互点各自走既有兜底：

| 交互点 | 非交互动作 | 既有位置 |
|---|---|---|
| `:448` 总确认 | `--yes` 已跳过；没有 `--yes` 时 `requireInteractive` 报错 | `lifecycle.go:61` |
| `:488` 待确认迁移逐条三选一 | `MigrationActionBackupRename`（先备份再执行） | `lifecycle.go:488-497` |
| `:550` 冲突文件六选一 | 跳过，结尾 stderr 告警「有冲突文件被跳过」 | `lifecycle.go:586-591` |

这与 `req:upgrade-contract#auto-update-actions` 的文字逐条一致，不需要也不应该再给 `--yes` 加新分支。

## 日志轮转

```go
// core/internal/cli/autoupdate.go

// autoUpdateLogCap 是 auto-update.log 触发轮转的大小。正常的自动升级一次写几 KB
// （update 的输出加各宿主安装器的输出），256 KiB 够几十次；超过它几乎只可能是子进程失控。
const autoUpdateLogCap = 256 * 1024

// rotateAutoUpdateLog 在本次触发写摘要、spawn 之前调用一次：日志达到上限就改名为
// auto-update.log.1，只留这一代。改名失败按「不轮转」处理——Windows 下旧进程还握着
// 句柄时改名会被拒，而日志只服务排障，不能因为它挡住升级。
func rotateAutoUpdateLog(repoRoot string) {
	path := autoUpdateLogPath(repoRoot)
	info, err := os.Stat(path)
	if err != nil || info.Size() < autoUpdateLogCap {
		return
	}
	_ = os.Rename(path, path+".1")
}
```

- 调用点只有一处：`runAutoUpdate` 里 `writeAutoUpdateLog(…)`（`:378`）之前。所有 spawn 都在它之后，子进程拿到的是轮转后的新文件。
- 单个日志文件的最大体积是「上限 + 本次触发之后的写入量」。轮转挡不住一次正在进行的失控写入（那是子进程直接持有的句柄），它保证的是**下一次触发之前**一定回到上限以内。失控写入的根因已由终端判定修掉。
- 轮转失败不写状态文件、不改退出行为：状态文件是插件读取的稳定接口，排障细节留在日志里。

## 兼容与迁移

| 场景 | 结果 |
|---|---|
| v0.13.0 留下的 `started` 记录 | 换到修复后的 CLI 版本时 `lastCheckedVersion` 变化，走全量检测并重新触发；同一版本不重试的规则不变 |
| 机器上还有 v0.13.0 的挂死进程 | 它仍握着 `auto-update.log`，本次轮转改名失败、照常追加；修复版不再产生新的挂死进程。升级前手工结束它们即可，不写进产品 |
| 已有的大日志 | 首次触发超过 256 KiB 就轮转，`.1` 保留一份，之后每代最多约 256 KiB |
| 真终端里的交互命令 | 行为不变（`specrune update` 有冲突仍弹六选一，`specrune init` 仍进一屏预览） |
| `specrune update \| tee log`（真终端） | stdin 仍是终端，仍可交互；不变 |
| CI、宿主钩子、`< NUL` | 从「误入交互」变成走非交互路径；每个调用点的兜底早已存在并有测试 |
| Linux / macOS 的 `specrune init < /dev/null`（无旗标） | 从「进预览、EOF 取消、退出 0、未写入」变成走非交互路径：有身份就初始化，没有就报「缺少开发者身份」 |
| 构建产物 | 依赖模块集合与 `go.sum` 不变；`charmbracelet/x/term` 的代码本来就在二进制里 |

## 失败模式

| 条件 | 行为 |
|---|---|
| `auto-update.log` 不存在或小于上限 | 不轮转 |
| 日志达到上限、`.1` 已存在 | `os.Rename` 覆盖旧的 `.1`（Windows 走 `MoveFileEx(REPLACE_EXISTING)`，Unix 是原子 rename） |
| 日志被其它进程占用、改名失败 | 不轮转，本次摘要与子进程输出照常追加 |
| `.state/` 不可写 | 沿用现状：状态写不进去就放弃 spawn；轮转的 `os.Stat` 失败即 no-op |
| stdin 是字符设备但不是终端 | 判非终端，走各调用点的非交互兜底 |
| `a.Stdin` 为 nil | `stdinInteractive()` 短路为 false（既有判断保留） |

## 权衡

- **判据变严 vs 兼容**：唯一的行为倒退面是「真终端里故意 `< NUL` 跑交互命令」，那正是要修的误判。
- **直接依赖 +1 vs 自写平台分文件**：`x/term` 一行调用，换掉三份平台文件和 ioctl 常量的维护；模块已在依赖图里，代价只是 `engineering.md` 的登记数字。
- **轮转只在触发时发生 vs 持续封顶**：持续封顶需要管道加看护，而 `hook-serve` 必须立即返回，看护就是新的常驻面。根因修掉后，剩余风险是「升级过渡期里旧进程的残留写入」，由手工结束进程覆盖。
- **留一代 vs 留多代**：排障看的是「上一次发生了什么」，两份（当前 + 上一代）够用；多代只是多占磁盘。

## 回滚

一个提交整体 revert。没有持久状态需要迁移：日志与 `.1` 都是可删的诊断文件，状态文件格式不变。revert 后 v0.13.0 的行为原样恢复（`NUL` 被判终端、日志无上限）。

## 规范

| 文件 | 改动 |
|---|---|
| `.specrune/spec/core/ui-guidelines.md` `#scope-and-boundaries` | `:24-25`「各存一份…避开这个环」改为：判定只有一份，在 `core/internal/ui`（`IsTerminal`），`cli` 经 `ui` 调用；判据是终端操作探测，不是字符设备位；口径只看 stdin；描述符经 `SyscallConn` 取、不改 poller 状态 |
| 同文件 `#validation-error-matrix` | `:117` 一行补「`in` 是空设备（`NUL` / `/dev/null`）」与非 TTY 同列 |
| `.specrune/spec/upgrade-contract.md` `#auto-update-actions` | `:131-133` 点明子进程 stdin 是空设备、因此按非交互处理；`:152` 日志一条补上限 256 KiB、改名为 `.log.1`、只留一代、改名失败照常追加 |
| `.specrune/spec/guides/logging-guidelines.md` `#two-output-streams` | `:21-22` 的口子落地：登记 `auto-update.log` 的受众（无人盯终端的自动升级）、落盘位置、轮转策略 |
| `.specrune/spec/engineering.md` `#go-engineering-constraints` | `:25` 直接依赖数改成实际数量；依赖选型表加「终端判定 → `charmbracelet/x/term`」一行，`:66` 的说明同步 |
| `.specrune/spec/core/directory-structure.md` `:36-40` 导入方向一段与 `core/internal/specrune/dirstructure_test.go:17` 注释 | 「`isTerminalFile` 在 `ui` 与 `cli` 各存一份」改为只有一份、方向 `cli→ui`；允许表不变 |
| `.specrune/spec/cli-contract.md` `#cli-style-contract` | 交互组件段的「非交互 stdin」加半句「含空设备」，不超过 1219 B 余量；放不下就不动，由 `ui-guidelines` 承载 |

动手前重读目标文件；`cli-commands.md` 的拆页（任务 `12-10-cli-commands-split-pages`）与本任务无文件交集。

## 决策摘要

| 决策 | 选择 | 原因 | 代价 / 权衡 | 影响范围 | 重新评估条件 |
|---|---|---|---|---|---|
| D1 终端判定 | `charmbracelet/x/term.IsTerminal`，全 CLI 一份，放在 `core/internal/ui`；描述符经 `SyscallConn` 取 | 字符设备位把空设备判成终端；与 huh / bubbletea 同源，结论不会相反。`f.Fd()` 会让同一文件之后的 deadline 失效，纯查询不能带这个副作用 | 直接依赖 +1（模块已在依赖图） | `core/internal/ui`（含 `terminal_unix_test.go`）、`core/internal/cli/{prompt,workflow}.go`、`core/go.mod`、`engineering.md` | 需要识别非控制台的 Windows 终端（如 MSYS 伪终端）时 |
| D2 判定口径 | 只看 stdin | 现有 13 个调用点的语义与测试都建立在它上面；纳入 stdout 会让 `\| tee` 失去交互 | stdout 重定向时仍可能盲交互（现状，极少见） | 全部交互命令 | 出现「stdout 非终端却要求交互」或相反的事故 |
| D3 `--yes` 语义 | 不变 | 非交互动作由判定决定，规范已有明文；扩展 `--yes` 是另一条产品决策 | 真终端里 `--yes` 仍逐项问 | `update` | 用户明确要批处理语义 |
| D4 日志封顶 | 触发前按大小轮转、留一代、失败降级 | 实现最小；不留常驻面；排障只需当前与上一代 | 挡不住进行中的失控写入；过渡期改名可能失败 | `autoupdate.go`、`upgrade-contract.md`、`logging-guidelines.md` | 单次正当运行的输出超过上限，或需要多代留存 |
| D5 `started` 不加超时 | 不变 | 规范写明失败不重试同一版本；换 CLI 版本自然恢复 | 挂死过一次的项目在本版本内不自愈 | 无 | 再次出现「挂死且长期没人发现」 |

## 备选方案

| 方案 | 结论 | 放弃原因 |
|---|---|---|
| `update` 对 `--yes` 加特判，跳过逐项交互 | 不采用 | 只修一条路径；`init`、`import`、追踪模式在 `< NUL` 下照样误入表单 |
| 给跟随链子进程传 `SPECRUNE_NON_INTERACTIVE=1` 之类的旁路 | 不采用 | 同一个事实两处表达，CI 与手工 `< NUL` 仍会踩判定 |
| 判定里排除 `NUL` / `/dev/null`（黑名单） | 不采用 | `/dev/zero`、`/dev/full`、`CON` 仍是字符设备，黑名单永远漏；判据本身要换 |
| `github.com/mattn/go-isatty` | 备选 | 同在依赖图；选 `x/term` 是为了与 huh / bubbletea 同源 |
| 用 `x/sys` 自写 `GetConsoleMode` + termios ioctl | 不采用 | 三份平台文件重复上游；直接依赖数不变但代码与维护面变大 |
| 只给 `update` 的输出做转义剥离，让日志小一点 | 不采用 | 进程仍不退出，`.version` 不推进，exe 仍被锁 |
| 日志截断到 0 而不是轮转 | 不采用 | 丢掉上一代的失败原因，而规范依赖「失败原因已在日志里」 |
| 管道 + 看护进程给子进程输出限流 | 不采用 | `hook-serve` 必须立即返回，看护进程是新的常驻面 |
| `started` 超时后重试 | 不采用 | 违反「失败不重试同一版本」，回到失败重试轰炸 |

## 验证方式

- 单元（`core/internal/ui`）：`NUL` / `/dev/null` 打开的 `*os.File`、普通文件、`bytes.Reader` 判非终端；`isTTY` / `isTTYReader` 经同一实现。unix 上另有一条：判定之后 `os.Pipe` 的读 deadline 仍生效，对「换回 `f.Fd()`」的变异敏感。
- 单元（`core/internal/cli`）：`Stdin` 为空设备时 `stdinInteractive()` 为 false。
- 集成：`TestUpdateMigrationNonInteractiveFallsBackToBackup` 与冲突用例各加一条空设备 stdin 的同形用例，断言动作、`.backup`、告警、输出无 `ESC[`。
- 轮转：超限改名且覆盖旧 `.1`；未超限不动；`.1` 是目录时改名失败、本次摘要仍写入原日志且 spawn 照常。
- 真机（Windows）：注入版本串的构建产物重跑 `.specrune/.runtime/repro-update-nul.ps1` 的 A 组，10 秒内退出、`.version` 推进、日志零 `ESC[`；Windows Terminal 里手测 `specrune update`（有冲突时弹六选一）与 `specrune init`（进预览）。
- 真机（WSL）：`go test ./... -count=1`；`bash -c 'specrune update --yes < /dev/null > log 2>&1'` 的同形复现。
- 全量：`go vet ./...`、`task lint`、`specrune specs --check`、`TestSpecCheckGate*`。
