# SpecRune 控制台 API 交接契约（致 52mzd fork）

> 2026-09-30 裁决：web 前端整体迁出本仓库，本仓库收敛为**纯只读 JSON/SSE API**。
> 本文件是给 fork 侧（github.com/52mzd/SpecRune）的交接说明：端点清单、SSE 格式、
> 契约锚点与变更感知方式。

---

## 1. 基线事实

- 本仓库已删除 `web/` 与 `core/internal/console/webroot/`（内嵌产物），**不留占位页**。
  `GET /` 只返回一行纯文本：`SpecRune console API v{版本} — 前端已迁出：github.com/52mzd/SpecRune`。
- `/assets/*` 已不存在（404）。
- **`/api/*` 九个端点的行为、状态码与响应字段（json tag）一字未动**——你 fork 上的
  客户端可继续按既有方式消费。
- 服务只监听 `127.0.0.1`（默认 `127.0.0.1:7717`，`--addr` / `SPECRUNE_CONSOLE_ADDR`
  可覆盖），**无任何鉴权**，只读（非 GET/HEAD 一律 405 + `Allow: GET, HEAD`）。

## 2. 端点清单

统一 JSON 头：`Content-Type: application/json; charset=utf-8`、
`Cache-Control: no-store`、两空格缩进。空集合恒为 `[]`，不会是 `null`。

| 端点 | 参数 | 200 响应 | 错误 |
|------|------|----------|------|
| `GET /api/status` | —（自定位当前仓库） | `{repos: RepoStatus[], snapshots: SnapshotMeta[], serverTime}` | — |
| `GET /api/tasks` | `root` | `{root, tasks: TaskSummary[], archive: TaskSummary[], active}`（TaskSummary 含 `childDone` 展开字段） | 缺 `root` 400；非 SpecRune 项目 404 |
| `GET /api/task` | `root`, `ref` | `TaskDetail {ref, dir, path, meta, files, docs, context}`；`meta` 是 task.json 原样；`docs` 只含 prd/design/implement/record 正文，单文件 1MB 截断标 `truncated`；`files` 键恒四项、缺文件为 `false` | 缺参 400；越界与不存在**统一 404** |
| `GET /api/snapshots` | `root` | `{snapshots: SnapshotMeta[]}` | 缺 `root` 400 |
| `GET /api/snapshot` | `root`, `id` | 快照记录原样 | 缺参 400；不存在 404 |
| `GET /api/specs` | `root`, `package`(可选) | `{specs: SpecFile[]}`（含 `content` 全文；键为小写驼峰，无 `absPath`） | 缺 `root` 400 |
| `GET /api/sessions` | `root` | `{sessions: object[]}` | 缺 `root` 400 |
| `GET /api/subagents` | — | `{subagents: []}` **恒空**（自研 spawn 链路已删，契约保留兼容） | — |
| `GET /api/events` | — | SSE 流（见下） | — |

`ref` 语义：活跃任务用目录名（如 `09-30-web-api-52mzd-fork`），归档任务用
`archive/<月>/<目录>`。路径安全由服务端收敛，客户端无需再做校验。

## 3. SSE 事件格式（`/api/events`）

- 响应头：`text/event-stream; charset=utf-8`、`Cache-Control: no-cache`、
  `Connection: keep-alive`、`X-Accel-Buffering: no`。
- 连接建立后先收到一行注释帧：`: connected`。
- 之后只有两类帧：
  - **`event: tick` + `data: <RFC3339 时间戳>`，每 5 秒**——这是唯一的刷新信号：
    收到后重读 `/api/status` / `/api/tasks` 等端点重建视图。**不存在**任何
    「状态变更推送」事件，不要等待它。
  - **`: ping` 注释帧，每 25 秒**——心跳，仅用于防代理/杀软掐断静默连接，无需处理。
- 断线重连是客户端自己的职责（EventSource 自带重连即可）。

## 4. 契约锚点与变更感知

- **API 契约的唯一锚点是本仓库 `.trellis/spec/backend/console-api.md`**——
  Go 结构体 json tag 与前端类型都以它为准（需求规格 §18.2 同此锚点；
  原锚点 `web/src/types.ts` 已随前端迁出删除）。
- **你 fork 已有的 `types.ts` 即权威前端类型**：迁移当日已逐字段核对
  `TaskDetail` / `Doc` / `TaskContext` / `CtxRow` / `TaskSummary` / `RepoStatus` /
  `SpecFile` / `SnapshotMeta`，与本仓库 Go 侧**零漂移**。
- **上游 API 变更的感知方式**：
  1. console-api.md 先行更新（本仓库纪律：改 API 必先改该文件），并随
     **语义化版本**发布——**响应字段收缩或语义变化只发生在 minor/major 升级**，
     patch 版本不改契约；
  2. fork 侧以 `specrune --version` / release notes 对版本，按 console-api.md 的
     diff 对齐 types.ts；
  3. 兼容性护栏：字段只会**新增**（如 `meta` 透传 task.json 未知字段），不会静默
     改名——客户端对未知字段保持忽略即可向前兼容。

## 5. 本地起服务

```bash
specrune console              # 默认 127.0.0.1:7717，Ctrl-C 停止
specrune console --addr 127.0.0.1:8080
SPECRUNE_CONSOLE_ADDR=127.0.0.1:8080 specrune console
```

在 SpecRune 项目仓库（存在 `.trellis/`）内启动即可读到真实数据；
`/api/status` 自动定位当前仓库，其余端点用 `?root=<仓库绝对路径>` 指定。
