---
name: specrune-brainstorm
description: Turn a request into requirements and planning artifacts during planning. Use when a new feature or unclear requirement arrives, when prd.md is missing or stale, before specrune task start, or when the user asks to brainstorm or refine scope.
---

# specrune-brainstorm

## Planning contract (non-negotiable)

- A request to build, implement, fix, refactor, or "go ahead" is not approval
  to leave planning. Task-creation consent is not implementation approval
  either.
- For every non-trivial task, the user must respond at least once after the
  initial request before implementation begins. If no clarification is needed,
  that response must approve the final planning summary below.
- While any user-owned product, scope, UX, compatibility, risk, or acceptance
  decision remains unresolved: end the turn with exactly one highest-value
  question; do not edit product code or run `specrune task start`.

## Evidence rule (non-negotiable)

If a question can be answered by exploring the repository — code, tests,
configs, docs, existing specs, task history, past sessions — explore instead
of asking. Ask only for product intent, preference, scope, risk tolerance, or
decisions inspection leaves ambiguous. Existing patterns are recommendation
evidence, not decisions.

## Preconditions

Use this skill after task-creation consent, when the user is ready to enter
planning. If no task exists yet:

```bash
specrune task create "<short task title>" --slug <ascii-slug> --description "<one-line summary>"
```

Title, slug and description are all required — `create` rejects blanks.
`--slug` takes ASCII letters, digits and hyphens. `create` scaffolds `prd.md`;
fill in your current understanding before asking follow-up questions.

## Decomposition decision (gate, not advice)

`specrune task start` refuses a task that has no children, no
`decompose_reason`, and fails the complexity threshold. The threshold is
structural: **more than 5 checkboxes under `## 验收标准`** (or
`## Acceptance Criteria`) or **more than 3 list items under `## 交付物`** (or
`## Deliverables`). Parsing failure counts as zero and never blocks — but the
reason is required either way. Both numbers can be overridden per task with
`task set-meta <task> decompose_threshold "<acc>/<del>"`.

Decide before writing `prd.md`, and pick exactly one of three shapes:

| Shape | When | How |
|---|---|---|
| One task | Slices are not independently acceptable, or there are none | Write the reason: `specrune task set-decompose <task> "<why one task finishes this>"` |
| Parent + children, ordered | Slices relate: one cannot be accepted before another | Create the parent, then each child with `--parent`; add `--depends-on` for the ordering |
| Siblings, no parent | Slices are unrelated and independently acceptable | Create each on its own — no `--parent`, no `--depends-on` |

```bash
# parent + ordered children (the parent carries the goal and the dependency graph)
specrune task create "<parent title>" --slug <ascii-slug> --description "<total goal>"
specrune task create "<slice A>" --slug <slice-a-slug> --description "<slice A>" --parent <parent-dir>
specrune task create "<slice B>" --slug <slice-b-slug> --description "<slice B>" --parent <parent-dir> --depends-on <parent-dir>/slice-a

# unrelated slices: two independent tasks, same origin, no link
specrune task create "<slice A>" --slug <slice-a-slug> --description "<slice A>"
specrune task create "<slice B>" --slug <slice-b-slug> --description "<slice B>"
```

- `--depends-on` takes the **directory name** (e.g. `10-25-slice-a`), repeatable
  or comma-separated, and only siblings under the same `--parent`.
- `canceled` does not satisfy a dependency. A child that depends on an abandoned
  slice stays blocked on purpose: re-decide it, do not let it start.
- A parent is a container: `task finish` on it is refused while any child is not
  `completed`. Once the children are filed, `specrune task next <parent>` is the
  loop's entry point — it lists children whose dependencies are all met.

## Coverage checklists

Before leaving planning, walk every class of the **Coverage taxonomy** and every
line of the **Implicit requirements sweep** — open
[references/coverage-checklists.md](references/coverage-checklists.md) now, they
are the checklists you apply at the "Coverage checklists" step of the planning
flow.

## Planning flow

1. Capture the request and initial known facts in `prd.md`.
2. Run the **Decomposition decision** above before writing requirements. Record
   the verdict: children created, or one `decompose_reason` on the task. A PRD
   that grows past the threshold after this point needs the decision revisited —
   `task start` will refuse it.
3. Inspect available evidence before asking questions: code, tests, fixtures,
   configs, docs, existing specs, related tasks and research files,
   `specrune session log --grep "<topic>"`, and
   `specrune mem search "<topic>"` — update-spec step 3 holds the two-sources
   table for picking between them and reading the results. When the investigation exceeds the research trigger lines
   — five or more files to read, answers outside the repository, or reading
   that would crowd out this session's context — dispatch a `specrune-research`
   sub-agent and bring its conclusions back before continuing the question
   loop. Split an oversized question into smaller ones, one dispatch each;
   they can run in parallel. Before each dispatch, run
   `specrune dispatch <slug>`. It records the **compiled context list**
   (`.dispatch/<slug>.json`) — the spec entries injected, the `priorityPkgs`,
   and the candidates that were cut — the ledger its evidence card answers
   to. It does **not** record your prompt: the sub-agent's task text comes
   from the dispatch call, so the ledger answers "what did it read", never
   "what was it asked". On a Codex host, read
   [references/codex-dispatch.md](references/codex-dispatch.md) before the
   first dispatch: Codex adds a same-task check and a required `--codex` flag.
