---
name: specrune-goal
description: Guides OpenCode users preparing or resuming a native /goal for a confirmed, bound SpecRune task. Applies to that goal’s continuations. Ordinary development and status questions never start a goal.
---

# Continue one SpecRune task in OpenCode

Use the original main session, its selected model and its permissions. OpenCode
owns continuation and completion. Loading this skill, ordinary work, task
activation and queries never create or replace a goal.

## Give control to the user

These are user commands in OpenCode. Never send them through the shell, assume
a goal tool exists, or claim to have run them. If native goals are unavailable,
explain the limitation. Do not start a second session or simulate a loop.

- Tell the user to check with bare `/goal` first. It can show usage and status
  through an error message. Preserve existing goals. Never replace a different
  or unfinished goal to make room.
- `/goal pause` suspends continuation. An in-flight call may still finish.
  On a stop or pause request, stop issuing work immediately and report any
  outstanding calls. Check their results before resuming.
- After interruption or restart, check again. Only the user can resume the
  same paused goal with `/goal resume` or remove it with `/goal clear`.
- New text replaces the previous goal, even when paused. In particular
  `/goal status` and `/goal edit changed` are replacement text.
- Only if no goal exists and the checks below pass, offer one copy-ready
  line in the user's language. Fill every placeholder yourself. Use the exact
  `taskRef` and the full top-level `instance_id` from the initially verified
  `task.json`. Write `absent` only if the key was missing. If unsure, do not draft.

  ```text
  /goal Use specrune-goal for <taskRef> (instance_id=<value>). Before each write, verify the original binding (or the skill's archive exception) and compare the current top-level instance_id in task.json with this goal. Stop writes if absent becomes present, the ID changes or disappears, or either check fails or is uncertain. <agreed outcome and delivery limits>
  ```

For advice, a query or a draft, stop after answering. Act only when the user
has launched or resumed this goal, including OpenCode's subsequent turns.

## Verify before writing

Before launch, retain the following baseline and the user's authorization in
this conversation. Recheck it on the first turn, on every continuation,
after resuming or losing context, and before each delivery action. Never
reconstruct a lost baseline from the current binding alone.

1. Verify the original physical worktree and branch. Require `.specrune/` at
   that root and no `.specrune-disabled`.
2. Run `specrune task current --json` directly in OpenCode's shell there.
   Until the verified archive below, require success, the original OpenCode
   `contextKey`, a non-stale exact `taskRef` and matching `taskPath`. Check
   the binding in this session's
   `.specrune/.runtime/sessions/<contextKey>.json` including `workflow_binding_id`
   when present. Never override identity or borrow another session's pointer.
3. Verify the real task directory under this project's active tasks, including
   its filesystem identity (device and inode or equivalent). Compare the
   current top-level `instance_id` in `task.json` with the original in the
   goal, including `absent`. For older goals without that field, require the
   verified pre-launch record. A rebuild can reuse the path, name and even
   directory. Require the confirmed scope and `in_progress` in both the
   binding result and task metadata for execution.

`task finish` leaves the `completed` task bound. Verify that same finish and
binding before any authorized session record or archive. Otherwise treat
completed tasks as read-only.

Immediately before archiving, snapshot the source device and directory IDs,
task files and Git history. The only binding exception is this session's own
verified, authorized `specrune task archive <taskRef> --json`. In place of
the active task checks, require its successful JSON result. Recheck the
original enabled worktree and branch. Verify the source is gone and
`archivedRef` resolves to
`.specrune/tasks/archive/<YYYY-MM>/<original-name>` matching `month` and
`dirName`. `specrune task current --json` must exit 1 with the original
`contextKey`, `source: none` and no `taskRef`.

On every device, derive the expected `task.json` in memory from the pre-archive
snapshot. Never edit the original or archived files. `status` must change
from `done` to `completed` or stay `completed`.
In both cases, if `completedAt` was missing, `null` or blank, require the
archive command's local date (`YYYY-MM-DD`). Otherwise require its original
value. Deep-compare the parsed `task.json` against that expectation, ignoring
only JSON formatting and key order. Show expected and actual `completedAt`
and list every differing field path, including nested fields. Require an
empty diff. All other fields (including `instance_id` or its absence) and
all other files must match exactly. Check history against the snapshot,
allowing only the archive commit reported by `committed`.

Show source and destination device and directory IDs side by side, including
inodes and birth times where available. On the same device, require the
original directory identity even with identical contents. Only if device IDs
differ and all checks pass may you accept the copy's new directory identity.
Compare local history with the intended remote and destination branch before
any authorized push. Perform only pending, authorized delivery.

On any other missing binding, external archive, switch, rebuild, cancellation,
missing evidence or mismatch, stop writes, report the discrepancy and suggest
pausing the goal. Never create, start, rebind or reopen a task to make it match.

## Follow the project's evidence

Read `.specrune/workflow.md`, project rules, dispatch settings, `prd.md` and
any `design.md` and `implement.md`. For online documents use
`specrune task doc <task> <doc>`. Read the relevant manifests, specs and
`review.md`. Locate the next unfinished step by its purpose and evidence.

- Follow `specrune-before-dev` and `implement.jsonl`. Dispatch `specrune-implement`
  or implement inline as the project directs. Run the required checks. Use
  `specrune-review` for a fresh independent check of the final diff against
  `check.jsonl` and acceptance criteria. Dispatch a fresh `specrune-check`
  when required. Use an independent inline pass only where permitted.
  Fix open findings, rerun checks and repeat fresh review until green.
- Verify every criterion and the final review verdict. Apply required spec
  updates and recheck changed work. A host verdict of `complete` proves
  neither project acceptance nor delivery. Report blockers and missing proof.
- Follow the project's finish steps and `specrune-finish-work`. Before each
  commit, push, PR, tracker write, session record, task finish or archive,
  verify its authorization and inspect the diff, history and corresponding
  records. Skip completed actions. Resolve uncertain outcomes before retrying.
  Preserve unrelated changes. Recording and archiving can commit automatically.
  A goal grants no new permissions. Keep local-only work local. Never push
  to base, merge or publish.

Report what was verified, delivered and still pending. Do not claim success
for skipped checks or unavailable permissions.
