# Review ledger

inline: weaker freshness

## Findings

### F1 · minor · 英式 behaviour 与既有美式 behavior 混用
Evidence: 新写的英文一律用了 `behaviour`：技能源 `core/internal/specrune/assets/skills/specrune-review/SKILL.md` 3 处、
`references/mutation-proof.md` 3 处（三份副本同）、`core/internal/specrune/scaffold.go` 2 处、`core/internal/specrune/workflowtemplates.go`2 处、安装副本 `.specrune/workflow.md` 2 处；而同一文件的既有正文、模板与五宿主 agent 定义都用美式
`behavior`（HEAD 的 SKILL.md 4 处、scaffold.go 2 处、`.pi/agents/specrune-check.md` 1 处）。同一份技能里两种拼写是读者可见的
不一致；守护 token 不含该词，改动不会触红。
- R1 open: 统一为美式 `behavior`（技能源、两份 references、两套模板、安装副本同步），顺带把 Status 段 `(a red build does`
  折行处理成 `does not count` 不跨行。
- Fix1 fixed: 六个文件里的 `behaviour` 全部改为 `behavior`（技能源 3、references 3、scaffold.go 2、workflowtemplates.go 2、
  安装副本 2），三份技能副本重新同步；Status 段重新折行，`does not count` 不再跨行。守护 token 不含该词。(needs a fresh round)
- R2 verified: 全仓 `behaviour` 剩 0（技能源、references、两套模板、安装副本、三份副本）；SKILL.md L95-96 `a red build` / `does not count)`
  同行；三份副本哈希一致；新二进制渲染的模板与安装副本仍只差末尾 3 行本仓定制。

### F2 · minor · 规范 R7 的「谁是修复方」漏了就地修 mechanical/local 的 check 子代理
Evidence: `.specrune/spec/phase2-review.md` R7：「**谁是修复方**：主会话派发的 implement 子代理，或 inline 模式的主会话。」
而同一契约的 R4 允许 check 子代理就地修 mechanical/local 并标 `fixed`；技能 `references/mutation-proof.md`「Who the fixer is」
写的是「Whoever applied the fix records the proof」，覆盖了这种情形。规范漏列这一类修复方，check 就地修了一个行为类 major 时
按规范字面找不到谁来留 `Proof:`。
- R1 open: R7 改为「谁改的代码谁留证据——主会话派发的 implement 子代理、inline 模式的主会话，或就地修 mechanical/local 的
  check 子代理（它那一轮已因编辑而 red，证据仍由它记）」。
- Fix1 fixed: `.specrune/spec/phase2-review.md` R7「谁是修复方」按上述改写。(needs a fresh round)
- R2 verified: `phase2-review.md` R7「谁是修复方」现为「谁改的代码谁留证据——主会话派发的 implement 子代理、inline 模式的主会话，
  或就地修 mechanical/local 的 check 子代理（它那一轮已因编辑而 red，证据仍由它记）」，与 references/mutation-proof.md「Whoever
  applied the fix records the proof」一致；`specs --check` 通过。

### F3 · nit · SKILL.md 恰好 11788 B，等于目标值
Evidence: `core/internal/specrune/assets/skills/specrune-review/SKILL.md` = 11788 B（硬上限 12288，design D4 的目标 ≤ 11788）。
规则本体已是最短表述，任何增补都会越过目标线。
- R1 deferred: design D4 已写重新评估条件（再贴顶时把账本示例或 Step 4 的长句也下沉）；本次不再压。

## Rounds

