# 决策记录：10-05-manifest-orphan-detection

- 来源任务：`.trellis/tasks/archive/2026-10/10-05-manifest-orphan-detection`
- 归档日期：2026-10-06
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`backend`（按 implement.jsonl / check.jsonl 里的 `.trellis/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 备选方案

1. **把差集合并进 `UserDeleted` 桶**（改动最小）。否决：那条分支的语义是「用户删了，
   尊重删除」，差集是「我们不再分发」。混进去会让用户把自己的文件误认成被工具判死，
   直接违反 R4。
2. **自动清理差集条目**。否决：见上，删条目等于撤销 uninstall 的删除授权，且不可逆。
3. **改 `InitializeHashes`，只记模板集合认领的 `.trellis/` 文件**。这能根除本次这 5 条的
   成因，但仍**防不住**差集检测本身要防的那类事故（删掉一个模板 → 旧仓库的清单条目变成
   孤儿）。且会削弱三向合并：`.trellis/` 下用户改过的文件需要基线哈希才能识别，
   收窄扫描范围会让 `workflow.md` / `config.yaml` 的「用户改过」判定退化。不在本任务范围内。
