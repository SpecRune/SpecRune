---
status: VERIFIED
sources:
  - path: .agents/skills/specrune-update-spec/SKILL.md
  - path: .agents/skills/specrune-update-spec/references/code-spec-shape.md
  - path: .agents/skills/specrune-update-spec/references/targets.md
  - path: .agents/skills/specrune-update-spec/references/recall.md
  - path: .agents/skills/specrune-update-spec/references/mem-cli.md
  - path: .agents/skills/specrune-review/SKILL.md
  - path: .agents/skills/specrune-brainstorm/SKILL.md
  - path: .agents/skills/specrune-brainstorm/references/artifacts.md
  - path: .agents/skills/specrune-brainstorm/references/decomposition.md
  - path: .agents/skills/specrune-spec-health/SKILL.md
  - path: .agents/skills/specrune-before-dev/SKILL.md
  - path: .agents/skills/specrune-meta/SKILL.md
  - path: .agents/skills/specrune-meta/references/customization.md
  - path: .agents/skills/specrune-setup/references/spec-writing.md
  - path: .agents/skills/specrune-setup/references/repository-analysis.md
  - path: core/internal/specrune/agenttext_gate_test.go
    lines: 29-112, 186-200
  - path: core/internal/specrune/agents_consistency_test.go
    lines: 246-299, 369-403
  - path: core/internal/specrune/brainstormcoverage_test.go
    lines: 28-252
  - path: core/internal/specrune/speccheck_gate_test.go
    lines: 608-671
  - path: core/internal/specrune/projectdisabled_skills_test.go
    lines: 12-86
  - path: core/internal/specrune/skilldocs_gate_test.go
    lines: 65-186
revision: a0b0f41d
---

# skill-text-redundancy

All 32 files under `.agents/skills` (106485 bytes) were read in full. Description only; no change is proposed.

## 1. Per-file bytes

`specrune-` prefix omitted; under `references/` only the file name.

```
before-dev/SKILL.md 2761
board/SKILL.md 2736 | board/references: limits.md 1220
brainstorm/SKILL.md 7390 | brainstorm/references: artifacts.md 1143, codex-dispatch.md 1816, coverage-checklists.md 1952, decomposition.md 1835, dispatch.md 1252
break-loop/SKILL.md 2471
finish-work/SKILL.md 4478
meta/SKILL.md 3105 | meta/references: agent-text-budget.md 1302, architecture.md 2472, customization.md 1778, platform-files.md 4297
next/SKILL.md 1962
review/SKILL.md 9647 | review/references: cloud-mirror.md 1561, mutation-proof.md 3498
setup/SKILL.md 7229 | setup/references: repository-analysis.md 2625, spec-writing.md 1748
spec-health/SKILL.md 3272 | spec-health/references: prose-audit.md 4350
update-spec/SKILL.md 8215 | update-spec/references: code-spec-shape.md 8351, go.md 3871, mem-cli.md 1827, recall.md 1681, targets.md 882, typescript.md 3758
```

Total 32 files, 106485 bytes. All LF, no BOM, no HTML comments; the frontmatter of 11 SKILL.md files counts.

## 2. Budget gate

`core/internal/specrune/agenttext_gate_test.go` (17223 bytes).

- Constants (:40): `"skills": {dirs: []string{".agents/skills"}, perFile: 12288, total: 106496}`. `required` is unset (false): a missing directory is skipped, not failed.
- Counted: `classDocs` (:54-88) walks the directory with `filepath.WalkDir`, keeps only paths ending in `.md` (:72) and reads each whole file with `os.ReadFile(p)` (:75, :80); `TestAgentTextBudgets` (:90-112) takes `n := len(d.Content)` (:101) and sums it (:102). Raw bytes: frontmatter, blank lines and indentation included, nothing stripped. (`agentDocBody`, :187-200, strips HTML comments, but only for the placeholder and empty-heading checks.)
- Assertions: non-fatal `t.Errorf` for both — per file `n > class.perFile` (:103-104), total `total > class.total` (:107-108).

```go
40: 	"skills":  {dirs: []string{".agents/skills"}, perFile: 12288, total: 106496},
72: 		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
75: 			b, err := os.ReadFile(p)
101: 			n := len(d.Content)
103: 			if n > class.perFile {
107: 			if total > class.total {
```

106485 / 106496 leaves 11 bytes; the largest file (9647) is far under 12288. The same 32 files in `core/internal/specrune/assets/skills/` and `plugins/claude/skills/` are byte-identical today and test-locked (speccheck_gate_test.go:614, projectdisabled_skills_test.go:61).

## 3. The two known examples

