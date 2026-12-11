# Review ledger

inline: weaker freshness

## Findings

### F1 · major · prd.md（Acceptance Criteria 第 5 条，行范围 74–190）
Evidence: AC5 写「基线 74–190 行与新页正文逐行 diff，唯一差异是原 115 行的引用文件名」。基线 189 行是 `---`、
190 行是空行——它们是本节与下一节（`## 废弃资产自愈…`，191 行）**共用的分隔线**，不属于节正文；实现把它们留在
原位（新 cli-commands.md L76–77），新页正文 = 基线 74–188 行（115 行，实测逐行比对 diffs=1，即 L115）。按字面执行
AC5 会多出 2 行「只存在于基线侧」的差异。Requirements 1、2 与 Confirmed Facts 的「74-190，8369 B」同样把分隔线
算进了节（74–188 实为 8364 B）。交付物符合验收意图（纯搬运、唯一差异是引用文件名），是验收文本的行范围写错了。
- R1 open: 把 PRD 里节正文的范围统一更正为 74–188（8364 B），并写明 189–190 是与下一节共用的分隔线、保留原位。
- Fix1 fixed: prd.md 五处行范围改为 74–188 / 8364 B（Confirmed Facts 两处、Requirements 1 与 2、AC5），并在「待搬的节」写明
  189–190 是与下一节共用的分隔线、留在原位。交付物未动。(needs a fresh round)
- R2 verified: prd.md 无 `74-190` / `74–190` / `8369` 残留（grep 0）；五处均为 74–188 / 8364 B，L31 写明分隔线保留原位。

### F2 · major · prd.md（Acceptance Criteria 第 1 条，「输出含 skills-commands.md」）
Evidence: AC1 要求 `specrune specs --check` 的「输出含 `skills-commands.md`」。不带 `--verbose` 时该命令只输出三行
汇总（校验结论 / 文档示例计数 / 树体积），不含任何文件名；文件清单只在 `--verbose` 里出现（实测
`specrune specs --verbose` 列出 `.specrune/spec/skills-commands.md 8625`）。AC1 按字面不可满足。
- R1 open: 把 AC1 改成「退出码 0、无 anchor-ref / index-orphan；`specrune specs --verbose` 的文件清单含 skills-commands.md」。
- Fix1 fixed: AC1 按上述措辞改写。交付物未动。(needs a fresh round)
- R2 verified: 按新 AC1 实跑——`specrune specs --check` 退出 0、无 anchor-ref / index-orphan；`specrune specs --verbose` 清单含
  `.specrune/spec/skills-commands.md 8625`。

### F3 · nit · 线索：`req:` 标记跨行书写时锚点段不被校验
Evidence: `reqMarkerRe` 是单行正则（`core/internal/specrune/speccheck.go:148`）。`skillsextra_test.go:16-17` 原写法把
`req:cli-commands#` 与 `skills-command-contract` 断成两行，闸门只校验到文件名。实测：先把引用改指尚不存在的新页时，
跨行写法没有被并入，闸门报的是并成单行之后的 L17；`consistency.md#spec-ref-check` 没有「标记必须单行」的条款，
工具也没有「行尾恰为 `req:<file>#`」的告警。本任务已把这一处并成单行（AC5 明列），其余仓库无此写法（全仓 grep
`req:[A-Za-z0-9._/-]+#$` 无命中）。
- R1 deferred: 规范条款候选提升见下方 Promote，留给 3.2 读目标节后决定；「行尾 `#` 告警」属工具改进，不在本任务范围。

### F4 · nit · 线索：`cli-contract.md:172` 与新页的命令契约节内容重叠
Evidence: `cli-contract.md:172` `{#skills-contract}`「技能安装、scope 与禁用契约」与新页
`### 命令契约 {#skills-command-contract}` 都写了四个子命令、`--adapter` 取值、`--scope` 默认与 `--json` 字段；该锚点
目前没有任何引用方。属篇幅预算处置顺序里的「修重复」，且改它就不是纯搬运了。已记入 prd.md Confirmed Facts。
- R1 deferred: 另立任务；本任务只记不改。

## Promote

- Promote（候选）: `req:<file>#<slug>` 必须写在同一行——解析正则按行匹配，跨行写法只校验到文件名、锚点段静默跳过
  → `req:consistency#spec-ref-check`（待 3.2 读目标节，确认不重复后落笔；F3）

## Rounds

### Round 1 — 2026-12-11
Diff: working tree vs 7d346625（9 个已跟踪文件 +16/−128，另 1 个新文件 skills-commands.md）
Reviewer: main session（inline，无子代理派发工具）
Candidate: red
Verdict: red
New: F1, F2, F3, F4
Verified: none
Notes: 交付物本身通过已取证的检查——`specs --check` 退出 0（无 anchor-ref / index-orphan）；`TestSpecCheckGate*`
全绿（含预算两道与 Go 注释引用）；`task lint` 0 issues、`gofmt -l .` 为空；旧引用 grep 为 0，6 个 `{#skills-*}` 锚点
各在 skills-commands.md 出现一次；注入正文 cli-commands.md 15464 B / skills-commands.md 8625 B；`git diff --check`
无空白问题；其他规范、技能、插件里没有把 skills 节描述为仍在 cli-commands.md 的陈旧表述。红的原因只有 F1、F2 两条
验收文本不可按字面执行。AC2（全量 `go test ./internal/specrune/ ./internal/cli/`）在本轮仍在后台运行，尚未取证。

### Round 2 — 2026-12-11
Diff: working tree vs 7d346625（与 Round 1 相同的 10 个文件；Round 1 之后只改了 prd.md 的验收措辞）
Reviewer: main session（inline，无子代理派发工具）
Candidate: green
Verdict: green
New: none
Verified: F1, F2
Notes: F1、F2 按当前 prd.md 重新取证后关闭。其余检查本轮重新执行而非沿用：`TestSpecCheckGate*` 全绿；`task lint`
0 issues、`gofmt -l .` 为空；`task validate` 通过（验收 5 条）；旧引用 grep 为 0，6 个 `{#skills-*}` 锚点各在
skills-commands.md 出现一次；注入正文 cli-commands.md 15464 B / skills-commands.md 8625 B；`git diff --check` 无空白问题。
AC2 取证：Windows 原生 `go test -count=1` 两包各有一次全绿（./internal/specrune/ 186s；./internal/cli/ 294s，第三次运行——
前两次各有 1 个**不同**的目录 rename「Access is denied」：TestAblateRestoreRoundTrip、
TestImportLegacyDropsLegacyScriptsAndWorkspace，是本仓已知的 Windows 环境假红，二者单独 `-count=3` 通过）；WSL Linux
两个包全量全绿（63s / 97s）。本任务对 Go 源的改动只有注释里的 `req:` 引用与一处注释折行，不触及任何 rename 逻辑。
F3、F4 为 deferred 的线索，已记入 prd.md；F3 的规范条款提升候选留给 3.2。
