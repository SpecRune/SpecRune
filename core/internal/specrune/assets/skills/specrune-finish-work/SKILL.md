---
name: specrune-finish-work
description: Record the session, then archive the finished task. Use only AFTER its quality check passed, on /specrune-finish-work or 收尾/finish work/归档. Not for review or spec updates (specrune-check/-update-spec).
---
# Finish Work

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

Wrap up the session without asking the user: verify the tree, record the
session, archive finished task(s). Spec updates are not done here — load `specrune-update-spec` for those.
Code commits are NOT done here — they belong to the workflow's commit step and
must already be in history. That step is named, not numbered: numbers differ per
workflow template and a stale one points at the wrong step with no error.

## Step 1: Survey current state

```bash
specrune context --mode record
git status --porcelain
```

Record mode lists active tasks, dirty paths, and recent commits (hashes Step 3
needs). Archive only the bound task; list any other completed tasks in the
session record — do not ask. The bound task is archived regardless.

## Step 2: Classify dirty paths

Ignore `.specrune/workspace/`, `.specrune/tasks/` and `.specrune/sessions/`:
this flow writes there. For the rest, decide whether each path is this task's
work (cited in `prd.md` / manifests, or in code areas of its scope) or another
window's:

- **This task's work** — do not `git commit` here; send the run back to the
  commit step in the same pass and report the paths.
- **Unrelated** — report once and continue.
- **Unsure** — treat as unrelated: leave the paths untouched and note them in the session record.

## Step 3: Record the session

Before recording, handle every structured decision summary — including `Promote:`
candidates in `review.md`. Promote only a cross-task, long-lived, verifiable,
currently valid behavior rule when target spec, conflict result and supersedes
relation are clear; otherwise keep it in the task record and note it in the session record. Route
mechanical facts to tests/assertions and leave a verification pointer in the
spec block. Use `specrune-update-spec`; preserve the source task and
`取代：req:<file>#<slug>`; never scan the whole design or write session/mem.
Failed or ambiguous promotion must not block finish or archive.

Verify every acceptance criterion in `prd.md` first — the summary claims what
happened. Claim only checks you ran; an unverified criterion is recorded as
unverified with the reason. In online tracker mode read it with
`specrune task doc <task> prd` (same headings, issue body as carrier).

```bash
specrune session record --title "Session title" \
  --commit "hash1,hash2" \
  --summary "Brief summary of what happened" \
  --next-step "What the next session should pick up first"
```

**Record before archiving.** The record's `task:` field resolves from the
active-task pointer, and `task archive` clears session pointers aimed at the
task it moves — archiving first leaves the field empty and still exits 0. Pass
work commits from Step 1, not archive commits.

`--next-step` is for a session with no memory of this one: name the concrete next
action, not a topic. Repeat the flag for several items; the first is surfaced.
Older records without Next Steps are normal — do not backfill.

## Step 4: Finish and archive

```bash
specrune task finish
specrune task archive <task>
```

At minimum the bound task, plus extras confirmed in Step 1. Archive moves the
directory to `.specrune/tasks/archive/<YYYY-MM>/`, clears session pointers, and
commits. It marks the task `completed` — except `canceled`, which keeps its
status and empty completion date. Skip when there is no task.

## Where the wrap-up commits go

All three commits — work, session record, `chore(task): archive …` — belong to
the task branch and its PR before it merges:

- **Merging is the user's action.** Push the task branch and open the PR; never
  `gh pr merge`, never merge into the base branch, never push to base.
- **Record and archive on the branch.** `task archive` refuses to archive on the
  base branch when the task records another work branch, and `session record`
  skips auto-commit in the same situation (record written, left `pending`, exits
  non-zero). Re-run on the task branch to converge.

No remote or no PR flow: skip push, keep commits on the task branch.
Final commit order: work commit → session record → `chore(task): archive ...`.
