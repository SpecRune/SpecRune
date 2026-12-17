---
name: specrune-board
description: Open the offline dashboard for `.specrune/` — contract blocks and req graph, tasks, sessions. Use for whole-repo overview, dangling-reference audits, one task side by side, or 看板/规范看板/离线看板/打开看板/board/dashboard.
---

# specrune-board

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

A single static HTML file that renders what SpecRune already wrote to disk: no
server, build step or external scripts — open it and hand it a repository. It is
strictly **read-only** — never writes, never calls `createWritable`, sends nothing.

Use it for:

- the whole picture at once — contract-block counts, active vs archived tasks, session timeline
- auditing the `req:` reference graph — unreferenced contract blocks and dangling references
- one task's artifacts side by side (`prd` / `design` / `implement`, `research/*.md`, `implement.jsonl` / `check.jsonl`)
- an earlier session's Summary / Next Steps in readable form

## How to use it

1. Open `assets/specrune-board.html` in Chrome or Edge (double-click works from `file://`; no HTTP server).
2. Click **选择目录** and pick the repository root or `.specrune` itself. A successful read remembers the handle, so reopening reloads the repository automatically. Reads on load and on demand only; never watches disk.
3. Use the four tabs — 总览 / 规范 / 任务 / 会话; press `/` for cross-cutting search.

Disk data is written by the CLI at session boundaries, so the board does **not**
poll. After CLI commands change the tree, click **重新扫描** (direct-read mode only).

## What it reads

| Data | On-disk source | Notes |
|---|---|---|
| Specs | `.specrune/spec/<pkg>/<layer>/*.md` | Optional frontmatter, `{#slug}` anchors, `req:<file>#<slug>` refs |
| Tasks | `.specrune/tasks/<MM-DD-slug>/` and `tasks/archive/<YYYY-MM>/` | `task.json`, `prd` / `design` / `implement`, `research/*.md`, both jsonl manifests |
| Sessions | `.specrune/sessions/<id>.md` | Frontmatter plus journal-shaped body sections |

- **Malformed session records are skipped, not fatal.** Missing closing `---` or `id` is counted and reported as skipped; everything else loads.
- **A task's own artifacts are reference sources.** A `req:` anchor in a task's `prd.md` resolves to the named block; the board labels such refs `任务`. In-degree splits as `规范 / 任务`.

## Limits

Read [references/limits.md](references/limits.md) before relying on browser
support, directory memory, read-only scope, unread data, or dangling-detection
caveats. The board is snapshot-oriented: a stale view is the normal failure
mode, not an exception.
