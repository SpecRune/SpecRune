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
- Follow "Review rounds and the ledger": read `review.md` first, verify old findings before new ones, report `Candidate: green|red` for the round, and never record the final `Verdict` or declare the task green or finished.
- Load any additional skills named in your dispatch prompt, not only this role skill.
- If the curated context is missing or incomplete, report it before task-dependent work.

## Dispatch note

The main session may have loaded other skills. They are not inherited
automatically: name the ones the sub-agent needs in the dispatch prompt. The
sub-agent loads its role skill and those named skills.

## Review rounds and the ledger

A review is a **round**, not a one-shot pass. Each round is a fresh check of the
current final diff against the task artifacts and `check.jsonl`. Its findings
live in `<task>/review.md`, the only handoff between rounds — never rely on a
previous round's conversation memory.

### The ledger

`review.md` sits in the task directory. The first round creates it; when the
role cannot write files, the round returns the ledger content to the parent,
which records it. The ledger is **append-only**: never delete or rewrite
earlier events. A finding's current status is its last event.

```markdown
# Review ledger

## Findings

### F1 · blocker · src/foo.go:42
Evidence: <reproducible fact, spec clause or acceptance criterion>
- R1 open: ...
- Fix1 fixed: ... (needs a fresh round)
- R2 verified: ...

### F2 · minor · src/bar.go:17
Evidence: ...
- R1 open: ...
- R1 deferred: ...

## Rounds

### Round 1 — 2026-11-08
Diff: working tree vs HEAD
Mutations: <what broke> → `<test name>` red
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F1, F2
Verified: none
Notes: ...
```

Rules:

- **Ids are stable and monotonic**: `F1`, `F2`, … A recurring problem cites the
  original id; it does not open a new one.
- **Severity**: `blocker` (wrong behavior, data loss, security, a failing build
  or test, a violated acceptance criterion or hard spec contract), `major`
  (missing or partial requirement, regression, logic without a test or with a
  test too weak to catch it, cross-layer contract mismatch), `minor` (local
  quality, naming, duplication, a missing edge test that does not change the
  requirement), `nit` (style, preference). Only blocker/major block green.
- **Status**: `open` → `fixed` (edited, not yet verified) → `verified` (a fresh
  round confirms it); or `rejected` / `deferred` with the reason recorded.
  `reopened` is `open` again. `fixed` is not closed.
  **What "confirms it" means depends on the finding.** For a blocker or major
  whose fix changes behavior, it means someone broke the fix and watched a test
  go red — a green suite on its own proves nothing, because a test can pass with
  the bug back: the fixture avoids the broken shape, the assertion never runs, or
  the change that was supposed to break it never landed. For a minor, a nit, or a
  fix with no behavior to break (a rename, a comment, a help string, an unused
  parameter, a spec sentence), a fresh round reading the diff settles it.
  Whichever it was, the round record says which.
- **A round is one fresh check, not one fix.** Fix records hang under the
  finding; they do not open a round.
- **Candidate vs verdict**: the check agent records `Candidate: green|red` for
  the round; the main session records the final `Verdict: green|red` after
  confirming it. Writing `review.md` is a ledger write, not a code or
  task-artifact edit.

### Every round

1. Read `review.md` first. Verify every `open` / `fixed` finding against the
   current diff before looking for anything new: settle it by the `Status` rule
   above, reopen it, or carry it forward.

   **Only the main session breaks a fix.** The check sub-agent may write nothing
   but `review.md`, and a round that edits code is red — so a check agent records
   "needs a mutation" in the ledger and the main session runs it between rounds.
   **Leave the tree as you found it**: `git status` when the round ends must
   match what it was when the round started. A fix that is still uncommitted is
   what `git checkout` and `git stash` throw away — copy the file aside and put
   it back, do not count on a clean state.
2. Then look for new findings under a fixed rubric. A finding must trace to
   (a) an acceptance criterion or requirement in `prd.md`, (b) a spec or guide
   in `check.jsonl`, or (c) the checklist in this skill. Anything else is at
   most a nit and cannot block green. Do not invent new standards between
   rounds.
3. Append `Round N` with the diff, `Mutations:`, candidate, verdict, new ids and
   verified ids.

### Green

A round is green only when all of these hold:

1. It is a **fresh check**: a new dispatch, or (inline) a new pass that starts
   from the ledger, not from the previous round's memory.
