# 命令清单（`internal/cli`）

> 覆盖 `App` 签名、全部根命令的别名与分发表、子命令组（task/mem/snapshot/session）
> 的完整清单、裸调用默认补全的不一致记录、未知子命令报错纪律、`--help` 覆盖率契约。
> 不覆盖：命令行为契约、`parseArgs` 参数解析、退出码映射全表、仓库定位链、
> 三条 stdlib `flag` 命令差异、外部命令与网络路径（见
> [cli-command-surface.md](./cli-command-surface.md)）。

---

## 签名 {#signatures}

```go
// cli/cli.go
type App struct {
    Version string
    Stdout  io.Writer
    Stderr  io.Writer
    Stdin   io.Reader
    Cwd     string

    uiOut    *ui.Env   // 惰性
    uiErrEnv *ui.Env   // 惰性
}                                                    // :26-37

func (a *App) ui() *ui.Env                           // :41  绑 Stdout
func (a *App) uiErr() *ui.Env                        // :49  绑 Stderr
func (a *App) Run(args []string) int                 // :72  唯一的退出码决策点

type argSet struct {
    positional []string
    flags      map[string]string
    bools      map[string]bool
    multis     map[string][]string
}                                                    // :278-286

func parseArgs(args []string, boolFlags ...string) *argSet  // :293
func (s *argSet) flag(names ...string) string        // :348
func (s *argSet) raw(name string) (string, bool)     // :362
func (s *argSet) boolFlag(names ...string) bool      // :367
func (s *argSet) multi(names ...string) []string     // :383
func (s *argSet) arg(i int) string                  // :392

func (a *App) repoRoot(flags *argSet) string         // :480
func (a *App) repoRootFrom(explicit string) string   // :490
func (a *App) requireRepo(flags *argSet) (string, error) // :508

// cli/task.go
var taskSubcommands = []string{ ... }               // :17-22
type silentExit struct{ code int }                  // :1199
```

**`internal/cli` 的非测试代码里没有任何 `os/exec`。** 外部命令只有 git，经
`trellis.RunGit` / `RunGitFull` 封装；`hook-serve` 自己不 spawn（它就是被宿主
popen 的那个子进程，见 [ipc-protocol.md](./ipc-protocol.md)）。

---

## 命令表 {#command-table}

### 根命令（`cli/cli.go:82-134`）

| 命令 | 别名 | 分发 |
|---|---|---|
| `init` | — | `cmdInit` |
| `context` | — | `cmdContext` |
| `inject` | — | `cmdInject` |
| `hook-serve` | — | `cmdHookServe` |
| `packages` | — | `cmdPackages` |
| `specs` | **`spec`** | `cmdSpecs` |
| `task` | — | `cmdTask` |
| `tasks` | — | `cmdTask(["list"] + rest)` |
| `session` | — | `cmdSession` |
| `mem` | — | `cmdMem` |
| `snapshot` | **`snapshots`** | `cmdSnapshot` |
| `update` | — | `cmdUpdate` |
| `upgrade` | — | `cmdUpgrade` |
| `uninstall` | — | `cmdUninstall` |
| `ablate` | — | `cmdAblate` |
| `restore` | — | `cmdRestore` |
| `platforms` | — | `cmdPlatforms` |
| `doctor` | — | `cmdDoctor` |
| `dispatch` | `--codex` 同任务校验；Codex 身份自动启用，详见 req:subagents#codex-dispatch-consistency | `cmdDispatch` |
| `workflow` | — | `cmdWorkflow` |

**21 条根命令 + 3 条别名**（`spec` / `tasks` / `snapshots`），由
`help_test.go:196` 的 `TestRootHelpCoversCommands` 锁死（含**别名的目标**）。

`help` / `-h` / `--help` / `version` / `-v` / `--version` 在 switch 里**提前
return 0**，不进命令表。

### `task` 族 19 个（`taskSubcommands`，`task/task.go:17-22`）

`create` / `start` / `current` / `finish` / `list`(ls) / `show`(get) / `archive` /
`list-archive` / `rename` / `add-context` / `list-context` / `validate` /
`add-subtask` / `remove-subtask` / `set-branch` / `set-base-branch` /
`set-scope` / `set-meta` / `set-status`。

### 裸调用的默认补全**不一致**

| 命令 | 裸调用行为 | 锚点 |
|---|---|---|
| `mem` | 补 `list` | `mem.go:28-33`（注释：既有高频捷径） |
| `snapshot` | 补 `list` | `misc.go:322-324` |
| `task` | **保持 `UsageError`** | `task.go:26-28` |
| `session` | 走 help | `session.go:64-66` |

