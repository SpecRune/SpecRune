# 控制台 API 面（`internal/console`）

> 覆盖只读控制台的 HTTP 契约、响应类型、只读边界。
> 不覆盖：样式降级矩阵（见 ui-guidelines.md）、`trellis` 侧的读取语义
> （见 storage-guidelines.md）。

> **2026-09-30（需求规格 v0.1.4）**：web 前端整体迁出本仓库——`web/` 源码与
> 内嵌前端产物已删除，`/assets/*` 与 HTML 索引页随之消失，`GET /` 收敛为
> 一行纯文本。**控制台是纯只读 JSON/SSE API**；
> 前端由社区 fork 独立实现：**github.com/52mzd/SpecRune**（统一工作台 +
> Tauri 桌面壳）。**本文件是 API 契约的唯一锚点**：Go 结构体 json tag 与
> fork 侧前端类型都以这里为准；Go 侧改 tag 必须先改本文件。

---

## 为什么这份规范是 code-spec

控制台是 **CLI 之外唯一的读入口**，而且自 v0.1.4 起它是**跨仓库边界的契约面**：
fork 侧的独立客户端（含桌面壳）正消费这些端点，`/api/*` 的字段名、状态码、
错误文案都是对外承诺。字段一改、客户端就坏，而且是**运行时才发现**的破坏——
TypeScript 不会替 fork 报错。所以按签名 / 契约 / 错误矩阵 / 必测项的完整形态记录。

---

## 1. 职责与边界

```go
// console/console.go
type Options struct {
    Addr    string
    Version string
    Logger  io.Writer   // 访问日志位，当前无写入点，缺省 io.Discard
}
type Server struct { /* ... */ }

const DefaultAddr = "127.0.0.1:7717"          // :29

func New(opts Options) (*Server, error)       // :46
func (s *Server) Serve() error                 // :77  启动并阻塞
func (s *Server) Shutdown()                    // :92
func (s *Server) Addr() string                 // :377
```

- **「只读」是设计约束而非未实现功能**（`console.go:1-7` 包注释）：控制台的职责
  是观察，一旦它能改状态，就必须自己回答权限、并发与冲突问题——而这些的正确答案
  都在 CLI 那边。把写操作留在 CLI，控制台就不可能成为「另一个真相来源」。
- **读面是纯磁盘直读**（`console.go:150-154`）：守护进程删除后看板只剩这一条路径，
  「从哪读」不再是运行时选择而是结构事实——**看板显示的就是当前仓库在磁盘上的样子**。
- **固定端口而不是随机端口**（`console.go:24-29`）：地址会被用户记进书签、贴进 IM，
  每次重启换端口等于每次都要重新找。落在 `127.0.0.1` 是因为**控制台没有任何鉴权**。

---

## 2. 端点契约

`New()` 在 `console.go:55-64` 一次性注册下列路由：

| 端点 | 参数 | 200 响应 | 源码 |
|------|------|----------|------|
| `GET /` | — | 一行纯文本：`SpecRune console API v{版本} — 前端已迁出：github.com/52mzd/SpecRune` | `:127-137` |
| `GET /api/status` | — | `Snapshot{repos, snapshots, serverTime}` | `:187` |
| `GET /api/tasks` | `root` | `{root, tasks[], archive[], active}` | `:191-266` |
| `GET /api/task` | `root`, `ref` | `TaskDetail` | `taskdetail.go:75-183` |
| `GET /api/snapshots` | `root` | `{snapshots[]}` | `:270-281` |
| `GET /api/snapshot` | `root`, `id` | `trellis` 记录原样 | `:283-296` |
| `GET /api/specs` | `root`, `package`(可选) | `{specs[]}` | `:298-310` |
| `GET /api/sessions` | `root` | `{sessions[]}` | `:312-323` |
| `GET /api/subagents` | — | `{subagents: []}` **恒空** | `:325-329` |
| `GET /api/events` | — | SSE 流 | `:339-375` |

- **`root` 是多数端点的前置条件，但不是全部**：`/api/tasks` / `/api/task` /
  `/api/snapshots` / `/api/snapshot` / `/api/specs` / `/api/sessions` 缺 `root` 即 400。
  `/api/status` 走 `trellis.FindRepoRoot("")` 自行定位当前仓库（`:154`）；
  `/api/subagents`（`:325-329`）与 `/api/events`（`:339-375`）**不读查询参数**
  ——没有「定位哪个仓库」这个概念。
