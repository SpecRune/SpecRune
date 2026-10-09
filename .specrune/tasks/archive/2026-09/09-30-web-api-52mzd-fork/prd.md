# 移除 web 前端，仓库收敛为纯 API（前端移交 52mzd fork）

## Goal

web 前端整体迁出本仓库：`web/` 源码与 `core/internal/console/webroot/` 内嵌产物删除，不留占位页。控制台（`internal/console`）收敛为**纯只读 JSON/SSE API**。前端由 52mzd 在其 fork（github.com/52mzd/SpecRune）上独立实现——该 fork 已大幅演进（统一工作台 + Tauri 桌面壳 `desktop/`），不依赖本仓库 serve 前端，本仓库持有的 `web/` 已是被其超越的旧版本，删除零损失。

## 背景与已裁决决策

- 2026-09-30 用户裁决：web 部分交给 52mzd；本仓库仅保留 API；**不需要占位页**（他做独立桌面客户端）。
- webroot 去向三选项（占位页 / 保留落盘点 / 运行时外挂目录）均已否决 → 直接清理。

## Requirements

### R1 代码移除
- `git rm -r web/`（含 node_modules 本就不在 git 内）。
- `git rm -r core/internal/console/webroot/`。
- `core/internal/console/console.go`：删 `//go:embed all:webroot`、`webrootFS`、`/assets/` 静态资源 handler、`serveIndex` 的 webroot 读取分支。
- `core/internal/console/ui.go`：整个 `pageHTML` 内联单页删除（它早被 web/ 取代，现无消费者）。
- `GET /`（mux 的 `/` 兜底）收敛为一行纯文本：`SpecRune console API v{version} — 前端已迁出：github.com/52mzd/SpecRune`，`Content-Type: text/plain; charset=utf-8`。`/api/*` 之下的路由与 404 语义**不变**。
- Go 注释里的对齐锚点改写：`taskdetail.go:32`、`spec.go:14`（`web/src/types.ts` → `console-api.md` 规范）。

### R2 构建与 CI 清理
- `Taskfile.yml`：删 `build:console` 任务；`default` 去掉对它的调用；头注与 vars 注释里 webroot/npm 相关表述改写（「webroot 已提交，无需 npm」的免责句删除）。
- `.github/workflows/ci.yml`：删 setup-node、重建 web 前端、webroot 漂移检查三步及其头注中相关表述。
- `.github/workflows/release.yml`：同上（setup-node / 重建 web 前端 / webroot 漂移检查）。
- `.gitignore` / `.gitattributes`：清掉 web 专属条目（node_modules 等，若存在）。
- 注意区分：release **产物资产**（二进制）相关的 `assets` 字样与 webroot 无关，勿误删（`cli/upgrade*.go` 属于前者）。

### R3 规格与文档对齐（改行为先改规格）
- `docs/需求规格.md`（§N 只追加不重排，废弃内容保留编号标「已废弃」）：
  - §2 决策表「产品形态 CLI + 本地 Web 控制台」→ 改写为「CLI + 只读 API（前端由社区 fork 独立实现）」。
  - §3.1 组件树：删 `web/` 行；`console/` 行去掉「内嵌静态资源（go:embed）」；「Go module 为什么放 core/」理由段中 `web/node_modules` 论据改写（该论据消失，但 core/ 独立 module 的结论保留）。
  - §6.1-7 只读控制台范围 → 收敛为只读 API；§6.2「控制台写操作」表述同步。
  - §10.3 「HTTP + SSE（控制台）」行去掉 go:embed 内嵌前端表述。
  - §18.2 「json tag 必须与 web/src/types.ts 逐字一致」→ 锚点改为 `.trellis/spec/backend/console-api.md`（API 契约以该规范为准，前端按它对齐）。
  - §21 控制台视觉系统与板块导航 → 标「已废弃（2026-09-30，前端迁出至 52mzd fork）」，保留编号。
  - 其余提及 web/前端/webroot 的行顺带校正（§13 环境变量表 console 行等）。
- `.trellis/spec/backend/console-api.md`：删「内嵌前端产物」相关小节；前端对齐段落改写为「前端已迁出，契约锚点是本文件」；补充一行指向 52mzd fork。
- `.trellis/spec/backend/index.md`、`directory-structure.md`：去掉 web/ 与三方对齐表述。
- `docs/功能对比-与上游Trellis.md`：控制台作为差异化能力的表述核对改写（控制台前端不再随本仓库分发，API 仍是差异化能力）。

### R4 交接契约（给 52mzd）
- 任务目录产出 `handoff.md`：API 端点清单（`/api/status|tasks|task|snapshots|snapshot|specs|sessions|subagents|events`）、SSE 事件格式、契约锚点（console-api.md + 需求规格 §18）、上游 API 变更时 fork 侧的感知方式（specs 对齐 + 语义化版本）、他 fork 已有的 types.ts 即权威前端类型。

## 约束

- 不改任何 `/api/*` 行为与响应字段（json tag 一字不动）——52mzd 的客户端正消费它们。
- Go 代码只在 core/；所有 go 命令在 core/ 下执行。
- 上游 Trellis 代码禁止 import 与复制。

## Acceptance Criteria

- [ ] `cd core && go build ./... && go vet ./... && go test ./...` 全绿。
- [ ] `task lint` 过；`task build` 出二进制（无 node 依赖）。
- [ ] `specrune console` 启动后：`/api/status` 等 9 个端点行为不变（既有契约测试过）；`GET /` 返回一行纯文本含版本号；`/assets/` 不再存在（404/兜底文本）。
- [ ] 仓库内 `rg -l 'web/src/types.ts|webroot|build:console'` 无残留（需求规格「已废弃」标注与 task 目录产物除外；ci.yml/release.yml/Taskfile 零命中）。
- [ ] 需求规格 §N 编号未重排，§21 保留编号标废弃。
- [ ] handoff.md 交付，含端点清单与契约锚点。
