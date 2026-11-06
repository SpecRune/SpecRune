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

## Spec workflow

1. Inspect the current tree:
   ```bash
   specrune packages
   specrune specs
   ```
2. Analyze the architecture with the best tools available — language servers,
   search, direct reads, existing docs.
3. Decompose by package and layer only where that mirrors the real codebase;
   do not invent a hierarchy the repo does not have.
4. Fill each spec file with concrete patterns, file paths, examples and
   anti-patterns from this project.
5. Verify the result is internally consistent and free of placeholders.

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
  split or add files as the repository calls for it.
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
