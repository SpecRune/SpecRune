# 命令面契约（`internal/cli`）

> 覆盖 `parseArgs` 参数解析契约、退出码映射全表、仓库定位链、三条 stdlib `flag`
> 命令的差异、外部命令与网络、`--json` 绕过样式层的纪律、结构性测试锁。
> 不覆盖：`App` 签名与命令表（见 [cli-command-inventory.md](../guides/cli-command-inventory.md)）；
> 命令内部实现语义（见 [disk-format.md](./disk-format.md)、
> [injection-chain.md](../injection-chain.md)）；样式层（见
> [ui-guidelines.md](./ui-guidelines.md)）。

---

## 范围与触发 {#scope-and-triggers}

| 何时读本文 | 典型动作 |
|---|---|
| 加一个根命令或子命令 | 改 switch + 改清单 + 改帮助 |
| 改退出码 | 改 `Run` 的判定链 |
| 碰参数解析 | 改 `parseArgs` 或某命令的 `boolFlags` 列表 |
| 排查「agent 拿到退出码 X 却以为成功」 | 查 `Run` 退出码全表 |
| 加 `--json` | 先读 req:core/cli-command-surface#json-bypass-discipline 的「纪律不是机制」 |

---

## `--json` 绕过样式层：纪律不是机制 {#json-bypass-discipline}

**没有运行时强制。** 每个命令自己在 `boolFlag("json")` 分支里提前
`return a.printJSON(...)`，从而**永不触碰 `a.ui()`**。

| 项 | 事实 |
|---|---|
| 强制方式 | 靠作者记得在 `boolFlag("json")` 分支里 `return` |
| 例外机制 | 无。`ui/env.go` 不知道 `--json` 存在 |
| 覆盖 | `json_style_test.go` 的 `jsonCheckpoints` 表：**50 处 `boolFlag("json")` = 44 处出口检查点 + 6 处非出口读法**，表驱动逐条真跑命令，断言 stdout / stderr 的**实际字节**里没有 `\x1b`，且 stdout **恰好是一个 JSON 值** |
| 表与代码的分叉 | `TestJSONCheckpointTableMatchesSource` 用 **AST** 扫生产源码与表**双向**比对：源码多一处、表多一行、`kind` 不同，各自报错。调用点不落在任何具名函数内时**报错而不是跳过**——跳过等于开后门 |
| **绕过 `boolFlag` 碰 `bools["json"]`** | **报错，且不计进 50**。直读只认裸 `--json`，而 `boolFlag` 另认 `--json=true/yes/1/on`，带值形态会被**静默**忽略、命令退回文本路径——消费方不报错，只解析失败。读与写分开报错（写 `bools["json"] = true` 是伪造标志，因果相反）。**只认字符串字面量下标 `"json"`**：变量下标与非 `"json"` 字面量（如 `task.go` 的 `flags.bools["note"]`）**不得**误报——门禁变成噪音源就会被忽略 |
| 唯一兜底 | `App.ui()` / `App.uiErr()` 惰性构建（`core/internal/cli/cli.go` / `:49`） |

6 处非出口读法（`core/internal/cli/`，按 `jsonCheckpoints` 的 `jsonRead` 行）：`cmdContext` 把 json 传给
`localSessionContext`、`cmdInit` 的**共用开关**（给了 `--json` 就不进一屏预览，同一个值再传给
`runInit`）、`trackerInit` 读 json 以压制样式层输出、`taskDoc` 在状态/读正文分支间
共用开关、`resolveTrackerInit`（`--json` 也关掉 owner/project 的弹问）、`trackerComment`（`--list` 与
退出共用一个开关）。它们不产出
输出，载荷由同命令的 gate 分支或喂给的那个函数产出，但同样在表里点名并真跑命令，
免得计数被悄悄改小。

**为什么它是纪律**：加 `--json` 的命令若在 `printJSON` 之后还有一行
`a.ui().OK(...)`，输出就是「JSON + 一行带 ANSI 的话」——机器输出与人类输出混排，
`--json` 的消费者不会报错，只会静默解析失败。

