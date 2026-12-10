# 调查：detached `specrune update --yes` 在非 TTY 下挂死并无限写日志

> 证据卡
>
> - **status**：VERIFIED（判定误判与挂死路径读码 + 探针实测 + 发行版二进制端到端复现；对照组证明判定正确时同一条命令能跑完）
> - **sources**：`core/internal/ui/env.go`、`core/internal/ui/prompt.go`、`core/internal/cli/{prompt,workflow,lifecycle,autoupdate,autoupdate_windows,hookserve,misc,import_flow,tracker_mode}.go` 及对应测试；`.specrune/spec/{upgrade-contract,cli-contract,core/ui-guidelines,guides/logging-guidelines,guides/testing-guidelines,engineering}.md`；`.specrune/.state/auto-update.{json,log}`；会话记录 #149（`20261207T055116-8036.md`）、#150（`20261207T094508-99d3.md`）
> - **revision**：`7d550d5a`（master，v0.13.0 之后 22 个提交；v0.13.0..HEAD 没有提交动过 TTY 判定、`autoupdate.go` 的 spawn/日志段）
> - **调查方式**：主会话 inline 完成，没有派发子代理。复现实验脚本留在本机草稿区 `.specrune/.runtime/repro-update-nul.ps1`（gitignored，不在提交里）。

本文只描述现状，不含改法。

## 1. TTY 判定把空设备当成终端

两份同判据的实现：

| 位置 | 签名 | 判据 |
|---|---|---|
| `core/internal/ui/env.go:161-167` | `isTerminalFile(f *os.File) bool` | `f.Stat()` 的 `Mode()&os.ModeCharDevice != 0` |
| `core/internal/cli/workflow.go:271-281` | `isTerminal(r interface{ Read([]byte) (int, error) }) bool` | 断言 `*os.File` 后同上 |

`env.go:147` 的注释说「与 cli 侧 isTerminalWriter 同判据」，但仓库里已经没有 `isTerminalWriter` 这个符号（`git grep` 仅命中该注释）。

字符设备位不等于终端。探针（临时测试，跑完已删，Windows 11，Go 1.27.5）：

| 句柄 | `Stat().Mode()` | `isTerminalFile` |
|---|---|---|
| `os.OpenFile(os.DevNull)`（Windows 是 `NUL`） | `Dcrw-rw-rw-` | **true** |
| 普通文件 | `-rw-rw-rw-` | false |
| 本会话 `go test` 进程的 `os.Stdin`（PowerShell 工具传入，即 `NUL`） | `Dcrw-rw-rw-` | **true** |

Unix 上 `/dev/null` 同样是字符设备，判据同样误判（Linux 实测见 §4.1）。差别在后果：`read(2)` 对 `/dev/null` 返回 EOF，huh 表单读到 EOF 就退出，所以 Unix 上不挂死，表现是「进了交互又被取消」。

正确的判据是「这个句柄上能不能做终端操作」：Windows 问 `GetConsoleMode`，Unix 问 `termios` 的 `TCGETS`/`TIOCGETA`。依赖图里已有现成实现：

- `github.com/charmbracelet/x/term v0.2.2`（`go.mod` 里是 indirect，经 `lipgloss/v2` 被 `internal/ui` 引入，在发布二进制里）：`term.IsTerminal(fd uintptr) bool`，Windows 实现是 `windows.GetConsoleMode` 成败，Unix 实现是 termios ioctl（模块缓存 `term_windows.go`、`term_unix*.go`）。
- `github.com/mattn/go-isatty v0.0.20`（indirect，经 `modernc.org/sqlite → libc` 引入）。
- 标准库没有 TTY 判定 API（`go doc os` 无 Terminal 相关符号）。

## 2. detached 子进程的 stdin 就是空设备

`startDetachedAutoUpdate`（`core/internal/cli/autoupdate.go:718-740`）：`cmd.Dir`、`cmd.Env`、`cmd.Stdout`/`cmd.Stderr = logFile` 都设了，**没有设 `cmd.Stdin`**。`os/exec` 对 `Stdin == nil` 的定义是「子进程从空设备读」（`os.DevNull`）。Windows 另加 `CREATE_NO_WINDOW`（`autoupdate_windows.go:14-20`）。

所以跟随链拉起的 `specrune update --yes` 恒定运行在「stdin = `NUL`，stdout/stderr = 日志文件」之下。

## 3. 挂死路径

`cmdUpdate`（`core/internal/cli/lifecycle.go:187`）的交互点：

| 行 | 交互 | 守卫 | `--yes` 是否跳过 |
|---|---|---|---|
| `:448` | `confirmPrompt("继续？")` | `stdinInteractive()`（`prompt.go:22-24`） | 是 |
| `:488-489` | 待确认迁移逐条三选一 | `if a.stdinInteractive()` | 否 |
| `:550` | 冲突文件六选一 `chooseOption` | `ui.Select` 内部判定 | 否 |

