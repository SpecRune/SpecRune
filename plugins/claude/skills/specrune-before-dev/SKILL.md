---
name: specrune-before-dev
description: Load task requirements, specs and conventions before coding. Use in the main session before dispatch, or as the dispatched specrune-implement sub-agent.
---

# specrune-before-dev

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

Read the specs before coding so the implementation follows them, not the
model's habits.

## Who this skill is for

- **Main session** — read the task and specs, state the boundary, then dispatch `specrune-implement`.
- **Dispatched `specrune-implement` sub-agent** — run the steps below on the task path the parent supplied.

## Sub-agent boundaries

If you are the dispatched `specrune-implement` sub-agent:

- Use the task path from the parent's prompt or curated context. Do not run `task current` to discover the parent task.
- Do not create, start, finish, or archive tasks; do not commit.
- Load any additional skills named in your dispatch prompt, not only this role skill.
- If the curated context is missing or incomplete, report it before editing.

## Dispatch note

The main session may have loaded other skills. They are not inherited
automatically: name the ones the sub-agent needs in the dispatch prompt. The
sub-agent loads its role skill and those named skills.

## Steps

1. **Read the task's planning artifacts** (if a task is bound; a dispatched sub-agent uses the task path from its parent, never `task current`):

   Main session:

   ```bash
   specrune task current
   specrune task show <task>
   ```

   `prd.md` first; `design.md` / `implement.md` when present.

   In online tracker mode (`external_tracker.mode: online`) those three are
   sections of the task's issue body, not files: read one with
   `specrune task doc <task> <prd|design|implement>`, write with
   `specrune task doc <task> <doc> --set --stdin`. `task show` prints the mode
   and whether a body cache exists; a missing cache is not a blocker, run
   `specrune task doc <task> --refresh` once you have network.

2. **Find the specs that apply**:

   ```bash
   specrune packages
   specrune specs            # path + title only; add --verbose for bytes/density/index refs
   ```

   Read `.specrune/spec/<package>/<layer>/index.md` for each package you touch
   and follow it into the concrete guideline files. The index is a pointer, not
   the goal. Include `spec/guides/index.md` for cross-cutting checklists.

3. **State the change boundary** before writing code, for a non-trivial change
   (more than one file, crosses a layer, changes a public interface, or edits
   code you did not just write):

   - the behavior gap between now and target
   - where that behavior actually lives (not where it is easiest to intercept)
   - files you expect to change, and why each is necessary
   - what this task explicitly does not do
   - how you will show a local refactor did not change behavior

   If the real scope is clearly larger than that, say so before continuing.
   Do not widen the change on your own.
