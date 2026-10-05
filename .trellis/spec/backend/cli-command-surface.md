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
}                                                    // :24-35

func (a *App) ui() *ui.Env                           // :39  绑 Stdout
func (a *App) uiErr() *ui.Env                        // :47  绑 Stderr
func (a *App) Run(args []string) int                 // :70  唯一的退出码决策点

type argSet struct {
    positional []string
    flags      map[string]string
    bools      map[string]bool
    multis     map[string][]string
}                                                    // :271-279

func parseArgs(args []string, boolFlags ...string) *argSet  // :286
func (s *argSet) flag(names ...string) string        // :341
func (s *argSet) raw(name string) (string, bool)     // :355
func (s *argSet) boolFlag(names ...string) bool      // :360
func (s *argSet) multi(names ...string) []string     // :376
func (s *argSet) arg(i int) string                  // :385

func (a *App) repoRoot(flags *argSet) string         // :401
func (a *App) requireRepo(flags *argSet) (string, error) // :419

// cli/task.go
var taskSubcommands = []string{ ... }               // :17-22
type silentExit struct{ code int }                  // :1176
```

**`internal/cli` 的非测试代码里没有任何 `os/exec`。** 外部命令只有 git，经
`trellis.RunGit` / `RunGitFull` 封装；`hook-serve` 自己不 spawn（它就是被宿主
popen 的那个子进程，见 [ipc-protocol.md](./ipc-protocol.md)）。

---

## 3. 契约：`--json` 绕过 ui 是**纪律不是机制**

**没有运行时强制。** 每个命令自己在 `boolFlag("json")` 分支里提前
`return a.printJSON(...)`，从而**永不触碰 `a.ui()`**。全包 **33 个检查点**，
**无测试锁**。

| 项 | 事实 |
|---|---|
| 强制方式 | 靠作者记得在 `boolFlag("json")` 分支里 `return` |
| 例外机制 | 无。`ui/env.go` 不知道 `--json` 存在 |
| 测试覆盖 | **零**。没有一条用例断言「`--json` 输出不含 ANSI」 |
| 唯一兜底 | `App.ui()` / `App.uiErr()` 只在需要时惰性构建（`cli.go:39-52`） |

**为什么它是纪律**：加 `--json` 的命令若在 `printJSON` 之后还有一行
`a.ui().OK(...)`，输出就会变成「JSON + 一行带 ANSI 的话」——
**机器输出与人类输出混排**，而 `--json` 的消费者（CI、扩展）不会报错，只会静默解析失败。

**判据**：新增 `--json` 分支时，把该命令的 `--json` 路径**逐行**检查一遍，
确认每一条输出都走 `printJSON` 或原始 `Fprintln`。

### 三个命令声明了 `--json` 但**从未读取**

| 命令 | `parseArgs` 声明处 |
|---|---|
| `taskSetField`（set-branch / set-base-branch / set-scope / set-meta） | `task.go:1032` |
| `cmdUpdate` | `lifecycle.go:104` |
| `cmdUninstall` | `lifecycle.go:574` |

帮助文本**未宣传** `--json`，所以整体自洽，只是 `argSet` 里白解析。
**记为「这三个命令不支持 `--json`」。**

---

## 4. 命令表

### 根命令（`cli/cli.go:80-132`）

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
`help_test.go:167` 的 `TestRootHelpCoversCommands` 锁死（含**别名的目标**）。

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
| `snapshot` | 补 `list` | `misc.go:291-293` |
| `task` | **保持 `UsageError`** | `task.go:26-28` |
| `session` | 走 help | `session.go:75-78` |

`help_test.go:148` 的 `TestBareGroupStaysUsageError` 明确只对 `task` 断言这一点
（`help_test.go:145-147` 把 mem/snapshot 排除，理由是「裸调用默认 list 是既有
高频捷径」）。

### 未知子命令的报错**纪律不一致**

| 命令 | 报错是否附清单 |
|---|---|
| `task` | **附**（`task.go:77`，含 `strings.Join(taskSubcommands, " / ")`） |
| `mem` / `snapshot` | **附** |
| `session` | **不附**（`session.go:79` 只有 `未知的 session 子命令: %s`） |

需求规格 §14.2 要求「一次报错完成自我纠正」。`session` 这一处**与该纪律不一致**，
现状记录在此。

### 没有 `--help` 的命令

`init` / `inject` / `packages` / `specs` / `task list-archive` / `session record` /
`update` / `upgrade` / `uninstall` / `ablate` / `restore` / `platforms` / `workflow`。

**后果**：`specrune init --help` 在非交互环境会走 `misc.go:203-207` 报
「非交互环境下必须显式选择平台」，而不是打帮助。

### `context compile --mode` 的兜底

取值：`default` / `stable` / `volatile` / `split` / `record` / `packages` / `phase`。
**未知 mode 静默落 default**（`context.go:182-184`，见
[injection-chain.md](./injection-chain.md)）。

`context compile` 恒输出**单行** JSON（`context.go:213-217` 用 `json.Marshal`
而非 `MarshalIndent`）——刻意保持单行，因为扩展按「读一行解析一行」消费。

### `snapshot --full` 的声明面大于消费面

`parseArgs(args, "json", "full")`（`misc.go:300`）对**全部** snapshot 子命令声明了
`--full`，但**只有 `show` 分支消费**（`misc.go:385`）。`list --full` /
`diff --full` 静默无效。

---

## 5. 退出码映射全表（`Run`，`cli/cli.go:70-150`）

**判定顺序自上而下，命中即返回：**

| # | 判定 | 行 | 码 | 打印 |
|---|---|---|---|---|
| 1 | 无参数 | `:71-74` | **0** | `printHelp()` |
| 2 | `help` / `-h` / `--help` | `:81-83` | **0** | `printHelp()` |
| 3 | `version` / `-v` / `--version` | `:84-86` | **0** | 版本号 |
| 4 | 未知根命令 | `:128-131` | **2** | stderr + 帮助 |
| 5 | `err == nil` | `:134-136` | **0** | — |
| 6 | `errors.AsType[*UsageError]` | `:137-141` | **2** | `uiErr().ERR`（§20 格式：符号 + 消息 + 操作建议） |
| 7 | `errors.AsType[*silentExit]` | `:145-147` | `se.code` | **零输出** |
| 8 | 其他任意 error | `:148-149` | **1** | `uiErr().ERR` |

`silentExit`（`task.go:1176`）的 `Error()` 返回占位串，**永不被打印**。

### `silentExit` 全包 6 处使用

| 位置 | 码 | 理由 |
|---|---|---|
| `task current` 三处 | `task.go:354` / `:370` / `:375` | 无活跃任务是**正常结果**。渲染成红色错误会让脚本 `if specrune task current >/dev/null` 噪声满屏 |
| `task validate` **仅文本路径** | `task.go:993` | 见下方疑似缺陷 |
| `specs --check` 两处 | `context.go:282` / `:296` | 两侧都返回 |

### ⚠️ 疑似缺陷：`task validate --json` 的退出码与文本路径不一致

```
文本路径： problems > 0  → return &silentExit{code: 1}        （task.go:984-993）
json 路径： 直接 return a.printJSON(...)                      （task.go:981-983）
           → 有 problems 也拿退出码 0