**判据**：新增 `--json` 分支时逐行确认每条输出都走 `printJSON` 或原始
`Fprintln`，**并往 `jsonCheckpoints` 表补一行**。

### 声明即死

`task set-branch` / `set-base-branch` / `set-scope` / `set-meta`（同一
`taskSetField` 服务四者）、`update`、`uninstall` **声明了 `--json` 却零读取**是禁止形态：
零消费方就不许挂 `--json` 的招牌，只会让调用方以为拿到了机器可读输出。**这六处声明
一律删除**——这些命令**不支持 `--json`**。

「声明了必须用」由 `TestJSONFlagDeclarationsHaveReaders` 锁死：AST 扫全部
`parseArgs` 调用，声明 `"json"` 的外层函数必须有 `boolFlag("json")` /
`flag("json")` 读点（同函数而非同文件）；flags 原样下传的路由器（现仅 `cmdMem`）
进 `jsonPassThroughDeclarations` 具名豁免。

---

## 输出体积与 brief 默认 {#output-budget-discipline}

检索/列表类命令默认给 brief 视图；完整视图用显式出口：

| 命令 | 默认 | 完整出口 | 说明 |
|---|---|---|---|
| `mem search` | 最多 3 个会话、每会话 1 条 ≤200 rune 摘录 | `--full` | `--json` 载荷不变 |
| `task list` | 活跃任务，最多 20 行；空清单告警合并为一行计数 | `--all` | `--all` 含归档并逐条告警 |
| `specs` | 路径 + 标题 | `--verbose` | 含字节/密度/index refs |
| `context` | 既有模式字节稳定 | `--mode current` | 只打当前任务 + 状态 |

**4KB 预算**：上述非 `context compile` 命令的文本输出超过 4096 字节时，全文原子写入 `.specrune/.runtime/reports/<command>-<UTC 时间戳>.txt`，stdout 只留摘要与路径；`--json`、`--full`、`--all`、`--verbose` 是显式完整出口，绕过预算。落盘失败退化为直接输出全文并在 stderr 告警；非 SpecRune 目录不创建 `.specrune/`。退出码与输出形态无关（req:task-validate-contract#house-rule-exit-code）。

---

## 退出码映射全表（`Run`，`core/internal/cli/cli.go` 的 `App.Run`） {#exit-code-table}

**判定顺序自上而下，命中即返回：**

| # | 判定 | 码 | 打印 |
|---|---|---|---|
| 1 | 无参数 | **0** | `printHelp()` |
| 2 | `help` / `-h` / `--help` | **0** | `printHelp()` |
| 3 | `version` / `-v` / `--version` | **0** | 版本号 |
| 4 | 未知根命令 | **2** | stderr + 帮助 |
| 5 | `err == nil` | **0** | — |
| 6 | `errors.AsType[*UsageError]` | **2** | `uiErr().ERR`（req:cli-contract#cli-interaction-style） |
| 7 | `errors.AsType[*silentExit]` | `se.code` | **零输出** |
| 8 | 其他任意 error | **1** | `uiErr().ERR` |

`silentExit`（`core/internal/cli/task.go` 的 `App.taskListContext`）的 `Error()` 是占位串，**永不被打印**。

### `silentExit` 的全部使用点

| 位置 | 码 | 理由 |
|---|---|---|
| `parseFlagSet` 的 `ErrHelp` 与裸 `help` | 0 | 帮助路径 |
| `task current` 三处（`core/internal/cli/task.go` / `:414` / `:419`） | 1 | 无活跃任务是**正常结果**，渲染成红色错误会让 `if specrune task current >/dev/null` 噪声满屏 |
| `task validate` 两处（`core/internal/cli/task.go` / `:1093`） | `code` / 1 | 两侧都返回：退出码与输出形态无关（req:task-validate-contract#task-validate-contract） |
| `specs --check` 两处（`core/internal/cli/context.go` / `:404`） | `code` | 两侧都返回 |
| `doctor` 两处（`core/internal/cli/doctor.go` / `:65`） | `code` | 两侧都返回 |
| `hook-serve` 超预算（`hookserve.go`） | 3 | 放弃不回帧，宿主靠退出码区分（req:core/ipc-protocol#frame-loop） |

