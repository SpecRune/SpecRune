# 注入桥协议（`internal/ipc` + `hook-serve`）

> 覆盖 stdio 帧协议（`ipc/frame.go`）、跨层 JSON DTO（`ipc/methods.go`）与 `cli/hookserve.go`
> 的帧循环、预算分档与 method 表。
> 不覆盖：注入块的内容构成与字节预算（req:core/injection-chain-impl#modes-and-blocks）、TS 侧适配器逻辑
> （两份镜像在 `core/internal/specrune/` 下，随宿主分发）、CLI 退出码（req:core/cli-command-surface#exit-code-table）。

---

## 为什么这份规范是 code-spec {#why-code-spec}

帧协议是**跨语言边界**：写帧的是 TS 扩展，读帧的是 Go 桥。两侧无共享类型、无编译期检查，一侧
改了 `Content-Length` 的大小写处理或上限，另一侧只在**宿主真机每轮对话**时炸——症状是「Agent
突然不注入规范了」，且没有栈、没有测试名可查。同理，method 表与 DTO 字段名是 CLI 侧与桥侧共享
的字段契约。

**数字按两侧分列**：上限、预算档位、缓存容量在 pi 与 OpenCode 上**取值不同**。把它们合成一句
「16 条 LRU」就是本文件要防的那类错误。

---

## 范围与触发 {#scope-and-triggers}

| 何时读本文 | 典型动作 |
|---|---|
| 改 `ipc/frame.go` 的分帧 | 加头字段、调整上限、改错误文案 |
| 改 `ipc/methods.go` 的 DTO | 加字段、改 json tag、改字段语义 |
| 改 `cli/hookserve.go` | 加 method、调预算档位、改错误处理分支 |
| 改注入链的超时/熔断数字 | 判断数字该落在 Go 侧还是 TS 侧 |
| 排查「注入没发生 / 注入内容不全」 | 先查预算档位，再查降级档位 |

---

## 签名 {#signatures}

```go
// ipc/frame.go
const headerSeparator = "\r\n\r\n"                     // :18
const MaxMessageSize = 64 << 20                        // :20   64 MiB
var ErrMessageTooLarge = errors.New("ipc: 消息超过大小上限") // :24

func WriteMessage(w io.Writer, payload []byte) error   // :27
func ReadMessage(r *bufio.Reader) ([]byte, error)      // :39

// ipc/methods.go —— 全部是数据形状，无行为
type SessionContextResult  struct{ ... }               // :14
type SessionRecordParams   struct{ ... }               // :32
func (p SessionRecordParams) Options() specrune.SessionRecordOptions // :55
type SessionRecordResult = specrune.SessionRecordResult  // :76  类型别名
type (
    SnapshotEntry = specrune.SnapshotEntry              // :83  类型别名
    DroppedEntry  = specrune.DroppedEntry               // :84  类型别名
)
type CompileResult     struct{ ... }                    // :88
type TaskSummary       struct{ ... }                    // :106
type TaskListResult    struct{ ... }                    // :138
type CurrentTaskResult struct{ ... }                    // :145
type ContextCompileOut struct{ ... }                    // :159
type WorkflowStateResult struct{ ... }                  // :170
type SpecEntry         struct{ ... }                    // :178
type SpecListResult    struct{ ... }                    // :200

// cli/hookserve.go
var  hookServeBudgets = map[string]time.Duration{"session.context": 800 * time.Millisecond} // :117
const hookServeDefaultBudget   = 200 * time.Millisecond  // :122
const hookServeStdioWriteBudget = 5 * time.Second       // :129

func (a *App) cmdHookServe(args []string) error         // :25
func (a *App) serveHookRequest(...) hookServeResult     // :153
func hookDispatch(method string, params json.RawMessage, resp *hookResponse) error // :189
```

---

## 帧协议 {#framing}

### 形态

```
Content-Length: <n>\r\n\r\n<payload>
```

**为什么不用换行分帧**（`core/internal/ipc/frame.go` 原文）：单次上下文注入块可达数十 KB，内容是 markdown +
代码块，**换行符在负载里必然出现**，换行分帧无法安全解析。

