---
name: specrune-review
description: Quality check changes against task requirements and specs. Use in the main session or by the dispatched specrune-check sub-agent to review or verify recent changes before committing.
---

# specrune-review

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

## Who this skill is for

- **Main session** — review yourself, then dispatch `specrune-check`.
- **Dispatched `specrune-check` sub-agent** — run the review; do not dispatch another check.

## Sub-agent boundaries

If you are the dispatched `specrune-check` sub-agent:

- Use the task path from the parent's prompt or curated context; do not infer it from `task current` or another session.
- Do not create, start, finish, or archive tasks; do not commit.
- Do not edit specs. Report drift to the parent, which decides whether to load `specrune-update-spec`; a passed check hands off to `specrune-finish-work`.
- Fix mechanical and local issues in scope when allowed; otherwise report them. For design or judgment calls, report the evidence and stop.
- Follow "Review rounds and the ledger": read `review.md` first, verify old findings first, report `Candidate: green|red` for the round, never record the final `Verdict`, and never declares the task green or finished (only the main session may).
- Load any additional skills named in your dispatch prompt; if curated context is missing or incomplete, report it before task work.

## Dispatch note

The main session may have loaded other skills. They are not inherited automatically: name the ones the sub-agent needs in the dispatch prompt. The sub-agent loads its role skill and those named skills.

## Review rounds and the ledger

A review is a **round**: a fresh check of the current final diff against the task artifacts and `check.jsonl`. Findings live in `<task>/review.md`, the only handoff between rounds — never rely on a previous round's conversation memory.

`review.md` is append-only: never delete or rewrite earlier events; a finding's current status is its last event. The first round creates it; when the role cannot write files, it returns the ledger to the parent.

```markdown
# Review ledger

## Findings

### F1 · blocker · src/foo.go:42
Evidence: <reproducible fact, spec clause or acceptance criterion>
- R1 open: ...
- Fix1 fixed: ... (needs a fresh round)
  Proof: mutation — broke src/foo.go:42, `login_test` red on "token != nil"; restored, diff unchanged
- R2 verified: ...

## Rounds

### Round 1 — 2026-11-08
Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F1
Verified: none
```

Rules:

- **Ids are stable and monotonic**: `F1`, `F2`, …; recurring problems cite the original id.
- **Severity**: `blocker` (wrong behavior, data loss, security, failing build/test, violated acceptance criterion or hard spec contract), `major` (missing/partial requirement, regression, logic without a test or with a weak test, cross-layer mismatch), `minor` (local quality, naming, duplication, non-requirement edge test), `nit` (style). Only blocker/major block green.
- **Status**: `open` → `fixed` (edited, unverified) → `verified` (fresh round confirms); or `rejected` / `deferred` with reason. `reopened` is `open` again; `fixed` is not closed.
  **What "confirms it" means:** a blocker/major fix that changes runtime behavior needs the fixer's `Proof:` line, with `file:line`: the test went red for the expected reason before the fix, or the fixer later broke the fix and watched a test go red on an assertion (a red build does not count). Without the line the finding stays `fixed`. Minor/nit and no-behavior fixes (rename, comment, help string, spec sentence) are settled by reading the diff. Steps: references/mutation-proof.md.
- **One round is one fresh check, not one fix.** Fix records hang under the finding; they do not open a round.
- **Candidate vs verdict**: the check agent records `Candidate: green|red`; the main session confirms it and records the final `Verdict: green|red`. Writing `review.md` is a ledger write, not a code or task-artifact edit.

### Every round

1. Read `review.md` first: verify every `open` / `fixed` finding against the current diff (settle, reopen, or carry forward). A `Proof:` line is evidence to check, not something the check re-performs.
2. Find new issues under a fixed rubric: a finding must trace to (a) a requirement in `prd.md`, (b) a spec/guide in `check.jsonl`, or (c) this skill's checklist. Everything else is at most a nit. Do not invent new standards between rounds.
3. Append `Round N` with the diff, candidate, verdict, new ids and verified ids.

### Green

A round is green only when:

