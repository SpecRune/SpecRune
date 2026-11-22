---
description: Wrap up a finished task — record the session, then archive it
---

# Finish Work

Load the `specrune-finish-work` skill and follow it. It is the single source of
truth for this flow: verify the tree, record the session, archive the finished
task(s).

Why this file is short: a skill of the same name ships alongside it, and Claude
Code runs the skill when both exist. Repeating the steps here would only create
a second copy that drifts.

If the skill is missing, install it first — with the same scope this plugin was
installed at (`--scope project` when `.claude/` sits inside the project,
`--scope global` otherwise):

```bash
specrune skills install --adapter claude --scope project   # or --scope global
```

Do not reconstruct the flow from this file; a partial wrap-up archives the task
without recording it, which is worth less than doing nothing.