| 项 | 值 | 锚点 |
|---|---|---|
| 头体分隔符 | `\r\n\r\n` | `core/internal/ipc/frame.go` |
| 单条消息上限 | `64 << 20` = **64 MiB** | `core/internal/ipc/frame.go` |
| 写入 | 先写头，再写 payload | `core/internal/ipc/frame.go` |

### 读帧的四种头部错误

| 条件 | 返回 | 锚点 |
|---|---|---|
| 头行不含 `:` | `ipc: 无法解析头部行 %q` | `core/internal/ipc/frame.go` |
| `Content-Length` 值非整数或为负 | `ipc: Content-Length 非法 %q` | `core/internal/ipc/frame.go` |
| 整个头里没有 `Content-Length` | `ipc: 缺少 Content-Length 头` | `core/internal/ipc/frame.go` |
| 声明长度 > `MaxMessageSize` | `ErrMessageTooLarge` | `core/internal/ipc/frame.go` |

- **`Content-Length` 键大小写不敏感**：`strings.EqualFold`（`core/internal/ipc/frame.go` 的 `ReadMessage`）。写侧只发
  `Content-Length` 这一种形态，读侧的宽松是给对端留的余地。
- **纯 EOF 的判定是三元合取**：`errors.Is(err, io.EOF) && length < 0 && line == ""`（`core/internal/ipc/frame.go` 的 `ReadMessage`）。
  读到一半断流（`length >= 0`）返回真实 err 而**不是** `io.EOF`，否则半个消息会被当成「干净结束」。

---

## 三个流的归属 {#stream-ownership}

桥是**宿主 popen 出来的那个子进程**（`cmdHookServe`，`core/internal/cli/hookserve.go` 的 `App.cmdHookServe` 全程只用 `a.Stdin` 与
`a.Stdout`）。它**自己不 spawn 任何东西**。

| 流 | 归属 | 桥里的用途 |
|---|---|---|
| `App.Stdin` | 请求 | 帧序列输入，`bufio.NewReader(a.Stdin)` 缓冲 |
| `App.Stdout` | 响应 | 一问一答，**每帧后原样写出**，不带 banner、不带空行 |
| `App.Stderr` | **桥不写** | 宿主拿它排自己的错（req:guides/logging-guidelines#two-output-streams） |

**为什么 stderr 必须空**：桥往 stderr 写任何东西（进度、warning、panic 前缀）都会让宿主的日志
噪声掩盖真正的降级信号，而 `SPECRUNE_PLUGIN_DEBUG` 才是那条受控通道。**业务错误一律带内返回**
（写进 `hookResponse.Error` 字段），不进 stderr、不改退出码。

---

## 帧循环 {#frame-loop}

`cmdHookServe`（`core/internal/cli/hookserve.go` 的 `App.cmdHookServe`）。**多帧但一问一答**：读完一帧、派发、答一帧，然后回读 stdin
直到对端关闭。

| 条件 | 行为 | 锚点 |
|---|---|---|
| `a.Stdin == nil` | `fmt.Errorf("hook-serve 需要 stdin")` → 退出码 1 | `:36` |
| `ReadMessage` 出错（**含 EOF**） | `return nil` — 正常退出、码 0，**不区分 EOF 与不可恢复解帧错误** | `:44` |
| `json.Unmarshal` 失败 | `continue` — 没有 id 可回，只能丢帧 | `:48` |
| 超预算（`!derr.served`） | `return &silentExit{code: hookServeBudgetMissExitCode}`（**3**），**不写任何响应帧** | `:56` |
| 派发出错（`derr.err != nil`） | `resp.Error = err.Error()` 带内返回，**进程存活** | `:61` |
| `json.Marshal` 失败 | `continue` | `:65` |
| 写帧失败 | `return nil` | `:75` |

两条刻意的不对称，**不要顺手「修对称」**：

1. **EOF 与解帧错误同路**。桥是一问一答的短命进程：宿主关掉 stdin 就是「对话结束」，畸形输入
   导致的解帧失败在宿主侧同样是「这次调用没结果」。两种情况都走 `return nil` + 码 0，宿主靠
   **没收到响应帧**判定失败，不靠退出码。
