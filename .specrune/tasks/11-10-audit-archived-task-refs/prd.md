# 抽查 spec 指向归档任务的失效引用并修复

## Goal

抽查 .specrune/spec/ 中指向归档任务(.specrune/tasks/archive/)的引用是否失效(路径不存在/任务未归档)，修复失效引用

## Confirmed Facts

- `grep 'tasks/archive/'` 在 .specrune/spec/ 命中 11 处；其中具体路径引用 5 处出现、对应 3 个唯一目标：
  - `cli-commands.md:215`、`breadcrumb-routing.md:14`、`task-lifecycle.md:178` → `archive/2026-10/10-05-skill-loop-audit/research/`（存在）
  - `breadcrumb-routing.md:236` → `archive/2026-10/10-05-start-revives-canceled/research/why-two-commands-was-wrong.md`（存在）
  - `sessions-memory.md:439` → `archive/2026-10/10-10-session-log-timeline/design.md`（存在）
  - 其余命中为 `archive/<YYYY-MM>/` 占位模式说明或 `naming-review.md:31` 的目录级泛指，不是具体任务引用。
- 反向抽查：spec 中不存在形如 `.specrune/tasks/<MM-DD-slug>` 的完整活跃任务路径引用（grep 无命中），不存在"按活跃任务引用但实际已归档"的失效。
- 早前会话已修复过两批失效引用（commit 56247d64、4b1aeca2）。

## Requirements

- 核对所有具体归档路径引用的文件系统存在性。
- 反向核对 spec 是否有把已归档任务当活跃任务引用的路径。

## Acceptance Criteria

- [x] .specrune/spec/ 中全部指向归档任务的具体路径引用均逐一经文件系统核对存在
- [x] 反向抽查（活跃任务路径形式的引用）无失效项
- [x] 失效引用为零时的结论（而非修复 diff）已记录在本 prd

## Out of Scope

- 归档目录本身的完整性核查。
- `archive/<YYYY-MM>/` 占位模式与反例（`archive/2099-99/` 等）的改写。

## Open Questions

- 无
