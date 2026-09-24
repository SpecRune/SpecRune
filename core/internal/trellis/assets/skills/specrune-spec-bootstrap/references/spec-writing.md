# Writing High-Signal Spec Files

A spec file earns its place by changing how someone writes or reviews code.
Anything else is documentation noise that decays faster than the code it
describes.

## What belongs in a spec

- **Rules with a concrete target** — point at real files, real symbols, real
  paths. "Handle errors like `store/pg.go` does" is a spec; "handle errors
  well" is not.
- **Invariants call sites assume** — ordering, locking, encoding, lifecycle
  state. These fail far from their cause, so writing them down is the highest
  leverage.
- **Local conventions** — the validation sequence, the config-loading idiom,
  the test-setup shape that appears 3+ times. Codify what the code already
  does consistently.
- **Anti-patterns seen in this repo** — approaches that were tried and
  rejected here, with the reason. Generic anti-pattern lists belong elsewhere.

## What does not

- Restating what the language, framework, or a linked official doc already
  says.
- Praise and orientation prose ("this module is important because…").
- Implementation plans — that's `implement.md`'s job, not the spec's.
- Rules you cannot point at evidence for. If asked "which file does this
  come from?", every rule should have an answer.

## Structure

1. **One-line scope** — what this file covers and what it explicitly does not.
2. **Rules as short imperative statements**, grouped by concern. Lead with
   the ones that bite most often.
3. **Examples adjacent to the rule** — a 3–10 line excerpt of the right
   pattern beats a paragraph. Show the wrong shape too when the mistake is
   plausible.
4. **Pointers, not copies** — link to the canonical file; don't duplicate its
   content into the spec where it will drift.

## Consistency pass

- Every `index.md` lists exactly the files that exist; no orphan indexes, no
  unlisted files.
- No template placeholders, empty headings, or "TODO: fill this in" survive.
- Cross-references between spec files resolve.
- Package/layer placement matches where the rule is actually enforced: rules
  about one package live under that package; rules that span packages live in
  `guides/`.
