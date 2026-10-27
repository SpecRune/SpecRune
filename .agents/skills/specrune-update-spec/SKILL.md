---
name: specrune-update-spec
description: Capture a learned contract, convention or gotcha into .specrune/spec/. Use after finishing a task, fixing a bug, or whenever a decision or pattern emerges that future sessions must know. Also the recall entry — when the user asks "how did we solve X last time", "have we discussed this before", "上次怎么解的", "之前讨论过吗", use its step-3 sources to look it up before writing.
---

# specrune-update-spec

Promote what you learned — from debugging, implementing or discussion — into
the project's specs. Do it when the insight is fresh; the workflow's scheduled
spec-update step is only a checkpoint for what was already learned.

## Code-spec first rule

"Spec" means **code-spec**: executable contracts, not principle prose —
signatures, payload fields, env keys, boundary behavior, testable error
behavior.

Code-spec depth is **mandatory** when the change involves:

- a new/changed command or API signature
- a cross-layer request/response contract
- a database schema or migration
- infra integration (storage, queue, cache, secrets, env wiring)

A triggered update carries: scope/trigger, signatures, contracts, validation &
error matrix, good/base/bad cases, required tests with assertion points, and one
wrong-vs-correct pair.

## Where it goes

| Learned | Target |
|---------|--------|
| implemented a feature | relevant spec file |
| design decision (X over Y) | spec, design-decisions section |
| subtle bug fix | spec, common-mistakes section |
| reusable pattern | spec, patterns section |
| gotcha ("X must happen before Y") | spec, warning callout |
| team convention | quality guidelines |
| thinking trigger ("don't forget X") | `.specrune/spec/guides/` checklist |

- "How to **write** the code" → a spec layer file.
- "What to **consider** before writing" → `guides/`, as a short checklist that
  points at specs and never duplicates them.

Spec frontmatter (scope/globs/tags) is for display only; what gets injected is
chosen by hand via `implement.jsonl` / `check.jsonl`.
## Process

1. **Name what you learned** — the fact, what it prevents, where it belongs.
2. **Classify it** — design decision / convention / pattern / forbidden pattern
   / common mistake / gotcha.
3. **Search before you write.** A second description is a duplicate or a
   conflict; decide which before writing.
   - Pull out the identifying tokens: command / flag / env key / path /
     function name, and the `{#slug}` you intend to use.
   - `rg -n '<token>' .specrune/spec/` — contracts in force now.
   - `specrune session log --grep '<token>'` — how it was decided before.
   - `specrune mem search '<token>'` — the original conversation behind a
     decision. Two sources, two jobs; choosing wrongly gets neither:

     | Question | Source |
     |---|---|
     | What did we do, which task, how did it end, where to pick up? | `session log` |
     | What did we decide, and **why**? | `mem` |
     | What rule does the team follow? | `.specrune/spec/` — neither source is normative |

     Start with `session log` (committed markdown, cheap, deterministic);
     escalate to `mem` only for reasoning — it ranks across every session on
     this machine from every host, so a keyword like `config` matches a hundred
     sessions and none may be the one. `mem` is also per-host and gone once
     those stores are cleaned; questions about a repo should be answerable
     from the repo. Command shapes:
     [references/mem-cli.md](references/mem-cli.md). The last few sessions are
     usually already injected as `RECENT SESSIONS`; run the command when you
     need more or that list is stale.
   - Classify every hit:

     | Hit | Action |
     |-----|--------|
     | same subject, same rules | do not duplicate — extend the block or add a `req:` pointer |
     | same subject, different rules | **conflict** — pick the authority, turn the loser into a `req:` pointer or mark it deprecated, write the supersedes line |
     | same word, different subject | not a conflict, proceed |

   - Say where you looked; a silent "I searched" is indistinguishable from not
     searching.
   - This is targeted, not an audit. For "is the spec still coherent overall",
     run `specrune-spec-health` first and treat its findings as input.
   - This step also serves pure recall: when the question is only "how did we
     do X last time", stop after the sources answer it — quoting the session
     number inline, folding a load-bearing decision into `prd.md` / `design.md`
     (surface the edit first), promoting a project-wide rule here, or just
     absorbing it. Neither source edits files, and `mem` never pushes anything.
     Skip the search when the context is already in this turn, `prd.md`, recent
     `git log`, or open files — or when you are a sub-agent whose dispatch
     prompt already carries the curated manifests.

   **Before adding a block, check whether the subject already has a retired
   block.** If it does, extend the live block, or replace the retired block's
   body with a pointer and put the new content in the live one — do not open a
   third block beside them. Two blocks on one subject is how a spec starts
   contradicting itself; `anchor-duplicate` and `retired-budget` catch it after
   the fact, but a gate firing is more expensive than checking here.
4. **Read the target file first** — structure, duplicates, the right section.
5. **Write it concrete** — a real example, a `file` + symbol anchor (never a
   line number — see the language guides below), the why, and the contract when
   the mandatory trigger applies. One concept per
   section. Replacing an existing block: write `取代：req:<file>#<slug>`
   (comma-separate several; cross-layer `req:<layer>/<file>#<slug>`) and turn
   the old block into a `req:` pointer or add
   `> 已被 req:<file>#<slug> 取代（<date>）；正文保留为历史。` The label is for
   readers; the `req:` tokens are what the gate checks. The layer's `index.md`
   holds the authoritative form.
6. **Update the index** if you added a section.

The section shape a triggered update must take is in
[references/code-spec-shape.md](references/code-spec-shape.md) — read it when
step 5's mandatory trigger applies (the four conditions listed under "Code-spec
depth is mandatory" above).

When writing references into a spec, read the language guide for the code you
are citing — [references/go.md](references/go.md) for Go, or
[references/typescript.md](references/typescript.md) for TypeScript and
JavaScript. Each covers which reference shapes stay checkable and which rot
(line numbers never locate; symbol assertions are Go-only, other languages pin
facts via `has-count` and project-configured probing).

## Out of scope

A spec is read on every injection. Everything below costs the reader time and
buys nothing, so it belongs somewhere else — or nowhere.

- One-off implementation details and typo-level changes — noise hides the real
  updates.
- Project-wide rules found in one task's history → promote them here (mine the
  evidence with `specrune mem` first).
- **Decision process** — what was tried, rejected, or argued over. A spec states
  what holds now. Keep the reasoning in the session record or the task's
  `design.md`, and leave at most a one-line pointer.
- **Unfixed findings** — "noticed along the way", deferred defects, cleanups for
  later. These become their own task, or a line in `task.json`'s `notes`.
- **Self-reports of absence** — "not yet reviewed", "to be filled", "assumed
  stale". Say what you verified instead; a note about your own uncertainty is
  not a contract.
