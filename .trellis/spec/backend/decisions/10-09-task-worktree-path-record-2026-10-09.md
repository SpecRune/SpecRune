# 决策记录：10-09-task-worktree-path-record

- 来源任务：`.trellis/tasks/archive/2026-10/10-09-task-worktree-path-record`
- 归档日期：2026-10-09
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`backend`（按 implement.jsonl / check.jsonl 里的 `.trellis/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 备选方案

下面逐条是「否决了什么、为什么」。

- **相对路径（相对主检出根）** ↔ 选**绝对路径**（用户裁定）。绝对路径可直接 `cd`，是唯一
  可操作的形态；相对路径基准依赖目录布局、跨机器仍要重算，可操作性弱。
- **新字段替换 `worktree_path`** ↔ 选**复用**。新字段只换来命名干净，却要改规范字段表、
  处理老文件兼容，收益为零；`worktree_path` 每份 task.json 已存在且语义吻合。
- **不检测占用** ↔ 选**维持**。无锁前提下判断「另一 worktree 是否真有人」只能靠猜，必出
  假警报，与 owner 反对的「门禁」同性质。记录只负责可发现，不负责互斥。
- **每次刷新 vs 只填空** ↔ 选**只填空**。与 `branch` 同纪律——切完 worktree 再 `start`
  不能把已有记录改掉；要改只能手工编辑（本任务不开放 `set-field worktree_path`）。
