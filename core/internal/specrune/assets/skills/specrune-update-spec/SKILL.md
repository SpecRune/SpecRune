---
name: specrune-update-spec
description: Capture a learned contract, convention or gotcha into .specrune/spec/. Use after a task, bug fix, or when future sessions must know it. Recall "how did we solve X last time", "have we discussed this before", 上次怎么解的, 之前讨论过吗.
---

# specrune-update-spec

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

Promote what you learned — from debugging, implementing or discussion — into
the project's specs while the insight is fresh. The workflow's scheduled
spec-update step is only a checkpoint for what was already learned.

Controlled promotion may automatically write only a structured decision summary
that is cross-task, long-lived, verifiable, currently valid, and has an
unambiguous target, conflict result, and supersedes relation. Otherwise prompt
instead. Never scan or extract a whole design, write session/mem, or revisit an
archived task; a failed write must not block finish/archive.

## Controlled promotion procedure

When called from finish, process each structured summary independently. A review
round only records `Promote:` candidates in `review.md`; it does not write.

1. Read the target spec, run `rg -n '<decision token>' .specrune/spec/`, then
   run `specrune session log --grep '<decision token>'` before writing.
2. Check the four gates: cross-task, long-lived, verifiable, currently valid.
   If any gate, target, conflict result, or supersedes relation is unclear, stop
   and prompt.
3. If safe, write the smallest contract patch through this existing update-spec
   flow only. Preserve the source task and add `取代：req:<file>#<slug>` when
   replacing a contract; turn the old block into a pointer when required.
4. Never copy or filter the whole design, create ADR/decisions, write
   session/mem, or revisit archived tasks. Report a failed write; do not block
   finish/archive.

## What a spec may say

A spec states what a reader cannot recover from the source: the constraint, when
it applies, and what breaks when crossed. If the source already answers the
question, a block restating it is a copy that rots.

Write the rule and the path. Do not write signatures, field lists, env key
inventories, error-code tables, counts, or symbol names: those are source facts
with no gate behind them. A path reference is checked on every run; a
transcription is checked by nobody.

**A rule a check can decide is not spec prose.** If a test, linter or the type
system could decide a rule, land the check first and watch it fail on a
deliberate violation; a check that never failed proves nothing. The block keeps
what the check cannot carry: why the rule exists, when to relax it, and one line
pointing at the check by path or command. Restating a checked rule is the next
stale assertion.

Write a block when the change leaves a rule that outlives it — a new/changed
command or API promise, a cross-layer contract, a schema or migration rule, or
infra wiring whose constraint is invisible in code. Shape:
[references/code-spec-shape.md](references/code-spec-shape.md).

Trailing `## 附录` / `## Appendix` sections are cut from the injected body and
replaced by a one-line pointer, so provenance can stay without costing readers
on every injection (see [references/code-spec-shape.md](references/code-spec-shape.md)).

## Process

1. **Name what you learned** — the fact, what it prevents, where it belongs.
2. **Classify it** — design decision / convention / pattern / forbidden pattern /
   common mistake / gotcha.
3. **Search before you write.** A second description is a duplicate or a
   conflict; decide which before writing.
   - Pull out the identifying tokens (command, flag, env key, path, function,
     and the `{#slug}` you intend) and search synonym spellings you plan to
     forbid; a spelling absent everywhere is a word you invented.
   - `rg -n '<token>' .specrune/spec/` — live contracts.
   - `specrune session log --grep '<token>'` — prior decisions.
   - `specrune mem search '<token>'` — the conversation behind a decision.
   - Start with `session log` (committed markdown, cheap, deterministic);
     escalate to `mem` only for reasoning. Say where you looked.
   - Classify hits: same subject and rules → extend the block or add a `req:`
     pointer; same subject, different rules → **conflict**: pick the authority,
     turn the loser into a `req:` pointer or mark it deprecated, write the
     supersedes line; same word, different subject → proceed.
   - This is targeted, not an audit; for overall coherence run
     `specrune-spec-health` first. Pure recall stops once the sources answer —
     table, command shapes and stop rules in
     [references/recall.md](references/recall.md). Skip the search when the
     context is already in this turn, `prd.md`, recent `git log`, or open files,
     or when a sub-agent's dispatch prompt already carries the curated manifests.
   - **Before adding a block, check for a retired block on the subject.** Extend
     the live block, or replace the retired block body with a pointer and put
     the new content in the live one — never open a third block.
4. **Read the target file first** — structure, duplicates, right section.
5. **Write it concrete** — a real example, the `file` path it governs (never a
   symbol name or line number — see language guides), the why, and the cost of
   crossing the rule. One concept per section. Replace an existing block: write
   `取代：req:<file>#<slug>` (comma-separate several; cross-layer
   `req:<layer>/<file>#<slug>`) and turn the old block into a `req:` pointer or
   add `> 已被 req:<file>#<slug> 取代（<date>）；正文保留为历史。` The `req:`
   tokens are what the gate checks; the layer's `index.md` holds the form.
6. **Update the index** if you added a section.

When citing code, read the language guide — [references/go.md](references/go.md)
for Go, [references/typescript.md](references/typescript.md) for TypeScript and
JavaScript; each covers reference shapes that stay checkable.

## Appendix boundary

History a reader may need — provenance, long argument, incident quotes — goes
under a trailing `## 附录` (or `## Appendix`) heading. Injection cuts that
section off and leaves one line pointing at `read <path>:<start>-<end>`, so the
body stays the contract and history costs nothing until asked for.

The heading must be the file's last section: anything after another `#` / `##`
heading makes it mid-file, and the whole file is injected with an
`appendix-not-trailing` warning. The heading is `## 附录` or `## Appendix`
(case-insensitive, optional `{#anchor}` suffix or `：`/`:` subtitle); `###`
subheadings inside are part of it; headings in fenced blocks are examples.

The contract stays in the body: a `spec:req` block or assertion fence in the
appendix is still checked by `specs --check` but never injected — silently
ineffective. Put content there deliberately, not by default.

## Where it goes

Implemented feature → relevant spec file; design decision → design-decisions
section; bug fix → common-mistakes; reusable pattern → patterns; gotcha → a
warning callout; team convention → quality guidelines; thinking trigger → a
`guides/` checklist; domain term → a `{#term-<word>}` block in the owning file,
listing spellings to avoid. "How to write the code" belongs in a spec layer;
"what to consider before writing" in `guides/`, pointing at specs and never
duplicating them. Spec frontmatter (scope/globs/tags) is display only; injection
is chosen by hand via `implement.jsonl` / `check.jsonl`.
[references/targets.md](references/targets.md) holds the full routing table.

## Out of scope

One-off implementation details and typo-level changes are noise; project-wide
rules found in one task's history should be promoted here; **decision process**
stays in the session record or `design.md` with at most a pointer; **unfixed
findings** become their own task or `task.json` `notes`; **self-reports of
absence** ("not yet reviewed", "to be filled") are not contracts — say what you
verified instead.