- **`/assets/*` 已不存在**（v0.1.4 随内嵌产物删除）：mux 里没有该模式，请求落入
  `/` 兜底后由 `handleIndex` 的路径判断归 404（`TestIndexPlainText` 钉住）。
- **空集合返回 `[]` 而不是 `null`**：`:161-165`、`:276-279`、`:305-308`、`:318-321`
  显式把 nil slice 归一——客户端 `.map()` 不必到处判空。

### 纯文本索引页

`handleIndex`（`:127-137`）是 mux 的 `/` 兜底：非 `/` 路径 404，`/` 返回一行
`text/plain; charset=utf-8`，带版本号（`TrimPrefix` 归一 git tag 自带的 `v`，
避免 `vv0.2.0` 形态）与前端去向。**不留占位页**是裁决过的决策（需求规格
v0.1.4）——前端已由 fork 独立实现，本仓库的 HTML 只会是一份会腐烂的副本。

### 统一 JSON 头

`writeJSON`（`:113-120`）是唯一出口：

- `Content-Type: application/json; charset=utf-8`
- `Cache-Control: no-store`（**看板数据一秒一变，任何缓存都是错的**）
- `SetIndent("", "  ")`——人类可读，因为这是调试面不是机器面

### SSE 契约

`/api/events`（`:339-375`）：

- 响应头 `text/event-stream; charset=utf-8`、`Cache-Control: no-cache`、
  `Connection: keep-alive`、`X-Accel-Buffering: no`（**关掉反向代理缓冲**）。
- 连上先发一条 `: connected\n\n` 注释帧并 flush（`:351-352`）。
- **两个 ticker，职责不同**：
  | 周期 | 帧 | 作用 |
  |------|----|------|
  | 5s | `event: tick` + RFC3339（`:367-368`） | 看板的**唯一刷新源**，客户端收到后重读磁盘 |
  | 25s | `: ping` 注释帧（`:370-371`） | 心跳，防代理/杀软掐掉静默连接 |
- 守护进程的 `state.changed` 广播已随守护进程删除，**5s tick 从降级分支升为唯一
  刷新路径**（`:331-337` 注释明写这是设计好的降级形态）。选择 SSE 而非轮询的理由：
  轮询要么慢（用户觉得卡）要么频繁（每个打开的标签页都在打磁盘）。
- **心跳的理由是「看起来连着但收不到更新」的看板比明确断开更难排查**（`:354-355`）。

---

## 3. 验证与错误矩阵

`readOnly`（`:99-112`）在路由层拦所有非 `GET`/`HEAD`：

| 条件 | 状态码 | 体 | 源码 |
|------|--------|---|------|
| 非 GET/HEAD | 405 | `{"error": "控制台是只读的；状态变更请用 specrune CLI"}` + `Allow: GET, HEAD` | `:104-111` |
| 缺 `root`（或 `id`/`ref`） | 400 | `{"error": "缺少 root 参数"}` / `"需要 root 与 id 参数"` | `:194` 等 |
| `root` 不是 SpecRune 项目 | 404 | `"不是一个 SpecRune 项目: <root>"` | `:198` |
| `ref` 为空或逃出仓库 | 400 | `err.Error()` | `taskdetail.go:87-92` |
| `ref` 越出 `.trellis/tasks` | 404 | `"任务不存在: <ref>"` | `taskdetail.go:99-104` |
| 任务目录无 `task.json` | 404 | 同上 | `taskdetail.go:113-117` |
| `task.json` 读失败 | 500 | `"读取 task.json 失败: ..."` | `taskdetail.go:108-110` |
| 响应不支持流式 | 500 | `"当前连接不支持流式响应"` | `:341-345` |
| 监听失败 | — | `监听 <addr> 失败: ...\n  用 --addr 指定其他地址。` | `:80` |

**越界与不存在统一 404**（`taskdetail.go:99-104`）：控制台无鉴权，区分二者只是
给外部探测者确认仓库布局（需求规格 §18.2）。

---

## 4. `TaskDetail`：读面收敛在两层

