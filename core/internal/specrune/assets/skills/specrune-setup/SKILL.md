---
name: specrune-setup
description: Initialize a SpecRune project or bootstrap/refresh .specrune/spec/ from the codebase. Safe to re-run; an existing project refreshes its spec without re-initializing.
disable-model-invocation: true
---

Only run when the user explicitly asks to initialize SpecRune or refresh its spec; never auto-start.

# specrune-setup

Take a repository from no SpecRune setup to a populated spec, or refresh an
existing one. The same flow handles both; the state check decides how much runs.

## State check

Run this from the repository root.

| State | Action |
|---|---|
| `.specrune-disabled` exists | Tell the user the project is disabled. Leave the marker in place; delete it only when the user explicitly asks to enable the project, then continue below. |
| `.specrune/` is missing | Ask the user to confirm initialization. Collect the developer name, suggesting `git config user.name` as the default. Run `specrune init --developer <name>`, then continue to the spec workflow. |
| `.specrune/` exists | Skip `specrune init`; run the spec workflow below. |

If `.specrune-disabled` and `.specrune/` both exist, the marker wins: report it
and stop unless the user explicitly asks to enable the project.

## Where tasks live

Before writing any spec, settle where tasks live: as local markdown under
`.specrune/tasks/`, or as issues on GitHub / GitLab / Azure DevOps. Ask once;
the answer decides whether later `task` commands touch the network.

The test is a section, not a file: read `.specrune/config.yaml` and check for a
top-level `external_tracker:` key. A project with no such key is local — that is
the default, and it needs no marker of its own.

| `.specrune/config.yaml` | Action |
|---|---|
| has `external_tracker:` | Read `mode`, `type`, `owner`, `project` and restate them in one line. Change nothing: switching modes is the user's call, not a setup side effect. |
| no `external_tracker:` | Ask: local, or an online tracker? Local means write nothing at all — not even `mode: local`. Online means collect the platform, owner and project, then persist them with one command (below). |

Persist an online choice with the config subcommand, never by editing
`.specrune/config.yaml` and never by re-running `specrune init`:

```bash
specrune task tracker init --type github --owner <owner> --project <repo> --no-probe
```

`--no-probe` is deliberate: the choice of tracker is a project decision, while
the token that reaches it is a machine credential — often absent on a fresh
clone or in CI. Record the decision now, let the first `push` or `pull` verify
connectivity. Drop `--no-probe` only when the user asks you to prove the token
works right now; the command then probes and fails loudly if it cannot reach
the platform. Add `--token-env` / `--base-url` only for a token variable that is
not the platform default or a self-hosted instance.

With nobody to ask — a non-interactive run, a CI job — stay local and say how to
change it later in one command. Never guess a platform, and never leave a
half-written `external_tracker` section behind.

## Spec workflow

1. Inspect the current tree:
   ```bash
   specrune packages
   specrune specs
   ```
2. Analyze the architecture with the best tools available — language servers,
   search, direct reads, existing docs.
3. Derive the layers from the repository, never from a fixed menu — see
   [Which layers](#which-layers-derive-them-from-the-repository) below.
4. Fill each spec file with concrete patterns, file paths, examples and
   anti-patterns from this project.
5. Verify the result is internally consistent and free of placeholders.

## Which layers? Derive them from the repository

A layer is a directory whose code obeys one rule set — the place where a
newcomer who reads only the source would still write the wrong thing. Name it
after the directory. The name is a directory name, not a role label: when the
largest directory called `service/` actually holds a launcher, a bundle of host
plugins and the packaging scripts, the label is architecture that does not
exist, and every later session reads it as if it did.

Three shapes cover almost every repository:

| The code splits into | Layers |
|---|---|
| several cooperating faces — say a server, a worker and a shared library | one per face: `spec/server/`, `spec/worker/`, `spec/lib/` |
| one purpose — a CLI, an SDK, a single service | one layer named after the code unit, or none at all |
| a real frontend/backend seam — separate processes, separate deploy | `spec/backend/`, `spec/frontend/` |

`backend/` + `frontend/` is one legal pair, not the default. Use it when the
repository actually splits that way; anything else needs its own names.

**No layers is a real option.** Put the block files directly under
`.specrune/spec/` — `spec/persistence.md`, `spec/cli-surface.md` — and give
`spec/index.md` a table whose rows **link** each file (`| [persistence.md](./persistence.md) | writes | live |`).
A linked-but-absent target and an unlinked root file are both reported
(`index-ref` / `index-orphan`), same as inside a layer — but only when the rows
are markdown links: a cell that merely names the file in backticks is not a
listing, and with no table at all root files are not audited for reachability.

Prefer layers when you can, for one more reason: `specs --check` resolves
backticked paths only inside layer directories. Root prose keeps its `req:`
anchor checks, but a path it quotes descriptively — including one it
deliberately cites as a counter-example — is exempt (`isRootProse`). A layer
buys you that check.

**An empty layer is worse than no layer.** A directory whose `index.md` says
nothing is read as "rules exist here" and then nothing is found to obey. If the
seam turns out not to be real, drop the layer now and say so — the split the
setup chose is a starting guess from the directory listing, not a contract.

### When a layer name is wrong

Renaming is mechanical and cheap; leaving it costs every later session:

1. `git mv .specrune/spec/<old> .specrune/spec/<new>`.
2. Rewrite every `req:<old>/` reference and every literal `spec/<old>/` path —
   in the spec tree, in code comments, and in the workflow templates. The gate
   falls back to the root when a prefixed `req:` misses, so a stale prefix
   passes silently instead of failing.
3. Run `specs --check` and fix what it reports.
4. Record the rename in one line in `spec/index.md`, so a reference in an old
   session still resolves for a reader.

## Reference routing

| Need | Read |
|------|------|
| Repository architecture analysis | [references/repository-analysis.md](references/repository-analysis.md) |
| Writing high-signal spec files | [references/spec-writing.md](references/spec-writing.md) |

## Idempotency

- Never create a second bootstrap task. `specrune init` creates
  `00-bootstrap-guidelines` only on a fresh project; repeated runs and new
  developers get no duplicate. Do not hand-create one.
- Read every existing spec file before editing it. Add or correct only missing
  and stale content; never replace a user-written spec wholesale.
- Preserve user sections in `.specrune/config.yaml`; do not rewrite the file to
  apply template defaults.
- A second run is a refresh: the same repository state yields the same result,
  with no duplicate tasks and no lost edits.

## Operating rules

- A starting template is a starting point, not a contract: delete, rename,
  split or add files as the repository calls for it, including the layers
  themselves.
- Prefer source-backed rules over generic advice — every important
  recommendation points at a real file or a repeated local pattern.
- Keep a single owner; helper agents are an implementation detail, not a
  user-visible dependency.
- Do not write host-platform-specific instructions unless the project already
  standardizes on that platform.
- Leave no placeholder text, empty headings or copied boilerplate.

## Done criteria

- `.specrune/spec/` describes the project as it exists now.
- Non-applicable template sections are removed; `index.md` files match the
  final file set.
- Analysis assumptions are recorded in the relevant spec.
- Task location is unambiguous: either the project is local with no
  `external_tracker:` section, or the section names the platform it pushes to.
