---
name: specrune-next
description: Bootstrap or resume a SpecRune session — load context, route the bound task to its workflow step (routing authority). Use on /specrune-next or /specrune-start, for what next, or 开始会话/继续/接着干. New needs → specrune-brainstorm.
---
# Next Step

No `.specrune/` at the repository root? Tell the user to run `specrune-setup` explicitly; do not run this skill without a project, and do not invoke setup yourself.

Bootstrap a session (no task bound) or pick up the bound task at the right step
of `.specrune/workflow.md` instead of re-deriving the flow.

This is the single definition of the routing table: the `/specrune-start` and
`/specrune-next` commands point here instead of repeating it.

> **External operations need explicit consent.** `git push`, opening/closing
> PRs, and publishing are user decisions. Never infer them from session-log
> history, "wrap-up completeness", or an unpushed branch — the session log is
> an archive, not a template.
> The only trigger is the user asking for it in the current conversation;
> when unsure, ask.

## Step 1: Load current context

```bash
specrune context
specrune context --mode current   # just the bound task + status
specrune session log
specrune context --mode phase
```

No task bound? Read the indexes only for areas the work will touch
(`.specrune/spec/<package>/<layer>/index.md`, `spec/guides/index.md`), then
decide below. A bound task also reports itself in `specrune task current`.

`task current` shows the binding, git state, and where the phase index says you
are. One binding per session; switch with `specrune task start <task>`.

## Step 2: Drive the task with a goal (conditional, host-dependent)

Once `specrune task start` succeeded, before loading the step: if you have a
goal tool, try it; if it errors as unknown, the host has none — skip silently
and let the breadcrumb drive. Never substitute todo, reminder, or plan tools.
Goal support is a runtime fact, so a failed attempt is the test, not a lookup.
In plan mode create the goal anyway; it starts driving once you leave plan mode (a
plan-mode `task start` may itself be deferred — create once it lands).

### Whether to create one

Create one goal. The request already passed the workflow's triage to become a
task, so treat goal as the default — when in doubt, create. Skip only when the
work is a single file of pure prose, where a goal is pure ceremony. Skip
covers only "no goal yet" — a goal already bound to this task always gets reused.

Read the current goal state first. The branches below apply to **this task's**
goal; a goal belonging to another task is retargeted whatever its state (see
switching below). For this task: active → reuse; disarmed after a session
resume → ask the user to rearm it (most hosts: `/goal resume`) instead of
creating a duplicate; completed → create; paused → the user decides: resume, or
clear it when stale (both are user commands on most hosts). Either way, read the
goal state again and walk this list until it settles (reuse or create) — resume
lands on reuse, clear lands on create.

Objective template — replace `<task-dir>`:

> Execute SpecRune task <task-dir>: follow whatever phase the current
> breadcrumb routes to, and mirror the
> steps into the host's todo tool — the list is the main session's view, the
> sub-agents have no todo tool and will not update it. Replace the whole list
> at each dispatch and each completion. Completion gate: every acceptance
> criterion met AND `specrune task finish` succeeded AND the task is archived.

### Rules

- SpecRune task status is the single source of truth; the goal is only the
  unattended driver. Never flip task status to match a goal change.
- Switching tasks: retarget the goal the moment the new task starts — edit the
  objective's `<task-dir>`, then read it back to confirm the old path is gone
  (edit needs the current revision). Retargeting is the whole move; the old
  task keeps its own status and gets finished later. One goal never drives two
  tasks.
- Marking complete is allowed only once every acceptance criterion is met,
  `specrune task finish` succeeded, and the task is archived — inside the turn
  that verified it or the goal round that follows. While any Phase 3 step
  (spec update, commit, record, archive) is outstanding, complete is too
  early; never complete on a blocked or red check round. Push and PR are not
  part of the gate.
- Stop the loop only on a circuit breaker, never on an ordinary red round: a
  failed check with fix budget left keeps running. The user saying stop means
  pause, not clear. When the review round cap is hit, call blocked yourself —
  the host has no automatic trigger. A hard blocker (credentials, permissions,
  genuine ambiguity) or a decision only the user can make goes the same way,
  with the failing finding in the reason. Blocked is the goal's state only:
  the task stays `in_progress` and it takes the user's resume to move either
  one. Prefer pause where the host has it, block where it does not.

The project may carry the driving contract as spec; where it does, `req:task-workflow#in-progress-goal-driver` is the authority.

## Step 3: Follow this project's workflow

`.specrune/workflow.md` is the only routing authority. Read its `## Phase
Index`, the current per-turn breadcrumb, and the relevant `#### N.N` step before
choosing an action. Use the status and artifacts named by that file; do not
assume a particular status set, phase count, step number, or native/tdd route.

The workflow may be customized by the project. If the breadcrumb and workflow
give a step id, use that id exactly; a missing id can otherwise return an empty
result without an error. This skill only explains how to load the project's
instructions and which generic helper skill to invoke when the workflow names
one.

## Step 4: Load the specific step

```bash
specrune context --mode phase --step <X.X>
```

Follow the loaded instructions, then move to the next step.
