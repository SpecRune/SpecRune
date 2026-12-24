---
status: VERIFIED
sources:
  - path: core/internal/specrune/agenttext_gate_test.go
  - path: core/internal/specrune/skilldocs_gate_test.go
  - path: core/internal/specrune/projectdisabled_skills_test.go
  - path: core/internal/specrune/brainstormcoverage_test.go
  - path: core/internal/specrune/agents_consistency_test.go
  - path: core/internal/specrune/speccheck_gate_test.go
  - path: core/internal/specrune/dirstructure_test.go
    lines: 18-71
  - path: core/internal/specrune/jev_config.go
    lines: 12-106
  - path: core/internal/specrune/appendix.go
    lines: 21-61
  - path: core/internal/cli/decide.go
    lines: 60-186
  - path: core/internal/cli/cli.go
    lines: 262-271
  - path: core/internal/cli/decide_test.go
  - path: core/internal/cli/help_test.go
  - path: core/internal/cli/help_contract_test.go
    lines: 16-54
  - path: .specrune/spec/core/cli-command-surface.md
    lines: 33, 100-141
  - path: .specrune/spec/core/directory-structure.md
    lines: 32, 38
revision: a0b0f41d
---

# Skill and decide test pins

`S`=`.agents/skills`, `E`=`core/internal/specrune/assets/skills`, `P`=`plugins/claude/skills`; `s/x`=`core/internal/specrune/x_test.go`, `c/x`=`core/internal/cli/x_test.go`. S/E/P copies of each SKILL.md are byte-identical (next 1962 B, review 9647 B, spec-health 3272 B, brainstorm 7390 B). Read, not run; sizes are LF bytes.

## A. Skills

| Test:line | Asserts | +1 body line / −dup sentence |
|---|---|---|
| `s/agenttext_gate` `TestAgentTextBudgets`:90 | all `*.md` under S: ≤12288 B each, ≤106496 B total | 106485 B now: **11 B headroom** |
| agenttext_gate :232 :270 :307 :421 (table :373) | S, E: no live `file.ext:NN`, absence/TODO item, empty heading, `core/internal/`, `…_test.go`, `cmd/specrune/`, `.specrune-ablation` | only such a token, or a deleted sentence that was a heading's only body |
| `s/prompt_surface`:88 | E `*/SKILL.md`: 11 files, ≤54000 B | 53266 B now: 734 B headroom |
| `s/assets_install`:15 :39; `s/skilldocs_gate`:31 :71 :109 :127 | E: non-empty; closed frontmatter, `name` == dir, `description` set, ≤1024 B, no `<`/`>` or unquoted `": "`; mentioned `references/x.md` exist; body ≤500 lines | body no; frontmatter edit yes |
| skilldocs_gate:156 (line :145); `s/projectdisabled_skills`:22 (rule :20) | E: review, spec-health, brainstorm contain ``**Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled; do not run any step of this skill.``; next has `specrune-setup`, not that rule | **yes if the gate sentence goes** (only line shared by the four, SKILL.md:8 ×3) |
| projectdisabled_skills:61; `s/speccheck_gate`:614; `s/brainstormcoverage`:240; agents_consistency:387 | S, P vs E byte-identical | yes if the copies diverge |
| agents_consistency:143 | E+S brainstorm: `On a Codex host, read`, `references/codex-dispatch.md` present; `dispatch <slug> --codex`, `binds **and activates**` absent | only these |
| agents_consistency:246 | P review: description has `specrune-check`, `sub-agent`; 23 body substrings at :266-293 (`## Sub-agent boundaries`, `## Dispatch note`, `## Review rounds and the ledger`, `Do not create, start, finish, or archive tasks; do not commit.`, `3 review rounds`, `does not close findings`, …); 2 forbidden at :294 | any listed sentence |
| `s/review_mutation_gate`:22 | E review: 8 substrings at :73-75 (`needs the fixer's Proof: line`, `build does not count`, `references/mutation-proof.md`, …); `testing-guidelines`, `(prose)` forbidden | same |
| brainstormcoverage :28 :75 :87 :145 :159 :196; `s/prdskeleton`:77 | E brainstorm (fragments below); `## Artifact rules` names each PRD skeleton section | those sections |
| `s/workflow_consistency` :542 :606 :629 :643 :749 :781 | E next (S copies :580 :648): no `→ step **N.N**`, route-table row, `anti-rationalization`, `step list`; has `per-turn breadcrumb`, `tdd`, `native`, `.specrune/workflow.md`; review has `specrune-finish-work`; each `N.N/N.N` is a real Phase-3 sequence | those sentences |
| `s/command_pointer`:158 | E next `description` == that of `plugins/{claude,opencode}/commands/` and `plugins/pi/prompts/` `specrune-{start,next}.md` | **yes if next's description changes without those 6 files** |
| `s/doctor_skills`:127; `c/parity`:156 | E → doctor: 0 errors/warnings; each `specrune <a>[ <b>]` in E, commands, templates, plugin sources is a root command plus a real subcommand | **yes if the line writes `specrune <unknown>`** |
| rest: `s/lifecycle`, `c/lifecycle`, `c/skills_copy_refresh`, `c/skills`, `s/skills{,extra,install,migrate}`, `s/undistributed`:209, `s/manifestownership`:242 :267, `s/manifestprune{,_safedelete}`, `s/setupskill`, `c/doctor_skills`:39, assets_install:118 | temp dirs, install-from-embed, repo hashes.yml key sets, frozen bodies of retired skills; skill names only as fixture dir names | no |
| `plugins/dsh/test/goal-host-contract.test.mjs`:869 | S review: `/Default:\s*\*\*(\d+) review rounds\*\*/` gives the cap used by the goal skill (SKILL.md:92) | yes if reworded |