2. **超预算不回错误帧，但用专用退出码说明原因**。此时算出的内容已经超了预算档，再写出去等于把超时成本原样付给宿主
   （req:architecture#bridge-budget-tiers）。**超预算直接退出，不重起**——宿主每次调用都是新
   进程，下一轮自然是另一个全新的桥。退出码 `3`（`hookServeBudgetMissExitCode`）是唯一回给宿主的
   信号：这不是故障，是按预算主动放弃，宿主**不得**据此计熔断。
   「超时只看有没有帧、不看退出码」的旧约定已废弃——它让「按预算放弃」与「安装坏了」
   在宿主侧长得一模一样，代价是每轮正常降级都往用户屏幕上诏一条磨断告警
   （req:architecture#bridge-degradation-contract）。
   注：stderr 的 `hook performance ... outcome=timeout` 采样行仍受 `SPECRUNE_PLUGIN_DEBUG` 控制，
   且必须**同步写**：超预算那次进程立刻退出，异步队列里的行来不及落盘。

### 预算判定是事后测耗时

`serveHookRequest`（`core/internal/cli/hookserve.go` 的 `App.serveHookRequest`）：派发**同步跑完**，再比较 `time.Since(start)` 与
`hookServeBudget(req.Method)`。**刻意不做 `context` 竞速 + 假装取消**——被放弃的读仍会挂在系统
调用上、占住管道，真正的 I/O 取消由进程退出完成
（req:architecture#bridge-budget-tiers、req:injection-chain#injection-pipeline-hard-constraints）。

| 常量 | 值 | 适用 |
|---|---|---|
| `hookServeBudgets["session.context"]` | **800ms** | 唯一进表的 method |
| `hookServeDefaultBudget` | **200ms** | 表外的 method，**`workflow.state` 走这一档** |
| `hookServeStdioWriteBudget` | **5s** | 写**一帧响应**，与按方法分档无关 |
| `hookServeBudgetMissExitCode` | **3** | 超预算主动退出时的进程退出码（0/1/2 已占用） |

`session.context` 给 800ms 的依据：要跑 `BuildSessionContext`（git status / for-each-ref / log），
净成本约 320ms（git 采集按仓库并发后；单仓串行时代 372ms）；其余方法是纯读盘，短到「桥卡住」不会拖慢调用。

### 写 deadline 在 Windows 上大概率无效

`setStdioWriteDeadline`（`core/internal/cli/hookserve.go`）做类型断言，失败**静默忽略**。从父进程继承的
`os.Stdout` 不是 pollable fd，`SetWriteDeadline` 对它不生效。**正确性没有押在它生效上**：兜底是
`WriteMessage` 的返回值 + 宿主侧 `BRIDGE_FALLBACK_MS`。

---

## method 表 {#method-table}

`hookDispatch`（`core/internal/cli/hookserve.go`）**只有 2 个 method**。

| method | 入参 | 返回字段 | 硬编码空值 | 锚点 |
|---|---|---|---|---|
| `session.context` | `repoRoot` / `mode` / `contextKey` | `Text` `Stable` `Volatile` `Status` | `step=""`、`wantJSON=false` | `:192` / `:203` |
| `workflow.state` | `repoRoot` / `contextKey` / `prompt` / `role`（可选，req:injection-runtime#workflow-state-decision） | `Block` `Skipped` `Status` | `platform=""` | `:211` / `:223` |
| 其它 | — | — | `fmt.Errorf("未知的 hook 方法 %q")`，**带内返回、进程存活** | `:229` |

所有响应的公共字段是 `ID` 与 `Protocol`（含错误帧）：`ID` 是宿主配对的依据，
`Protocol` 是契约版本（`specrune.ProtocolVersion`，当前 `1`），插件的兼容判定只读它，
不读产品版本（req:guides/agent-plugin-contract#protocol-version-policy）。下表的「返回字段」
只列方法专属字段；`hookResponse` 其余字段**都带 `omitempty`**，按 method 互斥使用。

### 刻意不走 JSON-RPC

`core/internal/ipc/methods.go` 记载方法名表已随守护进程删除退役，**保留的只有数据形状**。桥侧同样**没有**
`jsonrpc` 字段、没有访问令牌、没有监听端口。两个方法都是纯读盘，进程内实现让注入链在没有守护
进程的前提下依然完整工作。

### DTO 是类型别名，不是复制

