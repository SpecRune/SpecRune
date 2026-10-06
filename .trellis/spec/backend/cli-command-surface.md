# 命令面契约（`internal/cli`）

> 覆盖根分发与 `App`、命令表、`parseArgs` 参数解析契约、退出码映射全表、
> 仓库定位链、三条用 stdlib `flag` 的命令差异、外部命令与网络路径。
> 不覆盖：命令的内部实现语义（见 [disk-format.md](./disk-format.md)、
> [injection-chain.md](./injection-chain.md)）；样式层（见
> [ui-guidelines.md](./ui-guidelines.md)）。
> **本文描述现状，不是愿望清单。**

---

## 为什么这份规范是 code-spec

命令面是 **agent 的唯一 API**（需求规格 §14.2「一次报错即可自我纠错」）。三个属性
坏了都不会有人拦：退出码语义漂移、参数在任意位置失效、报错信息不自纠错。
本文件把「退出码 → 形态」当**契约表**记，而不是当实现细节。

---

## 1. 范围与触发

| 何时读本文 | 典型动作 |
|---|---|
| 加一个根命令或子命令 | 改 switch + 改清单 + 改帮助 |
| 改退出码 | 改 `Run` 的判定链 |
| 碰参数解析 | 改 `parseArgs` 或某命令的 `boolFlags` 列表 |
| 排查「agent 拿到退出码 X 却以为成功」 | 查 §5 退出码全表 |
| 加 `--json` | 先读 §3 的「纪律不是机制」 |

---

## 2. 签名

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

func (a *App) repoRoot(flags *argSet) string         // :456
func (a *App) requireRepo(flags *argSet) (string, error) // :474

