# Review ledger

## Findings

### F1 · major · core/internal/cli/workflow.go:147

Evidence: 按 req:guides/cli-command-inventory#help-coverage，子命令与命令组共享帮助。初版的 `workflow describe --help` 仅输出一行用法，缺少同组模板与列表选项。

- R1 open: 三种帮助令牌应返回本组帮助。覆盖输出一致、无写入和参数中的帮助词。
- Fix1 fixed: `describe` 的三种帮助令牌复用 `workflow --help`。组帮助与用法错误共用 `workflowDescribeHelp`，保留 `--repo help` 和 `--` 后的数据语义。
  Proof: `core/internal/cli/workflow_describe_test.go:115` 的 `TestWorkflowDescribeGroupHelp` 在修复前三次报子命令与组帮助输出不一致，`core/internal/cli/help_flags_test.go:260` 的 `TestFlagHelpParity` 同时报缺少 `--json` 帮助锚。修复后两项与 `TestWorkflowDescribeUsage`、帮助短路和 JSON 检查点定向回归均通过。

- R2 verified: F1。复核三种帮助令牌的组帮助输出和数据参数不误触，隔离环境下帮助、JSON 与只读测试通过。

## Rounds

### Round 1 — 2026-12-31

Diff: staged changes against dfe9e80a
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F1
Verified: none

### Round 2 — 2026-12-31

Diff: staged changes against dfe9e80a
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Verified: F1
