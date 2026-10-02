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

## 研究结论（2026-10-02，research/00-summary.md）

- **(a)/(b) 在 OpenCode 均可行 now，无宿主能力缺口**。判定前置已满足：宿主持久化
  `session_v2.parent_id`（本机 opencode.db v2.0.21 实证；研究子代理会话的 parent_id
  指向主会话），插件 SDK `ctx.session.get` 可取 `Session.Info.parentID`，第三方插件
  （gotgenes/opencode-session-context）已跑通同路线。
- **判定机制选 parentID 而非 agent 名单**（研究裁定，证据充分）：parentID 是宿主持久化的
  权威事实、子会话一经创建不变、可按 sessionID 无限缓存；agent 名单会漂移（内置改名、
  用户自定义），只配做辅助信号。
- **(a) 三条方向性缺陷**（研究确认）：① in_progress 正文按主会话流程撰写
  （`scaffold.go:293-297`），镜像诱导子代理做主会话的活；② 主会话 finish 后父键被删
  （`active.go:925-934`），镜像退化为 no_task，把建任务引导还给可能还在收尾的子代理——
  毒性回归；③ CURRENT TASK 误读。技术优点仅 Go 侧 RPC 零改动（换传父键即可）。
- **(b) 接缝小但必须带 Go 内建兜底文案**：用户 workflow.md 缺 `delegated` 块时落
  `genericBreadcrumbBody`（"Refer to workflow.md"，对子代理零信息）；模板迁移覆盖不了
  改过 workflow.md 的存量用户（`.template-hashes.json` 机制）。详见 research/04。
- **pi 不同病**：pi 子会话逐轮注入整体关闭（`piplatform/extension.ts:1297`
  `if (childSession) return undefined`），任务上下文唯一来源是 curated prompt——
  没有矛盾块，只有静默。残留风险（运输层不触发 session_start 时闸门失效）记录于 research/02。
- **活体实证**：研究子代理自身在研究期间每轮收到矛盾注入（原文存档 research/01 附录 A）；
  opencode.db 中找到 §32.1 实录的 octagram 实现子代理（`agent="specrune-implement"`），
  其推理文本自述同一矛盾。「每次派发都复现一次仲裁」获得实证。
- **未证实点**（实现期一行日志可证，低风险）：`context` 事件 `agent` 字段在子会话的取值；
  GG/NB 真机 session_start 触发（现为 §30.3 契约前提 + 假宿主断言）。

## Requirements

- R1 块内自洽：任何会话收到的逐轮注入，不得同时出现「本会话无任务」与「全局在册任务
  且派给本会话开发者」两种口径而无所指。
- R2 作用域例外：`no_task` 的建任务引导不得到达在岗子代理（其指令所指任务的会话指针存在，
  无论绑在哪个会话键下）。
- R3 角色指引：子代理会话的注入应表明其角色——任务上下文来自 curated prompt（§4.5 哨兵块），
  create/finish 等任务生命周期操作不归它管。
- R4 规格先行：§32 已随本任务登记追加（f6238f1），机制裁决后回填 §32.3 与 §32.4
  （pi 不同病结论）。
- R5 主会话语义不回归：无任务的主会话仍收到 §23 的 no_task 引导（含 §31 的 `--slug` 示例）。
- R6 若裁 (b)：新状态块必须带 Go 内建兜底文案（缺块/改过 workflow.md 的存量用户不落空引导），
  且完成 workflowtemplates/scaffold 模板源、安装副本 `.trellis/workflow.md`、
  DerivedStatuses 常量的同批更新（先例：R4 之 §31 安装副本先例 dd7a5b7）。

## Acceptance Criteria

- [x] 主会话 `task start` 后派发子代理，行为测试能断言子代理首轮注入含口径矛盾
      （仿 pi harness：假 ctx + 假 CLI，Node type-stripping 加载 plugin.ts，见 research/05）。
      ✅ 新 harness 12 断言；咬合力独立复核：Temp 副本删 role 传参 → 恰红 3 条（9/12，exit 1）。
- [x] 修复后同场景：子代理首轮注入不含 no_task 建任务引导，注入块内无口径矛盾。
      ✅ harness 12/12（临时 Go 假 CLI 驱动同一份；含「注入链活着」防假绿锚点）。
- [x] 主会话无任务时仍收到 no_task 引导（含 `--slug` 示例），行为不回归。
      ✅ harness 主会话轮绿 + `TestBreadcrumbDefaultRoleByteCompatible` 逐字节对照 +
      `workflowtemplates_notask_test.go` 钉双模板源。
- [x] pi 侧 `before_agent_start` 子会话抑制补上断言（research/05 指出的便宜补测点）。
      ✅ harness 用例 22；`minE2EChecks` 24→25（只抬不放宽）。
- [x] `core/` 下 `go build ./... && go test ./...` 全绿；若动嵌入 TS 资产，过类型检查
      （§13.4 教训：npx tsc 对照检查）。✅ 质检以 `-count=1` 强制重跑全 6 包绿 +
      `tsc --noEmit --strict`（typescript@5.7.3 + @types/node@22, nodenext）退出码 0。
      注：两条 e2e harness 在 Windows 跳过，CI ubuntu+node22 实跑兜底。
- [x] §32 与实现一致，机制裁决已回填 §32.3，pi 不同病结论已回填 §32.4。✅（9f376cd）

## Out of Scope

- 不改 §4.5 的 curated context 派发模型（子代理任务上下文的权威来源不变）。
- 不动 §23 的主会话 no_task 引导语义。
- pi 侧不修：研究已证不同病（子会话零逐轮注入），§32.4 回填记录即可；残留风险
  （运输层不触发 session_start）登记为观察项，不在本任务展开。
- agent 名单判定不做主判定（研究裁定：会漂移），至多辅助信号。

## Key Decisions

- D1（2026-10-02 用户裁决）：机制形态采 **(b) delegated 中性状态块**，判定用宿主
  parentID；(a) 父指针镜像否决留档（§32.3）。
- D2（design 裁量）：`role` 参数语义——subagent × 无指针 ⇒ delegated（替代 no_task）；
  有指针 ⇒ 现行为；缺省 ⇒ 逐字节现行为。
- D3（design 裁量）：volatile 块不动——delegated 面包屑为口径并存提供「所指」，
  R1 已自洽；改传父键 / 抑制 volatile 留作后续观察。

## Blocking Open Questions

（无——Q1 已裁决为 (b)，规划收敛，见 design.md / implement.md）

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
