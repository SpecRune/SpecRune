# Review ledger

## Findings

（无）

## Rounds

### Round 1 — 2026-12-27
Diff: working tree vs HEAD（feature/12-27-human-on-the-loop）
Reviewer: inline（inline: weaker freshness；本会话无子代理派发工具，按派发上下文就地审查）
Candidate: green
Verdict: green
New: none
Verified: none

## 验证记录

- 模板与表面一致性：`cd core && go test ./internal/specrune -count=1` 通过（含 `TestPhase2ReviewLoopContract`、`TestPhase2BreadcrumbsCarryReviewLoop`、`TestAutonomousAfterStartContract`、`TestConfirmationGateLivesInTruthLayer`、`TestWorkflowDecisionPromotionGuidanceConsistent`、`TestReviewSkillSupportsCheckSubagent`、`TestAgentTextBudgets`、`TestSpecCheckGate` 等）。
- 技能体积：`.agents/skills/**/*.md` 合计 106489 B ≤ 106496 B（`TestAgentTextBudgets` 通过）；`.agents/skills` 与嵌入源逐字节一致（现有副本测试通过）。
- DSH goal：`node --test plugins/dsh/test/*.mjs` 50 passed / 5 skipped / 0 failed。
- 规范引用：`bin/specrune-dev.exe specs --check` 通过。
- 其它 Go 包：`./internal/fslock ./internal/ipc ./internal/decisions ./internal/mem ./internal/tracker ./internal/ui ./internal/jscompat` 全部通过。
- `go vet ./internal/specrune` 通过；`gofmt -l` 无输出；`git diff --check` 通过。
- `go test ./internal/cli -count=1` 的 6 个失败：`TestCodexHookProjectDisabled`、`TestDecideNonRepoAndMissingTextFileExit1`、`TestDoctorReportsDisabledProject`、`TestDoctorReportsPromptSurface`、`TestJSONCheckpointsNeverTouchStyle/decide.go:cmdDecideSpecConflict#1` 这 5 条在基线提交 9198029a 的独立 worktree 上复现；`TestHookServeBudgetMissExitsWithDedicatedCode` 在全量并发下偶发失败，隔离重跑通过，与本任务改动无关。
