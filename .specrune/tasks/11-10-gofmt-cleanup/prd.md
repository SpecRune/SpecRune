# 清理 cli 包预存 gofmt 问题

## Goal

修复 `core/internal/cli/help_test.go` 与 `core/internal/cli/prompt.go` 的 HEAD 预存 gofmt 格式问题（F5 遗留），使 `gofmt -l core/` 为空。

## Confirmed Facts

- 轮 2/4 检查（11-10-todo-breadcrumb，review.md F5）用 `git stash` 验证两个文件在 HEAD 即未过 gofmt，与本仓库近期任何改动无关。
- `gofmt -l core/internal/specrune/` 已为空（前次任务修过 skillsinstall.go）。
- 环境固有的 2 个 Go 测试失败（TestInstallSkillsUpdatesUnmodifiedOutdatedFile / TestInstallSkillsKeepsUserModifiedFile，/private/var 符号链接）与本任务无关，不要求修复。

## Requirements

- R1：`gofmt -w` 修复 `core/internal/cli/help_test.go` 与 `core/internal/cli/prompt.go`，diff 仅含格式修正，无语义变化。
- R2：修复后 `gofmt -l core/` 输出为空。
- R3：`go test ./internal/cli/ -count=1`、`go vet ./...` 通过。

## Acceptance Criteria

- [ ] `gofmt -l core/` 为空。
- [ ] 两文件 diff 仅格式变化。
- [ ] cli 包测试与 vet 全绿。

## Out of Scope

- 不修 /private/var 符号链接导致的 2 个环境固有测试失败（另回馈上游）。
- 不做其他风格化清理。

## Open Questions

- 无。
