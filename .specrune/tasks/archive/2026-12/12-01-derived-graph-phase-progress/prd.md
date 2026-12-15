# 派生图按任务阶段补全已完成步骤

## Goal

没有显式 `--step` 调用时，派生图按任务阶段补全**已完成**的步骤，而不是只画一个代表节点：任务完成（finish）时显示完整 14 步流程 + 资源连线；进行中显示到当前步骤；避免「跟随图只剩汇总一个节点、资源全孤立」。

## Confirmed Facts

- `shownSteps(steps, triggered, phase)`（`deriveGraph.ts`）：触发集合为空时只返回 **一个**代表步骤（`PHASE_FIRST_STEP[phase]`，finish → 3.4 汇总），其余步骤不画。
- 资源边只在「两端节点都存在」时生成（1.1 写 prd/design/implement、2.1 读、2.2 写 review、2.3 读）；步骤链/分支/回环同样要求两端存在。
- 任务 `12-01-specrune-preset-group` 执行时没有跑过 `specrune context --mode phase --step N.N`，所以触发集合为空、phase=finish → 图只有 3.4 汇总 + 4 个孤立资源，用户看到「完全没有连线、流程没展现」。
- 用户此前要求「对话进行到哪画到哪、不预绘未到步骤」；任务完成时全部步骤都已走完，显示完整流程与「不预绘」不冲突。

## Requirements

1. **空触发集合时按 phase 推断已显示步骤**：
   - `finish`：全部 14 步（任务已完成，流程图完整）。
   - `execute`：从 1.0 到当前步骤（`readCurrentStep`；没有则 2.1），不画 2.2 及之后。
   - `plan`：1.0–1.5（规划阶段全部步骤）。
2. **边按已显示步骤生成**：步骤链、2.2→2.3 fail、2.2→3.2 pass、2.3→2.1 回环、资源读写边——全部步骤时齐全；部分步骤时只画两端存在的。
3. **有显式 `--step` 时保持现状**：只画已触发步骤（不回归）。
4. `shownSteps` 保持三参数（`steps, triggered, phase`）；execute 阶段固定补到 2.1（`readCurrentStep` 非空时触发集合必非空，不进入推断分支）。
5. 测试覆盖三种 phase 推断、显式触发回归、边完整性。
6. **聚合子代理会话**：`readTriggeredSteps` 用 `sessionQuery.traceSession(sessionId)` 找到 descendants（`parentSession` 指向当前会话的子会话），把主会话与子会话的 `--step` 调用取并集——派 `specrune-implement`/`specrune-check`/`specrune-research` 执行步骤时，主会话图能看到该步骤，不需要主会话自己跑 `--step`。

## Acceptance Criteria

- [ ] 任务 finish 且无 `--step` 时，派生图显示全部 14 步 + 4 资源 + 完整边（含 2.2→2.3 fail、2.2→3.2 pass、2.3→2.1 回环、资源读写）。
- [ ] 任务 execute 且无 `--step` 时，显示 1.0 到当前步骤（无则 2.1），不出现 2.2 及之后。
- [ ] 任务 plan 且无 `--step` 时，显示 1.0–1.5。
- [ ] 有显式 `--step` 时只画已触发步骤（与现状一致）。
- [ ] 子代理执行步骤时主会话图能看到：子会话跑 `--step 2.1`、主会话没跑 → 图出现 2.1（合并触发集合）。
- [ ] 既有测试 + 新增测试通过（基线失败除外）。

## 交付物

- `shownSteps` 的 phase 推断（deriveGraph.ts）
- `specruneTask` 传入当前步骤
- 测试（三种 phase、显式触发回归、边完整性）

## Out of Scope

- 修改 SpecRune 的 workflow.md
- 改变「有 --step 时只画已触发」的语义
- 资源节点自身的内容/样式

## Open Questions

- execute 阶段「当前步骤」缺失时的默认：取 2.1（execute 第一个步骤），与现有 phase 回退一致。
