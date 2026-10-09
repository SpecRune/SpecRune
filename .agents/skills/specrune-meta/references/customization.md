# Customization Entry Points

Match the request to the file you should open. Read the actual file before
editing; local content is authoritative.

| Want to change… | Open |
|---|---|
| phases, step order, triage rules, breadcrumbs | `.specrune/workflow.md` (keep the parsed contract intact) |
| coding conventions, contracts, checklists | `.specrune/spec/<pkg>/<layer>/*.md` or `spec/guides/` |
| what a sub-agent does | `.pi/agents/<name>.md` / `.opencode/agents/<name>.md` / `.codex/agents/<name>.toml` (host dispatch) |
| when/what context is injected | `implement.jsonl` / `check.jsonl` per task; injection keywords in `.specrune/config.yaml` |
| skills (AI-facing operating instructions) | bundled `specrune-*` skills are overwritten by `specrune update` — add a project-local skill directory instead |
| slash commands | Pi: `.pi/prompts/*.md`; OpenCode: `.opencode/commands/**/*.md` |
| task lifecycle behavior | task create/start/finish/archive flags; hooks in `config.yaml` |
| session recording | `.specrune/config.yaml` (`session_commit_message`, `session_auto_commit`, …) |
| spec layout | create `<pkg>/<layer>/index.md` trees; `specrune specs` shows what exists |

## Before you edit

1. Check `.specrune/.template-hashes.json`: a mismatching hash means the file
   was already edited by the user — your change lands on top of theirs.
2. Distinguish ownership: templates are regenerable; spec/tasks/workspace are
   not.
3. After changing a parsed contract (workflow headings, breadcrumb blocks,
   index markers), verify it still parses:
   `specrune context --mode phase` / `specrune context --mode record`.

## After you edit

- Changes to generated templates surface as "modified by user" on the next
  `specrune update`, which will ask before overwriting — that's expected.
- New platform files (a command you added under `.pi/prompts/`) are not in
  the manifest; `specrune uninstall` won't delete them. Register intent: either
  keep user-added files out of managed dirs, or accept manual cleanup.