1. It is a **fresh check** (new dispatch, or inline pass from the ledger, not previous memory).
2. The round edited no code, specs, task artifacts, or templates; the only permitted write is `review.md`. If it fixed anything outside the ledger, its verdict stays **red** and a fresh round must verify. **A round that edited code or artifacts cannot be green.**
3. It has no new blocker/major finding.
4. Every finding is terminal: `verified`, `rejected` or `deferred`; `open` and `fixed` are unfinished.
5. It records `Candidate: green`; the main session confirms and records the final `Verdict: green`. Only the main session can declare green or run `specrune task finish`.

Minor/nit may be deferred with a reason. Rejecting or deferring a blocker/major needs the user's agreement.

### Fix rounds

The main session drives fresh check → fix → fresh check. The **implement** sub-agent reads open findings in `review.md`, fixes them, and appends a fix record under each (`Fix1 fixed: …`); for a blocker/major runtime fix it adds the `Proof:` line. It does not close findings — only the next fresh check marks them `verified`. With `dispatch.implement` = `inline`, the main session fixes in place.

### Round cap

Default: **3 review rounds**. If round 3 is still red, the main session stops and hands the ledger to the user: extend the budget explicitly, accept/defer the rest, or split a task. The cap is a circuit breaker, not a ban. Inline mode has weaker freshness: record `inline: weaker freshness` in the ledger and prefer a sub-agent round for final green.

### Cloud mirror

Online tracker mode only: one comment per round, only the main session posts. Rules: references/cloud-mirror.md.

## Step 1: Identify what changed

```bash
git diff --name-only HEAD
git status
```

## Step 2: Read requirements and specs

Read the task artifacts first (`prd.md`, then `design.md` / `implement.md` when present — online mode: `specrune task doc <task> <doc>`), then the applicable specs. For each changed package/layer read its spec index and follow it into concrete guidelines, including cross-cutting guides:

```bash
specrune task show <task>
specrune specs
specrune packages
cat .specrune/spec/<package>/<layer>/index.md
cat .specrune/spec/guides/index.md
```

A dispatched check sub-agent uses the task path from its dispatch prompt or curated context; do not run `task current` to discover it.

## Step 3: Run project checks

Run lint, type-check and test commands; fix failures before going on.

## Step 4: Review against the checklist

### Decision promotion check

For each structured decision summary: promote only when the rule is cross-task, long-lived, verifiable, and currently valid, with an unambiguous target spec, conflict result, and supersedes relation; otherwise keep it in the task record and prompt. A one-off detail, unverified judgment, or process note stays in the record. When clear, record `Promote: <summary> → <spec>#<slug>` in the ledger; leave the write to `specrune-finish-work` — a round that edits specs cannot be green. Never scan or extract the whole design, write session/mem, or revisit archived tasks. Never block finish/archive on a failed promotion.

**Code quality** — linter, type checker and tests pass; no debug logging, suppressed warnings or type-safety bypasses.

**Test coverage** — new function → unit test; bug fix → regression test; changed behavior → updated tests.

**Spec sync** — if the change taught something non-obvious, load `specrune-update-spec`. Wrap-up (session record, then archive) belongs to `specrune-finish-work`. A check sub-agent reports drift instead of editing specs.

**Scope discipline** — no unrequired tidying, no speculative abstraction/extension point/fallback, no file the acceptance criteria omit, no caller-side workaround when behavior lives elsewhere.

## Step 5: Cross-layer dimensions (skip if single-layer)

- **Data flow** — trace one read and one write path end to end; types, schemas and errors pass cleanly.
- **Code reuse** — search existing similar code first; extract a repeated value only when callers must change together.
- **Imports** — right paths, no cycles.
- **Same-layer consistency** — other places using the same concept behave the same way.

## Step 6: Report and fix

Record every violation in `review.md` and `Candidate: green|red`. Then:

- **Mechanical/local** (lint nit, missing type, wrong import, dead branch, failing assertion) → fix in place when allowed; otherwise report the exact fix and re-run checks. The round is now **red**; the next fresh round verifies. Writing `review.md` does not count.
- **Design/judgment** (shared concept name, module boundary, public interface, behavior owner) → record evidence and recommendation, then stop; do not rewrite silently.

If a fix would touch files outside the task's scope, say so and stop.
