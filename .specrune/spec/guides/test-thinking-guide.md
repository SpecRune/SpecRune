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

### 3a. When It Stays Green

Break the implementation on purpose and the test *still* passes. Four causes, four
different responses. Check them in order — the first three are mechanical, the last is
the one you are tempted to assume.

1. **The mutation never took effect.** Does it still build, and is the line you broke
   the line you meant to break? A change that orphans an import does not fail a test —
   it fails to compile, and a build error read as "the test stayed green" ends the
   investigation before it starts. Never diagnose a test from a run that produced no
   test result.
2. **The scenario cannot be expressed here.** The behaviour may be unreachable on the
   platform you are standing on. `filepath.EvalSymlinks` does not resolve a Windows
   directory junction, so a test mixing a linked root with a resolved target passes
   vacuously: both sides stay unresolved, nothing is exercised. This one needs a
   probe to establish — ask what the platform actually produced, not what you assumed
   it did. The precondition-expressibility rule and how to write a defensible skip
   live in [`../backend/testing-guidelines.md`](../backend/testing-guidelines.md); a test that skips
   for a stated reason is honest, one that passes for an unstated reason is not.
3. **The mutation and the old implementation are accidentally equivalent on this input.**
   The probe did change the code; it just changes nothing *here*. Reverting a refactor
   to the old version often leaves the same verdict, because the old version is wrong
   for the same reason yet fails to show it — it truncates `./a b.md` to `./a`, which is
   still "not the broken target", so the verdict never moves. Ask what the probe changed
   on *this* input, not what it changed in the source. If no input can separate the two
   versions, that is the finding: the case that made you refactor is not covered at all.
4. **The assertion is too weak.** Conclude this only after (1)–(3) are ruled out.
   Two tasks, two opposite misdiagnoses of the same symptom: a mutation stayed green
   and got blamed on a weak assertion when the real cause was an unrepresentable
   scenario, and a mutation was written off as "a platform thing" when the real cause
   was that it had never compiled. Same symptom, unrelated root causes, opposite fixes
   — which is exactly why the order matters.

If all four are ruled out and it stays green, the test is vacuous — delete it rather
than keep it as decoration.

### 3b. Did You Enumerate the Family, or One Member?

The four causes above all assume you broke something and the test failed to notice.
This is the opposite: **the change was incomplete, and the tests were correct about
what they asserted.**

When a change touches a family of sibling paths — several validation branches,
several switch cases, several mirrored call sites — fixing *some* of them leaves
every existing test green. The test asserted the member you fixed; the members you
missed were never asserted at all. That green is not weak coverage, it is accurate
coverage of a wrong change.

Enumerate the family explicitly, one row per member, before you judge the suite.
A table-driven case list is the cheapest form:

```go
// Sketch of the shape; the real assertions are inline in
// TestSetMetaUsageBeatsEnvironmentError (internal/cli/task_canceled_test.go).

// Wrong: one row for the whole family. Stays green while two of its three
// members are misplaced — the real 2026-10-05 case, where only the
// missing-reference branch moved ahead of the environment probe and the
// missing-value / key-shape checks stayed behind it.
for _, args := range [][]string{
	{"set-meta"},
} {
	// assert usage error + exit code 2
}

// Correct: every sibling gets its own row, so no member can be missed.
for _, args := range [][]string{
	{"set-meta"},                    // missing reference
	{"set-meta", "some-task"},       // missing key
	{"set-meta", "some-task", "k"},  // missing value
	{"set-meta", "some-task", "k=v"}, // key carries the K=V form
} {
	// assert usage error + exit code 2
}
```

Ask of every fix: **what are the siblings of the line I changed, and does each one
have a case of its own?** If the honest answer is "they are the same shape", write
that in the test's doc comment — so the next reader knows the omission was
deliberate rather than overlooked.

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
  `../backend/testing-guidelines.md`.

---

## Checklist

- [ ] Each new test has been seen to fail
- [ ] Survives the deletion test — feature gone, test red
- [ ] Refactoring internals would not touch it
- [ ] Boundaries and invalid inputs covered, not just the happy middle
- [ ] Name states the conclusion; failure message locates it
- [ ] No comment claims something is untestable that you did not try
- [ ] For visual/terminal code: something asserts what the **user sees**
- [ ] If it skips, the skip states *why* and that reason is a real property of the
      platform — not a stand-in for a scenario the test could have expressed
      ("When It Stays Green" above)
- [ ] If breaking the implementation leaves it green, its four causes were checked
      in order before blaming the assertion — including "the probe changed nothing
      on this input" ("When It Stays Green" above)
- [ ] If the change touched a family of sibling paths, each sibling has its own case —
      one row per member, not one row for the family ("3b" above)