`SnapshotEntry` / `DroppedEntry` / `SessionRecordResult` 是**指向 `specrune` 的类型别名**
（`core/internal/ipc/methods.go` 的 `SessionRecordResult`、`:82-85`），不是字段相同的两份 struct。两份定义漂移会让「看板显示的」与
「落盘的」对不上。**加字段只改 `specrune` 一处。**

`SessionRecordParams` 是**反向的一例**：它是入参 DTO（`specrune` 侧是 `SessionRecordOptions`），
因此不能是别名，两侧字段名靠 `Options()` 的逐行转写保持一致。`Platform` 是这条转写链的活标本：

- **它的值必须来自 CLI 边界的解析结果**（`ResolveSessionFor` 内建 contextKey 前缀兜底），数据层
  **不得**无条件 `DetectPlatform()` 覆盖；
- `DetectPlatform()` 只认 `SPECRUNE_PLATFORM` / `*_PROJECT_DIR` / 可执行文件路径，
  OpenCode 的 bash 里三者皆无 →
  无条件重算会让逐条记录的 `platform` 恒空且**零报错**。

**判据**：入参 DTO 里凡是调用方已经算出来的值，就只做搬运。数据层的重算不是「兜底」，是
「丢弃」——它丢的是一个已经确定的答案。

---

## 微缓存与熔断数字在 TS 侧，不在 Go 侧 {#cache-breaker-numbers}

**Go 侧没有任何缓存。** per-call 之后进程内没有跨调用状态，进程内缓存恒为空，也就没有任何东西
会陈旧（req:architecture#bridge-no-cache）。`hookDispatch` 直调进程内实现。

数字全在 TS 侧，两份镜像：`plugins/pi/src/extension.ts` ↔
`.pi/extensions/specrune/index.ts`；`plugins/opencode/src/plugin.ts` ↔
`.opencode/plugins/specrune.ts`。

| 数字 | 值 | pi | OpenCode |
|---|---|---|---|
| `BRIDGE_FALLBACK_MS`（宿主兜底，**不是**预算） | 1500ms | `extension.ts` 的 `BRIDGE_FALLBACK_MS` | `plugin.ts` 的 `BRIDGE_FALLBACK_MS` |
| `MAX_SPAWN_FAILURES`（熔断阈值） | 3 | `extension.ts` 的 `MAX_SPAWN_FAILURES` | `plugin.ts` 的 `MAX_SPAWN_FAILURES` |
| `RETRY_COOLDOWN_MS`（冷却） | 30000ms | `extension.ts` 的 `RETRY_COOLDOWN_MS` | `plugin.ts` 的 `RETRY_COOLDOWN_MS` |
| 有界微缓存容量 | **16** vs **64** | `CACHE_LIMIT`，管 `stableCache` / `lastTurn` 两张上下文文本表 | `SUBAGENT_CACHE_LIMIT`，管 `subagentCache`（会话 → 是否子代理）；两侧的上限管的不是同一类表 |
| 淘汰策略 | — | `boundedSet` 命中先 `delete` 再 `set`，超限弹**队首**（Map 插入序），**命中项不重排**——名义 LRU、实为 FIFO | `cacheSubagentFlag` 满了就删**队首一条**然后照写，不重排命中项。`SUBAGENT_CACHE_LIMIT` 处没有注释，代码就是口径；同文件 `LAST_PROMPT_LIMIT = 64` 处才有「上限 64 条只为防长会话无界增长」那句，它说的是 `lastPrompt`，不是 `subagentCache` |

> **口径冲突（必须分两侧写）**：req:architecture#bridge-no-cache 的「16 条 LRU」**只对 pi 侧
> 成立**，且**连 pi 侧也不是精确 LRU**。OpenCode 侧上限是 **64** 且**刻意不做 LRU**。

**Go 侧唯一的 deadline 常数**是 `hookServeStdioWriteBudget`（5s）与 `hookServeBudgets`。**预算只有
一个来源**（Go 侧）；TS 侧的 `BRIDGE_FALLBACK_MS` 是「等不到就降级」的兜底，**不是**决定成败的
预算值。

### 熔断计数的三条行为契约 {#breaker-contracts}

熔断体是 `HookBridge` 的私有成员（pi `extension.ts` 与 oc `plugin.ts` 的 `HookBridge.failures` / `HookBridge.cooldownUntil`），**Go 侧没有任何
代码能观测它**——它是纯 TS 内部状态。正确性只能靠两侧各自的实现加**跨侧行为测试**保证：

