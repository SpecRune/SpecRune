# 命令清单（`internal/cli`）

> 覆盖 `App` 签名、根命令分发表、子命令组清单、`--help` 覆盖面、别名纪律。
> 不覆盖：`parseArgs` 契约、退出码映射、仓库定位链、进程与网络（见
> [cli-command-surface.md](../backend/cli-command-surface.md)）；命令行为（见
> `.specrune/spec/` 根目录下的散文文件）。

---

## 命令面只有四张清单，别在这里抄一遍 {#command-inventory}

根命令的分发 switch（`core/internal/cli/cli.go` 的 `App.Run`）与四张子命令清单
（`taskSubcommands` / `sessionSubcommands` / `memSubcommands` / `snapshotSubcommands`，
分别在 `core/internal/cli/` 的 `task.go` / `session.go` / `mem.go` / `misc.go`）是**唯一来源**；
根命令与别名的全集由 `help_test.go` 的 `rootCommands` 与 `parity_test.go` 的
`TestDispatchCoversEveryRootCommand` **双向**锁住——switch 加了命令而清单漏补会报错，
清单加了名字而根帮助漏写也报错。要数有几条命令、有哪些别名、`task` 族有哪几个子命令，
读这几张表与测试，不读文档：文档里的清单只在被人忘记更新的那段时间准确。

唯一需要在文档里说的是它们**为什么这么摆**，见下一节的三条纪律。

---

## 子命令分发的三条纪律 {#subcommand-dispatch}

**1. 生产侧清单是唯一来源。** 分发与「未知子命令」报错清单读同一份数据。
另抄一份字面量必然与分发分叉——加子命令漏改清单就是静默盲区。

**2. 别名收进清单外的映射，不进清单。** `ls`/`get` 对 `list`/`show`，
`add` 对 `record`：别名是可输入的兼容形态，但从未在帮助里文档化。列进清单等于
教 agent 一个非正式形态，且让清单与帮助不一致。别名住在结构上分开的
`sessionAliasSubcommands`（`core/internal/cli/session.go`）里，防止有人顺手写进表。

**3. 报错附完整清单。** 四组的未知子命令都返回 `*UsageError` 并列出全部合法名
（req:cli-contract#cli-discovery-contract「一次报错完成自我纠正」）。

### 裸调用的默认补全**不一致**

| 命令 | 裸调用行为 | 锚点 |
|---|---|---|
| `mem` | 补 `list` | `core/internal/cli/mem.go`（注释：既有高频捷径） |
| `snapshot` | 补 `list` | `core/internal/cli/misc.go` |
| `session` | 打组帮助 | `core/internal/cli/session.go` |
| `task` | **保持 `UsageError`** | `core/internal/cli/task.go` |

`help_test.go` 的 `TestBareGroupStaysUsageError` 只对 `task` 断言这一点，另三个
各由 `TestSessionHelpPathAlignedWithGroups` 等单独覆盖。

---

## `--help` 覆盖面 {#help-coverage}

根命令与子命令组支持 `help` / `-h` / `--help`。`task` / `snapshot` /
`session` 的全部已知子命令也支持帮助短路，返回原组帮助、退出码 0。
`mem search help` 中的 `help` 则是查询内容；不能把任意位置的帮助词都当成请求。

| 路径 | 实现 | 覆盖命令 |
|---|---|---|
| `parseArgs` 路径 | `flags.boolFlag("help", "h") \|\| flags.arg(0) == "help"` | `init` / `context` / `inject` / `hook-serve` / `packages` / `specs` / `update` / `uninstall` / `ablate` / `restore` |
| 子命令参数解析后的帮助短路 | 见 req:cli-contract#cli-discovery-contract；`--` 后和选项值中的帮助词仍是数据 | `task` / `snapshot` / `session` 的全部已知子命令 |
| 子命令组 switch | `case "help", "-h", "--help"` | `task` / `snapshot` |
| 裸调用 + 令牌合并 | `case "", "help", "-h", "--help"` | `session`（`""` 也打帮助） |
| 先于 `parseArgs` 的裸检查 | `rest[0] == "help" \|\| "-h" \|\| "--help"` | `hook-claude`（`core/internal/cli/cli.go`） |
| `parseFlagSet` | `flag.ErrHelp` → `silentExit{0}` + 裸 `help` 兜底 | `upgrade` / `platforms` / `workflow` |

**三条硬约束**（`help_test.go` 的 `TestEveryCommandShortCircuitsHelp` 与
`TestHelpTokensHaveNoSideEffects` 锁死）：

