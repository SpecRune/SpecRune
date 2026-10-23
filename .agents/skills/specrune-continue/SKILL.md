---
name: specrune-continue
description: Resume the session's bound task at the right workflow step of .specrune/workflow.md — a routing table from task status and artifacts to the next step. Use when a task is already bound (CURRENT TASK is set) and the user types /specrune-continue or says “继续/continue/接着干”. If no task is bound, use specrune-start instead; for new requirement exploration use specrune-brainstorm.
---
# Continue Current Task

Pick up the bound task at the right step of `.specrune/workflow.md` instead of
re-deriving the flow.

This is the single definition of the routing table: the `/specrune-continue`
command points here instead of repeating it.

## Step 1: Load current context

```bash
specrune task current
specrune context --mode phase
```

`task current` shows the binding, git state, and where the phase index says you
are. One binding per session; switch with `specrune task start <task>`.

## Step 2: Route by status and artifacts

Routing does not approve implementation; the activation step owns that gate.

| State | Next step |
|---|---|
| `planning`, no `prd.md` | requirement exploration → `specrune-brainstorm` |
| `planning`, `prd.md` only | decide lightweight vs complex: lightweight → manifest curation; complex → back to `specrune-brainstorm` for `design.md` + `implement.md` |
| `planning`, artifacts complete, manifests empty | manifest curation → `specrune task add-context` |
| `planning`, manifests curated | activation → ask the user first |
| `in_progress`, not started | implement → `specrune-before-dev` |
| `in_progress`, done, not checked | quality check → `specrune-check` |
| `in_progress`, check passed | spec update → commit → `specrune session record` → archive |
| `completed` / `done` | spec update → commit → `specrune session record` → `specrune task archive <task>` (`done` is a legacy spelling of `completed`) |
| `canceled` | abandoned, not finished. Archive it, or revive with `specrune task start <task>` (flips to `in_progress`, records the pickup) plus `specrune task set-status <task> in_progress --note "..."` to say how far it got |
| no task bound | run the `specrune-start` flow |

Step numbers are deliberately absent: they differ per workflow template
(`native` and `tdd` disagree), and `--step` returns empty with exit code 0 for a
number that does not exist — a hardcoded number silently skips `[required]`
steps. Route by role, then get the numbers from the per-turn breadcrumb or the
step headings in `.specrune/workflow.md`.

Phase rules:

1. Run steps in order within a phase; `[required]` steps are gates.
2. `[once]` steps are done once the required output exists. `prd.md` alone
   suffices only for lightweight tasks; complex ones also need `design.md` and
   `implement.md`.
3. Going back to an earlier phase is allowed when discoveries require it.

## Step 3: Load the specific step

```bash
specrune context --mode phase --step <X.X>
```

Follow the loaded instructions, then move to the next step.