// cli/task.go
var taskSubcommands = []string{ ... }               // :17-22
type silentExit struct{ code int }                  // :1199
```

**`internal/cli` 的非测试代码里没有任何 `os/exec`。** 外部命令只有 git，经
`trellis.RunGit` / `RunGitFull` 封装；`hook-serve` 自己不 spawn（它就是被宿主
popen 的那个子进程，见 [ipc-protocol.md](./ipc-protocol.md)）。

---

## 3. 契约：`--json` 绕过 ui 是**纪律不是机制**

**没有运行时强制。** 每个命令自己在 `boolFlag("json")` 分支里提前
`return a.printJSON(...)`，从而**永不触碰 `a.ui()`**。全包 **33 处
`boolFlag("json")` = 30 处出口检查点 + 3 处非出口读法**。

| 项 | 事实 |
|---|---|
| 强制方式 | 靠作者记得在 `boolFlag("json")` 分支里 `return` |
| 例外机制 | 无。`ui/env.go` 不知道 `--json` 存在 |
| 测试覆盖 | **33/33 逐条**（`json_style_test.go`，2026-10-06 加）。表驱动逐条**真跑命令**，断言 stdout / stderr 的**实际字节**里没有 `\x1b`，且 stdout **恰好是一个 JSON 值**（`Unmarshal` 拒绝顶层值之后的非空白内容，尾部混排照样抓得到） |
| 表与代码的分叉 | 由 `TestJSONCheckpointTableMatchesSource` 用 **AST** 扫生产源码与表**双向**比对：源码多一处 → 红（检查点漏登记）；表里多一行 → 红（检查点已删）；两边 `kind` 不同 → 红（出口被改成读法或反过来）。调用点不落在任何具名函数内（顶层 var 初始化 / 闭包）时**直接报错而不是跳过**——跳过就等于开后门 |
| **绕过 `boolFlag` 碰 `bools["json"]`** | **报错，且不计进 33**（2026-10-06 加）。它不是「另一种合法检查点」：直读只认裸 `--json`，而 `boolFlag` 另认 `--json=true/yes/1/on`（`cli.go:367-380`），于是带值形态被**静默**忽略、命令退回文本路径——消费方（agent / CI）不报错，只解析失败。收进表里等于在 33 处之外承认一种合法形态，所以判为错误。**读与写都报，报错文案分两条**（后果相反）：写 `bools["json"] = true` 是伪造标志，让 `--json` 恒真、命令一律走 JSON 出口，与读的因果完全相反，共用一条文案等于让人照反着的因果排查。**只认字符串字面量下标 `"json"`**：变量下标（`mem.go:152` 的 `flags.bools[name]`，处理 `--limit` 一类数字选项）与非 `"json"` 的字面量（`task.go:1155` 的 `flags.bools["note"]`）都**不得**误报——门禁一旦变成噪音源就会被忽略，连真的绕过也一起看不见 |
| 唯一兜底 | `App.ui()` / `App.uiErr()` 只在需要时惰性构建（`cli.go:41-54`） |

**30 处出口检查点 / 3 处非出口读法**的分布：`task.go` 13（全出口）、
`context.go` 5 + 1 读、`mem.go` 5（全出口）、`misc.go` 3 + 2 读、
`session.go` 4（全出口）。3 处读法分别是 `cmdContext` 把 json 传给
`localSessionContext`、`cmdInit` 的**取反守卫**（给了 `--json` 就不弹重初始化菜单）
与把 json 传给 `runInit`——它们本身不是输出出口（载荷由同命令的 gate 分支或
它喂给的那个函数产出），但同样在表里点名并真跑命令，免得「33」被悄悄改小。

**测试锁之前的状态（留档，否则下一个读者会以为曾经有过有效覆盖）**：曾有一条
`TestJSONPathNeverTouchesStyle` 断言 `task create --json` 输出不含 `\x1b`，看着像
覆盖，实际**恒真**——测试注入的 Stdout 是 `strings.Builder`（非 TTY）且**没设**
`CLICOLOR_FORCE`，而 §3 的降级矩阵给 `styled=false`，样式层在降级档压根不渲染，
`\x1b` 从来就不会出现。**去掉 `--json` 分支的 `return` 让它继续走样式路径，
那条用例照样全绿。** 它锁的是「输出里没有本来就不会有的东西」。
现表里每一行都强推 styled 档（`CLICOLOR_FORCE=1` + `COLORTERM=truecolor`）
并配一条「文本路径必须吐得出转义序列」的守护（`TestStyledPathIsObservable`），
**判据见 [quality-guidelines.md](./quality-guidelines.md)「测试纪律」**。

**为什么它是纪律**：加 `--json` 的命令若在 `printJSON` 之后还有一行
`a.ui().OK(...)`，输出就会变成「JSON + 一行带 ANSI 的话」——
**机器输出与人类输出混排**，而 `--json` 的消费者（CI、扩展）不会报错，只会静默解析失败。

**判据**：新增 `--json` 分支时，把该命令的 `--json` 路径**逐行**检查一遍，
确认每一条输出都走 `printJSON` 或原始 `Fprintln`；**并往 `jsonCheckpoints` 表
补一行**——只加检查点不补表会被 `TestJSONCheckpointTableMatchesSource` 拦下，
但拦下的是「清单漏登记」，不是「纪律被破坏」，后者要靠那行真跑命令的断言。

### ~~三个命令声明了 `--json` 但**从未读取**~~（2026-10-06 已删：声明即死是静默说谎）

留档说明它曾经的样子（行号已随删除失效，不再列）：

| 命令 | 被删的声明 |
|---|---|
| `taskSetField`（set-branch / set-base-branch / set-scope / set-meta） | `parseArgs(args, "json", …)` |
| `cmdUpdate` | 同上 |
| `cmdUninstall` | 同上 |

六处声明（4 命令 + 2 生命周期命令，同一 `taskSetField` 服务前四者）已全部删除
（任务 `10-06-dead-json-flags-guard`）：零消费方就不许挂 `--json` 的招牌——
`parseArgs` 从不拒绝未知 flag（§6），死声明只会让调用方以为拿到了机器可读输出。
现状：这三处**不声明也不读取**，行为仍是「`--json` 被静默忽略」
（帮助从未宣传过它，`lifecycleHelp` 的四条帮助里本来就不列）。
**记为「这三个命令不支持 `--json`」继续成立。**
「声明了必须用」现在由**声明点护栏**锁死：`json_style_test.go` 的
`TestJSONFlagDeclarationsHaveReaders` 要求声明 `"json"` 的外层函数必须有
`boolFlag("json")` / `flag("json")` 读点；flags 原样下传的路由器
（现仅 `cmdMem`，读点在五个 handler 里且已进 `jsonCheckpoints` 表）进
`jsonPassThroughDeclarations` 具名豁免名单。

---

## 4. 命令表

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
| `workflow` | — | `cmdWorkflow` |

**19 条根命令 + 3 条别名**（`spec` / `tasks` / `snapshots`），由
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
| `mem` | 补 `list` | `mem.go:49-50`（注释：既有高频捷径） |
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

需求规格 §14.2 要求「一次报错完成自我纠正」。四组现已一致：`session` 原先只有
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
| `parseArgs` 路径 | `flags.boolFlag("help", "h") \|\| flags.arg(0) == "help"` | `init` / `context` / `inject` / `packages` / `specs` / `update` / `uninstall` / `ablate` / `restore` / `hook-serve`（`hookserve.go:32`） |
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
   的未知 flag 记成 `bools[name]=true`（§6）造成的：`session record --title X
   --help` 解析出 `title="X"` + `help=true`，而 `cmdSessionRecord` 全程不读
   `help` → **真写 journal 并真提交**。与 `update --help` 同类的失控，且丢的是
   不可撤销的历史。

### 收口的最后三处（2026-10-05）

上一轮补完 8 条根命令 + 3 条 `flag` 命令后，本轮收口剩下三处。**三处的现状都是
「不报错但没干对」**，只有 `session record` 有真副作用：

| 命令 | 补之前的行为 | 为什么难发现 |
|---|---|---|
| `hook-serve` | 读 stdin → 立即 EOF → `return nil`：**退出码 0、零输出** | §16.2 反对的「谎报成功」。断言点是 stdout 上没写出响应帧，磁盘指纹恒等 |
| `task list-archive` | `--help` 被 `parseArgs` 吞成未知 bool → 真的去列归档；裸 `help` 落进 `arg(0)` 被当月份 → 撞 `archiveMonthRe` 报「月份格式应为 YYYY-MM」 | 一个令牌两种行为，退出码也都是 0/2 这类「看着像用法错」的数 |
| `session record` | 解析出 `title` + `help=true` 而 `help` 无人读 → **真写 journal + index.md 并 `git commit`** | 见上约束 3：不带 `--title` 的测法会被 usage 错提前挡掉 |

**子命令级 help 打各自的组帮助**（`task list-archive` → `taskHelp()`，
`session record` → `sessionHelp()`，后者是把原 `cmdSession` 里的组帮助文本
抽成方法，`session.go:89`）。**不另抄一份子命令专用文案**：组帮助里 record 与
log 两段本来就分开写，抄第二份只会让帮助与实现分叉——而帮助文本一旦与实现对不
上号就没人再核。

`hook-serve` 的帮助文本（`hookserve.go:84`）必须说清三件事，否则它对读它的人
毫无意义：它是**宿主 popen 的 IPC 子进程**、帧协议走 **stdin/stdout**、以及
**人直接跑通常只会零输出**（没有请求就什么都没有，不是坏了）。

**进程形态不能说反（2026-10-05 修正）**：这一条根帮助曾写「常驻注入桥……供扩展
逐轮复用」，与 §26.1 / §26.3 的终态**相反**——每次调用现开一个子进程、发一帧、
读一帧、随即终止，**不做逐轮复用**（复用原本只为省掉重复的上下文构建，实测证明
那个节省从不发生：缓存 TTL 1s 而轮次间隔秒到分钟，永不命中）。根帮助现写
「注入桥：stdin/stdout 帧协议，每次调用现开一个进程（内部）」，与
`hookserve.go:14-16` 的注释、`docs/需求规格.md` §26.1 / §26.3 一致。

### 根帮助的三个漂移（2026-10-05 已补）

| 项 | 补齐前 | 现状 |
|---|---|---|
| `session` 组 | 只有 `session record` | `session log` 及其 4 个选项（`-n` / `--grep` / `--session` / `--json`） |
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

`context compile` 恒输出**单行** JSON（`context.go:285-289` 用 `json.Marshal`
而非 `MarshalIndent`）——刻意保持单行，因为扩展按「读一行解析一行」消费。

### `snapshot --full` 的声明面大于消费面

`parseArgs(args, "json", "full")`（`misc.go:331`）对**全部** snapshot 子命令声明了
`--full`，但**只有 `show` 分支消费**（`misc.go:416`）。`list --full` /
`diff --full` 静默无效。

---

## 5. 退出码映射全表（`Run`，`cli/cli.go:72-152`）

**判定顺序自上而下，命中即返回：**

| # | 判定 | 行 | 码 | 打印 |
|---|---|---|---|---|
| 1 | 无参数 | `:73-76` | **0** | `printHelp()` |
| 2 | `help` / `-h` / `--help` | `:83-85` | **0** | `printHelp()` |
| 3 | `version` / `-v` / `--version` | `:86-88` | **0** | 版本号 |
| 4 | 未知根命令 | `:130-133` | **2** | stderr + 帮助 |
| 5 | `err == nil` | `:136-138` | **0** | — |
| 6 | `errors.AsType[*UsageError]` | `:139-143` | **2** | `uiErr().ERR`（§20 格式：符号 + 消息 + 操作建议） |
| 7 | `errors.AsType[*silentExit]` | `:147-149` | `se.code` | **零输出** |
| 8 | 其他任意 error | `:150-151` | **1** | `uiErr().ERR` |

`silentExit`（`task.go:1199`）的 `Error()` 返回占位串，**永不被打印**。

### `silentExit` 全包 7 处使用

| 位置 | 码 | 理由 |
|---|---|---|
| `task current` 三处 | `task.go:354` / `:370` / `:375` | 无活跃任务是**正常结果**。渲染成红色错误会让脚本 `if specrune task current >/dev/null` 噪声满屏 |
| `task validate` **两处** | `task.go:1003` / `:1016` | 两侧都返回：退出码与输出形态无关（需求规格 §45.4）。json 侧载荷已输出过，只需退出码 |
| `specs --check` 两处 | `context.go:282` / `:296` | 两侧都返回 |

### ~~⚠️ 疑似缺陷：`task validate --json` 的退出码与文本路径不一致~~（2026-10-05 已修）

**已由需求规格 §45 裁决并修复**，此处留档说明它曾经的样子：

```
修复前 文本路径： problems > 0  → return &silentExit{code: 1}
       json 路径： 直接 return a.printJSON(...)  → 有 problems 也拿退出码 0
