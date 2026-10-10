---
name: specrune-spec-health
description: On-demand semantic health review of .specrune/spec/ — find contracts stated inconsistently, stale assertions superseded by later decisions, concepts mentioned but never given a page, missing cross-references, and data gaps. Use when the user asks for a spec health check / audit / 规范体检 / 规范健康度检查, before a large spec rewrite, or as a periodic maintenance pass. NOT a CI gate.
---

# specrune-spec-health

An **on-demand** read of the spec tree for semantic problems that the mechanical
gate (`specrune specs --check`) cannot see. The gate only proves that references
point at things that exist; this skill looks for things that exist but are
wrong, contradictory, or missing.

**Not a CI gate.** Semantic judgement has false positives by construction — a
check that is always red trains everyone to ignore it. This skill produces a
**per-item, human-auditable report**; it never changes an exit code and no
workflow step depends on it.

## What to look for

| Signal | Shape |
|---|---|
| Contradiction | the same contract stated two ways in two places (numbers, defaults, ordering, wording implying different behavior) |
| Stale assertion | a paragraph asserting X while a later contract block / decision supersedes X, with no stale/deprecated marker |
| Missing page | a concept referenced repeatedly across specs but with no owning section |
| Missing cross-reference | two contracts that depend on each other but neither links the other |
| Data gap | a claim that could be settled by reading the code / a file / the web, but is left as prose |
| Orphan | already covered by `index-orphan` in `specs --check` — do not re-report; point at the gate |

## Process

1. **Scope it.** Ask which layer / topic; default to the layer the user names.
   Read `.specrune/spec/<layer>/index.md` first for the file inventory.
2. **Read whole files, not grep hits.** Contradictions live *between* files; a
   single `rg` line cannot show that two sections disagree.
3. **Open the code behind every `file:line` anchor you doubt.** An anchor is a
   claim; assume inherited anchors are stale until re-checked.
4. **Report per item, not per file.** Each finding carries:
   - what contradicts / is stale / is missing,
   - the two (or more) locations, with `file:line` or `req:` anchors,
   - why it matters (what a reader would get wrong),
   - a suggested resolution — but do **not** apply it silently.
5. **Separate observation from claim.** "X and Y disagree" is an observation;
   "Y is the correct one" is a claim — say which you verified and how.

## Rules

- **Never edit specs as a side effect of a health check.** Findings become the
  input to a normal spec update (see `specrune-update-spec`), where the change
  is deliberate and reviewable.
- **Do not invent findings to look busy.** "No contradictions found in
  <scope>" is a valid, useful result.
- **No mechanical replacement.** A contradiction is a semantic judgement; do
  not script it.
- **Read the whole before judging.** A "contradiction" is often an intentional
  de-duplication or a version note; read the surrounding section first.

## When to run

- after a large spec migration / rewrite, before trusting the result;
- when the user asks for a spec audit / 规范体检 / 规范健康度检查;
- periodically, as part of a maintenance pass — not on every change.

`specrune specs --check` remains the only spec check wired into CI.