**一条命令的退出码语义要有号。**「代码里碰巧对」不等于「有契约」，下一次重构
照样能改回去。

---

## `parseArgs` 契约 {#parse-args}

`core/internal/cli/cli.go` 的 `parseArgs`。**手写而不是用 `flag` 的唯一理由**（注释原文）：`flag` 在第一个位置
参数后停止解析选项，`task create <title> --slug x` 直接失败。

### 判定顺序

| # | 规则 | 锚点 |
|---|---|---|
| 1 | `--` 终止符：其后**全部**进 positional | `:324` |
| 2 | 裸 `-` 或不以 `-` 开头 → positional | `:328` |
| 3 | `TrimLeft(arg, "-")` 取名——**剥掉所有前导横杠**，`---foo` == `--foo` | `:332` |
| 4 | `--key=value` 切分 | `:333` |
| 5 | 精确布尔命中（名字在 `boolFlags` 里） | `:339` |
| 6 | 短选项聚合（按 **rune** 拆分，`-abc` → `a`/`b`/`c`） | `:343` |
| 7 | 取值回退：下一个 token **不像旗标**才吃掉 | `:359` |
| 8 | 兜底 `bools[name] = true` | `:365` |

### 六条关键语义

| 语义 | 后果 |
|---|---|
| **选项可出现在任意位置**（含位置参数之后） | 这是手写解析器存在的理由 |
| **未知选项永不报错** | 落到取值回退，或静默变布尔 `true` |
| **布尔 vs 取值的唯一区分 = 调用方声明的 `boolFlags`** | 漏声明 `--x` 会吃掉下一个 token。**反向登记后果更隐蔽**：带取值的旗标一旦误进 `boolFlags`，`--pr 9` 的 `9` 落进 positional、`flag("pr")` 拿 `""`，命令静默走回退分支——规则「选项可出现在任意位置」保证它**不报错**，只有 `--pr=9` 形态能用 |
| `looksLikeFlag` = `-` 开头 + 长度 >1 + 剥横杠后**非纯数字** | `--offset -5` 的取值不被吞；全是横杠的 `--` / `---` 判为旗标 |
| `flags` **只留最后一个值**；`multis` 保留全部 | 重复选项想要「全都要」就得声明成 multi |
| `arg(i)` 越界返回 `""`，**不报错** | 越界检查必须由调用方自己做（各 `usagef` 分支） |

### `boolFlag` 的取值表（`:416`）

先查 `bools`（命中即真），再查 `flags` 且值折叠 ∈ **`true` / `yes` / `1` / `on`**。
折叠走 `strings.ToLower`——**安全**：布尔取值来自命令行字面量。

### `raw()` 区分「没写」与「写成空串」（`:411`）

`flag()` 两者都返 `""`，`raw()` 返回 `(值, 是否存在)`。`--note=""` 是显式空值，
「没传」是未指定。**只接 flags**：末尾裸 `--note` 落在 `bools`，要连它一起拒得双查
（范本 `core/internal/cli/task.go` 的 `localAddContext`，同 `core/internal/cli/mem.go` 的 `parseCountFlag`）。

---

## 仓库定位链 {#repo-location-chain}

`repoRoot`（`core/internal/cli/cli.go`，转发）/ `repoRootFrom`（`core/internal/cli/cli.go`）**三级**：

| # | 来源 |
|---|---|
| 1 | `--repo`（原 `--root` 别名已删，见 req:cli-commands#option-registration-cleanup） |
| 2 | `SPECRUNE_REPO` 环境变量 |
| 3 | `specrune.FindRepoRoot(a.Cwd)` |

