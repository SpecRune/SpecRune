# Review ledger

## Findings

没有未结案的发现。

## Rounds

### Round 2 — 2026-12-10
Diff: Round 1 的文本改动之外，加上 R8 的行为改动：`core/internal/specrune/skillslink.go`、`skillsinstall.go`、`doctor_skills.go`、`core/internal/cli/lifecycle.go`，新增 `core/internal/specrune/skillsextra_test.go`、`core/internal/cli/skills_copy_refresh_test.go`，`.specrune/spec/` 四页；仍未提交。
Reviewer: specrune-check 角色（`acp_delegate` 派发的 reviewer，只读，runId `del_mxh6a9db_l4yc`，在 100 分钟上限内完成）。它的 bash 在 WSL，npm 垫片缺 linux-x64 包，改用 `bin/specrune.exe`（旧构建）跑 context compile；端到端用本次 `go build` 的 Windows 二进制（0.1.0-dev）和 `GOOS=linux` 的 Linux 二进制。
Candidate: red（R2-A blocker；R2-A 产品面、R2-1 major）
Verdict: red（主会话确认：R2-A、R2-1、R2-2 的代码位置与成因已对照源码复核属实）
New: R2-A, R2-A 产品面, R2-1, R2-2, R2-3, R2-4, R2-8, R2-7, 措辞, 注释表, R2-5, R2-6
Verified:
- 判定表三处对照：代码实际分支 ↔ `cli-commands.md:127-135` ↔ `prd.md:77-85` 的 7 行逐行等价；不一致的只有代码上方的注释表（见「注释表」）和 R2-1、R2-3、R2-4、R2-8 指出的四个落点。
- 写失败不落基线：只读 A 副本 → rc=1，B 已写进副本但清单里没有 B 的基线；解除后重跑刷新 1 个，第三跑收敛。
- dry-run 零写入：`update --dry-run` 前后清单与内容的摘要、mtime 都不变。
- 链接形态（Linux 真实二进制）：首装 11 个链接；重跑「跳过 43 项」；悬空链接重建；指向别处的链接保留并告警；`--force` 重建。
- global 隔离：全局副本落后时在项目里 `update --yes` 不碰全局副本；`skills install --scope global` 刷新，基线等于盘上哈希。
- 清单兼容：`files` 可选、`version` 仍 1；旧清单读得进；`skills status`、`remove --dry-run`、`remove`、`migrate` 对带 `files` 的清单都 rc=0。
- CRLF：`ComputeHash` 归一化（`templatehash.go:40`），真实二进制里 CRLF 副本原样未动。
- 预算：技能组 106,891 B / 上限 112,640 B；description 最大 362 B。三副本 `diff -rq`（忽略 `.bak`）一致；`'' | specrune specs --check` rc=0。
- 反例测试：两处 `-overlay` 变异都让 K12 变红，仓库没被改。
- 下游可用性：新文本点名的命令与 `references/*.md` 在下游副本里都存在。
Notes:
- 未验证：update 进行到一半的真实中断、macOS、`--force` 下 pending 含冲突文件（只读了代码）。
- 新版 CLI 一旦在本仓库跑 `specrune update`，会按 R2-8 的路径把清单里登记、磁盘上不存在的 `.claude/skills` 整个重建出来；R2-8 的修法要连这一点一起堵住。
- Reviewer 的临时产物都在仓库外：`%TEMP%\acp-delegate\` 下的 `r2-e2e\`、`r2-home\`、`sr-r2\`、`r2\`，WSL 的 `/tmp/sr-linux`、`/tmp/r2lx`。

### Round 3 — 2026-12-10
Diff: Round 2 的全部改动仍未提交；本轮在其上修了 R2 系列 12 条，并按验证结果修了 R3-1 至 R3-4。涉及 `skillslink.go`、`skillsinstall.go`、`doctor_skills.go`、`lifecycle.go`，测试 `skillsextra_test.go`、`skills_copy_refresh_test.go`、`skillsinstall_test.go`，规范 `cli-commands.md`，任务文档 `prd.md`（上一轮已补落点级判定与固化）、`design.md`（D8 代价、D14、D15）、`implement.md`、本文件。
Reviewer: inline（inline: weaker freshness）——本会话没有派发工具，修复者与检查者是同一个上下文，独立性弱于派发的 fresh check。弥补的办法是每条结论都落到实跑：单元测试两个平台、Windows 与 Linux 真实二进制的端到端、PRD 六条验收逐条执行。
Candidate: red（本轮内又修了规范与代码，按 Step 2.2 不能自判 green；没有新的 blocker / major）
Verdict: red（同上。R2 系列 12 条全部 verified；未结案的是本轮新修的 R3-1 至 R3-4，需要下一轮 fresh 验证）
New: R3-1, R3-2, R3-3, R3-4, R3-5
Verified:
- R2 系列 12 条逐条 verified，证据见各条的 R3 事件。
- 验收 1（Windows 与 Linux）：`TestSkill*`、`TestAgentText*`、`TestSpecCheckGate*`、`TestSpecDocsNameLiveTests`、`TestSpecPagesHaveMachineEnforcement` 全过（修 R3-1 之后）。
- 验收 2：`assets/skills`、`.agents/skills`、`plugins/claude/skills` 30 个 .md 逐文件 SHA256 一致；宽模式零命中；`SKILL.md` 11 份；技能组 106,891 B / 112,640 B。
- 验收 3，Windows 真实二进制（0.1.0-dev，本机即复制回退形态）：新装 → `prose-audit.md` 落盘，清单 `copy` / 32 条基线，共享根与副本零差异，doctor 零 error 零 warning。升级 → PATH 上的发行版 v0.13.0（npm 垫片）`init` + `skills install` 写出无基线的旧清单，新 CLI `update --yes`（不带 `--force`）报「已刷新复制形态的技能副本 9 个文件」（2 个补进 + 7 个刷新），零「已改动的副本」告警，`prose-audit.md` 落盘，零差异，doctor 干净，再跑「已经是最新的」。新文本点名的 6 个 `references/*.md` 在下游都存在。
- 验收 3，Linux 真实二进制：链接形态 + 一个预建目录 → `mixed`，落后副本被 `update --yes` 刷新（见 R2-A）。
- 验收 4：`git ls-files --others --exclude-standard` 列出两份证据；`git check-ignore --no-index` 对两份证据 rc=1、对 `README.md` rc=0；带 `-v` 命中 `.specrune/.gitignore:46` 的取反规则；`git status` 显示 `eval/` 待提交。
- 验收 5：`'' | specrune specs --check` 通过；`cli-commands.md` 正文 23,473 B。
- 验收 6：`go test ./internal/specrune ./internal/cli -run 'Skill'` 两个平台全过，Linux 零 Skip。
- 全量：`task lint` 过（`go fix -diff` + golangci-lint 0 issues）；`go test ./...` Windows（cli 364 s、specrune 140 s）与 Linux 全过；Claude 插件包测试 46 过 0 败。
Notes:
- 已到默认 3 轮上限。本轮为 red 的唯一原因是流程规则（检查轮里又做了修复）；交用户决定：明确延长一轮做 fresh 验证（待验的只有 R3-1 至 R3-4 四条机械修复），或按现有证据接受。
- 未验证：macOS；update 进程被真实杀死的 halfway 中断（用写失败接缝与只读文件模拟）；删除面（`skills remove` / `uninstall` / `migrate`）对「技能目录被删、基线仍在」的处理——PRD Out of Scope。
- 本仓库现状：`.claude/skills` 不存在而清单记着 copy 落点。新版 CLI 的 `update` 不再重建它（R2-8），doctor 会继续报 11 条「不存在」error。出路由用户定：`specrune skills install --adapter claude --scope project` 重装，或 `specrune skills remove --adapter claude --scope project` 移除登记（清单里还有其它 adapter，共享根文件不会被删）。
- 为回到预算内动了两处存量：`cli-commands.md` 的 `#delete-known-limits`、`#delete-non-goals` 两节移入附录（原文与锚点未变）；本文件的 Round 1、Round 2 已结案发现移入附录，`## Findings` 只留未结案的（事件原文与顺序不变）。拆页仍由 planning 中的 12-10-cli-commands-split-pages 处理。
- 临时产物都在仓库外：`%TEMP%\sr-ac3-*`；WSL 的 `/tmp/sr-r3`、`/var/tmp/sr-r3*` 已清。`bin/specrune.exe` 是本轮 16:17 的构建（含 R2 全部修复，不含最后的 R3-2 / R3-3 小改），`bin/` 不进版本库。

### Round 4 — 2026-12-10
Diff: 代码、规范、任务产物与 Round 3 结束时一致，本轮没有编辑它们。仓库状态另有一处按用户决定做的变化：`specrune skills remove --adapter claude --scope project` 移除了本仓库清单里磁盘上已不存在的 claude 落点登记（先 `--dry-run` 确认 `removed: []`；清单剩 codex / opencode / pi，共享根 35 个文件原样，doctor 的 11 条「不存在」error 清零；`.state/` 不进版本库）。
Reviewer: inline，同一会话（用户明确延长的一轮）。只读核实、overlay 变异实验、Linux 真实二进制复现。inline: weaker freshness——没有派发工具，无法切回子代理再确认一次；补偿手段是每条结论都落到两个平台的实跑。
Candidate: red（新发现 R4-1 major；R2-8 重开）
Verdict: red（同上）
New: R4-1
Verified:
- R3-1 至 R3-4 逐条 verified，证据见各条的 R4 事件。
- 规范 `#skills-copy-refresh` 逐项对照 PRD R8：落点级 3 行、逐文件 7 行、证据来源、触发点、非交互路径、续跑、输出都在。
- `task lint` 通过；副本刷新相关测试在 Linux 上 150 项通过、零 Skip。
Notes:
- R4-1 的三个修法：
  - A（推荐）：用「本次是否新写出该技能的共享根目录」区分新技能与被删技能——update 取自 `changes.New`，`skills install` 取自本次新建的共享根文件。缺失的技能目录只有是新技能才新建，否则按用户删除不补回并告警。两种形态一致，不需要清单新字段；旧清单下「删过的目录被补回一次」（D13 的代价）也随之消失。改动面：`SkillsOptions` 加一个集合、`InstallSkillExtra` 的不存在分支多一个条件、PRD 落点级表第 3 行与 design D14、规范同步、补测试。
  - B（最小）：update 一律不新建技能目录，缺失即告警并指向 `skills install`；新技能靠 `skills install`（宿主插件升级会调）落进落点。改动最小，但 update 不再把新技能带进额外落点。
  - C：维持现状，记为已知限制（design D14 代价列与规范各一句）。不推荐：这是本任务引入的回归，且静默。
- 三个方案都要再一轮验证；A 与 B 都包含早退条件的修复与「新建要报计划」。
- 未验证：macOS；update 进程被真实杀死的中断；删除面对「技能目录被删」的处理（PRD Out of Scope）。
- 本仓库 `.specrune/.version` 落后 CLI，doctor 有一条 warning；没有在本仓库跑 `specrune update`，避免把项目骨架改动混进本任务分支。
- 临时产物都在仓库外：WSL 的 `/var/tmp/sr-r4` 已清，`%TEMP%\sr-r4-mutant` 已清。

### Round 5 — 2026-12-10
Diff: Round 4 的修复（方案 A）：`skillsinstall.go`（`SkillsOptions.AddedSkills`、`InstallSkills` 收集、`installSkillsExtraRoot` 的技能目录级判定、`RefreshProjectSkillExtras` 加参数）、`skillslink.go`（`InstallSkillExtra` 回到「不存在就新建」）、`lifecycle.go`（`refreshSkillCopies` 加参数与早退条件、`addedSkillNames`），测试 `skillsextra_test.go`、`skills_copy_refresh_test.go`，规范 `cli-commands.md` 落点级表，`prd.md`、`design.md`、`implement.md`。
Reviewer: inline，同一会话（用户选方案 A 时已知需要再一轮）。只读核实与实跑，没有编辑代码、规范或任务产物。inline: weaker freshness——没有派发工具，无法切回子代理再确认一次。
Candidate: green（没有新的 blocker / major；全部发现 terminal）
Verdict: green（主会话确认）
New: R5-1
Verified:
- R4-1、R2-8 的 Fix 逐条 verified，证据见各条的 R5 事件。
- 规则四处逐行等价：PRD 落点级表、design D14、规范 `#skills-copy-refresh`、`installSkillsExtraRoot` 的判定。
- overlay 反向验证（修复轮内做）：两处判定改回旧逻辑时四条新测试全红，新逻辑全绿。
- `task lint` 0 issues；`go test ./...` Windows 与 Linux 全过，Linux 副本刷新相关测试零 Skip；`TestSpecCheckGate*` 与 `specs --check` 通过（`cli-commands.md` 正文 23676 B）。
- Linux 真实二进制：删掉技能链接后 `update --dry-run` 与 `--yes` 都告警且不复活；上一版没有的技能在 dry-run 报「将新建技能目录 1 个」、`--yes` 报「已新建技能目录 1 个」并落成链接。
- Windows 真实二进制（复制回退）：升级路径刷新 9 个副本文件、零「已被改动」、doctor 零 error 零 warning；有基线与无基线两种清单下删技能目录都不补回并告警；删整个落点不重建并告警；`skills install` 整落点新建。
Notes:
- 未验证：macOS；update 进程被真实杀死的中断；删除面对「技能目录被删」的处理（PRD Out of Scope）。
- 临时产物都在仓库外并已清：WSL 的 `/var/tmp/sr-r5`，`%TEMP%\sr-ac-r5*`、`sr-r4-fix-mutant`。

## 附录

> 已结案的发现移入附录（注入时不占预算）：`## Findings` 只留未结案的，为空即表示没有；事件原文与顺序不变。

### Round 1 已结案的发现

### F1 · major · core/internal/specrune/assets/skills/specrune-spec-health/references/prose-audit.md:15-17
Evidence: 范围第 2 面写「Project-owned skills and their references — every `SKILL.md` and every file it points at, bundled or written in the project.」。「bundled」把随安装器落盘的 `specrune-*` 技能也列为可审核、可按 §3 处置（drop the copy）的对象。但 `core/internal/specrune/assets/skills/specrune-meta/SKILL.md:49` 写明「Bundled `specrune-*` skills and commands are rewritten by `specrune update`.」；共享根按清单哈希做三向合并，用户改过的文件保留并让后续更新变成提问（`.specrune/spec/cli-commands.md:115-117`）。下游照此精简 bundled 技能，改动要么在下次升级被覆盖，要么把该文件判成「已改动」而一直留着旧版。同时把本仓库审计自身嵌入源的需求写进了产品默认文本，违反仓库 `AGENTS.md` 的「工具视角」硬约束。PRD R1 的范围是「项目自有 skill 及其 reference」。
- R1 open: 删掉「bundled or」；补一句边界——随安装器落盘的技能由 `specrune update` 维护，不在项目里改；要改规则，放项目自有 skill 或 `.specrune/spec/`。
- Fix1 fixed: `prose-audit.md:15–23` 的范围只留项目自有 skill，删「bundled or」，补边界句（安装器写入、`specrune update` 重写、要改规则放项目自有 skill 或 `.specrune/spec/`）；三副本同步。(needs a fresh round)
- R2 verified: 范围段不再含「bundled or」，边界句在位。

### F2 · minor · core/internal/specrune/assets/skills/specrune-meta/references/agent-text-budget.md:11
Evidence: 末条「别往这份文件加回某个仓库的实现路径和实验计数：技能随二进制进任何仓库，那些东西在下游不存在。」是写给维护者的提醒，却下发给所有下游读者。「实现路径」半句与同文件第 1 条矛盾：这件事已由守护测试判定（`TestAgentTextHasNoSourceRepoPaths`），正是这份文本反对的「散文重述检查已经判定的事」。「实验计数」半句没有任何检查支撑。
- R1 open: 删除该条；维护者提醒放进 `.specrune/spec/guides/skill-docs-package.md` 的 K12 行附近（规范页不下发）。
- Fix1 fixed: 删 `agent-text-budget.md` 末条；维护者提醒移到 `skill-docs-package.md` 的 K12 行后，并写明「实现路径」一面由守护测试判定；三副本同步。(needs a fresh round)
- R2 verified: 末条已删，维护者提醒在 `skill-docs-package.md` 的 K12 行后。

### F3 · minor · .specrune/spec/guides/skill-docs-package.md:135
Evidence: 「它们一旦被删，本页的路径引用会让 `specrune specs check` 变红。」校验命令是 `specrune specs --check`。实测 `specrune specs check` 只输出列表摘要并退出 0，`check` 被当成位置参数，得不到任何信号。同页其余三处写的都是 `specs --check`。
- R1 open: 改为 `specrune specs --check`。
- Fix1 fixed: `skill-docs-package.md:142` 改为 `specrune specs --check`。(needs a fresh round)
- R2 verified: 全文没有 `specs check`。

### F4 · major · core/internal/specrune/assets/skills/specrune-setup/SKILL.md:74（三副本同文）
Evidence: 「5. `specrune specs check` must pass before you report done.」这是 setup 的收尾门禁，实际恒通过（成因同 F3）；同一文件第 104、124 行写的是 `specs --check`。存量问题，不是本次改动引入；纳入本轮的依据是 PRD R6 新补的一句「同类写错一并订正并同步副本」。
- R1 open: 三副本的第 74 行改为 `specrune specs --check`。
- Fix1 fixed: 三副本 `specrune-setup/SKILL.md:74` 改为 `specrune specs --check`。(needs a fresh round)
- R2 verified: 三副本零命中。

### F5 · minor · prd.md（验收第 4 条）与 implement.md（验证命令）
Evidence: 原文写「`git check-ignore -v` 对两份证据文件无输出」。实测（git 2.56.1.windows.2）：带 `-v` 会打印命中的取反规则 `.specrune/.gitignore:45:!tasks/**/eval/preregistration.md` 并退出 0；不带 `-v` 才无输出、退出 1。照字面验收会把成立的结果判成失败。被检验的性质本身成立：`git ls-files --others --exclude-standard` 列出两份证据。
- Fix1 fixed: 两处改为「`--others --exclude-standard` 列出两份证据；`check-ignore` 不带 `-v` 时无输出、退出 1，带 `-v` 时命中的是 `!` 取反规则」，并加 `--no-index`，避免文件进索引后命令失去判别力。(needs a fresh round)
- R2 verified: 实测 `--others --exclude-standard` 列出两份证据；`check-ignore --no-index` 对评分卡无输出 rc=1，对 README 命中 rc=0。

### N1 · nit · core/internal/specrune/assets/skills/specrune-spec-health/SKILL.md:59-61
Evidence: 第 6 步只列「skills, their references or root rule files」，漏了 reference §1 的第一面（spec 页）；同一文件第 15–16 行的总览说的是「a prose audit of everything agents read」。
- R1 open: 第 6 步的范围枚举与 reference 对齐。
- Fix1 fixed: `specrune-spec-health/SKILL.md:45–47` 第 6 步枚举三面（spec 页、项目自有 skill 及其 references、宿主根规则文件），与 reference §1 对齐；三副本同步。(needs a fresh round)
- R2 verified: 第 6 步列了三面。

### N2 · nit · core/internal/specrune/agenttext_gate_test.go（K12 的报错输出）
Evidence: 同一路径被报两次，第二次只报裸前缀 `core/internal/`，信息量低。
- R1 deferred: 不改判定与清单。合并重复报告是可选整理，不影响红绿与修法提示。

### N3 · nit · core/internal/specrune/agenttext_gate_test.go（`sourceOnlyFragments` 的注释）
Evidence: 注释写「裸后缀与通配符不算」，但任何具体文件名（含 `x_test.go` 这类示意写法）都会命中；修法提示里的「测试名」容易被读成函数名。
- R1 open: 注释补一句：具体测试文件名一律算，示意写裸后缀 `_test.go` 或通配符 `*_test.go`。
- Fix1 fixed: `agenttext_gate_test.go:384–386` 注释补「具体测试文件名一律算，示意写裸后缀 `_test.go` 或通配符 `*_test.go`」。(needs a fresh round)
- R2 verified: 注释在位。

### N4 · nit · 三份新文本
Evidence: 「检查没红过等于没写」在 `agent-text-budget.md` 第 1 条、`specrune-update-spec/SKILL.md` 的写入闸门、`prose-audit.md` §4 各出现一次。
- R1 rejected: 不是缺陷。PRD R1–R3 明文要求三处各自自足（`TestSkillReferencesResolve` 不允许跨技能引用文件），三个入口面向不同时点。

### N5 · nit · .specrune/spec/guides/skill-docs-package.md（附录）
Evidence: 「2 个历史任务 × 3 种条件 × 每条件 3 次隔离重复」。评分卡里还有一个复现条件 A′，有效重复数也不是每条件都满 3 例（附录后文已交代）。数字与入库的评分卡对不上。评分卡自身 §5 的「+0.72」与其 §3 表的 +0.50 / +1.72 口径不一致，属凭据原文，逐字入库不改。
- R1 open: 按评分卡改写这一句的条件数与重复数；凭据不动。
- Fix1 fixed: `skill-docs-package.md:133–137` 实验句按评分卡改写：含复现条件 A′，有效重复 2–3 例（A′ 在 T2 是 2/3，另一次因泄漏判无效）；凭据原文不动。(needs a fresh round)
- R2 verified: 与评分卡 §8 一致（T1 3/3、T2 2/3、`A′-r2` 判无效、+0.23 p=0.17）。


### Round 2 已结案的发现

### R2-A · blocker · core/internal/specrune/skillsinstall.go:839-842；core/internal/cli/skills_copy_refresh_test.go:178-204
Evidence: `RefreshProjectSkillExtras` 用 `extra.Mode != SkillsModeCopy` 跳过整个落点，`mixed` 也在内。Linux 上 `go test ./internal/cli -run TestUpdateRefreshesSkillCopiesAtAlreadyLatestExit -count=1` 红：`skills_copy_refresh_test.go:199: 「已经是最新的」出口也应把落后的副本续上，实际 "old managed skill body\n"`；不带过滤 `go test ./internal/specrune ./internal/cli -count=1` 是 2355 过、1 败。成因：夹具只放了 1 个技能的副本，首刷时其余技能建链接成功，聚合出 `mode:"mixed"` 并落盘，此后 update 对该落点零动作、零告警。CI 是 `.github/workflows/ci.yml:40`（ubuntu-latest）`:47-48` 跑 `task pr` → `Taskfile.yml:102-113` → `:90-100` 的 `go test ./...`，PR 门禁必红。
- R2 open: 只跳过 `symlink` 落点，`mixed` 与空 mode 都走 `installSkillsExtraRoot`；夹具改成落点里是全部受管技能的副本（或断言 mode 仍是 copy）；补 `mixed` 落点的刷新测试；在 Linux 上重跑。
- Fix1 fixed: 比建议更彻底——`RefreshProjectSkillExtras` 去掉按清单 `mode` 的过滤（PRD R8「按磁盘形态判断，不依赖清单的 mode」），形态由 `InstallSkillExtra` 逐技能看磁盘，链接形态的技能目录无事可做。cli 夹具 `seedCopyLanding` 改成落点里是全部受管技能的真实副本，形态不再取决于机器能否建链接。新增 `TestRefreshProjectSkillExtrasJudgesByDiskNotManifestMode`（copy / mixed / symlink / 空 mode 四例）与 `TestUpdateRefreshesSkillCopiesInMixedLanding`。Windows 与 WSL（Linux，无 Skip）全绿。顺带修了夹具 `runUpdate`：它每次换新的输出流，而 `App` 把 ui 环境缓存在首次绑定的流上，第二次调用的告警全写进了被丢弃的旧缓冲——`again` 类「不含刷新」断言一直是假绿。(needs a fresh round)
- R3 verified: Windows 与 Linux 的 `Skill` 测试全过，Linux 零 Skip。Linux 真实二进制复现 Round 2 的产品面场景：装之前预建 `specrune-board/USER.md` → `mode=mixed`（10 个链接 + 1 个目录）；让 board 落后一个版本后 `update --yes` 报「已刷新复制形态的技能副本 1 个文件」，副本 == 共享根、基线更新为共享根哈希、`USER.md` 原样、其余仍是链接、清单仍是 `mixed`。

### R2-A 产品面 · major · core/internal/specrune/skillsinstall.go:839-842
Evidence: 真实 Linux 二进制（`/tmp/sr-linux`，项目 `/tmp/r2lx/p2`）：装之前先建 `.claude/skills/specrune-board/`（含用户文件 `USER.md`）→ `skills install`「新建 42 / 更新 1」，清单 `mode=mixed`；让 `specrune-board/SKILL.md` 落后且基线等于旧哈希后，`update --yes` 只打印「已经是最新的。」，副本仍落后（cmp 不同），零告警；`skills status` 只报「副本漂移: 多 USER.md」，`doctor` 只报同一条且 rc=0；不带 `--force` 的 `skills install` 反而能刷新。
- R2 open: 同 R2-A 的修法；`mixed` 落点里的副本必须被 update 刷新。
- Fix1 fixed: 同 R2-A；`TestUpdateRefreshesSkillCopiesInMixedLanding` 走 `cmdUpdate` 验证 `mixed` 落点里的副本被刷新、清单 `mode` 按磁盘形态回到 `copy`。(needs a fresh round)
- R3 verified: 同 R2-A 的 Linux 真实二进制场景；`TestUpdateRefreshesSkillCopiesInMixedLanding` 两个平台都过。

### R2-1 · major · core/internal/specrune/skillslink.go:483-490
Evidence: `InspectSkillInstallWithBaseline` 只要有一条 diff 不是「改 X」就整体退回「副本漂移」。真实 Windows 二进制 doctor：落后且缺上游新增文件 →「额外落点 … 不可用: 副本漂移: 缺 references/prose-audit.md」。每次发版新增文件后都是这个形态，与 `.specrune/spec/cli-commands.md#skills-copy-refresh`「只是落后不报漂移」矛盾，还把用户引向会整份重建的 `--force`。同一技能里真有漂移加落后时（`specrune-update-spec: 副本漂移: 多 notes.md; 改 SKILL.md; 改 references/go.md`），落后部分没有被点名。
- R2 open: 「缺 X、共享根有、基线里没有 X」算落后；既有漂移又有落后时分开点名，并说明 update 只刷新落后部分、漂移的文件保留；补「改 + 缺新文件」的分类测试。
- Fix1 fixed: `InspectSkillInstallWithBaseline` 改为把差异分成两类——「改 X 且 X 仍等于基线」「缺 X 且基线里没有 X」是落后，其余是漂移——并多返回一个 `behind`（只在差异全是落后时为 true）。纯落后：detail 列出差异并给出刷新出路；并存：`副本漂移: <漂移>；另有落后于共享根的文件（<落后>），update 只刷新落后部分`。`status` 沿用 detail。新增 `TestInspectSkillInstallNamesDriftAndBehindSeparately`：只缺上游新增文件 → 落后；再加一个改动 → 分开点名；刷新后新文件补进、被改的文件原样保留。(needs a fresh round)
- R3 verified: Linux 真实二进制，共享根已写、副本未刷且含 `USER.md` 时，doctor 与 `skills status` 都报「副本漂移: 多 USER.md；另有落后于共享根的文件（改 SKILL.md），update 只刷新落后部分」；随后 `update --yes` 走「已经是最新的」出口把落后文件续上。测试两个平台都过。

