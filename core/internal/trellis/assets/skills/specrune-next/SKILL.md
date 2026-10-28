---
name: specrune-next
description: Bootstrap or resume a SpecRune session in a fresh conversation — load the compact context (specrune context), review recent sessions, then route the bound task to the right workflow step of .specrune/workflow.md. Use when the user types /specrune-next or /specrune-start, asks what to do next in the current task, or says 开始会话/继续/接着干, when no task is bound yet (bootstrap), or when a task is already bound (routing). For new requirement exploration use specrune-brainstorm.
---
# Next Step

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

## Step 2: Route by status and artifacts

Routing does not approve implementation; the activation step owns that gate.

| State | Next step |
|---|---|
| `planning`, no `prd.md` | requirement exploration → `specrune-brainstorm` |
| `planning`, `prd.md` only | decide lightweight vs complex: lightweight → manifest curation; complex → back to `specrune-brainstorm` for `design.md` + `implement.md` |
| `planning`, artifacts complete, manifests empty | manifest curation → `specrune task add-context` |
| `planning`, manifests curated | activation → ask the user first |
| `in_progress`, not started | implement → `specrune-before-dev` |
| `in_progress`, done, not checked | quality check → `specrune-review` |
| `in_progress`, check passed | spec update → commit → `specrune session record` → archive |
| `completed` / `done` | spec update → commit → `specrune session record` → `specrune task archive <task>` (`done` is a legacy spelling of `completed`) |
| `canceled` | abandoned, not finished. Archive it, or revive with `specrune task start <task>` (flips to `in_progress`, records the pickup) plus `specrune task set-status <task> in_progress --note "..."` to say how far it got |
| no task bound | simple questions: just answer. Task-shaped work: `specrune task create "<title>" --slug <ascii-slug> --description "<what it delivers>"`, then run requirement exploration via `specrune-brainstorm` |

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
