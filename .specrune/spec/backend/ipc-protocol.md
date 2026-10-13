# 注入桥协议（`internal/ipc` + `hook-serve`）

> 覆盖 stdio 帧协议（`ipc/frame.go`）、跨层 JSON DTO（`ipc/methods.go`）与
> `cli/hookserve.go` 的帧循环、预算分档与 method 表。
> 不覆盖：注入块的内容构成与字节预算（见 [injection-chain.md](./injection-chain.md)）、
> TS 侧适配器逻辑（两份镜像在 `core/internal/trellis/` 下，随宿主分发）。
> **本文描述现状，不是愿望清单。** 数字一律带 `文件:行号`，改动协议前先改本文件。

---

## 为什么这份规范是 code-spec {#why-code-spec}

帧协议是**跨语言边界**：写帧的是 TS 扩展，读帧的是 Go 桥。两侧无共享类型、无编译期
检查，一侧改了 `Content-Length` 的大小写处理或上限，另一侧只在**宿主真机每轮对话**
时炸——症状是「Agent 突然不注入规范了」，且没有栈、没有测试名可查。同理，
method 表与 DTO 字段名是 CLI 侧与桥侧共享的字段契约。

本文所有数字（上限、预算档位、缓存容量）**按两侧分列**，因为它们在 pi 与 OpenCode
两个宿主上**取值不同**。把它们合成一句「16 条 LRU」就是本文件要防的那类错误。

---

## 1. 范围与触发 {#scope-and-triggers}

| 何时读本文 | 典型动作 |
|---|---|
| 改 `ipc/frame.go` 的分帧 | 加头字段、调整上限、改错误文案 |
| 改 `ipc/methods.go` 的 DTO | 加字段、改 json tag、改字段语义 |
| 改 `cli/hookserve.go` | 加 method、调预算档位、改错误处理分支 |
| 改注入链的超时/熔断数字 | 判断数字该落在 Go 侧还是 TS 侧 |
| 排查「注入没发生 / 注入内容不全」 | 先查预算档位，再查降级档位 |

**边界外**：CLI 命令退出码（见 [cli-command-surface.md](./cli-command-surface.md)）。

---

## 2. 签名 {#signatures}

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
func (p SessionRecordParams) Options() trellis.SessionRecordOptions // :55
type SessionRecordResult = trellis.SessionRecordResult  // :76  类型别名
type (
    SnapshotEntry = trellis.SnapshotEntry              // :83  类型别名
    DroppedEntry  = trellis.DroppedEntry               // :84  类型别名
)
type CompileResult     struct{ ... }                    // :88
type TaskSummary       struct{ ... }                    // :106
type TaskListResult    struct{ ... }                    // :138
type CurrentTaskResult struct{ ... }                    // :145
type ContextCompileOut struct{ ... }                    // :159
type WorkflowStateResult struct{ ... }                  // :170
type SpecEntry         struct{ ... }                    // :178
type SpecListResult    struct{ ... }                    // :197

// cli/hookserve.go
var  hookServeBudgets = map[string]time.Duration{"session.context": 800 * time.Millisecond} // :79
const hookServeDefaultBudget   = 200 * time.Millisecond  // :84
const hookServeStdioWriteBudget = 5 * time.Second       // :91