2. The round edited no code, specs, task artifacts, or templates. The only
   permitted write is `review.md`; writing the ledger does not make the round
   red. If it fixed a mechanical or local issue outside the ledger, its verdict
   stays **red** and the ledger says the edits need a fresh round. **A round
   that edited code or artifacts cannot be green.**
3. It has no new blocker/major finding.
4. Every finding in the ledger is terminal: `verified`, `rejected` or
   `deferred`. `open` and `fixed` are still unfinished.
5. The check agent records `Candidate: green` for the round; the main session
   confirms it and records the final `Verdict: green`. A check agent never
   records the final verdict and never declares the task green or finished.

Only the main session records the final `Verdict` and decides to run
`specrune task finish`. A check agent may declare a round red; it may report a
green candidate when conditions 1-4 hold.

Minor/nit may be deferred by the reviewer with a reason. Rejecting or deferring
a blocker/major needs the user's agreement.

### Fix rounds

The main session drives the loop: fresh check → fix → fresh check. The fix
round is executed by the **implement** sub-agent. It reads the open findings in
`review.md`, fixes them one by one, and appends a fix record under each
(`Fix1 fixed: …`). It does not close findings — only the next fresh check can
mark them `verified`. When `dispatch.implement` is `inline`, the main session
executes the fix round itself.

### Round cap

Default: **3 review rounds**. If round 3 is still red, the main session stops
and hands the ledger to the user: continue with an explicit budget extension,
accept/defer the remainder, or split a follow-up task. The cap is a circuit
breaker, not a permanent ban. Inline mode has weaker freshness: record
`inline: weaker freshness` in the ledger and prefer a sub-agent round for the
final green.

### Cloud mirror

`review.md` is the authority. A copy of a round may live on the PR or its issue
as a comment, but only the **main session** posts it and only after the round is
recorded. `review.md` is an append-only ledger, so post **just the round you are
closing** — never re-post the whole file: each round would leave another copy
and the PR would fill with a growing duplicate of every earlier round.

```bash
# one round, one comment — push only the latest round's section
awk '/^### Round 3 /{f=1} f' review.md | specrune task tracker comment <task> --stdin
specrune task tracker link-pr <task> <PR URL>       # once, to point later rounds at the PR
```

Adjust the `Round N` pattern to the round being pushed. **Posting one comment
per round is a hard requirement**, not a style choice: the ledger is append-only
and the cloud copy must mirror that structure. If a posted round needs a
correction, post a new comment saying what changed — never edit or delete the
old one.

A round that posts to the tracker is not a fresh check any more (it wrote
outside `review.md`), so the check agent never posts — it appends the round and
returns. Posting is not a review action either: comments carry no review state
(no approve / request changes), because those would record the agent's verdict as
the user's.

## Step 1: Identify what changed

```bash
git diff --name-only HEAD
git status
```

## Step 2: Read requirements and specs

Read the current task's artifacts (`prd.md`, then `design.md` /
`implement.md` when present — in online tracker mode those are issue-body
sections, read them with `specrune task doc <task> <doc>`), then find the specs that apply. List every spec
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

### Decision promotion check

For every structured decision summary, choose one outcome: promote to spec or
keep it in the task record. Promote only when the rule is cross-task, long-lived,
verifiable, and currently valid, and the target spec, conflict result, and
supersedes relation are unambiguous. A one-off implementation detail, an
unverified judgment, or process-only explanation stays in the task record.
When all conditions are clear, record the candidate in the ledger as
`Promote: <summary> → <spec>#<slug>` and leave the write to
`specrune-finish-work` — a round that edits specs cannot be green. Never scan
or extract the whole design, write session/mem, or revisit archived tasks. If
safety is unclear or the write fails, prompt only; do not block finish/archive.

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

Report every violation in `review.md` (see "Review rounds and the ledger") and
record `Candidate: green|red` for the round. Then split:

- **Mechanical and local** (lint nit, missing type, wrong import, dead branch,
  failing assertion) → fix in place when your role allows edits; otherwise
  report the exact fix. Re-run the checks. This round is now **red**: a round
  that edited code, specs, task artifacts, or templates cannot be green, and
  the next fresh round verifies the fix. Writing `review.md` does not count.
- **Design or judgment** (naming a shared concept, moving a module boundary,
  changing a public interface, reassigning where behavior lives) → record the
  evidence and your recommendation, and stop. Do not rewrite it silently.

If a fix would touch files outside the task's scope, say so and stop.