Brainstorm fragments (verbatim; `skillSection`:255 cuts from the first heading string to the next `\n## `, so a new line before a heading must not repeat that literal):
- :28, references + SKILL.md: `## Coverage taxonomy`, `## Implicit requirements sweep`; in the former `Goal & scope`, `Domain & data`, `Interaction & states`, `Non-functional quality`, `Integration & dependencies`, `Edge cases & failure handling`, `Constraints & trade-offs`, `Completion signals`; SKILL.md must mention a `references/*.md`.
- :75 `## Convergence gates`: `anti-goals`, `deferred`, `Open Questions`, `Out of Scope`, `not-applying`. :87 `## Question rules`: `open-ended`.
- :145, :159 `## Artifact rules` bullet from ``- `design.md` ``: a backticked `## ` literal accepted by `hasAlternativesSection`; has `选择`, `原因`, `代价/权衡`, `影响范围`, `重新评估条件`, `## 备选方案` or `## Alternatives considered`.
- :196 brainstorm and review, whitespace-normalized: `cross-task, long-lived, verifiable`, `prompt`.

## B. Decide CLI

| Test | Pins | Breaks when |
|---|---|---|
| `c/help` `TestRootHelpCoversCommands`:201 | rootHelpText has `decide` and `decide <sub>` ×5 (cli.go:262-271) | usage lines go, or `decideSubcommands` (decide.go:70) changes without cli.go |
| c/help `TestGroupHelpCoversSubcommandList`:138, `TestEveryCommandShortCircuitsHelp`:338 | `decide help`/`-h`/`--help`: nil error, exit 0; `decideHelp()` (decide.go:72-97) has the 5 names, `specrune decide`, `--text-file`, `--left-file`, `--right-file` | group help loses a name or flag |
| `c/help_contract` `TestEverySubcommandHelpShortCircuits`:16 | 5 subs × `--help`, `-h`, `help`: `decide <sub> <token>` exits 0, **stdout byte-equal to `decide --help`**, stderr empty, no file written, cwd without `.specrune` | **a per-entry contract that differs from the group help fails all 15 subtests** |
| c/help `TestUnknownSubcommandErrorListsAll`:161; `c/decide`:617 :641 | `decide record` → UsageError naming all 5 subs (decide.go:119); 13 vectors exit 2 (no text asserted); non-repo, missing file exit 1 | message loses a name; a vector starts printing help with exit 0 |
| c/decide :118 :145 :192 :228 :240 :259 :283 :654 :685; `c/decide_compat`:27 :162; `c/decide_followup`:363 and peers | user config `decisions:\n  jev:\n    …` in `~/.specrune/config.yaml`, project block ignored; disabled JSON has `model` `jev-1.16.0`, `threshold` 0.80, `pack` `request-route` | **flatten: old-shape fixtures read as absent, every `accepted` case falls back** |
| c/decide:593; `c/decide_dg`:353; c/decide_followup:339 :615 | text lines up to `model: jev-1.16.0`, `pack: request-route@1`, `audited: true`; `suggestions.*`, `answers.*`; audit `ModelRequested`/`ModelReturned` | field, outcome, reason or pack names change |
| `c/json_style` `jsonCheckpoints`:386-409 (`decide.go:cmdDecide<Sub>#1` ×5), :623 :660 | anchors = file + function; gates 49 / reads 6 = cli-command-surface.md:33 | a decide.go function is renamed, or a `boolFlag("json")` read is added or moved without table and spec |
| `s/dirstructure`:30 (table :18-28) | core/internal dirs == table keys; `cli→jev`, `jev→specrune` | **rename: the `"jev"` key and the `cli` dependency must take the new dir name** |
| `s/jev_config` (12 `TestJevSettings*`), `s/jev_config_dg` (5), `s/user_config`:18 | `JevSettings`, `DefaultJev*`, `JevConfigError`; raw maps `{"decisions":{"jev":{…}}}`; error text `decisions`, `decisions.jev` (:201), field names | identifiers renamed; **flatten changes `want` strings and raw maps** |
| `c/parity`:127 | `decide` in Run switch ↔ `rootCommands` | command renamed |

