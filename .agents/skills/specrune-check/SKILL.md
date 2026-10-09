---
name: specrune-check
description: Quality check of the working tree against the task requirements and the project specs. Use at Phase 2 step 2.2, when asked to review or verify recent changes, or before committing.
---

# specrune-check

Comprehensive verification of recently written code: spec compliance,
cross-layer safety, and pre-commit checks.

## Step 1: Identify what changed

```bash
git diff --name-only HEAD
git status
```

## Step 2: Read task artifacts and applicable specs

Read the current task's artifacts in order: `prd.md`, then `design.md` and
`implement.md` when present.

```bash
specrune task show <task>
specrune packages
```

For each changed package/layer, read the spec index and follow its quality
check section into the concrete guideline files — the index is a pointer, not
the goal:

```bash
cat .specrune/spec/<package>/<layer>/index.md
```

## Step 3: Run project checks

Run the project's lint, type-check, and test commands. Fix any failures
before proceeding.

## Step 4: Review against checklist

### Code quality

- [ ] linter passes
- [ ] type checker passes (if applicable)
- [ ] tests pass
- [ ] no debug logging left in
- [ ] no suppressed warnings or type-safety bypasses

### Test coverage

- [ ] new function → unit test added
- [ ] bug fix → regression test added
- [ ] changed behavior → existing tests updated

### Spec sync

- [ ] does `.specrune/spec/` need an update (new pattern, convention, lesson)?
      If this change taught something non-obvious, load `specrune-update-spec`.

### Scope discipline

- [ ] any tidying of code the task did not require?
- [ ] any abstraction, config or extension point added for a case that does
      not exist yet?
- [ ] any speculative fallback for a state that cannot occur?
- [ ] any file changed that the acceptance criteria do not mention?
- [ ] any workaround added at the caller instead of a fix where the behavior
      actually lives?

## Step 5: Cross-layer dimensions (if applicable)

Skip this step if the change is confined to a single layer.

### A. Data flow (changes touch 3+ layers)

- [ ] read flow traces correctly: storage → service → API → UI
- [ ] write flow traces correctly: UI → API → service → storage
- [ ] types/schemas correctly passed between layers
- [ ] errors properly propagated to the caller

### B. Code reuse (new utilities, repeated values)

- [ ] searched for existing similar code before creating new
- [ ] a repeated value extracted only if it is one stable concept whose
      callers must change together — two literals that merely happen to match
      today stay separate
- [ ] after batch modification, all occurrences updated

### C. Import/dependency (new files)

- [ ] correct import paths, no cycles

### D. Same-layer consistency

- [ ] other places using the same concept behave consistently

## Step 6: Report and fix

Report every violation you find. Then:

- **Mechanical and local** (lint nit, missing type, wrong import, dead branch,
  failing assertion) → fix in place, then re-run project checks.
- **Design or judgment** (naming a shared concept, moving a module boundary,
  changing a public interface, reassigning where behavior lives) → record the
  evidence and your recommendation, and stop. Do not rewrite it silently.

If a fix would touch files outside the current task's scope, say so and stop
instead of widening the change.
