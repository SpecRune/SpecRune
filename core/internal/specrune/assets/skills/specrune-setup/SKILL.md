---
name: specrune-setup
description: Initialize a SpecRune project or bootstrap/refresh .specrune/spec/ from the codebase. Safe to re-run; an existing project refreshes its spec without re-initializing.
disable-model-invocation: true
---

Only run when the user explicitly asks to initialize SpecRune or refresh its spec; never auto-start.

# specrune-setup

Take a repository from no SpecRune setup to a populated spec, or refresh an
existing one; the state check decides how much runs.

## State check

Run from the repository root.

| State | Action |
|---|---|
| `.specrune-disabled` exists | Tell the user the project is disabled. Leave the marker in place; delete it only when the user explicitly asks to enable the project, then continue. |
| `.specrune/` is missing | Confirm initialization; collect the developer name (suggest `git config user.name`), run `specrune init --developer <name>`, then continue. |
| `.specrune/` exists | Skip `specrune init`; run the spec workflow below. |

If both exist, the marker wins: report it and stop unless the user explicitly
asks to enable the project.

## Where tasks live

Before writing specs, settle where tasks live: local markdown under
`.specrune/tasks/`, or issues on GitHub / GitLab / Azure DevOps. Ask once; the
answer decides whether later `task` commands touch the network.

The test is a section, not a file: read `.specrune/config.yaml` for a top-level
`external_tracker:` key. No key means local — the default, no marker needed.

| `.specrune/config.yaml` | Action |
|---|---|
| has `external_tracker:` | Read `mode`, `type`, `owner`, `project` and restate them in one line. Change nothing: switching modes is the user's call. |
| no `external_tracker:` | Ask: local, or an online tracker? Local writes nothing — not even `mode: local`. Online collects platform, owner and project and persists with one command: |

```bash
specrune task tracker init --type github --owner <owner> --project <repo> --no-probe
```

Persist only through the config subcommand, never by editing `.specrune/config.yaml`
and never by re-running `specrune init`. `--no-probe` is deliberate: the tracker
choice is a project decision, while the token is a machine credential often
absent on a fresh clone or CI. Record now; let the first `push`/`pull` verify
connectivity. Drop `--no-probe` only when the user asks to prove the token works
now. Add `--token-env` / `--base-url` only for a non-default token variable or a
self-hosted instance.

With nobody to ask — non-interactive run or CI — stay local and say how to change
it later in one command. Never guess a platform or leave a half-written
`external_tracker` section.

## Spec workflow

1. Inspect the tree: `specrune packages` and `specrune specs`.
2. Analyze the architecture with the best available tools — language servers,
   search, direct reads, existing docs.
3. Derive layers from the repository, never from a fixed menu (see below).
4. Fill each spec file with concrete patterns, file paths, examples and
   anti-patterns from this project.
5. `specrune specs --check` must pass before reporting done.

## Which layers? Derive them from the repository

A layer is a directory whose code obeys one rule set — where a newcomer who
reads only source would still write the wrong thing. Name it after the directory,
not a role label: when `service/` holds a launcher, host plugins and packaging
scripts, "architecture" is a label that does not exist and later sessions read
it as if it did.

Three shapes cover almost every repository:

| The code splits into | Layers |
|---|---|
| several cooperating faces — server, worker, shared library | one per face: `spec/server/`, `spec/worker/`, `spec/lib/` |
| one purpose — CLI, SDK, single service | one layer named after the code unit, or none |
| a real frontend/backend seam — separate processes and deploys | `spec/backend/`, `spec/frontend/` |

`backend/` + `frontend/` is one legal pair, not the default; use it only when
the repository splits that way.

**No layers is a real option.** Put files directly under `.specrune/spec/` —
`spec/persistence.md`, `spec/cli-surface.md` — and give `spec/index.md` a table
whose rows **link** each file
(`| [persistence.md](./persistence.md) | writes | live |`). A linked-but-absent
target and an unlinked root file are both reported (`index-ref` /
`index-orphan`) only when rows are markdown links; naming a file in backticks
is not a listing, and with no table root files are not audited.

Prefer layers for one more reason: `specs --check` resolves backticked paths
only inside layer directories. Root prose keeps `req:` anchor checks, but a
quoted path — including a deliberate counter-example — is exempt
(`isRootProse`). A layer buys that check.

**An empty layer is worse than no layer.** A directory whose `index.md` says
nothing reads as "rules exist here" then finds nothing. If the seam is not real,
drop the layer now and say so.

### When a layer name is wrong

Renaming is mechanical and cheap; leaving it costs every later session:

1. `git mv .specrune/spec/<old> .specrune/spec/<new>`.
2. Rewrite every `req:<old>/` reference and every literal `spec/<old>/` path —
   in the spec tree, code comments, and workflow templates. The gate falls back
   to root when a prefixed `req:` misses, so a stale prefix passes silently.
3. Run `specs --check` and fix what it reports.
4. Record the rename in one line in `spec/index.md` so old session references
   still resolve for a reader.

## Reference routing

| Need | Read |
|------|------|
| Repository architecture analysis | [references/repository-analysis.md](references/repository-analysis.md) |
| Writing high-signal spec files | [references/spec-writing.md](references/spec-writing.md) |

## Idempotency

- Never create a second bootstrap task. `specrune init` creates
  `00-bootstrap-guidelines` only on a fresh project; repeated runs and new
  developers get no duplicate — do not hand-create one.
- Read every existing spec file before editing; add or correct only missing and
  stale content; never replace a user-written spec wholesale.
- Preserve user sections in `.specrune/config.yaml`; do not rewrite the file to
  apply template defaults.
- A second run is a refresh: the same repository state yields the same result,
  with no duplicate tasks and no lost edits.

## Operating rules

- A starting template is a starting point, not a contract: delete, rename, split
  or add files as the repository calls for, including layers.
- Prefer source-backed rules over generic advice — every important
  recommendation points at a real file or repeated local pattern.
- Keep a single owner; helper agents are an implementation detail, not a
  user-visible dependency.
- Do not write host-platform-specific instructions unless the project already
  standardizes on that platform.

## Done criteria

- `.specrune/spec/` describes the project as it exists now.
- Non-applicable template sections are removed; `index.md` files match the final
  file set.
- Analysis assumptions are recorded in the relevant spec.
- Task location is unambiguous: local with no `external_tracker:` section, or
  the section names the platform it pushes to.
