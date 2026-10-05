# internal/ipc 与 hook-serve 桥事实清单

> 基线 `96e8726`。每条带 `文件:行号`，标注「代码原文」/「推断」。

## 1. 帧协议（`core/internal/ipc/frame.go`，78 行）

LSP 式 `Content-Length: <n>\r\n\r\n<payload>`。

| 项 | 值 | 锚点 |
|----|----|------|
| 分隔符 | `headerSeparator = "\r\n\r\n"` | `frame.go:18` |
| `MaxMessageSize` | **`64 << 20` = 64 MiB** | `frame.go:20` |
| `ErrMessageTooLarge` | `"ipc: 消息超过大小上限"` | `frame.go:24` |
| 签名 | `WriteMessage(w io.Writer, payload []byte) error` / `ReadMessage(r *bufio.Reader) ([]byte, error)` | `frame.go:27` / `:39` |

**为什么不用换行分帧**（`frame.go:12-15` 原文）：单次上下文注入块可达数十 KB 且是
markdown + 代码块，换行符在负载里必然出现，换行分帧无法安全解析。

`ReadMessage` 行为：
- 头部按字节读直到空行；`Content-Length` 键**大小写不敏感**（`EqualFold`，`frame.go:58`）
- 非法头行 → `ipc: 无法解析头部行 %q`（`:56`）；非法长度 → `ipc: Content-Length 非法 %q`（`:61`）
- 缺 `Content-Length` → `ipc: 缺少 Content-Length 头`（`:67`）
- `EOF` 且 `length < 0` 且 `line == ""` → 返回 `io.EOF`（`:44-46`），否则原样返回 err

## 2. DTO（`core/internal/ipc/methods.go`，186 行）

方法名表随守护进程删除而退役（`methods.go:5-11`），**保留的只有数据形状**。
`SnapshotEntry` / `DroppedEntry` / `SessionRecordResult` 是**类型别名**指向 `trellis`
（`:71`、`:77-80`），不是复制 —— 两份定义漂移会让「看板显示的」与「落盘的」对不上。

| 类型 | 锚点 | 消费者 |
|------|------|---------|
| `SessionContextResult` | `:14` | `hookserve.go:163`、`cli/context.go` |
| `SessionRecordParams` / `Options()` | `:32` / `:51` | `cli/session.go` |
| `CompileResult` | `:83` | `specrune context compile` |
| `TaskSummary` / `TaskListResult` | `:100` / `:125` | `task list`、看板 |
| `CurrentTaskResult` | `:132` | `task current` |
| `ContextCompileOut` | `:146` | `context compile --json` 单行契约 |
| `WorkflowStateResult` | `:154` | `hookserve.go:185` |
| `SpecEntry` / `SpecListResult` | `:162` / `:181` | `specs` |

`SessionContextResult.Stable`/`Volatile` 拆两个字段而非两次调用（`methods.go:18-22`
原文）：`BuildSessionContext` 每次都要跑 git（status / for-each-ref / log），两次
调用等于把 git 成本翻倍，而逐轮注入超时预算只有 200ms。

`ContextCompileOut` 四个键**恒在**，消费方不需判缺（`methods.go:143-145`）。

## 3. hook-serve 桥（`core/internal/cli/hookserve.go`，225 行）

**桥自己不 spawn** —— 它就是宿主 popen 出来的那个子进程（`hookserve.go:25-70`
全程只用 `a.Stdin` / `a.Stdout`）。

### 帧循环

| 条件 | 行为 | 锚点 |
|------|------|------|
| `a.Stdin == nil` | `fmt.Errorf` → 退出码 1 | `:26-28` |
| `ReadMessage` 出错（含 EOF） | **`return nil`** — 正常退出、码 0、不区分 EOF 与不可恢复解帧错误 | `:34-36` |
| `json.Unmarshal` 失败 | `continue` — 没有 id 可回，只能丢帧 | `:38-41` |
| `!derr.served`（超预算） | **`return nil`，不写任何响应帧** | `:46-50` |
| `derr.err != nil` | `resp.Error = err.Error()` 带内返回，进程存活 | `:51-53` |
| 写失败 | `return nil` | `:66-68` |

