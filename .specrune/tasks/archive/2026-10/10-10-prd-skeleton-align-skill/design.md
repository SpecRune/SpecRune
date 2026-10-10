# 设计：prd.md 骨架对齐 brainstorm skill

## 1. 边界

改动面：`DefaultPRDContent`（骨架）、native / tdd 两份 workflow §1.1、安装副本
`.specrune/workflow.md`、`.template-hashes.json`、`docs/需求规格.md` §57、
`disk-format.md` §4、新增 `prdskeleton_test.go`。

## 2. 决策：以 skill 的 Artifact rules 为唯一权威

三处定义冲突时选 skill 为准。理由：skill 是 Phase 1 实际加载与执行的契约
（planning 面包屑点名它加载），骨架与 workflow 都只是它的载体；让载体服从权威，
比让权威迁就载体少一处特例。章节集从 Artifact rules 逐词映射：

| skill 措辞 | 骨架标题 |
|---|---|
| goal and value | `## Goal` |
| confirmed facts | `## Confirmed Facts` |
| requirements | `## Requirements` |
| checkable acceptance criteria | `## Acceptance Criteria` |
| out of scope | `## Out of Scope` |
| blocking open questions | `## Open Questions` |

## 3. 备选方案

- **以骨架为准**（把 skill 收敛到 Goal/Requirements/Acceptance Criteria）：否决。
  skill 的 Out of Scope / Open Questions 是 Phase 1 收敛门槛（in/out-of-scope 显式、
  blocking open questions 为空）的落点，砍掉等于削门槛。
- **保留上游逐字一致**（骨架不动，只把 skill 多出的章节标为「按需追加」）：否决。
  「prd.md 被纠正格式」的根因正是骨架与 skill 不同；只标注不消除，返工照旧，
  且 §1.2 clean-room 本就不要求普通 prd 骨架与上游逐字一致。
- **只改骨架、不动 workflow §1.1**：否决。§1.1 是流程真值层，只改骨架会让
  workflow 继续教旧章节，冲突从「骨架 vs skill」变成「workflow vs skill」。

## 4. 风险与回滚

- 存量任务的 prd.md 仍是旧章节：接受，不回填。
- 回滚：纯文本骨架与模板，revert 提交即恢复旧行为；无数据迁移。