`help_test.go:177` 的 `TestBareGroupStaysUsageError` 明确只对 `task` 断言这一点
（`help_test.go:174-176` 把 mem/snapshot 排除，理由是「裸调用默认 list 是既有
高频捷径」）。

### 未知子命令的报错纪律（2026-10-06 收口：四组全部附清单）

| 命令 | 报错是否附清单 | 清单来源 |
|---|---|---|
| `task` | **附** | `taskSubcommands`（`task.go`） |
| `mem` / `snapshot` | **附** | `memSubcommands` / `snapshotSubcommands` |
| `session` | **附** | `sessionSubcommandNames()`（派生自 `sessionSubcommands` 表） |

req:cli-contract#cli-discovery-contract 要求「一次报错完成自我纠正」。四组现已一致：`session` 原先只有
`未知的 session 子命令: %s`，是最后一处缺口（缺陷记录见 `index.md` 本仓疑似
缺陷表，已标已修）。

**共同形态**：每组都有一份**生产侧子命令表**，分发与报错清单读同一份来源，
另抄一份字面量必然与分发分叉（加子命令漏改清单 = 静默盲区）。

**别名不进清单**（`ls`/`get` 对 `list`/`show`；`add` 对 `record`）：别名是
**可输入的兼容形态**，但从未在 `sessionHelp` / `taskHelp` / 根帮助里被文档化。
把它们列进清单等于教 agent 一个非正式形态，且会让清单与帮助不一致——而
「帮助文本与实现对不上号就没人再核」。别名单独收在 `sessionAliasSubcommands`
这样的映射里，与清单结构上分开，防止有人顺手把别名写进表。

### `--help` 覆盖面（2026-10-05 补齐并收口）

补齐前有 **13 条**命令对 `--help` 无短路：根级 `init` / `inject` / `packages` /
`specs` / `update` / `upgrade` / `uninstall` / `ablate` / `restore` /
`platforms` / `workflow`，加上 `task list-archive` 与 `session record`。

**现状：分发 switch 里的全部根命令、子命令组与子命令都有 help 短路，三种
令牌（`help` / `-h` / `--help`）一律打用法 + 退出码 0。**

| 路径 | 实现 | 覆盖命令 |
|---|---|---|
| `parseArgs` 路径 | `flags.boolFlag("help", "h") \|\| flags.arg(0) == "help"` | `init` / `context` / `inject` / `packages` / `specs` / `update` / `uninstall` / `ablate` / `restore` / `hook-serve`（`hookserve.go:30-31`） |
| 同上、但落在**子命令函数**里 | 同上 | `task list-archive`（`task.go:541`）/ `session record`（`session.go:227`） |
| 子命令组 switch | `case "help", "-h", "--help"` | `task` / `snapshot` |
| 裸调用 + 令牌合并 | `case "", "help", "-h", "--help"` | `session`（`""` 也打帮助） |
| `parseFlagSet` | `flag.ErrHelp` → `silentExit{0}` + 裸 `help` 兜底 | `upgrade` / `platforms` / `workflow` |

**三条关键约束**（`help_test.go` 的 `TestEveryCommandShortCircuitsHelp` 与
`TestHelpTokensHaveNoSideEffects` 锁死）：

1. **短路必须早于一切副作用**——`update` / `uninstall` / `ablate` / `restore` /
   `init` / `session record` 都真动用户文件（后者还会 `git commit`），断言点是
   **磁盘指纹**而非退出码：实测的 `update --help --dry-run` 退出码同样是 0，
   只断言退出码的用例会全绿通过。
2. **短路早于 `repoRoot`**——help 的用户要的是用法，不是「当前目录不是一个
   SpecRune 项目」。这与 `error-handling.md` 的「用法校验在 `requireRepo`
   之前」同源，help 是最强的一种用法校验。
