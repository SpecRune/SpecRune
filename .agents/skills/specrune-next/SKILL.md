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
(`/goal` command, `create_goal`-style tool). It has one → create exactly one
goal for this task. It does not → skip this step silently.

Objective template — replace `<task-dir>` with the task directory, keep the
gate wording:

> Execute SpecRune task <task-dir>: follow `.specrune/workflow.md` Phase 2
> (dispatch specrune-implement → specrune-check → fix loop), mirroring steps
> into the host's todo tool. Completion gate: every acceptance criterion met
> AND `specrune task finish` succeeded before marking complete; when a check
> cannot pass, block with the failing finding instead of retrying blindly.

Rules:

- SpecRune task status is the single source of truth; the goal is only the
  unattended driver. Never flip task status to match a goal change.
- One active task = one goal. Switching tasks: edit the objective or clear
  the goal first.
- A stale goal blocks creation (hosts keep one current goal). Before
  creating: a `complete`d goal is replaced by plain create; a `paused` or
  foreign `active` goal cannot be cleared or resumed by the model on most
  hosts — tell the user to run the host's clear command (e.g. `/goal
  clear`) and continue without a goal until they do; do not stall the task
  on it.
- Marking the goal complete is allowed only after the gate passes — inside
  the turn that verified it or the goal round that follows. Never
  pre-complete, and never complete on a blocked or red check round.