```

两条同类闸门里一条两侧一致、一条只有文本侧，`task validate <ref> --json` 因此永远绿灯。
`44bc562` 把它记进本文件的「必测项」与「待裁决」；本轮按 `specs --check`
（`context.go:271-284`）的形状统一为两侧返回 `silentExit`，并由
`task_validate_test.go` 的四个格子锁住。**教训不变**：一条命令的退出码语义要有号——
「代码里碰巧对」不等于「有契约」，下一次重构照样能改回去。

---

## 6. 契约：`parseArgs`

`cli.go:293-346`。**手写分发存在的唯一理由**（`cli.go:288-292` 原文）：stdlib `flag`
在第一个位置参数后停止解析选项，`task create <title> --slug x` 直接失败。

### 判定顺序

| # | 规则 | 锚点 |
|---|---|---|
| 1 | `--` 终止符：其后**全部**进 positional | `:302-305` |
| 2 | 裸 `-` 或不以 `-` 开头 → positional | `:306-309` |
| 3 | `TrimLeft(arg, "-")` 取名 —— **剥掉所有前导横杠**，`---foo` == `--foo` | `:310` |
| 4 | `--key=value` 切分 | `:311` |
| 5 | 精确布尔命中（名字在 `boolFlags` 里） | — |
| 6 | 短选项聚合（按 **rune** 拆分，`-abc` → `a`/`b`/`c`） | — |
| 7 | 取值回退：吃掉下一个 token | — |
| 8 | 兜底 `bools[name] = true` | — |

### 六条关键语义

| 语义 | 后果 |
|---|---|
| **选项可出现在任意位置**（含位置参数之后） | 这是手写解析器存在的理由 |
| **未知选项永不报错** | 落到取值回退，或静默变布尔 `true` |
| **布尔 vs 取值的唯一区分 = 调用方声明的 `boolFlags` 列表** | 漏声明 `--x` 就会吃掉下一个 token |
| 取值回退**只看下一个 token 是否以 `--` 开头** | `--unknown -x` 会把 `-x` 当**值** |
| `flags` **只留最后一个值**；`multis` 保留全部 | 重复选项想要「全都要」就得声明成 multi |
| `arg(i)` 越界返回 `""`，**不报错** | 越界检查必须由调用方自己做（各 `usagef` 分支） |

### `boolFlag` 的取值表（`:367-380`）

先查 `bools`（命中即真），再查 `flags` 且值折叠后 ∈ **`true` / `yes` / `1` / `on`**。
折叠走 `strings.ToLower`（`:373`）——**安全**：布尔取值来自命令行字面量，
`--flag=İstanbul` 不是布尔。

### `raw()` 区分「没写」与「写成空串」（`:362-365`）

`flag()` 两者都返 `""`，`raw()` 返回 `(值, 是否存在)`。
**用途**：`--note=""` 与「没传 `--note`」的**语义不同**，前者是显式空值，
后者是未指定（默认预填）。范本 `task.go:1154`。

---

## 7. 契约：仓库定位链

`repoRoot`（`cli.go:456-471`）**三级**：

| # | 来源 |
|---|---|
| 1 | `--repo`（原 `--root` 别名已删，2026-10-06；裁决见需求规格 §47） |
| 2 | `SPECRUNE_REPO` 环境变量 |
| 3 | `trellis.FindRepoRoot(a.Cwd)` |

**找不到 `.trellis/` 时返回当前目录而不报错**（`:454-455` 注释），让具体命令给
更贴切的诊断。

`requireRepo`（`:474-481`）失败返回**普通 error → 退出码 1**（不是 2），
文案含 `.trellis/` 的**绝对路径**。

> **用法校验必须在 `requireRepo` 之前**（`error-handling.md` 已立此纪律）：
> 顺序反了会让用户在仓库外敲错命令时拿到「当前目录不是一个 SpecRune 项目」——
> **报的是环境，不是用法**，agent 会先 `cd` 再重试一轮。
> 正确范例：`taskSetField`（`task.go:1057`）、`taskSetStatus`（`task.go:1132`）。

### `init` 是唯一不参与定位链的命令

`misc.go:68-79`。它要**创建**项目，若也向上找，在未初始化的子目录执行会命中
祖先项目的 `.trellis/`，然后把脚手架写进**祖先仓库**。`SPECRUNE_REPO` 也不参与。
另有根帮助**未记载**的 `--dir`。

---

## 8. 契约：三条用 stdlib `flag` 的命令

| 命令 | 位置 | 位置参数处理 | 解析错误 |
|---|---|---|---|
| `upgrade` | `upgrade.go:84` | **显式拒绝**：`fs.NArg() > 0` → `usagef`（`:89-90`） | 原样 return → 退出码 **1** |
| `platforms` | `platforms.go:17` | **不检查 `fs.NArg()`**，位置参数**静默忽略** | 原样 return → 退出码 **1** |
| `workflow` | `workflow.go:28` | **不检查 `fs.NArg()`**，位置参数**静默忽略** | 原样 return → 退出码 **1** |

三处都用 `flag.ContinueOnError`，且 **`Parse` 的错误被原样 return**——
不是 `usagef`，所以 `Run` 的第 6 条判定不命中，落到第 8 条 → **退出码 1 而非 2**。

**这是与 `parseArgs` 路径的语义差异，不是 bug。** 现状记录：用户在这三条命令上
写错 flag 名拿到的是「执行失败（1）」而不是「用法有误（2）」。

### `parseFlagSet` —— flag 的三种出口接回本仓契约（2026-10-05 加）

三处不再直接调 `fs.Parse`，改调 `a.parseFlagSet(fs, args)`（`cli.go:414`）。
它只做一件事：**把 flag 包的三种出口接到本仓的契约上**，不碰 flag 的解析语义。

| flag 的出口 | `parseFlagSet` 的处置 | 为什么 |
|---|---|---|
| `flag.ErrHelp` | 打印 → `a.Stdout` + `silentExit{code: 0}` | 原样 return 会落到 §5 第 8 条 → 退出码 1，把「问帮助」报成「执行失败」 |
| 解析错误 | 打印 → `a.Stderr` + 原样 return | 保住上表的退出码 1 语义 |
| 裸 `help`（`fs.Arg(0)`） | 打印用法 → `silentExit{0}` | 裸 `help` 不是 flag 认的东西，会被当位置参数：`platforms help` 去列平台、`upgrade help` 报「不接受位置参数」。显式消费掉它，令牌形态才与其余命令的 `help`/`-h`/`--help` 三选一对齐 |

> **`silentExit{code: 0}` 而非 `nil` 是这里的关键**：nil 与「解析成功」同形，
> 命令会继续执行本体——实测 `upgrade --help` 于是先打印用法、再真的去
> GitHub 查版本（404 → 退出码 1）。`silentExit` 的语义正是「结果已输出，
> 只需一个退出码」（§5 判定 7）。
>
> **帮助文本必须经缓冲区中转**：flag 把**帮助**与**解析错误**写到同一个出口，
> 而两者正确去向不同（stdout / stderr）。顺带修掉 flag 默认写 `os.Stderr`
> 绕过 `App` 的问题——嵌入调用方与测试原本都看不到任何内容。

---

## 9. 契约：外部命令与网络

| 位置 | 调用 | 超时 |
|---|---|---|
| `init_flow.go:82` | `RunGit(["config","user.name"])`，**仅作交互回车默认建议，绝不静默采用** | `gitTimeout` = **2s** |
| `lifecycle.go:760` | `RunGitFull(["status","--porcelain","--", spec/tasks/workspace])`，仅 uninstall 路径 | `ProbeTimeout` = **15s**（注释明说为此专门放宽） |

`upgrade.go` 是**唯一网络路径**：

| 项 | 值 | 锚点 |
|---|---|---|
| 端点 | `https://api.github.com/repos/jsfaint/SpecRune/releases/latest` | `:30` |
| `http.Client.Timeout` | **120s**，**无 context、无取消** | `:95` |
| 令牌 | `GITHUB_TOKEN` → `GH_TOKEN` | `:76` / `:79` |
| 临时文件 | 落 exe **同目录** | `:291` |
| `checksums.txt` | `io.LimitReader(body, 1<<20)` | `:359` |
| 替换 | rename 链（exe → `.old` → 新 → exe），第二跳失败尽力还原 | `:33` / `:446-471` |

