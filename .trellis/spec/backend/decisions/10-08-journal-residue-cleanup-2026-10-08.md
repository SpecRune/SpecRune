# 决策记录：10-08-journal-residue-cleanup

- 来源任务：`.trellis/tasks/archive/2026-10/10-08-journal-residue-cleanup`
- 归档日期：2026-10-08
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`backend`（按 implement.jsonl / check.jsonl 里的 `.trellis/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 备选方案

| 备选 | 否决理由 |
|---|---|
| R1 保留 `JOURNAL FILE` 段（改指向 sessions） | 该段语义是「日志文件在哪、写到第几行」；轮转已废、写入改由工具完成，段无消费者，保留只增每轮注入字节。 |
| R1 连 `max_journal_lines` 键与 union 规则一起删 | `max_journal_lines` 是上游共享键（键值集合须与上游一致）；union 规则服务既有仓库的旧 journal 合并——都仍需要。 |
| R2 只改 prd 点名的文件 | 验收②要求「全仓检索只剩成立表述」；资产文案与平台生成副本（`.pi/.opencode/.agents`）随模板同步，不同步就会分叉并复现失效描述。 |
| R2 保留字段/JSON 键 `journal` | 该键值实为记录文件名，名实不符；改名 `Record` 消除最后一个用户可见的 journal 标识。 |
| R3 回填旧 journal 为逐会话记录 | 读侧已双代合并，无功能收益；journal 是自由文本、解析有损，回填等于在 git 历史里做一次大规模不可逆重写。 |