`chooseOption` → `ui.Env.Select`（`core/internal/ui/prompt.go:98-99`）：`!isTTYReader(in)` 才短路返回 -1。stdin 是 `NUL` 时 `isTTYReader` 为 true，于是构造 huh 表单并 `Run()`。huh/Bubble Tea 随后从 `NUL` 读输入：Windows 的 `ReadFile` 对 `NUL` 返回 0 字节且无错误，既不是 EOF 也不是可解析的按键，渲染循环每帧写一个 `ESC[J`（huh inline 渲染器清行序列），进程不退出。Unix 上同一处误判走到表单后读到 EOF，表单退出，进程跟着结束（§4.1）。

规范早已写明预期行为，实现没有兑现：

- `upgrade-contract.md:131`：「spawn 当前可执行文件的 `update --yes`（**非交互下冲突跳过、迁移按备份执行**，保持『安全自动』）」。
- `core/ui-guidelines.md:117`：「`Select` 的 `in` 非 TTY 或 `items` 为空 → 返回 -1，**绝不挂住等输入**」。
- `cli-contract.md:269-271`：「判定必须发生在构造表单之前……绝不把 Bubble Tea 程序交给管道运行」。

## 4. 端到端复现（发行版 `bin/specrune_v0.13.0_windows_amd64.exe`）

方法：`git archive HEAD` 解到 `%TEMP%` 的两份副本（`.specrune/.version` = `v0.12.1`，`workflow.md` 与 `.gitignore` 有本地改动 → 两个冲突文件），各跑一次 `update --yes`，stdout/stderr 重定向到文件，3 秒一采样，21 秒未退出则 `taskkill /T`。

| | A：`< NUL`（detached 的真实形态） | B：`< 空_普通_文件` |
|---|---|---|
| 退出 | 21 秒内未退出，被杀 | 3 秒内退出 |
| 日志字节（逐 3 秒） | 1922 → 2468 → 3008 → 3551 → 4091 → 4634 → 5177（约 180 B/s，恒定） | 1090 |
| `ESC` 计数 | 1308 | 0 |
| 停在哪 | `--- 处理冲突 ---` 之后；尾部全是 `ESC[J` | 走完，`更新完成。（v0.12.1 → v0.13.0）` |
| 冲突文件 | 未处理 | `跳过: .specrune/.gitignore`、`跳过: .specrune/workflow.md`，stderr 告警「! 有冲突文件被跳过（非交互环境拿不到选择）…」 |
| `.specrune/.version` | 仍是 `v0.12.1` | `v0.13.0` |

B 组等于「判定正确时 A 组会走的那条路」：同一份二进制、同一个项目、同一组冲突，只换 stdin 的设备类型，命令就能按规范跑完。日志开头还有一段 huh 的终端能力探测序列 `ESC[?2026$p ESC[?2027$p ESC[?25l ESC[?2004h ESC[?1004h`，是表单启动的标志。

### 4.1 Linux 对照（WSL，`bin/specrune_v0.13.0_linux_amd64` 与修复后的构建）

仓库副本同上，stdin 都是 `< /dev/null`，`env -i` 干净环境，12 秒超时。

| 命令 | v0.13.0 发行版 | 修复后的构建 |
|---|---|---|
| `update --yes`（两个冲突文件） | 0 秒退出，冲突跳过并告警，`.version` 推进 | 相同，输出逐字节一致 |
| `update`（无 `--yes`） | 打印 `继续？ [Y/n]`，读到 EOF 后「未读到输入，按否处理」，再报「拒绝在非交互 shell…」，退出 1 | 不打印提示，直接报「拒绝在非交互 shell…」，退出 1 |
| `init`（无旗标，身份取自 `SPECRUNE_DEVELOPER`） | 进一屏预览，读到 EOF 后「已取消，未写入任何文件」，**退出 0，`.specrune/` 不存在** | 走非交互路径，完成初始化，退出 0 |
| `init`（无旗标、无身份） | 同上，预览后取消，退出 0 | 「缺少开发者身份」，退出 1 |
| `init --developer alice` | 正常初始化（给了旗标不进预览） | 相同 |

发行版在 `update`（无 `--yes`）上打印了 `[Y/n]`、在 `init` 上进了预览，两件事都只可能在「判为终端」时发生——Unix 上的误判成立。挂死只在 Windows，因为只有 Windows 的空设备读不到 EOF。

## 5. 连带后果

- **日志无上限**：`appendAutoUpdateLog`（`autoupdate.go:509-520`）与 `startDetachedAutoUpdate`（`:722`）都以 `O_APPEND` 打开同一个 `auto-update.log`，没有大小检查、没有轮转。子进程直接持有文件句柄，父进程退出后无人约束它的写入量。
- **状态卡在 `started`**：`maybeTriggerAutoUpdate`（`:148-206`）对「`lastCheckedVersion` 等于当前 CLI 且 `result == started`」的分支只调 `reconcileAutoUpdateState`（`:415-426`）——项目骨架 `.version` 没推进就原样返回。同一 CLI 版本不会再触发第二次。这是规范写明的去重（`upgrade-contract.md:144`「失败不重试同一版本」），不是缺陷，但它意味着挂死过一次的项目不会自愈。
- **宿主每轮回显**：pi / OpenCode 插件读状态文件，在易变段追加「升级已启动」。本会话开头看到的「SpecRune 自动升级已启动（CLI v0.13.0-15-gc9980ae2）」就是 `.specrune/.state/auto-update.json`（`lastRunAt: 2026-12-10T09:52:24+08:00`，`result: started`）的回显，不是新一轮 spawn。
- **exe 被锁**：Windows 上运行中的 `specrune.exe` 不能被覆盖，挂死期间无法重新构建到同一路径。