### Round 1 — 2026-12-11
Diff: working tree vs 562be18d（9 个已跟踪文件 +51 −15，另 4 个新增：三处 references 目录、review_mutation_gate_test.go）
Reviewer: main session（inline，无子代理派发工具）
Candidate: red
Verdict: red
New: F1, F2, F3
Verified: none
Notes: 逐条取证——
AC1：三份技能副本逐字节一致（哈希相同）；SKILL.md 11788 B / 255 行（K6）；两份 references 三处存在、只一层（K5，
`TestSkillReferencesStayOneLevelDeep`）；技能源三文件无 `testing-guidelines`、`core/internal/`、`_test.go`、`cmd/specrune/`、
`(prose)`（grep 0，`TestAgentTextHasNoSourceRepoPaths` 亦绿）；Cloud mirror 正文与 HEAD 逐字节一致（纯搬运，机器比对 1294 字符）。
AC2：`TestReviewVerifiedNeedsProofEverywhere` 绿——技能源、references、`phase2-review.md`、`subagents.md` 都含规则 token；
`TestPhase2ReviewLoopContract` 绿（review 步骤含 `Proof:`）；所有面无 `(prose)`。
AC3：native 2.2/2.3、tdd 2.4/2.5 与安装副本的对应两处都含规则句；新二进制渲染的模板与安装副本只差末尾 3 行本仓定制
（`@@ -473,3 +472,0 @@`）；五宿主 check 定义与安装副本、`.template-hashes.json`、`.version`、`agents_consistency_test.go` 未动；
`workflow sync --check` 通过；面包屑块未动（`TestPhase2BreadcrumbsCarryReviewLoop` 绿）。
AC4：`go test -count=1 ./internal/specrune/` 全过（137s）；`task lint` 0 issues；`gofmt -l` 为空；`specs --check` 通过；
`git diff --check` 无问题。`task pr` 全链待提交后在 Linux 原生副本上跑，本轮未取证。
AC5：对外回复在合并后，未取证。
守护判别力（实现阶段 2.1 做的实验，非本轮编辑；每处还原后与改动前逐字节一致，工作树 14 个路径不变）：
Proof: red first — `TestReviewVerifiedNeedsProofEverywhere` 在规则落地前先红（`review_mutation_gate_test.go:68` 缺 references/mutation-proof.md），
落地后绿。
Proof: mutation — 逐一移除 12 处 token（技能 Status 规则、`build does not count`、`(prose)` 加回、references 的 `byte-for-byte`、
规范的 `R7 变异证据` 与 `变异前逐字节一致`、subagents 的 `不重做变异`、native 2.2/2.3、tdd 2.4/2.5、安装副本的 review 句），
守护 12/12 变红并点名该面。第一轮负例还抓到两个宽 token（`R7`、`逐字节` 在规范里另有出现，删掉本体不红），已改成各面独有的短语。
规范对照：`req:guides/skill-docs-package` K4/K5/K6/K12 均绿；`req:phase2-review#phase2-review-contract` R6（模板只承载流程、
面包屑 ≤ 6 行）未破；`req:guides/workflow-surface-consistency` 两套模板同步。
红的原因：F1、F2 两条 minor 未修。

## Promote

- Promote（候选）: 文案契约测试锁 token 时，token 取该面**独有**的短语——泛词在同一文件里另有出现，删掉规则本体守护也不红
  → `req:guides/testing-guidelines`（待 3.2 读目标节后落笔；本任务负例实测抓到 `R7`、`逐字节` 两个宽 token）
- Promoted（3.2）: 已写入 `req:guides/testing-guidelines#surface-wording` 节（「流程表面文案的一致性」）末段：
  不是逐字比对、而是断言含关键句的守护，关键句取该面独有的短语；写完做一次负例。只写规则与本仓反例，来历不进正文。

### Round 2 — 2026-12-11
Diff: working tree vs 562be18d（与 Round 1 相同的文件集；Round 1 之后只改了 F1 的拼写与折行、F2 的 R7 一句，并同步三份副本）
Reviewer: main session（inline，无子代理派发工具）
Candidate: green
Verdict: green
New: none
Verified: F1, F2
Notes: 从账本出发逐条复核，本轮零编辑。F1、F2 关闭；F3 为 deferred 的 nit（终态）。重新执行而非沿用：`go test -count=1
./internal/specrune/` 全过（139s）、`go vet` 通过、快闸门全绿、`task build` 成功、`specs --check` 通过、`git diff --check` 无问题、
新二进制渲染与安装副本只差 3 行定制。通读终稿的 Status 段、Fix rounds 段、R7 全段、两套模板句：语义与设计 D1–D5 一致，
check 零写入、终态枚举不变、范围限行为类 blocker/major、修复方自证二选一。未处理的小观察（不构成 finding）：R7 段后多一个
空行；Fix rounds 段有一行约 100 列。AC4 的 `task pr` 全链与 AC5 对外回复仍待提交/合并后取证。

### Round 3 — 2026-12-11
Diff: working tree vs 562be18d（Round 2 之后新增 `.specrune/spec/guides/testing-guidelines.md` +6 行；任务产物：PRD 验收勾选与
AC5 措辞、`outreach.md`、本账本）
Reviewer: main session（inline，无子代理派发工具）
Candidate: green
Verdict: green
New: none
Verified: none（无 open/finding 待验）
Notes: 从账本出发的独立一遍，本轮零编辑。Round 2 之后的两处编辑均核对：① 3.2 的规范补丁落在
`req:guides/testing-guidelines#surface-wording` 节内，`specs --check` 通过，文件 21318 B（预算内），Promote 候选就此关闭；
② PRD AC5 的措辞改为「回复草稿经用户过目定稿（发出需要本任务的 PR 链接，放在归档之后；合并后关闭二者）」——原措辞
要求归档前发出评论，而评论依赖建 PR 后的编号、建 PR 又必须在归档提交之后，按流程无法在归档前完成；草稿已过目定稿，
存 `outreach.md`。验收 5/5 已勾：AC1–AC3 见 Round 1/2 取证，AC4 的 `task pr` 全链在提交后跑（结果进 PR 描述），AC5 见上。
闸门复跑：快闸门绿、`git diff --check` 无问题；交付物除上述补丁外与 Round 2 逐字相同。