**超预算不重起而是直接退出**（`:32-33` 原文）：宿主每次调用都是新进程，
不存在「重起」，下一轮自然是另一个全新的桥。

**判定方式是事后测耗时**（`:120-125`）：派发同步跑完，`elapsed > budget` 才判失败。
不做 context 竞速 + 假装取消（`:113-114`）—— 真正的 I/O 取消由进程退出完成。

### 预算档位

| 常量 | 值 | 锚点 |
|------|----|------|
| `hookServeBudgets["session.context"]` | **800ms** | `:79-81` |
| `hookServeDefaultBudget` | **200ms** | `:84` |
| `hookServeStdioWriteBudget` | **5s**（写一帧，防畸形输入） | `:91` |

`workflow.state` 不在表里 → 走默认档 **200ms**。
`session.context` 给 800ms 的依据：实测净成本 **372ms**，原定 200ms 从写下那天起
就没成立过（`:76-78`）。

**写 deadline 在 Windows 上大概率无效**（`:206-225` 注释 + 类型断言失败静默忽略）：
从父进程继承的 `os.Stdout` 不是 pollable fd。正确性没押在它生效上，兜底是
`WriteMessage` 返回值 + 宿主侧 `BRIDGE_FALLBACK_MS`。

### method 表（`hookDispatch`，`:152-196`，只有 2 个）

| method | 入参 | 返回字段 | 硬编码空值 |
|--------|------|---------|-----------|
| `session.context` `:154` | `repoRoot` / `mode` / `contextKey` | `Text` `Stable` `Volatile` `Status` | `step=""`, `wantJSON=false`（`:166`） |
| `workflow.state` `:173` | `repoRoot` / `contextKey` / `prompt` / `role`（可选，§32.3） | `Block` `Skipped` `Status` | `platform=""`（`:186`） |
| 其它 | — | — | `fmt.Errorf("未知的 hook 方法 %q")`（`:193`），带内返回、进程存活 |

`hookResponse` 全部字段带 `omitempty`、按方法互斥使用（`:134-145`）。
**刻意不走守护进程 JSON-RPC**：无 `jsonrpc` 字段、无访问令牌、无监听端口（`:147-151`）。

### 微缓存与熔断：不在 Go 侧

Go 侧**没有任何缓存**（`:163-165`）：per-call 之后进程内没有可缓存的跨调用状态，
进程内缓存恒为空，也就没有任何东西会陈旧（§26.3）。

数字全在 TS 侧，两份镜像（`core/internal/trellis/piplatform/extension.ts` ↔ `.pi/extensions/specrune/index.ts`；
`core/internal/trellis/ocplatform/plugin.ts` ↔ `.opencode/plugins/specrune.ts`）：

| 数字 | 值 | pi | OC |
|------|----|----|----|
| `BRIDGE_FALLBACK_MS`（宿主兜底，**不是**预算） | 1500ms | `:60` | `:112` |
| `MAX_SPAWN_FAILURES` | 3 | `:118` | `:48` |
| `RETRY_COOLDOWN_MS` | 30000ms | `:119` | `:49` |
| 有界微缓存容量 | **16**（LRU 式 FIFO 淘汰） | `CACHE_LIMIT` `:1042` | **64，不做 LRU** `SUBAGENT_CACHE_LIMIT` `:386` |

**⚠️ 口径冲突**：`需求规格.md` 与 `error-handling.md` 只说「16 条 LRU」，
那只对 pi 侧成立。OC 侧上限 64 且**刻意不做 LRU**（`plugin.ts:328` 注释：
「只为防长会话无界增长，LRU 不做——逐轮覆盖」）。