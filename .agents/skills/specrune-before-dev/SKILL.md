---
name: specrune-before-dev
description: Load the task's requirements, specs and conventions before writing any code. Use when about to implement, when starting Phase 2 step 2.1, or whenever code is touched outside a brainstorm.
---

# specrune-before-dev

Reading the relevant specs first is mandatory: the point of this workflow is
that the implementation follows the specs rather than the model's habits.

## Steps

1. **Read the current task's planning artifacts** (if a task is bound):

   ```bash
   specrune task current
   specrune task show <task>
   ```

   - `prd.md` — requirements and acceptance criteria
   - `design.md` — technical design, when the task has one
   - `implement.md` — ordered execution plan, when the task has one

2. **Discover packages and their spec layers**:

   ```bash
   specrune packages
   specrune specs
   ```

3. **Identify which specs apply** — from the packages you are modifying, the
   kind of work (backend / frontend / tests / docs), and any spec or research
   paths the task artifacts cite.

4. **Read the spec index of each relevant module**, then the guideline files
   it points to:

   ```bash
   cat .specrune/spec/<package>/<layer>/index.md
   cat .specrune/spec/guides/index.md
   ```

   The index is a pointer, not the goal. Follow its pre-development checklist
   into the concrete files (error handling, conventions, mock strategies, …)
   — those are the coding standards you are about to be held to.

5. **For a non-trivial task, state the change boundary before writing code.**
   Non-trivial means it touches more than one file, crosses a layer, changes
   a public interface, or edits code you did not just write. Write down:

   - the smallest behavior gap between what happens now and what should happen
   - where that behavior actually lives (not where it is easiest to intercept)
   - which files you expect to change, and why each one is necessary
   - what you are explicitly not doing in this task
   - if a local refactor is needed, how you will show it did not change behavior

   A small, well-scoped change does not need this — do it directly.

   If the real scope turns out clearly larger than this, say so and why before
   continuing. Do not widen the change on your own.

6. Understand the standards you just read, then proceed with your plan.

This step is **mandatory** before writing any code.
