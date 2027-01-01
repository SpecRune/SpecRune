---
name: specrune-setup
description: Initialize a SpecRune project or bootstrap/refresh .specrune/spec/ from the codebase. Safe to re-run; an existing project refreshes its spec without re-initializing.
disable-model-invocation: true
---

Only run when the user explicitly asks to initialize SpecRune or refresh its spec; never auto-start.

# specrune-setup

Take a repository from no setup to a populated spec, or refresh one; the state
check decides what runs.

## State check

Run from the repository root.

| State | Action |
|---|---|
| `.specrune-disabled` exists | Tell the user it is disabled. Leave the marker in place; delete only on explicit request to enable, then continue. |
| `.specrune/` is missing | Run the interactive setup, then the spec workflow. |
| `.specrune/` exists | Skip `specrune init`; run the interactive setup for missing facts, then the spec workflow. |

If both exist, the marker wins: report and stop unless asked to enable.

## Interactive setup

Setup is an interview: inspect first, ask only what the repo cannot answer,
stop when all facts are known. Ask one question per message with your
recommendation and its source (the default); persist each answer group before
the next. Re-runs skip stored answers, fill only missing or empty fields, never
overwrite; an interrupted run resumes at the first missing fact. Ask the
developer name even when derivable (shared machines may differ).

Inspect `.specrune/.developer`, `config.yaml` (`packages`, `external_tracker:`),
`git config user.name`, type/monorepo clues, remote.

1. **Developer name** — ask if `.specrune/.developer` is missing/empty,
   suggesting `git config user.name`; keep a stored value unless asked.
2. **Type and packages** — only when `.specrune/spec/` is missing: confirm
   disk-derived type (`backend`/`frontend`/`fullstack`, default `fullstack`) and
   undeclared detected monorepo packages (restate declared ones). Persist with
   `specrune init --developer <name> --type <type>` plus repeatable
   `--package <name>=<path>` when enabled; existing project missing only
   identity: `specrune init --developer <name>`.
3. **Where tasks live** — next section.

Never hand-edit `.specrune/config.yaml` or `.specrune/.developer`.

## Where tasks live

Tasks live as local markdown under `.specrune/tasks/` or issues on GitHub /
GitLab / Azure DevOps. Read `.specrune/config.yaml` for a top-level
`external_tracker:` key; no key means local — the default, no marker needed.

- `external_tracker:` exists: restate `mode`, `type`, `owner`, `project`; never
  switch modes unless asked; fill only empty fields via the gap-fill command
  below.
- No `external_tracker:` key: ask once, local or online? Local writes nothing —
  not even `mode: local`. Online derives platform / owner / project from the git
  remote when possible, asks only missing fields one at a time, then persists
  below.

Persist online via the config subcommand (never hand-edit config or re-run
`specrune init` for a new section):

```bash
specrune task tracker init --type github --owner <owner> --project <repo> --no-probe
```

`--no-probe` is deliberate: record the choice without a machine token; drop it
only to verify now. Add `--token-env` / `--base-url` only when non-default.

Fill empty fields in an existing section with only missing values, never a mode
switch: `specrune init --tracker-type <type> --tracker-owner <owner> --tracker-project <project>`
(existing values are never overwritten; disagreeing flags refused).
Switching `mode` stays the user's call: `specrune init --tracker local|online`.

With nobody to ask (non-interactive or CI), stay local and say how to change it
later; never guess a platform or leave a half-written `external_tracker`
section. Missing developer name: stop and report `--developer`.

## Jev decisions

Ask to set up Jev (TypeSafe hints for `specrune decide`). Read user-level
config (`specrune decide --help` prints its path), never project
`.specrune/config.yaml`. If `decisions.enabled` is true, restate
`model`/`base_url` and skip; else ask once: yes → follow
[references/jev-setup.md](references/jev-setup.md); no → write nothing. Never put
`api_key` in repo or chat.

## Spec workflow

1. Inspect the tree: `specrune packages` and `specrune specs`.
2. Analyze architecture with the best available tools (LSP, search, reads, docs).
3. Derive layers from the repository, never from a fixed menu (below).
4. Fill each spec with concrete patterns, paths, examples and anti-patterns.
5. `specrune specs --check` must pass before reporting done.

## Which layers? Derive them from the repository

A layer is a directory whose code obeys one rule set. Name it after the
directory, not a role label: "architecture" does not exist when `service/` holds
a launcher, plugins and packaging.

| The code splits into | Layers |
|---|---|
| several cooperating faces | one per face: `spec/server/`, `spec/worker/`, `spec/lib/` |
| one purpose (CLI, SDK, service) | one layer named after the code unit, or none |
| real frontend/backend seam | `spec/backend/`, `spec/frontend/` |

`backend/` + `frontend/` is one legal pair, not the default.

**No layers is a real option.** Put files under `.specrune/spec/` with a
`spec/index.md` table whose rows **link** each file
(`| [persistence.md](./persistence.md) | writes | live |`). Missing targets and
unlinked root files are reported (`index-ref` / `index-orphan`) only for link
rows; with no table, root files are not audited.

Prefer layers: `specs --check` resolves backticked paths only inside layers;
root prose keeps `req:` checks but quoted paths are exempt.

**An empty layer is worse than no layer.** If the seam is not real, drop it.

### When a layer name is wrong

1. `git mv .specrune/spec/<old> .specrune/spec/<new>`.
2. Rewrite every `req:<old>/` and literal `spec/<old>/` path in specs, comments
   and templates (stale prefixes pass silently).
3. Run `specs --check` and fix what it reports.
4. Record the rename in one line in `spec/index.md`.

## Reference routing

| Need | Read |
|------|------|
| Repository architecture analysis | [references/repository-analysis.md](references/repository-analysis.md) |
| Writing high-signal spec files | [references/spec-writing.md](references/spec-writing.md) |

## Idempotency

- Never create a bootstrap task. `specrune init` creates no task on a fresh
  project; repeats and new developers get no duplicate.
- Read every existing spec file before editing; add or correct only missing and
  stale content; never replace a user-written spec wholesale.
- Preserve user sections in `.specrune/config.yaml`; do not rewrite to apply
  template defaults.
- Read stored setup facts (`.developer`, packages, `external_tracker:`) before
  asking; a second run asks only what is missing and same answers change no
  files.
- A second run is a refresh: same state yields the same result, with no
  duplicate tasks and no lost edits.

## Operating rules

- A starting template is not a contract: delete, rename, split or add files as
  the repo calls for, including layers.
- Prefer source-backed rules: point at a real file or repeated pattern.
- Keep a single owner; helper agents are an implementation detail.
- Do not write host-specific instructions unless the project standardizes on
  that platform.

## Done criteria

- `.specrune/spec/` describes the project as it exists now.
- Non-applicable template sections are removed; `index.md` matches the final
  files.
- Analysis assumptions are recorded in the relevant spec.
- Task location is unambiguous: local with no `external_tracker:` section, or a
  section naming its platform.
