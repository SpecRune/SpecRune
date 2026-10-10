# 决策记录：10-09-journal-to-session-migration

- 来源任务：`.specrune/tasks/archive/2026-10/10-09-journal-to-session-migration`
- 归档日期：2026-10-09
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`backend`（按 implement.jsonl / check.jsonl 里的 `.specrune/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 备选方案

（否决了哪些做法 + 为什么）

| 决策点 | 否决的方案 | 为什么否决 |
|---|---|---|
| 旧 journal 兼容 | 永久双代读（分支现状） | 上游格式长期驻留运行期热路径，与「独立演进」冲突；成本虽冻结但格式分裂不解决 |
| 旧 journal 兼容 | 直接丢弃 | 抹掉本仓 60+ 条与外部用户真实历史，`session log` 回忆能力归零；用户明确要保留 |
| 迁移机制 | 复用 `MigrationItem`（rename/delete） | 该模型只搬静态路径，无法把 1 个 journal 展开成 N 条记录、不能合成 ID/时间 |
| 迁移触发 | 专用 `specrune migrate` / `update` 自动 / `init` 自动 | 用户裁决取 `import` 统一入口：上游与旧 SpecRune 通吃，一次到位；`update` 只搬模板路径，`init` 覆盖不到既有仓库 |
| 迁移后终态 | 保留旧 `.trellis` 原地 | 双根歧义、与硬切冲突；历史已由新记录 + 全量备份双重保留 |
| 保真策略 | 只保结构化字段 / 全有或全无 | 用户要求「尽量保留」：逐字 + 坏块报告，不让个别坏块卡住整批 |
| 内部状态子目录 | 保留 `.specrune/.specrune/` | 撞车且丑陋；该目录 gitignored、用户不可见，改名 `.state` 无外部影响 |
| 目录重命名 | 只改代码常量、目录交用户手工 `git mv` | 手工搬迁易漏；由 import 统一搬迁更稳、可 dry-run、可回滚 |
