# 实施清单

## 前置检查

- `git branch --show-current` 不是 master；工作区干净；`.specrune/.version`、`.template-hashes.json` 无意外改动（有则按上次做法
  先单独 chore，不混进本分支）。
- 已知状态：`.specrune/workflow.md` 比 CLI 模板多 3 行（`bdea3375` 的本仓定制），哈希清单与它不一致是如实状态——**不要 `--force`**。
- 已知风险：任务期间若发生自动升级或有人跑 `specrune update` / `skills install`，`.agents/skills/specrune-review/` 按刷新规则会被
  判为用户改动而保留，但仍要在每次提交前核对 `git diff -- .agents/skills/specrune-review/` 完整。

## 步骤（先让守护变红，再让它变绿）

1. **新守护测试**：`core/internal/specrune/review_mutation_gate_test.go`，`TestReviewVerifiedNeedsProofEverywhere`：
   读技能源（`assets.Skills()` 里 `specrune-review` 的 `SKILL.md` 与 `references/*.md`）、`.specrune/spec/phase2-review.md`、
   两套模板的 review 与 fix 步骤正文、`.specrune/workflow.md`，断言 design D5 的 token，并对所有面断言不含 `(prose)`。
   `TestPhase2ReviewLoopContract` 的关键句清单加 `Proof:`。先跑：**期望红**，红的原因是各面都还没有 token。
2. **技能源** `core/internal/specrune/assets/skills/specrune-review/SKILL.md`（在作者 `0c0ec2eb` 文本的基础上）：
   1. Cloud mirror 节原文搬到 `references/cloud-mirror.md`（头部一句来源与触发条件），SKILL.md 留一句指向。
   2. Status 规则：范围 + 二选一证据 + 判据句 + `Proof:` + 没有证据停在 `fixed` + 指向 references；保留作者「绿着不等于修好」的解释。
   3. Every round 第 1 步：按 Status 规则收口；`Proof:` 是要核对的证据，不是 check 重做的动作。
   4. Fix rounds：加一句「行为类 blocker/major 的修复方记证据；inline 时主会话即修复方」。
   5. 账本示例 F1 下加一行 `Proof:`。
   6. 新建 `references/mutation-proof.md`（design「证据的契约」1–5 + 六步变异与还原纪律 + 不要求的情形 + 示例；示例路径用不存在
      的 `src/…` 形态；不出现 K12 的路径 token）。
   7. 同步到 `.agents/skills/specrune-review/` 与 `plugins/claude/skills/specrune-review/`（SKILL.md 与两个 references）。
   8. 实测 SKILL.md ≤ 11788 B。
3. **规范**：`.specrune/spec/phase2-review.md` R1 状态机改写、新增 R7「变异证据」、守护机制节登记新测试、迁移节补一句；
   `.specrune/spec/subagents.md:207-208` 改写；`.specrune/spec/index.md` 的 phase2-review 行覆盖范围补「变异证据」与 R7。
4. **模板**：`core/internal/specrune/scaffold.go` native 2.2 正文加半句（有 `Proof:` 行才能 `verified`）、2.3 正文加半句
   （修复方记 `Proof:` 行：先红或变异，仍不关闭）；`core/internal/specrune/workflowtemplates.go` tdd 2.4 / 2.5 同样两处。面包屑块不动。
5. **安装副本** `.specrune/workflow.md`：手工同步步骤 4 的两处（与模板渲染后的形态逐字一致），保留末尾 3 行定制。
6. **验证**（见下）。全绿后进入 Phase 2.2 审查。

## 验证命令

```bash
# 守护与闸门（快，每次改完就跑）
cd core && go test -count=1 ./internal/specrune/ -run 'TestReviewVerified|TestAgentText|TestSkill|TestSpecCheckGate|TestPhase2|TestCheckAgents|Consisten|InstalledSkills|WriteTime'
# 包全量
cd core && go test -count=1 ./internal/specrune/
# 静态检查与规格
task lint && cd core && gofmt -l . && cd ..
specrune specs --check
specrune workflow sync --check
# 预算实测
wc -c .agents/skills/specrune-review/SKILL.md .agents/skills/specrune-review/references/*.md
# 建 PR 前门禁：WSL，Linux 原生文件系统上的同提交副本（见项目记忆的做法）
```

## 负例（审查阶段做，结果记入 review.md）

- 逐一临时移除一个面里的 token（技能源的 `byte-for-byte`、规范的「变异」、native 模板 fix 步骤的 `mutation`、安装副本的那一句），
  各跑一次新守护测试，确认它点名那一面变红；还原。
- 在技能源里临时加回 `(prose)`，确认守护变红；还原。

## 风险文件与回滚点

- `.specrune/workflow.md`：手工同步一句，git 可恢复；任何时候不要 `--force`。
- `.agents/skills/specrune-review/`：安装副本，必须与源逐字节一致（有测试锁）；提交前核对。
- `.template-hashes.json`：不手改；被自动升级改动时单独 chore。
- `core/internal/specrune/scaffold.go`、`workflowtemplates.go`：模板正文改动会让 `TestPhase2*` 与安装副本相关断言联动，改完立即跑验证命令第一行。