**失败安全硬约束**（`upgrade.go:22-26`）：查询 / 下载 / 校验 / 替换**任一步失败，
现有二进制 byte 级不变**（需求规格 §29.2）。**不设回滚命令**（`:22`）。

---

## 10. 结构性测试锁死了什么

| 测试 | 纪律 | 锚点 |
|---|---|---|
| `TestSingleBinaryEntrypoint` | `core/cmd/` 下**有且仅有一个** `package main` | `entrypoint_test.go:20` |
| `TestEmbeddedAssetsOnlyReferenceExistingSubcommands` | 嵌入资产里每条 `specrune <命令>` 必须是已存在的根命令或子命令（**白名单从分发 switch 派生**，含根命令） | `parity_test.go:153` |
| `TestDispatchCoversEveryRootCommand` | 分发 switch 的 case 集合与 `rootCommands` 清单**双向**相等（令牌与别名先剔除） | `parity_test.go:124` |
| `TestPlatformInfoJSONFieldNames` | `platforms --json` 键必须是 `id` / `displayName` / `configDir` | `parity_test.go:216` |
| `TestTaskSetScope` | `scope` 必须落进 `task.json`；缺值必须报错 | `upstream_gaps_test.go:33` |
| `TestTaskListArchive` | 无月份输出汇总行；`../evil` 必须被拦；**不存在的月份退出 0** | `upstream_gaps_test.go:56` |
| `TestGroupHelpCoversSubcommandList` | 组帮助返 nil error 且覆盖每一条 | `help_test.go:133` |
| `TestUnknownSubcommandErrorListsAll` | 未知子命令须返 `*UsageError` 且**含清单每一条** | `help_test.go:156` |
| `TestBareGroupStaysUsageError` | 裸 `task` 保持 `UsageError` | `help_test.go:177` |
| `TestRootHelpCoversCommands` | 根帮助覆盖 19 条根命令 + 3 条别名**及其目标** + 四个子命令组（`task` / `session` / `mem` / `snapshot`）的**前缀精确**形态 | `help_test.go:196` |
| `TestRootHelpIntentRouting` | 「常用意图速查」段存在**且位置在分组清单之前** | `help_test.go:225` |
| `TestSessionHelpPathAlignedWithGroups` | `session` 裸调用与 help 都打用法 | `help_test.go:245` |
| `TestContextHelpDoesNotExecute` | `context` 帮助令牌**绝不执行**命令本体（`Cwd` 是无 `.trellis` 的 tempdir，漏短路会撞 `requireRepo`） | `help_test.go:261` |
| `TestEveryCommandShortCircuitsHelp` | 表里 **19 行 / 17 条根命令**（`task` 与 `session` 各多一行子命令级）× 三种令牌都退出 0 且打出用法片段；走 `app.Run` 而非直接调 `cmdXxx`——直接调用时 switch 删掉一个 case 仍然会通过 | `help_test.go:331` |
| `TestHelpTokensHaveNoSideEffects` | help 令牌**不得写盘**：比对目录树**内容指纹**（不是 mtime）。`update` / `uninstall` / `ablate` / `restore` / `init` 五条各自断言；`restore` 另带反证——真跑一次仍能拿回项目 | `help_test.go:364` |
| `TestSetMetaUsageBeatsEnvironmentError` | 表驱动**逐条列全**同族形态（缺引用 / 缺键 / 缺值 / `K=V` 键名） | `task_canceled_test.go:258` |
| `TestJSONCheckpointTableMatchesSource` | `--json` 检查点清单与生产源码 **AST 双向比对**：33 处 = 30 gate + 3 read，锚点 `file.go:func#n`（比行号耐改）；新增 / 删除 / 形态变化三种分叉各自报错。另**独立报错**（不计进 33）直读 `bools["json"]` 的绕过写法，见 §3 该表末行 | `json_style_test.go` |
| `TestJSONFlagDeclarationsHaveReaders` | **声明点护栏（2026-10-06）**：AST 扫生产源码全部 `parseArgs` 调用，声明 `"json"` 的外层函数必须有 `boolFlag("json")` / `flag("json")` 读点（同函数而非同文件）；字面量经 `Unquote` 折叠（反引号/转义写法不算逃生门），落不到具名函数的声明报错不跳过；flags 原样下传的路由器进 `jsonPassThroughDeclarations` 具名豁免（现仅 `cmdMem`），见 §3 | `json_style_test.go` |
| `TestMain` | `os.Unsetenv("SPECRUNE_REPO")` 赶在所有测试之前 | `main_test.go:20` |
| `TestSuiteStartsWithoutRepoEnv` | 哨兵 | `main_test.go:28` |

