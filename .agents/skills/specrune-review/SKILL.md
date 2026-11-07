---
name: specrune-review
description: Quality check changes against task requirements and specs. Use in the main session or by the dispatched specrune-check sub-agent to review or verify recent changes before committing.
---

# specrune-review

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

Verify recently written code: spec compliance, cross-layer safety, pre-commit
checks.

## Who this skill is for

- **Main session** — review the change yourself, then dispatch `specrune-check`.
- **Dispatched `specrune-check` sub-agent** — run the review below. You are already the sub-agent; do not dispatch another check.

## Sub-agent boundaries

If you are the dispatched `specrune-check` sub-agent:

- Use the task path from the parent's prompt or curated context. Do not infer it from `task current`, your child session, environment, or another session.
- Do not create, start, finish, or archive tasks; do not commit.
- Do not edit specs. Report spec drift to the parent; the main session decides whether to load `specrune-update-spec`.
- Fix mechanical and local issues in scope when your role allows edits; otherwise report them. For design or judgment calls, report the evidence and stop.
- Load any additional skills named in your dispatch prompt, not only this role skill.
- If the curated context is missing or incomplete, report it before task-dependent work.

## Dispatch note

The main session may have loaded other skills. They are not inherited
automatically: name the ones the sub-agent needs in the dispatch prompt (or
pass `skills` to `specrune_subagent`). The sub-agent loads its role skill and
those named skills.

## Step 1: Identify what changed

```bash
git diff --name-only HEAD
git status
```

## Step 2: Read requirements and specs

Read the current task's artifacts (`prd.md`, then `design.md` /
`implement.md` when present), then find the specs that apply. List every spec
first so a relevant one outside the changed files is not missed; for each
changed package/layer read its spec index and follow the quality checklist it
points at, including the cross-cutting guides:

```bash
specrune task show <task>
specrune specs
specrune packages
cat .specrune/spec/<package>/<layer>/index.md
cat .specrune/spec/guides/index.md
```

A dispatched check sub-agent uses the task path from its dispatch prompt or
curated context; do not run `task current` to discover it.

## Step 3: Run project checks

Run the lint, type-check and test commands. Fix failures before going on.

## Step 4: Review against the checklist

**Code quality** — linter, type checker and tests pass; no debug logging left
in; no suppressed warnings or type-safety bypasses.

**Test coverage** — new function → unit test; bug fix → regression test;
changed behavior → existing tests updated.

**Spec sync** — if this change taught something non-obvious, load
`specrune-update-spec`. The wrap-up itself (record the session, then archive)
belongs to `specrune-finish-work`, not here. A dispatched check sub-agent
reports the drift instead of editing specs.

**Scope discipline** — no tidying the task did not require, no abstraction or
extension point for a case that does not exist, no fallback for a state that
cannot occur, no file the acceptance criteria do not mention, no workaround
piled at the caller when the behavior lives elsewhere.

## Step 5: Cross-layer dimensions (skip if single-layer)

- **Data flow** — trace one read path and one write path end to end; types,
  schemas and errors pass cleanly between layers.
- **Code reuse** — existing similar code searched before adding new; a repeated
  value extracted only when it is one concept whose callers must change
  together.
- **Imports** — correct paths, no cycles.
- **Same-layer consistency** — other places using the same concept behave the
  same way.

## Step 6: Report and fix

Report every violation. Then split:

- **Mechanical and local** (lint nit, missing type, wrong import, dead branch,
  failing assertion) → fix in place when your role allows edits; otherwise
  report the exact fix. Re-run the checks.
- **Design or judgment** (naming a shared concept, moving a module boundary,
  changing a public interface, reassigning where behavior lives) → record the
  evidence and your recommendation, and stop. Do not rewrite it silently.

If a fix would touch files outside the task's scope, say so and stop.
