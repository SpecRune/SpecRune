# Local Architecture

SpecRune in a user project is four layers. Each can be customized, but the
layer boundary tells you *where* a change belongs.

## 1. Workflow layer — `.trellis/workflow.md`

Three phases (Plan / Execute / Finish) with numbered steps. Two kinds of
content:

- **Parsed contracts**: the `## Phase Index` heading, the
  `[workflow-state:<status>]` breadcrumb blocks, and the `#### N.M` step
  headings. The context compiler reads these to produce the per-turn
  breadcrumb (`specrune inject`) and step bodies
  (`specrune context --mode phase --step N.N`).
- **Prose**: everything else. Rewrite freely to match how the team works.

Request triage lives here too: not every request deserves a task.

## 2. Persistence layer — `.trellis/`

- `spec/<package>/<layer>/` — code-specs. `index.md` per layer points at the
  concrete guideline files. `spec/guides/` holds cross-cutting thinking
  checklists. Selected manually per task via manifests.
- `tasks/<MM-DD-slug>/` — one directory per task: `prd.md`, optional
  `design.md` / `implement.md`, `research/*.md`, and the context manifests
  `implement.jsonl` / `check.jsonl` (one `{"file","reason"}` object per line).
  Finished tasks move to `tasks/archive/<YYYY-MM>/`.
- `workspace/<developer>/` — deliberately written journals, appended by
  `specrune session record`. Raw conversation history is not stored here; it
  stays in the hosts' own session stores and is queried via `specrune mem`.
- `config.yaml` — project configuration (journal shape, injection keywords,
  monorepo package declarations, …).
- `.runtime/sessions/<context-key>.json` — the per-session binding to the
  active task. One binding per session, never inferred.

## 3. Platform layer — `.pi/`, `.opencode/`, `.agents/`

The hosts read their own formats; see `platform-files.md`. What matters
architecturally: platform files are **adapters**, the `.trellis/` data layer
is shared. Context reaches the model through two routes:

- **Hook-driven injection**: the host extension/plugin calls
  `specrune inject` each turn (breadcrumb) and materializes task context
  (manifests → prompt) at dispatch time.
- **Manual bootstrap**: commands like `/specrune-start` load the same context
  by hand on platforms without hooks.

## 4. Runtime services

- **Channel runtime** — `specrune channel`: multi-agent collaboration over
  append-only JSONL event logs under `~/.trellis/channels/`, with forum
  channels, spawned workers, and durable waits. Bundled worker definitions
  live in `.trellis/agents/`; per-platform sub-agent files (`.pi/agents/`,
  `.opencode/agents/`) serve host-native dispatch instead.
- **Memory** — `specrune mem`: read-only search over the hosts' session logs
  on local disk. Nothing is uploaded.
- **Lifecycle** — `specrune update` / `uninstall` / `ablate` / `restore`,
  all driven by the `.trellis/.template-hashes.json` manifest.

## Customization principles

1. Local content beats defaults: read the project's files before editing.
2. Respect the ownership split — generated templates are ours until you edit
   them; spec/tasks/workspace are the user's from day one.
3. Keep parsed contracts intact when rewriting prose; a cosmetic edit that
   breaks `[workflow-state:*]` parsing silently kills injection.
