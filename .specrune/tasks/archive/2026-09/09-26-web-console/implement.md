# 实施清单：web console 查看详情

前置：在独立 worktree 分支上工作（主工作区不动）。go 命令一律在 core/ 下执行。

## 步骤

1. **改规格**：docs/需求规格.md 追加 §18「控制台详情视图」（§18.1 背景 / §18.2 契约 /
   §18.3 非目标），按 design.md §3 的要点写。编号只追加，不动既有节。
2. **SpecFile json tag**：core/internal/trellis/spec.go 按 design.md §1.1 改 struct tag，
   `AbsPath` 加 `json:"-"`；全仓 grep SpecFile 序列化消费方（含 _test）确认无大写键依赖残留。
3. **FileRecord 常量**：core/internal/trellis/paths.go 补 `FileRecord = "record.md"`
   （与 FilePRD 等并列）。
4. **/api/task 端点**：core/internal/console/ 新增 taskdetail.go（handler + 响应类型 +
   1MB 截断 + within 收窄），console.go mux 注册 `/api/task`。
5. **console 测试**：core/internal/console/ 下按 design.md §1.3 七条写表驱动测试
   （临时仓库 fixture，httptest）。
6. **前端类型与 API**：web/src/types.ts 补 TaskDetail/CtxRow/SpecFile 字段；
   web/src/api.ts 加 fetchTask。
7. **markdown 渲染器**：新建 web/src/md.ts（escape-first，按 design.md §2.3 范围实现）。
8. **交互**：web/src/app.ts 挂 openTask/taskDetail/openSpec/openSub/openSess state；
   任务行（含归档）点击展开详情、规范行展开正文、子代理/会话行展开字段；
   归档计数改可折叠表格。web/src/styles.css 补样式。
9. **构建与回归**：
   - core/：`go build ./... && go test ./...` 全绿；
   - web/：`npm run build` 成功；
   - 仓库根：`task build:console` 后起 `bin/specrune console --no-daemon`，浏览器人工过一遍
     三类详情（本仓库为活体样本：活跃任务 09-26-web-console、归档若干、规范若干）。
10. **specs --check**：`bin/specrune specs --check`（或 core 下 go run）通过。

## 验收对照

见 prd.md Acceptance Criteria，逐条勾选后交 check。
