# 设计：逐会话权威记录与读取投影

对应 `prd.md`（R1-R8）与 `research/current-state.md`（现状锚点）。

## 架构与边界

```
写侧（session.go AddSession）           读侧（timeline.go，签名不变）
────────────────────────────           ────────────────────────────
收尾 → 写 .trellis/sessions/<id>.md    列记录文件（文件名升序=时间升序）
     → stage(记录+任务路径) → commit   + 列旧 journal（现有解析不动）
                                       → 按时间合并 → 投影 #N → TimelineEntry
不再：追加 journal / 索引文件 /          消费方：session log、sessionctx 注入段、
      跨分支取号 / 并行告警              TimelineEntryBody —— 接口不变，Num 语义变
```

- 身份职责收窄：`Developer()` 只剩记录内元数据、assignee 默认值、MY TASKS 过滤；不再路由任何写入路径。
- 不生成任何索引文件：浏览/检索走 `specrune session log`（含 `--grep`），机器上下文走注入段。
- `specrune mem`、任务系统、contextKey 绑定：零改动。

## 数据契约

### 记录文件 `.trellis/sessions/<id>.md`

- `<id>` = `YYYYMMDDTHHMMSS-<4hex>`（UTC；文件名排序即时间序；同秒冲突靠 4hex 随机，写入前查重存在则换随机位）。
- 重试收敛：记录头部带 `session`（宿主会话标识/contextKey 派生）。同 `session` 重试 → 覆盖同一条记录文件，替代原 journal 内标记机制（session.go:817/991 的待完成标记逻辑需映射到 `status: pending → completed`，实现时核对该段）。

```markdown
---
schema: 1
id: 20261008T073045-a1b2
session: <宿主会话标识，可空>
created: 2026-10-08T15:30:45+08:00
developer: Jia Sui          ← 可空（R8 优雅降级）
platform: opencode          ← 可空
branch: master
task: 10-08-session-record-store   ← 可空
status: Completed           ← Completed | Pending
title: 会话记录存储改造
---

### Git Commits

| Commit | Message |
|--------|---------|
| `2a2eb25` | ... |

### Summary
### Main Changes
### Testing
### Next Steps

- ...
```

- 正文章节名与 journal 条目同构（`timelineSectionEnds` / `timelineCommitRe` / `timelineStatusRe` / `timelineBulletRe` 可直接复用于记录正文）；新增的只有 frontmatter 头解析（`sessionrecord.go`，新文件，约百行）。

### 无索引文件

- 不生成任何索引文件（旧 `workspace/<dev>/index.md` 解除跟踪，不建新缓存）。理由见 `research/current-state.md`：index 是 journal 的派生投影、无脚本消费、读取端本就刻意读 journal；信息源 journal 全部保留，删除跟踪零信息损失。
- 旧 index 的解除跟踪 = 一次性迁移：追加 gitignore 规则 `workspace/*/index.md` + `git rm --cached`（先 `git ls-files` 判在跟踪中），带日志，失败不阻塞记录写入。gitignore 本身不会解除跟踪，留一个停更的跟踪文件与本决策矛盾。
- 人类浏览与检索：`specrune session log`（含 `--grep`）；机器上下文：注入段。二者都直接读记录与旧 journal（见下「读侧流程」），不经过任何缓存文件。

### 显示序号投影（D6）

- 合并排序键：记录用 `created`；legacy 条目用 `**Date**:` 解析（失败回退 journal 文件号+条目序）。稳定排序，`#N` = 时间序（旧→新）。
- `TimelineEntry.Num` 语义变为投影序；`TimelineEntryBody(repoRoot, num)` 改为在合并投影里按位置定位后返回原文。
- 删除：`resolveNextSession`（session.go:586-600 的 git grep 跨分支取号）、`maxSessionInJournal`（:502）、`warnIfParallelWorktree`（:1353-1364）及其调用链。

## 写侧流程（改造后 AddSession，session.go:1490）

1. 组记录内容（复用现有 SessionRecordOptions 字段提取）。
2. 解析/复用 `session` 标识 → 已有同 `session` 记录则覆盖，否则新 id。
3. MkdirAll `.trellis/sessions/`，写 `<id>.md`。
4. stage：新记录文件 + 当前任务目录（`SafeTrellisPathsToAdd` 扩展 sessions 路径、移除 workspace 路径）；commit 与指纹幂等机制照旧。

## 兼容与迁移

- 既有仓库：无回填（D5）。首个新记录落到 `.trellis/sessions/`，读取端自动双代合并（R4）；旧 index 按「无索引文件」节解除跟踪。
- 全新 init：不再铺设 journal/index 模板与 `.gitattributes` 的 journal merge 规则（`scaffold.go:560-612`、`:771-774` 相应裁剪）；不预建 sessions 目录，首次写入 MkdirAll。
- 规格纪律：改行为先改规格——`docs/需求规格.md` 追加新节号（记录契约/投影语义/无索引/身份元数据），§33 相关写侧表述标「已废弃」（只追加不重排）。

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

## 权衡

- Markdown+同构段落 vs JSON：复用解析与 grep、diff 友好；代价是自写 frontmatter 解析。选 MD（D3）。
- 全局目录 vs 按人目录：拆掉「身份→路径」耦合是本任务唯一拆除点；单人仓库无歧义，多人靠记录内 developer 字段过滤。选全局（D4）。
- 无索引文件 vs 缓存/保留：仓库最干净、模型唯一、合并面为零；代价是浏览依赖 `specrune session log`（已具备 `--grep`），少一个「打开文件看近期会话」的路径（D2）。
- 统一重排 vs 保留旧号续号：重排让投影单调、无需任何计数器；代价是投影 #N ≠ journal 原文编号。选重排（D6）。

## 回滚

- 每步独立 commit，可单独 revert。
- 回滚到写 journal 的旧代码后：已写的 `sessions/*.md` 成为读取端不认识的孤立文件——无害，可留可删；旧 journal 全程未动，无数据丢失面。旧 index 的解除跟踪可从 git 历史恢复（内容未删）。