### R2-2 · minor · core/internal/specrune/skillslink.go:285, 293-296
Evidence: `refresh` 闭包先 `recorded(rel, want.hash)`，`symlinkInSkillCopy` 守卫命中时只 `note` 并 `return nil`。文件没写，基线却记成新内容；下一轮 `cur != base` 落「已被改动，保留」，不 `--force` 不收敛，清单还声称已对齐。读码确认，未单独实跑。
- R2 open: 守卫命中时不记新基线（记已有基线，否则记快照哈希，都没有就不记）；补测试。
- Fix1 fixed: `refresh` 闭包改成文件写成才记新基线；守卫命中走 `keep`（记已有基线，否则记快照哈希，都没有就不记），与「已被改动」分支同一套记账。`symlinkInSkillCopy` 改为返回命中的链接路径，lstat 的 IO 错误不再被当成守卫命中吞掉，照常中断。dry-run 下也检查守卫，命中的文件不进刷新计划。新增 `TestRefreshSkillCopyKeepsBaselineWhenSymlinkGuardHits`：断言没穿过链接写入、同副本里其它文件照常刷新、被挡文件的基线保持原值（需符号链接权限；Windows 普通用户 Skip，WSL Linux 实跑通过）。(needs a fresh round)
- R3 verified: 守卫用例在 Linux 实跑通过（零 Skip）；Windows 上 Skip 属预期。

