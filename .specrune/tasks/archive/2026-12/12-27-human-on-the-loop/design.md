# 设计：激活后自动闭环（human-on-the-loop）

## 架构与边界

本任务只改「提示与契约面」和守护它们的测试，不改 CLI 命令面、task schema 或宿主实现。

- 逐轮注入：`workflow.md` 的 `[workflow-state:*]` 面包屑块是模型每轮都能看到的面；步骤正文靠 `specrune context --mode phase --step N.N` 按需读取，两者都由 `DefaultWorkflowMD()` 与 `tddWorkflowMD()` 生成。
- 技能面：`core/internal/specrune/assets/skills/` 是嵌入源，项目安装副本在 `.agents/skills/`，测试要求逐字节一致；DSH 自带的 `plugins/dsh/skills/specrune-goal/SKILL.md` 是该宿主唯一的无人值守驱动说明。
- 守护：`workflow_consistency_test.go`、`agents_consistency_test.go`、`brainstormcoverage_test.go` 与 `plugins/dsh/test/goal-host-contract.test.mjs` 钉住旧停点的具体措辞；本次同步更新为新的自动闭环契约并补反向断言。

## 数据流与契约

1. Phase 1 保持现状：brainstorm 交互、`1.4` 的「Ask the user before running」是唯一确认闸门；确认后调用 `specrune task start`。模板写明清点：这是最后一次确认，之后 Phase 2/3 自动跑完，用户可随时打断。
2. Phase 2 循环：fresh check → fix → fresh check，直到 green。green 不变（fresh、零新增 blocker/major、全部 finding 终态、check 记 `Candidate`、主会话记 `Verdict`）。blocker/major 只能修复并由下一轮 fresh check 标 `verified`；minor/nit 可带理由 `deferred`。第 3 轮仍红是**策略检查点**：重读 `prd.md`/规范/账本、加载 `specrune-break-loop`、改变方案（可回滚错误形状、补 manifest），然后继续 fresh 轮；不交出账本。硬死锁（互斥的验收标准、缺凭据/权限）才停：证据写 `review.md` 与会话记录并报告，不改验收标准。
3. Phase 3：spec 更新用可判定触发（现有 spec 句子是否会变错）；跳过时在会话记录写「no spec sentence goes stale」。决策摘要/`Promote:` 候选条件不清时留任务记录并写会话记录，不再 prompt。commit + push + 开 PR 自动完成，merge 仍归用户；随后 verify 验收标准 → `task finish` → `session record` → `task archive` → push，全程不询问。
4. finish-work / update-spec / brainstorm 去掉 `ask once`、`stop and prompt`、`otherwise prompt`；不确定 dirty path 按无关处理并记录。
5. DSH：`task start` 的用户确认即授权，在同一人类轮内为绑定任务创建 goal（默认无人值守）；移除 3 轮交账本与 blocker/major 需用户同意；`ask_user_question` 只留给硬死锁或用户自有决策。策略检查点措辞与 `specrune-review` 对齐。

## 决策摘要

### 决策 1：保留 `task start` 作为唯一人工闸门

- **选择**：Phase 1 仍由用户确认 `task start`；之后 Phase 2/3 全自动。
- **原因**：用户原话是「当一个任务已经确认开始实施之后」；规划期的需求/范围取舍仍是用户所有，激活后的执行/检查/收尾可由 agent 自己裁决。
- **代价/权衡**：执行中若出现真正需要产品意图的缺口，不能靠停下来问解决；改为写入 `review.md`/会话记录并在硬死锁时报告。
- **影响范围**：两套模板 1.4/Phase 2/Phase 3 步骤与面包屑、四份共享技能、DSH goal 技能。
- **重新评估条件**：若自动运行频繁产出违背用户意图的改动，或用户要求连 `task start` 也不确认。

### 决策 2：3 轮仍红是策略检查点，不是交接点

- **选择**：保留每 3 轮一次的策略检查点（重读需求/规范/账本、换方案、可回滚、补上下文），然后继续 fresh 轮；不再交出账本给用户。
- **原因**：用户要求「反复直到全绿」；旧 3 轮熔断的实际效果是每 3 轮停一次，且模型只在有人在场时才继续。无限相同重试会乒乓烧轮次，所以保留「必须换思路」的检查点而不是保留「停下问人」。
- **代价/权衡**：提示面无法数学保证收敛；可能在一轮里花更多轮次。硬死锁（互斥验收标准、缺凭据/权限）仍停下报告，避免死循环与伪造 green。
- **影响范围**：模板 Phase 2.2/2.3、`specrune-review` 的 Round cap、`specrune-goal` 的评审硬约束与测试 H。
- **重新评估条件**：出现无法靠换思路推进却未触发硬死锁的示例；或轮次成本不可接受。

### 决策 3：blocker/major 永远不可被 agent 处置

