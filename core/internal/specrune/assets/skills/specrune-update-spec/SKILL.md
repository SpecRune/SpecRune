---
name: specrune-update-spec
description: Capture a learned contract, convention or gotcha into .specrune/spec/. Use after a task, bug fix, or when future sessions must know it. Recall "how did we solve X last time", "have we discussed this before", 上次怎么解的, 之前讨论过吗.
---

# specrune-update-spec

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

Promote what you learned — from debugging, implementing or discussion — into
the project's specs. Do it when the insight is fresh; the workflow's scheduled
spec-update step is only a checkpoint for what was already learned.

Controlled promotion may automatically write only a structured decision summary
that is cross-task, long-lived, verifiable, currently valid, and has an
unambiguous target, conflict result, and supersedes relation. Otherwise prompt
instead. Never scan or extract a whole design, write session/mem, or revisit an
archived task; a failed write must not block finish/archive.

## Controlled promotion procedure

When called from finish, process each structured summary independently. A review
round only records `Promote:` candidates in `review.md`; it does not write.

1. Read the target spec and run `rg -n '<decision token>' .specrune/spec/`, then
   run `specrune session log --grep '<decision token>'` before writing.
2. Check the four gates: cross-task, long-lived, verifiable, and currently valid.
   If any gate, target, conflict result, or supersedes relation is unclear, stop
   and prompt; do not write.
3. If safe, write the smallest contract patch through this existing update-spec
   flow only. Preserve the source task and add `取代：req:<file>#<slug>` when
   replacing a contract; update the old block to a pointer when required.
4. Never copy or filter the whole design, create ADR/decisions, write
   session/mem, or revisit archived tasks. A failed write is reported and does
   not block finish/archive.

## What a spec may say

A spec states the part a reader cannot recover from the source: the constraint,
when it applies, and what breaks when it is crossed. Read the code first — if
the source already answers the question, a block restating it is a copy, and a
copy is what rots.

Write the rule and the path. Do not write signatures, field lists, env key
inventories, error-code tables, counts, or symbol names: those are source facts
with no gate behind them. A path reference is checked on every run; a
transcription is checked by nobody.

**A rule a check can decide is not spec prose.** Before writing a rule, ask
whether a test, a linter or the type system could decide it. If one could, land
the check first and watch it go red on a deliberate violation — a check that has
never failed proves nothing. The block then keeps only what the check cannot
carry: why the rule exists, when to relax it, and one line pointing at the
check by path or command. A sentence that restates what a check already decides
is the next stale assertion.

A block is worth writing when the change leaves a rule that outlives it — a new
or changed command or API promise, a cross-layer request/response contract, a
schema or migration rule, or infra wiring whose constraint is invisible in the
code. The required shape is in
[references/code-spec-shape.md](references/code-spec-shape.md).

Appendix sections (`## 附录` / `## Appendix`, last section only) are cut out of
the injected body and replaced by a one-line pointer, so background and provenance
can stay in the file without costing every reader on every injection — see
[references/code-spec-shape.md](references/code-spec-shape.md).

## Process

1. **Name what you learned** — the fact, what it prevents, where it belongs.
2. **Classify it** — design decision / convention / pattern / forbidden
   pattern / common mistake / gotcha.
