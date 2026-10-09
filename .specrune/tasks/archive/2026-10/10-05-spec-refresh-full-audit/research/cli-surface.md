# internal/cli 命令面事实清单

> 基线 `96e8726`。每条带 `文件:行号`。

## 1. 分发与 `App`

根分发是一个手写 switch（`cli.go:80-132`），`args[0]` 取命令、`args[1:]` 取余参。
**`internal/cli` 非测试代码里没有任何 `os/exec`** —— 外部命令只有 git，经 `trellis.RunGit`
封装；`hook-serve` 自己不 spawn，它就是被宿主 popen 的那个子进程。

`App`（`cli.go:24-34`）：`Version` / `Stdout` / `Stderr` / `Stdin` / `Cwd` +
私有 `uiOut` / `uiErrEnv`（惰性，`cli.go:39-52`）。

**`--json` 绕过 ui 是纪律不是机制**：没有运行时强制，每个命令自己在 `boolFlag("json")`
分支里提前 `return a.printJSON(...)`，从而永不触碰 `a.ui()`。全包 34 个检查点，
**无测试锁**。

### 退出码映射（`Run`，`cli.go:70-150`）

| 判定 | 行 | 码 | 打印 |
|------|----|----|------|
| 无参数 / `help` / `-h` / `--help` | `:71-83` | 0 | `printHelp()` |
| `version` / `-v` / `--version` | `:84-86` | 0 | 版本号 |
| 未知根命令 | `:128-131` | **2** | stderr + 帮助 |
| `errors.AsType[*UsageError]` | `:137-141` | **2** | `uiErr().ERR` |
| `errors.AsType[*silentExit]` | `:145-147` | `se.code` | **零输出** |
| 其他任意 error | `:148-149` | 1 | `uiErr().ERR` |

`silentExit` 定义在 `task.go:1176`，`Error()` 返回占位串（永不被打印）。全包 6 处使用：
`task current` 三处（`task.go:354/370/375`，无活跃任务是正常结果，渲染成红色错误会让
脚本 `if specrune task current >/dev/null` 噪声满屏）、`task validate` 一处（`:993`，
**仅文本路径**）、`specs --check` 两处（`context.go:282/296`）。

**⚠️ 疑似缺陷**：`task validate --json` 直接 `return a.printJSON(...)`（`task.go:981-983`）
→ 有 problems 也**退出码 0**；而 `specs --check` 两侧都返回 `silentExit`，
`context.go:272-273` 注释明说「退出码与输出形态无关，json 也不例外，否则 CI 里
`--json` 会让闸门静默失效」。两者不一致。

## 2. 参数解析（`parseArgs`，`cli.go:286`）

`argSet`：`positional` / `flags` / `bools` / `multis`（`cli.go:271-279`）。

判定顺序：`--` 终止符 → 裸 `-` / 非 `-` 开头进 positional → `TrimLeft(arg,"-")` 取名
（**剥掉所有前导横杠**，`---foo` == `--foo`）→ `--key=value` → 精确布尔命中 →
短选项聚合（按 **rune** 拆分） → 取值回退（吃掉下一个 token） → 兜底 `bools[name]=true`。

关键语义：
- **选项可出现在任意位置**（含位置参数之后）—— 手写解析器存在的理由
- **未知选项永不报错**，落到取值回退或静默变布尔 true
- 布尔 vs 取值的唯一区分 = 调用方声明的 `boolFlags` 列表
- 取值回退只看下一个 token 是否以 `--` 开头 → `--unknown -x` 会把 `-x` 当值
- `flags` 只留最后一个值，`multis` 保留全部
- `boolFlag`（`:360`）先查 `bools`，再查 `flags` 且值 ∈ `{true,yes,1,on}`
- `raw()`（`:355`）区分「没写」与「写成空串」
- `arg(i)` 越界返回 `""`，**不报错**

**没有 `--help` 的命令**：`init` / `inject` / `packages` / `specs` / `task list-archive` /
`session record` / `update` / `upgrade` / `uninstall` / `ablate` / `restore` /
`platforms` / `workflow`。后果：`specrune init --help` 在非交互环境会走
`misc.go:203-207` 报「非交互环境下必须显式选择平台」。

**三条用 stdlib `flag` 的命令**（语义与 `parseArgs` 不同）：`upgrade`（显式拒绝位置参数）、
`platforms` / `workflow`（**不检查 `fs.NArg()`**，位置参数静默忽略）。
且 `flag.ContinueOnError` 的解析错误被原样 return → **退出码 1 而非 2**。

## 3. 仓库定位链（`repoRoot`，`cli.go:401-416`）

`--repo`/`--root` → `SPECRUNE_REPO` → `trellis.FindRepoRoot(a.Cwd)`。
**找不到 `.trellis/` 时返回当前目录而不报错**，让具体命令给更贴切的诊断。
`requireRepo`（`:419`）失败返回**普通 error → 退出码 1**，文案含 `.trellis/` 绝对路径。

**`init` 是唯一不参与定位链的命令**（`misc.go:60-78`）：它要创建项目，若也向上找，
在未初始化的子目录执行会命中祖先项目的 `.trellis/` 然后把脚手架写进祖先仓库。
`SPECRUNE_REPO` 也不参与。另有根帮助未记载的 `--dir`。

## 4. 命令表

根命令（`cli.go:71-131`）：`init` / `context` / `inject` / `hook-serve` / `packages` /
`specs`(别名 `spec`) / `task` / `tasks`(别名=list) / `session` / `mem` / `snapshot`(别名
`snapshots`) / `update` / `upgrade` / `uninstall` / `ablate` / `restore` / `platforms` /
`workflow`。

