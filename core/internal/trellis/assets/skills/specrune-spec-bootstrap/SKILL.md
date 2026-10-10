---
name: specrune-spec-bootstrap
description: Create or refresh .specrune/spec/ guidelines from the real codebase with a platform-neutral single-agent workflow. Use when bootstrapping project specs, reshaping spec boundaries by package and layer, or filling placeholder spec files with source-backed rules.
---

# specrune-spec-bootstrap

Use this to create or refresh `.specrune/spec/` guidelines from the codebase as
it actually exists. One capable agent owns the full loop: analyze the
repository, choose the spec boundaries, write the docs, verify the result.

## Workflow

1. Confirm SpecRune is initialized and inspect the current spec tree:
   ```bash
   specrune packages
   specrune specs
   ```
2. Analyze the repository architecture with the best tools you have —
   language servers, search, direct source reads, existing docs.
3. Decompose the spec work by package and layer only when that mirrors the
   real codebase; don't invent a hierarchy the repo doesn't have.
4. Fill each spec file with concrete patterns, file paths, examples, and
   anti-patterns from this project.
5. Verify the final specs are internally consistent and contain no template
   placeholders.

## Reference routing

| Need | Read |
|------|------|
| Repository architecture analysis | [references/repository-analysis.md](references/repository-analysis.md) |
| Writing high-signal spec files | [references/spec-writing.md](references/spec-writing.md) |

## Operating rules

- Treat any starting template as a starting point, not a contract: delete,
  rename, split, or add files when the repository calls for it.
- Prefer source-backed rules over generic advice. Every important
  recommendation points at a real file or a repeated local pattern.
- Keep execution single-owner; helper agents are an implementation detail,
  not a user-visible dependency.
- Do not write host-platform-specific instructions unless the project already
  standardizes on that platform.
- Do not leave placeholder text, empty headings, or copied boilerplate in
  `.specrune/spec/`.

## Done criteria

- `.specrune/spec/` describes the project as it exists now.
- Each relevant package or layer has practical guidance with real examples.
- Non-applicable template sections are removed.
- `index.md` files match the final spec file set.
- Any analysis assumptions are documented in the relevant spec.
