# Local Architecture

SpecRune in a user project is four layers. Each can be customized, but the
layer boundary tells you *where* a change belongs.

## 1. Workflow layer — `.specrune/workflow.md`

Three phases (Plan / Execute / Finish) with numbered steps. Two kinds of
content:

- **Parsed contracts**: the `## Phase Index` heading, the
  `[workflow-state:<status>]` breadcrumb blocks, and the `#### N.M` step
  headings. The context compiler reads these to produce the per-turn
  breadcrumb (`specrune inject`) and step bodies
  (`specrune context --mode phase --step N.N`).
- **Prose**: everything else. Rewrite freely to match how the team works.

Request triage lives here too: not every request deserves a task.

## 2. Persistence layer — `.specrune/`

- `spec/<package>/<layer>/` — code-specs. `index.md` per layer points at the
  concrete guideline files. `spec/guides/` holds cross-cutting thinking
  checklists. Selected manually per task via manifests.
- `tasks/<MM-DD-slug>/` — one directory per task: `prd.md`, optional
  `design.md` / `implement.md`, `research/*.md`, and the context manifests
  `implement.jsonl` / `check.jsonl` (one `{"file","reason"}` object per line).
  Finished tasks move to `tasks/archive/<YYYY-MM>/`.
- `sessions/` — one authoritative record per session (`<id>.md`), written by
  `specrune session record`. Legacy `workspace/<developer>/` journals and
  indexes are migrated into these records by `specrune import`; the runtime
  reads records only. Raw conversation history is not stored here; it stays in
  the hosts' own session stores and is queried via `specrune mem`.
- `config.yaml` — project configuration (session recording, injection keywords,
  monorepo package declarations, …).
- `.runtime/sessions/<context-key>.json` — the per-session binding to the
  active task. One binding per session, never inferred.

## 3. Platform layer — `.pi/`, `.opencode/`, `.codex/`, `.agents/`

Platform files adapt host events and output formats; task resolution, workflow
state, context compilation, and snapshots remain in the shared Go CLI.

- Pi/OpenCode plugins use `HookBridge`: start `specrune hook-serve` for each
  call, exchange one Content-Length-framed JSON request/response, then stop
  the child. Methods are `session.context` and `workflow.state`.
- Codex starts `specrune codex-hook` itself. It sends native event JSON and
  receives `hookSpecificOutput.additionalContext` and optional `systemMessage`.
  The Go adapter calls shared functions directly; it does not start another
  `hook-serve` process. Session start is static onboarding, each prompt gets
  workflow state, and supported sub-agent starts compile task context.
- Manual CLI commands remain available for on-demand reads and recovery.
  Transport differences do not require duplicate task or compiler logic.

See `platform-files.md` for discovery, hook trust, and managed paths.

## 4. Runtime services

- **Sub-agent dispatch** — the host launches the requested role. Pi uses its
  supported sub-agent service; OpenCode and Codex use their host agent
  definitions. Definitions live in `.pi/agents/`, `.opencode/agents/`, and
  `.codex/agents/`. Codex role instructions prevent repeated coordinator
  dispatch and require recovery of missing/truncated context.
- **Memory** — `specrune mem`: read-only search over the hosts' session logs
  on local disk. Nothing is uploaded.
- **Lifecycle** — `specrune update` / `uninstall` / `ablate` / `restore`,
  all driven by the `.specrune/.template-hashes.json` manifest.

## Customization principles

1. Local content beats defaults: read the project's files before editing.
2. Respect the ownership split — generated templates are ours until you edit
   them; spec/tasks/workspace are the user's from day one.
3. Keep parsed contracts intact when rewriting prose; a cosmetic edit that
   breaks `[workflow-state:*]` parsing silently kills injection.