### R2-3 · minor · core/internal/specrune/skillsinstall.go:660-663
Evidence: `InstallSkills` 的 extras 段没有像 update 那样传「本次将写出的共享根内容」。真实二进制，同一落后夹具：`skills install --dry-run --json` 报 `{"updated":2,"refreshed":0,"created":1,"skipped":40,"warnings":2}`，`update --dry-run` 报将刷新 2 个文件。
- R2 open: `skills install --dry-run` 的副本判定按将写出的共享根内容，与 update 同口径。
- Fix1 fixed: `InstallSkills` 在共享根循环里收集本次将写出的内容（新增、自动更新、`--force` 覆盖；被保留的用户改动不记），dry-run 下作为 pending 传给副本判定。「pending 只在 dry-run 下生效」从两个调用方各自的清 nil 挪进 `refreshSkillCopy` 内部，只剩一处。新增 `TestUpdateSkillCopyDryRunPlanMatchesSkillsInstall`：共享根与副本一起落后时，`update --dry-run` 与 `skills install --dry-run --json` 对同一状态报同一个刷新计划，且都不写盘。(needs a fresh round)
- R3 verified: 测试两个平台都过。

### R2-4 · minor · core/internal/specrune/skillsinstall.go:853-855
Evidence: 没有逐文件基线的旧清单只有一次性证据（覆盖前的共享根快照），extras 段出错即返回，已记的基线不落盘。真实 Windows 二进制：旧清单（`jq del(.extras[0].files)`）+ 共享根升级 + A 副本 `attrib +R` → 第一次 `update --yes` rc=1「原子写入失败」，共享根已升级、清单仍无 files；解除只读重跑报「SKILL.md 已被改动，保留」，再跑同样告警，A 永久落后；`skills install --force` 才解开（同时抹掉 C 的手改）。对照（旧清单不中断）：A 刷新、B 补进、C 保留、E 被补回一次，符合 D13。
- R2 open: 覆盖共享根之前先把「副本当前内容等于快照」的逐文件哈希固化进清单并保存（update 与 `skills install` 两条路径），固化失败时告警并退回一次性证据；补「旧清单 + 首次刷新写失败 + 重跑收敛」的测试；D8 代价列同步。
- Fix1 fixed: 新增 `BootstrapProjectSkillExtraBaselines`（`cmdUpdate` 在备份之后、写模板之前调用；保存失败只告警）与 `InstallSkills` 内部的 `bootstrapExtraBaselines`（非 dry-run，写共享根之前）。两者共用 `copyBaselineFromSnapshot`：只给磁盘上是真实目录的技能固化，只记「副本当前内容 == 覆盖前共享根内容」的文件，单个落点读不了只告警、不中断。固化后与原快照判定等价（快照就是覆盖前的共享根内容），所以续跑不再需要快照。新增 `TestBootstrapBaselineSurvivesFailedFirstRefresh`：固化 → 共享根升级 → 首次刷新写失败、清单字节不变 → 不传快照重跑收敛、被改动的副本文件保留 → 再跑幂等。`design.md` D8 代价列与 `cli-commands.md#skills-copy-refresh` 的「证据来源」同步。(needs a fresh round)
- R3 verified: 测试两个平台都过。Windows 真实二进制的升级路径（发行版 v0.13.0 写的旧清单 → `update --yes`，不带 `--force`）结束后清单 `files=32`，副本与共享根 32 个文件零差异。

