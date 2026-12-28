# Review ledger

## Findings

### F1 · major · core/internal/specrune/goal_state.go:13
Evidence: 第 1 轮独立检查者在 DSH 夹具授权后把 config.yaml 的 dispatch.mode 从 auto 改到 inline。workflow.state 已切换到内联流程，原授权的 begin implement 仍被放行，违反第一项验收。
- R1 open: 授权范围未包含有效项目配置。

### F2 · major · core/internal/specrune/goal_state.go:32
Evidence: 第 1 轮独立检查者在已关联在线 Issue 的 Codex 任务保留 prd.md。task doc prd 改变后，旧授权仍可开始实施。目标范围未以任务实际正文为准。
- R1 open: 本地正文路径不适用于已关联的在线任务。

## Rounds

### Round 1
Diff: feature/shared-goal-guard vs f5b98da9
Reviewer: specrune-check
Operation: e7cab4c020b379f10eecfe6d72bf3708
Notes: 独立检查者报告 F1、F2 后子会话中断，未提交最终候选；协调会话据已收到的两项复现报告记录本轮失败，不作通过依据。
Verdict: red
New: F1, F2
Verified: none

### F1
- Fix1 fixed: 新的 goalConfig 按读取到的配置原文计算摘要并纳入计划，配置改变则拒绝旧授权。
  Proof: core/internal/specrune/goal_guard_test.go:265，在 core 执行 go test -count=1 -run '^TestGoalGuardPlanningAuthority$' ./internal/specrune，dispatch 修前收到 Allow:true Reason:reserved，修后为 changed。
### F2
- Fix1 fixed: 从同一份项目配置判断追踪方式，复用 taskHasTrackerIssue 判定已关联事项。在线已关联任务不签发本地授权，尚未关联的本地任务保留。
  Proof: core/internal/specrune/goal_guard_test.go:281，上述命令中 linked 修前对残留文件返回 consent 和 scope，修后为 plan 且无 scope，未关联对照仍有 scope。

### F1
- R2 verified: `core/internal/specrune/goal_state.go:15-39,70-74` 将项目配置纳入规划摘要。已核对修复证据，`TestGoalGuardPlanningAuthority/dispatch` 通过，授权后切换派发模式返回 `changed`。

### F2
- R2 verified: `core/internal/specrune/goal_state.go:28-34` 对已关联在线 Issue 的任务停止签发本地授权。已核对修复证据，`TestGoalGuardPlanningAuthority/linked` 通过，未关联的本地任务仍可取得 `scope`。

### Round 2
Diff: working tree vs f5b98da9
Reviewer: specrune-check
Operation: 1fd9ff65c91c65a74a80a79ef932936b
Candidate: green
New: none
Verified: F1, F2
Verdict: green
