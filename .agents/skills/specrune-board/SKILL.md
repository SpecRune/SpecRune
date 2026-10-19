---
name: specrune-board
description: Open a zero-dependency single-file offline dashboard that reads a `.specrune/` directory straight from disk — spec contract blocks plus their req anchor reference graph (forward / backward / dangling / unreferenced), active and archived tasks with their prd / design / implement / research artifacts and jsonl manifests, and the per-session record timeline. Use when the user wants the whole-repo picture rather than grep, asks to audit broken or dangling spec references, wants one task's artifacts side by side, or says 看板 / 规范看板 / 离线看板 / 打开看板 / board / dashboard / overview of the specs.
---

# specrune-board

A single static HTML file that renders what SpecRune has already written to
disk. No server, no build step, no external scripts: open the file and hand it
a repository. It is strictly **read-only** — it never writes to the repository,
never calls `createWritable`, and sends nothing anywhere.

Reach for it when you want:

- the whole picture at once instead of grepping file by file — contract-block
  counts, active vs archived tasks, session timeline
- an audit of the `req:` reference graph — which contract blocks nothing
  points at, and which references are dangling
- one task's artifacts side by side (its `prd` / `design` / `implement`, its
  `research/*.md`, and its `implement.jsonl` / `check.jsonl` manifests)
- an earlier session's Summary / Next Steps in readable form

## How to use it

1. Open `assets/specrune-board.html` in Chrome or Edge. Double-clicking the
   file is fine; it works from a `file://` URL with no HTTP server.
2. Click **选择目录** and pick either the repository root or the `.specrune`
   directory itself. Once a directory reads successfully, the board remembers
   that handle, so reopening the same file reloads the repository
   automatically. It reads on load and on demand only; it never watches the
   disk.
3. Read the four tabs — 总览 / 规范 / 任务 / 会话. Press `/` to focus the
   cross-cutting search.

Data on disk is written by the CLI in batches at session boundaries, so the
board does **not** poll. After running CLI commands that changed the tree,
click **重新扫描** (direct-read mode only).

## What it reads

| Data | On-disk source | Notes |
|---|---|---|
| Specs | `.specrune/spec/<pkg>/<layer>/*.md` | Optional frontmatter, `{#slug}` contract-block anchors, and `req:<file>#<slug>` references |
| Tasks | `.specrune/tasks/<MM-DD-slug>/` and `tasks/archive/<YYYY-MM>/` | `task.json` keys, `prd` / `design` / `implement`, `research/*.md`, both jsonl manifests |
| Sessions | `.specrune/sessions/<id>.md` | Frontmatter plus the journal-shaped body sections |

Two behaviours worth knowing:

- **Malformed session records are skipped, not fatal.** A record missing its
  closing `---` or its `id` is counted and reported as skipped; everything else
  still loads.
- **A task's own artifacts are counted as reference sources.** A `req:` anchor
  written in a task's `prd.md` resolves to the contract block it names, and the
  board labels such references `任务` so they are not confused with
  spec-internal ones. In-degree is shown split as `规范 / 任务`.

## Limits

- **Snapshot mode for non-Chromium browsers.** Only Chromium-class browsers can
  read a directory directly. Elsewhere use **选择文件夹（快照模式）** or drag the
  folder onto the page — a one-shot read, so pick the folder again to refresh.
- **Directory memory lives in the browser, not on disk** (IndexedDB, keyed by
  the board's file path). Snapshot mode is never remembered. Chromium may ask
  once via **恢复上次目录**; switching browsers or clearing site data asks you to
  pick again.
- If the browser refuses the directory picker, the board falls back to
  snapshot mode by itself and says so.
- **Read-only.** No task status changes and no spec edits; the CLI is the only
  writer.
- **Out of scope by design.** `.state/` snapshots and legacy
  `workspace/*/journal-*.md` are not read; the runtime read side only honours
  `sessions/`.
- **Dangling detection is textual.** A document that spells the reference
  syntax out as an example counts as a reference, so a few false positives can
  appear in task artifacts. The board shows the source file for every hit.
- The only network request is an optional web font; offline it degrades to
  local fonts and the page still renders.
