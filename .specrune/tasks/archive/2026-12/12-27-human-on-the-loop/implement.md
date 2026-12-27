# 实施计划：激活后自动闭环

## 开工前检查

- [ ] 确认分支与任务：`git branch --show-current`（`feature/12-27-human-on-the-loop`）、`specrune task current --json`
- [ ] 基线测试红绿：`cd core && go test ./internal/specrune -run 'TestPhase2ReviewLoopContract|TestPhase2BreadcrumbsCarryReviewLoop|TestConfirmationGateLivesInTruthLayer|TestWorkflowDecisionPromotionGuidanceConsistent|TestReviewSkillSupportsCheckSubagent' -count=1`、`node --test plugins/dsh/test/goal-host-contract.test.mjs`
- [ ] 记录技能总字节：`.agents/skills/**/*.md` 合计 ≤ 106496（当前 106256）

## 步骤

- [ ] 1. 改 `core/internal/specrune/scaffold.go` 的 `DefaultWorkflowMD()`：Core Principles 加「激活后自动闭环」；四个 Phase 2 面包屑与 completed 面包屑去掉停点、加 `never ask the user` / `change approach` / `session record`；1.4 写明最后确认；2.2/2.3 改为策略检查点 + 硬死锁；3.2 可判定触发与提升 fallback；3.3/3.4 写明不询问。
- [ ] 2. 改 `core/internal/specrune/workflowtemplates.go` 的 `tddWorkflowMD()`：同样处理（无 implement-inline 变体；注意 tdd 模板是原始字符串、不能有反引号）。
- [ ] 3. 生成并同步 `.specrune/workflow.md`（与 native 模板逐字一致）；更新 `.specrune/.template-hashes.json` 的 workflow 哈希。
- [ ] 4. 改共享技能源并同步 `.agents/skills` 副本（逐字节一致）：
  - `specrune-review/SKILL.md`：blocker/major 不可 defer/reject；Round cap → strategy checkpoint + hard deadlock；promotion fallback；out-of-scope 处理。
  - `specrune-finish-work/SKILL.md`：去掉 ask once / prompt；其他完成任务只列出并归档绑定任务；不确定 dirty path 按无关处理。
  - `specrune-update-spec/SKILL.md`：Step 2 模糊改为留记录，不 prompt。
  - `specrune-brainstorm/SKILL.md`：artifact rules 的 `otherwise only prompt` 改为写会话记录。
  - 检查技能总字节仍 ≤ 106496，超出则压缩同义措辞。
- [ ] 5. 改 `plugins/dsh/skills/specrune-goal/SKILL.md`：默认在 `task start` 确认轮创建 goal；移除 3 轮交账本 / blocker/major 需用户同意；评审策略检查点与 review 技能一致；`ask_user_question` 只留硬死锁与用户自有决策。
- [ ] 6. 改规范：`.specrune/spec/phase2-review.md`（R3/R5/已知边界/守护/验证）、`.specrune/spec/task-workflow.md`（新增 `#autonomous-after-start` 块并更新 index 行）、`.specrune/spec/subagents.md`（3 轮预算 → 策略检查点）。
- [ ] 7. 更新守护测试：`workflow_consistency_test.go`（`TestPhase2ReviewLoopContract`、`TestPhase2BreadcrumbsCarryReviewLoop`、`TestWorkflowDecisionPromotionGuidanceConsistent`，新增 `TestAutonomousAfterStartContract`）、`agents_consistency_test.go`（review 技能新 tokens）、`plugins/dsh/test/goal-host-contract.test.mjs`（E、H 等锁句）。
- [ ] 8. 同步 `.specrune/.template-hashes.json` 中改动过的受管文件哈希（workflow、config、技能副本）。

## 验证命令

```powershell
cd core; go test ./internal/specrune -run 'TestPhase2|TestConfirmationGate|TestWorkflowDecision|TestReviewSkill|TestAgentTextBudgets|TestSpecCheckGate|TestEveryTemplate|TestBreadcrumb' -count=1
go test ./internal/specrune ./internal/cli
cd ..; node --test plugins/dsh/test/*.mjs
bin/specrune.exe specs --check
```

Windows 原生 `go test ./...` 偶发 Access denied 假红可单测重跑；全量 `task pr` 可用 Linux 副本按记忆中的 tar 复制法。

## 风险文件与回滚点

- 高风险：`scaffold.go` / `workflowtemplates.go`（模板正文被大量测试锁定）、四份 SKILL.md 的字节棘轮、DSH `goal-host-contract.test.mjs` 的锁句。
- 回滚：任何一步失败都直接改回文本，无数据变更；提交前保留 `git diff` 审阅。`task start` 之前不启动实现。