**找不到 `.specrune/` 时返回当前目录而不报错**，让具体命令给更贴切的诊断。
`requireRepo`（`core/internal/cli/cli.go` 的 `App.repoRootFrom`）失败返回**普通 error → 退出码 1**（不是 2），文案含
`.specrune/` 的**绝对路径**。

`workflow` / `platforms` 两条 stdlib `flag` 命令经 `repoRootFrom` 复用同一条链——
直接写 `a.Cwd` 会让从子目录运行或传 `--repo` 时定位到错误项目。

> **用法校验必须在 `requireRepo` 之前**（req:core/error-handling#error-layering）：
> 顺序反了，用户在仓库外敲错命令拿到的是环境错误，agent 会先 `cd` 再重试一轮。
> 正确范例：`taskSetField`（`core/internal/cli/task.go` 的 `App.taskRename`）、`taskSetStatus`（`core/internal/cli/task.go`）。

### `init` 是唯一不参与定位链的命令

`core/internal/cli/misc.go` 的 `App.cmdInit` 直接取 `a.Cwd`。它要**创建**项目，若也向上找，在未初始化的子目录
执行会命中祖先项目的 `.specrune/`，把脚手架写进**祖先仓库**。`SPECRUNE_REPO` 也不
参与。它另有**根帮助未记载**的 `--dir`。

---

## 三条 stdlib `flag` 命令 {#stdlib-flag-commands}

| 命令 | 位置 | 位置参数处理 | 帮助 |
|---|---|---|---|
| `upgrade` | `core/internal/cli/upgrade.go` | **显式拒绝**：`fs.NArg() > 0` → `usagef`（`:86`） | `parseFlagSet` |
| `platforms` | `core/internal/cli/platforms.go` | **不检查**，位置参数静默忽略 | `parseFlagSet` |
| `workflow` | `core/internal/cli/workflow.go` | 第一个参数 `sync` 进入 `sync` 子命令；其余位置参数静默忽略 | `parseFlagSet` |

`upgrade` 另有一道**安装渠道守卫**：启动器注入 `SPECRUNE_LAUNCHER=npm`，或可执行路径落在
`node_modules` 下时，在任何网络请求之前退出 1（`--check` 同样拒绝），提示改用
`npm i -g specrune@latest`（req:npm/npm-distribution#install-awareness）。

三处都用 `flag.ContinueOnError`，**`Parse` 的错误被原样 return**——不是 `usagef`，
所以落 `Run` 第 8 条 → **退出码 1 而非 2**。这是与 `parseArgs` 路径的语义差异，已登记
为待裁决项，不在本文修。

### `parseFlagSet`（`core/internal/cli/cli.go`）

把 flag 的三种出口接到本仓契约上，不碰 flag 的解析语义：

| flag 的出口 | 处置 | 为什么 |
|---|---|---|
| `flag.ErrHelp` | 打印 → `a.Stdout` + `silentExit{0}` | 原样 return 会落第 8 条，把「问帮助」报成「执行失败」 |
| 解析错误 | 打印 → `a.Stderr` + 原样 return | 保住上表的退出码 1 语义 |
| 裸 `help`（`fs.Arg(0)`） | 打印用法 → `silentExit{0}` | 裸 `help` 会被当位置参数：`platforms help` 去列平台、`upgrade help` 报「不接受位置参数」 |

**`silentExit{0}` 而非 `nil` 是关键**：`nil` 与「解析成功」同形，命令会继续执行本体——
`upgrade --help` 会先打完用法，再真的去查版本，最终以退出码 1 结束。

**帮助文本必须经缓冲区中转**：flag 把帮助与解析错误写到同一个出口，而两者正确去向
不同（stdout / stderr）；顺带修掉 flag 默认写 `os.Stderr` 绕过 `App` 的问题。

---

## 外部命令与网络 {#external-commands-network}

| 调用 | 超时 |
|---|---|
| `RunGit(["config","user.name"])`，仅作交互回车默认建议，**绝不静默采用** | `gitTimeout` = **2s** |
| `RunGitFull(["status","--porcelain","--", spec/tasks/workspace])`，仅 uninstall 路径 | `ProbeTimeout` = **15s** |

