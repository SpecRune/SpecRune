---
name: specrune-update-spec
description: Capture a learned contract, convention or gotcha into .specrune/spec/. Use after finishing a task, fixing a bug, or whenever a decision or pattern emerges that future sessions must know.
---

# specrune-update-spec

Promote what you learned — from debugging, implementing or discussion — into
the project's specs. Do it when the insight is fresh; Phase 3 step 3.3 is only
the scheduled checkpoint.

## Code-spec first rule

"Spec" means **code-spec**: executable contracts, not principle prose —
signatures, payload fields, env keys, boundary behavior, testable error
behavior.

Code-spec depth is **mandatory** when the change involves:

- a new/changed command or API signature
- a cross-layer request/response contract
- a database schema or migration
- infra integration (storage, queue, cache, secrets, env wiring)

A triggered update carries: scope/trigger, signatures, contracts, validation &
error matrix, good/base/bad cases, required tests with assertion points, and one
wrong-vs-correct pair.

## Where it goes

| Learned | Target |
|---------|--------|
| implemented a feature | relevant spec file |
| design decision (X over Y) | spec, design-decisions section |
| subtle bug fix | spec, common-mistakes section |
| reusable pattern | spec, patterns section |
| gotcha ("X must happen before Y") | spec, warning callout |
| team convention | quality guidelines |
| thinking trigger ("don't forget X") | `.specrune/spec/guides/` checklist |

- "How to **write** the code" → a spec layer file.
- "What to **consider** before writing" → `guides/`, as a short checklist that
  points at specs and never duplicates them.

Spec frontmatter (scope/globs/tags) is for display only; what gets injected is
chosen by hand via `implement.jsonl` / `check.jsonl`.
## Process

1. **Name what you learned** — the fact, what it prevents, where it belongs.
2. **Classify it** — design decision / convention / pattern / forbidden pattern
   / common mistake / gotcha.
3. **Search before you write.** A second description is a duplicate or a
   conflict; decide which before writing.
   - Pull out the identifying tokens: command / flag / env key / path /
     function name, and the `{#slug}` you intend to use.
   - `rg -n '<token>' .specrune/spec/` — contracts in force now.
   - `specrune session log --grep '<token>'` — how it was decided before.
   - Classify every hit:

     | Hit | Action |
     |-----|--------|
     | same subject, same rules | do not duplicate — extend the block or add a `req:` pointer |
     | same subject, different rules | **conflict** — pick the authority, turn the loser into a `req:` pointer or mark it deprecated, write the supersedes line |
     | same word, different subject | not a conflict, proceed |

   - Say where you looked; a silent "I searched" is indistinguishable from not
     searching.
   - This is targeted, not an audit. For "is the spec still coherent overall",
     run `specrune-spec-health` first and treat its findings as input.
4. **Read the target file first** — structure, duplicates, the right section.
5. **Write it concrete** — a real example, a `file:line` anchor where possible,
   the why, and the contract when the mandatory trigger applies. One concept per
   section. Replacing an existing block: write `取代：req:<file>#<slug>`
   (comma-separate several; cross-layer `req:<layer>/<file>#<slug>`) and turn
   the old block into a `req:` pointer or add
   `> 已被 req:<file>#<slug> 取代（<date>）；正文保留为历史。` The label is for
   readers; the `req:` tokens are what the gate checks. The layer's `index.md`
   holds the authoritative form.
6. **Update the index** if you added a section.

Mandatory shape:

```markdown
## Scenario: <name>
1. Scope / Trigger — why this needs code-spec depth
2. Signatures — command/API/DB
3. Contracts — request/response/env keys
4. Validation & Error Matrix — condition → error
5. Good / Base / Bad cases
6. Tests Required — with assertion points
7. Wrong vs Correct — one pair
```

## Out of scope

- One-off implementation details and typo-level changes — noise hides the real
  updates.
- Project-wide rules found in one task's history → promote them here (mine the
  evidence with `specrune mem` first).
