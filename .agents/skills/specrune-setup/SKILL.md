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
| `.specrune-disabled` exists | Tell the user it is disabled. Leave the marker in place; delete it only on explicit request to enable, then continue. |
| `.specrune/` is missing | Run the interactive setup, then the spec workflow. |
| `.specrune/` exists | Skip `specrune init`; run the interactive setup for missing facts, then the spec workflow. |

If both exist, the marker wins: report and stop unless the user explicitly asks
to enable.

## Interactive setup

Setup is an interview: inspect first, ask only what the repo cannot answer, and
stop when all facts are known. Ask one question per message with your
recommendation and its source (the default); persist each answer group before
the next question. Re-runs skip stored answers, only fill missing or empty
fields, never overwrite; an interrupted run resumes at the first missing fact.
Ask the developer name even when derivable (shared machines may differ).

Inspect `.specrune/.developer`, `.specrune/config.yaml` (`packages`,
`external_tracker:`), `git config user.name`, type/monorepo clues, remote.

1. **Developer name** — ask if `.specrune/.developer` is missing/empty,
   suggesting `git config user.name`; keep a stored value unless asked.
2. **Type and packages** — only when `.specrune/spec/` is missing: confirm
   disk-derived type (`backend`/`frontend`/`fullstack`, default `fullstack`) and
   undeclared detected monorepo packages (restate declared ones). Persist with
   `specrune init --developer <name> --type <type>` plus repeatable
   `--package <name>=<path>` when enabled. On an existing project fill only a
   missing identity with `specrune init --developer <name>`.
3. **Where tasks live** — next section.

Never edit `.specrune/config.yaml` or `.specrune/.developer` by hand.

## Where tasks live

Tasks live as local markdown under `.specrune/tasks/` or as issues on GitHub /
GitLab / Azure DevOps. Read `.specrune/config.yaml` for a top-level
`external_tracker:` key; no key means local — the default, no marker needed.

- `external_tracker:` exists: restate `mode`, `type`, `owner`, `project`; do not
  switch modes unless asked; ask only for empty fields and fill them with the
  gap-fill command below.
- No `external_tracker:` key: ask once, local or online? Local writes nothing —
  not even `mode: local`. Online derives platform / owner / project from the git
  remote when possible, asks only missing fields one at a time, then persists
  below.

Persist an online choice with the config subcommand (never hand-edit config or
re-run `specrune init` for a new section):

```bash
specrune task tracker init --type github --owner <owner> --project <repo> --no-probe
```

`--no-probe` is deliberate: record the choice without a machine token; drop it
only to verify now. Add `--token-env` / `--base-url` only when non-default.

Fill empty fields in an existing section with only missing values, never a mode
switch: `specrune init --tracker-type <type> --tracker-owner <owner> --tracker-project <project>`
(existing values are never overwritten; disagreeing flags are refused).
Switching `mode` stays the user's call: `specrune init --tracker local|online`.

With nobody to ask — non-interactive or CI — stay local and say how to change it
later. Never guess a platform or leave a half-written
`external_tracker` section. If the developer name is missing, stop and report
the `--developer` / environment route.

## Spec workflow

1. Inspect the tree: `specrune packages` and `specrune specs`.
2. Analyze architecture with the best available tools — language servers,
   search, reads, docs.
3. Derive layers from the repository, never from a fixed menu (see below).
4. Fill each spec file with concrete patterns, file paths, examples and
   anti-patterns from this project.
5. `specrune specs --check` must pass before reporting done.

## Which layers? Derive them from the repository

A layer is a directory whose code obeys one rule set. Name it after the
directory, not a role label: "architecture" does not exist when `service/` holds
a launcher, host plugins and packaging scripts.

| The code splits into | Layers |
|---|---|
| several cooperating faces | one per face: `spec/server/`, `spec/worker/`, `spec/lib/` |
| one purpose (CLI, SDK, service) | one layer named after the code unit, or none |
| real frontend/backend seam | `spec/backend/`, `spec/frontend/` |

`backend/` + `frontend/` is one legal pair, not the default.

**No layers is a real option.** Put files directly under `.specrune/spec/` with a
`spec/index.md` table whose rows **link** each file
(`| [persistence.md](./persistence.md) | writes | live |`). A linked-but-absent
target and an unlinked root file are reported (`index-ref` / `index-orphan`)
only when rows are markdown links; with no table, root files are not audited.

Prefer layers: `specs --check` resolves backticked paths only inside layers;
root prose keeps `req:` anchor checks but quoted paths are exempt.

**An empty layer is worse than no layer.** If the seam is not real, drop it.

### When a layer name is wrong

1. `git mv .specrune/spec/<old> .specrune/spec/<new>`.
2. Rewrite every `req:<old>/` reference and literal `spec/<old>/` path in the
   spec tree, code comments and workflow templates (a stale prefix passes
   silently).
3. Run `specs --check` and fix what it reports.
4. Record the rename in one line in `spec/index.md`.

## Reference routing

| Need | Read |
|------|------|
| Repository architecture analysis | [references/repository-analysis.md](references/repository-analysis.md) |
| Writing high-signal spec files | [references/spec-writing.md](references/spec-writing.md) |

## Idempotency

- Never create a bootstrap task. `specrune init` creates no task on a fresh
  project; repeated runs and new developers get no duplicate.
- Read every existing spec file before editing; add or correct only missing and
  stale content; never replace a user-written spec wholesale.
- Preserve user sections in `.specrune/config.yaml`; do not rewrite it to apply
  template defaults.
- Read stored setup facts (`.developer`, packages, `external_tracker:`) before
  asking; a second run asks only what is still missing and the same answers
  change no files.
- A second run is a refresh: the same repository state yields the same result,
  with no duplicate tasks and no lost edits.

## Operating rules

- A starting template is not a contract: delete, rename, split or add files as
  the repository calls for, including layers.
- Prefer source-backed rules over generic advice — every important
  recommendation points at a real file or repeated pattern.
- Keep a single owner; helper agents are an implementation detail.
- Do not write host-platform-specific instructions unless the project
  standardizes on that platform.

## Done criteria

- `.specrune/spec/` describes the project as it exists now.
- Non-applicable template sections are removed; `index.md` matches the final
  files.
- Analysis assumptions are recorded in the relevant spec.
- Task location is unambiguous: local with no `external_tracker:` section, or a
  section naming its platform.