- **选择**：blocker/major 只能修到 verified；agent 不得 rejected/deferred。minor/nit 可带理由 deferred。
- **原因**：否则全自动模式下「不问了」最容易被用来把 blocker/major 直接 defer 到 green；这条不能因为去掉人工确认而放水。
- **代价/权衡**：极少数超出任务范围的发现只能是 minor/nit（按追溯规则本就如此）或留在会话记录 next step，不能借 blocker 扩大范围。
- **影响范围**：模板 Phase 2.2、`specrune-review`、`plugins/dsh/skills/specrune-goal`。
- **重新评估条件**：出现必须由用户接受的风险项而任务又不能停。

### 决策 4：DSH 在 `task start` 确认轮内创建 goal

- **选择**：`task start` 的人类确认同时作为 `create_goal` 的授权，在同一人类轮内为绑定任务创建 goal；技能默认行为从「用户要求无人值守才创建」改为「激活后即创建」。
- **原因**：DSH 的 goal 驱动是宿主里唯一能跨轮自动续跑、且已有大量防护（objective 固定、blocked 门槛、完成需归档）的机制；不改宿主代码即可让 DSH 也做到 human-on-the-loop。
- **代价/权衡**：goal 的 `edit/pause/resume` 仍需人类轮，运行中目标不可改；`maxGoalRounds` 用完需人调。登录/取消由 `/goal` 命令仍保留。
- **影响范围**：`plugins/dsh/skills/specrune-goal/SKILL.md` 与 `goal-host-contract.test.mjs`。
- **重新评估条件**：若 DSH 后续原生支持普通回合自动续跑，或 goal 语义变化。

### 决策 5：spec 更新用可判定触发，提升不清留记录

- **选择**：以「现有 spec 句子是否会因此变错」为触发；提升四闸门不清时留在任务记录并写会话记录，不再 prompt。
- **原因**：去掉停下来提问后，需要可执行的默认动作；留记录可审计且不打断。
- **代价/权衡**：少数本该提升的规则可能只留在记录里；由后续 spec-health/人工审阅补。
- **影响范围**：模板 3.2/3.1、brainstorm/review/finish-work/update-spec 四个技能的提升段。
- **重新评估条件**：会话记录中反复出现同一未提升候选。

### 决策 6：不新增 CLI 硬闸门

- **选择**：沿用「文本 + 面包屑 + 守护测试」，不改 `task finish`、不加 `--auto` 标志。
- **原因**：`task finish` 读 `review.md` 会引入账本解析与 schema 变更；用户诉求是交互流程，现有测试体系已能锁文案一致性。
- **代价/权衡**：模型理论上仍可能跳过循环（既有已知边界）；靠面包屑、技能与测试共同约束。
- **影响范围**：无 CLI 改动；仅测试与文档。
- **重新评估条件**：实测再次出现跳过 review 或停下询问。

## 备选方案

| 方案 | 做法 | 取舍 |
|---|---|---|
| A（选用） | 保留 `task start` 闸门，之后模板+技能+DSH goal 全自动，3 轮改策略检查点，blocker/major 只能修 | 符合用户边界；改动集中在文案与测试；仍依赖提示执行 |
| B | 完全移除人工闸门，连 `task start` 自动 | 违背「已确认开始实施之后」；规划范围/验收标准无人拍板 |
| C | 保留 3 轮后把账本交给用户 | 正是当前痛点；每 3 轮必停，无法 unattended |
| D | 去掉 3 轮检查点，无限相同重试 | 互斥标准会乒乓、烧轮次；不强制换思路 |
| E | 新增 `--auto` 模式或 `task finish` 检查 `review.md` | 需要 CLI/schema 改动与迁移；本任务非硬闸门需求 |
| F | 只改两套 workflow 模板 | 技能与 DSH goal 仍写着相反的停点，模型按手上那段执行就会继续问 |

## 兼容与迁移

- 存量任务无需迁移：`review.md` 格式、状态词、`Proof:` 规则不变；旧任务没有 `review.md` 时第一轮 check 创建。
- 存量项目的 workflow 通过 `specrune update` 三向合并或 `workflow --template native --force` 获得新模板；技能通过 `specrune skills` 升级。本仓库同步 `.specrune/workflow.md` 与 `.agents/skills` 副本，以及 `.specrune/.template-hashes.json`。
- `.agents/skills/**/*.md` 总量必须 ≤ 106496 B；当前余量 240 B，改动通过压缩措辞保持净增在预算内。
- DSH 现有 goal 行为不变（工具语义、blocked 门槛、objective 不可改）；只改创建时机与评审停点文案，契约测试同步。

## 风险与回滚

- 风险：提示面仍可能被模型忽略；缓解为面包屑直写「never ask the user / change approach / no handoff」并加反向测试禁止旧停点回流。
- 风险：技能字节棘轮超限；改动后先跑 `TestAgentTextBudgets`，超了按同义压缩处理。
- 风险：DSH 测试锁定的旧句需要逐条更新，遗漏会导致 package 测试红；按 `goal-host-contract.test.mjs` 的用例逐项对齐。
- 回滚：全部为文本与测试改动，无数据/状态迁移；单次 revert 即可恢复。任务分支 `feature/12-27-human-on-the-loop`，不合并则由用户决定。

## 验证

```bash
go test ./internal/specrune ./internal/cli
node --test plugins/dsh/test/*.mjs
bin/specrune.exe specs --check
```
