# 决策记录：10-10-req-backend-pointers

- 来源任务：`.specrune/tasks/archive/2026-10/10-10-req-backend-pointers`
- 归档日期：2026-10-10
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`backend`（按 implement.jsonl / check.jsonl 里的 `.specrune/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 备选方案

| 备选 | 为什么否决 |
|---|---|
| 大段整块替换成指针 | 会连实现锚点（`file:line`、签名）一起删掉，子代理丢失定位手段 |
| 用脚本按关键词批量替换 | 「复述」是语义判断，不是模式匹配；批量替换必然误伤实现内容 |
| 不清理，接受两层重叠 | 行为有两处真相源，正是本次重构要消灭的（父任务 D3） |
| 把 backend 的行为段删光、只留指针 | requirements 层若缺该规则就造成规则缺口；且子代理拿不到实现锚点 |
| 顺带把 backend 也按主题重组 | 超出范围；backend 的 Go 实现视角是有价值的组织轴 |
