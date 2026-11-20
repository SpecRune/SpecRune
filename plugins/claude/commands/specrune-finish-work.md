---
description: Record the session, then archive the finished task. Use only AFTER its quality check passed, on /specrune-finish-work or 收尾/finish work/归档. Not for review or spec updates (specrune-check/-update-spec).
---

# Finish Work

Wrap up the session: verify the tree, record the session, archive the finished
task(s). The `specrune-finish-work` skill is the single definition of this flow —
load it with the host's skill tool and follow its steps, project gate, and commit
boundaries.

If the skill is unavailable, read it directly:
`.claude/skills/specrune-finish-work/SKILL.md` in the project, or
`~/.claude/skills/specrune-finish-work/SKILL.md` for a global install. Fall back to
`.agents/skills/specrune-finish-work/SKILL.md` (or `~/.agents/skills/...`) only if
that copy is absent — `.agents/skills` is the cross-host root and is not installed
in every project. If neither exists, stop and tell the user to run
`specrune skills install --adapter claude` for the same scope as this install.

Keep this command a pointer. Claude Code lists commands and skills under the same
name, so a copied body shows up as a second entry that upgrades independently —
and `--force` reinstall would overwrite a user's edited copy. Spec updates are not
done here; they belong to `specrune-update-spec`.
