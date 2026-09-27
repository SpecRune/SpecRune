# Karpathy-Ponytail Thinking Guide

> The best code is the code never written 鈥?and the smallest diff that fixes
> the real cause.

Distilled from the karpathy-ponytail behavioral guidelines (Andrej Karpathy's
LLM coding observations + Ponytail's laziness ladder). These rules fight the
two most expensive LLM failure modes: building more than was asked for, and
fixing the symptom next to the bug instead of the bug.

---

## 1. Think Before Coding

Don't assume; don't hide confusion; surface tradeoffs.

- State assumptions explicitly. If uncertain, ask before implementing.
- If multiple interpretations of the request exist, present them 鈥?don't pick
  one silently.
- If a simpler approach exists, say so, even when the user asked for the
  complex one.
- If something is unclear, stop and name what is confusing. Coding through
  confusion produces confident garbage.

The ladder below runs *after* understanding, not instead of it: read the task
and the code it touches, trace the real flow end to end, then climb. A small
diff in the wrong place is not lazy 鈥?it is a second bug.

---

## 2. The Simplicity Ladder

Before writing any code, stop at the first rung that holds:

1. Does this need to be built at all? (YAGNI)
2. Does it already exist in this codebase? Reuse it 鈥?don't rewrite it.
3. Does the standard library do this? Use it.
4. Does a native platform feature cover it? Use it.
5. Does an already-installed dependency solve it? Use it.
6. Can this be one line? Make it one line.
7. Only then: write the minimum code that works.

- Never: unrequested abstractions, avoidable new dependencies, boilerplate
  nobody asked for. Deletion over addition, boring over clever, fewest files
  possible.
- When two stdlib approaches are the same size, pick the edge-case-correct
  one 鈥?lazy means less code, not the flimsier algorithm.
- Question oversized requests: "Do you actually need X, or does Y cover it?"

**The `ponytail:` comment.** Mark intentional simplifications with a
`ponytail:` comment. If the shortcut has a known ceiling (a global lock, an
O(n虏) scan, a naive heuristic), the comment names the ceiling and the upgrade
path:

```go
// ponytail: linear scan is fine at the expected <100 entries; switch to a map
// index if the catalog grows past that.
```

**The one runnable check.** Non-trivial logic leaves ONE runnable check behind
鈥?the smallest thing that fails if the logic breaks (an assert-based
self-check or one small test file; no frameworks, no fixtures). Lazy code
without its check is unfinished. Trivial one-liners need none.

---

## 3. Not Lazy About

Lazy is efficient, not careless. Full effort is mandatory for:

- Understanding the problem 鈥?reading it fully, tracing the real flow, before
  picking a rung.
- Input validation at trust boundaries.
- Error handling that prevents data loss.
- Security.
- Anything explicitly requested, however small it looks.

---

## 4. Surgical Changes

Touch only what you must. Clean up only your own mess.

- Don't "improve" adjacent code, comments, or formatting.
- Don't refactor what isn't broken. Match existing style even if you'd do it
  differently.
- Unrelated dead code: mention it, don't delete it.
- Remove imports/variables/functions that *your* change made unused; leave
  pre-existing ones alone.

The test: **every changed line traces directly to the task.**

---

## 5. Bug Fixes Fix the Cause

A bug report names a symptom; the fix must name a cause.

- Grep every caller of the function you touch.
- Fix the shared function once 鈥?one guard there beats one per caller, and
  patching only the path the ticket names leaves a sibling caller still
  broken.

```go
// Wrong: guards only the reported path 鈥?the other three callers stay broken.
if req.Name == "" {
    return ErrMissingName
}

// Correct: one guard in the shared constructor covers every caller.
func NewRecord(name string) (Record, error) {
    if name == "" {
        return Record{}, ErrMissingName
    }
    // ...
}
```

---

## 6. Goal-Driven Execution

Define success criteria, then loop until they hold.

- "Add validation" 鈫?tests for invalid inputs exist and pass.
- "Fix the bug" 鈫?a test that reproduces it exists and passes.
- "Refactor X" 鈫?tests pass before and after.

Weak criteria ("make it work") require constant clarification; strong ones let
you verify independently.

---

## Checklist

- [ ] Assumptions stated; ambiguities resolved before coding
- [ ] Climbed the ladder 鈥?nothing hand-rolled that stdlib/reuse covers
- [ ] Every changed line traces to the task
- [ ] Bug fix lands in the shared function, all callers considered
- [ ] Intentional shortcuts carry a `ponytail:` comment with ceiling + upgrade path
- [ ] Non-trivial logic has one runnable check
