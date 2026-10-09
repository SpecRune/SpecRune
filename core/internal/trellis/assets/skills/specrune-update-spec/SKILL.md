---
name: specrune-update-spec
description: Capture a learned contract, convention or gotcha into .specrune/spec/. Use after finishing a task, fixing a bug, or whenever a decision or pattern emerges that future sessions must know.
---

# specrune-update-spec

When you learn something valuable — from debugging, implementing, or
discussion — promote it into the project's specs.

**Timing**: after completing a task, fixing a bug, or discovering a new
pattern. Phase 3 step 3.3 is the scheduled checkpoint; don't wait for it if
the insight is fresh.

## Code-spec first rule

"Spec" here means **code-spec**: executable contracts, not principle prose —
concrete signatures, payload fields, env keys, boundary behavior, and
testable validation/error behavior.

Code-spec depth is **mandatory** when the change involves any of:

- a new/changed command or API signature
- a cross-layer request/response contract
- a database schema or migration
- infra integration (storage, queue, cache, secrets, env wiring)

For triggered work the update carries all of: scope/trigger, signatures,
contracts, validation & error matrix, good/base/bad cases, required tests with
assertion points, and at least one wrong-vs-correct pair.

## When to update

| Trigger | Target |
|---------|--------|
| implemented a feature | relevant spec file |
| made a design decision (X over Y) | relevant spec, design-decisions section |
| fixed a subtle bug | relevant spec, common-mistakes section |
| discovered a reusable pattern | relevant spec, patterns section |
| hit a gotcha ("X must happen before Y") | relevant spec, warning callout |
| established a team convention | quality guidelines |
| a "don't forget to check X" thinking trigger | `.specrune/spec/guides/` checklist |

Every feature implementation contains decisions future sessions need — this is
not just for problems.

## Spec structure: code-spec vs guide

```
.specrune/spec/
├── <package>/<layer>/     # how to implement safely here
│   ├── index.md           # overview + pointers
│   └── *.md               # topic guidelines
└── guides/                # what to think about before implementing
    ├── index.md
    └── *.md
```

Decision rule:

- "this is **how to write** the code" → a spec layer file
- "this is **what to consider** before writing" → `guides/`

Guides are short checklists that point at specs; they never duplicate the
detailed rules. Note that spec files' frontmatter (scope/globs/tags) is
parsed for display only — selection of what gets injected stays manual via
`implement.jsonl` / `check.jsonl`.

## Process

1. **Name what you learned**: the fact, why it matters (what it prevents),
   and where it belongs.
2. **Classify it**: design decision / convention / pattern / forbidden
   pattern / common mistake / gotcha.
3. **Read the target file first** — understand its structure, avoid
   duplicates, find the right section.
4. **Write it concrete**: real example, file:line anchor where possible, the
   why, and the contract if the mandatory trigger applies. One concept per
   section; keep it short.
5. **Update the index** if you added a section.

Templates for the mandatory shape:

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

## Quality checklist

- [ ] specific and actionable, not abstract advice
- [ ] includes a real code example
- [ ] explains WHY, not just WHAT
- [ ] mandatory cases carry signatures / contracts / validation / tests
- [ ] in the right file, no duplication of existing content

## Out of scope

- Purely one-off implementation details → skip.
- Typo-level changes → skip; noise in the specs hides the real updates.
- Project-wide rules discovered in one task's history → promote here (mine
  the evidence with `specrune mem` first).
