# Review ledger

## Findings

### F1 · minor · .specrune/spec/cli-commands.md:1
Evidence: `specs --check --verbose` 报 `retired-budget`：退役块占 15%（14/90 行）超 10% 阈值。警告级、不计退出码，`specs --check` 与 `specs --verify --strict` 均通过。
- R1 deferred: 退役记录是历史移植说明，删除需单独评估；不影响门禁与验收标准，随下次瘦身处理。

### F2 · minor · .specrune/spec/core/injection-chain-impl.md:48
Evidence: 薄规格边界要求符号名放进 assert 围栏而非散文；该文件及 `codex-host.md` 等存量迁移文本仍散见符号名（如 `RenderSessionStable`、`SkipGit`、`BuildBreadcrumb`）。不影响 `specs --check`、`specs --verify --strict` 与测试。
- R1 deferred: 存量迁移文本的残留风格债，涉及大范围改写，另开任务处理更合适；本轮验收标准（关键块有验证方式、无悬空引用和重复契约、严格模式通过）不受影响。

## Rounds

### Round 1 — 2026-12-25
Diff: working tree vs HEAD（71 个文件变更 + 任务/测试新增文件）
Reviewer: inline（weaker freshness）
Candidate: green
Verdict: green
New: F1, F2
Verified: none
Checks:
- `specrune specs --check` → exit 0（无悬空引用、无孤儿、无断言判假；24 条文档示例为警告级）
- `specrune specs --verify --strict` → 527 块 / 527 有关联验证 / 0 缺失，exit 0
- `cd core && go vet ./...` → exit 0
- `cd core && go test -count=1 ./internal/specrune` → ok（含 TestSpecCheckGate、技能副本一致、预算棘轮）
- `node --test plugins/dsh/test/package.test.mjs` → 22 pass / 1 skip
- `cd core && go test ./internal/cli` 有 8 条既有失败（TestHookClaudeNotARepo、TestDoctorReportsPromptSurface、TestCodexHookProjectDisabled、TestDecideNonRepoAndMissingTextFileExit1、TestUpgradeNpmChannelNeverTouchesGitHub、TestJSONCheckpointsNeverTouchStyle/decide.go:cmdDecideSpecConflict#1 等），在干净 HEAD 的临时 worktree 复现同样红，与本任务无关，不列为 finding。
