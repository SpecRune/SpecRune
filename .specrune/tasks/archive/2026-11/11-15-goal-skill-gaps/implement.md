# Implement — specrune-goal 补四件套齐全检查与决策落账

> 回填说明：实现与两轮评审完成后补。勾选依据是实际执行记录与可复现命令。

## 前置检查

- [x] 分支 `fix/panel-wizard-step-fn`，工作区干净（开工时）
- [x] 基线：`node --test plugins/dsh/test/goal-host-contract.test.mjs` → 38/38
- [x] 确认改动面只有 `plugins/dsh/skills/specrune-goal/SKILL.md`（405 行）

## 实施清单

- [x] **R1 四件套齐全检查**：`## Before archiving` 插入第 1 步（复杂任务判定：有 design.md 或验收>5；四件套存在且非空；design.md 含 `## 备选方案`；implement.md 至少一个勾选项；缺失回补实质内容而非 touch 空文件）。原 1-5 顺延为 2-6。
- [x] **R2 决策落账**：`## Stopping` 第 2 条附近加「Record the answer in the task artifacts」。
- [x] **R3 防重复提问**：「Before asking, check whether this run already asked the same question」+ 上次回答为空要说明。
- [x] **R4 先看现有实现**：`## Phase coverage` Execute 段加「read the existing implementation first」。

## 验证命令与结果

```bash
cd plugins/dsh && node --test test/goal-host-contract.test.mjs
# tests 38 / pass 38 / fail 0   ← 含 J 组「record 在 archive 前（按步号 4<5）」

specrune specs --check
# 通过，无悬空引用
```

## 收尾（Phase 3）

- [x] 四件套齐全（本文件即补的 implement.md）
- [ ] `specrune-dsh install` 同步运行时副本 + diff（AC7）
- [ ] `session record` → `task finish` → `task archive` → `update_goal complete`

## 风险 / 回滚

- 改动单文件，`git revert` 即可；运行时用 `specrune-dsh install` 回落
