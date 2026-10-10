# 决策记录：10-06-workflow-marketplace-flag-decision

- 来源任务：`.trellis/tasks/archive/2026-10/10-06-workflow-marketplace-flag-decision`
- 归档日期：2026-10-07
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`backend`（按 implement.jsonl / check.jsonl 里的 `.trellis/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 决策

**D1：删除而非保留+规格化。**
规格（§3-12、§6.2）已记载 marketplace 不做——保留 flag 再写一遍「永远不可用」是
同一事实的第三份副本。flag 的存在成本是真实的：stdlib flag 的报错路径 + 声明行 +
错误分支 + 未来每个读 workflow.go 的人都要理解一次「为什么有个只会报错的 flag」。
删除后 stdlib 未定义 flag 报错 + 用法清单接管，纠错信息不降级。

**D2：断言锁退出码而非错误文本。**
stdlib 的未定义 flag 文案是英文实现细节（"flag provided but not defined"），锁文本
会把测试焊在 go 版本的措辞上；退出码 2 + 用法出现才是契约（§14.2 自我纠错闭环）。

**D3：内联实现。**
改动 6 行代码 + 1 条断言 + 两处文档行，派发往返成本高于任务本体；检查子代理仍
独立复核。

## 备选方案

- **保留 flag + 规格「永远不可用」**（否决）：见 D1——规格已写，第三份副本是噪音。
- **改错误文案为中文引导**（否决）：那是给「保留」路线抛光，不改变死面本质。
