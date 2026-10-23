# 执行计划

## 开工前检查

- [ ] `git branch --show-current` 不是 `master`；否则 `git switch -c fix/record-before-archive-surfaces`。
- [ ] 确认 `.specrune/.version`、`.specrune/.template-hashes.json` 两处本地改动来源；
      它们不是本任务产物，**不得**混进本任务的提交。

## 步骤

1. [ ] `.specrune/spec/backend/quality-guidelines.md:220-229`
       提交顺序改为 `工作提交 → 记录会话 → 归档`，理由段同步。

2. [ ] `core/internal/trellis/assets/skills/specrune-continue/SKILL.md:35-36`
       两个终态分支补 `session record`，置于 archive 之前。

3. [ ] `core/internal/trellis/assets/skills/specrune-check/SKILL.md:42-43`
       交回 `specrune-finish-work`，不自造顺序。

4. [ ] `core/internal/trellis/assets/skills/specrune-finish-work/SKILL.md`
       已正确（描述句含 record → archive），不改；仅确认。

5. [ ] `core/internal/trellis/initbootstrap_prd.go:264-273`
       joiner 完成段补 `session record`，顺序与步骤 1 一致。

6. [ ] 同步 `.agents/skills/specrune-continue/SKILL.md`、
       `.agents/skills/specrune-check/SKILL.md`，逐字节等于 assets 版本。

7. [ ] `core/internal/trellis/workflow_consistency_test.go`
       抽 `assertRecordsBeforeArchive`；样本集扩到：finish-work 三份（回归）、
       assets 与 `.agents` 各两份技能、`quality-guidelines.md`、joiner PRD；
       check 技能走「指向 finish-work」分支。

8. [ ] 变异自查：逐处把 record 挪到 archive 之后，确认对应子测试变红后还原。

## 验证命令

```bash
cd core
go build ./... && go vet ./... && go test ./... -count=1
cd ..
specrune specs --check
```

## 风险与回滚点

- **风险**：扩展 `workflow_consistency_test.go` 的样本集时，`.agents/` 副本在
  某些检出（如 worktree 或未装 `.agents` 的 CI）不存在 → 测试 flake。
  对策：只断言**存在即校验**，文件缺失时 `t.Skip` 并打印原因，不制造假红。
  已有 `TestFinishWorkRecordsBeforeArchive` 对 `.pi`/`.opencode` 是硬依赖，
  沿用其既有假设即可——本任务不改变这个前提。
- **回滚点**：单个提交，revert 即回滚；无数据影响。

## 收尾顺序（本任务自身也遵守）

工作提交 → 更新 spec → `specrune task finish` → `specrune session record` →
`specrune task archive 10-23-fix-record-before-archive-surfaces`