```go
// console/taskdetail.go:35-71
type TaskDetail struct {
    Ref     string            `json:"ref"`     // 归一化引用（归档为 archive/<月>/<目录>）
    Dir     string            `json:"dir"`
    Path    string            `json:"path"`    // 仓库内 POSIX 相对路径
    Meta    map[string]any    `json:"meta"`    // task.json 原样，不挑字段
    Files   map[string]bool   `json:"files"`   // prd/design/implement/record 存在性
    Docs    map[string]Doc    `json:"docs"`
    Context TaskContext       `json:"context"`
}
type Doc struct {
    Content   string `json:"content"`
    Bytes     int    `json:"bytes"`
    Truncated bool   `json:"truncated,omitempty"`
}
type TaskContext struct {
    Implement []CtxRow `json:"implement"`
    Check     []CtxRow `json:"check"`
}
type CtxRow struct {
    File    string `json:"file"`
    Reason  string `json:"reason"`
    Example bool   `json:"example,omitempty"`
}

const maxDocBytes = 1 << 20   // :30
var taskDocNames = []string{"prd", "design", "implement", "record"}  // :73
```

三条边界，逐条都有代价：

1. **两层收敛**（`taskdetail.go:18-22`）：`ref` 先经 `trellis.ResolveTaskRef`
   （`EvalSymlinks` + within 仓库）解析，**解析结果必须再 within `.trellis/tasks`**
   ——前一步只保证不逃出仓库，对「读文件」的端点来说太宽。
   **比较必须落在 `EvalSymlinks` 之后的真实路径上**（`:93-100`）：
   `.trellis` 或 `tasks` 本身是符号链接时字面路径会分叉。
2. **docs 按固定文件名枚举，不列举任务目录**（`:23-26` 注释）：列举会把目录里的任意
   文件变成 API 可读面，违反最小暴露。`Files` 键恒为四项且值恒为 bool，
   **缺文件时是 `false` 而非不出现**（`:132` / `:145`）。
3. **`maxDocBytes` 只挡异常输入**（`:27-30`）：正常产物在几十 KB，
   超限只可能是有人把日志粘进了 `prd.md`，客户端渲染也没有意义。

### 两处静默的路径陷阱

- **`Meta` 透传 `task.Raw`**（`:42` 字段声明，`:179` 赋值处）：控制台是观测工具，不挑字段——
  上游或未来版本新增的字段原样透出。客户端不要假设 `task.json` 的键集固定。
- **相对路径的基准必须是同一套真实路径**（`:117-127`、`:172-176`）：
  仓库根本身可能是符号链接（Windows 目录联接），而 `abs` 已是解析后的真实路径；
  从不同基准算会带出 `..` 段。算不出来时**回退到 `task.DirName`**，不要留空。

### 示例行不静默过滤

`CtxRow.Example`（`:66-71`）：research 代理写出的变体**保留并标注**——
「为什么上下文少了这条」本身就是观测信息。过滤掉它等于把排障线索删了。

---

## 5. 前端已迁出

2026-09-30 起，本文件不再覆盖任何「内嵌前端产物」契约：HTML 索引页、静态资源、
内联兜底页与「前端重建漂移锁」全部随前端迁出删除。历史形态（内嵌产物 + node
构建链）的来龙去脉见需求规格 v0.1.4 修订记录与 §21（已废弃，编号保留）。

**前端类型的对齐方式**：fork 侧已有的 `types.ts` 即权威前端类型；Go 侧改 json tag
时，唯一流程是**先改本文件，再改代码，fork 按语义化版本感知**（见 §6 末段）。

---

## 6. 必测项与断言点

**已被测试锁住**（`console_test.go` / `console_contracts_test.go` / `taskdetail_test.go`）：