No test asserts the wording of `decideHelp()` (`可选的 Jev 语义判断建议`, `decisions.jev`, `provider/jev-latest`), the rootHelpText decide lines (`可选的 Jev …（默认关闭；不改状态）`), `decideUsage`, the five `<sub>Usage` constants or `validateDecideFlagsFor` messages (decide.go:61-67, :119, :138-159).

## 4. `jev` per test file (lines with jev, case-insensitive)

| File | lines (`jev.`) | Distinct literals |
|---|---|---|
| `c/decide` | 61 (40) | YAML `decisions:\n  jev:\n…` ×9; `jev-1.16.0` ×17 (asserted); `jev-1.14.0`, `jev-1.17.0`; `typesafe/jev-latest`, `jev-latest`; `…/gateway/jev/`, `/gateway/jev/v1/systemone` (:667, :677); `specrune/internal/jev`; 2 test names, `DefaultJevModel`, `DefaultJevRequestRouteThreshold` |
| `c/decide_compat` | 30 (21) | YAML ×2; `jev-1.14.0` ×6, `typesafe/jev-latest` ×4 (:151, :155), `jev-1.16.0` |
| `c/decide_dg` | 70 (64) | `jev-1.16.0` ×13 |
| `c/decide_followup` | 56 (51) | `jev-1.16.0` ×5; YAML ×1 |
| `s/jev_config` | 92 (0) | `"jev"` map key ×51; YAML ×1; `decisions.jev` (:201); `jev-latest`, `typesafe/jev-latest`, `jev-1.16.0`, `typesafe/jev-1.14.0`, `my-gateway.internal/jev-2.0.1`, `jev-preview`, `jev-1.16`, `typesafe/jev-preview`, `a/b/jev-latest`, `TypeSafe/jev-latest`; `https://gateway.example.com/jev[/]`, `…/proxy/jev[/]`; 12 `TestJevSettings*`, 8 `DefaultJev*` |
| `s/jev_config_dg` | 20 (0) | `"jev"` ×5; 5 `TestJevSettings*`; 5 `DefaultJev*Threshold` |
| `s/user_config` | 8 (0) | YAML ×2 (one `decisions:\n  jev: &broken\n`); `typesafe/jev-latest` |
| `s/dirstructure` | 2 (0) | `"jev"` ×2 (:19, :22) |
| `core/internal/jev/*_test.go` (9 files, `package jev`) | 131 (0) | `jev-1.16.0` (about 127), `jev-1.15.0`, `jev-1.14.0`, `typesafe/jev-latest`, `jev-preview`, `jev-1.14`; path `…/company/jev/v1/systemone` |