### 两处已知盲区

| 盲区 | 证据 |
|---|---|
| ~~`TestEmbeddedAssetsOnlyReferenceExistingSubcommands` 的正则只覆盖 `task` / `mem` 两组~~ **已修（2026-10-06）** | 原 `parity_test.go` 白名单硬编码 `task|mem`，`session` / `snapshot` / `context` / `specs` 与**全部根命令**不受保护——已删除的 console 包文档 console.md（Task Board 速查，随 `645b3b3` 删除）教用户运行已删除的 `specrune console` 即由此漏网。现白名单由 `dispatchCommands`（`parity_test.go:73`）从 `cli.go:82-134` 的分发 switch **派生**，且正则匹配**任意** `specrune <词>` 再查表，方向反了就会匹配不到不存在的命令 |
| 只锁「清单里的名字必须出现在根帮助」**这一个方向** | `help_test.go:40-45` 自陈。**switch 加了命令而清单漏补**这一方向由 `TestDispatchCoversEveryRootCommand`（`parity_test.go:124`）反向补上 |

---

## 11. 正例 / 基例 / 反例

**正例**——加子命令：四件套同批改。

```go
// 1) taskSubcommands 清单（task.go:17）
var taskSubcommands = []string{ ..., "new-sub" }
// 2) switch 分支（task.go:30）
case "new-sub": return a.taskNewSub(rest)
// 3) help 文本
// 3) help 文本
// 4) 一条「未知子命令含清单每一条」的断言（help_test.go:156 已覆盖清单完整性）
```

