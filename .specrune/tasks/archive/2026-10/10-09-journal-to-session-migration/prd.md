# 迁移旧 journal 会话历史到逐会话记录

## Goal

把既有仓库里 `.trellis/workspace/<dev>/journal-N.md` 的历史会话，一次性迁移为
`.trellis/sessions/<id>.md` 记录；迁移后**运行期读路径只认新格式**（单一格式）。
这是「从上游 Trellis 规格分叉、独立演进」这次 breaking change 的收尾：既不丢
历史，也不永久背负双代兼容。

## 决策背景

- 兼容双代读被判定为需要终结的负担：旧 journal 语料虽因写侧退役而冻结（成本恒定），
  但它是**上游格式**，长期驻留运行期读路径与「独立演进」的意图冲突。
- 结论：**迁移，尽量保留历史**（用户拍板），把 journal 解析下沉到一次性转换，
  运行期只读新记录；格式知识隔离在边界转换里，可日后退休。

## Confirmed Facts（代码 / 磁盘实证）

- 现状（分支 `feat/session-record-store`）：
  - 写侧 `session record` 只写 `.trellis/sessions/<id>.md`；journal 写入路径已退役
    （`core/internal/trellis/ops.go` 的 `AppendJournal` 删除）。
  - 读侧 `core/internal/trellis/timeline.go:collectTimeline` **同时读**旧 journal
    与新记录，合并排序投影 `#N`。
  - `docs/需求规格.md` §51：「无回填，旧 journal 只读兼容」。
- 新记录格式：frontmatter（`schema/id/session/created/developer/platform/branch/task/status/title`）
  + 与 journal 同构的正文节（`Git Commits` / `Summary` / `Main Changes` / `Testing` / `Next Steps`）。
- 旧 journal 格式：`## Session N: <title>` + `**Date**: YYYY-MM-DD` / `**Task**` / `**Branch**`
  + 同构正文节。
- ID 布局 `YYYYMMDDTHHMMSS-<4hex>`（UTC）；journal 条目只有**日粒度** `**Date**`，
  迁移需合成时刻/ID 并保持确定性。
- 本仓语料：`.trellis/workspace/Jia Sui/journal-1.md`，131 KB / 1827 行 / ~60 条。
- 分叉边界：`import` 已负责处理上游 Trellis 项目
  （`core/internal/trellis/legacycleanup.go`、`importbackup.go`）。
- 已知缺口：`.trellis/sessions/` 未进 `ProtectedPaths` / `hashExcludePatterns`，
  `update` 可能把记录误报为「不再分发」孤儿（`updater.go:183-215`）。
- **迁移机制不匹配**：现有 `MigrationItem`（`manifestprune.go:249-282`）只做静态路径
  rename/delete，**无法**把 1 个 journal 展开成 N 条记录、不能合成 ID/时间
  （分类/执行见 `updater.go:536-607`、`762-816`）。一次性迁移先例：
  `migrateLegacyWorkspaceIndex`（`scaffold.go:628-671`）。
- **删 legacy 读后的死代码**：`sessionHeadingRe` / `journalTrailingRe` / `journalFiles` /
  `journalFileNum` / `splitTimelineEntries` / `entryTimelineNum` / `parseTimelineEntry` /
  `timelineDateRe` / `timelineTaskRe` / `timelineBranchRe` / `timelinePackageRe`
  （`timeline.go` / `session.go`）。`timelineSections` 及其 commit/status/bullet 正则
  仍被记录解析复用。
- **待改文档**：`docs/需求规格.md` §51.5 / §51.6（「无回填」）、
  `.trellis/spec/backend/disk-format.md:53-65`、`injection-chain.md:129-138`、
  `cli-command-inventory.md:115-128`、`workflow.md:72-74`。
- **待改测试**：`timeline_test.go`（多例依赖 journal fixture）、
  `cli/session_log_test.go`（fixture 只造 journal）、`injection_invariants_test.go`。
- **编号漂移**：本分支代码注释把会话记录写作「§49」，rebaset 后实为 §51（§49 是
  worktree 路径），需一并订正。

## Requirements（草稿）