Production side: default `jev-1.16.0`, `https://api.typesafe.ai`, `^jev-[0-9]+\.[0-9]+\.[0-9]+$`, alias `jev-latest`, error prefix `decisions.jev.` (`core/internal/specrune/jev_config.go`:15-16, 51, 55, 69).

## 5. Mechanical facts

- Embed: `//go:embed skills/**` at `core/internal/specrune/assets/embed.go`:17 (E tree); nothing embeds jev.
- `core/internal/jev` (18 files) is imported only by `core/internal/cli/decide.go` and the 4 cli decide tests. Allowed-import keys `s/dirstructure`:19 (`cli` → …`jev`…), :22 (`jev` → `specrune`); spec `directory-structure.md`:38 and row :32 (`internal/jev`, `decisions.jev.enabled`). `core/internal/decisions` does not exist; `.specrune/.state/decisions` is already the audit dir (`core/internal/jev/audit.go`:67).
- Anchor `{#jev-decide-contract}`: `cli-command-surface.md`:100 (section :100-141 names `decisions.jev`, `jev-1.16.0`, `jev-latest`, `jev-x.y.z`). No `req:` or anchor reference to it elsewhere outside `.specrune/tasks` and `.specrune/sessions` (`--untracked` included). A dangling one fails `s/speccheck_gate` `TestSpecCheckGateIsGreen`:53, `TestSpecCheckGateRepoGoCommentsAreGreen`:535, `TestSpecCheckGateRepoLevelDocsReferenceLiveSpecFiles`:700.
- `cli-command-surface.md` is 24576 B, exactly `DefaultContextInjectionMaxFileBytes` (`core/internal/specrune/config.go`:19); its `## 附录` (:391) is followed by `##` headings, so nothing is cut (`core/internal/specrune/appendix.go`:31-61). `TestSpecCheckGateSpecFilesFitMaxFileBytes`:213 fails on any net growth. `directory-structure.md`: 12336 B. The `spec` class of `TestAgentTextBudgets` sits at 810725 of 819200 B.
- Skill dir names are migration targets (`core/internal/specrune/manifestprune.go`:224-257).
- `S/specrune-next/SKILL.md`:15 (and E, P) is the only skill text naming the command: ``If Jev is enabled: `specrune decide request-route --help`; use only `accepted`.`` No test asserts it.
- Files with `jev` (34; `git grep -il -e jev -- . ':!.specrune/tasks' ':!.specrune/sessions'`): `{S,E,P}/specrune-next/SKILL.md`; `.specrune/spec/core/{cli-command-surface,directory-structure}.md`; `core/internal/cli/{cli,decide,decide_test,decide_compat_test,decide_dg_test,decide_followup_test}.go`; all 18 `core/internal/jev/*.go`; `core/internal/specrune/{dirstructure_test,jev_config,jev_config_test,jev_config_dg_test,user_config_test}.go`.

## 6. `decideHelpRequested` today

decide.go:123-136 returns true when `args[0]` is `help`, `-h` or `--help`, and also when any later arg is. decide.go:103 checks it before the subcommand switch, prints `decideHelp()` with exit 0, touching neither repo, config nor network.

- Exercised by the only three tests that pass a help token to `decide`: `c/help` `TestGroupHelpCoversSubcommandList`:138 (position 0 → nil error + 5 names); `TestEveryCommandShortCircuitsHelp`:338 (position 0 → exit 0 + 9 substrings); `c/help_contract` `TestEverySubcommandHelpShortCircuits`:16 (after an entry → 15 subtests, stdout == group help bytes, no side effects).
- Not exercised: `decide <sub> --help <tail>`, `decide <sub> --text-file - --help`, `decide help <extra>`, `decide <unknown> --help`. `helpShortCircuit` (`c/help`:297-330) has no decide row with `sub`.
- What they force on the new rule: a standalone token keeps printing the group help with exit 0; `decide <sub> help` is asserted today and has no stated home in the new rule; a per-entry help must work without a repo and without required flags, so it must short-circuit before `requireRepo` and `validateDecideFlagsFor` (decide.go:138-159, :172).