`task` 族 19 个（`taskSubcommands` `task.go:17-22`）：`create` / `start` / `current` /
`finish` / `list`(ls) / `list-archive` / `show`(get) / `archive` / `rename` /
`add-context` / `list-context` / `validate` / `add-subtask` / `remove-subtask` /
`set-branch` / `set-base-branch` / `set-scope` / `set-meta` / `set-status`。

**默认补全的不一致**：`mem` 与 `snapshot` 裸调用补 `list`（`mem.go:49-50`、`misc.go:291-293`）；
`task` 裸调用保持 `UsageError`（`task.go:26-28`）。`help_test.go:145-147` 明确把
mem/snapshot 排除，因为「裸调用默认 list 是既有高频捷径」。

**`session` 未知子命令报错不附清单**（`session.go:79`），与 task/mem/snapshot 的
「一次报错完成自我纠正」纪律不一致。

**`--json` 声明但从未读取**：`taskSetField`（`task.go:1032`）、`cmdUpdate`
（`lifecycle.go:104`）、`cmdUninstall`（`lifecycle.go:574`）。帮助文本未宣传，自洽，
但 `argSet` 里白解析。→ 应记为「这三个命令不支持 `--json`」。

**`parseArgs(args,"json","full")`**（`misc.go:300`）对全部 snapshot 子命令声明了 `--full`，
但只有 `show` 分支消费（`misc.go:385`）——`list --full` / `diff --full` 静默无效。

`context compile` 恒输出**单行** JSON（`json.Marshal` 非 MarshalIndent，
`context.go:213-217`），刻意保持单行因为扩展按「读一行解析一行」消费。
`--mode` 取值：`default`/`stable`/`volatile`/`split`/`record`/`packages`/`phase`，
**未知 mode 静默落 default**（`context.go:182-184`）。

## 5. 外部命令与网络

| 位置 | 调用 | 超时 |
|------|------|------|
| `init_flow.go:82` | `RunGit(["config","user.name"])`，**仅作交互回车默认建议，绝不静默采用** | `gitTimeout` = 2s |
| `lifecycle.go:667` | `RunGitFull(["status","--porcelain","--", spec/tasks/workspace])`，仅 uninstall 路径 | `ProbeTimeout` = **15s**（注释明说为此专门放宽） |

`upgrade.go` 是唯一网络路径：端点 `api.github.com/repos/jsfaint/SpecRune/releases/latest`
（`:30`）、`http.Client{Timeout: 120s}`（`:95`，**无 context、无取消**）、令牌
`GITHUB_TOKEN`→`GH_TOKEN`（`:75-80`）、临时文件落 exe 同目录（`:291`）、
`checksums.txt` 用 `io.LimitReader(body, 1<<20)`（`:359`）、替换用 rename 链
（exe→`.old`→新→exe）第二跳失败尽力还原（`:446-471`）。

**失败安全硬约束**（`upgrade.go:24-26`）：查询/下载/校验/替换任一步失败，现有二进制
byte 级不变。**不设回滚命令**（`:31-33`）。

## 6. 结构性测试锁死了什么

| 测试 | 纪律 |
|------|------|
| `entrypoint_test.go:20` `TestSingleBinaryEntrypoint` | `core/cmd/` 下有且仅有一个 `package main` |
| `parity_test.go:52` `TestEmbeddedAssetsOnlyReferenceExistingSubcommands` | 嵌入资产里每条 `specrune task\|mem <sub>` 必须是已存在的子命令（**正则只覆盖 task/mem 两组**，session/snapshot/context/specs 不受保护） |
| `parity_test.go:80` `TestPlatformInfoJSONFieldNames` | `platforms --json` 键必须是 `id`/`displayName`/`configDir` |
| `upstream_gaps_test.go:33` `TestTaskSetScope` | `scope` 必须落进 task.json；缺值必须报错 |
| `upstream_gaps_test.go:56` `TestTaskListArchive` | 无月份输出汇总行；`../evil` 必须被拦；**不存在的月份退出 0** |
| `help_test.go:104` `TestGroupHelpCoversSubcommandList` | 组帮助返回 nil error 且覆盖每一条 |
| `help_test.go:127` `TestUnknownSubcommandErrorListsAll` | 未知子命令须返回 `*UsageError` 且含清单每一条 |
| `help_test.go:148` `TestBareGroupStaysUsageError` | 裸 `task` 保持 UsageError |
| `help_test.go:167` `TestRootHelpCoversCommands` | 根帮助覆盖 19 条根命令 + 3 条别名**及其目标** + 全部 19 条 task 子命令 |
| `help_test.go:192` `TestRootHelpIntentRouting` | 「常用意图速查」段存在且位置在分组清单之前 |
| `help_test.go:212` `TestSessionHelpPathAlignedWithGroups` | `session` 裸调用与 help 都打用法 |
| `help_test.go:228` `TestContextHelpDoesNotExecute` | `context` 帮助令牌绝不执行命令本体（`Cwd` 是无 `.trellis` 的 tempdir，漏短路会撞 `requireRepo`） |
| `main_test.go:20` `TestMain` | `os.Unsetenv("SPECRUNE_REPO")` 赶在所有测试之前（2026-09-26 事故） |
| `main_test.go:28` `TestSuiteStartsWithoutRepoEnv` | 哨兵 |

**已知盲区**：`help_test.go:34-37` 自陈 —— 只锁「清单里的名字必须出现在根帮助」
这一个方向，**switch 加了命令而 `rootCommands` 清单漏补是盲区**，靠评审把关。