**基例**——区分「没写」与「写成空串」：

```go
// 基例：--note="" 与「没传 --note」语义不同（task.go:1154）
note, notePresent := flags.raw("note")
if strings.TrimSpace(note) == "" && (notePresent || flags.bools["note"]) {
    return usagef("--note 需要显式文本：specrune task set-status <任务> <状态> --note <文本>")
}
```

**反例**——`--json` 分支之后又打了一行人话：

```go
// 错：机器输出与人类输出混排，--json 消费方静默解析失败
if flags.boolFlag("json") {
    _ = a.printJSON(out)
}
a.ui().OK("", "已导出")      // ← 这行让契约破掉

// 对：--json 分支必须 return（§3：30 处出口检查点，纪律不是机制）
if flags.boolFlag("json") {
    return a.printJSON(out)
}
```

**反例**——用 stdlib `flag` 做子命令解析：

```text
错：flag.NewFlagSet + fs.Parse —— 在第一个位置参数后停止解析选项，
    `task create <title> --slug x` 直接失败（cli.go:288-292）
对：手写 parseArgs（cli.go:293）
```

---

## 12. 必测项与断言点

| 测试 | 断言点 |
|---|---|
| 退出码矩阵 | §5 的 8 条判定**逐条**一个用例（尤其 2 / 0 / 1 / `se.code`） |
| `UsageError` 优先于环境错误 | 用例跑在 **Cwd 无 `.trellis`** 的 `App` 上（`help_test.go:99` 的 `newHelpApp`） |
| 同族形态 | 一组同族校验**逐条列全**（见 `task_canceled_test.go:258`） |
| `parseArgs` 判定顺序 | 8 条规则**逐条**一个用例，尤其是 `--` 终止符与 `---foo` == `--foo` |
| 选项位置无关 | `task create <title> --slug x` 与 `--slug x <title>` 等价 |
| `boolFlags` 漏声明的后果 | 未声明的 `--x` 会吃掉下一个 token（这是**已知行为**，测试要锁住它） |
| `raw` vs `flag` | `--note=""` 与未传 `--note` 的行为差异 |
| 清单完整性 | 根清单、task 清单、组帮助**三处**同批改（`help_test.go:133` / `:156`） |
| 退出码与形态无关 | 凡有 `--json` 的命令，**两侧退出码必须相同**（`specs --check` 与 `task validate` 均为范本，需求规格 §45.4） |
| `--json` 输出零 ANSI | 33 处 token **逐条**真跑命令，断言 stdout / stderr 的**实际字节**里没有 `\x1b`，且 stdout 恰好是一个 JSON 值。**前提是强推 styled 档**，否则断言恒真——见 [quality-guidelines.md](./quality-guidelines.md)「测试纪律」（`json_style_test.go`） |