1. **短路必须早于一切副作用。** `update` / `uninstall` / `ablate` / `restore` /
   `init` / `session record` 都真动用户文件（后者还会 `git commit`）。断言点是
   **磁盘指纹**而非退出码：`update --help --dry-run` 的退出码同样是 0，只断言
   退出码的用例会全绿通过。
2. **短路早于 `repoRoot`。** help 的用户要的是用法，不是「当前目录不是一个
   SpecRune 项目」。这与 req:backend/error-handling#error-layering 的
   「用法校验在 `requireRepo` 之前」同源。
3. **短路早于必填参数校验。** `session record` 的 `--title` 与
   `task list-archive` 的月份都是「先校验再干活」的门槛。**因此
   `TestHelpTokensHaveNoSideEffects` 断言 `session record` 时必须带 `--title`**：
   不带的话命令在 `--title` 校验处就退出（码 2），走不到 help 分支，短路有没有
   生效测不出来。

子命令级 help 打**各自的组帮助**（`task list-archive` → `taskHelp()`，
`session record` → `sessionHelp()`），不另抄子命令专用文案：抄第二份只会让帮助
与实现分叉。`TestEverySubcommandHelpShortCircuits` 读取生产子命令清单逐条验证，
`TestHelpTokensRemainArguments` 则锁住数据与帮助请求的边界。

### `hook-serve` 的帮助必须说清三件事

它是**宿主 popen 的 IPC 子进程**、帧协议走 **stdin/stdout**、**人直接跑通常只会
零输出**（没有请求就什么都没有，不是坏了）。见 `core/internal/cli/hookserve.go` 的 `App.hookServeHelp`。

**进程形态不能说反**：每次调用现开一个进程、发一帧、读一帧、随即终止，**不做
逐轮复用**（req:architecture#injection-bridge-process-shape）。根帮助现写
「注入桥：stdin/stdout 帧协议，每次调用现开一个进程（内部）」。

---

## 根帮助 {#root-help}

`rootHelpText`（`core/internal/cli/cli.go`）是根帮助原文，样式器 `ui.StyleHelp` 以它为唯一
输入——内容只改这个常量，样式器不动。

三个必须结构性保证的点，各由测试锁住：

| 要求 | 锁 |
|---|---|
| 覆盖全部分发命令与别名**及其目标** | `TestRootHelpCoversCommands` |
| 子命令组按**前缀精确**形态出现（`session log` 而非子串 `log`） | 同上；组名取自生产清单 `rootSubcommandGroups` |
| 「常用意图速查」段存在且**位于分组清单之前** | `TestRootHelpIntentRouting` |

前缀而非子串是判据不是洁癖：只断言组名时，`session record` 一行就让
「根帮助漏了 `session log`」全绿通过。

### `context --mode` 的取值校验

取值：`default` / `stable` / `volatile` / `split` / `record` / `packages` /
`phase`，**唯一定义在 `sessionModes` 表**（`core/internal/cli/context.go`）。合法值清单与
渲染分发读同一张表，不存在「加了 mode 却没进报错清单」的盲区。

CLI 路径对未知值返 `UsageError`（退出码 2）并列出全部合法值，校验点落在
`requireRepo` **之前**（`core/internal/cli/context.go` 的 `App.cmdContext`）。渲染层仍保留 default 兜底，供
hook-serve 桥使用——它直调 `localSessionContext`、不经 CLI 校验（分工见
req:backend/injection-chain#modes-and-blocks）。

`context compile` 恒输出**单行** JSON（`core/internal/cli/context.go` 的 `App.cmdContextCompile` 用 `json.Marshal`）——
扩展按「读一行解析一行」消费。

总预算默认取 `context_injection.max_total_bytes`，单次派发可用 `--budget <bytes>` 覆盖
（`core/internal/specrune/context.go` 的 `CompileParams.Budget`）。触顶或因此丢条目时，
`App.cmdContextCompile` 把诊断写 **stderr**（字节数 / 预算 / 丢弃条数 / 处置提示），
**不**扩 stdout 的 JSON 键——机器契约与人类诊断分流，退出码不受告警影响。

### `snapshot --full` 的声明面大于消费面

`parseArgs(args, "json", "full")`（`core/internal/cli/misc.go` 的 `App.cmdSnapshot`）对**全部** snapshot 子命令声明
了 `--full`，但**只有 `show` 分支消费**（`core/internal/cli/misc.go` 的 `App.cmdSnapshot`）。`list --full` /
`diff --full` 静默无效。记录在
req:backend/cli-command-surface#open-questions，不在此裁决。
