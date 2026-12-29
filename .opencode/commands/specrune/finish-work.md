---
description: Record the session, then archive the finished task. Use only AFTER its quality check passed, on /specrune-finish-work or 收尾/finish work/归档. Not for review or spec updates (specrune-check/-update-spec).
---

# Finish Work

Load the `specrune-finish-work` skill and follow it — this file is only an entry point; the flow,
project gate and commit boundaries live in the skill. If the host registers skills as
commands, `/skill:specrune-finish-work` reaches the same body.

Read the skill from the shared skill root (project first, then native global, then legacy global fallback):

- Project: `.agents/skills/specrune-finish-work/SKILL.md`
- Global: `~/.config/opencode/skills/specrune-finish-work/SKILL.md`
- Legacy global fallback: `~/.agents/skills/specrune-finish-work/SKILL.md`

If none of these exists, stop and tell the user to run
`specrune skills install --adapter opencode` for the same scope as this install.

Keep this command a pointer: one body to maintain, and nothing that can drift from the
skill it routes to.
