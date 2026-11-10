# Review ledger

## Findings

### F1 · nit · prd.md:9
Evidence: prd 称"具体路径引用 4 处"，实际独立 grep 命中 5 处引用出现（cli-commands.md:215、breadcrumb-routing.md:14、task-lifecycle.md:178、breadcrumb-routing.md:236、sessions-memory.md:439），对应 3 个唯一目标路径。"4 处"无论按出现次数（5）还是唯一路径数（3）都对不上。
- R1 open: 记数瑕疵，实质结论（全部存在、零失效）不受影响。是否修正 prd 措辞由主会话决定。

## Rounds

### Round 1 — 2026-11-10
Diff: 无代码 diff（未跟踪的任务目录本身，审计型任务）
Reviewer: specrune-check（独立复核）
Candidate: green
New: F1 (nit)
Verified: none
Notes: 独立复核 prd Confirmed Facts，结论成立。
- `tasks/archive/` 全量 grep 命中 11 处，与 prd 一致；具体路径引用 5 处出现 / 3 个唯一目标，逐一经 `ls -d` 核对全部存在：
  - `.specrune/tasks/archive/2026-10/10-05-skill-loop-audit/research/` ✓（cli-commands.md:215、breadcrumb-routing.md:14、task-lifecycle.md:178）
  - `.specrune/tasks/archive/2026-10/10-05-start-revives-canceled/research/why-two-commands-was-wrong.md` ✓（breadcrumb-routing.md:236）
  - `.specrune/tasks/archive/2026-10/10-10-session-log-timeline/design.md` ✓（sessions-memory.md:439）
  - 其余 6 处命中为 `<YYYY-MM>` 占位说明或 naming-review.md:31 目录级泛指，非具体引用。
- 反向抽查：`.specrune/tasks/<MM-DD-slug>` 与 `tasks/<MM-DD-slug>` 形式在 spec 中零命中（所有 MM-DD-slug 出现均带 archive/ 前缀），无"归档任务被当活跃引用"的失效。
- sessions-memory.md:8 的 `.specrune/tasks-archive/2026-09/<task>/task.json` 是 2026-09-26 历史 bug 实录中的错误路径反例（描述 agent 当时猜错的路径），非活引用，不需存在。
