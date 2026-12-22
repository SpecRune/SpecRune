---
name: specrune-next
description: Bootstrap or resume a SpecRune session — load context, route the bound task to its workflow step (routing authority). Use on /specrune-next or /specrune-start, for what next, or 开始会话/继续/接着干. New needs → specrune-brainstorm.
---
# Next Step

No `.specrune/` at the repository root? Tell the user to run `specrune-setup` explicitly; do not invoke setup yourself.

Bootstrap a session (no task bound) or pick up the bound task at the right step
of `.specrune/workflow.md` instead of re-deriving the flow.

This is the single definition of the routing table: the `/specrune-start` and
`/specrune-next` commands point here instead of repeating it.

## Optional Jev request routing

When `~/.specrune/config.yaml` sets `decisions.jev.enabled: true`, you may ask Jev for a semantic first read of
a new request. Pass only the user's message text (no repository, task, or
session context): `specrune decide request-route --text-file - --json`, adding
`--has-active-task` only when a task is bound. Use only `outcome: accepted`:
`answer` → answer normally, `continue_task` → continue the bound task,
`new_task_or_brainstorm` → start a new task or brainstorm. `escalated` leaves
it to you; `fallback` or command failure uses the normal entry. It never
changes task state or replaces `.specrune/workflow.md` as the routing authority.

## Step 1: Load current context

```bash
specrune context
specrune context --mode current
specrune session log
specrune context --mode phase
```

No task bound? Read indexes only for areas the work will touch, then decide
below. A bound task also reports itself in `specrune task current` (binding, git
state, and the phase index). One binding per session; switch with
`specrune task start <task>`.

## Step 2: Follow this project's workflow

`.specrune/workflow.md` is the only routing authority. Read its `## Phase
Index`, the current per-turn breadcrumb, and the relevant `#### N.N` step before
choosing an action. Use the status and artifacts named there; do not assume a
particular status set, phase count, step number, or native/tdd route.

Workflow files are customizable. If the breadcrumb and workflow give a step id,
use that id exactly; a missing id can return an empty result without an error.
This skill only explains how to load project instructions and which helper skill
to invoke when the workflow names one.

## Step 3: Load the specific step

```bash
specrune context --mode phase --step <X.X>
```

Follow the loaded instructions, then move to the next step.
