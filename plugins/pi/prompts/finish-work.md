---
description: Record the session, then archive the finished task. Use only AFTER its quality check passed, on /specrune-finish-work or 收尾/finish work/归档. Not for review or spec updates (specrune-check/-update-spec).
---

# Finish Work

Load the `specrune-finish-work` skill and follow it — this file is only an entry point; the flow,
project gate and commit boundaries live in the skill. If the host registers skills as
commands, `/skill:specrune-finish-work` reaches the same body.

Read the skill from the shared skill root (project first, then global):

- Project: `.agents/skills/specrune-finish-work/SKILL.md`
- Global: `~/.agents/skills/specrune-finish-work/SKILL.md`

If none of these exists, stop and tell the user to run
`specrune skills install --adapter pi` for the same scope as this install.

Keep this prompt a pointer: pi also registers the skill as `/skill:specrune-finish-work`, so a copied
body would be a second entry that upgrades independently, and `--force` reinstall would
overwrite a user's edited copy.
