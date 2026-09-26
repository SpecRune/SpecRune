# Platform Files

Where each host picks SpecRune up, and what each file is for.

## Pi Agent — `.pi/`

| Path | Role |
|------|------|
| `.pi/agents/specrune-{implement,check,research}.md` | sub-agent definitions for Pi's native dispatch; frontmatter carries name / description / tools |
| `.pi/prompts/specrune-{start,continue,finish-work}.md` | slash-command prompts, mounted via settings |
| `.pi/extensions/specrune/index.ts` | extension: session identity, hook wiring, sub-agent isolation |
| `.pi/settings.json` | **mixed-ownership** file: we add `"extensions": ["./extensions/specrune/index.ts"]`, `"prompts": ["./prompts"]`, and `enableSkillCommands`; every other key is the user's |

`settings.json` is the only merged file in the whole install — update merges
it, uninstall scrubs only our keys and leaves the rest.

## OpenCode v2 — `.opencode/`

| Path | Role |
|------|------|
| `.opencode/agents/specrune-{implement,check,research}.md` | sub-agents (`description` + `mode: subagent` frontmatter; body is the system prompt) |
| `.opencode/commands/specrune/{start,continue,finish-work}.md` | slash commands → `/specrune/start` etc.; body is the prompt template |
| `.opencode/plugins/specrune.ts` | plugin: session identity and hook wiring; auto-loaded from the directory |

OpenCode has no merged config file — discovery is path-based, so install and
uninstall are pure file operations recorded in the manifest.

Skills are deliberately **not** installed under `.opencode/skills/`: OpenCode v2
discovers the shared `.agents/skills/` layer as a project compatibility source.
Keep it that way — a same-ID skill under `.opencode/skills/` wins over the shared
copy, so a stale duplicate there silently shadows skill updates.

## Shared — `.agents/`

| Path | Role |
|------|------|
| `.agents/skills/` | shared skill layer, the **only** place SpecRune installs `specrune-*` skills. Pi reads it directly; OpenCode v2 discovers it as a project compatibility source. User-managed skills may coexist — never touch skills you didn't install (check the manifest). A same-ID skill under `.opencode/skills/` (user's own, or a legacy duplicate from before this layout) takes precedence over the shared copy |

## Manifest coupling

Every path above is registered in `PlatformTemplates()` — the single table
`update` (what should exist), `uninstall` (what may be deleted), and
`ablate` (what to snapshot) share. If you add or move a platform file, the
installer, the template table, and the platform attribution
(`PlatformOfTemplate`) must change in the same commit, or one of the three
lifecycle commands will mishandle the path.
