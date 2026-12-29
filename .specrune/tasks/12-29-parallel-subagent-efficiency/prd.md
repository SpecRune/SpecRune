# 并发子代理优化：并行只读检查与独立任务编排

## Goal

在不破坏单任务单写者、fresh check 与主会话最终裁决的前提下，用同一冻结 diff 上的两个并行只读 check 视角降低 review 耗时。实现侧仍不并发写同一工作树，只走独立子任务与独立 worktree 的既有路径。

## Confirmed Facts

- SpecRune 不注册派发工具、不自带执行器；派发由宿主子代理工具完成，终态、超时、取消和并发都归宿主。SpecRune 不应新增调度器、队列或文件锁来模拟并发控制。
- DSH 可以把 `specrune_implement`、`specrune_check`、`specrune_research` 作为同级子代理并发调用；`maxDepth: 1` 只禁止子代理继续派生子代理，不禁止主会话并行派发。当前宿主总并发上限为 8，小任务并行会增加 token 成本与汇总开销。
- 当前 `check` 一轮同时承担只读审查、必要时就地修 mechanical/local 问题、写共享 `review.md` 的职责；修复后必须再开 fresh check。主会话独占最终 `Verdict: green` 和 `task finish`。
- `review.md` 是跨轮唯一交接物，追加写且以最后一条事件表示 finding 当前状态。两个可写的 check 并发会争用代码、`review.md` 和轮次裁决，不能直接并发。
- 2026-11-08 的 review 闭环设计明确暂缓了“Spec/Standards 双轴并行 review”；当时理由是先把 fresh → fix → repeat 闭环跑通。闭环现在已经落地，可以重新评估该候选，但现有规范仍将其列为非目标。
- 多任务、多 worktree 并行已经存在，任务与分支/工作树按会话绑定；同一任务的多个 implement 没有文件锁、合并协议或自动集成，不能安全并发。
- 派发能力因宿主而异：没有并发子代理能力、使用 inline 检查、或改动较小的任务必须继续走现有单 check / 顺序执行路径。
- 用户确认 review 通常是主要耗时点，值得优先用并行 check 提速，但边界必须先写清楚；实现侧并行仍不进入本次范围，继续走独立子任务与独立 worktree。

## Requirements

- 不新增模型工具、运输层、任务 CLI、任务 schema 或后台调度器；并发仍由宿主工具提供。
- 同一任务的实现保持单写者。实现吞吐的并行方式只能是拆成独立子任务并在隔离 worktree 中运行，集成与最终验收由主会话负责。
- 并行 check 只用于同一份冻结 diff：每个视角只读，不改代码、规范、任务工件或共享 `review.md`；发现 diff 在派发期间变化时，该轮无效并重跑。
- 并行 check 的视角必须覆盖完整现有 review 清单且各自职责明确；子代理只返回本视角发现、证据和视角结论，由主会话合并、去重并唯一写入 `review.md`。
- 只有全部视角完成、覆盖无缺口、没有新的 blocker/major 且账本 finding 全部终态时，主会话才能确认本轮 green；其余情况为 red 并进入修复/新一轮。
- 并行 check 由主会话按改动规模决定：宿主支持并发派发且改动足够大、跨需求/规范与工程质量多个维度时优先使用；小改动、inline 模式或不支持并发派发的宿主保持现有单 check 路径，不增加强制开销。

## Acceptance Criteria

- [ ] 规范明确同任务只读并行 check 的轮次、冻结 diff、完整覆盖、主会话合并和 green 条件，并明确同任务多 implement、可写多 check 仍被禁止。
- [ ] 主会话与 check 角色模板能按两个视角派发只读检查，并在不支持并发或未启用时无损退回现有单 check 路径。
- [ ] 主会话是并行轮次中 `review.md` 与最终 `Verdict` 的唯一写入者；任一视角编辑了共享文件或 diff 发生变化时，该轮不得判绿。
- [ ] 守护测试覆盖双视角职责、只读边界、主会话汇总规则、单写者约束与降级路径；相关规范与四宿主模板保持一致。
- [ ] 并行模式不新增 CLI、任务元数据或调度代码，且小任务默认流程及其文案保持不变。

## Out of Scope

- 同一任务或同一工作树内并发运行多个可写 implement，或由 SpecRune 自动解决合并冲突。
- 新增 SpecRune 自己的子代理运输层、并发队列、调度器、worktree 管理器或自动合并服务。
- 所有任务默认开启并行 check，或让 inline 检查伪装成独立 fresh check。
- 在本任务中实现跨任务/跨 worktree 的自动编排；该路径继续依赖既有任务拆分、独立会话和主会话集成。
- 为 Codex、DSH、OpenCode、Pi 各宿主分别实现原生并发控制；SpecRune 只定义可降级的派发契约与文案。

## Open Questions

- 无。范围已确认：本次只做同任务并行只读 check；实现侧并行保持独立子任务 + 独立 worktree 的既有路径，不升级为一等编排能力。

## Coverage taxonomy

- **Goal & scope** — covered：目标、确认范围与明确不做均已写清；本次只做同任务并行只读 check，跨任务实现编排不升级。
- **Domain & data** — covered：物化对象仍是冻结 diff、finding、`review.md`、任务工件；不新增任务字段或持久化类型。
- **Interaction & states** — covered：并行视角审查 → 主会话合并 → red 进入修复或 green 候选；主会话独占最终 Verdict，单 check / inline 状态保持原样。
- **Non-functional quality** — partial：只在大改动显式启用，控制 token 与延迟成本；具体规模和收益门槛留到设计阶段确认，默认关闭保证安全降级。
- **Integration & dependencies** — covered：依赖宿主并发派发能力；无并发能力、inline、小任务和不支持的宿主退回现有单 check，不改变 CLI/schema。
- **Edge cases & failure handling** — covered：视角失败或超时、diff 在轮次中变化、视角编辑文件、职责重叠或遗漏都不得判绿；主会话只合并完整结果，缺席结果需要重跑。
- **Constraints & trade-offs** — covered：不新增运输层或调度器；接受大改动下重复阅读与汇总的额外成本，换取审查墙钟时间下降。
- **Completion signals** — covered：双视角职责、只读边界、主会话单写者、降级路径与宿主模板一致性均有可测试的验收条件。

## Implicit requirements sweep

- **Crash-safe data** — applied：视角不直接写共享账本，只返回报告；主会话唯一追加写入，轮次中断不留下半份并发账本。
- **Sensitive or personal data** — not-applying：只处理仓库 diff、任务工件和审查结论，不新增个人数据流。
- **Permissions and single-writer authority** — applied：并行视角只读，主会话独占账本合并与最终裁决，禁止视角自行 close finding 或判绿。
- **Audit trail** — applied：账本保留每轮 finding 的事件和合并后的证据，视角报告不能绕过既有 append-only 记录。
- **Failure visibility** — applied：缺视角、超时、diff 被改动或宿主不支持并发时明确降级或判红，不得静默当绿。
- **Compatibility guarantees** — applied：小任务、inline 模式与不支持并发的宿主保持现有流程与文案可用。
- **Accessibility, localization, compliance** — not-applying：属于内部审查流程契约，不涉及界面、本地化或合规数据。
