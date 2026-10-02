# Continue Current Task

Resume work on the current task — pick up at the right step of
`.trellis/workflow.md` instead of re-deriving the flow from scratch.

---

## Step 1: Load current context

```bash
specrune task current
specrune context --mode phase
```

`task current` confirms the session's binding, git state, and where the phase
index says you are. There is exactly one binding per session; switching tasks
is `specrune task start <task>`, never a second pointer.

## Step 2: Route by status and artifacts

This command replaces the user needing to remember the SpecRune flow; it does
not itself approve implementation.

- `planning` + no `prd.md` → step **1.1** (load `specrune-brainstorm`)
- `planning` + `prd.md` only → decide lightweight vs complex. Lightweight can
  move on to manifest curation; complex returns to **1.1** to add `design.md`
  + `implement.md`.
- `planning` + artifacts complete + `implement.jsonl` / `check.jsonl` empty →
  step **1.3** (curate the manifests with `specrune task add-context`)
- `planning` + manifests curated → step **1.4** (ask for confirmation; only
  run `specrune task start` after the user confirms)
- `in_progress` + implementation not started → step **2.1**
- `in_progress` + implementation done, not yet checked → step **2.2**
- `in_progress` + check passed → step **3.3** (spec update) → **3.4** (commit)
  → **3.5** (wrap up / archive)
- no task bound → run the `specrune-start` flow instead of guessing

Phase rules (full detail in `.trellis/workflow.md`):

1. Run steps **in order** within a phase — `[required]` steps are gates.
2. `[once]` steps are already done if the required output exists.
   `prd.md` alone is enough only for lightweight tasks; complex ones also need
   `design.md` and `implement.md`.
3. Going back to an earlier phase is allowed when discoveries require it.

## Step 3: Load the specific step

Once you know which step to resume at:

```bash
specrune context --mode phase --step <X.X>
```

Follow the loaded instructions. After each `[required]` step completes, move
to the next.

---

## Reference

The canonical guidance lives in `.trellis/workflow.md`. This command is only
an entry point.
