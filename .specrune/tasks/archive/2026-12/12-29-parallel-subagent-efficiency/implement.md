# 实施计划：同任务并行只读 check

## 交付物

1. 规范与技能契约：更新 Phase 2 review、子代理派发规范和 `specrune-review`，写清双视角、只读边界、冻结 diff、主会话合并与裁决、降级路径。
2. 宿主可执行指令：四宿主 check 角色模板及安装副本、主会话 Phase 2 工作流说明，能够在大型非 inline 任务中按两个 lens 派发并在不支持时退回单 check。
3. 一致性守护：补齐规范/技能/角色模板/工作流文本测试，保证单 check 契约不回归，fan-out 边界和降级文案不被漏改。

## 开始前

- [ ] `specrune task start parallel-subagent-efficiency` 已获用户批准，当前工作树没有其他 implement/fix 写入者。
- [ ] 运行一次相关基线测试，记录修改前状态；若失败先确认是环境问题还是既有缺陷。
- [ ] 读取 `design.md` 与 `prd.md`，确认视角分工、触发条件、主会话合并规则和无效轮处理不被实现文案稀释。

## 实施步骤

### 1. 先落规范与技能契约

- [ ] 更新 `.specrune/spec/phase2-review.md`：移除“不新增 Spec/Standards 双轴并行 review”的旧非目标，新增并行只读 check 契约，写清两种模式、两个 lens 的主责覆盖、冻结 diff、只读约束、主会话唯一写账本与 Candidate/Verdict 规则、失败/降级。
- [ ] 更新 `.specrune/spec/subagent-dispatch.md` 与 `.specrune/spec/subagents.md`：把派发纪律补充为“大改动且宿主支持时可并发两个只读 check；同任务多 implement 或可写多 check 仍禁止”，并保留原宿主工具归属与终态语义。
- [ ] 保留 `core/internal/specrune/assets/skills/specrune-review/SKILL.md` 既有单 check 权威清单，只追加一句指向 Phase 2 review R8 的 fan-out 指针；完整双视角表、旧 finding 分配、只读报告、合并/裁决与降级落在 R8 和角色/工作流模板中，避免超出 agent 文本预算。
- [ ] 自查新增文案不引入新 CLI、任务字段、配置文件、JSON schema 或子代理运输层。

### 2. 让各宿主的主会话知道何时、怎么派发

- [ ] 更新 `core/internal/specrune/scaffold.go` 的 `DefaultWorkflowMD()` 与 `core/internal/specrune/workflowtemplates.go` 的 `tddWorkflowMD()` 的 Phase 2 review 正文：在现有 fresh check 段加入并行只读 fans-out 的触发条件、派发文本需带 lens/只读/轮次、小改动与不支持并发的宿主用单 check；保持面包屑步数、可达性和长度约束不变。
- [ ] 检查各宿主已有的派发提示是否需要一行同义提示；只改主会话会实际读到且已有对应测试的入口，不新增全局配置或工具参数。
- [ ] 确保主会话协议明确：先结束 implement/fix，再冻结并并发派发两个 lens；任一 lens 缺结果、写文件或 diff 变化都不能由主会话补判 green。

### 3. 更新四宿主 check 角色模板

- [ ] 更新 `plugins/pi/agents/specrune-check.md`、`plugins/opencode/agents/specrune-check.md`、`plugins/dsh/agents/specrune-check.md`、`plugins/codex/agents/specrune-check.toml`：加入 fan-out 只读模式；收到 lens 时按 `phase2-review` R8（经 `check.jsonl`）工作，只返回报告与 `LensCandidate`，不写 `review.md`、不改文件、不写最终 Verdict；未收到 lens 时保持原单 check 行为。
- [ ] 同步仓库内安装副本 `.pi/agents/specrune-check.md`、`.opencode/agents/specrune-check.md`、`.codex/agents/specrune-check.toml` 以及技能安装副本 `.agents/skills/specrune-review/SKILL.md`，逐字节对齐对应插件/核心来源。
- [ ] 检查 `specrune-before-dev`、implement 模板与 `review.md` 账本格式无需新增字段：fix 轮仍只读 open finding 并修代码，下一轮重新派发。

### 4. 更新守护测试

- [ ] 扩充 `core/internal/specrune/agents_consistency_test.go`：保留现有单 check 断言，同时锁 fan-out 角色模板必须出现只读、lens、不得提交最终 Verdict、不得自行派发等边界；安装副本继续由逐字节一致性测试守护。
- [ ] 扩充 `core/internal/specrune/workflow_consistency_test.go`：锁 Phase 2 正文包含并行只读 check 的触发/降级与单 check 保留，并避免把旧“双轴非目标”文案留回规范。
- [ ] 更新 review 守护：技能保留既有单 check 清单与 R8 指针；在 R8 规范/工作流/角色测试中锁两个 lens 的主责项、旧 finding 分配、`LensCandidate`、主会话合并/裁决与单 check/inline 不回归。
- [ ] 如改到宿主插件的派发提示或 role 测试，补对应 `plugins/*/test/package.test.mjs` 的最小断言；不添加脆弱的整段长文案逐字相等测试。

### 5. 验证与收尾

- [ ] 运行 Go 定向测试（在 `core` 模块目录）：  
  `go test ./internal/specrune -run 'Test(ReviewSkillSupportsCheckSubagent|CheckAgentsCarryReviewLoopContract|AgentInstallCopiesMatchPluginSources|Phase2ReviewLoopContract|SubagentTemplatesLoadRoleSkill)' -count=1`
- [ ] 运行涉及宿主包的 Node 测试；至少覆盖改动的角色模板/派发文案断言，例如 `node --test plugins/dsh/test/package.test.mjs plugins/opencode/test/package.test.mjs plugins/pi/test/package.test.mjs plugins/codex/test/package.test.mjs`。
- [ ] 检查 `git diff --check` 与 `git diff --stat`；人工复核没有新增调度器、CLI、schema、配置键或自动合并逻辑。
- [ ] 由新的 check 子代理按两视角 fan-out 审查本任务最终 diff，确认本条契约真的能在自身任务上通过，再交主会话确认 Verdict 与收尾。

## 风险文件与回滚点

- 核心规范 `phase2-review.md` 与 `subagents.md` 旧行为明显相反，修改时必须同时清掉“非目标”并补新契约，避免两份权威打架。
- 四宿主模板和安装副本多，最大风险是只改一部分导致测试或用户安装态仍为旧的“可写 check”；按 `TestAgentInstallCopiesMatchPluginSources` 收口。
- 工作流模板在 `scaffold.go` 与 `workflowtemplates.go` 内嵌字符串，注意只改正文、不改 Phase 2 面包屑长度或步骤可达性。
- 出问题可整体回滚本任务提交；没有数据迁移或外部持久状态需要修复。

## 验收命令摘要

- `go test ./internal/specrune -run 'Test(ReviewSkillSupportsCheckSubagent|CheckAgentsCarryReviewLoopContract|AgentInstallCopiesMatchPluginSources|Phase2ReviewLoopContract|SubagentTemplatesLoadRoleSkill)' -count=1`（cwd: `core`）
- `node --test plugins/dsh/test/package.test.mjs plugins/opencode/test/package.test.mjs plugins/pi/test/package.test.mjs plugins/codex/test/package.test.mjs`
- `git diff --check`
