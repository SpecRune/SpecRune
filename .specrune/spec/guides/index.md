# Thinking Guides

> Questions worth asking before writing the code.

---

## Why Thinking Guides

Most defects and most accumulated complexity come from something nobody thought
about, not from something nobody knew how to do. These guides are checklists of
the questions that get skipped under time pressure.

---

## Available Guides

| Guide | Purpose | When to Use |
|-------|---------|-------------|
| [Karpathy-Ponytail Thinking Guide](./karpathy-ponytail-thinking-guide.md) | Smallest change that works: ladder, surgical diffs, root-cause fixes | Before every implementation and every review |
| [Code Reuse Thinking Guide](./code-reuse-thinking-guide.md) | Spot a repeated pattern before it becomes a fifth implementation | When what you are about to write feels familiar |
| [Cross-Layer Thinking Guide](./cross-layer-thinking-guide.md) | Trace data across layer boundaries | When a change touches three or more layers |
| [Failure-Mode Thinking Guide](./failure-mode-thinking-guide.md) | Decide the failure path before the happy path | Any I/O, parsing, batching, fallback, or timeout |
| [Test Thinking Guide](./test-thinking-guide.md) | Know what each test proves | Writing, trusting, or reviewing any test |
| [Subagent Dispatch Thinking Guide](./subagent-dispatch-thinking-guide.md) | Read the run's artifacts before believing an "ended without a report"; the report is the product, the exit status is not | Dispatching a subagent, or about to re-run one that looked failed |
| [CLI Command Inventory](./cli-command-inventory.md) | The `internal/cli` command surface: `App` signature, root dispatch table, `--help` coverage, alias discipline | Adding, renaming, or wiring a CLI command |
| [Codex Dispatch Consistency](./codex-dispatch-consistency.md) | Codex research dispatch: identity resolution, strict validation before `Dispatch`, launch verification | Changing `dispatch`, its flags, or the Codex coordination template |
| [Logging Guidelines](./logging-guidelines.md) | What must be logged (degradations, subprocess lifecycle) and what stays silent (success path, `--json`) | Adding an error path, a fallback, or a debug observation point |
| [Quality Guidelines](./quality-guidelines.md) | Build and release toolchain, lint gates, dependency and jscompat discipline, branch and pre-commit rules | Touching Taskfile, the release matrix, linters, or about to commit |
| [Skill Docs Package](./skill-docs-package.md) | Skill package contract under the Agent Skills spec: frontmatter keys, references, install paths | Creating or editing anything under `core/internal/specrune/assets/skills/` |

---

## Quick Reference: Thinking Triggers

### Simplicity & Discipline

- [ ] Are you about to build something that was never asked for?
- [ ] Does an existing helper, the stdlib, or an installed dependency already do this?
- [ ] Does every changed line trace to the task?
- [ ] Does the bug fix land in the shared function, or only in the path the report named?
- [ ] Does the non-trivial logic have one runnable check?

→ Read the [Karpathy-Ponytail Thinking Guide](./karpathy-ponytail-thinking-guide.md)

### Code Reuse

- [ ] Does something like this already exist? (Search before writing.)
- [ ] Is this the second or third place the same rule appears?
- [ ] Are you adding a field that has to be added in several places?
- [ ] Are you changing a constant or a config default?
- [ ] Are you creating a new helper? ← Search first.

→ Read the [Code Reuse Thinking Guide](./code-reuse-thinking-guide.md)

### Cross-Layer

- [ ] Does the change touch three or more layers?
- [ ] Does the data format change between layers?
- [ ] Do several consumers need the same value?
- [ ] Are you unsure which layer a piece of logic belongs to?
- [ ] Are you adding an event kind, a record format, a payload field, or a config key?

→ Read the [Cross-Layer Thinking Guide](./cross-layer-thinking-guide.md)

### Failure Modes

- [ ] Does the change do I/O — files, network, sockets, processes?
- [ ] Can step 4 fail after step 2 already took effect?
- [ ] Are you about to write `_ =` in front of an error?
- [ ] Are you choosing a default value, a fallback, or a timeout?
- [ ] Is untrusted data entering the system here?

→ Read the [Failure-Mode Thinking Guide](./failure-mode-thinking-guide.md)

### Tests

- [ ] Have you seen the new test fail?
- [ ] Would it still pass if the feature it covers were deleted?
- [ ] Would a pure refactor force you to change it?
- [ ] Are the boundary and invalid inputs covered, or just the happy middle?
- [ ] Is there a comment claiming something can't be tested — did you verify that?
- [ ] Does the change touch a **family of sibling paths** — several validation
      branches, several switch cases, several mirrored call sites — and does each
      one have a case of its own? Fixing some while the suite stays green is the
      default outcome, not the surprising one.
- [ ] For TUI/visual code: does any assertion check what the **user sees**, not just return values?

→ Read the [Test Thinking Guide](./test-thinking-guide.md)

### Reviewing a Change

