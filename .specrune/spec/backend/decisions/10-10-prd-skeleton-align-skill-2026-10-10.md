# 决策记录：10-10-prd-skeleton-align-skill

- 来源任务：`.specrune/tasks/archive/2026-10/10-10-prd-skeleton-align-skill`
- 归档日期：2026-10-10
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`backend`（按 implement.jsonl / check.jsonl 里的 `.specrune/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 备选方案

- **以骨架为准**（把 skill 收敛到 Goal/Requirements/Acceptance Criteria）：否决。
  skill 的 Out of Scope / Open Questions 是 Phase 1 收敛门槛（in/out-of-scope 显式、
  blocking open questions 为空）的落点，砍掉等于削门槛。
- **保留上游逐字一致**（骨架不动，只把 skill 多出的章节标为「按需追加」）：否决。
  「prd.md 被纠正格式」的根因正是骨架与 skill 不同；只标注不消除，返工照旧，
  且 §1.2 clean-room 本就不要求普通 prd 骨架与上游逐字一致。
- **只改骨架、不动 workflow §1.1**：否决。§1.1 是流程真值层，只改骨架会让
  workflow 继续教旧章节，冲突从「骨架 vs skill」变成「workflow vs skill」。
