# Platform Files

Where each host picks SpecRune up, and where those files come from.

Platform adapters were removed from the CLI in P5. `specrune init` creates
`.specrune/`. The host installer calls `specrune skills` for the selected scope.
Install the host files through the host's own npm plugin package (`npx <plugin-package> install`, e.g.
`npx specrune-pi install`; DSH's package is `specrune-dsh-host`, run as
`specrune-dsh`). The CLI no longer owns a platform template table
(`PlatformTemplates()` / `PlatformOfTemplate` are deleted); `update` /
`uninstall` / `ablate` only manage core assets.

## Pi Agent — global `~/.pi/agent/` (or project `.pi/` with `--scope project`)

Pi auto-discovers `extensions/` in its agent directory; `agents/` is where a
sub-agent extension (Pi itself ships without sub-agents) reads role files. The
installer writes only those files; it never creates or edits `settings.json`.
SpecRune skills are the workflow entry through native skill support or natural
language; no workflow prompt files are installed.

| Path | Role |
|------|------|
| `~/.pi/agent/agents/specrune-{implement,check,research}.md` | sub-agent role definitions, read by a sub-agent extension (not by Pi itself) |
| `~/.pi/agent/extensions/specrune/index.ts` | extension: session identity, hook wiring, sub-agent isolation |

Older installers also mounted the extension and prompts in `settings.json`.
Those entries are harmless (Pi loads the same path once) and `uninstall` still
scrubs only those two mounts (the `prompts` mount only while this tool's prompt
files exist as legacy evidence), leaving every other key to the user.

## OpenCode v2 — global `~/.config/opencode/`

| Path | Role |
|------|------|
| `agents/specrune-{implement,check,research}.md` | sub-agents (`mode: subagent`; body is the system prompt) |
| `plugins/specrune.ts` | plugin: session identity and hook wiring; auto-loaded by path |

OpenCode uses `~/.config/opencode/skills/` globally and `.agents/skills/` for projects; `.opencode/skills/` stays empty.
SpecRune skills are the workflow entry through native skill support or natural
language; no workflow command files are installed.

## Codex — global `~/.codex/` or project `.codex/`

A fresh `npx specrune-codex install` uses the native `specrune@specrune-local`
plugin for hooks and installs shared skills and sub-agents globally.
Use `install -g --hooks file` for user-level file hooks or `install --scope project`
for project files. Reinstalls preserve the existing hook source. Uninstall before
switching to prevent duplicate events. The `plugin` subcommand manages hooks only.

| Path relative to the Codex directory (`CODEX_HOME` if set for global installs) | Role |
|------|------|
| `specrune-marketplace/` | Local marketplace source for the native hooks plugin |
| `hooks.json` | File mode only, for session start, each prompt, and SpecRune sub-agent start |
| `agents/specrune-{implement,check,research}.toml` | native task sub-agents that inherit the model and permissions |

Review and trust the three hooks in Codex with `/hooks`.
The hook's `session_id` binds to the `codex_<id>` task pointer. Hooks never fall
back to environment identity; shell commands may use `CODEX_THREAD_ID` or
`--context-key`.

## DSH — machine-level `~/.dsh/`

The installer writes `~/.dsh/specrune/` (host bridge + agent definitions) and
the managed block in `~/.dsh/profiles/<profile>/cordis.patch.yml`. It does not
write project files.

## Skill roots

- Project: `.agents/skills/` (Pi, OpenCode v2, DSH, Codex)
- Codex global: `~/.agents/skills/` (legacy shared fallback)
- Pi global: `~/.pi/agent/skills/`
- OpenCode global: `~/.config/opencode/skills/`
- DSH global: `<DSH_HOME>/skills/` (default `~/.dsh/skills/`)

## Manifest coupling

Core assets: `.specrune/.template-hashes.json`. Skills: `.specrune/.state/skills.json`
(project) or `<global root>/.specrune-managed.json` (Codex: `~/.agents/skills/.specrune-managed.json`).
Host plugin state: `specrune-install.json` or `.specrune/.state/plugins/<host>.json`.
