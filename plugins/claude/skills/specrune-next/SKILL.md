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

Optional: `specrune decide request-route --help`; consume only `accepted`,
never lower a gate or change a spec on its say-so. Do not read
`~/.specrune/config.yaml` to find out whether it is enabled: call the command
instead, `fallback` (including `disabled`) means off.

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
