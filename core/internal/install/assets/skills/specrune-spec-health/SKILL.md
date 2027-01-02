---
name: specrune-spec-health
description: On-demand semantic health review of .specrune/spec — contradictions, stale assertions, unpaged concepts, term drift, missing cross-refs, data gaps. Use for 规范体检/规范健康度检查/术语漂移检查, before a rewrite, or periodically. NOT a CI gate. Also audits agent-facing prose a test or linter could hold — agent 文本审核, 散文换测试.
---

# specrune-spec-health

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

An on-demand read of the spec tree for semantic problems the mechanical gate
(`specrune specs --check`) cannot see: things that exist but are wrong,
contradictory or missing. On request it widens into a prose audit of everything
agents read via `references/prose-audit.md`.

Not a CI gate: semantic judgement has false positives by construction. Output is
a per-item, human-auditable report; it never changes an exit code.

## What to look for

| Signal | Shape |
|---|---|
| Contradiction | the same contract stated two ways (numbers, defaults, ordering, wording) |
| Stale assertion | a paragraph asserting X while a later block supersedes X without a stale marker |
| Missing page | a concept referenced repeatedly but owned by no section |
| Term drift | one concept under two names across packages/specs, or one name for two entities across a seam |
| Missing cross-reference | two dependent contracts, neither linking the other |
| Data gap | a claim settleable by reading code, a file or the web, left as prose |
| Unguarded rule | prose a test/linter could hold, with nothing going red when broken |
| Orphan | covered by `index-orphan` in `specs --check` — point at the gate, do not re-report |

Optional: `specrune decide spec-conflict --help` offers candidate signals; consume only `accepted`: `no_issue` is not proof, and it never changes a spec on its say-so. Do not read `~/.specrune/config.yaml` to find out whether it is enabled: call the command instead, `fallback` (including `disabled`) means off.

## Process

1. **Scope it** — default to specs touched by the current change (`specrune specs --impact`); full tree only if named/periodic. Read its index.
2. **Read whole files, not grep hits** — contradictions live between files.
3. **Open the code behind every `file:line` you doubt** — an anchor is a claim; inherited anchors are stale until re-checked.
4. **Report per item**: what is wrong, locations (`file:line` or `req:` anchors), both sides + code/test evidence, impact, suggested resolution — without applying it.
5. **Separate observation from claim** — "X and Y disagree" is an observation; "Y is correct" is a claim, say how verified.
6. **Audit agent-facing prose through the reference** — to cut or review spec pages, project skills, references or root rules, follow `references/prose-audit.md`.
7. **Check vocabulary last** — run `specrune specs --terms` and, for each `Avoid` line, find where the forbidden spelling is used. The listing projects live blocks; it audits recorded entries, not undiscovered synonyms — empty means "nothing recorded", not "nothing drifted". Reusing a word in an unrelated topic is not drift; the write-time table lets it pass.

## Rules

- Never edit specs as a side effect; findings feed a normal `specrune-update-spec` pass.
- Log findings in `.specrune/.state/spec-health/findings.jsonl` (key: spec+anchor+issue; status: accepted/false-positive/deferred/fixed; evidence; date); check it first, don't reopen rejected/deferred without new evidence. Stop at zero accepted contradictions; advisories do not block.
- `data gap` / `unguarded rule`: move the fact to code/tests/assertions, not prose.
- "No contradictions found in <scope>" is valid; do not invent findings or mechanically replace judgment. Some "contradictions" are intentional de-duplication.