---

## 13. Wrong vs Correct：用法错误的报法

```go
// 错：环境探测先行 —— 在仓库外敲错命令时，报的是「这里不是项目」，
//     agent 会先 cd 再重试一轮（需求规格 §14.2）
root, err := a.requireRepo(flags)
if err != nil { return err }
if flags.arg(0) == "" { return usagef("用法: ...") }

// 对：用法分支全部跑完再谈环境（task.go:1057-1093）
if flags.arg(0) == "" { return usagef("用法: ...") }
root, err := a.requireRepo(flags)
if err != nil { return err }
```

**判据**：退出码是这个工具对 agent 的**唯一机器可读契约**。
「用法有误」是 **2**，「环境不对」是 **1**——两者混了，agent 就无法区分
「改命令」与「换目录」，一轮错一次。

---

## 14. 待裁决

| 项 | 现状 | 证据 |
|---|---|---|

| 三条 stdlib `flag` 命令解析错误 → 退出码 1 | 而 `parseArgs` 路径的用法错是 2 | `upgrade.go:86-87` / `platforms.go:19` / `workflow.go:37` |
| `platforms` / `workflow` 静默忽略位置参数 | `upgrade` 显式拒绝 | `platforms.go` / `cli/workflow.go` |
| ~~`--json` 绕过 ui **无测试锁**~~ **已修（2026-10-06）** | 缺陷形态：33 处 `boolFlag("json")` 全靠作者记得 `return`，而唯一那条相关用例因 `styled=false` 而**恒真**（等于零覆盖）。**现由 `json_style_test.go` 表驱动逐条真跑命令**断言实际输出无 ANSI，AST 双向比对锁住表与源码 | `json_style_test.go` / §3 |
| `snapshot --full` 声明面大于消费面 | 只有 `show` 分支消费 | `misc.go:331` vs `:416` |
| 三个命令声明 `--json` 但从不读取 | 帮助未宣传，自洽 | `task.go:1055` / `lifecycle.go:182` / `:661` |

**本文件只记录，不裁决。**