- Example 1 holds. rv:66 and rv:82 (`### Green` item 5) state one rule. rv:82 is a numbered item holding the file's only `specrune task finish` (pinned, agents_consistency_test.go:280), so rv:66 is the removable copy (#4); the pinned `Candidate: green|red` and ``final `Verdict``` remain at rv:23 and rv:146.
- Example 2 holds. rv:19 (`## Sub-agent boundaries`) and rv:117 (end of `## Step 2`) say the same. rv:19 sits in the block pinned at agents_consistency_test.go:267-268, so rv:117 is the removable copy (#5).

## 4. Candidate table

Aliases: us = `specrune-update-spec/SKILL.md`, us/* = its `references/*`; rv, br, sh, bd, meta, fw = the `SKILL.md` of specrune-review, -brainstorm, -spec-health, -before-dev, -meta, -finish-work. Quotes are verbatim except that a hard line wrap (LF plus indent) becomes one space and `\|` is a literal `|`. Bytes = on-disk size of the quoted span; a whole-line deletion frees one more LF per line (plus the blank line of a standalone paragraph), an in-line deletion the leading space or `; `. Tests: 2-4 fragments of 20+ characters from each quote, searched in the 121 `core/internal/specrune/*_test.go` and 81 `core/internal/cli/*_test.go` files; separately, every 30+ character string literal in those 235 files was matched against the skills to find what is pinned. A = same file, not directly pinned. B = SKILL.md against its own `references/` file, which is read on demand.

| # | Where | Quote | Bytes | Duplicate of | Exact or near | Tests |
|---|---|---|---|---|---|---|
| 1 | br:114, first sentence | Lightweight tasks may stay PRD-only. Complex tasks need all three artifacts | 75 | br/artifacts.md:27 "Lightweight tasks may stay PRD-only. Complex tasks need all three artifacts." | exact (`;` vs `.`) | none found |
| 2 | us:14-18 | Controlled promotion may automatically write only a structured decision summary that is cross-task, long-lived, verifiable, currently valid, and has an unambiguous target, conflict result, and supersedes relation. Otherwise prompt instead. Never scan or extract a whole design, write session/mem, or revisit an archived task; a failed write must not block finish/archive. | 371 | us:27-29 "Check the four gates: cross-task, long-lived, verifiable, currently valid. If any gate, … is unclear, stop and prompt."; us:33-35 "Never copy or filter the whole design, … do not block finish/archive." | near (wording; step 4 adds `create ADR/decisions`) | none found; the survivor steps 1-4 are what is pinned |
| 3 | us:60-62 | Trailing `## 附录` / `## Appendix` sections are cut from the injected body and replaced by a one-line pointer, so provenance can stay without costing readers on every injection (see [references/code-spec-shape.md](references/code-spec-shape.md)). | 248 | us:108-111 "… a trailing `## 附录` (or `## Appendix`) heading. Injection cuts that section off and leaves one line pointing at `read <path>:<start>-<end>`" | near | none found; us:58 still links that reference |
| 4 | rv:66 | - **Candidate vs verdict**: the check agent records `Candidate: green\|red`; the main session confirms it and records the final `Verdict: green\|red`. Writing `review.md` is a ledger write, not a code or task-artifact edit. | 221 | rv:82 "It records `Candidate: green`; the main session confirms and records the final `Verdict: green`."; rv:79 "the only permitted write is `review.md`"; rv:148 "Writing `review.md` does not count." | near (`green\|red` vs `green`) | `Candidate: green\|red`, ``final `Verdict``` pinned (agents_consistency_test.go:278-279), both remaining at rv:23, rv:146 |
| 5 | rv:117 | A dispatched check sub-agent uses the task path from its dispatch prompt or curated context; do not run `task current` to discover it. | 134 | rv:19 "Use the task path from the parent's prompt or curated context; do not infer it from `task current` or another session." | near (`dispatch prompt` vs `parent's prompt`; `do not run` vs `do not infer`) | none found |
| 6 | rv:133, last two sentences | Wrap-up (session record, then archive) belongs to `specrune-finish-work`. A check sub-agent reports drift instead of editing specs. | 131 | rv:21 "Do not edit specs. Report drift to the parent …; a passed check hands off to `specrune-finish-work`." | near (rv:21 adds that the parent decides) | none found |
| 7 | sh:12-13 | On request it widens into a prose audit of everything agents read via `references/prose-audit.md`. | 98 | sh:38 "**Audit agent-facing prose through the reference** — … follow `references/prose-audit.md`." | near (lead-in vs step 6) | none found |
| 8 | bd:34, clause | a dispatched sub-agent uses the task path from its parent, never `task current`. | 80 | bd:21 "Do not run `task current` to discover the parent task." | near | survivor pinned: agents_consistency_test.go:374 |
| 9 | rv:79, last sentence | **A round that edited code or artifacts cannot be green.** | 58 | same item: "If it fixed anything outside the ledger, its verdict stays **red** and a fresh round must verify." | near (restatement) | none found |
| 10 | bd:29-30, last sentence | The sub-agent loads its role skill and those named skills. | 58 | bd:23 "Load any additional skills named in your dispatch prompt, not only this role skill." | near | survivor pinned: agents_consistency_test.go:377 |
| 11 | rv:88, clause | for a blocker/major runtime fix it adds the `Proof:` line | 57 | rv:64 "a blocker/major fix that changes runtime behavior needs the fixer's `Proof:` line" | near | none found |

Rows 12-20 are group B. To stay under 12 KB they quote only the opening words (verbatim; `…` marks an omission); each pair was checked word by word.

| # | Where | Opening of quote | Bytes | Duplicate of | Exact or near | Tests |
|---|---|---|---|---|---|---|
| 12 | us:106-121, whole `## Appendix boundary` section (16 lines) | History a reader may need — provenance, long argument, incident quotes — goes under a trailing `## 附录` (or `## Appendix`) heading. … | 918 | us/code-spec-shape.md:117-139, same-named section (1446 bytes), paragraph by paragraph: :119-123↔us:108-111, :125-128↔us:113-115, :129-133↔us:115-117, :134-139↔us:119-121 | near (SKILL version is a subset) | none found; the rule then lives only in the on-demand reference (linked at us:58) |
| 13 | us:137-142, three bold items | **decision process** stays in the session record or `design.md` with at most a pointer; **unfixed findings** become their own task … | 272 | us/code-spec-shape.md:56-61 "Those become their own task, or a line in `task.json`'s `notes`." / "If a fact is unverified, say what you checked" | near | none found (agenttext_gate_test.go:296 is a test fixture, not the skill) |
| 14 | us:129-132 | "How to write the code" belongs in a spec layer; … Spec frontmatter (scope/globs/tags) is display only; … | 262 | us/targets.md:14-16, 18-19 "… as a short checklist that points at specs and never duplicates them." / "… what gets injected is chosen by hand via `implement.jsonl` / `check.jsonl`." | near (near-verbatim) | none found |
| 15 | us/recall.md:35-37 | Skip the search when the context is already in this turn, `prd.md`, recent `git log`, or open files — … | 192 | us:86-88 "… or when a sub-agent's dispatch prompt already carries the curated manifests." | near (one punctuation mark, one possessive) | none found |
| 16 | us/mem-cli.md:3-6, second sentence | Escalate to `mem` only when the question is about **why** a decision was made — … | 239 | us:77-78 "escalate to `mem` only for reasoning"; us/recall.md:18-19 | near | none found |
| 17 | meta:35 | - `.specrune/.template-hashes.json` is management state — a mismatch means "user edited this", … | 158 | meta/customization.md:19-20 "… `specrune update` will ask. Do not hand-edit it." | near | none found |

Also checked word by word, listed without quotes: us:43-46 (260 bytes) against us/code-spec-shape.md:22-23, 31-32, 53-55; br:53-54 (129) against br:61-62 and br/decomposition.md:3-10; setup/spec-writing.md:10 (78) against setup/repository-analysis.md:32-33. All near, none pinned.

## 5. Uncertain

Locations only, not re-checked word by word; not conclusions.

- us/recall.md:18-19 opens with a clause verbatim from us:77-78, but it is the head of a longer sentence.
- br:17-19 (212 bytes) vs br:74-75, br:79-80; rv:64 vs rv/references/mutation-proof.md:9-28; meta:33, 34, 36, 37 vs meta/references/architecture.md:11-15, 53-54 and customization.md:11: same intent, but the wording differs or each side keeps details the other lacks.
- us/go.md vs us/typescript.md (go:11-15≈ts:10-15, go:29-33≈ts:29-33, go:53-58≈ts:44-48): near-verbatim, but each is the entry point for its language.
- fw:11-12↔fw:34-35, board:24↔board:27-28, board:11-12↔board/references/limits.md:12-13, setup:83-84↔setup:81, us:125-128↔us/targets.md:5-12: looser restatements or prose against a table.

## 6. Excluded

- Project-gate line (9 skills): a gate, pinned (projectdisabled_skills_test.go:20, skilldocs_gate_test.go:145).
- rv:20 / bd:22 and both `## Dispatch note` blocks: role boundaries, each pinned where it stands (agents_consistency_test.go:269, :372-377).
- br:135-136 matches br/references/coverage-checklists.md:31-32 closely, but `not-applying` occurs nowhere else in the `## Convergence gates` section; brainstormcoverage_test.go:78-81 would fail.
- Promotion criteria in four skills (br:106-110, rv:127, fw:41-48, us:27-29): brainstormcoverage_test.go:196-212 requires a copy in each.

## 7. Totals

4039 bytes in all: exact 75 (1 row), near 3964 (19 rows). Group A 1531 (11 rows), group B 2508 (9 rows).
