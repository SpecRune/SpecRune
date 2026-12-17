---
name: specrune-break-loop
description: Deep post-mortem of a fixed bug so its class stops recurring. Use after fixing a stubborn bug, when the same bug came back, or to analyze why earlier fixes failed.
---

# specrune-break-loop

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

Run once the debug session is over. The value is not fixing this bug but making
its class impossible to repeat.

## 1. Root cause category

| Category | Characteristics | Example |
|----------|-----------------|---------|
| **A. Missing Spec** | nobody documented how to do it right | new feature with no checklist |
| **B. Cross-Layer Contract** | ambiguous interface between layers | API format differs from caller's assumption |
| **C. Change Propagation Failure** | changed one place, missed another | signature changed, one call site survived |
| **D. Test Coverage Gap** | unit passes, integration fails | component works alone, breaks combined |
| **E. Implicit Assumption** | undocumented invariant | timestamp seconds vs milliseconds |

## 2. Why earlier fixes failed (if applicable)

Check prior hits: `specrune session log --grep "<symptom>"` (escalate to
`specrune mem` for reasoning; update-spec step 3 has the two-sources table). A
repeat is the strongest evidence for the category.

- **Surface Fix** — treated the symptom, not the root cause
- **Incomplete Scope** — found the cause, missed cases
- **Tool Limitation** — grep missed it, type checker too lax
- **Wrong Mental Model** — stayed in one layer, never crossed layers

## 3. Prevention mechanisms

Prefer stronger over weaker: documentation → review checklist → runtime
detection → test coverage → compile-time enforcement → architecture that makes
the error impossible. Name the concrete action and status (TODO / DONE). "Add
more tests" is not an action.

## 4. Systematic expansion

Where else might this problem exist? Is a design or process flaw behind it? What
understanding did the team lack?

## 5. Knowledge capture — the actual deliverable

- [ ] update relevant `.specrune/spec/` docs (load `specrune-update-spec`)
- [ ] add the regression test that would have caught this
- [ ] file an issue or follow-up task if the root fix exceeds scope
- [ ] update a check guideline if `specrune-check` should have caught it

Analysis that stays in chat is worth nothing; the updated spec is the output.
