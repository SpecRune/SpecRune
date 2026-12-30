---
name: specrune-goal
description: Guides a confirmed SpecRune task in the current Codex thread when the user requests a native Goal or continuation in Persistent mode. Ordinary development and task activation do not request a Goal.
---

# Continue one task in Codex

Keep the user's thread, selected model and permissions. Skip Goal tools for
ordinary work or a Persistent-only request. Use Persistent only when already
enabled. If the requested mode or tools are unavailable, explain what can be
done this turn. Never simulate continuation or promise background work.

On a native Goal request or Goal turn, call `get_goal` first. Follow current
tool instructions. For a status query, just report back.

- If the user explicitly asks to pause this active Goal, use `update_goal`
  with `paused` immediately. Report the result and stop before task checks.
  Interrupting a turn may leave a Goal active. The user controls resume.
- Reuse a matching active Goal. Stop and report a failed lookup, a different
  unfinished Goal or an uncertain match. Respect paused, blocked and limited
  states. Never recreate a missing or completed Goal on continuation.

## Check the task before acting

Run these checks at entry, on every continuation or resume and before delivery.
Stop if the project lacks `.specrune/` or has `.specrune-disabled`.

1. Verify this thread's `contextKey` and binding with `specrune task current --json`.
   Pass the full `taskRef` to `specrune task show <task> --json`. Match the original
   worktree, branch, task identity in `task.json` and real directory under
   `.specrune/tasks/`. Keep the directory identity in the thread to detect
   replacement at the same path. For example, run
   `node -e "const f=require('node:fs'),p=f.realpathSync(process.argv[1]),s=f.statSync(p,{bigint:true});console.log(p,s.dev,s.ino,s.birthtimeNs)" "<task>"`.
2. Stop task writes and report any missing, stale or changed binding, uncertain
   scope or identity, or a recreated, canceled or unactivated task. Never
   guess, rebind or run `task start` to fix it. A completed task permits only
   outstanding wrap-up. If archive cleared the binding, verify that archive
   and delivery from history without replaying either.
3. Read `.specrune/workflow.md`, the current step, PRD acceptance criteria
   (`specrune task doc <task> prd`), plans and `review.md` where present.
   Check Git history, changes and delivery records. Skip completed actions.

Only if the user explicitly requests creation of a native Goal, these checks
pass and `get_goal` confirms no unfinished Goal, call `create_goal`. Include
the worktree, task directory identity, agreed outcome, acceptance source
and delivery limits in the objective. Set `token_budget` only when explicitly requested.

## Follow the project

Proceed without reconfirming approved steps. Follow the project's dispatch,
independent review, fix and fresh recheck rules. Preserve user limits even
when the workflow normally goes further. Check authorization and prior results
separately for commits, recording, archive, push, PR and release. A Goal grants
no extra permission. Leave merging to the user. If a decision or permission
is missing, explain what is needed and continue only independent, safe work.

For a native Goal, recheck `get_goal` before changing its status. Use
`update_goal` only for the same active Goal and report the result.

- Set `blocked` once the same obstacle prevents all meaningful progress for
  three consecutive Goal turns, including the initial turn, and needs user
  input or an external change. Count afresh after resume.
- Set `complete` only after verifying the entire objective. For a budgeted
  Goal report final token usage from the result.
