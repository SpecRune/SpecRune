---
name: specrune-brainstorm
description: Turn a request into requirements and planning artifacts during Phase 1. Use when a new feature or unclear requirement arrives, when prd.md is missing or stale, before specrune task start, or when the user asks to brainstorm or refine scope.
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

## Coverage taxonomy

Before leaving planning, walk every class below and mark it **covered**,
**partial**, or **missing**. A class the repo cannot answer is question
material: rank the partial/missing classes by impact × uncertainty, ask about
the highest first, and keep accounting for whatever stays open.

1. **Goal & scope** — the outcome, who it serves, and what is explicitly out.
2. **Domain & data** — the objects, their fields, ownership, and lifecycle.
3. **Interaction & states** — states, transitions, and what the user can do
   from each.
4. **Non-functional quality** — performance, reliability, security, cost.
5. **Integration & dependencies** — upstream/downstream contracts, versions,
   and how a failing dependency behaves.
6. **Edge cases & failure handling** — empty/boundary/large input, partial
   failure, retry, rollback, recovery, concurrency.
7. **Constraints & trade-offs** — compatibility, deadlines, budget, and what
   we accept paying for it.
8. **Completion signals** — how we know it is done and correct.

A class is not covered just because nobody asked about it.

## Implicit requirements sweep

Walk this list line by line and judge each one **applied / not-applying /
deferred**; never leave a line silent.

- data that must survive a crash without loss or duplication
- sensitive or personal data handling rules
- permissions and who is allowed to do what
- audit trail — who changed what, and when
- what the user sees when something fails
- who depends on current behavior, and the compatibility guarantees
- accessibility, localization, or compliance obligations

`applied` becomes a requirement, `not-applying` gets a one-line reason, and
`deferred` becomes an Open Question with a safe default value.

## Planning flow

1. Capture the request and initial known facts in `prd.md`.
2. Inspect available evidence before asking questions: code, tests, fixtures,
   configs, docs, existing specs, related tasks and research files,
   `specrune session log --grep "<topic>"`, and
   `specrune mem search "<topic>"` (load `specrune-session-insight` to pick
   between the two). When the investigation exceeds the research trigger lines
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
   "what was it asked".
   For Codex, use `specrune dispatch <slug> --codex [--task <ref>]`.
   Only launch the research agent after dispatch succeeds, and include the
   confirmed expected task path in its assignment. A mismatch is a stop:
   do not bypass the check with a different identity or switch tasks automatically.
   Do not switch the parent binding before the child's startup check. The child
   compares its Hook task with the expected path and stops on mismatch.
   `task start` binds and activates a task; it may advance planning/canceled to
   in_progress, so do not use it as an automatic repair during planning research.
3. Sort findings into: confirmed facts / product intent still needed / scope
   or risk decisions still needed / likely out-of-scope items. Walk the
   **Coverage taxonomy** and the **Implicit requirements sweep** here.
4. If a user-owned decision remains → ask the single highest-value question,
   with your recommendation and the trade-off, then stop. No implementation
   work in the same turn.
5. After each answer → update `prd.md`, recompute the decision inventory, and
   repeat from step 2.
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
  acceptance criteria, out of scope, blocking open questions.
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

The final summary shows Goal, In Scope, Out of Scope, Acceptance Criteria,
Key Decisions, Risks / Deferred items, and artifact status.