- R1 提供一次性迁移，把旧 journal 全部条目转为 `.trellis/sessions/<id>.md` 记录。
- R2 迁移后运行期读路径（上下文注入 / `session log`）只读新记录。
- R3 保留历史：条目数、标题、任务、分支、状态、commit、正文不丢；显示顺序与迁移前一致。
- R4 幂等、可重入；重复执行不产生重复记录。
- R5 不静默丢失用户数据；迁移可回滚。
- R6 记录 `developer` 取自来源目录；`created` 由 `**Date**`（+ 合成时刻）派生。
- R7 补上 `.trellis/sessions/` 的 Protected / hash-exclude。

## Acceptance Criteria

- [ ] 含 N 条 journal 条目的**单开发者**仓库迁移后，`session log` 条目数与**顺序**与迁移前逐条一致；
  多开发者仓库为**超集**（找回被隐藏的他人历史），各开发者内部相对顺序守恒。
- [ ] 迁移来的条目：标题、日期、任务、分支、状态、commits 与正文全文**逐字保留**（`session show` 可见）。
- [ ] 无法解析的旧块被跳过，并在 import 报告中逐条列出；import 不因坏块失败。
- [ ] 迁移幂等：重复 import 不新增/改写记录。
- [ ] 迁移后工作区只有 `.specrune/`；`.trellis/` 与 journal 原件仅存于 `.backup-*`。
- [ ] 迁移后运行期不读 journal；legacy 读代码删除。
- [ ] 迁移后 `specrune update` / `context` / `task` 在 `.specrune` 下正常，无 `.trellis` 残留引用。
- [ ] 上下文注入 RECENT SESSIONS 段对迁移来的条目渲染与迁移前一致（除来源标识差异）。

## Out of Scope

- 不改新记录格式本身（仅路径从 `.trellis/sessions/` 迁到 `.specrune/sessions/`）。
- 不做上游 journal 的持续同步（一次性转换）。
- 不保留旧 `.trellis` 树于工作区（只进全量备份）。
- 上游项目「既被 SpecRune 接管、又继续与上游 Trellis 并行双活」暂不支持。

## 范围扩展：元数据目录 `.trellis` → `.specrune`（用户裁决）

- 触发方式：**`import` 升级为统一迁移入口**——识别 `.trellis`（无论上游 Trellis 还是旧
  SpecRune），备份后整体重命名 + journal→记录 + 报告。
- 爆破半径：`DirWorkflow` 引用 257 处 / Go 字面量 `.trellis` 668 处 / 资源模板 45 处；
  现有 SpecRune 安装与**本仓自身**都在迁移面内。
- 三个必须先解的冲突：
  1. **命名撞车**：`.specrune` 已是 `.trellis/.specrune/` 子目录（snapshots / 日志 / 装配清单），
     顶层改 `.specrune` 后会成 `.specrune/.specrune/`，需重新安置。
  2. **import 契约冲突**：现 help 明说「既有文件一律不动」；重命名是结构化搬迁，契约要改。
  3. **平台配置**：host 侧 hook / settings 里写死的 `.trellis/...` 路径需随迁重写。
- 兼容姿态：分叉意图上应**硬切 `.specrune`**，`.trellis` 仅在 import 时被识别一次。

## 已裁决（用户）

- 触发方式：`import` 升级为**统一迁移入口**（识别 `.trellis`，上游 Trellis 与旧 SpecRune 通吃）。
- 迁移后终态：工作区**只剩 `.specrune`**；旧 `.trellis` / journal 原件仅存于 import 全量备份。
- 保真底线：**全部可解析条目逐字保留；坏块跳过并逐条报告；显示顺序不变**。
- 兼容姿态（由上推论）：**硬切 `.specrune`**，`.trellis` 只在 import 时一次性识别；
  legacy journal 读代码本次删除。

## 待定（设计期由实现方决定，非用户裁决）

- 新内部状态子目录命名（解决 `.specrune/.specrune/` 撞车；该目录 gitignored、用户不可见）。
- 交付分期（重命名基础 → import 重构 → 迁移 → 删 legacy），见 `implement.md`。
