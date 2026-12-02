# Review ledger — term blocks (`{#term-<word>}`)

Scope: `feature/term-blocks` working tree vs `master` (1a7dd2eb); 17 files, +159/−7.
Task: `.specrune/tasks/12-02-term-blocks/`. The ledger was kept in the worktree's
git dir while the change had no task; it moved here when the task was opened.

## Findings

### F1 · major · core/internal/specrune/assets/skills/specrune-spec-health/SKILL.md:3
Evidence: the skill gained a sixth process step ("Check the vocabulary last") and a
`Term drift` signal row, but its `description` still reads
`contradictions, stale assertions, unpaged concepts, missing cross-refs, data gaps`.
`.specrune/spec/guides/skill-docs-package.md` K2 requires the description to state
*what the skill does*; K3 calls the description the only auto-wake surface. A request
like "检查术语漂移" matches no trigger word, so the new capability is reachable only
by hand.
- R1 open.
- Fix1 fixed: description now reads `… unpaged concepts, term drift, missing cross-refs,
  data gaps. Use for 规范体检/规范健康度检查/术语漂移检查 …` (262 bytes) in all three copies.
- R2 verified: the three copies are byte-identical (three-copy identity gate passes) and
  the new Chinese trigger word is now matchable.
- R3 corrected: the two R2 events above do not describe `226d004b`. On that commit the
  description is byte-identical to `master` (244 bytes, no `term drift`, no `术语漂移检查`),
  and `git log --all -S "术语漂移检查" -- '*specrune-spec-health/SKILL.md'` matches nothing.
  Fix1 was recorded, not applied; F1 reopens.
- R3 fixed: description now reads `… unpaged concepts, term drift, missing cross-refs,
  data gaps. Use for 规范体检/规范健康度检查/术语漂移检查 …` (275 bytes) in all three copies.
  Pending a fresh check.
- R3 fixed (review F2): the derivation command `rg '\{#term-'` matched prose that quotes the
  syntax — `.specrune/spec/write-time-conflict.md:39` and `.specrune/spec/index.md:31` came
  back as "terms" though neither is a block. Now `rg -n '^#{2,4} .*\{#term-'` in
  `specrune-spec-health/SKILL.md` step 6, `code-spec-shape.md`, and `prd.md`.
- R3 fixed (review F3): `code-spec-shape.md` placed terms at `spec/<pkg>/<layer>/` with no
  layerless case; now `spec/<pkg>/<layer>/` when layers exist, `spec/<pkg>/` when they do not.
- R3 fixed (review F4): `specrune-update-spec/SKILL.md` dangling `Writing a term block,` and
  the unscoped `somewhere`; now "When the block is a term … search for each one … appears
  nowhere in this repository". Added the cross-file `anchor-duplicate` blind spot to
  `code-spec-shape.md`.

### F3 · minor · core/internal/specrune/assets/skills/specrune-update-spec/references/code-spec-shape.md:44
Evidence: three carriers disagree on the `Avoid` line. `code-spec-shape.md` calls it
"The `Avoid` line" (English label, reads as required), its own example writes
`**避用**（`Avoid`）`, and `specrune-spec-health` step 6 says "the synonyms each one
forbids" (no label at all). No gate parses it, so the divergence is invisible.
- R1 deferred: no gate reads the label; the convention is stated well enough in the
  example. Revisit only if a downstream skill starts parsing it.

### F4 · nit · core/internal/specrune/assets/skills/specrune-update-spec/SKILL.md:142
Evidence: the new `domain term → …` line is 103 columns while the file otherwise wraps
near 80 (existing exceptions: line 3 description 236, line 8 project gate 135). In
`code-spec-shape.md` the new `## Naming a concept` section sits between "What never
belongs in a block" and "Appendix boundary", splitting block shape → appendix → length.
- R1 deferred: cosmetic; both are prose-only.