### R2-7 · minor · core/internal/specrune/skillsextra_test.go
Evidence: 没有测试覆盖：表第 6 行（上游停分发）、`symlinkInSkillCopy` 守卫、global scope 的复制回退经 `skills install --scope global` 刷新、「改 + 缺新文件」的 doctor/status 分类、update `--force` 下 pending 含冲突文件、写失败那一轮清单字节不变、`mixed` 落点。
- R2 open: 补齐上述测试。
- Fix1 fixed: 逐项——表第 6 行（上游停分发）`TestRefreshSkillCopyKeepsFileUpstreamStoppedDistributing`；`symlinkInSkillCopy` 守卫 `TestRefreshSkillCopyKeepsBaselineWhenSymlinkGuardHits`；global 复制回退经 `skills install --scope global` 刷新 `TestInstallSkillsGlobalScopeRefreshesCopies`；「改 + 缺新文件」的 doctor / status 分类 `TestInspectSkillInstallNamesDriftAndBehindSeparately`；update `--force` 下 pending 含冲突文件 `TestPendingSkillWritesFollowsWhatUpdateWillWrite`——这条只能白盒锁函数：同一条副本路径在带不带 `--force` 时都进计划，区别只在刷新后的内容，dry-run 输出里看不见；写失败那一轮清单字节不变 `TestBootstrapBaselineSurvivesFailedFirstRefresh`；`mixed` 落点 `TestUpdateRefreshesSkillCopiesInMixedLanding` 与 `TestRefreshProjectSkillExtrasJudgesByDiskNotManifestMode`。(needs a fresh round)
- R3 verified: 逐项核对测试存在，两个平台都过。