本机现状（2026-12-10 18:15）：没有残留的 `specrune.exe` 进程；`auto-update.log` 65536 B，内容是 `ESC[J` 的连续重复（文件从单元中间开始，是被人工截断过的尾部）；`.specrune/.version` = `v0.12.1`。

## 6. 同一判定的全部调用点

修判定是横向改动，受益面与波及面都是下面这些：

| 调用点 | 用途 | 非交互时的既有兜底 |
|---|---|---|
| `lifecycle.go:29` `confirmPrompt` | 8 个生命周期确认 | 返回 false → `requireInteractive` 报错（`:61`） |
| `lifecycle.go:488` | update 待确认迁移逐条选择 | `MigrationActionBackupRename` |
| `lifecycle.go:550`（经 `ui.Select`） | update 冲突六选一 | 跳过 + 告警（`:586-591`） |
| `misc.go:133` `initPreviewGate` | init 一屏预览的放行条件 | 走老路径（旗标 / 环境变量 / 既有 `.developer`） |
| `misc.go:175`、`:192` | init 问开发者名、问是否启用 monorepo | 不问；monorepo 只在 stderr 提示 |
| `import_flow.go:191`、`:409`、`:837` | import 的三个确认 | 报错退出 |
| `tracker_mode.go:265`、`:305` | 追踪模式切换的确认 | 报错 / 非交互路径 |
| `workflow.go:56`、`:92` | workflow 模板选择 | 报错退出 |
| `ui/prompt.go:47` `Checkbox`、`:99` `Select` | huh 表单入口 | 报错 / 返回 -1 |
| `ui/env.go:149` `isTTY` | 样式降级（看 stdout） | 零 ANSI |

`stdinInteractive` 口径只看 stdin，不看 stdout；TS 侧（`npm/cli/lib/installer-core.mjs:588`、`:714`）用的是 Node 的 `stdout.isTTY`，不受影响。

## 7. 测试盲区

- `lifecycle_test.go` 里构造 `App` 的 9 处全部是 `Stdin: strings.NewReader("")`——非 `*os.File`，类型断言直接判非终端。`TestUpdateMigrationNonInteractiveFallsBackToBackup`（`:498-521`）、`TestSelectNonInteractiveReturnsMinusOne`（`ui/prompt_test.go:162`）、`TestCheckboxRejectsNonTerminal`（`:197`）覆盖的都是这一形态。
- `TestIsTTY`（`ui/env_test.go:84-92`）只测 `bytes.Buffer` 与非 `*os.File`。
- 「`*os.File` 且是字符设备」这一形态没有任何用例。
- `guides/testing-guidelines.md:131-133` 规定「真机 TTY 边界不进单测，在用例里写明它刻意不覆盖什么」——正向用例（真终端判为终端）按规范走真机手测。

## 8. 规范现状

| 条款 | 现在的说法 |
|---|---|
| `core/ui-guidelines.md:24-25` | 「TTY 判据 `isTerminalFile` 在 `core/internal/ui/env.go` 与 `cli` 侧各存一份，就是为了避开这个环」（`ui` 不反向依赖 `cli`） |
| `core/ui-guidelines.md:117` | `Select` 的 `in` 非 TTY → 返回 -1，绝不挂住等输入 |
| `cli-contract.md:264-272` | 交互组件：非交互 stdin 的降级语义不变，判定必须发生在构造表单之前 |
| `upgrade-contract.md:131-133`、`:152` | `update --yes` 非交互下冲突跳过、迁移按备份执行；日志追加到 `auto-update.log`（无上限、无轮转的说明） |
| `guides/logging-guidelines.md:21-22` | 「真的出现第三个受众（长期运行、无人盯终端）时再引入日志文件，并在本节补落盘位置与轮转策略」——`auto-update.log` 正是这种日志，本节没有登记它 |
| `engineering.md:25`、`:50`、`:66` | 直接依赖登记为 6 个（`core/go.mod` 第一个 `require` 块实际已是 7 个，含 `klauspost/compress`）；依赖原则「stdlib 明显缺失、社区已有稳定实现的，直接用成熟库」 |

规范文件的注入正文余量（上限 24576 B）：`cli-contract.md` 1219 B、`core/ui-guidelines.md` 14728 B、`upgrade-contract.md` 10728 B、`guides/logging-guidelines.md` 20600 B、`engineering.md` 10115 B。