`upgrade.go` 是**唯一网络路径**：

| 项 | 值 |
|---|---|
| 端点 | `https://api.github.com/repos/SpecRune/SpecRune/releases/latest` |
| `http.Client.Timeout` | **120s**，**无 context、无取消** |
| 令牌 | `GITHUB_TOKEN` → `GH_TOKEN` |
| 临时文件 | 落 exe **同目录** |
| `checksums.txt` | `io.LimitReader(body, 1<<20)` |
| 替换 | rename 链（exe → `.old` → 新 → exe），第二跳失败尽力还原 |

**失败安全硬约束**：查询 / 下载 / 校验 / 替换**任一步失败，现有二进制 byte 级不变**
（req:upgrade-contract#upgrade-behavior-contract）。**不设回滚命令**。

`requireInteractive`（`core/internal/cli/lifecycle.go` 的 `App.requireInteractive`）在非交互 shell 里拒绝请求确认（退出码 2），
不默认同意。被 `update` / `uninstall` / `ablate` / `restore` / `import` 调用。

### 子进程三纪律 {#subprocess-discipline}

| # | 纪律 | 锚点 |
|---|---|---|
| 1 | **隔离必须在 `Start()` 之前设置**——`SysProcAttr` 只在 `Start` 时被读取，之后再设等于从未生效 | `core/internal/specrune/hooks.go` `prepareHookCmd` |
| 2 | **绝不向自身进程组发信号**：比对 `Getpgid(0)`，相等**或读不到**一律退回 `cmd.Process.Kill()`——证明不了子进程在别的组里就不发（同 req:core/storage-guidelines#ablation-lock 的「不确定就往挡住的方向倒」） | `core/internal/specrune/hookproc_unix.go` `killHookTree` |
| 3 | **超时必须有界**：`CommandContext` 到期只杀直接子进程，孙进程握管道时 `Wait` 挂死。设 `cmd.WaitDelay`，并把 `ErrWaitDelay` 归一成超时形态（`code=-1`、保留输出、`err=nil`），否则掉进非 `ExitError` 分支**丢弃已捕获输出** | `core/internal/specrune/git.go` `gitWaitDelay` |

**输出缓冲须并发安全**：`cmd.Stdout/Stderr` 非 `*os.File` 时 `os/exec` 起复制协程，
宽限到期后可能仍在写；裸 `strings.Builder` 是数据竞争，需互斥包装（`syncBuffer`）。

---

## 结构性测试锁 {#structural-test-locks}

| 测试 | 纪律 |
|---|---|
| `TestSingleBinaryEntrypoint` | `core/cmd/` 下有且仅有一个 `package main` |
| `TestEmbeddedAssetsOnlyReferenceExistingSubcommands` | 嵌入资产里每条 `specrune <命令>` 必须是已存在的根命令或子命令（白名单从分发 switch 派生） |
| `TestDispatchCoversEveryRootCommand` | 分发 switch 的 case 集合与 `rootCommands` 清单**双向**相等 |
| `TestPlatformsJSONReportsDetectedHost` | `platforms --json` 平铺输出 `"platform"` 与 `"detected"` 两个键，不再有安装器清单（安装面下线后只报探测到的宿主） |
| `TestTaskSetScope` | `scope` 必须落进 `task.json`；缺值必须报错 |
| `TestTaskListArchive` | 无月份输出汇总行；`../evil` 必须被拦；**不存在的月份退出 0** |
| `TestGroupHelpCoversSubcommandList` | 组帮助返 nil error 且覆盖每一条 |
| `TestUnknownSubcommandErrorListsAll` | 未知子命令须返 `*UsageError` 且含清单每一条 |
| `TestEveryCommandShortCircuitsHelp` | 走 `app.Run` 而非直接调 `cmdXxx`——直接调用时 switch 删掉一个 case 仍然会通过 |
| `TestEverySubcommandHelpShortCircuits` | 从生产子命令清单生成矩阵；无项目、缺必填参数时仍返回同一组帮助、退出码 0，覆盖别名 |
| `TestHelpTokensRemainArguments` | `task` / `session` / `snapshot` 中 `--` 后的帮助词和选项值保留数据含义，正常调用继续成功 |
| `TestHelpTokensHaveNoSideEffects` | help 令牌不得写盘：比对目录树**内容指纹**（不是 mtime） |
| `TestFlagHelpParity` | AST 扫 `boolFlags` 注册 ∪ flag/boolFlag/multi/raw 读取字面量，与同文件域内 Help 字符串里的 `--x` 对账。静默生效（代码有/帮助无）域内报；死声明（帮助有/代码无）判全局存在性。别名归一后比对，动态注册与跨域示例逐条登记。**对账域 = 非测试 `.go` 文件，文件即命令族边界**：帮助文本必须落在注册该命令的文件里，把用法行留在旧文件会域内报「静默生效」 |
| `TestJSONCheckpointTableMatchesSource` | 见 req:core/cli-command-surface#json-bypass-discipline |
| `TestJSONFlagDeclarationsHaveReaders` | 声明点护栏；路由器进具名豁免（现仅 `cmdMem`） |
| `TestMain` / `TestSuiteStartsWithoutRepoEnv` | `os.Unsetenv("SPECRUNE_REPO")` 赶在所有测试之前 |

