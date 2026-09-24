---
name: specrune-session-insight
description: Reach into past AI conversation history through `specrune mem`. Use whenever the user asks "how did we solve X last time", "have we discussed this before", "what was the decision on X", "上次怎么解的", "之前讨论过吗", when starting a brainstorm that overlaps prior work, debugging a familiar bug, continuing a task across sessions, or doing a finish-work retrospective.
---

# specrune-session-insight

This skill teaches an AI **how to call `specrune mem`** — cross-session memory
over the conversation logs hosts already keep on disk — and **when reaching
for it is the right move**.

It is a **capability skill, not a workflow**: there is no output file, no
required write-back, no "always run at finish-work" rule. What to do with what
`mem` returns is a judgement call made in the moment.

## What `specrune mem` is

A local CLI that indexes past AI conversation logs (Pi, OpenCode, and other
hosts' session stores) and lets you list, search, drill into, and export
cleaned dialogue from them. All reads are local; nothing is uploaded.

## When to reach for it

The bar is "would a senior teammate ask: didn't we already talk about this?"

- **Brainstorm rerun risk** — starting work in an area the user has been in
  before; check for existing decisions before re-asking.
- **Familiar-bug debugging** — the pattern feels seen before; the past session
  can save a full debugging loop.
- **Cross-session continuation** — "where were we" / "继续上次的" without specifics.
- **Decision retrieval** — "the decision we made about X" lives in an old
  discussion, not in `prd.md` or `.trellis/spec/`.
- **Finish-work retrospective** — when the user explicitly asks what was
  decided / what hurt / what surprised them.
- **Pattern spotting** — "do I keep making this mistake on X".

If none of these apply, don't call `mem`. It is a tool, not a ceremony.

## When NOT to reach for it

- The relevant context is already in the current turn, `prd.md`, recent
  `git log`, or the open files.
- The question is about a fact in the code — `grep` / reading the file is
  faster and more authoritative.
- You are a sub-agent whose dispatch prompt already includes the curated
  `implement.jsonl` / `check.jsonl` context; piling `mem` on top just clutters.
- The user said not to dig through history.

## What to do with the result

Raw material, not a deliverable:

- **Quote inline** and cite the session id so the user can verify.
- **Fold a load-bearing decision into `prd.md` / `design.md`** — surface the
  proposed edit first.
- **Append to task notes** when it belongs to this task's record but not the PRD.
- **Promote to `.trellis/spec/`** via `specrune-update-spec` when it is a
  project-wide rule — this skill ends at the discovery.
- **Just absorb it** and answer better. Often right for one-off recall.

## How to call it

Full options: `specrune mem help`. The 80% cases:

```bash
specrune mem search "<keyword>"          # sessions mentioning a keyword
specrune mem list                        # what sessions exist
specrune mem extract <session-id> --phase brainstorm   # or --grep "<keyword>"
specrune mem context <session-id>        # densest turns + surrounding context
specrune mem projects                    # known project directories, then narrow
```

`--phase brainstorm|implement|all` slices a session at the `task create` /
`task start` boundaries: brainstorm recovers planning, implement recovers the
execution loop. Most subcommands accept `--cwd <project>` and `--json`.

## Out of scope

- `mem` never edits code or files; any write-back is your moment's decision.
- It is read-only over the platform stores and never pushes to a remote.
- It does not replace `specrune-update-spec` (promoting a finding) or the
  task/spec workflow itself.