```

对照 `specs --check`：**两侧都返回 `silentExit`**（`context.go:277-285` / `:293-297`），
且 `context.go:271-272` 的注释明说：

> 「退出码与输出形态无关，json 也不例外，否则 CI 里 `--json` 会让闸门静默失效」

**证据**：同一仓库内两条同类闸门，一条两侧一致、一条只有文本侧。
后果：`specrune task validate <ref> --json` 在 CI 里**永远绿灯**。

**本文只记录证据，不改代码。** 改法有两种（统一到 `specs --check` 两侧返回；
或明确记录 `task validate --json` 是「报告型」命令），**属另一次裁决**。

---

## 6. 契约：`parseArgs`

`cli.go:286-338`。**手写分发存在的唯一理由**（`cli.go:283-285` 原文）：stdlib `flag`
在第一个位置参数后停止解析选项，`task create <title> --slug x` 直接失败。

### 判定顺序

| # | 规则 | 锚点 |
|---|---|---|
| 1 | `--` 终止符：其后**全部**进 positional | `:295-298` |
| 2 | 裸 `-` 或不以 `-` 开头 → positional | `:299-302` |
| 3 | `TrimLeft(arg, "-")` 取名 —— **剥掉所有前导横杠**，`---foo` == `--foo` | `:303` |
| 4 | `--key=value` 切分 | `:304` |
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

### `boolFlag` 的取值表（`:360-373`）

先查 `bools`（命中即真），再查 `flags` 且值折叠后 ∈ **`true` / `yes` / `1` / `on`**。
折叠走 `strings.ToLower`（`:366`）——**安全**：布尔取值来自命令行字面量，
`--flag=İstanbul` 不是布尔。

### `raw()` 区分「没写」与「写成空串」（`:355-358`）

`flag()` 两者都返 `""`，`raw()` 返回 `(值, 是否存在)`。
**用途**：`--note=""` 与「没传 `--note`」的**语义不同**，前者是显式空值，
后者是未指定（默认预填）。范本 `task.go:1131`。

---

## 7. 契约：仓库定位链

`repoRoot`（`cli.go:401-416`）**三级**：

| # | 来源 |
|---|---|
| 1 | `--repo` / `--root` |
| 2 | `SPECRUNE_REPO` 环境变量 |
| 3 | `trellis.FindRepoRoot(a.Cwd)` |

**找不到 `.trellis/` 时返回当前目录而不报错**（`:399-400` 注释），让具体命令给
更贴切的诊断。

`requireRepo`（`:419-426`）失败返回**普通 error → 退出码 1**（不是 2），
文案含 `.trellis/` 的**绝对路径**。

> **用法校验必须在 `requireRepo` 之前**（`error-handling.md` 已立此纪律）：
> 顺序反了会让用户在仓库外敲错命令时拿到「当前目录不是一个 SpecRune 项目」——
> **报的是环境，不是用法**，agent 会先 `cd` 再重试一轮。
> 正确范例：`taskSetField`（`task.go:1031`）、`taskSetStatus`（`task.go:1111`）。

### `init` 是唯一不参与定位链的命令

`misc.go:60-78`。它要**创建**项目，若也向上找，在未初始化的子目录执行会命中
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

---

## 9. 契约：外部命令与网络

| 位置 | 调用 | 超时 |
|---|---|---|
| `init_flow.go:82` | `RunGit(["config","user.name"])`，**仅作交互回车默认建议，绝不静默采用** | `gitTimeout` = **2s** |
| `lifecycle.go:667` | `RunGitFull(["status","--porcelain","--", spec/tasks/workspace])`，仅 uninstall 路径 | `ProbeTimeout` = **15s**（注释明说为此专门放宽） |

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
| `TestEmbeddedAssetsOnlyReferenceExistingSubcommands` | 嵌入资产里每条 `specrune task`∣`mem` `<sub>` 必须是已存在的子命令 | `parity_test.go:52` |
| `TestPlatformInfoJSONFieldNames` | `platforms --json` 键必须是 `id` / `displayName` / `configDir` | `parity_test.go:80` |
| `TestTaskSetScope` | `scope` 必须落进 `task.json`；缺值必须报错 | `upstream_gaps_test.go:33` |
| `TestTaskListArchive` | 无月份输出汇总行；`../evil` 必须被拦；**不存在的月份退出 0** | `upstream_gaps_test.go:56` |
| `TestGroupHelpCoversSubcommandList` | 组帮助返 nil error 且覆盖每一条 | `help_test.go:104` |
| `TestUnknownSubcommandErrorListsAll` | 未知子命令须返 `*UsageError` 且**含清单每一条** | `help_test.go:127` |
| `TestBareGroupStaysUsageError` | 裸 `task` 保持 `UsageError` | `help_test.go:148` |
| `TestRootHelpCoversCommands` | 根帮助覆盖 19 条根命令 + 3 条别名**及其目标** + 全部 19 条 task 子命令 | `help_test.go:167` |
| `TestRootHelpIntentRouting` | 「常用意图速查」段存在**且位置在分组清单之前** | `help_test.go:192` |
| `TestSessionHelpPathAlignedWithGroups` | `session` 裸调用与 help 都打用法 | `help_test.go:212` |
| `TestContextHelpDoesNotExecute` | `context` 帮助令牌**绝不执行**命令本体（`Cwd` 是无 `.trellis` 的 tempdir，漏短路会撞 `requireRepo`） | `help_test.go:228` |
| `TestSetMetaUsageBeatsEnvironmentError` | 表驱动**逐条列全**同族形态（缺引用 / 缺键 / 缺值 / `K=V` 键名） | `task_canceled_test.go:258` |
| `TestMain` | `os.Unsetenv("SPECRUNE_REPO")` 赶在所有测试之前 | `main_test.go:20` |
| `TestSuiteStartsWithoutRepoEnv` | 哨兵 | `main_test.go:28` |

### 两处已知盲区

| 盲区 | 证据 |
|---|---|
| `TestEmbeddedAssetsOnlyReferenceExistingSubcommands` 的正则**只覆盖 `task` / `mem` 两组** | `parity_test.go:52`。`session` / `snapshot` / `context` / `specs` 的嵌入资产**不受保护** |
| 只锁「清单里的名字必须出现在根帮助」**这一个方向** | `help_test.go:34-37` 自陈。**switch 加了命令而清单漏补是盲区**，靠评审把关 |

---

## 11. 正例 / 基例 / 反例

**正例**——加子命令：四件套同批改。

```go
// 1) taskSubcommands 清单（task.go:17）
var taskSubcommands = []string{ ..., "new-sub" }
// 2) switch 分支（task.go:30）
case "new-sub": return a.taskNewSub(rest)
// 3) help 文本
// 4) 一条「未知子命令含清单每一条」的断言（help_test.go:127 已覆盖清单完整性）
```

**基例**——区分「没写」与「写成空串」：

```go
// 基例：--note="" 与「没传 --note」语义不同（task.go:1131）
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