**资产引用闸门扫散文，正则不带词界**：判据是
`` `specrune ([a-z][a-z0-9-]*)` ``，它不看句子在说什么。两个后果：

1. **否定 / 越界说明照样命中**——把 `` `specrune board` `` 写成 Out-of-Scope
   说明，与「调用这条命令」在正则眼里同形。
2. **`.specrune <词>` 这种形态也命中**——未锚词界，散文里的普通英文词会被当成命令。

**出口只有改写该行**，让那个词不紧跟在 `specrune` 之后（刻意不给豁免名单：一开口，
`console` 那类已删命令的死链立刻复发）。**纪律：往嵌入资产写「没有 X」时，不要写成
`specrune X` 的形状。** 扫描面不止 `.md`——工作流模板 + `assets.Commands()` +
`assets.Skills()` 的全部文件，技能携带的非 markdown 资产同样进这条闸门。

### 已知盲区

`rootCommands` 只锁「清单里的名字必须出现在根帮助」**这一个方向**；switch 加了命令
而清单漏补，由 `TestDispatchCoversEveryRootCommand` 反向补上。

---

## 正例 / 基例 / 反例 {#examples}

**正例**——加子命令：四件套同批改。

```go
// 1) taskSubcommands 清单（task.go:17）
var taskSubcommands = []string{ ..., "new-sub" }
// 2) switch 分支（task.go:30）
case "new-sub": return a.taskNewSub(rest)
// 3) 该组 Help 文本加一行（TestFlagHelpParity 会红）
// 4) 「未知子命令含清单每一条」的断言自动覆盖清单完整性
```

**基例**——区分「没写」与「写成空串」：

```go
// 基例：--note="" 与「没传 --note」语义不同（task.go:1243）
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

// 对：--json 分支必须 return
if flags.boolFlag("json") {
    return a.printJSON(out)
}
```

**反例**——用 stdlib `flag` 做子命令解析：

```text
错：flag.NewFlagSet + fs.Parse —— 在第一个位置参数后停止解析选项，
    `task create <title> --slug x` 直接失败
对：手写 parseArgs（cli.go:315）
```

---

## 契约：主题优先 `--package` 的两本账对称

> 本节已拆到 req:core/package-symmetry#package-symmetry——触达注入预算上限后的**纯搬运**，判据与语义一字未改。

---

## import 的迁移分流 {#import-routing}

`cmdImport`（`core/internal/cli/import_flow.go` 的 `App.cmdImport`）先检测再分流：

