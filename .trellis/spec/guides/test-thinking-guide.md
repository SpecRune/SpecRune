# Test Thinking Guide

> A test that cannot fail is worse than no test: it costs runtime, fakes
> coverage, and teaches the next reader a contract that does not exist.

The question is never "do we have tests" but "what does each test prove".
These checks take seconds to apply and catch the most common way test suites
rot into theater.

---

## When to Use This Guide

- [ ] You are writing a new test.
- [ ] You are fixing a bug (the reproduction test comes first).
- [ ] A test just passed and you are about to trust it.
- [ ] You are reviewing a diff that adds tests.
- [ ] You are renaming, moving, or refactoring something tested.

---

## 1. The Deletion Test

Delete the feature the test claims to cover. If the test still passes, it was
never testing that feature — it was testing the language.

The same probe works narrower: delete the assertion, break the implementation
on purpose, invert a condition. A meaningful test notices; a hollow one keeps
its green.

---

## 2. Test Behaviour, Not Implementation

A refactor — same behaviour, different internals — must not require test
changes. If it does, the tests are pinned to implementation: they break on
every internal adjustment, so people start editing tests to make them pass,
and the suite stops meaning anything.

Assert on the observable surface: return values, state changes, files
written, exit codes. Not on call counts, private fields, or internal order —
unless the order *is* the behaviour.

---

## 3. Watch It Fail

A new test has not earned its green until you have seen it red. Run it
against the not-yet-implemented feature or the unfixed bug, watch it fail for
the reason you expect, then make it pass.

A test that was green from birth is proving something — you just don't know
what.

---

## 4. The Five Values

For any input domain, the interesting cases are:

1. **Empty** — no items, empty string, zero-length.
2. **One** — exactly a single item.
3. **Many** — several, enough that loops actually loop.
4. **The boundary** — the limit itself, one below, one above.
5. **The invalid** — wrong type, out of range, malformed.

Most off-by-one errors and nil dereferences live at the boundary. Most silent
corruption lives in the invalid case that was never checked.

---

## 5. One Test, One Conclusion, Named

The test name states the expected behaviour; the failure message locates it.

```go
// Wrong: name says nothing, asserts nothing. It proves the code compiles
// and a map exists — nothing more.
func TestRegistry(t *testing.T) {
    r := NewRegistry()
    r.Register("a", value)
}

// Correct: the name is the conclusion; the failure points at it.
func TestRegister_MakesEntryRetrievable(t *testing.T) {
    r := NewRegistry()
    r.Register("a", value)

    got, ok := r.Lookup("a")
    if !ok || got != value {
        t.Fatalf("Lookup after Register(a) = (%v, %v); want (%v, true)",
            got, ok, value)
    }
}
```

---

## How This Connects

- Non-trivial logic owes **one runnable check** even outside the test suite —
  see the [Karpathy-Ponytail guide](./karpathy-ponytail-thinking-guide.md).
- Bug fixes owe a **reproduction test first**; the repository's test
  discipline (spawn gates, registry cleanup, suite baseline) lives in
  `../backend/quality-guidelines.md`.

---

## Checklist

- [ ] Each new test has been seen to fail
- [ ] Survives the deletion test — feature gone, test red
- [ ] Refactoring internals would not touch it
- [ ] Boundaries and invalid inputs covered, not just the happy middle
- [ ] Name states the conclusion; failure message locates it
- [ ] No comment claims something is untestable that you did not try
- [ ] For visual/terminal code: something asserts what the **user sees**