### F5 · major · .specrune/spec/write-time-conflict.md:38 vs specrune-spec-health/SKILL.md:25
Evidence: the new `Term drift` row reports "one name carrying two meanings across a
seam" while the row directly above the new one lets `同词、异题` pass. The same
phenomenon is 放行 at write time and 漂移 at health time; `index.md:31` keeps only the
放行 half, and `code-spec-shape.md:65-67` takes the health side ("a word the team uses
in one sense and the code in another"). Nothing draws the boundary, so the first
false positive discredits the criterion it is meant to protect.
- R4 fixed: R2 splits into `同词、异题（两处语境互不相干）| 放行` and
  `同词、同域两义（同一 seam 两侧各指一个实体）| 漂移`; `index.md:31-32`, the health
  row and step 6, and `code-spec-shape.md` say the same thing. The reverse-drift fix
  is "give each side its own name", not "ban the word".

### F6 · minor · prd.md:9, PR body
Evidence: the rationale rejects `glossary.md` because "未进清单的文件对模型不可见", but a
`{#term-<word>}` block also lives in a spec file that needs a `implement.jsonl` entry.
The advantage is sharing one noding with the rule that owns the concept — probability,
not necessity.
- R4 fixed: reworded to "共享同一次点名" in `prd.md:9-11` and the PR body.

## Promote

`Promote: 写入前的逐条判定表补一行「同概念、异名 → 归一」 → write-time-conflict.md#write-time-contract`
— the term convention is cross-task, long-lived, and has an unambiguous target: the R2
table in `{#write-time-contract}` (same table `index.md:29-38` restates). A conflict
search over `.specrune/spec/**` for 术语/词汇/glossary/ubiquitous returns 0 hits, so the
write is clean. `TestSpecCheckGateWriteTimeConflictConventionMatchesSkill` is the
existing precedent for pinning skill ↔ spec on this exact discipline. Left unwritten by
this round on purpose.
- Written between rounds, verified in R2: new row `| 同概念、异名 | **漂移** | **归一**：写成
  `{#term-<word>}` 块，`Avoid` 行列出要禁用的拼法；他处改用这一个名字 |` in
  `.specrune/spec/write-time-conflict.md` `{#write-time-contract}`, plus the one-line
  restatement in `.specrune/spec/index.md:31-33`.

## Rounds

### Round 1 — 2026-12-01
Diff: working tree vs master (15 files, +156/−6)
Reviewer: specrune-review (main session)
Candidate: red
Verdict: red
New: F1, F3, F4
Verified: none
Notes: `go build ./...`, `go vet ./internal/specrune/`, `go test ./internal/specrune/
-run 'Skill|SpecCheck|Gate'` all pass, including the three-copy identity gate and the
description budget test. `specrune specs --check` passes (115 doc examples, no dangling
refs, no orphans). No `{#term-` anchor collides with an existing slug.

### Round 2 — 2026-12-01
Diff: working tree vs master (17 files)
Reviewer: specrune-review (main session, fresh pass from the ledger)
Candidate: green
Verdict: green
New: none
Verified: F1
Notes: fix round edited the description in three copies and added the R2 row to
`write-time-conflict.md` + its restatement in `index.md`. Fresh checks: `go build ./...`
and `go vet ./internal/specrune/` exit 0; `go test ./internal/specrune/ -run
'Skill|SpecCheck|Gate'` ok 22.8s; `go test ./internal/specrune/ -run
'WriteTime|SpecCheckGate|Skill'` ok 13.6s; `specrune specs --check` exit 0, 53 files /
708.1 KB / 10590 lines, no dangling refs, no orphans. F3 and F4 stay deferred.

### Round 3 — 2026-12-02
Diff: working tree vs `226d004b` (17 files)
Reviewer: external review (PR 146)
Candidate: red → green after fixes
Verdict: green
New: F1 reopened (R2 record did not match the commit), F2, F3b, F4b
Verified: F1
Notes: `226d004b` still carried the old 244-byte description, so the R2 "verified" line
described a fix that was never applied; the term-drift capability stayed unreachable by
auto-wake. Fixes: description 275 bytes in three copies; derivation narrowed to heading
lines (`rg -n '^#{2,4} .*\{#term-'`) after the old one matched prose in
`write-time-conflict.md:39` and `index.md:31`; layerless placement for `spec/<pkg>/`;
`anchor-duplicate` cross-file blind spot written down; `update-spec` wording fix.
Checks: `go build ./...`, `go vet`, `go test ./internal/specrune/ -count=1` (ok 91.2s),
`specs --check` exit 0.

### Round 4 — 2026-12-02
Diff: working tree vs `4b7ccd8e` (6 files)
Reviewer: external review (hand-off, design pass)
Candidate: green → green after fixes
Verdict: green
New: F5, F6
Verified: F5, F6
Notes: the dimensions tested were the schema's own, not this pass's: does the new rule
contradict an existing one (F5), and does the stated rationale hold (F6). F5 is the
one that matters — a criterion that reports what its own write-time table clears will
be ignored. Checks: `go build ./...`, `go vet ./internal/specrune/`, `go test
./internal/specrune/ -count=1`, `specs --check`, three-copy SHA256.

### Round 5 — 2026-12-02
Diff: working tree vs `12193175` (10 files)
Reviewer: external review (design + agent-utility pass)
Candidate: green → green after fixes
Verdict: green
New: F7, F8, F9, F10, F11, F12
Verified: F7, F8, F9, F10, F11, F12
Notes: measured against "would an agent actually read this and act", not against the
schema. Four of the six came from the derivation command: a hand-written
`rg -n '^#{2,4} .*\{#term-'` copied into six skill files and the prd is a second
approximation of `speccheck.go`'s own heading/anchor parse, and F2 was it already
answering wrong. F7/F8 are the same class in prose — both promised discovery the
mechanism does not do.

- F7 · major · code-spec-shape.md:83 — `cannot fall out of sync` reads as "the
  listing is enforced". It is current whenever it runs; nothing makes it run. Fixed:
  `current whenever it runs — the failure mode is that it runs only when a step says
  to`.
- F8 · major · specrune-spec-health/SKILL.md:41 — `read the synonyms … against the
  rest of the tree` implies the pass finds aliases nobody recorded. Fixed: run
  `specs --terms`, audit each `Avoid` spelling where it still appears, and `it audits
  the entries that exist, it does not discover a synonym nobody wrote down, so an
  empty result means "nothing was recorded", not "nothing drifted"`.
- F9 · major · six skill copies + prd.md — the `rg` pattern is a second parser and a
  downstream liability: the rule can change only by editing seven files, and a repo
  with a different anchor rule gets a silently wrong answer. Fixed: `specs --terms`
  (`core/internal/specrune/terms.go`, `context.go:specsTerms`), a read-only
  projection over the same parse as `specs --check`, printing
  `file:line<TAB>slug<TAB>heading<TAB>avoid`; `--json` emits `{"terms":[…]}`. Skills
  now name the command.
- F10 · major · the whole convention — nothing said what the mechanism does *not* do.
  Fixed: `mechanism prevents reuse of a listed spelling, does not discover a new one;
  when the word is missing, ask` in code-spec-shape, spec-health step 6, and
  `.specrune/spec/write-time-conflict.md` `{#naming-drift}`.
- F11 · minor · `--terms` scope — it reads the whole `.specrune/spec/` tree (a probe
  term in `guides/` was listed), but a commit message, a code comment, or a doc
  outside the spec tree is not. Fixed: stated in the three places above rather than
  widened (widening means editing every file type the tool does not own).
- F12 · minor · `term-` is a convention prefix, not a reserved namespace;
  `## 条款 {#term-limits}` is reported as a term. Fixed: stated, and pinned by
  `TestListTermsTakesPrefixLiterally` so the cost cannot regress silently.
Checks: `go build ./...`, `go vet ./internal/specrune/ ./internal/cli/`,
`go test ./internal/specrune/ ./internal/cli/ -count=1` (ok 96.4s / 211.9s),
`specs --check` exit 0 (53 files / 709.1 KB / 10603 lines / 101 examples),
three-copy SHA256 (spec-health `DD3A664E…`, code-spec-shape `05970650…`).
Self-caught while landing: `TestSpecCheckGateRepoGoCommentsAreGreen` failed on
`req:consistency#term-blocks` (anchor does not exist) → spec anchor `{#naming-drift}`
added and both comments repointed; `TestJSONCheckpointTableMatchesSource` failed on
the unregistered `context.go:specsTerms#1` → table entry added, counts 38→39 / 35→36,
`cli-command-surface.md:33,352` updated with them.

## Follow-ups

- **Zero real term blocks.** This repo has no `{#term-<word>}` block, so every run of
  `specs --terms` exercises the empty branch. The parser is covered by unit tests
  (fenced examples skipped, line number, `Avoid` text); the convention's actual
  payoff stays unmeasured until a block exists. Seeding is a separate task, not part
  of this PR: the choice of canonical spelling is a product decision per concept.
- **Candidate pairs measured 2026-12-02** over `.specrune/spec/**`
  (`rg -c` sums): 闸门 80 / 门禁 33; 墓碑 14 / 退役块 10; 取代 25 / supersede 3;
  候选 29 / candidate 4; spec 850 / 规范 81. The first two read as one concept under
  two spellings; the bilingual pairs are likely deliberate and would need an explicit
  ruling before a block is written. Do not seed mechanically — a wrong `Avoid` line
  forbids a word the repo means to keep.
- **No eval yet.** Whether an agent actually runs `specs --terms` in a health pass is
  untested. The gate suite is green and still missed F1 for two rounds, which is the
  argument for an eval rather than another assertion.
