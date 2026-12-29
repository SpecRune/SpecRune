# Review ledger

## Findings

### F1 · blocker · core/internal/specrune/assets/skills/specrune-review/SKILL.md
Evidence: Round 1 `requirements` blocker and `engineering` major agree: the initial rewrite compressed the default single-check skill and dropped existing rules (decision-promotion qualifiers, test-without-test severity, scope omissions/caller-side workaround, executable cross-layer criteria, online task-doc usage, out-of-scope next-step guidance, inline final-green preference). This violates the acceptance requirement to keep default small-task flow and wording unchanged.
- R1 open: restore all prior single-check rules while retaining the fan-out mode within the text budget.
  Fix1 fixed: restored the original single-check skill text byte-for-byte and appended only a short pointer to Phase 2 R8; fan-out protocol stays in the spec/workflow/templates without losing prior rules (needs a fresh round)
  R2 verified: original single-check rules intact; two copies byte-identical; skill points to R8.

### F2 · major · core/internal/specrune/scaffold.go
Evidence: Both Phase 2 workflow templates (native and tdd) describe fan-out dispatch but never tell the main session to assign every existing `open`/`fixed` finding to exactly one lead lens, although the review skill and phase2-review spec require it. Without allocation, old findings can be skipped or duplicated.
- R1 open: add the old-finding allocation step to both templates and installed workflow, and guard it.
  Fix1 fixed: added `assign every existing open/fixed finding to exactly one lead lens` to both workflow templates and installed workflow; workflow guard now asserts it (needs a fresh round)
  R2 verified: allocation instruction present in native/tdd templates and installed workflow, guarded by workflow test.

### F3 · major · plugins/pi/src/extension.ts
Evidence: `.specrune/spec/subagents.md` says the injected dispatch brief contains the fan-out read-only check rule, but Pi `dispatchBrief()` still only mentions research parallelism. The spec claim and code drift, and Pi main sessions see no new dispatch guidance.
- R1 open: update the Pi dispatch brief (both role branches) and add a CLI bridge assertion, or align the spec if the brief is intentionally excluded.
  Fix1 fixed: added fan-out read-only guidance to the shared Pi dispatch logistics (both role branches), synced the installed extension copy, and extended the CLI bridge guard (needs a fresh round)
  R2 verified: Pi source and installed copy match; bridge guard asserts the fan-out logistics.

### F4 · minor · core/internal/specrune/assets/skills/specrune-review/SKILL.md
Evidence: The fan-out lens table omitted `decision promotion` from `requirements`, although phase2-review and the design assign it there. The mandatory checklist item had no explicit lead lens.
- R1 open: add decision promotion to the requirements lead coverage.
  Fix1 fixed: added `spec sync/decision promotion` to the `requirements` lead row in Phase 2 R8 and asserted the lens duties in guards (needs a fresh round)
  R2 verified: requirements lens includes decision promotion and paired guard assertions.

### F5 · minor · .specrune/tasks/12-29-parallel-subagent-efficiency/prd.md
Evidence: PRD Coverage taxonomy still says cross-task parallel implementation is an open question, contradicting the resolved Open Questions and Out of Scope sections.
- R1 open: mark Goal & scope covered with the confirmed single-task read-only scope.
  Fix1 fixed: updated PRD Coverage taxonomy to covered and removed the stale pending-orchestration statement (needs a fresh round)
  R2 verified: PRD taxonomy matches resolved Open Questions and Out of Scope.

### F6 · minor · core/internal/specrune/agents_consistency_test.go
Evidence: New guard assertions only check generic lens names and boundary tokens, not that `requirements` and `engineering` each carry their assigned checklist duties; an empty lens table could still pass.
- R1 open: assert key duty keywords for each lens and the main workflow old-finding allocation.
  Fix1 fixed: Go guards now assert phase2 lens duties and workflow old-finding allocation; four host tests retain their fan-out boundary assertions (needs a fresh round)
  R2 verified: lens duties and allocation assertions present; host package tests pass.

### F7 · minor · .specrune/spec/subagents.md:101
Evidence: Round 2 both lenses flagged a dangling reference: the fan-out role boundary says to work from the `specrune-review` lens table, but the restored skill carries only the original single-check checklist plus a pointer to Phase 2 R8; the actual lens responsibilities live in `phase2-review.md` R8. Line 105 also calls the skill the sole authority for green, while fan-out report/verdict rules are in R8.
- R2 open: point the role boundary and authority note to `phase2-review` R8, while preserving the skill as single-check ledger/candidate authority.
  Fix1 fixed: `subagents.md` now points the fan-out role boundary to `phase2-review` R8 and distinguishes single-check skill authority from fan-out R8 authority (needs a fresh round)
  R3 verified: fan-out role boundary and authority note point to phase2-review R8.

