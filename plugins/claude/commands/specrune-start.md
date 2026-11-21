---
description: Bootstrap or resume a SpecRune session — load context, route the bound task to its workflow step (routing authority). Use on /specrune-next or /specrune-start, for what next, or 开始会话/继续/接着干. New needs → specrune-brainstorm.
---

# Start Session

Load the `specrune-next` skill with the host's skill tool and follow it — this file
is only an entry point; the flow, project gate and commit boundaries live in
the skill.

Read the skill from the host's skill root (project first, then global):

- Project: `.claude/skills/specrune-next/SKILL.md`
- Global: `~/.claude/skills/specrune-next/SKILL.md`

`.agents/skills/specrune-next/SKILL.md` (or `~/.agents/skills/...`) is the cross-host
root: fall back to it only if the host root is absent, since it is not installed
in every project.

If neither copy exists, stop and tell the user to run
`specrune skills install --adapter claude` for the same scope as this
install.

Keep this command a pointer: Claude Code lists the skill under the same name, so
a copied body would be a second entry that upgrades independently, and `--force`
reinstall would overwrite a user's edited copy.
