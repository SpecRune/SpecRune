# 错误处理

> 覆盖错误类型分层、哨兵错误、降级契约与退出码。核心原则：**本地工具的故障绝不让
> 用户的 Agent 停在原地等**——一切故障转化为「降级」，且降级必须可观测。

---

## 错误分层 {#error-layering}

| 层 | 形态 | 退出码 | 构造 |
|---|---|---|---|
| 用法有误 | `*UsageError` | **2** | `usagef()`（`core/internal/cli/cli.go`） |
| 结果已输出 | `*silentExit` | `se.code` | `&silentExit{code}`（`core/internal/cli/task.go`） |
| 执行 / 环境失败 | 其他任意 `error` | **1** | 原样 return |

`Run` 用 `errors.AsType` 判定前两层。`silentExit` 的 `Error()` 只给占位串，
**永不被打印**——它的语义是「结果已经输出过，只需要一个退出码」。

**签名**：`func (a *App) Run(args []string) int`（`core/internal/cli/cli.go` 的 `App.Run`），全仓唯一的退出码
决策点。判定顺序见 req:backend/cli-command-surface#exit-code-table。

### 顺序契约：用法校验必须在 `requireRepo` 之前

**这不是风格偏好，是可观测的退出码差异。** `requireRepo`（`core/internal/cli/cli.go` 的 `App.repoRootFrom`）在非仓库
目录下返回**普通 `error`** → 退出码 1。若用法校验排在它后面，用户在仓库外敲错命令拿到
的是「当前目录不是一个 SpecRune 项目」——**报的是环境，不是用法**，agent 会先 `cd` 再
错一次（req:cli-contract#cli-discovery-contract）。

| 校验位置 | 非仓库目录 + 缺参数 | agent 的下一步 |
|---|---|---|
| `requireRepo` 之前 | `UsageError`，**退出码 2** | 改命令本身 |
| `requireRepo` 之后 | 普通 error，**退出码 1** | 先找对目录，再错一次 |

**签名**：命令体固定形态——解析 flags 后立刻跑完所有 `usagef` 分支，再调
`requireRepo`。`taskSetField`（`core/internal/cli/task.go` 的 `App.taskRename`）与 `taskSetStatus`
（`core/internal/cli/task.go`）是两处正确范例，注释都点明理由。

**测试要求**：断言点有三个，不能只挑一个——① 返回值 `errors.As` 到 `*UsageError`；
② `App.Run` 退出码为 2；③ 用例在 **Cwd 无 `.specrune`** 的 `App` 上跑
（`help_test.go` 的 `newHelpApp`）。`TestSetMetaUsageBeatsEnvironmentError` 是范本：
表驱动**逐条列全**同族形态（缺引用 / 缺键 / 缺值 / `K=V` 键名）。

> **为什么必须逐条列全**：一组同族校验漏改时，只测其中一条的测试**必然全绿**——漏改的
> 正是没被断言的那条。「测试绿」在这里不是证据，「每条形态各有一条断言」才是。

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

> **范围**：这条纪律只约束**新增**的用法校验。`set-branch` / `set-scope` 的取值校验
> 仍在 `requireRepo` 之后（`core/internal/cli/task.go` 的 `App.taskRename` 已注明），改它们要另一次裁决。

### 另一条：输出形态不改退出码

**凡有 `--json` 的命令，两侧退出码必须相同。** 完整契约见
req:task-validate-contract#house-rule-exit-code 与 req:task-validate-contract#task-validate-contract；
`specs --check`（`core/internal/cli/context.go` 的 `App.specsCheck`）与 `task validate`（`core/internal/cli/task.go` 的 `dashIfEmpty`）是范本。

- **载荷与退出码同时正确**：只改退出码会让清单丢失，只改载荷会让闸门失效。
  `silentExit` 的「零打印」正是它安全承担这件事的前提。
- **测试判据**：断言**退出码**，不是输出形态；同一份 problem 集合下两侧比，而不是拿
  两个长得不一样的仓库互比。

---

## 哨兵错误 {#sentinel-errors}

跨包需要判定的失败条件定义成哨兵错误，消息带包前缀、用中文说明原因：

```go
var ErrMessageTooLarge = errors.New("ipc: 消息超过大小上限")   // ipc/frame.go:24
var ErrCanceled        = errors.New("交互已取消")              // ui/prompt.go:24
```

仅包内使用的错误用非导出形式：`core/internal/mem/filter.go` 的 `errURI`、
`core/internal/specrune/active.go` 的 `errNoSessionIdentity`。`core/internal/specrune/active.go` 的 `ErrNoTaskRecord` 的
`ErrNoTaskRecord` **导出但属 specrune 内部约定**，不构成跨包 API。按平台分文件时，
不支持的平台返回明确的「不支持」错误，**不静默成功**。