### F8 · minor · core/internal/specrune/agents_consistency_test.go:301
Evidence: Round 2 engineering noted the new duty assertions search the whole `phase2-review.md` for generic terms, so swapping `requirements` and `engineering` responsibilities would still pass. The guard does not bind duties to the right lens.
- R2 open: assert paired lens responsibility phrases instead of isolated keywords.
  Fix1 fixed: guards now assert whitespace-normalized paired `requirements` / `engineering` responsibility phrases from phase2-review R8 instead of isolated keywords (needs a fresh round)
  R3 verified: paired duty assertions bind each role; swapping duties would fail.

### F9 · major · .specrune/spec/phase2-review.md:119
Evidence: Round 3 requirements found the invalid-round path conflates availability failures with integrity failures: missing/failed/timed-out/partial lens and “lens wrote files or diff changed” are followed by one fallback sentence allowing retry, a single-check rescue of the same round, or red/rerun. PRD requires a diff change during dispatch to invalidate the round and rerun, and only a complete fresh round can be green. As written, a contaminated/changed round could be rescued by one single check in the same round. The same ambiguity appears in both workflow templates and installed workflow.
- R3 open: split availability recovery (retry missing lens or single-check fallback for the same frozen diff) from integrity failure (edited file or changed diff records red, discards results, and requires a new fresh round); add guards.
  Fix1 fixed: split the failure paths in phase2-review R8, both workflow templates, installed workflow, and design; added guards for invalidating the round, discarding results, and forbidding same-round single-check rescue (needs a fresh round)
  R4 verified: availability vs integrity failures are distinct across R8, both templates, installed workflow, and design; F9 guards pass.

### F10 · minor · core/internal/specrune/workflow_consistency_test.go:263
Evidence: Round 4 requirements confirmed F9 fixed in all texts, but found the guards lock only the integrity-failure branch (`invalidates the round`, `discard the results`, same-round rescue ban). Template/spec availability recovery (`missing, failed, timed-out or partial lens`, retry/fallback) could be deleted without a failing test, leaving the other half of the downgrade path unguarded.
- R4 open: add template and R8 assertions for the availability-failure branch.
  Fix1 fixed: workflow guard now asserts availability-failure wording in both templates (`missing, failed, timed-out or partial lens`, retry, single-check fallback) and R8 spec (`不能判绿`, retry missing lens, single-check completion) (needs a fresh round)
  R5 verified: availability-failure assertions pass for native/tdd templates and R8.

## Rounds

### Round 1 — 2026-12-29
Mode: fan-out (requirements, engineering)
Diff: working tree vs HEAD
Lenses:
- requirements: LensCandidate: red
- engineering: LensCandidate: red
Candidate: red
Verdict: red
New: F1, F2, F3, F4, F5, F6
Verified: none

### Round 2 — 2026-12-29
Mode: fan-out (requirements, engineering)
Diff: working tree vs HEAD
Lenses:
- requirements: LensCandidate: red
- engineering: LensCandidate: green
Existing findings: F1 verified, F2 verified, F3 verified, F4 verified, F5 verified, F6 verified
Candidate: red
Verdict: red
New: F7, F8
Verified: F1, F2, F3, F4, F5, F6

### Round 3 — 2026-12-29
Mode: fan-out (requirements, engineering)
Diff: working tree vs HEAD
Lenses:
- requirements: LensCandidate: red
- engineering: LensCandidate: green
Existing findings: F7 verified, F8 verified
Candidate: red
Verdict: red
New: F9
Verified: F7, F8

### Round 4 — 2026-12-29
Mode: fan-out (requirements, engineering)
Diff: working tree vs HEAD
Lenses:
- requirements: LensCandidate: green
- engineering: LensCandidate: green
Existing findings: F9 verified
Candidate: red
Verdict: red
New: F10
Verified: F9

### Round 5 — 2026-12-29
Mode: fan-out (requirements, engineering)
Diff: working tree vs HEAD
Lenses:
- requirements: LensCandidate: green
- engineering: LensCandidate: green
Existing findings: F10 verified
Candidate: green
Verdict: green
New: none
Verified: F10
