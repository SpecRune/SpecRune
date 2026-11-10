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

## Step 2: Follow this project's workflow

`.specrune/workflow.md` is the only routing authority. Read its `## Phase
Index`, the current per-turn breadcrumb, and the relevant `#### N.N` step before
choosing an action. Use the status and artifacts named by that file; do not
assume a particular status set, phase count, step number, or native/tdd route.

The workflow may be customized by the project. If the breadcrumb and workflow
give a step id, use that id exactly; a missing id can otherwise return an empty
result without an error. This skill only explains how to load the project's
instructions and which generic helper skill to invoke when the workflow names
one.

## Step 3: Load the specific step

```bash
specrune context --mode phase --step <X.X>
```

Follow the loaded instructions, then move to the next step.

## Step 4: Drive the task with the host's goal mechanism (conditional)

Right after a task flips to `in_progress` (`specrune task start` succeeded),
check whether this session's host has a goal/continuation mechanism
(`/goal` command, `create_goal`-style tool). It has one → drive the task
with exactly one goal. It does not → skip this step silently; do not
improvise with todo or reminder tools as a substitute.

Objective template — replace `<task-dir>`:

> Execute SpecRune task <task-dir>: follow `.specrune/workflow.md` Phase 2
> as its current breadcrumb routes it (subagent dispatch or inline), and
> mirror the steps into the host's todo tool. Completion gate: every
> acceptance criterion met AND `specrune task finish` succeeded before
> marking complete.

Rules:

- SpecRune task status is the single source of truth; the goal is only the
  unattended driver. Never flip task status to match a goal change.
- Before creating, read the current goal state. A goal already active for
  this same task → reuse it; after a session resume it may sit disarmed —
  ask the user to rearm it (most hosts: `/goal resume`) instead of creating
  a duplicate, because creating over an existing goal errors. A completed
  goal is replaced by a plain create. A paused goal → the user decides:
  resume it when the same task should keep driving, clear it when it is
  stale — on most hosts both stay user commands. A foreign active goal →
  tell the user which host command clears it and keep working without a
  goal.
- Switching tasks: once the new task starts, edit the objective (read the
  current revision first); never let one goal drive two tasks.
- Block only on a circuit breaker, never on an ordinary red round: a
  failed check with fix budget left keeps the loop running. Block when the
  review round cap is hit, a hard blocker (credentials, permissions,
  genuine ambiguity) appears, or the user must decide — and include the
  failing finding.
- Marking the goal complete is allowed only after the gate passes — inside
  the turn that verified it or the goal round that follows. Never
  pre-complete, and never complete on a blocked or red check round.
