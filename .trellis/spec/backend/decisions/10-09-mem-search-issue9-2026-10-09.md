# 决策记录：10-09-mem-search-issue9

- 来源任务：`.trellis/tasks/archive/2026-10/10-09-mem-search-issue9`
- 归档日期：2026-10-09
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`backend`（按 implement.jsonl / check.jsonl 里的 `.trellis/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 备选方案

下面逐条是「否决了什么、为什么」。

- **Bug 1 只改分子（命中轮数）仍除以总轮数** ↔ 否决。实测注入型 2.000 > 真讨论 0.650，
  仍霸榜，top-N 误导不清除，issue 的验收断言仍红。
- **Bug 1 绝对命中数不设密度破平** ↔ 否决。丢掉「聚焦度」次级信号，同级会话无法区分。
- **Bug 1 广度优先 + 密度破平** ↔ 采纳（用户裁定）。
- **Bug 2 全平台 `EvalSymlinks`** ↔ 否决。不纠正大小写，正是 issue 指出的盲区。
- **Bug 2 全平台 `ToLower`** ↔ 否决。linux 大小写敏感卷上会把两个真实不同的目录并成一个，
  是行为回归；只在 darwin/windows 归一。
- **Bug 3 直接拒绝 `--cwd all` 报用法错** ↔ 否决。用户的意图（跨项目检索）合理且可满足，
  报错不如直接实现；且与 `--platform all` 的既有对称性不符。
- **Bug 3 新增 `--global` 旗标** ↔ 已存在，无需新增。