| 检测 | 路径 | `--dry-run` |
|---|---|---|
| `<root>/.trellis/workflow.md` 存在 | 结构化搬迁（`cmdImportLegacy`） | 列出将搬迁的树、将改写的条目与「将转换 N 条 journal 记录 / 将跳过 M 个坏块」，不落盘 |
| 否则 `<root>/.specrune/workflow.md` 存在 | 幂等补缺（`cmdImportCurrent`） | 打印计划，仅留操作日志 |
| 两者皆无 | `不是上游项目`（普通 error → 退出码 1） | — |

- 搬迁前全量备份落在旧根内，随目录迁移进入 `.specrune/**`。
- 搬迁后、补缺前执行 journal → 逐会话记录转换（req:sessions-memory#journal-to-session-conversion）。
- `--restore` 对旧根备份回拷旧根整树并移除 `.specrune` 搬迁/补缺产物；对补缺备份行为不变。
- 命令内部语义（改写面、合并策略）见 [disk-format.md](./disk-format.md) §1。

---

## 附录

> 本节是断言点与报法细则；判据与形状在正文，锚点未变。

## 必测项与断言点 {#test-assertions}

| 测试 | 断言点 |
|---|---|
| 退出码矩阵 | 8 条判定**逐条**一个用例（尤其 2 / 0 / 1 / `se.code`） |
| `UsageError` 优先于环境错误 | 用例跑在 **Cwd 无 `.specrune`** 的 `App` 上（`help_test.go` 的 `newHelpApp`） |
| 同族形态 | 一组同族校验**逐条列全**（见 `TestSetMetaUsageBeatsEnvironmentError`） |
| `parseArgs` 判定顺序 | 8 条规则逐条一个用例，尤其是 `--` 终止符与 `---foo` == `--foo` |
| `boolFlags` 漏声明的后果 | 未声明的 `--x` 会吃掉下一个 token（**已知行为**，测试要锁住它） |
| `raw` vs `flag` | `--note=""` 与未传 `--note` 的行为差异；带取值的旗标必须走 `raw` 双查，否则「漏写取值」会静默回退到另一条分支 |
| 退出码与形态无关 | 凡有 `--json` 的命令，两侧退出码必须相同 |
| 路径落点 | 断言「请求打到哪个端点」必须用 issue/PR **路径不同**的平台（GitLab 的 `issues/{n}/notes` vs `merge_requests/{n}/notes`）。GitHub 的 issue 与 PR 共用 `comments` 端点，号码对就绿——落点被翻转也断言不出来 |
| `--json` 输出零 ANSI | 50 处 token 逐条真跑命令，断言实际字节里没有 `\x1b` 且 stdout 恰好一个 JSON 值。**前提是强推 styled 档**，否则断言恒真（见 [testing-guidelines.md](../guides/testing-guidelines.md)） |

---

## Wrong vs Correct：用法错误的报法 {#usage-error-reporting}

```go
// 错：环境探测先行 —— 在仓库外敲错命令时报的是「这里不是项目」，
//     agent 会先 cd 再重试一轮（req:cli-contract#cli-discovery-contract）
root, err := a.requireRepo(flags)
if err != nil { return err }
if flags.arg(0) == "" { return usagef("用法: ...") }

// 对：用法分支全部跑完再谈环境（task.go:1142）
if flags.arg(0) == "" { return usagef("用法: ...") }
root, err := a.requireRepo(flags)
if err != nil { return err }
```

**判据**：用法有误 2 / 环境不对 1，且与输出形态无关
（req:task-validate-contract#house-rule-exit-code、req:task-validate-contract#task-validate-contract）。

---

## 待裁决 {#open-questions}

| 项 | 现状 |
|---|---|
| 三条 stdlib `flag` 命令解析错误 → 退出码 1 | 而 `parseArgs` 路径的用法错是 2（`core/internal/cli/upgrade.go` / `platforms.go` / `workflow.go`） |
| `platforms` / `workflow` 静默忽略位置参数 | `upgrade` 显式拒绝 |
| `snapshot --full` 声明面大于消费面 | 只有 `show` 分支消费（`core/internal/cli/misc.go` vs `:469`） |

**本文件只记录，不裁决。**

---
