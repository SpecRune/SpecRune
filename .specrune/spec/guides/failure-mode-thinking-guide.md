# Failure-Mode Thinking Guide

> The happy path writes itself. The failure path is the part you are
> actually paid to think about.

Code that handles success looks complete in review. Most defects that reach
users are not "the feature doesn't work" — they are "the feature fails in a
way nobody planned": an error swallowed, a half-written file, a silent
default standing in for a real value.

---

## When to Use This Guide

- [ ] The change does I/O — files, network, sockets, processes.
- [ ] The change parses or validates input from another process or a human.
- [ ] The change runs several steps where step 4 can fail after step 2
      already took effect.
- [ ] You are about to write `_ =` in front of an error.
- [ ] You are choosing a default value or a fallback.
- [ ] You are adding a timeout, a retry, or a degraded mode.

---

## 1. Ask Three Questions at Every Call That Can Fail

1. **What does the caller see?** An error? A zero value? A partial result
   that looks complete?
2. **What state is the data in?** Untouched, half-written, or committed?
3. **Who finds out?** Returned, logged, or swallowed?

If you cannot answer all three, you have not written the call yet — you have
written the success case and hoped.

---

## 2. Distinguish the Failure Modes You Can Distinguish

One catch-all fallback applies one failure's cure to another's disease.

This repository paid for the generic version: "can't connect → restart the
daemon" treats a *hung* connection as a *dead* one. A hang only needs this
round degraded (the connection stays usable); a restart is for the dead case.
The distinction (`Timeout` vs `EOF`) and the full degradation contract live in
`../backend/error-handling.md` — that file says *how* to write it; this guide
says *when to notice*: if two failures have different names, they probably
need different handling.

---

## 3. Decide the Partial-Failure Policy Explicitly

A batch operation that fails at item 7 has still done items 1–6. Pick one
policy and say it out loud:

| Policy | Requires |
|---|---|
| All-or-nothing | A transaction or a staging directory |
| Resume later | Idempotent, re-runnable steps with a marker |
| Continue and report | Per-item results, failures surfaced at the end |

There is no universally correct policy — but "never thought about it" is the
wrong one, and it is the default.

---

## 4. Silence Is the Worst Failure

An ignored error, a zero-value fallback, a failure converted to a default and
carried on with — all make "absent" and "broken" indistinguishable to the
caller. The wrong result then looks like a valid one, which is the most
expensive kind of bug to find.

The rule: every error is either **propagated** or **deliberately converted**
(degraded, retried, defaulted) — and a conversion always leaves a trace (a
log line, a status field, a comment naming the reason). Degradation is
allowed; silent degradation is not.

```go
// Wrong: "empty" and "unreadable" are now the same thing. A config file
// with a typo silently becomes defaults, and nobody ever learns why.
cfg, _ := loadConfig(path)

// Correct: propagate what matters; convert deliberately, with a trace.
cfg, err := loadConfig(path)
if err != nil {
    if errors.Is(err, os.ErrNotExist) {
        log.Debug("no config file, using defaults", "path", path)
        return defaultConfig(), nil
    }
    return Config{}, fmt.Errorf("load config %s: %w", path, err)
}
```

### 4b. An Early Return Drops Output, Not Side Effects

A degraded or early-return branch is not a no-op branch. Everything that
already ran before the `return` **happened for real** — it wrote the file,
flipped the status. Only the lines *after* the return get skipped. So an
early return that skips the output half of a change produces the worst
combination available: the state changed, and nobody was told.

```
degraded branch
  ├─ state flip ......... already written ✓
  ├─ notes append ....... already written ✓
  └─ "record your progress" hint ...... skipped ✗   ← silent wrong path
```

`task start` on a canceled task hit this on 2026-10-05: the degraded branch
(`core/internal/cli/task.go` 的 `App.taskCreate`) returned before the progress hint that
§41 R3 requires. The pickup still happened in full — status flipped to
`in_progress`, notes appended — so the command looked like it worked. What
was lost is the one instruction the user cannot reconstruct: the repo has no
`resume`/`lastStep` field, so silence means restarting from the Phase
entrypoint with no error anywhere.

The fix is structural, not a warning: the hint moved into
`printReviveHint` (`core/internal/cli/task.go` 的 `App.taskStart`) which **both** the degraded and the normal
path call, so a future branch cannot forget it. When a branch is a degradation
rather than an abort, ask which outputs are load-bearing and route them
through a shared helper instead of duplicating the tail.

---

## 5. Validate Once, at the Trust Boundary

Data entering the system from an untrusted source — user input, a file, the
network, another process — gets validated once, at the first point of entry.
Layers after that point may trust it.

Validation scattered across every consumer equals no validation: there is
always one consumer you forgot, and nobody can say which checks already
happened.

---

## Checklist

- [ ] Every fallible call: caller's view, data state, and witness all decided
- [ ] Distinct failure modes get distinct handling, not one catch-all
- [ ] Partial-failure policy named (atomic / resumable / continue-and-report)
- [ ] No swallowed errors; every conversion leaves a trace
- [ ] On an early-return / degraded branch: did anything already commit to
      disk, and are the outputs that explain it still emitted on that branch?
- [ ] Untrusted input validated once at the boundary
