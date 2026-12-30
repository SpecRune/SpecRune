---
name: specrune-before-dev
description: Load task requirements, specs and conventions before coding. Use in the main session before dispatch, or as the dispatched specrune-implement sub-agent.
---

# specrune-before-dev

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

Read the specs before coding so implementation follows them, not habits.

## Who this skill is for

- **Main session** — read the task and specs, state the boundary, then dispatch `specrune-implement`.
- **Dispatched `specrune-implement` sub-agent** — run the steps on the task path the parent supplied.

## Sub-agent boundaries

If you are the dispatched `specrune-implement` sub-agent:

- Use the task path from the parent's prompt or curated context. Do not run `task current` to discover the parent task.
- Do not create, start, finish, or archive tasks; do not commit.
- Load any additional skills named in your dispatch prompt, not only this role skill.
- If the curated context is missing or incomplete, report it before editing.

## Dispatch note

Other skills are not inherited: name the ones the sub-agent needs in the
dispatch prompt; it loads its role skill and those named skills.

## Steps

1. **Read planning artifacts** (`prd.md` first; `design.md` / `implement.md` when present). Main session uses `specrune task current` / `specrune task show <task>`.
   Online mode (`external_tracker.mode: online`): read/write sections with `specrune task doc <task> <prd|design|implement>` and `--set --stdin`. `task show` reports mode and cache; a missing cache is not a blocker — run `specrune task doc <task> --refresh` with network.
2. **Find applicable specs**: run `specrune packages`, `specrune specs` (add `--verbose` for bytes/density/index refs) and `specrune specs --terms`; use the canonical names its `Avoid` lines fix. Read `.specrune/spec/<package>/<layer>/index.md` for each package touched and follow it into concrete guidelines — the index is a pointer, not the goal. Include `spec/guides/index.md` for cross-cutting checklists.
   Naming drift (one concept two names, one word two entities) → a `{#term-<word>}` block in the owning file now via `specrune-update-spec` (sub-agent reports it), never wait for the user.
3. **State the change boundary** before writing code for a non-trivial change (more than one file, crosses a layer, changes a public interface, or edits code you did not just write):
   - the behavior gap between now and target
   - where that behavior actually lives (not the easiest interception point)
   - files expected to change, and why each is necessary
   - what this task explicitly does not do
   - how a local refactor's behavior is shown unchanged

   If the real scope is clearly larger, say so before continuing; do not widen
   the change on your own.
