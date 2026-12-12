# Review ledger

## Findings

### F1 · minor · core/internal/specrune/store.go `validateBranchMetadata`
Evidence: 守门只看 `task.json` 的 `branch` / `base_branch` 两个字段。任务从未记录工作分支（`task create --no-start` 且不再 `start`，或直提仓库）时两处守门都不触发——直提仓库本来就该放行，但「没走 start 的任务」是靠 `task start` 的既有预警兜的，这里管不到。
- R1 deferred: 判据要窄才不误伤纯本地/直提仓库；补上「branch 为空即视为 base」会与既有 `start` 预警重复，且在为 single-author 仓库凭空造约束。

### F2 · minor · core/internal/specrune/session.go `autoCommitWorkspace`
Evidence: 守门命中时 `AddSession` 写完记录后以非零退出（`CommitOutcomeBlocked`，与「被 .gitignore 拦住」同一处置），脚本化的收尾流程若只看退出码会以为整件事失败。
- R1 deferred: 这是既有语义（记录已落盘、`Pending`、重跑收敛），改成 0 退出会让「未提交」不可见；文案已在 stderr 与 `review.md` 之外的 help 里说明。

### F3 · nit · workflow 文本的 `Closes #<issue>` 示例
Evidence: GitHub/GitLab 用 `Closes #123`，Azure DevOps 的关联语法不同（`AB#123`）；文本里统一写 GitHub 形态。
- R1 deferred: 示例只示范意图（合并时自动关 issue），平台差异由 `task tracker` 一节负责；再写三种语法会挤占面包屑预算。

## Rounds

### Round 1 — 2026-12-11
Diff: working tree vs HEAD (86b7e2d8) — 9 个改动文件 + 1 个新测试
Reviewer: specrune-check（inline，主会话执行；`inline: weaker freshness`）
Candidate: green
Verdict: green
New: F1, F2, F3
Verified: none

Notes:

- 验收标准逐条对应（编号取自任务 issue #167 的 prd）：
  - AC1（base 上归档被拒 + 两条出路 + 豁免放行）→ `TestArchiveRefusesWrapupOnBaseBranch`；真 CLI 冒烟：在 `main` 上归档打印「拒绝归档…收尾提交属于任务的那条 PR…`git switch feature/smoke`…`--skip-branch-validation`」，切到 `feature/smoke` 后同一命令成功。
  - AC2（`session record` 不提交、落盘 `Pending`、非零退出）→ `TestSessionRecordSkipsAutoCommitOnBaseBranch`（断言 commit 数不变、日志含「跳过自动提交」与工作分支名、记录文件 `status: Pending`）。
  - AC3（有 `pr_ref` 时不再提示 tracker push）→ `TestRemoteStateHintSilentWhenPRLinked`。
  - AC4（文本面一致）→ 本仓 `workflow.md`、下游模板（`workflowtemplates.go` 与 `scaffold.go`）、`specrune-finish-work` 三份副本（assets / `.agents` / `plugins/claude`，哈希一致）、`spec/task-lifecycle.md` 新节 `#wrapup-rides-the-pr`、`sessions-memory.md` 第 5 点；面包屑新版经 `specrune context --mode phase` 与 `--step 3.3/3.4` 实读确认。
  - AC5（门禁）→ Linux 副本 `task pr` 全绿（lint 0 issues / 全部 Go 测试 / npm / 插件 / 构建），`specs --check` 通过。
- 已知行为变更（有意，写进 PR 描述）：`task archive` 在这条形状上从「告警放行」变成「拒绝」，给了 `--skip-branch-validation` 作显式豁免；`session record` 从「照常提交」变成「落盘 + Pending + 非零退出」。
