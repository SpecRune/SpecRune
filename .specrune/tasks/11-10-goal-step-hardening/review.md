# Review ledger

## Findings

### F1 · minor · .agents/skills/specrune-next/SKILL.md:73-78
Evidence: 研究 edge-matrix 场景 4/5 修法建议是「paused/blocked → ask the user to **resume or clear** it and continue without a goal meanwhile」「disarmed → rearm it **via the host's resume operation** when the user has asked to continue」。新文本把两条路径都写成推给用户命令:`ask the user to rearm it (most hosts: /goal resume)`、`A paused or foreign goal → most hosts deny the model clear/resume; tell the user which host command clears it`。paused goal 因此只暴露 clear 选项,用户想继续旧 goal 会被引导去 clear 再重建(绕路);且 DSH 实测模型侧在人类回合请求下可执行 update_goal resume,"deny the model clear/resume" 对 resume 过强。
- R1 open: 行为上安全(不撞 create 错、不 double goal、任务不 stall),核心缺陷(active 复用、disarmed 不重建)已修复;偏差仅在 rearm 执行者与 paused 的 resume 选项。属措辞精度提升,可与下一次文本修订合并。
- R1 deferred: minor,不阻塞 green;建议后续把 paused 分支改为 "resume or clear" 并允许模型在用户表达继续意愿的回合直接执行 host resume 操作。
- R2 verified: 现文本(:76-78)`A paused goal → the user decides: resume it when the same task should keep driving, clear it when it is stale — on most hosts both stay user commands`——resume/clear 双选项齐备、由用户裁决,与 edge-matrix 场景 4 修法("ask the user to resume or clear it")对齐;"deny the model clear/resume" 措辞全文无残留(grep -i deny 零命中)。

### F2 · nit · .agents/skills/specrune-next/SKILL.md:73
Evidence: `A goal already active for THIS task` 的全大写强调与技能其余部分(Step 1-3 无全大写强调)风格不一致。
- R1 deferred: 风格偏好,改动需四副本同批同步,churn 不值得。
- R2 verified: 现文本 `A goal already active for this same task`(:72-73),全大写强调已去除,全文无其它全大写强调残留(grep "THIS task" 无命中)。

## Rounds

### Round 1 — 2026-11-10
Diff: working tree vs HEAD(specrune-next SKILL.md 四副本 + 已知无关的 11-10-gofmt-cleanup/task.json)
Reviewer: specrune-check
Candidate: green
New: F1, F2
Verified: none
Notes:
- 7 处「需修复」逐项核对落点,全部落地:
  - 场景 1+2(模板工作流无关):objective 改为 `follow .specrune/workflow.md Phase 2 as its current breadcrumb routes it (subagent dispatch or inline)`(SKILL.md:62-63),与修法建议一致。
  - 场景 3(切换规则可执行):`edit the objective (read the current revision first)`(:79-80),去掉模型侧 clear 并列;foreign goal 的 clear 分支由 :76-78 规则覆盖。
  - 场景 4(已有 goal 复用):`A goal already active for THIS task → reuse it ... because creating over an existing goal errors`(:72-75)。
  - 场景 5(disarmed→rearm):`after a session resume it may sit disarmed — ask the user to rearm it (most hosts: /goal resume)`(:73-74)。执行者偏差记 F1。
  - 场景 8(block 判据收紧):`Block only on a circuit breaker, never on an ordinary red round ... review round cap is hit, a hard blocker ..., or the user must decide`(:81-85)。
  - 场景 10(闸门红→绿):见测试项。
  - 场景 6 可选微调(勿以 todo/reminder 冒充 goal)已加(:57-58),研究标注可选,不算过度。
- 四副本逐字节一致:`cmp` 确认内嵌源 = .agents = plugins/claude/skills = ~/.agents(绝对路径)。
- 文本质量:无 DSH/DeepSeek 专名;`/goal resume` 前有 `most hosts:` 限定;description 首行未动(diff 上下文确认);projectdisabled_skills_test.go:42-48 两条断言满足(正文含 specrune-setup 指路 :7,不含 projectGateRule 完整句),TestProjectDisableSkillGate 全量跑中绿;与 Step 1-3 无重复/冲突(Step 1 的 task start 指引与 Step 4 切换规则衔接一致)。
- 无需修复 3 项(6/7/9)未画蛇添足:场景 7 的 todo mirroring 按设计保留(:64),场景 9 无多余改动。
- 测试:`go test ./internal/specrune/ -count=1` 仅 2 个已知环境固有失败(TestInstallSkillsUpdatesUnmodifiedOutdatedFile / TestInstallSkillsKeepsUserModifiedFile,/private/var 模式);TestSkillCopiesMatchEmbeddedSourceEverywhere、TestBrainstormSkillEmbeddedSourceMatchesInstalledCopy、TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource 单独 -run 全 PASS。
- 对抗视角:规则间无自相矛盾(one goal at a time 与 completed→replace 兼容);complete 约束(:86-88)与 DSH「complete 仅限人类回合或 goal round」一致;`<task-dir>` 占位符与 Step 3 的 `<X.X>` 风格一致;未发现英文语法错误。工作区 11-10-gofmt-cleanup/task.json 的 M 为已知前任务遗留,不计入本轮。
- 本轮未编辑代码/规格/任务工件(仅写本台账),符合 green 条件;F1/F2 均 deferred。

### Round 2 — 2026-11-10
Diff: working tree vs HEAD(specrune-next SKILL.md 四副本,含主会话 F1/F2 修复;另有已知无关的 11-10-gofmt-cleanup/task.json M)
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2
Notes:
- F1 核对(:76-78):paused 分支现为双选项 "resume it when the same task should keep driving, clear it when it is stale",由用户决定;"on most hosts both stay user commands" 保留了宿主差异限定;"deny the model clear/resume" 已删(grep -i deny 全文零命中)。与 edge-matrix 场景 4 修法一致。
- F2 核对(:72-73):"THIS task" → "this same task",全文无全大写强调残留,风格统一。
- 超出 F1/F2 字面范围的一处顺带措辞:触发段由 "It has one → create exactly one goal / check whether this host" 变为 "It has one → drive the task with exactly one goal / check whether this session's host"(:55-56)。方向与 F1 同根——弱化无条件 create 指引、与 reuse 分支一致,判定为同一修复的合理组成,不开新 finding。
- 上下文衔接:reuse/disarmed 分支(:72-75)在前,paused 分支(:76-78)随后,"this same task" 与 "the same task" 指代一致,各状态分支互斥无矛盾;switching 规则(:81-82)与 block 判据(:83-87)未再变动,与 Round 1 记录一致。新句英文语法无误。
- 四副本逐字节一致:cmp 确认 .agents = 内嵌源 = plugins/claude/skills = ~/.agents(绝对路径),三份 git 副本 blob 同为 0b051f14。
- 闸门复跑:`go test ./internal/specrune/ -run "TestSkillCopies|TestProjectDisableSkillGate|TestBrainstormSkillEmbedded|TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource" -count=1` PASS(-v 确认 5 个测试均匹配均绿,exit 0)。
- 本轮未编辑代码/规格/任务工件(仅追加本台账),F1/F2 均 terminal(verified),无新 blocker/major。

### Verdict — 2026-11-10 (main session)
Verdict: green
Round 1 green（F1/F2 deferred）→ 主会话修复 F1/F2 → Round 2 green（F1/F2 verified，全 finding terminal）。
Round 2 Notes 里的触发段措辞（drive the task with exactly one goal）经查为 implement 轮派发文本原文，非夹带，接受。