// 对：--json 分支必须 return（§3：33 个检查点，纪律不是机制）
if flags.boolFlag("json") {
    return a.printJSON(out)
}
```

**反例**——用 stdlib `flag` 做子命令解析：

```text
错：flag.NewFlagSet + fs.Parse —— 在第一个位置参数后停止解析选项，
    `task create <title> --slug x` 直接失败（cli.go:283-285）
对：手写 parseArgs（cli.go:286）
```

---

## 12. 必测项与断言点

| 测试 | 断言点 |
|---|---|
| 退出码矩阵 | §5 的 8 条判定**逐条**一个用例（尤其 2 / 0 / 1 / `se.code`） |
| `UsageError` 优先于环境错误 | 用例跑在 **Cwd 无 `.trellis`** 的 `App` 上（`help_test.go:70` 的 `newHelpApp`） |
| 同族形态 | 一组同族校验**逐条列全**（见 `task_canceled_test.go:258`） |
| `parseArgs` 判定顺序 | 8 条规则**逐条**一个用例，尤其是 `--` 终止符与 `---foo` == `--foo` |
| 选项位置无关 | `task create <title> --slug x` 与 `--slug x <title>` 等价 |
| `boolFlags` 漏声明的后果 | 未声明的 `--x` 会吃掉下一个 token（这是**已知行为**，测试要锁住它） |
| `raw` vs `flag` | `--note=""` 与未传 `--note` 的行为差异 |
| 清单完整性 | 根清单、task 清单、组帮助**三处**同批改（`help_test.go:104` / `:167`） |
| 退出码与形态无关 | 凡有 `--json` 的命令，**两侧退出码必须相同**（`specs --check` 是范本，`task validate` **反例**） |

---

## 13. Wrong vs Correct：用法错误的报法

```go
// 错：环境探测先行 —— 在仓库外敲错命令时，报的是「这里不是项目」，
//     agent 会先 cd 再重试一轮（需求规格 §14.2）
root, err := a.requireRepo(flags)
if err != nil { return err }
if flags.arg(0) == "" { return usagef("用法: ...") }

// 对：用法分支全部跑完再谈环境（task.go:1031-1069）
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
| `task validate --json` 退出码恒 0 | 文本侧返 `silentExit{1}`，json 侧直接 return | `task.go:981-983` vs `:984-993`；对照 `context.go:271-272` 注释 |
| `session` 未知子命令不附清单 | 与 `task` / `mem` / `snapshot` 不一致 | `session.go:79` |
| 三条 stdlib `flag` 命令解析错误 → 退出码 1 | 而 `parseArgs` 路径的用法错是 2 | `upgrade.go:86-87` / `platforms.go:19` / `workflow.go:37` |
| `platforms` / `workflow` 静默忽略位置参数 | `upgrade` 显式拒绝 | `platforms.go` / `cli/workflow.go` |
| `--json` 绕过 ui **无测试锁** | 33 个检查点全靠作者记得 return | 全包 |
| `snapshot --full` 声明面大于消费面 | 只有 `show` 分支消费 | `misc.go:300` vs `:385` |
| 三个命令声明 `--json` 但从不读取 | 帮助未宣传，自洽 | `task.go:1032` / `lifecycle.go:104` / `:574` |

**本文件只记录，不裁决。**