func (a *App) cmdHookServe(args []string) error         // :25
func hookDispatch(method string, params json.RawMessage, resp *hookResponse) error // :152
```

---

## 3. 契约：帧协议 {#framing}

### 形态

```
Content-Length: <n>\r\n\r\n<payload>
```

**为什么不用换行分帧**（`frame.go:12-15` 原文）：单次上下文注入块可达数十 KB，
内容是 markdown + 代码块，**换行符在负载里必然出现**，换行分帧无法安全解析。

| 项 | 值 | 锚点 |
|---|---|---|
| 头体分隔符 | `\r\n\r\n` | `frame.go:18` |
| 单条消息上限 | `64 << 20` = **64 MiB** | `frame.go:20` |
| 写入 | 先 `io.WriteString` 写头，再 `w.Write(payload)` | `frame.go:28-33` |

### 读帧的三种头部错误

| 条件 | 返回 | 锚点 |
|---|---|---|
| 头行不含 `:` | `ipc: 无法解析头部行 %q` | `frame.go:56` |
| `Content-Length` 值非整数或为负 | `ipc: Content-Length 非法 %q` | `frame.go:61` |
| 整个头里没有 `Content-Length` | `ipc: 缺少 Content-Length 头` | `frame.go:67` |
| 声明长度 > `MaxMessageSize` | `ErrMessageTooLarge` | `frame.go:69-70` |

- **`Content-Length` 键大小写不敏感**：`strings.EqualFold`（`frame.go:58`）。
  写侧只发 `Content-Length` 这一种形态，读侧的宽松是给对端留的余地。
- **纯 EOF 的判定是三元合取**：`errors.Is(err, io.EOF) && length < 0 && line == ""`
  （`frame.go:44-46`）。读到一半断流（`length >= 0`）返回真实 err 而**不是** `io.EOF`，
  否则半个消息会被当成「干净结束」。

---

## 4. 契约：三个流的归属 {#stream-ownership}

桥是**宿主 popen 出来的那个子进程**（`cli/hookserve.go:25-70` 全程只用
`a.Stdin` 与 `a.Stdout`）。它**自己不 spawn 任何东西**。

| 流 | 归属 | 桥里的用途 |
|---|---|---|
| `App.Stdin` | 请求 | 帧序列输入，`bufio.NewReader(a.Stdin)` 缓冲 |
| `App.Stdout` | 响应 | 一问一答，**每帧后原样写出**，不带 banner、不带空行 |
| `App.Stderr` | **桥不写** | 宿主拿它排自己的错（见 `logging-guidelines.md`） |

**为什么 stderr 必须空**：宿主按行读 stdout 的响应帧。桥往 stderr 写任何东西
（进度、warning、panic 前缀）都会让宿主的日志噪声掩盖真正的降级信号，而
`SPECRUNE_PLUGIN_DEBUG` 才是那条受控通道。**业务错误一律带内返回**（写进
`hookResponse.Error` 字段），不进 stderr、不改退出码。

---

## 5. 契约：帧循环 {#frame-loop}

`cli/hookserve.go:25-70`。**多帧但一问一答**：读完一帧、派发、答一帧，然后
回读 stdin 直到对端关闭。

| 条件 | 行为 | 锚点 |
|---|---|---|
| `a.Stdin == nil` | `fmt.Errorf("hook-serve 需要 stdin")` → 退出码 1 | `:26-28` |
| `ReadMessage` 出错（**含 EOF**） | `return nil` — 正常退出、码 0，**不区分 EOF 与不可恢复解帧错误** | `:34-36` |
| `json.Unmarshal` 失败 | `continue` — 没有 id 可回，只能丢帧 | `:38-41` |
| 超预算（`!derr.served`） | `return nil`，**不写任何响应帧** | `:46-50` |
| 派发出错（`derr.err != nil`） | `resp.Error = err.Error()` 带内返回，**进程存活** | `:51-53` |
| `json.Marshal` 失败 | `continue` | `:55-57` |
| 写帧失败 | `return nil` | `:66-68` |

两条刻意的不对称，**不要顺手「修对称」**：

1. **EOF 与解帧错误同路**（`:34-36`）。桥是一问一答的短命进程：宿主关掉 stdin
   就是「对话结束」，畸形输入导致的解帧失败在宿主侧同样是「这次调用没结果」。
   两种情况都走 `return nil` + 码 0，宿主靠**没收到响应帧**判定超时，不靠退出码。
2. **超预算不回错误帧**（`:46-50`）。此时算出的内容已经超了预算档，再序列化写出去
   等于把超时成本原样付给宿主（正是 req:architecture#bridge-budget-tiers 要防的事）。**超预算直接退出，不重起**
   ——宿主每次调用都是新进程，不存在「重起」，下一轮自然是另一个全新的桥。

### 预算判定是事后测耗时

`serveHookRequest`（`:115-126`）：派发**同步跑完**，再比较 `time.Since(start)`
与 `hookServeBudget(req.Method)`。**刻意不做 `context` 竞速 + 假装取消**
（`:113-114`）——被放弃的读仍会挂在系统调用上、占住管道，真正的 I/O 取消由
进程退出完成（req:architecture#bridge-budget-tiers / req:injection-chain#injection-pipeline-hard-constraints）。

| 常量 | 值 | 适用 | 锚点 |
|---|---|---|---|
| `hookServeBudgets["session.context"]` | **800ms** | 唯一进表的 method | `:79-81` |
| `hookServeDefaultBudget` | **200ms** | 表外的 method，**`workflow.state` 走这一档** | `:84` |
| `hookServeStdioWriteBudget` | **5s** | 写**一帧响应**，与按方法分档无关 | `:91` |

`session.context` 给 800ms 的依据：实测净成本 **372ms**，原定的 200ms
**从写下那天起就没成立过**（`:76-78` 注释）。

### 写 deadline 在 Windows 上大概率无效

`setStdioWriteDeadline`（`:221-225`）做类型断言，失败**静默忽略**
（`_ = d.SetWriteDeadline(at)`）。从父进程继承的 `os.Stdout` 不是 pollable fd，
`SetWriteDeadline` 对它不生效（`:206-213` 注释）。**正确性没有押在它生效上**：
兜底是 `WriteMessage` 的返回值 + 宿主侧 `BRIDGE_FALLBACK_MS`。

---

## 6. 契约：method 表 {#method-table}

`hookDispatch`（`:152-196`）**只有 2 个 method**。

| method | 入参 | 返回字段 | 硬编码空值 | 锚点 |
|---|---|---|---|---|
| `session.context` | `repoRoot` / `mode` / `contextKey` | `Text` `Stable` `Volatile` `Status` | `step=""`、`wantJSON=false` | `:154` / `:166` |
| `workflow.state` | `repoRoot` / `contextKey` / `prompt` / `role`（可选，req:injection-runtime#workflow-state-decision） | `Block` `Skipped` `Status` | `platform=""` | `:173` / `:186` |
| 其它 | — | — | `fmt.Errorf("未知的 hook 方法 %q")`，**带内返回、进程存活** | `:193` |

`hookResponse`（`:136-145`）字段**全部带 `omitempty`**，按 method 互斥使用。
`ID` 是唯一恒在字段——它是宿主配对的依据。

### 刻意不走守护进程 JSON-RPC

`ipc/methods.go:5-11` 记载方法名表已随守护进程删除退役，**保留的只有数据形状**。
桥侧同样**没有** `jsonrpc` 字段、没有访问令牌、没有监听端口
（`hookserve.go:147-151`）。两个方法都是纯读盘，进程内实现让注入链在守护进程
缺席时依然完整工作。

### DTO 是类型别名，不是复制

`SnapshotEntry` / `DroppedEntry` / `SessionRecordResult` 是**指向 `trellis` 的
类型别名**（`methods.go:76`、`:82-85`），不是字段相同的两份 struct。
两份定义漂移会让「看板显示的」与「落盘的」对不上——两侧消费者看到的必须是
同一个类型。**加字段只改 `trellis` 一处。**

`SessionRecordParams` 是**反向的一例**：它是入参 DTO（`trellis` 侧是
`SessionRecordOptions`），因此不能是别名，两侧字段名靠 `Options()` 的逐行
转写保持一致。`Platform`（2026-10-13 加）是这条转写链的活标本——

- **它的值必须来自 CLI 边界的解析结果**（`ResolveSessionFor` 内建 contextKey
  前缀兜底），数据层**不得**无条件 `DetectPlatform()` 覆盖；
- 曾经的写法正是无条件重算，而 `DetectPlatform()` 只认
  `SPECRUNE_PLATFORM` / `TRELLIS_PLATFORM` / `*_PROJECT_DIR` / 可执行文件路径，
  OpenCode 的 bash 里四者皆无 → 逐条记录 `platform` 恒空且**零报错**。

判据：**入参 DTO 里凡是调用方已经算出来的值，就只做搬运**。数据层的重算不是
「兜底」，是「丢弃」——它丢的是一个已经确定的答案。

---

## 7. 契约：微缓存与熔断数字**在 TS 侧，不在 Go 侧** {#cache-breaker-numbers}

**Go 侧没有任何缓存。** per-call 之后进程内没有跨调用状态，进程内缓存恒为空，
也就没有任何东西会陈旧（req:architecture#bridge-no-cache）。`hookDispatch` 直调 CLI 侧直调实现
（`hookserve.go:163-165`）。

数字全在 TS 侧，两份镜像：`core/internal/trellis/piplatform/extension.ts` ↔
`.pi/extensions/specrune/index.ts`；`core/internal/trellis/ocplatform/plugin.ts` ↔
`.opencode/plugins/specrune.ts`。

| 数字 | 值 | pi（`extension.ts`） | OpenCode（`plugin.ts`） |
|---|---|---|---|
| `BRIDGE_FALLBACK_MS`（宿主兜底，**不是**预算） | 1500ms | `:60` | `:112` |
| `MAX_SPAWN_FAILURES`（熔断阈值） | 3 | `:118` | `:48` |
| `RETRY_COOLDOWN_MS`（冷却） | 30000ms | `:119` | `:49` |
| 有界微缓存容量 | **16** | `CACHE_LIMIT` `:1065` | **64** `SUBAGENT_CACHE_LIMIT` `:386` |
| 微缓存淘汰策略 | — | `boundedSet` 命中先 `delete` 再 `set`，超限弹**队首**（Map 插入序），**命中项不重排** —— 名义 LRU、实为 FIFO（`:1069-1077`） | `cacheSubagentFlag` 满了就删**队首一条**然后照写（`:389-392`），不重排命中项。`:328` 注释原话：「上限 64 条：只为防长会话无界增长，**LRU 不做**——逐轮覆盖同一 sessionID，实际占用是『活跃会话数』量级」 |

> **⚠️ 口径冲突（必须分两侧写）**：req:architecture#bridge-no-cache 与 `error-handling.md` 里
> 「16 条 LRU」的说法**只对 pi 侧成立**，且**连 pi 侧也不是精确 LRU**——
> `boundedSet` 命中时先 `delete` 后 `set`，等价于「最近写入的在队尾」，
> 淘汰仍弹队首。OpenCode 侧上限是 **64** 且**刻意不做 LRU**
> （`plugin.ts:328`）。写「16 条 LRU」而不分侧，等于给 OpenCode 用户记了一个
> 不存在的上限；写「精确 LRU」则连 pi 侧也不准确。

**Go 侧唯一的 deadline 常数**是 `hookServeStdioWriteBudget`（5s）与
`hookServeBudgets`。**预算只有一个来源**（Go 侧）；TS 侧的
`BRIDGE_FALLBACK_MS` 是「等不到就降级」的兜底，**不是**决定成败的预算值。

### 熔断计数的三条行为契约（两侧已由测试钉住）

熔断体是 `HookBridge` 的私有成员（pi `:173-174` / oc `:127-128`），**Go 侧
没有任何代码能观测它**——它是纯 TS 内部状态。所以它的正确性只能靠两侧各自的
实现加**跨侧行为测试**保证。三条契约：

| 契约 | 语义 | 为什么它是行为而不是实现细节 |
|---|---|---|
| **超时计入熔断** | 预算到期（`BRIDGE_FALLBACK_MS`）走 `noteFailure()` | 这段预算防的正是「桥起来了但不回话」（卡死、死锁、git 挂起）。只计 spawn 失败的话这类卡死**每轮重试、永不冷却**，症状恰好是熔断当初要消灭的「注入时灵时不灵且零报错」。pi `:226-229`、oc `:188-191` |
| **成功后清零** | 一次成功往返走 `noteSuccess()` 把 `failures` 归零 | 熔断判的是「**连续**失败」。超时是瞬时故障，不清零则长会话里偶发超时攒满三次就把健康桥打进冷却，而告警写着「连续 3 次」——与事实相反。pi `:256` / `:315-317`、oc `:218` / `:276-278` |
| **告警覆盖两类故障** | 文案必须同时涵盖「启动失败」与「超时未回」 | 冷却是用户可感知的行为改变，排障第一步就是读这条告警；只写「无法启动」时超时熔断会打出一条与真实故障相反的日志。pi `:300-304`、oc `:261-265` |

> **2026-10-06 修复记录**：这三条在 Pi 侧此前**全部不成立**——超时那一路没调
> `noteFailure()`、全文件无 `noteSuccess`、告警只写「无法启动」。三处都是
> 「OpenCode 侧改过、Pi 侧没跟上」的单侧修改。症状分别是：卡死的桥永不冷却、
> 偶发超时攒够三次把健康桥打进冷却（告警却说「连续」）、超时熔断的告警与真实
> 故障相反。现由 `core/internal/cli/bridge_parity_e2e_test.go` 对**两侧跑同一批
> 场景、同一套断言**钉住。
>
> **这正是「不做结构合并」的兜底**：两侧桥接层仍有 ~130 行重复（合并需改资产
> 布局，成本远高于收益），重复的代价是「以后改要动两处」；上述测试保证那个代价
> **不会退化成行为错误**——任一侧少接一行，对应断言立刻红在那一侧。
> 测试跑在 Windows 与 POSIX 上（假桥写成无扩展名 CommonJS 文件，靠
> `SPECRUNE_BIN=<node>` 驱动，不依赖 POSIX shell），这是它与另两个既有 e2e
> harness 的关键差别——那两个在 Windows 上 skip。

---

## 8. 校验与错误矩阵 {#validation-error-matrix}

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

## 9. 正例 / 基例 / 反例 {#examples}

**正例**——加一个 method 时，四处同批改：

```go
case "new.method":
    var p struct{ RepoRoot string `json:"repoRoot"` }
    if err := json.Unmarshal(blankJSON(params), &p); err != nil {
        return err   // 带内返回，进程存活
    }
    // ...填 resp.Xxx