**退役记录**（文件已删，不要再引用）：`ErrUnauthorized`（访问令牌，出自已删的
JSON-RPC 注册表）、`ErrNotInitialized`（运行时目录探测）、`ErrUnsafeName`
（`specrune/paths.go`，实测不存在）、`errAutostartUnsupported`（platform 包，已整包删除）。

---

## 包装传播 {#error-wrapping}

跨层传播一律 `fmt.Errorf("...: %w", err)`，加的上下文说明「在哪一步、对什么对象」，
不重复底层已说的原因。判定语义用 `errors.Is` / `errors.As`，**禁止对错误文本做字符串
匹配**。

> **不要写进 spec 的计数**：`%w` 的出现次数随每次重构漂移。写进 spec 的应该是命令，
> 不是当天的结果。

`errors.AsType[E]`（go 1.26+）在 `core/internal/cli/cli.go` 的 `App.Run` 用于 `silentExit` 这类私有类型判定。
**它约束 `E error`**，`errors.As` 不约束——不能拿它去匹配「非 error 接口」的 target（如
`internal/mem/sqlite.go` 的 `primaryCodeOf`）。1.27.3 起 `errorsastype` 会跳过这类目标；更低版本会
给出编译不过的建议，这也是门禁钉 1.27.3 的原因（req:backend/quality-guidelines#go-fix）。

---

## 降级契约（注入路径硬约束） {#degradation-contract}

依据：req:architecture#injection-bridge-percall 与 req:engineering#m0-prevalidation。

| 约束 | 形态 |
|---|---|
| **超时必须真正取消 I/O** | 载体是 `*os.File.SetReadDeadline`（stdio 管道）。超时即销毁子进程，**不在坏流上继续读** |
| **预算按方法分档，档位表只在 Go 侧** | `session.context` 800ms、其余 200ms（`core/internal/cli/hookserve.go` / `:122`）。**TS 侧不带 deadline 常数**——两个宿主共用同一座桥，预算只能有一个来源；扩展侧的 deadline 只是「等不到就降级」的兜底 |
| **子进程不可用 → 静默降级到微缓存** | 无微缓存则跳过本轮注入。**绝不阻塞 Agent 的推理循环** |
| **上下文获取一次往返** | 每个方法在一个**刚起的子进程**里完成「发一帧、读一帧」，随即终止（req:architecture#injection-bridge-process-shape）。每轮多付的只有约 18ms 进程启动 |
| **降级也要留日志** | 微缓存回退、跳过注入、熔断进入冷却都留 debug 日志，不静默吞 |

**微缓存上限必须分两侧写**（数字与锚点见 §7 微缓存与熔断）：
pi 侧 `CACHE_LIMIT = 16`、OpenCode 侧 `SUBAGENT_CACHE_LIMIT = 64` 且**刻意不做 LRU**。
req:architecture#bridge-no-cache 的「16 条 LRU」只覆盖 pi 侧，且「LRU」用词不准。

**熔断**：连续 3 次 spawn 失败进入 30s 冷却，冷却期内不重试并显式告警。

---

## 面向用户的错误消息 {#user-facing-messages}

- 消息用中文，直接说明原因与可操作动作。点名环境变量、文件路径等具体实体，说清后果，
  而不是「操作失败」。
- 探测类失败给含系统版本提示的可操作报错，不静默降级、不透出裸 errno。**做法**：任何
  「按平台能力分支」的失败都要这样报。

## 本仓库犯过的错（防重犯） {#past-mistakes}

| 错误 | 教训 |
|---|---|
| 超长套接字路径直接 `Listen` | 报错是 `bind: invalid argument`，与长度毫无关联 → **凡是「按路径寻址的本地资源」都要预置长度断言与可操作报错**。套接字已随守护进程删除，但教训继续有效：别用裸 errno 说话 |
| 笼统「连不上就重启」 | 卡死会误触发拉起；两种失败可区分就分开处理。该分治随常驻进程退休，见 req:architecture#bridge-degradation-contract |
| 测试二进制走 spawn 链路 | 递归拉起测试套件直至资源耗尽。根治是父子同生共死：注入链只拉起自己的子进程 |
| 把「有告警」当成「没有产出」 | `if len(warns) > 0 { 只记告警 } else { 收集产物 }`——降级路径**成功写了文件、也发了告警**，产物被丢掉、文件永远留在工作区。**告警与产出是两个正交维度**：有告警只说明「不完整」，不说明「没有」。判据取产物的实际返回值，不取告警条数 |
| 把可观测的降级关在 `else` 分支里 | 一条降级路径只跑在「`task.json` 存在**且**读成功」的 `else` 里，而「task.json 坏掉/缺失的任务也应被归档」是刻意支持的路径——这类任务于是静默零留痕且零告警。降级可观测约束的是**每一条**降级路径；把某条路径整个跳过，等于该路径不存在 |
