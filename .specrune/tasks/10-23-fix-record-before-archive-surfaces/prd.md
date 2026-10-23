# 收尾顺序：记录会话先于归档任务的全表面补齐

## Goal

`14b02ad`（2026-10-13）把 `session record` 提到 `task archive` **之前**，但只改了
`finish-work` 模板与两处安装副本。其余仍在描述「收尾该按什么顺序做」的流程表面
没有跟着改，其中至少一处把顺序写反、一处把会话记录整个漏掉。本任务把这些表面
统一到 `task finish → session record → task archive`，并把回归守护从「只钉
finish-work 三份文本」扩到这些表面，使「顺序写反」重新变成红灯而不是靠人眼。

## Confirmed Facts

改前的错误状态（均已实测，非推断）：

- `.specrune/spec/backend/quality-guidelines.md:226-227`——提交顺序写成
  「工作提交 → `chore(task): archive …` → `chore: record session`」，**与正确顺序相反**。
  这是「建 PR 前先跑收尾」的自查依据。
- `core/internal/trellis/assets/skills/specrune-continue/SKILL.md:35-36`——
  路由表 `in_progress, check passed` 与 `completed` 两行都写
  「spec update → commit → archive」，**没有 session record**。该文件自称是
  路由表的**唯一定义**。
- `core/internal/trellis/assets/skills/specrune-check/SKILL.md:43`——Spec sync 段
  只提 `specrune-update-spec`，没有把读者交回 `specrune-finish-work`，
  等于检查通过后没有收尾入口。
- `core/internal/trellis/initbootstrap_prd.go:266,271-272`——joiner 引导任务的
  「完成」段只给 `task finish` + `task archive`，**没有 `session record`**；
  新加入的人照着学到的就是错的。
- `.agents/skills/` 下是 `core/internal/trellis/assets/skills/` 的安装副本；
  只改其一即两种行为。
- `core/internal/trellis/workflow_consistency_test.go:256` 的
  `TestFinishWorkRecordsBeforeArchive` 只断言三份 finish-work 文本
  （模板 + `.pi` + `.opencode`），上述四处**全不在守护范围内**——这是它们
  漏掉后没有测试变红的直接原因。
- `.specrune/workflow.md:193-207` 的 Phase 3 面包屑本身不含顺序错误：它不写
  `session record`（记录归属 `finish-work` 命令），3.1→3.4 的措辞正确，**不改**。

## Requirements

1. `quality-guidelines.md` 的收尾提交顺序改为
   「工作提交 → `chore: record session` → `chore(task): archive …`」，并保持
   「为什么不能等 PR 合入后再收尾」的理由段成立。
2. `specrune-continue` 技能的两个终态分支（`in_progress, check passed` /
   `completed|done`）都显式含 `session record` 且位于 `task archive` 之前。
3. `specrune-check` 技能把读者交回 `specrune-finish-work`，不自行发明收尾顺序。
4. `initbootstrap_prd.go` 的 joiner 完成段补上 `session record`，顺序与 1 一致。
5. `core/internal/trellis/assets/skills/` 的改动同步到 `.agents/skills/` 安装副本；
   两份文本逐字节一致。
6. 回归守护扩展：任何在仓库里描述收尾顺序的受管文本，若同时出现
   `session record` 与 `task archive`，`record` 必须在前；缺失 `session record`
   的收尾指引同样判红。

## Acceptance Criteria

- [ ] `rg -n "chore\(task\): archive" .specrune/spec/backend/quality-guidelines.md`
      行内顺序为 record → archive，全文不再出现 archive → record 的写法。
- [ ] `specrune-continue/SKILL.md` 路由表的 `in_progress, check passed` 与
      `completed / done` 两行均含 `session record`，且其下标小于 `task archive` 的下标。
- [ ] `specrune-check/SKILL.md` 含指向 `specrune-finish-work` 的收尾指引。
- [ ] `initbootstrap_prd.go` 的 joiner 完成段同时含 `session record` 与
      `task archive`，前者在前。
- [ ] `.agents/skills/specrune-continue/SKILL.md`、`.agents/skills/specrune-check/SKILL.md`
      与 `core/internal/trellis/assets/skills/` 下同名文件逐字节一致。
- [ ] `core/` 下存在断言覆盖上述四处的测试；把任一处顺序改回 archive 在前，
      该测试必须变红（手工变异自查）。
- [ ] `cd core && go build ./... && go vet ./... && go test ./... -count=1` 全绿。
- [ ] `specrune specs --check` 无新增悬空引用。

## Out of Scope

- 不改 `.specrune/workflow.md` 的 Phase 3 步骤与面包屑：其现有措辞（3.1 复盘 →
  3.2 spec → 3.3 commit → 3.4 归档）不含顺序错误，`session record` 归 `finish-work` 管。
- 不改 `finish-work` 模板本身与 `.pi` / `.opencode` 安装副本：`14b02ad` 已改对。
- 不改会话记录的写侧实现（指针解析、frontmatter 字段）——那是 `14b02ad` 的范围。
- 不为历史中 `task:` 为空的记录做回填（`finish-work` 已显式说明不回填）。

## Open Questions

（无）
