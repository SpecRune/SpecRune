# 控制台 API 面（`internal/console`）

> 覆盖只读控制台的 HTTP 契约、响应类型、只读边界与内嵌前端产物。
> 不覆盖：样式降级矩阵（见 ui-guidelines.md）、`trellis` 侧的读取语义
> （见 storage-guidelines.md）。

---

## 为什么这份规范是 code-spec

控制台是 **CLI 之外唯一的读入口**，前端 `web/src/types.ts` 直接按 Go 结构体
的 JSON tag 对齐类型（`web/src/types.ts:99` 明写「对齐
`core/internal/console/taskdetail.go` 的 `TaskDetail`」）。字段一改、前端一改、
一个 tag 拼错，都是**运行时才发现**的破坏。所以按签名 / 契约 / 错误矩阵 /
必测项的完整形态记录。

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

const DefaultAddr = "127.0.0.1:7717"          // :41

func New(opts Options) (*Server, error)       // :58
func (s *Server) Serve() error                 // :97  启动并阻塞
func (s *Server) Shutdown()                    // :112
func (s *Server) Addr() string                 // :407
```

- **「只读」是设计约束而非未实现功能**（`console.go:1-7` 包注释）：控制台的职责
  是观察，一旦它能改状态，就必须自己回答权限、并发与冲突问题——而这些的正确答案
  都在 CLI 那边。把写操作留在 CLI，控制台就不可能成为「另一个真相来源」。
- **读面是纯磁盘直读**（`console.go:176-179`）：守护进程删除后看板只剩这一条路径，
  「从哪读」不再是运行时选择而是结构事实——**看板显示的就是当前仓库在磁盘上的样子**。
- **固定端口而不是随机端口**（`console.go:36-41`）：地址会被用户记进书签、贴进 IM，
  每次重启换端口等于每次都要重新找。落在 `127.0.0.1` 是因为**控制台没有任何鉴权**。

---

## 2. 端点契约

`New()` 在 `console.go:66-84` 一次性注册下列路由：

| 端点 | 参数 | 200 响应 | 源码 |
|------|------|----------|------|
| `GET /` | — | `webroot/index.html`，缺失时回退内联 `pageHTML` | `:142-167` |
| `GET /api/status` | — | `Snapshot{repos, snapshots, serverTime}` | `:217` |
| `GET /api/tasks` | `root` | `{root, tasks[], archive[], active}` | `:221-265` |
| `GET /api/task` | `root`, `ref` | `TaskDetail` | `taskdetail.go:73-182` |
| `GET /api/snapshots` | `root` | `{snapshots[]}` | `:300-311` |
| `GET /api/snapshot` | `root`, `id` | `trellis` 记录原样 | `:313-326` |
| `GET /api/specs` | `root`, `package`(可选) | `{specs[]}` | `:328-340` |
| `GET /api/sessions` | `root` | `{sessions[]}` | `:342-353` |
| `GET /api/subagents` | — | `{subagents: []}` **恒空** | `:355-359` |
| `GET /api/events` | — | SSE 流 | `:369-404` |
| `GET /assets/*` | — | 内嵌构建产物静态资源 | `:82-84` |

- **`root` 是多数端点的前置条件，但不是全部**：`/api/tasks` / `/api/task` /
  `/api/snapshots` / `/api/snapshot` / `/api/specs` / `/api/sessions` 缺 `root` 即 400。
  `/api/status` 走 `trellis.FindRepoRoot("")` 自行定位当前仓库（`:184`）；
  `/api/subagents`（`:355-359`）、`/api/events`（`:369-404`）与 `/assets/*` **不读
  查询参数**——没有「定位哪个仓库」这个概念。
- **空集合返回 `[]` 而不是 `null`**：`:190-195`、`:307-309`、`:336-338`、`:349-351`
  显式把 nil slice 归一——前端 `.map()` 不必到处判空。

### 统一 JSON 头

`writeJSON`（`:133-140`）是唯一出口：

- `Content-Type: application/json; charset=utf-8`
- `Cache-Control: no-store`（**看板数据一秒一变，任何缓存都是错的**）
- `SetIndent("", "  ")`——人类可读，因为这是调试面不是机器面

### SSE 契约

`/api/events`（`:369-404`）：

- 响应头 `text/event-stream; charset=utf-8`、`Cache-Control: no-cache`、
  `Connection: keep-alive`、`X-Accel-Buffering: no`（**关掉反向代理缓冲**）。
- 连上先发一条 `: connected\n\n` 注释帧并 flush（`:381-382`）。
- **两个 ticker，职责不同**：
  | 周期 | 帧 | 作用 |
  |------|----|------|
  | 5s | `event: tick` + RFC3339 | 看板的**唯一刷新源**，前端收到后重读磁盘 |
  | 25s | `: ping` 注释帧 | 心跳，防代理/杀软掐掉静默连接 |
- 守护进程的 `state.changed` 广播已随守护进程删除，**5s tick 从降级分支升为唯一
  刷新路径**（`:366-368` 明写这是设计好的降级形态）。选择 SSE 而非轮询的理由：
  轮询要么慢（用户觉得卡）要么频繁（每个打开的标签页都在打磁盘）。
- **心跳的理由是「看起来连着但收不到更新」的看板比明确断开更难排查**（`:384-385`）。

---

## 3. 验证与错误矩阵

`readOnly`（`:118-131`）在路由层拦所有非 `GET`/`HEAD`：

| 条件 | 状态码 | 体 | 源码 |
|------|--------|---|------|
| 非 GET/HEAD | 405 | `{"error": "控制台是只读的；状态变更请用 specrune CLI"}` + `Allow: GET, HEAD` | `:121-128` |
| 缺 `root`（或 `id`/`ref`） | 400 | `{"error": "缺少 root 参数"}` / `"需要 root 与 id 参数"` | `:223-225` 等 |
| `root` 不是 SpecRune 项目 | 404 | `"不是一个 SpecRune 项目: <root>"` | `:227-230` |
| `ref` 为空或逃出仓库 | 400 | `err.Error()` | `taskdetail.go:86-90` |
| `ref` 越出 `.trellis/tasks` | 404 | `"任务不存在: <ref>"` | `taskdetail.go:97-102` |
| 任务目录无 `task.json` | 404 | 同上 | `taskdetail.go:109-113` |
| `task.json` 读失败 | 500 | `"读取 task.json 失败: ..."` | `taskdetail.go:104-108` |
| 响应不支持流式 | 500 | `"当前连接不支持流式响应"` | `:370-374` |
| 监听失败 | — | `监听 <addr> 失败: ...\n  用 --addr 指定其他地址。` | `:100` |

**越界与不存在统一 404**（`taskdetail.go:98-101`）：控制台无鉴权，区分二者只是
给外部探测者确认仓库布局（需求规格 §18.2）。

---

## 4. `TaskDetail`：读面收敛在两层

```go
// console/taskdetail.go:33-68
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
var taskDocNames = []string{"prd", "design", "implement", "record"}  // :71
```

三条边界，逐条都有代价：

1. **两层收敛**（`taskdetail.go:18-24`）：`ref` 先经 `trellis.ResolveTaskRef`
   （`EvalSymlinks` + within 仓库）解析，**解析结果必须再 within `.trellis/tasks`**
   ——前一步只保证不逃出仓库，对「读文件」的端点来说太宽。
   **比较必须落在 `EvalSymlinks` 之后的真实路径上**（`:91-96`）：
   `.trellis` 或 `tasks` 本身是符号链接时字面路径会分叉。
2. **docs 按固定文件名枚举，不列举任务目录**（`:22-24`）：列举会把目录里的任意
   文件变成 API 可读面，违反最小暴露。`Files` 键恒为四项且值恒为 bool，
   **缺文件时是 `false` 而非不出现**（`:127-131`）。
3. **`maxDocBytes` 只挡异常输入**（`:26-30`）：正常产物在几十 KB，
   超限只可能是有人把日志粘进了 `prd.md`，浏览器渲染也没有意义。

### 两处静默的路径陷阱

- **`Meta` 透传 `task.Raw`**（`:40` 字段声明，`:177` 赋值处）：控制台是观测工具，不挑字段——
  上游或未来版本新增的字段原样透出。前端不要假设 `task.json` 的键集固定。
- **相对路径的基准必须是同一套真实路径**（`:115-125`、`:168-171`）：
  仓库根本身可能是符号链接（Windows 目录联接），而 `abs` 已是解析后的真实路径；
  从不同基准算会带出 `..` 段。算不出来时**回退到 `task.DirName`**，不要留空。

### 示例行不静默过滤

`CtxRow.Example`（`:62-63`）：research 代理写出的变体**保留并标注**——
「为什么上下文少了这条」本身就是观测信息。过滤掉它等于把排障线索删了。

---

## 5. 内嵌前端产物

```go
//go:embed all:webroot        // console.go:33
var webrootFS embed.FS
```

- 看板前端由 `web/`（TS + Vite）维护，`npm run build` 落盘到
  `core/internal/console/webroot/`，**提交进仓库**。所以 `go build ./...`
  不需要本机装 npm 也能编译。改了 `web/` 必须跑 `task build:console` 把
  webroot 一并提交——ci.yml 与 release.yml 在重建后用
  `git diff --exit-code core/internal/console/webroot` 把不同步判红。
  **该锁成立的前提是构建确定性**：产物不得引入时间戳或环境差异
  （`SPECRUNE_VERSION` 无任何任务设置、恒走 `pkg.version`，见 `vite.config.ts:17`；
  `emptyOutDir: true`）。往构建里加非确定内容，漂移锁会永久红——
  那是在报构建坏了，不是在报忘了提交。
- **`fs.Sub` 的层级不能省**（`:78-84`）：目录层级是 `webroot/assets`，必须先
  `fs.Sub(webrootFS, "webroot/assets")` 切掉一层，再 `http.StripPrefix("/assets/")`。
  少切或多切一层都表现为**全部静态资源 404**。
- **`pageHTML` 兜底**（`:159-166`）：构建产物缺失时仍返回一个可用的页面，
  保证二进制**永远不会吐出一个坏页面**。
  用 `strings.ReplaceAll(pageHTML, "{{VERSION}}", ...)` 占位符替换
  **而不是 printf 模板**——CSS 里到处都是 `%`，走 printf 就得全部写成 `%%`，
  漏掉一个就是一个「页面能打开但样式坏掉」的 bug。
- **索引页的输出逻辑在 `serveIndex(w, version string, webroot fs.FS)`**（`:155`），
  `handleIndex` 只保留 `r.URL.Path != "/"` 的 404 判断后转调它（`:142-148`）。
  存在的唯一理由是**可测试性**：`//go:embed` 在编译期固化，真实场景下
  「构建产物缺失」无法复现，把文件系统作为参数注入、回退分支才被真正走到。
  `handleIndex` 里那个路径判断必须留在 `handleIndex`——它属于路由，
  不属于页面渲染。
- `http.Server.ReadHeaderTimeout: 5 * time.Second`（`:91`）。

**测试如何构造 `pageHTML` 回退**：`TestIndexFallsBackToInlinePage` 直接调
`serveIndex(w, "v9.9.9-probe", fstest.MapFS{})`——空 `MapFS` 读
`webroot/index.html` 必然报 `ErrNotExist`，等价于「构建产物缺失」。
**不要试图用真实缺失去构造**：webroot 是提交进仓库的，删了它连
`//go:embed` 都会编译失败，而复制一份删掉 index.html 的目录又只是把
`MapFS` 换了个写法。正常路径（`TestIndexServesEmbeddedBuild`）则必须走
完整 handler 链发 `GET /` 并逐字节比对内嵌 `webroot/index.html`——
只调 `serveIndex` 会放过「抽取时把接线接错」这类改坏方式。

---

## 6. 必测项与断言点

**已被测试锁住**（`console_test.go` / `taskdetail_test.go`）：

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
| 静态资源层级 | `/assets/<真实资产>` → 200 且与内嵌字节**逐字节相同**（`want` 当场从 `webrootFS` 读，前端重建不会假红）；`/assets/../../go.mod` 不得 200 也不得 5xx | `TestAssetsServeEmbeddedBuild` |
| 空集合归一 | 空仓库下 `tasks` / `archive` / `snapshots` / `specs` / `sessions` 的**原始 JSON 是 `[]` 而非 `null`**（解成 `[]any` 测不出来，必须看原始字节） | `TestEmptyCollectionsAreArraysNotNull` / `TestStatusEmptyCollectionsAreArraysNotNull` |
| 链接基准下的 `Path` | 仓库根是目录链接时 `Path == ".trellis/tasks/09-26-demo"`（断言完整值而非「不含 `..`」——否则退化成 `task.DirName` 也过得去） | `TestTaskPathHasNoDotDotWhenRootIsSymlink` |
| 索引页两条路径 | `GET /` 逐字节等于内嵌 `webroot/index.html`、非 `/` 路径 404；注入空 `fstest.MapFS` 时逐字节等于占位符已替换的 `pageHTML` | `TestIndexServesEmbeddedBuild` / `TestIndexFallsBackToInlinePage` |

**尚未覆盖**：无。上一版此表列的 6 条（`Allow` 头、`/assets/` 层级与穿越、
缺参 400、nil slice 归一、链接基准 `Path`、`pageHTML` 回退）已分别由上表
的 7 个测试守护。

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

**新增端点时同步改三处**：`console.go` 的 mux 注册、本表、以及
`web/src/types.ts` + `web/src/api.ts`。**Go 端改了 tag 而前端没改，
TypeScript 不会报错**——这是本仓唯一的跨语言契约面，只能靠人守。
2026-09-29 逐字段核对过 `TaskDetail` / `Doc` / `TaskContext` / `CtxRow` /
`TaskSummary` / `RepoStatus` / `SpecFile` / `SnapshotMeta`，
两侧当前**一致**，没有待修的漂移。

---

## 7. 反例对照

```go
// 错：省略 fs.Sub → 路径多一层 /assets → 全部静态资源 404
mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(webrootFS))))

// 对：先切到 webroot/assets，再剥前缀
if assetsSub, err := fs.Sub(webrootFS, "webroot/assets"); err == nil {
    mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(assetsSub))))
}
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
