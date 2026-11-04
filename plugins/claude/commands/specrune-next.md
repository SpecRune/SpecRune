---
description: Pick up the current task at the right step of the workflow
---

# Next Step

Pick up the bound task at the right step of `.specrune/workflow.md` instead of
re-deriving the flow.

## Step 1: Load current context

```bash
specrune task current
specrune context --mode phase
```

`task current` shows the binding, git state, and where the phase index says you
are. One binding per session; switch with `specrune task start <task>`.

## Step 2: Follow the project workflow

`.specrune/workflow.md` is the only routing authority. Read its phase index,
the current breadcrumb, and the relevant step; do not assume a particular
status set, phase count, step number, or native/tdd route. The `specrune-next`
skill only provides generic instructions for loading this project workflow.

Step numbers are deliberately absent from these commands because they differ
per workflow template. Route by role, then get the numbers from the per-turn
breadcrumb or the step headings in `.specrune/workflow.md`.

## Step 3: Load the specific step

```bash
specrune context --mode phase --step <X.X>
```

Follow the loaded instructions, then move to the next step.