### 措辞 · minor · core/internal/specrune/doctor_skills.go
Evidence: 存量文案把用户删除、用户新增、「只是落后」都叫「额外落点 … 不可用: …」。「只是落后」不是不可用，与本轮「落后不报漂移」的定位不协调。
- R2 open: 落后 → 「落后于共享根」，不冠「不可用」；其余保留「漂移」措辞。
- Fix1 fixed: doctor 对纯落后改用 `<target>: 额外落点 <root>（adapter X）落后于共享根（<差异>；运行 specrune update 或 specrune skills install 刷新）`，不再冠「不可用」；漂移（含与落后并存）保留原文案。`TestInspectSkillInstallNamesDriftAndBehindSeparately` 断言纯落后时告警不含「不可用」。(needs a fresh round)
- R3 verified: Linux 真实二进制的 doctor 文案与测试一致。

### 注释表 · nit · core/internal/specrune/skillslink.go:249-253
Evidence: `refreshSkillCopy` 上方的判定表只有 5 行，把第 4 行和第 6 行的条件写混，漏了「本次新增」「用户新增」。实际分支（`:314-353`）是对的。
- R2 open: 注释表与 `cli-commands.md#skills-copy-refresh` 的 7 行对齐。
- Fix1 fixed: `refreshSkillCopy` 上方判定表改成 7 行，与规范逐行对应（含「用户新增：循环不遍历它」）。(needs a fresh round)
- R3 verified: 注释表 7 行与规范逐行对应。