3. **短路早于必填参数校验**——`session record` 的 `--title` 与 `task
   list-archive` 的月份都是「先校验再干活」的门槛。**因此
   `TestHelpTokensHaveNoSideEffects` 断言 `session record` 时必须带
   `--title`**：不带的话命令在 `--title` 校验处就退出了（退出码 2），根本走不到
   同一段代码，短路有没有生效测不出来。这条正是 `parseArgs` 兜底分支把位置之后
   的未知 flag 记成 `bools[name]=true`（req:backend/cli-command-surface#parse-args）造成的：`session record --title X
   --help` 解析出 `title="X"` + `help=true`，而 `cmdSessionRecord` 全程不读
   `help` → **真写记录文件并真提交**。与 `update --help` 同类的失控，且丢的是
   不可撤销的历史。

### 收口的最后三处（2026-10-05）

上一轮补完 8 条根命令 + 3 条 `flag` 命令后，本轮收口剩下三处。**三处的现状都是
「不报错但没干对」**，只有 `session record` 有真副作用：

| 命令 | 补之前的行为 | 为什么难发现 |
|---|---|---|
| `hook-serve` | 读 stdin → 立即 EOF → `return nil`：**退出码 0、零输出** | req:cli-contract#ipc-payload-contract 反对的「谎报成功」。断言点是 stdout 上没写出响应帧，磁盘指纹恒等 |
| `task list-archive` | `--help` 被 `parseArgs` 吞成未知 bool → 真的去列归档；裸 `help` 落进 `arg(0)` 被当月份 → 撞 `archiveMonthRe` 报「月份格式应为 YYYY-MM」 | 一个令牌两种行为，退出码也都是 0/2 这类「看着像用法错」的数 |
| `session record` | 解析出 `title` + `help=true` 而 `help` 无人读 → **真写记录文件并 `git commit`** | 见上约束 3：不带 `--title` 的测法会被 usage 错提前挡掉 |

**子命令级 help 打各自的组帮助**（`task list-archive` → `taskHelp()`，
`session record` → `sessionHelp()`，后者是把原 `cmdSession` 里的组帮助文本
抽成方法，`session.go:89`）。**不另抄一份子命令专用文案**：组帮助里 record 与
log 两段本来就分开写，抄第二份只会让帮助与实现分叉——而帮助文本一旦与实现对不
上号就没人再核。

`hook-serve` 的帮助文本（`hookserve.go:81`）必须说清三件事，否则它对读它的人
毫无意义：它是**宿主 popen 的 IPC 子进程**、帧协议走 **stdin/stdout**、以及
**人直接跑通常只会零输出**（没有请求就什么都没有，不是坏了）。

**进程形态不能说反（2026-10-05 修正）**：这一条根帮助曾写「常驻注入桥……供扩展
逐轮复用」，与 req:architecture#injection-bridge-process-shape / req:architecture#bridge-no-cache 的终态**相反**——每次调用现开一个子进程、发一帧、
读一帧、随即终止，**不做逐轮复用**（复用原本只为省掉重复的上下文构建，实测证明
那个节省从不发生：缓存 TTL 1s 而轮次间隔秒到分钟，永不命中）。根帮助现写
「注入桥：stdin/stdout 帧协议，每次调用现开一个进程（内部）」，与
`hookserve.go:14-16` 的注释、req:architecture#injection-bridge-process-shape / req:architecture#bridge-no-cache 一致。

### 根帮助的三个漂移（2026-10-05 已补）

| 项 | 补齐前 | 现状 |
|---|---|---|
| `session` 组 | 只有 `session record` | `session log` 及其 5 个选项（`-n` / `--grep` / `--timeline` / `--session` / `--json`） |
| `context --mode` | 4 个值 | 7 个值，含 `stable` / `volatile` / `split`——**恰是逐轮注入真正使用的三个** |
| `update --yes` / `uninstall --json` / `task finish --json` | 未列 | 已列入（`uninstall --json` 已随 2026-10-06 六处死声明删除而消失：声明不读取的 `--json` 是静默说谎，现在声明点护栏禁止它回来，见 `json_style_test.go`） |

**为什么测试没红**：`help_test.go` 当时只断言 `"session"` 作为**子串**出现，
而 `session record` 一行就让断言为真；同一份文件对 `task` 组恰恰做了
`strings.Contains(out, "task "+sub)` 的**前缀**精确比对。现已由
`rootSubcommandGroups` 表逐组做前缀比对。

### `context --mode` 的取值校验

取值：`default` / `stable` / `volatile` / `split` / `record` / `packages` /
`phase`，**唯一定义在 `sessionModes` 表**（`cli/context.go`）——合法值清单与
渲染分发读同一张表，不存在「加了 mode 却没进报错清单」的盲区。

**CLI 路径对未知值返 `UsageError`（退出码 2）并列出全部合法值**，校验点落在
`requireRepo` **之前**（用法校验先于环境校验，见
[error-handling.md](./error-handling.md)）。渲染层仍保留 default 兜底，
供 hook-serve 桥使用（它直调 `localSessionContext`、不经 CLI 校验）——
两道闸的分工见 [injection-chain.md](./injection-chain.md) §3。

`context compile` 恒输出**单行** JSON（`context.go:287` 用 `json.Marshal`
而非 `MarshalIndent`）——刻意保持单行，因为扩展按「读一行解析一行」消费。

### `snapshot --full` 的声明面大于消费面

`parseArgs(args, "json", "full")`（`misc.go:331`）对**全部** snapshot 子命令声明了
`--full`，但**只有 `show` 分支消费**（`misc.go:416`）。`list --full` /
`diff --full` 静默无效。