- [ ] Is the finding verified against the code, or inferred from the diff?
- [ ] **Does the finding's subject exist in *this* branch?** A finding observed on
      another branch has no carrier here; "fixing" it creates a parallel
      implementation, and a test added on both sides becomes a redeclaration at
      merge. Check `git cat-file -e HEAD:<path>` (or compare against the
      merge-base) before editing. Real case (2026-11-11): findings against the
      `goal-skill-autotrigger` feature branch were nearly fixed on the checker
      branch where those files did not exist; the simulated merge failed with
      `redeclared in this block` because both branches carried
      `TestWrapUpSkillsCarryExternalOpsConsent`.
- [ ] **Is a rationale in the diff load-bearing?** A "because" in a comment, a spec line or
      a commit body stops being your opinion once written and becomes the next reader's
      fact — nothing marks it as unverified. If the change would be *wrong* when the premise
      is false, check the premise (ten seconds of arithmetic, one grep, one run); don't let
      it rest on sounding right. Real case (2026-10-13): a plan argued the summary line's
      subtraction "puts assertion kinds in the wrong bucket", but `real` **is** the
      complement of `IsExampleRef`, so `len(problems) - real == examples` identically. The
      false premise propagated into two files and produced a phantom bug report before
      arithmetic caught it. (The rewrite was still right — for the real reason: subtraction
      depends on the implicit invariant that the problem set is partitioned in two.)
- [ ] Does the diff contain refactors, formatting, or abstractions the task never asked for?
- [ ] Do intentional simplifications carry a `ponytail:` comment naming the ceiling?
- [ ] What happens when each new call fails — and would anyone notice?
- [ ] Does a comment say the flagged behaviour is intentional?
- [ ] Do new tests survive the deletion test?

### Investigating a Claim

Companion to the first item above: that one asks whether a *review finding* was
verified; this one asks whether the probe you ran was the *subject* at all. Three
same-shaped misses on 2026-09-29, all while cleaning up `.specrune/spec` — in each, a
lookalike stood in for the real thing:

- [ ] **Did you call the subject, or a hand-copy of it?** `specrune.Slugify`
      (since deleted, 需求规格 §31) was
      re-implemented into a scratch `main` to probe it; the copy silently dropped
      `strings.Trim(out, "-")`, so the probe reported a **phantom bug** — "degenerate
      slugs bypass the empty-slug guard" — out of which an entire requirement was
      derived. Re-typing a function is not calling it. Call it, or read it.
- [ ] **Does your sample state the context it sits in?** A per-character table showed
      `Σ → σ` (U+03C3) on both sides, which read as "no divergence here" — until
      Final_Sigma: *word-final*, Python's `str.lower()` gives `ς` (U+03C2) while Go's
      `strings.ToLower` has no context and stays `σ`. Name the mapping you compared
      against: the divergence is against the **simple** mapping, which is why the
      repo's full-mapping `jscompat.LowerCase` produces `ς` too. An isolated sample is
      one data point, not the domain.
- [ ] **Did you trace where the value comes from, or read a constraint sitting beside
      it?** `DetectPlatform` is declared just above a table of all-ASCII platform
      literals, which made "platform values are ASCII, so case mapping cannot diverge"
      look settled. Those literals cover only the `*_PROJECT_DIR` branch, checked
      *after* the two env vars in question — arbitrary user input whose result lands in
      session-key files. Ask which branch produces the value you are reasoning about.

### Writing or Updating Specs

- [ ] **Did you re-open the file behind every `file:line` anchor you just wrote?** A wrong
      anchor is worse than no anchor — it reads as verified.
- [ ] Does every `file:line` you *inherited* still point where it claims? Assume
      previous spec text is stale until you ran the command.
- [ ] Is every "still valid" claim (`继续有效` / `仍在用`) backed by a search you just ran?
- [ ] **Is every "because" you just wrote backed by a check you just ran?** A rationale that
      justifies a change is the one line a future reader is least able to doubt — it sits in
      prose, attributed to nobody, and gets inherited into code comments and follow-up specs.
      Anchors and "still valid" claims get checked above; the premise underneath them gets
      checked too, or gets deleted. See the load-bearing test under **Reviewing a Change**.
- [ ] Does each relative link in `.specrune/spec/` resolve to a file that exists?
- [ ] For a package you documented, does the package list match the filesystem?

→ Read the [code-spec shape](../../../core/internal/specrune/assets/skills/specrune-update-spec/references/code-spec-shape.md)
  for the mandatory code-spec shape (four required sections, three optional),
  and the [spec index](../index.md) — the sole index since the 2026-10-24
  single-layer merge deleted the old backend layer index — for the repo-wide
  hard constraints.

---

## Pre-Modification Rule

> **Before changing any value, search for it first.**

```bash
grep -rn "the_value_you_are_about_to_change" .
```

This one habit prevents most "forgot to update the other place" defects.

---

## How to Use This Directory

1. **Before coding** — skim the guide that matches the change you are about to make.
2. **While coding** — when something feels repetitive or risky, stop and read the matching guide.
3. **After a bug** — add the question that would have caught it to the relevant guide.

---

## Contributing

Found a "didn't think of that" moment? Add it to the matching guide, as a question
someone can answer, not as a story.