### R2-5 · nit · core/internal/specrune/skillsinstall_test.go（TestInstallSkillExtraFallsBackToCopy）
Evidence: 改签名时重复粘贴了一段断言，`os.Stat` 与 `InspectSkillInstall` 各出现两次。
- R2 open: 删重复。
- Fix1 fixed: 删掉末尾重复的 `os.Stat` 与 `InspectSkillInstall` 两段断言。(needs a fresh round)
- R3 verified: 该测试只剩一份断言。

### R2-6 · nit · core/internal/cli/skills_copy_refresh_test.go（TestUpdateLeavesGlobalSkillCopiesAlone 夹具）
Evidence: 全局清单的 `Files` 用了项目式键 `.agents/skills/…`；真实全局清单的键相对共享根。
- R2 open: 改成相对共享根的键。
- Fix1 fixed: `TestUpdateLeavesGlobalSkillCopiesAlone` 夹具的全局清单 `Files` 键改成 `specrune-spec-health/references/prose-audit.md`。(needs a fresh round)
- R3 verified: 夹具键相对共享根。


### Round 1 — 2026-12-10
Diff: 工作树对 `master`（分支 `feature/agent-text-audit-skills`，未提交）：12 个已跟踪文件改动，新增 `specrune-spec-health/references/prose-audit.md`（三副本）。
Reviewer: specrune-check 角色（`acp_delegate` 派发的 reviewer，只读，runId `del_mxh0xg13_3yse`）。该轮在 30 分钟上限被终止，没有产出台账。上面的发现由主会话从它的会话记录里提取，并逐条重新核实：命令语义、`git check-ignore` 的实际输出、`specs check` 的全部出现位置、三副本的 SHA-256、验收第 2 条宽模式的命中数。
Candidate: red（F1、F4 为 major）
New: F1, F2, F3, F4, F5, N1, N2, N3, N4, N5
Verified:
- description 预算与禁用字符：`specrune-spec-health` 362 B、`specrune-update-spec` 247 B、`specrune-meta` 217 B，均不超过 1024 B，不含「冒号+空格」，原有触发词全部保留。
- K12：改动前的 `agent-text-budget.md` 对判定函数命中，报错点名文件与片段；改动后零命中。放行清单锁定的 `internal/`（无 `core/` 前缀）、裸后缀 `_test.go`、通配符 `*_test.go` 均不命中，下游合法路径不命中。
- 验收第 2 条的宽模式 `core/internal/|_test\.go|cmd/specrune|\.specrune-ablation` 对 `core/internal/specrune/assets/skills` 下的 .md 零命中；三副本逐文件 SHA-256 一致；`SKILL.md` 仍是 11 份。
- 下游冒烟（Linux，目录链接形态）：新装与升级两条路径 `prose-audit.md` 都落盘，三份新文本点名的路径与命令在下游存在，`specrune doctor` 不报技能问题。
- `.specrune/spec/guides/skill-docs-package.md` 附录点名的四个门禁（`TestAgentTextBudgets`、`TestAgentTextHasNoLiveLineAnchors`、`TestAgentTextHasNoAbsenceSelfReports`、`TestAgentTextHasNoPlaceholders`）都在 `agenttext_gate_test.go` 里，职责对应正确。
Notes:
- 复制回退形态下（Windows 普通用户即为此形态），不带 `--force` 的升级不刷新副本，留下 19 条「已改动的副本，保留；--force 才重建」。这就是本轮验收第 3 条暴露的升级缺口，已立为 PRD R8，不计入文本部分的 finding。
- `bin/specrune.exe` 是 09:10 的旧构建，内嵌的技能文本早于本轮改动，不能用于验收第 3 条的冒烟；需要重新构建后再跑。
- 本仓库 `.claude/skills` 不存在，技能清单却仍记着这个复制落点，`specrune doctor` 因此退出码 1。成因未核实，与本轮改动无关，待用户决定是否在该落点重装或移除登记。

