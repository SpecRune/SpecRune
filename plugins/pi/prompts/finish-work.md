---
description: Record the session, then archive the finished task. Use only AFTER its quality check passed, on /specrune-finish-work or 收尾/finish work/归档. Not for review or spec updates (specrune-check/-update-spec).
---

# Finish Work

Load the `specrune-finish-work` skill with the host's skill tool and follow it — this file
is only an entry point; the flow, project gate and commit boundaries live in
the skill.

Read the skill from the shared skill root (project first, then global):

- Project: `.agents/skills/specrune-finish-work/SKILL.md`
- Global: `~/.agents/skills/specrune-finish-work/SKILL.md`

If neither copy exists, stop and tell the user to run
`specrune skills install --adapter pi` for the same scope as this
install.

Keep this prompt a pointer: Pi lists the skill under the same name, so a copied
body would be a second entry that upgrades independently, and `--force` reinstall
would overwrite a user's edited copy.
