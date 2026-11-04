---
description: Start a SpecRune session: load context, pick or resume the active task
---

# Start Session

Load the compact context by hand — at the start of a conversation, or when the
host platform has no session-start hook.

## Step 1: Current state and recent sessions

```bash
specrune context
specrune session log
```

The log shows what happened recently, which task each session belonged to, and
where it left off. Hook-driven platforms get the same three entries injected
automatically; ask the user what they were working on only when both are empty.
For the reasoning behind an old decision, `specrune mem` — the `specrune-update-spec`
skill's step 3 holds the two-sources table for choosing between the two.

## Step 2: Workflow and spec indexes

```bash
specrune context --mode phase
specrune packages
specrune specs
cat .specrune/spec/<package>/<layer>/index.md   # each layer you expect to touch
cat .specrune/spec/guides/index.md
```

Read indexes only for areas the work will touch; the index points at the
guidelines, and `.specrune/workflow.md` holds the full flow (read on demand).

## Step 3: Follow the project workflow

`.specrune/workflow.md` is the only routing authority. Read its phase index,
the current breadcrumb, and the relevant step before choosing an action. Do not
assume a particular status set, phase count, step number, or native/tdd route.
For a bound task, load `specrune-next`; it explains how to use the project's
workflow rather than copying a route table into this command.

## Skill routing

| User intent | Skill |
|---|---|
| New feature / unclear requirements | `specrune-brainstorm` |
| About to write code | `specrune-before-dev` |
| Done coding / quality check | `specrune-review` |
| Stuck / fixed the same bug multiple times | `specrune-break-loop` |
| Learned something worth capturing | `specrune-update-spec` |

Each step's full text lives in `.specrune/workflow.md`; load one with
`specrune context --mode phase --step N.N`. The per-turn breadcrumb names the
skill for the phase you are in.
