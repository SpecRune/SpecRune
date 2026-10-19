---
name: specrune-session-insight
description: Recall earlier sessions through two sources with different jobs — `specrune session log` (the committed session records — what was done, which task it belonged to, how it ended, where it left off) and `specrune mem` (raw host conversation logs — why a decision was made). Use whenever the user asks "how did we solve X last time", "have we discussed this before", "what was the decision on X", "where were we", "上次怎么解的", "之前讨论过吗", when starting a brainstorm that overlaps prior work, debugging a familiar bug, continuing a task across sessions, or doing a finish-work retrospective.
---

# specrune-session-insight

Two sources answer different questions, and choosing wrongly is the failure
mode: `mem` returns a week of unrelated sessions for "who touched this", a
session record summarizes what happened without the why.

A capability, not a workflow: no output file, no required write-back. What to do
with a finding is a judgement call in the moment.

## The two sources

| Question | Source |
|---|---|
| What did we do, which task, how did it end, where to pick up? | `specrune session log` |
| What did we decide, and **why**? | `specrune mem` |
| What rule does the team follow? | `.specrune/spec/` — neither source is normative |
| What is this task meant to deliver? | the task's `prd.md` |

## Order matters

Start with `session log` — a text scan over committed markdown: cheap and
deterministic. Escalate to `mem` only when the question is about reasoning: it
ranks across every session on this machine from every host, so a keyword like
`config` matches a hundred sessions and none may be the one.

```bash
specrune session log                 # last 3: title, task, status, next step
specrune session log -n 10
specrune session log --grep slug     # scan every session
specrune session log --session 37    # one session in full
```

The last few are usually already injected as `RECENT SESSIONS`; run the command
when you need more or the injected list is stale. Entries without **Next Steps**
were recorded before the field existed — normal, not to be backfilled.

`mem` reads the platform's own stores — single-machine, per-host, gone once
those stores are cleaned. That asymmetry is why `session log` is the default and
`mem` the escalation: questions about a repo should be answerable from the repo.

## `mem`, concretely

```bash
specrune mem search "<keyword>"          # sessions mentioning a keyword
specrune mem context <session-id>        # densest turns + surrounding context
specrune mem extract <session-id> --phase brainstorm   # or --grep "<keyword>"
specrune mem projects                    # known project directories
```

`--phase brainstorm|implement|all` slices a session at the `task create` /
`task start` boundaries. Most subcommands accept `--cwd <project>` and `--json`.

## When not to use either

- The context is already in this turn, `prd.md`, recent `git log`, or open files.
- The question is about a fact in the code — `grep` / reading the file wins.
- You are a sub-agent whose dispatch prompt already carries the curated
  manifests.
- The user said not to dig through history.

## What to do with the result

Raw material, not a deliverable: quote inline with the session number so the
user can verify; fold load-bearing decisions into `prd.md` / `design.md`
(surface the edit first); append to task notes; promote project-wide rules via
`specrune-update-spec`; or just absorb it and answer better.

Neither source edits files, and `mem` never pushes anything anywhere.
