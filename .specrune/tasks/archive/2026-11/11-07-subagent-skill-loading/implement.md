# Implement

## Change boundary

- **Behavior gap**: implement / check subagents currently rely on a condensed template and never load `specrune-before-dev` / `specrune-review`; `specrune-review` says `main session only`. Target: templates load the role skill before acting, with a host-tool path and a direct-file fallback; the skills define the subagent boundaries. Skills the main session loaded are not inherited automatically; the parent names the ones the subagent needs (Pi `skills` parameter, other hosts in the dispatch prompt), and the subagent loads them too.
- **Where it lives**: skill Markdown assets (embedded source, `.agents` install copy, Claude plugin copy), the five platform agent templates plus their in-repo install copies, `agents_consistency_test.go`, and `req:subagents#subagent-skill-loading`.
- **Files to change**: the two skill assets in three locations each; `plugins/{pi,opencode,claude,dsh,codex}/agents/specrune-{implement,check}.*`; `.pi/agents`, `.opencode/agents`, `.codex/agents` copies; `core/internal/specrune/agents_consistency_test.go`; `.specrune/spec/subagents.md`; `.specrune/spec/guides/skill-docs-package.md`; `.specrune/.template-hashes.json`.
- **Not doing**: transport, `context.compile`, recursive gate, per-turn injection, research template/navigation, main-session routing tables, or workflow step numbers.
- **No behavior change elsewhere**: only Markdown/TOML text and tests; no Go runtime path changes. The guard tests must fail when a platform drops the skill name or fallback.

## Steps

1. Update the two skill sources: role split, subagent boundaries, `specrune-review` description.
2. Update the five platform implement/check templates; copy sources to the in-repo install locations.
3. Add the cross-platform guard tests and refresh the template hashes.
4. Update `subagents.md` and the skill packaging guide.
5. Run lint, the focused Go tests, and the relevant Node install tests.
