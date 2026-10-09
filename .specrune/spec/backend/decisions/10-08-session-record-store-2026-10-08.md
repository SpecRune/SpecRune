# 决策记录：10-08-session-record-store

- 来源任务：`.trellis/tasks/archive/2026-10/10-08-session-record-store`
- 归档日期：2026-10-08
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`backend`（按 implement.jsonl / check.jsonl 里的 `.trellis/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 备选方案

| 备选 | 否决理由 |
|---|---|
| 直接全量跟进上游 PR #618（连身份一起退役） | PR 开放未合、486 文件、最终形态未定；clean-room 不可抄；身份退役可后续独立推进（D1） |
| 记录用 JSON/结构化元数据文件 | 丢失人类可读与 grep/diff 能力；Markdown+同构段落可复用 timeline 现有解析，更少代码（D3） |
| 记录放按人目录 `workspace/<dev>/sessions/` | 身份→路径耦合正是要拆的那一环；多人记录内 developer 字段足够过滤（D4） |
| 保留 index（跟踪冻结 或 gitignore 缓存） | index 是 journal 的派生投影、无脚本消费；留任何 index 都多一个模型/文件面，浏览走 `session log` 已足够（D2） |
| 回填旧 journal 为逐会话记录 | 有数据风险且非必需；双读兼容零迁移成本，回填可另立任务（D5） |
| 每条记录存会话号、沿用跨分支取号收敛 | 全局计数器正是 #562 反对的共享状态；投影派生无需计数器（D6） |
| 旧 index 保持跟踪、不碰 Git | gitignore 不会解除已跟踪文件；留停更的跟踪派生文件与「不要 index」矛盾（D7） |
