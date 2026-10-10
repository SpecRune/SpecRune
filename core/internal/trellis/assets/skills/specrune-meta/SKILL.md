---
name: specrune-meta
description: Understand and customize the SpecRune installation inside a user project — .specrune/ structure, workflow.md, task/spec/workspace systems, platform files (.pi/, .opencode/, .codex/), skills, commands, agents, context injection, and specrune mem. Use when modifying any generated SpecRune file or mechanism.
---

# specrune-meta

This skill is for projects where `specrune init` has already been run. After
reading it, an AI should understand the local SpecRune architecture and its
customization entry points well enough to modify generated files on request.

## Operating scope

- `.specrune/` — workflow, config, tasks, spec, workspace, runtime state, and
  the management manifest `.template-hashes.json`.
- Platform directories:
  - `.pi/` — agents, prompts (commands), extensions, settings.json
  - `.opencode/` — agents, commands, plugins
  - `.codex/` — project hooks and task agents
- Shared skill layer: `.agents/skills/` — SpecRune's skills live here so the supported
  platforms discover them; a project may host non-SpecRune skills here too.
- Outside the project tree (user-owned, never written by us):
  the hosts' own session stores read via `specrune mem`.

Do not assume the SpecRune source repository is available — the local files
are the extension surface.

## How to use

1. Read `references/architecture.md` first to establish the system model.
2. If the request involves a specific host platform, read
   `references/platform-files.md`.
3. If the request is "change how X works", read
   `references/customization.md`.
4. If the request involves viewing task state, run `specrune task list`
   (and `specrune task current` for the active-task binding). There is no
   separate viewer component — task state is read through those commands.
5. Before editing, read the actual files in the project — local content is
   authoritative over this skill.

## Key rules

- `.specrune/workflow.md` is the local workflow source of truth. Its
  `## Phase Index` heading, `[workflow-state:*]` blocks, and `#### N.M` step
  headings are parsed contracts; the surrounding prose is yours to rewrite.
- `.specrune/spec/`, `.specrune/tasks/`, `.specrune/workspace/` are user data —
  `specrune update` never overwrites them, and `specrune uninstall` deletes
  them only with an explicit warning about that fact.
- `.specrune/.template-hashes.json` is management state: a hash that no longer
  matches the disk means "user edited this", which turns the next update into
  a question instead of a silent overwrite. Don't hand-edit it.
- Bundled `specrune-*` skills and commands are rewritten by
  `specrune update`. Project-specific rules belong in `.specrune/spec/`, a
  project-local skill, or the current task — never inside a bundled skill
  directory.
- Platform files decide what actually runs: `.pi/settings.json` mounts the
  extension and prompts; OpenCode discovers its plugin by path; Codex reads
  `.codex/hooks.json` after the project hooks are trusted with `/hooks`.
- Lifecycle discipline: `specrune update` three-way merges templates (your
  edits are asked about), `specrune uninstall` deletes only manifest entries,
  `specrune ablate` / `specrune restore` snapshot and restore every managed
  path byte-for-byte.

## Do not

- Do not modify a global npm install or the upstream Trellis source to
  implement project needs; extend the local files instead.
- Do not overwrite user-modified local files with default templates — check
  `.specrune/.template-hashes.json` first; `specrune update` will ask.
- Do not describe mechanisms the installed CLI doesn't have; cross-check
  against `specrune help` and `.specrune/workflow.md` first.
