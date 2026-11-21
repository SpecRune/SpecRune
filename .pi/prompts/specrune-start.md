---
description: Bootstrap or resume a SpecRune session — load context, route the bound task to its workflow step (routing authority). Use on /specrune-next or /specrune-start, for what next, or 开始会话/继续/接着干. New needs → specrune-brainstorm.
---

# Start Session

Load the `specrune-next` skill with the host's skill tool and follow it — this file
is only an entry point; the flow, project gate and commit boundaries live in
the skill.

Read the skill from the shared skill root (project first, then global):

- Project: `.agents/skills/specrune-next/SKILL.md`
- Global: `~/.agents/skills/specrune-next/SKILL.md`

If neither copy exists, stop and tell the user to run
`specrune skills install --adapter pi` for the same scope as this
install.

Keep this prompt a pointer: Pi lists the skill under the same name, so a copied
body would be a second entry that upgrades independently, and `--force` reinstall
would overwrite a user's edited copy.
