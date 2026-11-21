---
description: Bootstrap or resume a SpecRune session — load context, route the bound task to its workflow step (routing authority). Use on /specrune-next or /specrune-start, for what next, or 开始会话/继续/接着干. New needs → specrune-brainstorm.
---

# Start Session

Load the `specrune-next` skill and follow it — this file is only an entry point; the flow,
project gate and commit boundaries live in the skill. If the host registers skills as
commands, `/skill:specrune-next` reaches the same body.

`/specrune-start` and `/specrune-next` are the same entry point: both load `specrune-next`.

Read the skill from the host's skill root (project first, then global):

- Project: `.claude/skills/specrune-next/SKILL.md`
- Global: `~/.claude/skills/specrune-next/SKILL.md`
- Cross-host: `.agents/skills/specrune-next/SKILL.md` (`~/.agents/skills/...` for global) is
  the same file installed by the CLI; use it if `.claude/skills` is missing.

If none of these exists, stop and tell the user to run
`specrune skills install --adapter claude` for the same scope as this install.

Keep this command a pointer: Claude Code lists the skill under the same name, so a copied
body would be a second entry that upgrades independently, and `--force` reinstall would
overwrite a user's edited copy.
