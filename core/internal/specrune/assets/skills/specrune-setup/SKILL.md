---
name: specrune-setup
description: Initialize a SpecRune project or bootstrap/refresh .specrune/spec/ from the codebase. Safe to re-run; an existing project refreshes its spec without re-initializing.
disable-model-invocation: true
---

Only run when the user explicitly asks to initialize SpecRune or refresh its spec; never auto-start.

# specrune-setup

Take a repo from no setup to a populated spec, or refresh one; the state check
decides what runs.

## State check

Run from the repository root.

| State | Action |
|---|---|
| `.specrune-disabled` exists | Tell the user it is disabled. Leave the marker in place; delete only if asked to enable, then continue. |
| `.specrune/` is missing | Run interactive setup, then the spec workflow. |
| `.specrune/` exists | Skip `specrune init`; run interactive setup for missing facts, then specs. |

Marker wins: report and stop unless asked to enable.

## Interactive setup

Setup is an interview: inspect first, ask only what the repo cannot answer, stop
when facts are known. Ask one question per message with your
recommendation/source (default); persist answers once writable. Re-runs skip
stored answers, fill only missing or empty fields, never overwrite; an
interrupted run resumes at the first missing fact. Ask developer name even if
derivable.

Inspect `.specrune/.developer`, `config.yaml` (`packages`, `external_tracker:`),
`git config user.name`, type/monorepo clues, remote.

1. **Developer name** — if `.specrune/.developer` missing/empty, ask suggesting
   `git config user.name`; keep stored values unless asked. If it exists empty,
   delete it before init.
2. **Type and packages** — only if `.specrune/spec/` is missing: confirm
   disk-derived type (`backend`/`frontend`/`fullstack`, default `fullstack`) and
   undeclared monorepo packages. On a fresh project collect 1–2 before running
   `specrune init --developer <name> --type <type>` (plus
   `--package <name>=<path>` when enabled); existing project missing identity:
   `specrune init --developer <name>`.
3. **Where tasks live** — next section.

Never hand-edit config or `.developer`.

## Where tasks live

Tasks live as local markdown under `.specrune/tasks/` or issues on
GitHub/GitLab/Azure DevOps. Top-level `external_tracker:` in
`.specrune/config.yaml` means online; no key means local (default, no marker).

- `external_tracker:` exists: restate `mode`, `type`, `owner`, `project`; never
  switch modes unless asked; fill empty fields via the gap-fill command.
- No key: ask once, local or online? Local writes nothing — not even
  `mode: local`. Online derives coordinates from git remote when possible, asks
  only missing fields, then persists below.

Persist online via the config subcommand (never hand-edit config or re-run
`specrune init` for a new section):

```bash
specrune task tracker init --type github --owner <owner> --project <repo> --no-probe
```

`--no-probe` is deliberate: record the choice without a machine token; drop only
to verify now. Add `--token-env`/`--base-url` only if non-default.

Fill existing-section gaps only:
`specrune init --tracker-type <type> --tracker-owner <owner> --tracker-project <project>`
(never overwrite values or switch mode; disagreeing flags refused). Mode
switch is user's call: `specrune init --tracker local` or
`specrune init --tracker online`.

With nobody to ask (non-interactive/CI), stay local and say how to change it
later; never guess a platform or leave a half-written `external_tracker` section.
Missing developer name: report `--developer`.

## Jev decisions

Ask to set up Jev (TypeSafe hints for `specrune decide`). Read user-level config
(`specrune decide --help` prints path), not project `.specrune/config.yaml`.
If `decisions.enabled` is true, restate `model`/`base_url` and skip; else ask
once: yes → [references/jev-setup.md](references/jev-setup.md); no → write
nothing. Never put `api_key` in repo or chat.

## Spec workflow

1. Inspect the tree: `specrune packages` and `specrune specs`.
2. Analyze architecture with the best tools (LSP, search, reads, docs; see
   [references/repository-analysis.md](references/repository-analysis.md)).
3. Derive layers from the repository, never from a fixed menu (below).
4. Fill each spec with concrete patterns, paths, examples and anti-patterns (see
   [references/spec-writing.md](references/spec-writing.md)).
5. `specrune specs --check` must pass before reporting done.

## Which layers? Derive them from the repository

A layer is a directory obeying one rule set; name it after the directory, not a
role label (no `architecture/` when `service/` holds a launcher, plugins,
packaging).

| The code splits into | Layers |
|---|---|
| cooperating faces | one per face: `spec/server/`, `spec/worker/`, `spec/lib/` |
| one purpose (CLI, SDK, service) | one layer named after the code unit, or none |
| frontend/backend seam | `spec/backend/`, `spec/frontend/` |

`backend/` + `frontend/` is one legal pair, not the default.

**No layers is a real option.** Put files under `.specrune/spec/`;
`spec/index.md` must table-link each file
(`| [persistence.md](./persistence.md) | writes | live |`).
`index-ref`/`index-orphan` audit link rows only.

Prefer layers: `specs --check` resolves backticked paths only inside layers;
root prose keeps `req:` checks.

**An empty layer is worse than no layer.** Drop it if the seam is not real.

### When a layer name is wrong

`git mv .specrune/spec/<old> .specrune/spec/<new>`; rewrite `req:<old>/` and
literal `spec/<old>/` paths in specs, comments, templates (stale prefixes pass
silently); run `specs --check`; note it in `spec/index.md`.

## Idempotency

- Never create a bootstrap task. `specrune init` creates no task on a fresh
  project; repeats and new developers get no duplicate.
- Read existing specs before editing; add/fix only missing or stale content;
  never replace a user-written spec wholesale. Preserve user sections in
  `.specrune/config.yaml`; do not rewrite.
- Read stored facts (`.developer`, packages, `external_tracker:`) first; a
  second run asks only what is missing.
- A second run is a refresh: same state yields the same result, no duplicate
  tasks or lost edits.

## Operating rules

- A starting template is not a contract: delete, rename, split or add files as
  the repo calls for.
- Prefer source-backed rules: point at a real file or repeated pattern; keep one
  owner; no host-specific instructions unless the project standardizes on one.

## Done criteria

- `.specrune/spec/` describes the project as it exists now.
- Remove non-applicable template sections; `index.md` matches the files.
- Analysis assumptions are recorded in the relevant spec.
- Task location is unambiguous: no `external_tracker:` section (local), or one
  naming its platform.