### Round 3 至 5 已结案的发现

### R3-1 · minor · .specrune/spec/cli-commands.md；.specrune/tasks/12-10-agent-text-budget-generic/review.md
Evidence: 为登记 R2-8 / R2-4 写进 `cli-commands.md` 的增量把它顶过注入预算：`TestSpecCheckGateSpecFilesFitMaxFileBytes` 报正文 25466 B > 24576 B（改前余量约 240 B）。追加的 fix 记录让 `review.md` 涨到 27192 B，而它在 `implement.jsonl` / `check.jsonl` 里，`TestSpecCheckGateActiveManifestsFitBudget` 同样报红。PRD 验收 1、5 要求这些测试全过。
- R3 open: 两份文件回到预算内，契约与事件不丢。
- Fix1 fixed: `#skills-copy-refresh` 压缩措辞，判定表与要点一条不少；存量的说明性两节 `#delete-known-limits`、`#delete-non-goals` 原文移入 `## 附录`（内容与锚点未变，仓内没有规范引用它们），正文降到 23473 B；`review.md` 把已结案的 Round 1、Round 2 发现与 Round 1 记录移入 `## 附录`（`## Findings` 只留未结案的；事件原文与顺序不变），正文 10,679 B。`TestSpecCheckGate*` 与 `specs --check` 恢复通过。(needs a fresh round)
- R4 verified: 正文 23473 B 与 10779 B；`#delete-known-limits`、`#delete-non-goals` 在附录内各出现一次，正文与全仓规范对它们零引用；本文件正文只有 R3-1 至 R3-5，附录 22 条已结案发现的事件行逐类计数吻合；本仓库清单变化后 `TestSpecCheckGate*` 与 `specs --check` 仍通过。

### R3-2 · minor · core/internal/specrune/skillslink.go；core/internal/specrune/skillsextra_test.go
Evidence: Round 2 之后没跑过 `task lint`。本轮 `go fix -diff ./...` 对 `refreshSkillCopy` 里逐键拷贝 map 报 `maps_copy`；`golangci-lint` 对存量测试 `TestInstallSkillsBootstrapsLegacyManifestBaseline` 报 SA4006（第一段的 `res` 从未使用）。`task pr` 第一步就是 lint，PR 门禁必红。
- R3 open: lint 过。
- Fix1 fixed: 改 `maps.Copy(gone, base)`；测试第一段改 `if _, err := …`、第二段改 `res, err := …`。`task lint` 0 issues。(needs a fresh round)
- R4 verified: 重跑 `task lint`，`go fix -diff` 无输出，golangci-lint 0 issues。

### R3-3 · nit · core/internal/cli/lifecycle.go（refreshSkillCopies 汇总）
Evidence: 新增的汇总行写「将新建复制形态的技能目录」，而 update 新建的目录在能建链接的机器上是链接；dry-run 下连形态都还没定。
- R3 open: 去掉「复制形态」。
- Fix1 fixed: 改为「已新建 / 将新建技能目录 N 个」。(needs a fresh round)
- R4 verified: 文案在位。但链接形态下 update 新建技能目录时根本不会走到这行打印（见 R4-1）。

### R3-4 · minor · core/internal/cli/skills_copy_refresh_test.go（runUpdate 夹具）
Evidence: `runUpdate` 每次调用都把 `App.Stdout` / `Stderr` 换成新的 builder，而 `App` 把 ui 环境缓存在首次绑定的流上（`cli.go` 的 `uiOut` / `uiErrEnv`）。第二次调用起经 `a.uiErr().Warn` 输出的告警全部写进已被丢弃的旧缓冲；`TestUpdateRefreshesUnmodifiedSkillCopies` 的「again 不含刷新」只对 `fmt.Fprintln(a.Stdout)` 生效，对告警一直是假绿。
- R3 open: 夹具不丢输出。
- Fix1 fixed: `runUpdate` 改为重置同一对 builder、不换流。`TestUpdateKeepsMissingSkillLanding` 第二次 dry-run 的告警断言在旧夹具下必红（告警进了旧缓冲），改后通过。(needs a fresh round)
- R4 verified: overlay 对照实验（不动仓库文件）——往产品代码注入「每次都输出含『刷新』的告警」的变异：新夹具 FAIL（`收敛后的再次 update 应无事可做`），旧夹具 PASS（假绿重现），新夹具无变异 PASS。

### R3-5 · nit · core/internal/specrune/doctor_skills.go
Evidence: 用户删掉某个技能目录后，update 按「有意卸载」不补回，doctor 仍报 error「额外落点 … 不可用: 不存在」并让退出码为 1，文案没给出路（重装或移除登记）。宿主确实看不到该技能，报 error 是存量契约；本仓库现在就是这 11 条。
- R3 deferred: 存量分档不动；文案补出路属于 doctor 文案整理，另开任务，不阻断本任务。

