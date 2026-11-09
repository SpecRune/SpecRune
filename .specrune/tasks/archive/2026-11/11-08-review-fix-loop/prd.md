# Phase 2 review 闭环：复审直到全绿

## Goal

把 Phase 2 的 implement/check 从「各跑一次」改成带账本的收敛循环：每轮由 fresh check 复审当前最终 diff，finding 记入任务目录的 `review.md`；机械问题可以就地修，但改过代码/规范/任务工件的一轮不能判绿（写账本不算编辑）；设计/判断问题交给 fix 轮。只有一轮 fresh review 不再产生新的 blocker/major、且账本里旧 finding 全部 closed（verified / rejected / deferred；fixed 只是待验证的中间态）时才允许 `task finish`。默认最多 3 轮，超限停下来把账本交给用户。覆盖 native/tdd 两套模板的 subagent 与 inline 变体，以及五个宿主的 check agent 模板。

## Confirmed Facts

- native 面包屑只写「Step 2.2 dispatch specrune-check and fix what it finds. When the check passes: task finish」，没有 fix 后再复审的指令（`core/internal/specrune/scaffold.go:343-344`；安装副本 `.specrune/workflow.md:170-175`）。
- native Phase 2.2 正文只说 check 子代理「compares the working tree against the specs and fixes what it finds」，没有轮次、账本或绿线（`.specrune/workflow.md:391-398`）。
- tdd 面包屑同样只写「Step 2.4 dispatch specrune-check and fix findings. When it passes: task finish」（`core/internal/specrune/workflowtemplates.go:157-165`）。
- `specrune-review` Step 6 把机械问题就地修、设计/判断问题报告后停止；没有「修完必须再开一轮 fresh check」，也没有 finding 台账（`core/internal/specrune/assets/skills/specrune-review/SKILL.md:95-106`）。
- check agent 模板只要求「fix mechanical and local issues ... report design calls and stop」，没有轮次、账本、或「改过就不能判绿」的约束；五个宿主源分别是 `plugins/{claude,opencode,pi,dsh}/agents/specrune-check.md` 与 `plugins/codex/agents/specrune-check.toml`，仓库内安装副本是 `.opencode/agents/specrune-check.md`、`.pi/agents/specrune-check.md`、`.codex/agents/specrune_check.toml`。
- 五平台 agent 模板由 `agents_consistency_test.go` 守护（源/安装副本一致性、共同契约句）；技能三份副本（嵌入源、`.agents/skills`、Claude 插件）由 `projectdisabled_skills_test.go` / `brainstormcoverage_test.go` 同源守护。
- 面包屑基础块有 6 行上限（`workflow_consistency_test.go:100`、`breadcrumb_content_test.go:218-222`）；tdd 的 inline 块也有 6 行上限（`tdd_dispatch_test.go:115`）。新增循环说明必须压缩进现有预算。
- `task finish` 当前只检查父/子任务状态，没有 review 闸门（`core/internal/specrune/store.go:947-957`）；本任务明确不改 CLI 和 task schema。
- `workflow sync` 只追加缺失的状态块，不改已有块正文（`core/internal/specrune/workflowsync.go:1-15`）；本仓库的 `.specrune/workflow.md` 是安装副本，需要同批刷新。

## 拆分判定

单任务。改动集中在 workflow 模板、`specrune-review` 技能与五宿主 check agent 的同一份闭环契约；拆开会让模板、技能副本与 agent 模板各自漂移，反而增加 review 轮次。

## Requirements

- **R1 Phase 2 循环**：native 与 tdd 模板都把 Phase 2 写成 `review（fresh）→ fix → review`；green 定义为「本轮无新增 blocker/major，且旧 finding 全部 closed」；默认最多 3 轮；未 green 不得进入 `task finish`。所有 Phase 2 `[required]` 步骤仍在对应阶段的面包屑块里可达，基础块不超过 6 行。
- **R2 review 技能契约**：`specrune-review` 增加「轮次与账本」段：`review.md` 的位置与格式、finding 字段（id / severity / file:line / 证据 / 状态）、每轮先验旧 finding 再找新问题、机械修复标注「待下轮验证」、改过代码/规范/任务工件的一轮不能判绿（账本写入除外）、绿线、3 轮上限与升级方式。
- **R3 check agent 契约**：五个宿主模板统一补：先读 `review.md` 并验证 open finding；把新 finding 写入账本（角色不允许写时返回给主会话落账）；只修 mechanical/local 并标注待验证；设计/判断 finding 报告后停；不派发其他 agent；只报本轮 `Candidate: green|red`，不写最终 `Verdict`、不运行 `task finish`。主会话负责循环、最终判定与收尾。
- **R4 fix 轮派发契约**：review 技能/工作流写明 fix 轮默认由 implement 子代理执行——读 `review.md` 的 open findings，逐条修复并追加 fix 记录，不自行把 finding 标为 closed；`dispatch.implement=inline` 时由主会话就地修。下一轮 fresh check 才能关闭。不新增 implement 角色模板改动。
- **R5 文档与守护**：`.specrune/spec/task-workflow.md` 与 `.specrune/spec/subagents.md` 记录闭环契约；测试在任一模板、技能副本或 agent 模板丢失关键句时变红；`.specrune/workflow.md` 安装副本刷新。

## 验收标准

- [ ] native 与 tdd 的 Phase 2 面包屑/正文都表达同一闭环：fresh review → fix → fresh review；green 条件为「无新增 blocker/major + 旧 finding 全部 closed」；最多 3 轮后升级；未 green 不进入 `task finish`。所有 Phase 2 `[required]` 步骤在对应面包屑块中可达，基础块不超过 6 行。
- [ ] `specrune-review` 三份副本逐字节一致，且都包含 `review.md` 账本格式、finding 严重级/状态、fresh 复审规则、green 定义、3 轮上限。
- [ ] 五个宿主 check agent 模板及安装副本都包含「读账本 → 验旧 finding → 记新 finding → 只修 mechanical/local 并标待验证 → 只报 Candidate、不写最终 Verdict、不运行 task finish → 不派发」的契约。
- [ ] review 技能/工作流写明 fix 轮默认由 implement 读 `review.md`、逐条修复并追加 fix 记录、不自行关闭 finding（`dispatch.implement=inline` 时主会话就地修）；下一轮 fresh check 才能关闭。
- [ ] `go test ./...` 通过；新增守护在任一宿主模板、技能副本或 inline 变体丢失关键句时失败；`specrune task validate` 与 `workflow sync --check` 保持通过。

## 交付物

- 更新 native/tdd workflow 模板与安装副本：`core/internal/specrune/scaffold.go`、`core/internal/specrune/workflowtemplates.go`、`.specrune/workflow.md`。
- 更新 `specrune-review` 技能三份副本与五平台 check agent 模板（含 `.opencode`、`.pi`、`.codex` 安装副本）。
- 更新守护测试与规范：`core/internal/specrune/*_test.go`、`.specrune/spec/task-workflow.md`、`.specrune/spec/subagents.md`。

## Out of Scope

- 不改 `task finish` / task schema / CLI；不做硬闸门。
- 不新增 Spec/Standards 双轴并行 review 子代理；保留现有单次 review 清单。
- 不由 check 子代理自动派发下一轮；循环由主会话驱动。
- 不新增 review 专用 CLI 命令；`review.md` 是任务目录里的普通 markdown。
- 不改变 `ValidateWorkflow` 的判定模型，只按新步骤更新可达性。

## Open Questions

（空）