| 契约 | 语义 | 为什么它是行为而不是实现细节 |
|---|---|---|
| **超时计入熔断** | 预算到期（`BRIDGE_FALLBACK_MS`）走 `noteFailure()` | 这段预算防的正是「桥起来了但不回话」（卡死、死锁、git 挂起）。只计 spawn 失败的话这类卡死**每轮重试、永不冷却**。pi / oc 的 `HookBridge` 均如此 |
| **成功后清零** | 一次成功往返走 `noteSuccess()` 把 `failures` 归零 | 熔断判的是「**连续**失败」。不清零则长会话里偶发超时攒满三次就把健康桥打进冷却，而告警写着「连续 3 次」——与事实相反。pi / oc 的 `HookBridge.noteSuccess` |
| **告警覆盖两类故障** | 文案必须同时涵盖「启动失败」与「超时未回」 | 冷却是用户可感知的行为改变，排障第一步就是读这条告警；只写「无法启动」时超时熔断会打出一条与真实故障相反的日志。pi `extension.ts`、oc `plugin.ts` 的 `HookBridge.noteFailure` |

**这正是「不做结构合并」的兜底**：两侧桥接层仍有可观的重复（合并需改资产布局，成本高于收益），
重复的代价是「以后改要动两处」；`core/internal/cli/bridge_parity_e2e_test.go` 对**两侧跑同一批
场景、同一套断言**，保证那个代价**不会退化成行为错误**——任一侧少接一行，对应断言立刻红在那一侧。
测试跑在 Windows 与 POSIX 上（假桥写成无扩展名 CommonJS 文件，靠 `SPECRUNE_BIN=<node>` 驱动，
不依赖 POSIX shell）。

---

## 校验与错误矩阵 {#validation-error-matrix}

| 层 | 条件 | 结果 | 谁负责发现 |
|---|---|---|---|
| `ReadMessage` | 头行无 `:` | err `ipc: 无法解析头部行` | 调用方（桥统一 `return nil`） |
| `ReadMessage` | 长度非法 | err `ipc: Content-Length 非法` | 同上 |
| `ReadMessage` | 缺 `Content-Length` | err `ipc: 缺少 Content-Length 头` | 同上 |
| `ReadMessage` | 长度 > 64MiB | `ErrMessageTooLarge` | 同上 |
| `hookserve` | stdin 为 nil | err → 退出码 1 | 宿主看到进程立刻死 |
| `hookserve` | 载荷不是 JSON | 丢帧，继续读 | 宿主等超时 |
| `hookserve` | 未知 method | 带内 `Error` 字段，进程存活 | 宿主读 `error` 字段 |
| `hookserve` | 派发耗时 > 档位 | 静默退出，不写帧 | 宿主 `BRIDGE_FALLBACK_MS` |
| `hookserve` | 写帧失败 | `return nil` | 宿主超时 |
| TS 侧 | 连续 3 次**没能应答**（启动失败**或超时未回**） | 进入 30s 冷却 + **不经 `debug()` 的 stderr 告警** | 用户直接看见 |

---

## 正例 / 基例 / 反例 {#examples}

**正例**——加一个 method 时，四处同批改：

```go
case "new.method":
    var p struct{ RepoRoot string `json:"repoRoot"` }
    if err := json.Unmarshal(blankJSON(params), &p); err != nil {
        return err   // 带内返回，进程存活
    }
    // ...填 resp.Xxx
```

同时加：方法专属的 `hookResponse` 字段（带 `omitempty`；`ID` / `Protocol` 是公共字段）、
预算档位决策（进不进 `hookServeBudgets`）、两侧 TS 的 method 分支。

**基例**——纯 JSON 无法解出的载荷**丢帧而不是回错帧**：

```go
// 基例：没有 id，配对不了，只能丢
var req hookRequest
if jerr := json.Unmarshal(payload, &req); jerr != nil {
    continue   // hookserve.go:48
}
```

**反例**——超预算时仍把响应写出去：

```go
// 错：算完就写，超预算的成本原样付给宿主，正是 req:architecture#bridge-budget-tiers 要防的
resp := build(ctx)
out, _ := json.Marshal(resp)
_ = ipc.WriteMessage(a.Stdout, out)

// 对：超预算直接退出，宿主下一轮拉起一个全新进程
if !derr.served {
    return nil   // hookserve.go:56
}
```

