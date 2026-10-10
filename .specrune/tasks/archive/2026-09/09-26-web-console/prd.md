# web console 查看详情：任务/规范/子代理与会话

## Goal

只读控制台目前三类区块「有列表、无详情」：任务看板点不开（看不到 prd/design/implement/record
正文与 implement.jsonl/check.jsonl 上下文条目）、规范文件只有元数据没有正文、子代理与会话指针
是纯表格（已有字段如 toolsSeen/message/exitCode 没展示）。本任务补齐三类详情视图，让控制台
真正坐实 §6.1-7 的「任务看板 + 规范覆盖视图」定位。

顺带修复一个现存缺陷：`/api/specs` 返回的 JSON 键是大写开头（`trellis.SpecFile` 没有 json tag），
前端按小写驼峰读取（`sp.path` / `sp.title` / `sp.bytes`），导致**规范表格现在显示的就是空白**。

## 范围裁决（用户已确认，2026-09-26）

三项全做：

1. **任务详情**——点开任务行，看 prd / design / implement / record 正文 +
   implement.jsonl / check.jsonl 上下文条目 + task.json 元数据（含归档任务）。
2. **规范文件内容**——点开规范文件，看 markdown 渲染正文。
3. **子代理/会话展开**——子代理行展开看 toolsSeen / message / exitCode / endedAt；
   会话行展开看全部字段。

## 已确认事实（2026-09-26 代码核对 + 实测）

| # | 事实 | 证据 |
|---|------|------|
| 1 | `/api/specs` 实际返回 `Path`/`AbsPath`/`Content`… 大写键（SpecFile 无 json tag），前端读小写键 → 规范表格空白；`Content` 后端早已返回且非空（实测 2344 字节），前端未使用 | 实测 `Invoke-RestMethod /api/specs`；core/internal/trellis/spec.go |
| 2 | `AbsPath`（本机绝对路径）被原样序列化进 API 响应，前端不需要它 | 同上 |
| 3 | 任务 ref 解析有安全收敛点 `trellis.ResolveTaskRef`：EvalSymlinks + within 检查，已修上游 #567 路径穿越；但它允许解析到仓库内任意位置，控制台端点需再收窄到 `.trellis/tasks/` 下 | core/internal/trellis/paths.go:295 |
| 4 | 任务产物文件名常量已存在：`FilePRD`/`FileDesign`/`FileImplement`（prd.md/design.md/implement.md）+ `FileImplementJL`/`FileCheckJL`；`TaskInfo.Raw` 保留 task.json 完整 map | core/internal/trellis/task.go |
| 5 | `implement.jsonl`/`check.jsonl` 已有解析器 `ReadContextFile`（含 research 示例行变体），console 可直接复用 | core/internal/trellis/store.go |
| 6 | 快照区已有详情范式：行展开 + `/api/snapshot` 拉正文；前端零运行时依赖（vanilla TS + Vite），无 markdown 库 | web/src/app.ts |
| 7 | 子代理 `SubagentEntry` 已含 toolsSeen/message/exitCode/endedAt 字段，只是前端没画；会话 `ListSessions` 返回动态 map，字段量小 | core/internal/ipc/methods.go；web/src/types.ts |
| 8 | 控制台所有 handler 只读磁盘（守护进程仅用于 status/subagents），新增详情端点直读磁盘即可，无架构障碍；`readOnly` 中间件统一挡写方法 | core/internal/console/console.go |
| 9 | 归档任务目前只显示计数（「已归档 N 个」），行数据 `archive` 已在 `/api/tasks` 返回 | core/internal/console/console.go handleTasks |

## Requirements

1. **改规格先行**（仓库约定）：需求规格追加新节（编号顺延，现最大 §17 → 新增 §18）
   「控制台详情视图」：三类详情的内容与只读边界、任务详情端点的路径安全约束
   （ref 必须解析在 `.trellis/tasks/` 之内）、API 键名对齐要求（struct json tag 与前端契约一致）。
2. **后端（core）**：
   - `trellis.SpecFile` 补 json tag（小写驼峰，对齐前端 types.ts），`AbsPath` 加 `json:"-"`。
   - 新增 `GET /api/task?root=&ref=`：返回 `{ meta, files, docs, context }`。
     meta = task.json 原始 map；files = 各产物存在性；docs = 存在的 md 产物正文
     （prd/design/implement/record/journal，按文件名枚举而非目录列举，不扫任意文件）；
     context = implement.jsonl / check.jsonl 解析条目。
     ref 经 `ResolveTaskRef` 解析后必须 within `.trellis/tasks`，否则 400/404；
     任务不存在 404。走既有 `readOnly` 中间件，无写路径。
3. **前端（web）**：
   - 任务表行可点击 → 行下展开详情面板：task.json 元数据 kv、产物正文（markdown 渲染）、
     jsonl 上下文条目表（文件/原因，示例行如实标注）。
   - 归档区从计数展开为表格，行同样可点开详情。
   - 规范行可点击 → 行下展开 markdown 渲染正文（content 已随 `/api/specs` 返回，无需新端点）。
   - 子代理行可点击 → 展开工具可见集 / message / exitCode / endedAt；会话行可点击 →
     展开该 map 全部字段。
4. **Markdown 渲染**：不引入 npm 运行时依赖（维持 vite 唯一 devDep），
   自写最小安全渲染器：**先整体 HTML 转义、再做有限结构转换**
   （标题/有序无序列表/围栏代码块/表格/行内代码/粗斜体/链接 http(s) 与相对 md），
   未知语法原样保留转义后文本。渲染失败退化为 `<pre>`。
5. **测试**：console 端点测试（详情 200 / 不存在 404 / 穿越与逃逸 ref 拒绝 / specs 键名与
   AbsPath 不外泄）；前端 `npm run build` 通过；`go test ./...`（core）全绿；`specs --check` 通过。

## Acceptance Criteria

- [ ] `/api/task?root&ref`：活跃与归档任务均返回详情；`ref=../../etc` 或仓库内 tasks 之外路径
      返回 4xx；不存在返回 404。
- [ ] `/api/specs` 返回小写驼峰键且含 `content`；响应中无 `absPath`。
- [ ] 控制台页面：点任务行看到 prd/design 正文与 jsonl 条目；点规范行看到渲染正文；
      点子代理/会话行看到展开字段；归档任务可列出并点开。
- [ ] markdown 渲染对含 `<script>` 的文件内容不产生可执行 HTML（转义优先）。
- [ ] `go test ./...`（core/ 下）全绿；`web` 目录 `npm run build` 成功；
      `task build:console` 后内嵌看板可用；`specs --check` 通过。
- [ ] 全部实现在新 worktree 的分支上完成，主工作区不动。

## Out of Scope

- 控制台写操作（§6.2 非目标，维持）。
- 会话历史内容查看（`specrune mem` CLI 已覆盖，控制台不重复）。
- 注入快照区改动（详情 + diff 已存在，不动）。
- 按需拉取规范正文（内容已随列表返回，本地服务体量可接受；以后文件多了再做懒加载端点）。
- markdown 全语法支持（不做图片、HTML 直通、脚注；未知语法退化为转义文本）。

## Notes

- 前端表格行展开沿用快照区的 `openXxx` state + 重渲染范式，不引路由库。
- 任务详情端点参数用 ref（活跃 = 目录名；归档 = `archive/<月>/<目录>`），
  与 CLI 的任务引用语义一致，前端不做路径拼接。
