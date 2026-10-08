# 会话记录存储改造：逐会话权威记录与派生索引

## Goal

跟进上游 Trellis #617/#562 方向的增量落地：以**逐会话独立记录**取代「共享 journal 追加 + index 整体重写」，新记录成为会话记忆的权威，索引降为派生视图，旧日志只读兼容。

价值：并行会话与 worktree 完全独立（合并变成「合并两个不同的文件集合」），消除 index.md last-writer-wins 冲突类，摆脱 journal 2000 行轮转上限，会话历史可按会话稳定寻址。

## 背景与已确认事实

现状（详见 `research/current-state.md`，含 file:line 锚点）：

- 会话收尾写入：追加 `.trellis/workspace/<dev>/journal-N.md` + 整体重写 `<dev>/index.md` + 自动提交（`core/internal/trellis/session.go`）。
- journal 有 merge=union + 跨分支编号收敛，跨 worktree 基本安全；index.md 无合并规则（故意的），冲突「预期内」靠人工择一侧（`session.go:1353` 告警）。
- **同 worktree 多会话并行**共享 journal/index，无锁，index 是 last-writer-wins——剩余最裸冲突窗口。
- journal-1.md 已 1792/2000 行，轮转在即。
- 读取端 `RecentTimeline`/`AllTimelineEntries`（`timeline.go:80-109`）只解析 journal 区块，供 `session log` 与 hook 注入共用。
- 活跃任务绑定已与身份解耦（contextKey 三通道，规格 §4）；`specrune mem` 不依赖身份；task.json 是进度权威。
- 上游 PR #618（全量退役）开放未合、486 文件，非 clean-room 可抄来源；本任务只对齐其方向（#562 信息模型），不对齐其 schema。

## Requirements

- R1 会话收尾写一条独立可寻址的记录文件（权威记忆），路径不含开发者名；记录含：结构版本、稳定会话 ID、创建/完成时间、developer（元数据标签，可空）、标题/摘要/主要变更/测试/后续步骤、分支与提交、可选任务引用、完成状态。
- R2 journal-N.md 停止追加：现有文件原样保留为只读历史，不再轮转。
- R3 不生成任何 index 文件：旧 `workspace/<dev>/index.md` 解除跟踪（`git rm --cached` + gitignore `workspace/*/index.md`，本地文件与 git 历史保留）；不再生成任何新缓存；浏览与查询全走 `specrune session log` 与注入段。
- R4 读取端双代兼容：`session log` 与 hook 注入段同时读取新记录与旧 journal 区块，按时间合并排序。
- R5 自动提交只 stage 新记录文件与当前任务路径（沿用 `SafeTrellisPathsToAdd` 纪律，防卷入并行任务脏改动）。
- R6 新记录用稳定唯一 ID，不再依赖跨分支取号收敛；展示序号由时间派生。
- R7 全新 init 不再铺设 journal/index 模板与共享写入路径；既有仓库的历史文件原样保留。
- R8 无开发者身份时记录仍可写（developer 字段为空），延续「无身份优雅降级」。

## Acceptance Criteria

- [ ] 同一基线开两个 worktree、同一开发者身份，各自完成会话记录并提交；A→B 与 B→A 两种合并顺序均无 `.trellis` 元数据冲突，两条记录均存活。
- [ ] `specrune session log` 与注入段同时展示新旧两代历史，时间序正确（旧 journal 区块 + 新记录混排）。
- [ ] 同一 worktree 两个会话交错收尾，互不覆盖（各写各的记录文件）。
- [ ] 改造后旧 `journal-1.md` 内容不变（只读），不再增长。
- [ ] 任务进度恢复行为不变：task current/resume 仍以 task.json 与 contextKey 绑定为权威。
- [ ] 清空 `.developer` 且无 `TRELLIS_DEVELOPER` 时，finish-work 仍能写记录，developer 字段为空。
- [ ] `core/` 全量测试通过。

## Out of Scope（本期不做）

- 退役开发者身份机制（init 问答、MY TASKS、assignee 默认值、`TRELLIS_DEVELOPER`）——保留为展示标签/默认值，视上游 #618 定稿后另议。
- 任务级 finish-summary 记录（#562 Guru 模型的任务收尾层）。
- `specrune mem` 任何改动。
- 旧 journal 回填为逐会话记录（本期只做双读；回填可另立任务）。
- 对齐上游 #618 的具体记录 schema。

## Key Decisions

- D1（用户，2026-10-08）: 批准增量改造——只换存储层，身份降级留待后续。
- D2（用户，2026-10-08）: 彻底不要 index 文件（见 R3）。旧 index 解除跟踪，不生成任何新缓存；浏览/查询走 `session log` 与注入段。
- D3（我，评审可否决）: 记录格式 = Markdown + 结构化元数据头；正文章节沿用 journal 段落名（`### Git Commits` 表格等），最大化复用 timeline 现有字段抽取。
- D4（我，评审可否决）: 记录目录 = 全局 `.trellis/sessions/<id>.md`（不带开发者名，身份降为记录内元数据）；旧 `workspace/<dev>/` 冻结为历史。
- D5（我）: 不回填旧 journal，双读兼容；回填另立任务。
- D6（我，评审可否决）: 显示序号 `#N` 是**投影视图**——读取端把两代条目按时间合并排序后派生，不再存储；稳定 ID 是唯一寻址。据此删除跨分支取号收敛（resolveNextSession/maxSessionInJournal）。代价：投影 `#N` 随新会话插入漂移，且不再等于 journal 原文的 `Session N` 字样（grep 原文不受影响）。
- D7（我，评审可否决）: 旧 index 解除跟踪作为一次性迁移执行——追加 gitignore 规则 + `git rm --cached`（先 `git ls-files` 判在跟踪中），带日志，失败不阻塞记录写入。理由：gitignore 本身不会解除跟踪，留一个停更的跟踪派生文件与本决策矛盾。

## Open Questions

（无——阻塞决策已清空，等待规划总结批准。）
