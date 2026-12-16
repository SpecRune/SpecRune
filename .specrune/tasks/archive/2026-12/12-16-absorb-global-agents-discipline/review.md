# Review ledger

## Findings

（无 blocker / major / minor 发现。）

## Rounds

### Round 1 — 2026-12-16
Diff: working tree vs HEAD（branch `feature/absorb-global-agents-discipline`：两份 workflow 模板 + 安装副本、finish-work 与 recall 技能三处副本、`sessionrecord.go` 与两组测试）
Reviewer: inline（main session；inline: weaker freshness）
Candidate: green
Verdict: green
New: none
Verified: none
Notes:
- 验收标准逐项核对：
  1. `TestSessionRecordTestingEntriesAreVerbatim` 钉住 Testing 条目原样渲染为 `- go test ./...` / `- 未验证：…`，不再出现 `- [OK]`；`TestSessionRecordRoundTrip` 等旧记录解析测试仍过。
  2. `specrune-finish-work` 加入「Claim only checks you ran; an unverified criterion is recorded as unverified with the reason.」，嵌入源 /.agents/skills / plugins/claude/skills 三处逐字节一致（`TestSkillCopiesMatchEmbeddedSourceEverywhere`）。
  3. `recall.md` 加入「Project files outrank memory…A project's facts stay in that project's files.」，三处副本逐字节一致。
  4. native / tdd 模板与 `.specrune/workflow.md` 都含两条新原则，由 `TestTemplatesCarryUserPriorityAndDestructiveGate` 钉住；`specrune specs --check`、`specrune workflow sync --check` 通过。
  5. `go test ./internal/specrune/ ./internal/cli/ -count=1` 全绿；`go test ./... -count=1` 全绿；`TestAgentTextBudgets` 通过（`.agents/skills` 合计 112597 / 112640 字节，余 43 字节，未抬棘轮）。
- 其他验证：`task lint`（`go fix -diff ./...` 无输出、`golangci-lint run ./...` 0 issues）、`go vet ./internal/specrune/`、`git diff --check`、`node --test plugins/claude/test/package.test.mjs plugins/claude/test/install.test.mjs` 46/46 通过。
- 决策提升检查：这四条是规格之外的流程散文（模板与技能正文），改的是模板真值层本身，无待提升到 `.specrune/spec/` 的候选；旧记录格式不变，不需要改 sessions-memory 契约。
- 本轮仅写 `review.md`，未改代码、规格或模板。
