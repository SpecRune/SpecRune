# Platform Files

Where each host picks SpecRune up, and what each file is for.

## Pi Agent — `.pi/`

| Path | Role |
|------|------|
| `.pi/agents/specrune-{implement,check,research}.md` | sub-agent definitions for native dispatch |
| `.pi/prompts/specrune-{start,continue,finish-work}.md` | slash-command prompts, mounted via settings |
| `.pi/extensions/specrune/index.ts` | extension: session identity, hook wiring, sub-agent isolation |
| `.pi/settings.json` | mixed-ownership file: we add `extensions`, `prompts` and `enableSkillCommands`; other keys are the user's |

Install merges `settings.json`; uninstall scrubs only our keys.

## OpenCode v2 — `.opencode/`

| Path | Role |
|------|------|
| `.opencode/agents/specrune-{implement,check,research}.md` | sub-agents (`mode: subagent`; body is the system prompt) |
| `.opencode/commands/specrune/{start,continue,finish-work}.md` | slash commands → `/specrune/start` etc. |
| `.opencode/plugins/specrune.ts` | plugin: session identity and hook wiring; auto-loaded by path |

Skills are deliberately not installed under `.opencode/skills/`: OpenCode v2
discovers the shared `.agents/skills/` layer. A same-ID skill there would shadow
skill updates silently.

## Codex — `.codex/`

| Path | Role |
|------|------|
| `.codex/hooks.json` | project hooks for session start, each prompt, and SpecRune sub-agent start; install/update preserve user hooks |
| `.codex/agents/specrune_{implement,check,research}.toml` | native task sub-agents; model and permissions inherit |

Codex must trust project hooks with `/hooks`, and `specrune` must be on PATH.
The hook's `session_id` binds to the `codex_<id>` task pointer. Hooks never fall
back to environment identity; shell commands may use `CODEX_THREAD_ID` or
`--context-key`. A delegated agent that cannot recover the parent task uses the
task path supplied by its parent.

## Shared — `.agents/`

| Path | Role |
|------|------|
| `.agents/skills/` | the only place SpecRune installs `specrune-*` skills. Pi reads it directly; OpenCode v2 and Codex discover it. Never touch skills you did not install (check the manifest) |

## Manifest coupling

Every path above is registered in `PlatformTemplates()`, the single table
`update`, `uninstall` and `ablate` share. Moving a platform file means changing
the installer, the template table and `PlatformOfTemplate` in the same commit,
or one lifecycle command mishandles the path.
