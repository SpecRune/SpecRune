# 子代理会话的注入口径一致性：workflow-state 与全局任务表自洽

## Goal

子代理会话每轮收到的注入必须与其任务实境一致：不再出现「本会话 no_task（带建任务引导）+ 同块全局任务表显示在册任务」的自相矛盾；no_task 的建任务引导不得到达在岗子代理。

## 背景与确认事实（2026-10-02 诊断）

- OpenCode 插件逐轮注入挂在**每个会话**的 context 钩子上，身份键取会话自身 ID：
  `core/internal/trellis/ocplatform/plugin.ts:399`（`contextKey: opencode_${ev.sessionID}`）、
  钩子注册 `plugin.ts:575`。子代理是宿主派生的独立 session，照样走这条路径。
- 面包屑状态由**会话指针**推导，无指针即 `no_task`：`core/internal/trellis/workflow.go:312`
  （`DeriveWorkflowStatus`：无指针 → no_task）。`task start` 把指针绑在主会话键上，
  子代理自己的键下永远为空。
- 同一块注入里 `ACTIVE TASKS` / `MY TASKS` 是**全局**任务表口径，能正确显示任务在册且已派发。
  两套口径本各表其是（主会话未 start 时 `no_task` 为真），但在岗子代理场景下构成矛盾：
  它受命实现的任务指针在主会话，而它自己的键下无指针，建任务引导于是变成毒性引导。
- 上游前科（`workflow.go:296-299` 注释）：状态误报曾导致「AI 高高兴兴地去建了第二个任务」。
- 2026-10-02 外部项目实录（任务 10-02-octagram）：子代理收到矛盾注入后如实上报
  「工作流状态块与实际不符」，自行核实全局任务表与 git、未建重复任务、继续既定工作——
  处置正确，但正确性靠模型自觉，机制上每次派发都复现一次同样的仲裁。
- 现状 OpenCode 插件对子代理会话零特判（plugin.ts 内无 subagent / parentSession 分支）。

## Requirements

- R1 块内自洽：任何会话收到的逐轮注入，不得同时出现「本会话无任务」与「全局在册任务
  且派给本会话开发者」两种口径而无所指。
- R2 作用域例外：`no_task` 的建任务引导不得到达在岗子代理（其指令所指任务的会话指针存在，
  无论绑在哪个会话键下）。
- R3 角色指引：子代理会话的注入应表明其角色——任务上下文来自 curated prompt（§4.5 哨兵块），
  create/finish 等任务生命周期操作不归它管。
- R4 规格先行：§32 已随本任务登记追加（本次提交完成），机制裁决后回填 §32.3。
- R5 主会话语义不回归：无任务的主会话仍收到 §23 的 no_task 引导（含 §31 的 `--slug` 示例）。

## Acceptance Criteria

- [ ] 主会话 `task start` 后派发子代理，复现用例能断言子代理首轮注入含口径矛盾
      （回归资产形态在 design 定）。
- [ ] 修复后同场景：子代理首轮注入不含 no_task 建任务引导，注入块内无口径矛盾。
- [ ] 主会话无任务时仍收到 no_task 引导（含 `--slug` 示例），行为不回归。
- [ ] `core/` 下 `go build ./... && go test ./...` 全绿；若动嵌入 TS 资产，过类型检查
      （§13.4 教训：npx tsc 对照检查）。
- [ ] §32 与实现一致，机制裁决已回填 §32.3。

## Out of Scope

- 不改 §4.5 的 curated context 派发模型（子代理任务上下文的权威来源不变）。
- 不动 §23 的主会话 no_task 引导语义。
- pi 侧子代理是否同病：实现前 research 查证，结论回填 §32.4；同病同批修，
  不同病记录即可，不在本条写死范围。

## Blocking Open Questions

- Q1（用户裁决）：子代理注入的目标形态——(a) 解析父会话指针，镜像真实任务状态；
  (b) 新增 delegated 类中性状态块，宣告角色并禁 create/finish。推荐 (b)，
  理由与取舍见任务对话；裁决后回填 §32.3 并产出 design.md。

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
