# SpecRune 步骤库分类与示例修正

## Goal

步骤库把 SpecRune 的 14 个步骤单独分成一组（「SpecRune 步骤」），不再和通用步骤混在「常用步骤」里；1.1 用「需求探索」替换不属于 SpecRune 的「侦察」（scan），派生图映射与 SpecRune 示例同步。

## Confirmed Facts

- 步骤库（`src/client/ui/editor/Library.tsx`）现有三节：「基础」「常用步骤」（`PRESETS`，14 个）、「我的步骤」；节可折叠、标题带计数。
- 任务 A 把 9 个 SpecRune 预设加进了 `PRESETS`，与原有 5 个通用预设（scan/implement/review/fix/report）混排，所以步骤库显示「常用步骤 14」。
- 任务 B 的 SpecRune 示例用 `SPECRUNE_STEP_PRESETS` 映射，1.1 映射到 `scan`（侦察）——用户认为侦察不属于 SpecRune 流程。
- 派生图 `deriveGraph.ts` 的 `SPECRUNE_STEP_PRESETS` 与示例共用同一映射。
- `presetAppearance(id)` 按 id 给 icon/color；`KIND_LOOK` 已含 14 个 id。

## Requirements

1. **分组结构**：`PRESETS` 之外新增分组定义——`common`（scan/implement/review/fix/report）与 `specrune`（14 步：create-task/explore/research/context/activate/criteria/implement/review/fix/rollback/retrospective/spec-update/commit/report）。
2. **步骤库新增「SpecRune 步骤」节**：渲染 SpecRune 组的 14 项（可折叠、计数），与「常用步骤」并列。
3. **新增 `explore` 预设**（需求探索）：label「需求探索」、icon/color、prompt/rule；1.1 映射从 `scan` 改为 `explore`。
4. **派生图与示例同步**：`SPECRUNE_STEP_PRESETS` 的 1.1 → `explore`；SpecRune 示例 14 步用 SpecRune 组预设，不再出现「侦察」。
5. **通用组保留**：`scan`（侦察）仍在「常用步骤」组，只是不再被 SpecRune 使用。
6. i18n 中英文案；测试覆盖分组、explore、映射。

## Acceptance Criteria

- [ ] 步骤库出现「SpecRune 步骤」分组，含 14 项（创建任务/需求探索/调研/配置上下文/激活任务/完成标准/实现/审查/修复/回滚/调试复盘/更新规范/提交/汇总），可折叠、计数正确。
- [ ] 1.1 的节点显示「需求探索」（explore），不再是「侦察」；派生图与 SpecRune 示例一致。
- [ ] SpecRune 示例 14 步全部来自 SpecRune 组，无「侦察」。
- [ ] 「常用步骤」仍含原 5 个通用预设（含侦察），行为不变。
- [ ] 既有测试 + 新增测试通过（基线失败除外）。

## 交付物

- 分组定义与 `explore` 预设（library.ts + i18n + appearance）
- 步骤库「SpecRune 步骤」分组渲染（Library.tsx）
- 映射/示例同步与测试

## Out of Scope

- 派生图生成逻辑（只改 1.1 的映射）
- 修改 SpecRune 的 workflow.md
- 步骤库之外的面板

## Open Questions

- `implement/review/fix/report` 在 SpecRune 组复用通用 id（同一预设显示两组）——design.md 选复用，避免重复定义。
