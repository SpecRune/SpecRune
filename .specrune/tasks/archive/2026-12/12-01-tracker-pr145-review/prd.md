# 外部追踪 PR 145 第三方复审与修复

## Goal

对 feature/external-task-tracker 的完整 PR diff 做独立复审，核实前两轮内部自审漏掉的 7 条发现是否真修好，并给出可判定的评审台账

## Confirmed Facts

- PR 内容 = `git diff master..HEAD`（10 个提交，79 文件 +6244/−62）加上当前工作树里 13 个文件的修复改动。
- 前两轮台账在 `.specrune/tasks/archive/2026-12/11-30-external-task-tracker/review.md` 与 `.specrune/tasks/archive/2026-12/12-01-tracker-mode-setup/review.md`，均由写代码的同一 inline 会话自审。
- 工作树已包含 7 条发现的修复（push 语义、注入退化、归档提醒词表、CRLF、补建正文形态、归档清缓存、UTF-8 截断/Azure 渲染），并配套新增 8 个测试。
- 门禁命令在 `core/`：`go build ./...`、`go vet ./internal/...`、`gofmt -l ./internal`、`go fix -diff ./...`、`golangci-lint run ./...`、`go test ./internal/... -count=1`、`dist/specrune.exe specs --check`。

## Requirements

- 复审以 PR diff（工作树 vs master）为对象，不复用前两轮的对话记忆。
- 每条发现必须能追溯到 prd/design 的验收标准、`check.jsonl` 里的规范、或本 skill 的清单；否则至多记为 nit，不得阻塞绿灯。
- 复审不改代码、不改规范、不改任务产物，只产出 `review.md` 台账内容。

## Acceptance Criteria

- [ ] 前两轮台账里 status 为 open/fixed 的条目，按当前 diff 逐条给出 verified / reopened 判定
- [ ] blocker 级行为（在线模式 `task tracker push` 不抹 issue 正文三节）有可复现的证据，而不是只读代码断言
- [ ] 新增测试确实会在旧行为下失败：至少一条阻塞级行为有「改回旧实现即红」的证据
- [ ] 门禁实跑：build / vet / gofmt / go fix / golangci-lint / go test / specs --check 全绿且有输出
- [ ] 台账给出本轮 New / Verified 清单与 `Candidate: green|red`
- [ ] 剩余 open 条目为零，或每条都写明阻塞理由与建议归属

## Out of Scope

- 修改产品代码、规范文件或任务产物
- 记录最终 Verdict、把任务标绿或归档
- npm / plugins 两层的测试（本 PR 未触及这两层源码）

## Open Questions

（无）