```

同时加：`hookResponse` 的字段（带 `omitempty`）、预算档位决策（进不进
`hookServeBudgets`）、两侧 TS 的 method 分支。

**基例**——纯 JSON 无法解出的载荷**丢帧而不是回错帧**：

```go
// 基例：没有 id，配对不了，只能丢
var req hookRequest
if jerr := json.Unmarshal(payload, &req); jerr != nil {
    continue   // hookserve.go:40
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
    return nil   // hookserve.go:49
}
```

**反例**——用换行分帧：

```text
错：ReadString('\n') 逐行拼负载 —— 注入块是 markdown + 代码块，正文里必然有换行，
    分帧会在负载中间截断，且**截断点看起来完全合法**（仍是 UTF-8、仍是完整行）。
对：Content-Length 显式声明长度（ipc/frame.go:28）
```

---

## 10. 必测项与断言点 {#test-assertions}

| 测试 | 断言点 | 文件 |
|---|---|---|
| 帧往返 | 任意字节负载（含 `\r\n\r\n` 与非 UTF-8）写读一致 | `cli/hookserve_test.go` |
| 头键大小写 | `content-length` / `CONTENT-LENGTH` 与标准形态等价 | `cli/hookserve_test.go` |
| 长度上限 | 声明 > `MaxMessageSize` 时命中 `ErrMessageTooLarge`，**不分配 payload** | `cli/hookserve_test.go` |
| 干净 EOF | `io.EOF` 且未读到头 → 返回 `io.EOF`（不是假成功） | `cli/hookserve_test.go` |
| 半帧断流 | 已读到长度再断流 → 返回真实 err，**不返回 `io.EOF`** | `cli/hookserve_test.go` |
| 超预算 | 桥**不写任何响应帧**就退出（断言 stdout 为空） | `cli/hookserve_test.go` |
| 未知 method | 响应帧带 `error` 字段，**且进程仍能答下一帧** | `cli/hookserve_test.go` |
| 载荷畸形 | 进程存活并继续读下一帧 | `cli/hookserve_test.go` |
| `ContextCompileOut` | 四个键**恒在**（消费方不需判缺） | `internal/trellis` 侧测试 |

> `ContextCompileOut` 的四个键恒在是**显式契约**（`methods.go:143-145` 原文：
> 「结构固定，扩展时新增键……**消费方不需要判缺**」）。加字段时不要给这四个键加
> `omitempty`。

---

## 11. Wrong vs Correct：DTO 别名 vs 复制 {#dto-alias-vs-copy}

```go
// 错：复制一份「字段看起来一样」的 DTO —— 两份定义必然漂移
type SnapshotEntry struct {
    File   string `json:"file"`
    Reason string `json:"reason"`
}

