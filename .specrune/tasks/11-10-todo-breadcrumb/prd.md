# workflow 面包屑加 todo 跟踪指令

## Goal

让 SpecRune 主会话在执行阶段把工作流步骤同步到宿主的 todo UI：在 native 与 tdd 两个 workflow 模板源的全部 in_progress 面包屑变体中，加一句宿主无关的 todo 跟踪指令。

## Confirmed Facts

- DSH 的 todo UI（composer 卡片）显示当前会话的 todos 投影，由模型侧 `todo_write` 工具整表替换驱动；列表属于单一会话，子代理写入只进子会话投影，主界面不可见。
- Claude Code 有同名的 `TodoWrite` 工具，语义一致（整表替换）。
- `.specrune/workflow.md` 是安装产物，逐轮面包屑由模板源渲染；native 模板源在 `core/internal/specrune/scaffold.go` 的 `DefaultWorkflowMD()`，tdd 模板源在 `core/internal/specrune/workflowtemplates.go` 的 `tddWorkflowMD()`。
- 本项目 `.specrune/workflow.md` 的 in_progress 面包屑已手工加入验证版指令，`specrune update` 会覆盖，需要模板源同步。
- SpecRune 是多宿主的（claude/codex/opencode/pi/dsh），指令必须写成 "when it has one" 的条件式，不能点名 DSH。

## Requirements

- R1：native 模板 `DefaultWorkflowMD()` 的三个 in_progress 面包屑（`in_progress` / `in_progress-inline` / `in_progress-check-inline`）各加一句 todo 跟踪指令。
- R2：tdd 模板 `tddWorkflowMD()` 的三个 in_progress 面包屑变体同步。
- R3：措辞宿主无关：提到 todo 工具但不绑定具体宿主名，条件式（"when it has one"）。
- R4：指令说明整表替换语义（replace the whole list at each dispatch/completion）。
- R5：相关 Go 测试（breadcrumb 内容测试、模板测试）不回归；若有对面包屑逐行断言的测试需同步更新。
- R6：`go test ./...`、`go vet ./...`、`gofmt` 通过。

## Acceptance Criteria

- [ ] 六个面包屑变体（native 3 + tdd 3）都含 todo 跟踪指令。
- [ ] 指令不出现 DSH / DeepSeek 等宿主专名。
- [ ] 既有测试全绿，无跳过。

## Out of Scope

- 不改 plugins/dsh（子代理定义、panel）。
- 不做 goal 整合的文档或指令（另议）。
- 不 bump 模板迁移版本（验证轮，是否发版另定）。

## Open Questions

- 无。