3. **Search before you write.** A second description is a duplicate or a
   conflict; decide which before writing.
   - Pull out the identifying tokens: command / flag / env key / path /
     function name, and the `{#slug}` you intend to use. When the block is a
     term, add the synonyms you are about to forbid and search for each one — a
     spelling that appears nowhere in this repository is a word you invented to
     fill the line.
   - `rg -n '<token>' .specrune/spec/` — contracts in force now.
   - `specrune session log --grep '<token>'` — how it was decided before.
   - `specrune mem search '<token>'` — the original conversation behind a
     decision.
   - Start with `session log` (committed markdown, cheap, deterministic);
     escalate to `mem` only for reasoning. Say where you looked; a silent
     "I searched" is indistinguishable from not searching.
   - Classify every hit: same subject and rules → extend the block or add a
     `req:` pointer, do not duplicate; same subject, different rules →
     **conflict**, pick the authority, turn the loser into a `req:` pointer or
     mark it deprecated, write the supersedes line; same word, different
     subject → not a conflict, proceed.
   - This is targeted, not an audit. For "is the spec still coherent overall",
     run `specrune-spec-health` first.
   - Pure recall stops once the sources answer; the two-sources table, command
     shapes and stop rules are in [references/recall.md](references/recall.md).
     Skip the search when the context is already in this turn, `prd.md`, recent
     `git log`, or open files — or when you are a sub-agent whose dispatch
     prompt already carries the curated manifests.
   **Before adding a block, check whether the subject already has a retired
   block.** If it does, extend the live block, or replace the retired block's
   body with a pointer and put the new content in the live one — do not open a
   third block beside them. Two blocks on one subject is how a spec starts
   contradicting itself; `anchor-duplicate` and `retired-budget` catch it after
   the fact, but a gate firing is more expensive than checking here.
4. **Read the target file first** — structure, duplicates, the right section.
5. **Write it concrete** — a real example, the `file` path it governs (never a
   symbol name, never a line number — see the language guides below), the why,
   and the cost of crossing the rule. One concept per section. Replacing an
   existing block: write `取代：req:<file>#<slug>` (comma-separate several;
   cross-layer `req:<layer>/<file>#<slug>`) and turn the old block into a
   `req:` pointer or add
   `> 已被 req:<file>#<slug> 取代（<date>）；正文保留为历史。` The label is for
   readers; the `req:` tokens are what the gate checks. The layer's `index.md`
   holds the authoritative form.
6. **Update the index** if you added a section.

When writing references into a spec, read the language guide for the code you
are citing — [references/go.md](references/go.md) for Go, or
[references/typescript.md](references/typescript.md) for TypeScript and
JavaScript. Each covers which reference shapes stay checkable and which rot.

## Appendix boundary

History that a reader may one day need — where a rule came from, the long
argument behind it, quotes from an incident — goes under a trailing `## 附录`
(or `## Appendix`) heading. Injection cuts that section off and leaves one line
pointing at `read <path>:<start>-<end>`, so the body stays the contract and the
history costs nothing until someone asks for it.

The heading must be the file's last section: anything after another `#` / `##`
heading means the appendix is mid-file, and then the whole file is injected
unchanged with an `appendix-not-trailing` warning. Cutting there would throw
away the contract that follows it, and a missing contract is worse than a long
file. The heading is `## 附录` or `## Appendix` (case-insensitive, optional
`{#anchor}` suffix or `：`/`:` subtitle), and `###` subheadings inside the section
are part of it. Headings inside a fenced block are examples, not the appendix.

The contract stays in the body: a `spec:req` block or an assertion fence parked
in the appendix is still checked by `specs --check` (it reads the whole file)
but never injected — legal, and silently ineffective.

Put it in deliberately, not by default: an appendix is a place to park what you
are unwilling to delete, not a license to keep it in the body.

## Where it goes

Implemented feature → the relevant spec file; design decision → the spec's
design-decisions section; subtle bug fix → common-mistakes; reusable pattern →
patterns; gotcha → a warning callout; team convention → quality guidelines;
thinking trigger → a `guides/` checklist; domain term → a `{#term-<word>}` block
in the file that owns the concept, listing the spellings to avoid. "How to write the code" belongs in a
spec layer; "what to consider before writing" belongs in `guides/`, pointing at
specs and never duplicating them. Spec frontmatter (scope/globs/tags) is
display only; injection is chosen by hand via `implement.jsonl` /
`check.jsonl`. [references/targets.md](references/targets.md) holds the full
routing table.

## Out of scope

A spec is read on every injection. One-off implementation details and
typo-level changes are noise; project-wide rules found in one task's history
should be promoted here; **decision process** stays in the session record or
`design.md` with at most a one-line pointer; **unfixed findings** become their
own task or `task.json` `notes`; **self-reports of absence** ("not yet
reviewed", "to be filled") are not contracts — say what you verified instead.