**反例**——用换行分帧：

```text
错：ReadString('\n') 逐行拼负载 —— 注入块是 markdown + 代码块，正文里必然有换行，
    分帧会在负载中间截断，且截断点看起来完全合法（仍是 UTF-8、仍是完整行）。
对：Content-Length 显式声明长度（ipc/frame.go:27）
```

---

## 必测项与断言点 {#test-assertions}

| 测试 | 断言点 | 文件 |
|---|---|---|
| 帧往返 | 任意字节负载（含 `\r\n\r\n` 与非 UTF-8）写读一致 | `cli/hookserve_test.go` |
| 头键大小写 | `content-length` / `CONTENT-LENGTH` 与标准形态等价 | `cli/hookserve_test.go` |
| 长度上限 | 声明 > `MaxMessageSize` 时命中 `ErrMessageTooLarge`，**不分配 payload** | `cli/hookserve_test.go` |
| 干净 EOF | `io.EOF` 且未读到头 → 返回 `io.EOF`（不是假成功） | `cli/hookserve_test.go` |
| 半帧断流 | 已读到长度再断流 → 返回真实 err，**不返回 `io.EOF`** | `cli/hookserve_test.go` |
| 超预算 | 桥**不写任何响应帧**就退出（断言 stdout 为空） | `cli/hookserve_test.go` |
| 未知 method | 响应帧带 `error` 字段，**且进程仍能答下一帧** | `cli/hookserve_test.go` |
| 协议版本 | 成功帧与错误帧都带 `protocol`，值等于 `specrune.ProtocolVersion` | `cli/hookserve_test.go` |
| 载荷畸形 | 进程存活并继续读下一帧 | `cli/hookserve_test.go` |
| 两侧行为对齐 | 同一批场景、同一套断言跑 pi 与 OpenCode | `cli/bridge_parity_e2e_test.go` |
| `ContextCompileOut` | 四个键**恒在**（消费方不需判缺） | `internal/specrune` 侧测试 |

> `ContextCompileOut` 的四个键恒在是**显式契约**（`core/internal/ipc/methods.go` 的 `CurrentTaskResult` 原文：「结构固定，扩展时
> 新增键……**消费方不需要判缺**」）。加字段时不要给这四个键加 `omitempty`。

---

## Wrong vs Correct：DTO 别名 vs 复制 {#dto-alias-vs-copy}

```go
// 错：复制一份「字段看起来一样」的 DTO —— 两份定义必然漂移
type SnapshotEntry struct {
    File   string `json:"file"`
    Reason string `json:"reason"`
}

// 对：类型别名，两侧消费者拿到同一个类型
type (
    SnapshotEntry = specrune.SnapshotEntry   // methods.go:83
    DroppedEntry  = specrune.DroppedEntry    // methods.go:84
)
```

**判据**：凡是「桥与 CLI 都要看」的数据形状，都必须是别名。凡是「只属于一侧传输格式」的，才在
本文件定义独立 struct。**开关与选项同样算数据形状**：CLI 解析出的一次布尔值经桥转发时，中间层
另立一份同名参数结构并只赋其中几个字段，用户「开了却无效」，两侧都不报错——复制的是接口，丢的
是取值。

---

## 退役留档 {#retirement-notes}

| 物 | 状态 | 出处 |
|---|---|---|
| JSON-RPC 方法注册与编解码 | **文件已删**（守护进程删除，req:architecture#injection-bridge-process-shape） | `core/internal/ipc/methods.go` 注释留档 |
| `ErrUnauthorized`（访问令牌） | **文件已删** | req:core/error-handling#sentinel-errors 退役注 |
| `RepoStatus` DTO | **随 console 包删除**（v0.4.0） | `core/internal/ipc/methods.go` |
| HTTP `/api/*` 契约 | **已删除**（fork 改 Rust 直读磁盘） | req:core/disk-format#directory-layout 抬头 |

**留下的纪律**：退役物**留在留档段**，并在 `core/internal/ipc/methods.go` 明确写「方法名表已退役，**保留
的只有数据形状**」——否则下一个人会照着留档把 JSON-RPC 注册表重建回来。
