# specrune-goal 补四件套齐全检查与决策落账

## Goal

把多角度测试（`docs/specrune-goal-multitest.md`）暴露的 4 个缺口补进技能正文。
**纯技能改动**，不动 core / plugin / install。

## Confirmed Facts

来源：`docs/specrune-goal-multitest.md`（2026-11-15 多角度测试，独立 clone 真跑）。

- **四件套缺失系统性**：一个 8 条验收、有真实技术决策的复杂任务，实际只建了 `prd.md` 与
  `review.md`，缺 `design.md`、`implement.md`；3 轮 check 都没报这个缺失。
- **根因**：`SKILL.md` 对 design.md/implement.md 只有 1 处提及（`task start` 拒绝条件），
  **没有任何「交付前四件套齐全」的要求**；对 `prd.md` 的勾选纪律却写了整节。
- **ask_user_question 回答会丢**：首次提问的 tool/result 为空，导致同一问题问了两次
  （seq 539 → 540 空 → seq 621 重问）。
- **用户决策不落工件**：check 的 F3 指出「用户选了 a」只存在于代码注释，任务工件层无法核实。
- **装饰性重复改动**：F2 加了与现有规则逐字重复的 CSS，注释理由不成立。

## Requirements

### R1（P0）Before archiving 加「四件套齐全」检查

在 `## Before archiving` 的有序清单里、`specs --check` 之前加一步：复杂任务
（有技术决策，或验收 >5）必须有 `prd.md` + `design.md` + `implement.md` + `review.md`。
`design.md` 至少含 `## 备选方案`；`implement.md` 必须有勾选项，收尾时逐项核对。
**缺失不是补空文件，是回到对应阶段补实质内容。**

### R2（P1）用户决策必须落进工件

任何 `ask_user_question` 的问答，都要记进任务记录（review.md 或单独 decision 段），
写清「问了什么、用户选了什么、为什么」。理由：审计链缺口（F3）。

### R3（P2）防重复提问

问之前先查本次运行是否已问过同一问题（翻会话/台账）；若上次回答为空（超时/未送达），
重问时要说明「上次未收到答复」。

### R4（P3）先看已有什么，再动手

在 Phase 2 的 execute 说明里补一句：改样式/函数前先读现有实现，确认要加的东西是否已存在
（针对 F2 的装饰性重复）。

## Acceptance Criteria

- [x] `## Before archiving` 的清单里有一整步检查四件套齐全（第 1 步），且写明「复杂任务」的判定与「补实质内容而非空文件」。
- [x] 技能里明确要求：任何 ask_user_question 的问答都要落进任务工件。
- [x] 技能里写明「问之前先查是否已问过；上次回答为空要说明」。
- [x] Phase 2 execute 说明里有「先读现有实现再动手」。（Execute 段）
- [x] 只改 `plugins/dsh/skills/specrune-goal/SKILL.md`（+ 本任务工件），`git diff` 不触及 core / plugin / install。
- [x] 既有测试 `goal-host-contract.test.mjs` 仍 38/38（已跑） 通过（新增段不得破坏 J/K 组断言）。
- [x] 改完跑 `specrune-dsh install` 同步运行时副本，`diff` 确认一致。（440 行逐字节一致）

## Out of Scope

- 不改 `stripStateBlocks`、不改插件、不改 DSH。
- 不改 review 五条硬约束、Never call 清单、Checkbox discipline 已有内容（只增不减）。
- 不重新设计宿主权威模型（已校正过）。