3. Sort findings into: confirmed facts / product intent still needed / scope
   or risk decisions still needed / likely out-of-scope items. Apply the two
   checklists above here, using the taxonomy and sweep from
   [references/coverage-checklists.md](references/coverage-checklists.md). If
   the findings widen the scope past the decomposition threshold, go back to
   the decision in step 2 before continuing.
4. If a user-owned decision remains → ask the single highest-value question,
   with your recommendation and the trade-off, then stop. No implementation
   work in the same turn.
5. After each answer → update `prd.md`, recompute the decision inventory, and
   repeat from step 3.
6. When no user-owned decision remains → create or update `design.md` and
   `implement.md` for complex tasks.
7. Run the convergence gates below.
8. Present the final planning summary and stop. Do not run
   `specrune task start` or edit product code in the same turn.
9. Only a subsequent user message that explicitly approves that summary
   authorizes `specrune task start` and implementation. If the artifacts
   change materially after approval, repeat the final review.

## Question rules

One question per message: the decision needed, why it matters, your
recommended answer, and the trade-off of choosing differently. Do not ask
process questions ("should I search?") — do the evidence work directly.
Recommendations are not default selections: never choose a product decision
on the user's behalf just because they asked for implementation. When evidence
plus the request already resolve everything, go straight to the final summary
— which still requires explicit approval. Intent questions ("what are you
actually trying to achieve here?", "even if it runs, what would make this
delivery a failure?") are asked **open-ended**: do not hand the user an option
menu that anchors them to your framing. "Recommendation plus trade-off" is for
decisions with genuinely mutually exclusive options, not for discovering
intent.

## Artifact rules

- `prd.md` — goal and value, confirmed facts, requirements, checkable
  acceptance criteria, out of scope, blocking open questions. The complexity
  gate counts structure, so the two headings must be exactly `## 验收标准` (or
  `## Acceptance Criteria`) and `## 交付物` (or `## Deliverables`), each
  followed by list items: `- [ ]` checkboxes for acceptance criteria, plain
  `-` / `1.` items for deliverables. A different heading means zero, and zero
  means the threshold never fires.
- `design.md` (complex tasks) — architecture and boundaries, data flow and
  contracts, compatibility/migration notes, trade-offs, rollback considerations.
  One section must be headed exactly `## 备选方案` (or `## Alternatives
  considered`): what was rejected, and why. The heading carries the anchors and
  nothing else; put the reasons in that section's body. `specrune task start`
  refuses a design.md without it.
- `implement.md` (complex tasks) — ordered checklist, validation commands,
  risky files / rollback points, pre-start checks. It does **not** replace the
  manifests.

Lightweight tasks may stay PRD-only. Before `specrune task start`, complex
tasks need all three artifacts, and both manifests need at least one real
spec/research entry:

```bash
specrune task add-context <task> implement <spec-or-research-file> "<reason>"
specrune task add-context <task> check <spec-or-research-file> "<reason>"
specrune task list-context <task>
```

`specrune task start` refuses an empty manifest (every sub-agent would run with
zero spec context) unless you pass `--allow-empty-context`.
## Convergence gates

Before presenting the final summary, verify:

- user outcome, product value, and in-scope / out-of-scope behavior are explicit
- the Decomposition decision is recorded: the parent and children exist, or the
  task carries a `decompose_reason` — `task start` refuses the task otherwise
- acceptance criteria describe observable outcomes
- user-owned product / scope / UX / compatibility / risk decisions are resolved
- blocking open questions are empty and anti-goals are explicit: even if it
  runs, what would make this delivery a failure
- technical unknowns are researched (a `specrune-research` dispatch satisfies
  this) or deferred without changing MVP behavior
- `prd.md` passed a convergence pass: repeated facts collapsed, resolved
  temporary sections folded in, no lost file:line anchors, decisions, or
  acceptance mappings
- every `## Coverage taxonomy` class is covered or explicitly deferred, with
  each deferred item recorded in `## Open Questions` or `## Out of Scope`
- the `## Implicit requirements sweep` was walked row by row, each row marked
  applied / not-applying / deferred — no silent blanks

Both checklists live in [references/coverage-checklists.md](references/coverage-checklists.md);
the gates above are the same list restated as pass/fail.

The final summary shows Goal, In Scope, Out of Scope, Acceptance Criteria,
Key Decisions, Risks / Deferred items, and artifact status.
