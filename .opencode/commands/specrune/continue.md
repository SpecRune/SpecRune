# Continue Current Task

Pick up the bound task at the right step of `.specrune/workflow.md` instead of
re-deriving the flow.

## Step 1: Load current context

```bash
specrune task current
specrune context --mode phase
```

`task current` shows the binding, git state, and where the phase index says you
are. One binding per session; switch with `specrune task start <task>`.

## Step 2: Route by status and artifacts

The routing rules live in the `specrune-continue` skill: load that skill and
follow its table (state + artifacts → next step).

Step numbers are deliberately absent from these commands because they differ
per workflow template. Route by role, then get the numbers from the per-turn
breadcrumb or the step headings in `.specrune/workflow.md`.

## Step 3: Load the specific step

```bash
specrune context --mode phase --step <X.X>
```

Follow the loaded instructions, then move to the next step.
