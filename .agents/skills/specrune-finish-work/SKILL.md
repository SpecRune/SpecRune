---
name: specrune-finish-work
description: Record the session, then archive the finished task. Use only AFTER its quality check passed, on /specrune-finish-work or 收尾/finish work/归档. Not for review or spec updates (specrune-check/-update-spec).
---
# Finish Work

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

Wrap up the session: verify the tree, record the session, archive the finished
task(s). Spec updates are not done here — load `specrune-update-spec` for those.
Code commits are NOT done here — they belong to the workflow's commit
step and must already be in history. That step is named, not numbered: numbers
differ per workflow template and a stale one points at the wrong step with no
error.

## Step 1: Survey current state

```bash
specrune context --mode record
git status --porcelain
```

Record mode lists active tasks, dirty paths, and recent commits (the hashes
Step 3 needs). If it surfaces other completed tasks, ask once — "These N tasks
look done — archive them too this round? [y/N]", default no. The bound task is
archived regardless.

## Step 2: Classify dirty paths

Ignore `.specrune/workspace/`, `.specrune/tasks/` and `.specrune/sessions/`:
this flow writes there. For the rest, decide whether each path is this task's
work (cited in `prd.md` / the manifests, or in code areas of its scope) or
another window's. Then:

- **This task's work** — stop. Report the paths and send the user back to the
  commit step. Do not `git commit` here and do not ask the user to.
- **Unrelated** — report once and continue.
- **Unsure** — ask once, then route by the answer.

## Step 3: Record the session

Before recording, handle every structured decision summary — including the
`Promote:` candidates a review round recorded in `review.md`. Promote only a
cross-task, long-lived, verifiable, currently valid rule when its target spec,
conflict result, and supersedes relation are clear; otherwise keep it in the
task record and prompt. Controlled promotion goes through
`specrune-update-spec`, writes only the summary to an existing spec, preserves
the source task and `取代：req:<file>#<slug>`, and never scans the whole design or
writes session/mem. A failed or ambiguous promotion must not block finish or
archive.

Verify every acceptance criterion in `prd.md` first — the summary claims what
happened. Claim only checks you ran; an unverified criterion is recorded as
unverified with the reason. In online tracker mode read it with
`specrune task doc <task> prd` (same headings, the carrier is the issue body).

```bash
specrune session record --title "Session title" \
  --commit "hash1,hash2" \
  --summary "Brief summary of what happened" \
  --next-step "What the next session should pick up first"
```

**Record before archiving.** The record's `task:` field resolves from the
active-task pointer, and `task archive` clears session pointers aimed at the task
it moves — archiving first leaves the field empty and still exits 0. Pass the
work commits from Step 1, not the archive commits.

`--next-step` is for a session with no memory of this one: name the concrete
next action, not a topic. Repeat the flag for several items; the first is what
gets surfaced. Older records without Next Steps are normal — do not backfill.

## Step 4: Finish and archive

```bash
specrune task finish
specrune task archive <task>
```

At minimum the bound task, plus any extras confirmed in Step 1. Archive moves
the directory to `.specrune/tasks/archive/<YYYY-MM>/`, clears session pointers,
and commits. It marks the task `completed` — except `canceled`, which keeps its
status and empty completion date. Skip when there is no task.

## Where the wrap-up commits go

All three commits — work, session record, `chore(task): archive …` — belong to
the task branch and to its PR, before it merges. Two rules:

- **Merging is the user's action.** Push the task branch and open the PR when the
  project uses one; never `gh pr merge`, never merge into the base branch, never
  push to base.
- **Record and archive on the branch.** `task archive` refuses to archive on the
  base branch when the task records another work branch, and `session record`
  skips its auto-commit in the same situation (the record is written and left
  `pending`, the command exits non-zero). Re-run on the task branch to converge.

No remote or no PR flow: skip the push, keep the commits on the task branch.

Final commit order: work commit → session record → `chore(task): archive ...`.
