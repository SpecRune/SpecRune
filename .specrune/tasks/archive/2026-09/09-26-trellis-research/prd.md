# PRD — 让 trellis-research 真正被触发

## Goal

research 子代理的机制通道完整可用，但触发文案自相矛盾：workflow §1.2 写着"答案不在本仓库才派发"，而 research agent 的定位恰恰是查代码库和规范的。按现有文案，模型永远不会派发它。本次在规格层建立统一的触发契约，并同步修正三处消费文案，使 research 在真实场景中会被派发。

## Confirmed facts

- **机制通道无障碍**：research 是三个角色中唯一允许无 active task 运行的（`core/internal/trellis/context.go:263`），注入规范目录树概览（`context.go:529`），产物落任务 `research/` 目录、可经 manifest 进入后续阶段。
- **卡点在三处触发文案**：
  1. workflow §1.2（模板源 `core/internal/trellis/scaffold.go` `DefaultWorkflowMD()`）触发条件与 agent 定位矛盾；
  2. brainstorm skill（`core/internal/trellis/assets/skills/specrune-brainstorm/SKILL.md`）只讲 research 产物怎么进 manifest，没有"何时派发"的判断点；
  3. `core/internal/trellis/piplatform/extension.ts` 的 promptGuidelines 只有一句角色分工，无触发信号。
- **权威顺序**（仓库约定）：行为变更先落 `docs/需求规格.md`，再改模板源。
- **同步机制**：`.trellis/workflow.md` 由 `specrune update` + native 模板哈希管理；`.pi/`、`.agents/` 资产由 `InstallPiPlatform` / `InstallSharedSkills` 落盘。模板源改动后需重建二进制并刷新本仓库的 dogfood 实例。

## Requirements

1. **规格层**：`docs/需求规格.md` §4.5 新增 research 触发契约条款，作为三处文案的权威依据。
2. **workflow 模板 §1.2 改写**（`scaffold.go`）：
   - 删除否决式条件"when the answer is not in this repository"；
   - 改为三条可检查的触发线，满足任一即派发：
     a. 调查预计要读 5 个以上文件，或需要重建一个大子系统/历史模块的脉络；
     b. 答案在仓库外（依赖行为、外部 API、协议文档）且结论会影响需求；
     c. 调查过程的阅读量本身会挤占主会话上下文——即"结论写下来后细节不再需要"的那类阅读。
   - 保留既有语义：产物落 `research/*.md`、经 manifest 引用、research 只描述现状不做建议。
3. **brainstorm skill**：planning flow 第 2 步（inspect evidence）处加入派发判断——发现调查面超过触发线时，先派 trellis-research 外包调查，再继续提问循环；convergence gates 的"technical unknowns are researched or deferred"与之呼应。
4. **promptGuidelines**：改为携带触发信号的一句话版本，与上述契约语义一致。
5. **一致性**：三处文案 + 规格条款是同一契约的四种表达，措辞可因载体不同，语义必须一致。
6. **dogfood 同步**：重建二进制后刷新本仓库的 `.trellis/workflow.md`、`.agents/skills/specrune-brainstorm/SKILL.md`、`.pi/extensions/specrune/index.ts`。

## Acceptance Criteria

- [ ] `docs/需求规格.md` §4.5 含 research 触发契约条款（量化触发线）。
- [ ] `scaffold.go` 模板 §1.2 不再包含"answer is not in this repository"否决式条件，改为三条量化触发线。
- [ ] brainstorm skill 的 planning flow 含明确的 research 派发判断步骤。
- [ ] `extension.ts` promptGuidelines 含触发信号。
- [ ] 模板源仍遵守"全文件不含反引号字符"的契约（`workflowtemplates.go` 头注释）。
- [ ] native 模板哈希机制不漂移（写入后刷新哈希条目）。
- [ ] 本仓库 dogfood 实例三个文件与模板源一致。
- [ ] `go build ./...` 与 `go test ./...` 通过（`core/` 下执行）。

## Out of scope

- daemon / breadcrumb / task create 的机制层提醒（已裁决：本轮只做文案层）。
- research 产物强制进 manifest（仍为建议）。
- `.pi/agents/trellis-research.md` agent 定义改动（其定位描述本就正确，错的是触发文案）。
- tdd / channel-driven 两个非 native workflow 模板的同步（它们无 §1.2 research 节，不在本次范围）。

## Open questions

无。触发线数字（5 个文件）为合理启发式，实现期可按文案流畅度微调，不构成行为歧义。