| 契约 | 断言点 | 测试 |
|------|--------|------|
| 子代理端点恒空 | 200 且 `subagents` 为空数组、无 `error` 键 | `TestSubagentsEndpointAlwaysEmpty` |
| 状态面无守护进程残留 | `/api/status` 载荷不含 `daemon` / `daemonUp` / `error`，且 `repos` / `snapshots` 键存在 | `TestStatusSnapshotHasNoDaemonFields` |
| 只读边界 | `POST` / `PUT` / `DELETE` / `PATCH` → 405，**`Allow: GET, HEAD` 逐个精确比对**，文案指向 `specrune CLI`，且 `HEAD` 与 `GET` 同为 200 | `TestTaskDetailReadOnly` |
| 越界与不存在 | 仓库内越界 404、多级穿越 400、逃出仓库 400，且响应不含 `tasks` 之外的文件内容 | `TestTaskDetailRejectsEscape` / `TestTaskDetailNotFound` |
| 产物截断 | 超 `maxDocBytes` 时 `Truncated == true`、`Bytes` 是**原始**长度、正文恰为上限 | `TestTaskDetailTruncation` |
| 活跃 / 归档读取 | 活跃与 `archive/<月>/<目录>` 两种引用都 200，`meta` 未知字段透出，`files` 键恒四项 | `TestTaskDetailActive` / `TestTaskDetailArchived` |
| 规范序列化 | `/api/specs` 键为小写驼峰、无 `absPath`、`content` 非空 | `TestSpecsJSONKeys` |
| 缺参 | 6 个端点各缺 `root` / `id` / `ref` → 400，且 `error` 字段非空 | `TestMissingParamsReturn400` |
| 纯文本索引页 | `GET /` **逐字节**等于一行纯文本（`text/plain; charset=utf-8`、`no-store`、含版本号与 fork 指向）；非 `/` 路径 404；`/assets/*` 已消失（404，不得 5xx） | `TestIndexPlainText` |
| 空集合归一 | 空仓库下 `tasks` / `archive` / `snapshots` / `specs` / `sessions` 的**原始 JSON 是 `[]` 而非 `null`**（解成 `[]any` 测不出来，必须看原始字节） | `TestEmptyCollectionsAreArraysNotNull` / `TestStatusEmptyCollectionsAreArraysNotNull` |
| 链接基准下的 `Path` | 仓库根是目录链接时 `Path == ".trellis/tasks/09-26-demo"`（断言完整值而非「不含 `..`」——否则退化成 `task.DirName` 也过得去） | `TestTaskPathHasNoDotDotWhenRootIsSymlink` |

**尚未覆盖**：无。上一版此表的 `/assets/` 层级、`pageHTML` 回退两条已随前端迁出
删除（守护的契约不复存在），由 `TestIndexPlainText` 接管「`/` 与 `/assets/*` 的
终态形态」。

**两条会假绿的陷阱，写新用例前先读**：

- **跳过必须先自证前提可表达**。`TestTaskPathHasNoDotDotWhenRootIsSymlink`
  造完链接后要确认 `filepath.EvalSymlinks` **真的解析了**它，解析不了就跳过
  并写明原因——否则两侧基准同样未被解析，场景不成立，用例会永远绿。
  实测 `EvalSymlinks` 在 Windows 上不解析目录联接（junction 建得出来、
  原样返回），该平台只能跳过；Linux/macOS 走 `os.Symlink` 正常表达。
  `TestStatusEmptyCollectionsAreArraysNotNull` 同理：`/api/status` 从 **CWD**
  往上找仓库，`t.Chdir` 到 `t.TempDir()` 之前要确认祖先链上没有 `.trellis/`。
- **改 cwd 是全进程级的**。本包因此不得出现 `t.Parallel`——这是硬约束，
  不是风格偏好。`t.Chdir` 与并行测试同用会直接 panic。

**新增端点时同步改两处**：`console.go` 的 mux 注册与本文件（§2 表 + §6 表）。
**Go 端改了 tag 而 fork 侧没改，TypeScript 不会报错**——这是本仓唯一的跨语言契约面，
只能靠流程守：**先改本文件并升语义化版本，fork 按版本 diff 感知后对齐 types.ts**。
2026-09-30 随前端迁出逐字段核对过 `TaskDetail` / `Doc` / `TaskContext` / `CtxRow` /
`TaskSummary` / `RepoStatus` / `SpecFile` / `SnapshotMeta`，与 fork 侧既有 types.ts
**一致**，迁移零漂移。

---

## 7. 反例对照

```go
// 错：给纯 API 服务配一个 HTML 占位页——那是被明确否决的形态，
// 一份没人维护的 HTML 只会腐烂成「看起来还活着」的假界面
w.Header().Set("Content-Type", "text/html; charset=utf-8")
fmt.Fprintf(w, "<h1>前端已迁出</h1>")

// 对：一行纯文本，版本号 + 前端去向，交给真正的消费者
w.Header().Set("Content-Type", "text/plain; charset=utf-8")
fmt.Fprintf(w, "SpecRune console API v%s — 前端已迁出：github.com/52mzd/SpecRune\n",
    strings.TrimPrefix(version, "v"))
```

```go
// 错：区分「越界」与「不存在」——无鉴权服务上这是给探测者的仓库布局字典
if !withinTaskDir(abs, tasksReal) {
    writeJSON(w, http.StatusBadRequest, map[string]any{"error": "路径越界"})
    return
}

// 对：统一 404，响应体同形
writeJSON(w, http.StatusNotFound, map[string]any{"error": "任务不存在: " + ref})
```
