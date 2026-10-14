---
name: specrune-board
description: Open a zero-dependency single-file offline dashboard that reads a `.specrune/` directory straight from disk — spec contract blocks plus their req anchor reference graph (forward / backward / dangling / unreferenced), active and archived tasks with their prd / design / implement / research artifacts and jsonl manifests, and the per-session record timeline. Use when the user wants the whole-repo picture rather than grep, asks to audit broken or dangling spec references, wants one task's artifacts side by side, or says 看板 / 规范看板 / 离线看板 / 打开看板 / board / dashboard / overview of the specs.
---

# specrune-board

A single static HTML file that renders what SpecRune has already written to
disk. No server, no build step, no external scripts: open the file and hand it
a repository. It is strictly **read-only** — it never writes to the repository,
never calls `createWritable`, and sends nothing anywhere.

## When to use it

- You want the whole picture at once instead of grepping file by file —
  contract-block counts, active vs archived tasks, session timeline.
- You are auditing the `req:` reference graph — which contract blocks nothing
  points at, and which references are dangling.
- You want one task's artifacts side by side (its `prd` / `design` /
  `implement`, its `research/*.md`, and its `implement.jsonl` / `check.jsonl`
  manifests).
- You are picking up where an earlier session left off and want its Summary /
  Next Steps in readable form.

It is not a replacement for the CLI on single facts — `specrune task show`,
`specrune session log` and plain `grep` stay cheaper for those.

## How to use it

1. Open `assets/specrune-board.html` in Chrome or Edge. Double-clicking the
   file is fine; it works from a `file://` URL with no HTTP server.
2. Click **选择目录** and pick either the repository root or the `.specrune`
   directory itself. The board tells them apart, and reports plainly if the
   directory is neither. Once a directory reads successfully, the board
   remembers that handle, so reopening the same file reloads the repository
   automatically — no picker. It reads on load and on demand only; it never
   watches the disk.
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
  folder onto the page — that is a one-shot read, so pick the folder again to
  refresh.
- **Directory memory lives in the browser, not on disk.** The remembered handle
  is stored in the browser's local IndexedDB, keyed by the board's own file
  path; snapshot mode (文件夹快照 / drag) is never remembered. When Chromium
  needs the grant confirmed again it shows a one-off **恢复上次目录** button —
  browsers require a user gesture for permission, so it cannot be fully
  silent. Switching browsers or clearing site data forgets the directory and
  asks you to pick again.
- If the browser refuses the directory picker (some configurations block it on
  `file://` pages), the board falls back to snapshot mode by itself and says so.
- **Read-only.** No task status changes and no spec edits. Those go through the
  CLI; the CLI is the only writer.
- **Out of scope by design.** `.state/` snapshots are not read, and the legacy
  `workspace/*/journal-*.md` files are not read either — the runtime read side
  is single-generation and only honours `sessions/`.
- **Dangling detection is textual.** A document that spells the reference
  syntax out as an example counts as a reference, so a few false positives can
  appear in task artifacts. The board shows the source file for every hit so a
  human can judge it.
- The only network request is an optional web font; offline it degrades to
  local fonts and the page still renders.
