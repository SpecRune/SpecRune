# 错误处理

> 覆盖错误类型分层、哨兵错误、降级契约与退出码。核心原则：**本地工具的故障
> 绝不让用户的 Agent 停在原地等**——一切故障转化为「降级」，且降级必须可观测。

---

## 错误类型分层 {#error-layering}

### 1. `UsageError`——调用方式有误，退出码 2

`internal/cli/cli.go`：命令参数错误用 `usagef()` 构造，与「执行失败」（退出码 1）
区分。`App.Run` 用 `errors.AsType` 判定并映射退出码（`UsageError` 在
`cli.go:137`、`silentExit` 在 `cli.go:145`）；`silentExit` 用于「结果已输出，
只需退出码」的场景。

```go
// UsageError 表示调用方式有误（退出码 2，与「执行失败」区分开）。
type UsageError struct{ Msg string }
```

#### 顺序契约：用法校验必须在 `requireRepo` 之前

**这不是风格偏好，是可观测的退出码差异。** `requireRepo`
（`cli/cli.go:419`）在非仓库目录下返回的是**普通 `error`**，走 `cli.go:148`
那条路 → 退出码 **1**。若用法校验排在它后面，用户在仓库外敲错命令时拿到的是
「当前目录不是一个 SpecRune 项目」——**报的是环境，不是用法**，agent 会先
`cd` 再重试一轮（req:cli-contract#cli-discovery-contract：一次报错即可自我纠错）。

| 校验位置 | 非仓库目录 + 缺参数 | agent 的下一步 |
|---|---|---|
| `requireRepo` 之前 | `UsageError`，**退出码 2** | 改命令本身 |
| `requireRepo` 之后 | 普通 error，**退出码 1** | 先找对目录，再错一次 |

**签名**：命令体固定形态——解析 flags 后立刻跑完所有 `usagef` 分支，再调
`requireRepo`。`taskSetField`（`cli/task.go:1031`）与 `taskSetStatus`
（`cli/task.go:1111`）是两处正确范例；两者的注释都点明理由。

**测试要求**：断言点有三个，不能只挑一个——① 返回值 `errors.As` 到
`*UsageError`；② `App.Run` 退出码为 2；③ 用例在 **Cwd 无 `.specrune`** 的
`App` 上跑（`help_test.go:70` 的 `newHelpApp` 正是为此存在）。
`TestSetMetaUsageBeatsEnvironmentError`（`cli/task_canceled_test.go:258`）是范本：
表驱动**逐条列全**同族形态（缺引用 / 缺键 / 缺值 / `K=V` 键名）。

> **为什么必须逐条列全**：2026-10-05 实录。修复初版只把「缺引用」前移，
> `=` 键名与缺值两条仍留在 `requireRepo` 之后，而**守护它的测试只测了缺引用**
> ——于是在非仓库目录下报环境错误，全绿通过。同理，纯空白键名原本落到
> `trellis/ops.go` 兜底，退出码 1 而非 2，是逐条列举才暴露的。
>
> **规律**：一组同族校验漏改时，只测其中一条的测试**必然全绿**——漏改的正是
> 没被断言的那条。「测试绿」在这里不是证据，「每条形态各有一条断言」才是。

**Wrong vs Correct**：

```go
// 错：环境探测先行，用法错误被环境错误抢答，退出码 2 退化成 1
root, err := a.requireRepo(flags)
if err != nil {
    return err
}
if flags.arg(0) == "" {
    return usagef("用法: specrune task set-meta <任务> <键> <值>")
}

// 对：全部用法分支跑完再谈环境
if flags.arg(0) == "" {
    return usagef("用法: specrune task set-meta <任务> <键> <值>")
}
root, err := a.requireRepo(flags)
if err != nil {
    return err
}
```

> **范围**：这条纪律只约束**新增**的用法校验。`set-branch` / `set-scope` 的取值
> 校验仍在 `requireRepo` 之后（`cli/task.go:1078-1082` 已注明）——req:task-lifecycle#task-cancel-and-setmeta
> 只改 `set-meta` 的报错形态，不动它们的既有退出码语义。要改是另一次裁决。

#### 另一条退出码纪律：输出形态不改退出码

**凡有 `--json` 的命令，两侧（json / 文本）退出码必须相同。**「有问题 → 1」这条
house rule 与「结果走json 还是走人话」是**正交**的两件事；把它们绑在一起的后果是
「读退出码的那一侧拿到错的结论」——尤其在 CI 里，`--json` 会让闸门静默失效
（`context.go:271-272` 的注释就是这么写的）。

- **先例**：`specs --check`（`context.go:273-284`，两侧都算 `code` 再返 `silentExit`）
  与 `task validate`（2026-10-05 修，`core/internal/cli/task.go:984-997`，形状照前者）。
- **载荷与退出码同时正确**：只修其一会破另一半——只改退出码会让清单丢失，只改载荷
  会让闸门失效。`silentExit` 的定义（结果已输出、只需退出码）正是它能安全承担这件事
  的前提。
