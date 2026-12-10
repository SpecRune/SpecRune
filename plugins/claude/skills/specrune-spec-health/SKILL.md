---
name: specrune-spec-health
description: On-demand semantic health review of .specrune/spec — contradictions, stale assertions, unpaged concepts, term drift, missing cross-refs, data gaps. Use for 规范体检/规范健康度检查/术语漂移检查, before a rewrite, or periodically. NOT a CI gate. Also audits agent-facing prose a test or linter could hold — agent 文本审核, 散文换测试.
---

# specrune-spec-health

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

An on-demand read of the spec tree for semantic problems the mechanical gate
(`specrune specs --check`) cannot see. The gate proves references point at
things that exist; this looks for things that exist but are wrong,
contradictory or missing.

On request the same read widens into a prose audit of everything agents read,
through `references/prose-audit.md`.

Not a CI gate: semantic judgement has false positives by construction. The
output is a per-item, human-auditable report; it never changes an exit code.

## What to look for

| Signal | Shape |
|---|---|
| Contradiction | the same contract stated two ways in two places (numbers, defaults, ordering, wording) |
| Stale assertion | a paragraph asserting X while a later block supersedes X, with no stale marker |
| Missing page | a concept referenced repeatedly but owned by no section |
| Term drift | one concept under two names across packages or specs, or one name standing for two entities across a seam |
| Missing cross-reference | two contracts that depend on each other and neither links the other |
| Data gap | a claim settleable by reading code, a file or the web, left as prose |
| Unguarded rule | prose a test or linter could hold — a rule stated only as a sentence, with nothing going red when it is broken |
| Orphan | already covered by `index-orphan` in `specs --check` — point at the gate, do not re-report |

## Process

1. **Scope it** — the layer or topic the user names. Read
   `.specrune/spec/<layer>/index.md` for the file inventory.
2. **Read whole files, not grep hits** — contradictions live between files.
3. **Open the code behind every `file:line` you doubt** — an anchor is a claim;
   inherited anchors are stale until re-checked.
4. **Report per item**: what is wrong, the locations (`file:line` or `req:`
   anchors), why it matters, and a suggested resolution — without applying it.
5. **Separate observation from claim** — "X and Y disagree" is an observation;
   "Y is correct" is a claim, say how you verified it.
6. **Audit agent-facing prose through the reference** — to cut or review spec
   pages, project-owned skills, their references or root rule files, follow
   `references/prose-audit.md`.
7. **Check the vocabulary last** — run `specrune specs --terms` and, for each
   `Avoid` line, go find where the forbidden spelling is still used. The listing
   is a projection of the live blocks: it audits the entries that exist, it does
   not discover a synonym nobody wrote down, so an empty result means "nothing
   was recorded", not "nothing drifted". A term defined in one package but
   spelled differently in the next is a contradiction the mechanical gate cannot
   see; so is one word standing for two entities across a seam. Reusing a word in
   an unrelated topic is not drift: the write-time table lets it pass.

## Rules

- Never edit specs as a side effect; findings feed a normal
  `specrune-update-spec` pass.
- "No contradictions found in <scope>" is a valid result. Do not invent
  findings.
- No mechanical replacement — a contradiction is a semantic judgement.
- Read the surrounding section first: many "contradictions" are intentional
  de-duplication or version notes.
