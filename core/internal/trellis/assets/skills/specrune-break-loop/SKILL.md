---
name: specrune-break-loop
description: Deep post-mortem of a just-fixed bug so the class of bug stops recurring. Use after fixing a stubborn bug, when the same bug came back, or when asked to analyze why earlier fixes kept failing.
---

# specrune-break-loop

Run this when a debug session is over. The value of debugging is not in
fixing this bug — it is in making this class of bug never happen again.
Thirty minutes of analysis saves thirty hours of future debugging.

## 1. Root cause category

| Category | Characteristics | Example |
|----------|-----------------|---------|
| **A. Missing Spec** | nobody documented how to do it right | new feature with no checklist |
| **B. Cross-Layer Contract** | interface between layers was ambiguous | API returned a different format than the caller assumed |
| **C. Change Propagation Failure** | changed one place, missed another | function signature changed, one call site survived |
| **D. Test Coverage Gap** | unit passes, integration fails | component works alone, breaks when combined |
| **E. Implicit Assumption** | code relied on an undocumented invariant | timestamp seconds vs milliseconds |

## 2. Why earlier fixes failed (if applicable)

First check whether this was hit before: `specrune session log --grep
"<symptom>"` — load `specrune-session-insight` if you need the reasoning
behind those older entries. A repeat is the strongest available evidence for
which category below actually applies.

- **Surface Fix** — treated the symptom, not the root cause
- **Incomplete Scope** — found the cause, didn't cover all cases
- **Tool Limitation** — grep missed it, type checker wasn't strict enough
- **Wrong Mental Model** — kept looking in the same layer, never went cross-layer

## 3. Prevention mechanisms

Prefer stronger mechanisms over weaker ones: documentation → code review
checklist → runtime detection → test coverage → compile-time enforcement →
architecture that makes the error structurally impossible. For each, name the
concrete action and its status (TODO / DONE) — "add more tests" is not an
action.

## 4. Systematic expansion

- **Similar issues**: where else might this problem exist?
- **Design flaw**: is there a fundamental architecture problem behind it?
- **Process flaw**: is there a development-process improvement?
- **Knowledge gap**: is the team missing an understanding this exposed?

## 5. Knowledge capture — the actual deliverable

- [ ] update the relevant `.specrune/spec/` docs (load `specrune-update-spec`)
- [ ] add the regression test that would have caught this
- [ ] file an issue or follow-up task if the root fix exceeds this task's scope
- [ ] update a check guideline if the check agent should have caught it

## Output format

```markdown
## Bug Analysis: <short description>

### 1. Root Cause Category
- **Category**: [A/B/C/D/E] — name
- **Specific cause**: concrete description with file:line anchors

### 2. Why Fixes Failed
1. [first attempt]: [why it failed]

### 3. Prevention Mechanisms
| Priority | Mechanism | Specific Action | Status |
|----------|-----------|-----------------|--------|

### 4. Systematic Expansion
- Similar issues: [...]
- Design / process improvements: [...]

### 5. Knowledge Capture
- [ ] [documents to update / tests to add / issues to file]
```

## After the analysis

Do the knowledge capture immediately — actually edit the spec files, don't
leave TODOs in chat. An analysis that stays in chat is worth nothing; the
updated spec is the output.