- **测试判据**：断言**退出码**，不是输出形态；同一份problem 集合下两侧比，而不是拿
  两个长得不一样的仓库互比。完整三态契约与逐格断言表见 req:cli-contract#task-validate-contract / req:cli-contract#exit-code-test-criteria。

> **为什么这条以前不在本文件里**：2026-10-05 之前 house rule 只散落在
> `cli-command-surface.md` 与需求规格里，「需求规格从未给 `task validate` 的退出码
> 编过号」让实现方各自拿捏，于是 json 侧漏了。教训与「把引用写进 spec 就没人再查」
> 同源——**一条跨命令的纪律，它的归属文件必须真的写着它**。

### 2. 哨兵错误——`errors.Is` 判定的包级变量

跨包需要判定的失败条件定义成哨兵错误，消息带包前缀、用中文说明原因：

```go
var ErrMessageTooLarge = errors.New("ipc: 消息超过大小上限")        // ipc/frame.go:24
var ErrCanceled        = errors.New("交互已取消")                   // ui/prompt.go:24
```

仅包内使用的错误用非导出形式：`mem/filter.go:42` 的 `errURI`、
`trellis/active.go:916` 的 `errNoSessionIdentity`、
`trellis/active.go:1039` 的 `ErrNoTaskRecord`（**导出但属 trellis 内部约定**，
不构成跨包 API）。按平台分文件时，不支持的平台返回明确的
「不支持」错误，**不静默成功**（~~platform 包的 openurl 分支走
`ErrNoBrowser` 同一路径~~ 例随 v0.4.0 platform 包删除，纪律不变；
`ErrNoBrowser` 同批退役，见下方退役注）。

> **2026-09-27 退役**：`ErrUnauthorized`（访问令牌，出自已删的 JSON-RPC 注册表文件）、
> `ErrNotInitialized`（运行时目录，出自已删的 platform 目录探测）——两者的对象
> （鉴权面、用户级目录）均已消失。
>
> **2026-09-29 复核**：`ErrUnsafeName`（`trellis/paths.go`）与
> `errAutostartUnsupported`（platform 包的自启动探测）在本文件上一版被列为
> 「继续有效 / 仍在用」，实测**两者在代码中都不存在**（`rg ErrUnsafeName
> core/internal` 零命中；platform 包已整包删除、其中没有 `autostart_*.go`）。
> **教训**：把一条引用写进 spec 之后，它就没人再查了——「继续有效」这种措辞
> 会被下一轮当成既成事实继续引用。**退役段与生效段必须可区分**，见下表。
>
> | 引用 | 状态 | 处置 |
> |------|------|------|
> | `ErrUnauthorized` / `ErrNotInitialized` | 文件已删 | 留在退役注，示范写法 |
> | `ErrUnsafeName` / `errAutostartUnsupported` | **从未复核，写错** | 移出正文；见上一条教训 |

### 3. 包装传播——`%w` 保留因果链

跨层传播一律 `fmt.Errorf("...: %w", err)`（`rg -o "%w" core/internal --no-filename
| Measure-Object -Line` 现有 **68** 处），加的上下文说明「在哪一步、对什么对象」，
不重复底层已说的原因。判定语义用 `errors.Is` / `errors.As`，禁止对错误文本做
字符串匹配。

> **2026-10-05 计数修正**：上一版写「现有 48 处」，实测 **68**。
> 这个数字只作规模参考（说明「跨层包装」是本仓的**主流写法**而非例外），
> 但它**不该被引用成硬指标**——它随每次重构漂移。写进 spec 的应该是命令，
> 不是当天的结果。

> `errors.AsType[E]`（go 1.26+）在 `cli/cli.go:145` 用于 `silentExit` 这类
> 私有类型判定。**它约束 `E error`**，`errors.As` 不约束——所以不能拿它去
> 匹配「非 error 接口」的 target，`go fix` 的 `errorsastype` 会给出编译不过的
> 建议（见 quality-guidelines.md「已知坏建议」）。

## 降级契约（注入路径硬约束） {#degradation-contract}

依据：req:architecture#injection-bridge-percall（终态）与 req:engineering#m0-prevalidation 的实测数据（超时语义仍成立，载体已变）。

- **超时必须真正取消 I/O，不能靠 `context` 竞速**：被放弃的 `Read` 仍会阻塞在系统
  调用上，**那个 goroutine 会一直挂着并占住一条管道**。载体是
  `*os.File.SetReadDeadline`（stdio 管道），不再是 `net.Conn.SetDeadline`。
  **超时即销毁并重起子进程，不在坏流上继续读。**
- **预算按方法分档，档位表只在 Go 侧**：`session.context` 800ms、其余 200ms
  （req:injection-chain#budget-tier-contract / req:architecture#bridge-budget-tiers）。**TS 侧不带 deadline 常数**——两个宿主共用同一座
  桥，预算只能有一个来源。扩展侧的 deadline 只是「等不到就降级」的兜底，不是决定
  成败的预算值。
