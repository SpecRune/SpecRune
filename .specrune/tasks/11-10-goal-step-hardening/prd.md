# goal 自动判断技能硬化

## Goal

对 specrune-next 技能新增的 Step 4（host goal 自动判断）做边缘场景压力测试，修复发现的缺陷，并把规则文本维护到三副本一致（内嵌源、仓库根 `.agents/skills`、全局 `~/.agents/skills`）。

## Confirmed Facts

- Step 4 现只存在于安装副本（项目 `.agents/skills/specrune-next/SKILL.md` 与全局 `~/.agents/skills`），内嵌源 `core/internal/specrune/assets/skills/specrune-next/SKILL.md` 未同步——全量重装/技能更新会与安装副本分叉（用户改动会被保留，但三副本一致性测试只比对内嵌源与仓库根副本）。
- 已实测发现并修复过一处规则缺口（paused 旧 goal 阻塞创建 → 降级规则）。
- objective 模板硬编码 "Phase 2 (dispatch specrune-implement → specrune-check → fix loop)"：与 tdd 工作流（步骤 2.1-2.5，red/green/refactor）和 dispatch inline 模式（无子代理派发）的措辞不匹配——是否构成缺陷待研究确认。
- DSH goal 语义（已实测）：每会话一个 goal；模型可 create/edit/pause，resume 与 clear 是用户专属；complete 仅限人类回合或 goal round 内；子代理回报驱动的续行不消耗 round。
- 技能正文带 Project gate 首行规则；specrune-next 是路由技能（不是执行型技能，不在 9 个执行型 projectGateRule 名单里，但含 specrune-setup 指路）。
- 仓库对技能副本有一致性闸门：TestSkillCopiesMatchEmbeddedSourceEverywhere（嵌入源 vs 仓库根 vs claude 包）、TestBrainstormSkillEmbeddedSourceMatchesInstalledCopy 等逐字节断言。

## Requirements

- R1：边缘场景矩阵测试（研究轮产出，至少覆盖）：inline dispatch 模式下模板措辞是否误导；tdd 工作流下模板与步骤号不符；任务切换（task start B 时旧 goal 归属）；canceled 任务复活（task start 复活）时 goal 语义；会话 fork/恢复后 goal disarmed 与任务 in_progress 并存；宿主无 goal 机制的静默跳过措辞；Step 4 与面包屑 todo 指令的职责重叠或冲突；goal blocked（check 不过）与修复循环继续的语义边界。
- R2：确认的缺陷修复进 Step 4 规则文本；措辞保持宿主无关、条件式。
- R3：修复同步三副本：内嵌源（core/internal/specrune/assets/skills/specrune-next/SKILL.md）、仓库根 .agents/skills、全局 ~/.agents/skills 逐字一致；claude 包内副本若被一致性闸门覆盖也同步。
- R4：一致性闸门测试（TestSkillCopiesMatchEmbeddedSourceEverywhere 等）全绿；`go test ./internal/specrune/...` 除已知环境固有 2 个失败外全绿。
- R5：走完整 specrune 流程：research → implement → 至少两轮 fresh check，Round 1 记录发现、修复轮、Round 2+ 验证至 green。

## Acceptance Criteria

- [ ] 边缘场景矩阵有书面结论（任务目录 research/ 下），每个场景标注「无缺陷 / 已修复 / 设计如此（记录理由）」。
- [ ] 确认的缺陷全部修复且三副本（含 claude 包如适用）逐字一致，闸门测试绿。
- [ ] 全量测试除 2 个已知环境固有失败外绿。
- [ ] review.md 至少两轮，最终 Verdict: green，specrune task finish 成功。

## Out of Scope

- 不把 Step 4 产品化进 Go 模板源（task start 输出方案另立任务）。
- 不修 /private/var 符号链接的 2 个环境固有测试失败。
- 不改 DSH 上游。

## Open Questions

- Q1：objective 模板是否应改为工作流无关措辞（如 "follow .specrune/workflow.md Phase 2 as routed"），避免 native/tdd/inline 三种形态各自硬编码？研究轮给结论。
