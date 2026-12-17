---
name: specrune-meta
description: Understand and customize SpecRune — .specrune/ structure, workflow, tasks, specs, workspace, platform files, skills, commands, agents, injection, and specrune mem. Use when modifying any generated file or mechanism.
---

# specrune-meta

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

For projects where `specrune init` has run: understand local SpecRune
architecture and customization entry points well enough to modify generated
files on request. Installed files are the extension surface; the SpecRune source
repository is not assumed available.

## Operating scope

- `.specrune/` — workflow, config, tasks, spec, workspace, runtime state, and `.specrune/.template-hashes.json`.
- Platform directories — `.pi/` (agents, prompts, extensions/), `.opencode/` (agents, commands, plugin), `.codex/` (hooks, task agents).
- Shared skill layer — `.agents/skills/`; projects may host their own skills there too.
- Outside the project tree (user-owned, never written): host session stores, read via `specrune mem`.

## How to use

1. Read `references/architecture.md` first.
2. Host-specific request → `references/platform-files.md`.
3. "Change how X works" → `references/customization.md`.
4. Task state → `specrune task list` / `specrune task current`. `task list` defaults to active tasks, first 20 rows and a count for the rest; `--all` includes archived tasks and expands the full list.
5. Before editing, read the actual files — local content is authoritative.
6. New agent-facing prose (skill, spec page, rule) → `references/agent-text-budget.md`.

## Key rules

- `.specrune/workflow.md` is the local workflow source of truth. Its `## Phase Index` heading, `[workflow-state:*]` blocks and `#### N.M` step headings are parsed contracts; prose is yours to rewrite.
- `.specrune/spec/`, `tasks/` and `workspace/` are user data: `update` never overwrites them; `uninstall` deletes them only with an explicit warning.
- `.specrune/.template-hashes.json` is management state — a mismatch means "user edited this", turning the next update into a question. Do not hand-edit it.
- Bundled `specrune-*` skills and commands are rewritten by `specrune update`. Project rules belong in `.specrune/spec/`, a project-local skill, or the current task.
- Platform files decide what runs: Pi auto-discovers `.pi/extensions/` and `.pi/prompts/` (`.pi/agents/` is read by sub-agent extensions, not Pi itself; the installer never writes `settings.json`); OpenCode discovers its plugin by path; Codex reads `.codex/hooks.json` after hooks are trusted with `/hooks`.
- Lifecycle: `update` three-way merges templates, `uninstall` deletes only manifest entries, `ablate` / `restore` snapshot and restore managed paths.

## Do not

- Modify a global npm install or upstream source; extend local files.
- Overwrite user-modified local files without checking the manifest first.
- Describe mechanisms the installed CLI lacks; cross-check `specrune help` and `.specrune/workflow.md`.
