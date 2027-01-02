# Writing High-Signal Spec Files

A spec file earns its place by changing how someone writes or reviews code.

## What belongs

- **Rules with a concrete target** — real files and paths, never copied
  signatures or symbols. "Handle errors like `store/pg.go` does" is a spec;
  "handle errors well" is not.
- **Invariants call sites assume** — ordering, locking, encoding, lifecycle.
- **Local conventions** — idioms appearing 3+ times.
- **Anti-patterns seen here** — tried and rejected, with reason.

## What does not

- Restating the language, framework or a linked official doc.
- Orientation prose ("this module is important because…").
- Implementation plans — those belong in `implement.md`.
- Rules with no evidence: every rule answers "which file does this come from?"
- Decision process, rejected options and unfixed findings live in `design.md`,
  the session record or a follow-up task.
- Self-reports of absence ("to be filled"): state what you verified, not
  uncertainty.

## Structure

1. **One-line scope** — what this file covers and does not.
2. **Rules as short imperatives**, grouped by concern, most-bitten first.
3. **Examples beside the rule** — a 3–10 line excerpt beats a paragraph; show
   the wrong shape when plausible.
4. **Pointers, not copies** — link the canonical file.

## Consistency pass

- Every `index.md` lists exactly the files that exist.
- Cross-references resolve.
- Placement matches where the rule is enforced; cross-package rules live in
  `guides/`.