- **子进程不可用 → 静默降级到微缓存**，无微缓存则跳过本轮注入。
  **绝不阻塞 Agent 的推理循环。**
  **⚠️ 微缓存上限必须分两侧写**（2026-10-05 修正）：pi 侧 `CACHE_LIMIT = 16`
  （`trellis/piplatform/extension.ts:1042` / `:1046-1053`）；OpenCode 侧
  `SUBAGENT_CACHE_LIMIT = 64` 且**刻意不做 LRU**——满了就删队首一条再照写
  （`trellis/ocplatform/plugin.ts:386` / `:389-392`，`:328` 注释明说
  「上限 64 条：只为防长会话无界增长，LRU 不做——逐轮覆盖同一 sessionID」）。
  **两侧都不是精确 LRU**：pi 的 `boundedSet` 命中即 `delete`+`set`，淘汰仍弹队首。
  req:architecture#bridge-no-cache 与本节上一版的「16 条 LRU」**只覆盖 pi 侧，且「LRU」用词不准**。
- **熔断**：连续 3 次 spawn 失败进入 30s 冷却，冷却期内不重试并显式告警。
- **上下文获取一次往返**：每个方法在**一个刚起的子进程**里完成「发一帧、读一帧」，
  随即终止该进程（req:architecture#injection-bridge-process-shape）。**进程形态以 req:architecture#bridge-no-cache 为准——per-call，不是常驻**：
  「每轮禁止创建进程 / 走已建立的常驻子进程」是 req:architecture#injection-bridge-process-shape 之前的写法，已被实测推翻
  （缓存 TTL 1s 而轮次间隔秒到分钟，永远命中不了）。每次多付的只有约 18ms 进程启动，
  换来「长命进程里的状态需要保持新鲜」这整类 bug 结构性消失（req:architecture#bridge-no-cache / req:architecture#bridge-no-resident-state）。
- **降级也要留日志**：微缓存回退、跳过注入、熔断进入冷却都留 debug 日志，不静默吞。

> **2026-09-27 退役**：「卡死 vs 已死」分治（`net.Error.Timeout()` vs `EOF` → 决定
> 降级本轮还是拉起进程）**不再需要**。父子同生共死下不存在「别人留下的、可能卡死的
> 全局进程」，只剩「我的子进程异常退出」一种信号，由宿主侧 `child.on('exit')` 与熔断
> 统一处理。**留下的教训**：长寿命全局进程需要「卡死/已死」分治，而这类复杂度本身就是
> 「为什么要有一个全局单例」的代价。

## 面向用户的错误消息 {#user-facing-messages}

- 消息用中文，直接说明原因与可操作动作。点名环境变量、文件路径等具体实体：
  ~~`client.go` 的 `测试态禁止拉起守护进程（SPECRUNE_NO_DAEMON_SPAWN）：测试二进制会递归执行测试套件`
  是范本。~~ **范本随守护进程删除而留档（2026-09-27）**——`client.go` 与
  `SPECRUNE_NO_DAEMON_SPAWN` 闸门一并退休，但**范本要示范的写法不变**：
  点名具体实体 + 说清后果，而不是「操作失败」。
- 探测类失败给含系统版本提示的可操作报错（~~`platform.AFUnixSupported()` 探针失败时~~），
  不静默降级、不透出裸 errno。**该探针随守护进程删除**（stdio 管道无平台能力差异，
  无可探测项）；**做法继续有效**——将来任何「按平台能力分支」的失败都要这样报。

## 本仓库犯过的错（防重犯） {#past-mistakes}

| 错误 | 教训 |
|------|------|
| 超长套接字路径直接 `Listen` | 报错是 `bind: invalid argument`，与长度毫无关联 → **凡是「按路径寻址的本地资源」都要预置长度断言与可操作报错**（实测见 req:engineering#m0-prevalidation）。**2026-09-27**：套接字已随守护进程删除，终态无按路径寻址的资源；但**教训继续有效**，别用裸 errno 说话 |
| 笼统「连不上就重启」思路 | 卡死会误触发拉起；两种失败可区分就分开处理（req:engineering#m0-prevalidation 实测）。**2026-09-27**：该分治随常驻进程退休，见上方退役注 |
| 测试二进制走 spawn 链路 | 递归拉起测试套件直至资源耗尽 → 当时的 `SPECRUNE_NO_DAEMON_SPAWN` 闸门；**闸门已随守护进程退休（2026-09-27），根治是父子同生共死**——注入链只拉起自己的子进程，递归拉起在结构上不可能 |
| 把「有告警」当成「没有产出」 | 决策回写的调用点写成 `if len(warns) > 0 { 只记告警 } else { 收集产物 }`——降级路径**成功写了文件、也发了告警**，于是产物被丢掉、文件永远留在工作区（2026-10-05）。**告警与产出是两个正交维度**：有告警只说明「不完整」，不说明「没有」。判据取产物的实际返回值，不取告警条数 |
| 把可观测的抽取关在 `else` 分支里 | 决策抽取一度只跑在「`task.json` 存在**且**读成功」的 `else` 里，而「task.json 坏掉/缺失的任务仍然应该被归档」是刻意支持的路径——这类任务于是**静默零留痕且零告警**，全哑。降级可观测（见上）约束的是**每一条**降级路径，不只是「有降级总会有告警」；把某条路径整个跳过，等于该路径不存在 |