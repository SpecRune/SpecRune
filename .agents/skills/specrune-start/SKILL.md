---
name: specrune-start
description: Bootstrap a SpecRune session in a fresh conversation — load the compact context (specrune context), review recent sessions, then pick or resume a task. Use at the start of a session when no task is bound yet, or when the user types /specrune-start or says “开始会话/start a session”. NOT for exploring a new requirement (that is specrune-brainstorm) and not for resuming an already-bound task (that is specrune-continue).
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
For the reasoning behind an old decision, `specrune mem` — see
`specrune-session-insight` for which source to use.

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

## Step 3: Decide the next action

- **No task bound** — answer simple questions directly. For work with
  requirements worth writing down, ask before creating a task:
  ```bash
  specrune task create "<title>" --slug <ascii-slug> --description "<what it delivers>"
  ```
- **`planning`, no `prd.md`** — load `specrune-brainstorm` and run requirement
  exploration.
- **`planning`, `prd.md` exists** — lightweight tasks can be PRD-only; complex
  ones also need `design.md` + `implement.md`. Curate the manifests, then
  activate after the user confirms: `specrune task start <task>`.
- **`in_progress`** — route by how far it got: implementation not started →
  implement; done but unchecked → `specrune-check`; checked → spec update,
  commit, archive. Resolve step numbers from `specrune context --mode phase`
  (they differ per template); `/specrune-continue` does this routing for you.
- **`completed` / `done`** — work finished, not archived: spec update, commit,
  `specrune task archive <task>`.
- **`canceled`** — abandoned, not finished; never flip it to completed. Archive
  it, or revive with `specrune task start <task>` plus
  `specrune task set-status <task> in_progress --note "..."`.

## Skill routing

| User intent | Skill |
|---|---|
| New feature / unclear requirements | `specrune-brainstorm` |
| About to write code | `specrune-before-dev` |
| Done coding / quality check | `specrune-check` |
| Stuck / fixed the same bug multiple times | `specrune-break-loop` |
| Learned something worth capturing | `specrune-update-spec` |

Each step's full text lives in `.specrune/workflow.md`; load one with
`specrune context --mode phase --step N.N`. The per-turn breadcrumb names the
skill for the phase you are in.
