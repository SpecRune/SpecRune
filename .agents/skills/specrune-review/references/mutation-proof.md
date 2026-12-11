# Proof that a test catches the bug

> For the fixer of a blocker/major finding that changed runtime behavior. The
> check role only reads the proof (see "What the check does" below). The rule
> itself is in SKILL.md under `Status`.

## Two ways to prove it

Pick one; either becomes the finding's `Proof:` line.

- **Red first** (the test came first): you wrote or adjusted the test before
  the fix and watched it fail for the expected reason. Note the test, the
  assertion and the failing line.
- **Mutation** (the code came first): with the fix in place and the suite
  green, break the fix in the smallest way that re-creates the bug, run the
  narrowest test that should catch it, and watch it go red **on an assertion**.
  A red build does not count — it only proves the code refers to itself. Then
  restore.

A green suite on its own proves nothing: a test can pass with the bug back —
the fixture avoids the broken shape, the assertion never runs, or the change
that was supposed to break it never landed. If the mutation leaves every
relevant test green, the fix is not verified: the finding stays `fixed`, and the
missing or too-weak test becomes a new finding.

Not required: `minor` / `nit`, and fixes with no behavior to break — a rename,
a comment, a help string, an unused parameter, a spec sentence. A fresh round
reads the diff and marks those `verified`. When in doubt whether a fix changes
behavior, prove it: minutes against a reopened round.

## Mutation, step by step

1. Save the reference state: `git diff` and `git diff --cached`, to files or
   hashes.
2. Change only the line(s) the fix touched, in the smallest way that
   re-creates the bug.
3. Run the narrowest test that should catch it. Note the `file:line` you broke,
   the test name and the assertion that went red.
4. Restore exactly what you changed — undo in the editor, `git apply -R` your
   own patch, or `git checkout -p` picking only your hunk. Never
   `git checkout -- .`, `git stash` or `git reset --hard`: the fix itself is
   often an uncommitted working-tree change, and those commands wipe it.
5. If anything fails midway, restore before you continue. Never leave a broken
   tree behind.
6. `git diff` and `git diff --cached` must match the saved reference
   **byte-for-byte**. If they do not, you changed something besides the
   mutation: find it before the next round does.

One mutation can settle several findings that share a fix; give each finding
its own `Proof:` line.

## Who the fixer is

The implement sub-agent under the main session's dispatch, or the main session
itself in inline mode. Whoever applied the fix records the proof right after
the fix record.

## What the check does

The check role never breaks a fix. It reads each `Proof:` line and checks that
the named test exists, that the `file:line` is the fix, and that the suite is
green now; it may re-run the suite, not the mutation. A line that does not
convince reopens the finding, with the reason recorded.

## Ledger lines

Under the finding, right after the fix record — one line per finding that
needed one:

```markdown
- Fix1 fixed: token refresh now reads the stored expiry
  Proof: mutation — broke src/auth/token.go:88, `refresh_expired_token` red on "token != nil"; restored, diff unchanged
- Fix2 fixed: expiry compared in seconds, not milliseconds
  Proof: red first — `refresh_expired_token` failed on "token != nil" before the fix
```

A `Proof:` line without a red test is not evidence.