// 对：类型别名，两侧消费者拿到同一个类型
type (
    SnapshotEntry = trellis.SnapshotEntry   // methods.go:78
    DroppedEntry  = trellis.DroppedEntry    // methods.go:79
)
```

**判据**：凡是「桥与 CLI 都要看」的数据形状，都必须是别名。凡是「只属于一侧
传输格式」的，才在本文件定义独立 struct。

---

## 12. 退役留档 {#retirement-notes}

| 物 | 状态 | 出处 |
|---|---|---|
| JSON-RPC 方法注册与编解码（**文件已删**） | **文件已删**（守护进程删除，req:architecture#injection-bridge-process-shape） | `ipc/methods.go:5-11` 注释留档 |
| `ErrUnauthorized`（访问令牌） | **文件已删** | 见 `error-handling.md` 退役注 |
| `RepoStatus` DTO | **随 console 包删除**（v0.4.0） | `ipc/methods.go:6-7` |
| HTTP `/api/*` 契约 | **已删除**（fork 改 Rust 直读磁盘） | `disk-format.md` 抬头 |

**留下的纪律**：退役物**留在留档段**，并在 `ipc/methods.go:5-11` 明确写
「方法名表已退役，**保留的只有数据形状**」——否则下一个人会照着留档把
JSON-RPC 注册表重建回来。