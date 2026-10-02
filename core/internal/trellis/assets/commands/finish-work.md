# Finish Work

Wrap up the current session: verify the tree, archive the finished task(s),
and record the session journal. Code commits are NOT done here — they happen
in workflow step 3.4 and must already be in history before you start.

## Step 1: Survey current state

```bash
specrune context --mode record
git status --porcelain
```

Record mode prints:

- **Active tasks** — check whether any besides the current one are actually
  done and should be archived this round.
- **Git status** — what's dirty.
- **Recent commits** — the hashes Step 4 needs for `--commit`.

If record mode surfaces other completed tasks, surface them with a one-shot
confirmation: "These N tasks look done — archive them too this round? [y/N]"
Default is no; the session's bound task is archived in Step 3 regardless.

## Step 2: Sanity check — classify dirty paths

Filter out paths under `.trellis/workspace/` and `.trellis/tasks/` — those go
dirty from archive and journal writes made by this very flow. For each
remaining path, decide whether it belongs to **this task** or to **other
parallel work** (another terminal window, an unrelated edit):

- Paths referenced in this task's `prd.md` / `implement.jsonl` /
  `check.jsonl` → this task
- Paths in code areas matching the task's stated scope, or that you remember
  editing this session → this task
- Paths in unrelated areas you have no recollection of touching → other work

Then route:

- **Looks like this task's work** — bail out with:
  > "Working tree has uncommitted code changes from this task: `<list>`.
  > Commit them (workflow step 3.4) before running finish-work."

  Do NOT run `git commit` here. Do NOT prompt the user to commit. Go back to
  step 3.4 and drive the batched commit there.
- **All remaining paths look unrelated** — report them once and continue:
  > "FYI, dirty files outside this task's scope — leaving them alone: `<list>`."
- **Genuinely unsure** — ask once: "Are `<list>` this task's work I forgot to
  commit, or another window's? (commit / ignore)" — then route per the answer.

## Step 3: Finish and archive

Verify every acceptance criterion in `prd.md`, then:

```bash
specrune task finish
specrune task archive <task>
```

At minimum: the session's bound task (if any), plus any extras the user
confirmed in Step 1. Archive flips the status to `completed`, moves the
directory to `.trellis/tasks/archive/<YYYY-MM>/`, clears session pointers
aimed at it, and commits. Skip this step when there is no task to archive.

## Step 4: Record the session journal

```bash
specrune session record --title "Session title" \
  --commit "hash1,hash2" \
  --summary "Brief summary of what happened" \
  --next-step "What the next session should pick up first"
```

Use the work-commit hashes from Step 1 (`git log --oneline` also shows them),
not the archive commits from Step 3. This appends the journal entry, updates
`workspace/index.md`, and commits.

**`--next-step` is for the next session, not this one.** It is the only field
that answers "where did I leave off" — the summary says what happened, the
Next Steps say what to do about it first. Write it for a session with no
memory of this one: name the concrete next action, not a topic. Repeat the
flag for several items; the first one is what gets surfaced.

Journal entries written before this existed have no Next Steps. Their absence
in `specrune session log` is normal — do not go back and backfill them.

Final git log order: `<work commits from 3.4>` → `chore(task): archive ...`
→ the journal commit.