### R4-1 · major · core/internal/cli/lifecycle.go（refreshSkillCopies 早退）；core/internal/specrune/skillslink.go（InstallSkillExtra 的「目标不存在」分支）；prd.md（落点级判定表第 3 行）
Evidence: Linux 真实二进制，链接形态（清单 `mode=symlink`、`files=0`）：删掉 `.claude/skills/specrune-board` 链接后，`update --dry-run` 与 `update --yes` 都只打印「已经是最新的。」，链接被重建；再删再跑仍重建。两个成因。(1) 链接安装从不记逐文件基线，PRD 落点级表第 3 行「记录里没有 → 新建」对链接形态等于「总是新建」，与 design D14「目录被删多半是有意卸载，自动升级不该把它装回来」冲突，也与复制形态（基线里有 → 不补回）不一致；v0.13.0 的 `update` 不碰额外落点，这是本任务引入的行为变化，波及所有能建链接的机器（Linux、macOS、CI）。(2) `refreshSkillCopies` 的早退条件没把 `Created` 算进去：update 新建技能目录且无其它输出时静默，dry-run 也不报计划。Windows 上只因「回退复制」告警才没早退，所以 Round 3 没看出来。
- R4 open: 修法待用户定（三个方案见 Round 4 Notes）。无论哪个方案，早退条件都要加 `len(res.Created) == 0`，并补「链接形态下删除不复活」「新技能落进落点并报计划」的测试。
- Fix1 fixed: 用户选方案 A。技能目录缺失时只有本次新增的技能才新建：判据是「共享根里它的 `SKILL.md` 是本次新建」（update 从 `changes.New` 推导 `addedSkillNames`，`skills install` 从共享根循环里 `info == nil` 的分支收集 `opts.AddedSkills`）或整个落点是新建的；其余按用户删除不补回、告警、基线原样带回、计入 `Kept`，`--force` 才重建。判定只有一处，上移到 `installSkillsExtraRoot`；`InstallSkillExtra` 回到「不存在就新建」。早退条件加上 `Created`。新增测试：`TestInstallSkillsKeepsDeletedSkillDirWithoutBaseline`（旧清单下也不补回）、`TestInstallSkillsCreatesLandingDirForSkillCreatedThisRun`、`TestRefreshProjectSkillExtrasCreatesLandingDirOnlyForSkillsAddedThisRun`、`TestUpdateCreatesLandingDirForSkillAddedThisRun`（只有新建时计划与汇总都报告）、`TestUpdateDoesNotResurrectDeletedSkillLink`（链接形态，Linux 实跑）。overlay 反向验证：两处判定改回旧逻辑时四条可交叉平台运行的新测试全红。规范落点级表、PRD 表与验收第 6 条、design D14 同步。(needs a fresh round)
- R5 verified: Linux 真实二进制——删掉技能链接后 `update --dry-run` 与 `--yes` 都告警且不复活；上一版没有的技能报「将新建 / 已新建技能目录 1 个」并落成链接，清单仍是 `symlink`。`TestUpdateDoesNotResurrectDeletedSkillLink` 在 Linux 实跑通过，`TestUpdateCreatesLandingDirForSkillAddedThisRun` 两个平台通过。Windows 真实二进制：无基线清单下删技能目录也不再补回（D13 在目录粒度的「补回一次」消失）。

### R2-8 · minor · core/internal/specrune/skillslink.go:77-141；core/internal/specrune/skillsinstall.go:707-750
Evidence: `InstallSkillExtra` 的「目标不存在 → 新建」不看基线，判定表第 4 行在目录粒度失效。真实 Windows 二进制：`rm -rf .claude/skills/specrune-board` 后 `update --dry-run` 只打印「已经是最新的。」（清单与内容摘要不变），`update --yes` 把目录重建，输出只有「创建目录链接失败，已回退复制」，汇总里没有新增行。对照：只删子目录 `specrune-meta/references` → 逐文件「已被删除，未补回」。PRD、design 没有记这个取舍。
- R2 open: 落点根目录被整个删除时 update 不重建落点，告警点名（`skills install` 仍可重建）；落点在、技能目录不在且基线里有该技能 → 按第 4 行不补回并告警；dry-run 与汇总要报落点新建；补测试，PRD、design 记下取舍。
- Fix1 fixed: 落点级判定先于逐技能判定，放在 `installSkillsExtraRoot`：落点根目录不存在时，update（`SkillsOptions.SkipMissingLanding`）不重建、告警点名并指向 `specrune skills install`，清单条目原样保留，dry-run 同样告警且不写；`skills install` 照常新建，并且不拿基线阻挡新建（整个落点没了不等于逐个技能被删——这一点是测试先红后补的）。技能目录不存在且基线里有它的文件：`InstallSkillExtra` 不补回、告警、基线原样带回、`Kept`，`--force` 才重建。`refreshSkillCopies` 汇总报新建的技能目录。新增 `TestRefreshProjectSkillExtrasKeepsMissingLanding`、`TestUpdateKeepsMissingSkillLanding`、`TestInstallSkillExtraKeepsDeletedSkillDirWhenBaselineExists`、`TestInstallSkillsDoesNotResurrectDeletedSkillDir`、`TestUpdateDoesNotResurrectDeletedSkillDir`。PRD 的落点级判定表已在 Round 2 后写入；`design.md` 新增 D14 记下取舍；规范 `cli-commands.md#skills-copy-refresh` 登记落点级判定表。Round 2 Notes 里「新版 CLI 会把本仓库磁盘上不存在的 `.claude/skills` 重建出来」由这一条堵住。(needs a fresh round)
- R3 verified: Windows 真实二进制：删掉整个 `.claude/skills` 后 `update --dry-run` 与 `--yes` 都不重建，告警「额外落点 .claude/skills 已不存在，不重建；需要时运行 specrune skills install」，清单条目原样（`copy`、32 条基线），`skills install` 重建；删掉 `.claude/skills/specrune-board` 后 `update` 不补回并告警「技能目录已被删除，未补回」，清单里 board 的 3 条基线仍在。相关测试两个平台都过。
- R4 reopened: 「dry-run 与汇总要报落点新建」在链接形态下不成立——新建静默，见 R4-1；落点不重建、技能目录不补回两部分维持 verified。
- Fix2 fixed: 早退条件把 `Created` 算进去；`TestUpdateCreatesLandingDirForSkillAddedThisRun` 断言只有新建时 dry-run 报「将新建技能目录 1 个」、`--yes` 的汇总报「已新建技能目录 1 个」。(needs a fresh round)
- R5 verified: 三部分都成立——落点根目录被删时 update 不重建并告警、清单条目保留；技能目录被删（有基线、无基线、链接形态）不补回并告警；只有新建时 dry-run 报「将新建技能目录 1 个」、`--yes` 的汇总报「已新建技能目录 1 个」。

### R5-1 · nit · core/internal/specrune/skillsinstall.go（技能目录被删的告警文案）
Evidence: 链接形态下用户逐个删技能链接，每次 `update` 得到逐条「技能目录已被删除，未补回；skills install --force 才重建」。想卸载的用户从文案里看不到出路（删整个落点走「不重建」，或 `specrune skills remove`）。
- R5 deferred: 文案补一句卸载出路属于润色，不影响红绿与行为；与 R3-5 的 doctor 文案一起另开任务。
