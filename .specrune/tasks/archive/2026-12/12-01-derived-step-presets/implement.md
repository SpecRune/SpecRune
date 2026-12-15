# 实施：派生图实时跟随与步骤库预设映射

> 定案见 design.md：映射与触发集合都在 workflow-lite 端（方案 A）；SpecRune 端零改动。

## 第 0 步：验证前提（不通过就停）

- [ ] 确认 `workflowSteps.ts` 的 `readCurrentStep`/`commandText` 已能读 DSH `SessionLogSnapshot`（R5-1 已修）。
- [ ] 确认 `DerivedRuns.ensure` 会更新已存在实例的 `document`（图结构可变）。
- [ ] 确认步骤库预设结构：`PRESETS`（library.ts）、`presetAppearance`（shared/appearance.ts）、`i18n/library.ts`。

## 第 1 步：触发集合（workflow-lite）

- [ ] `src/host/workflowSteps.ts` 新增 `readTriggeredSteps(query, sessionId)`：
  - 扫 `tool/call`，`name` ∈ {bash, shell, exec}，`arguments.command` 匹配 `specrune\s+context.*--mode\s+phase.*--step\s+(\d+(?:\.\d+)?)`；
  - 去重、按 workflow.md 顺序（由调用方按步骤表排序）；
  - 任何异常回 `[]`。
- [ ] `src/host/specruneTask.ts`：`ensure` 时取触发集合；空集合回退当前 phase 第一步（plan→1.1、execute→2.1、finish→3.4）。

## 第 2 步：派生图生成（deriveGraph.ts）

- [ ] `deriveDocument` 接收 `steps`（已触发步骤表，按 workflow.md 顺序过滤）。
- [ ] 步骤节点：id 保持 `1.0`/`1.1`；`label`/`description`/`icon`/`color` 来自 `SPECRUNE_STEP_PRESETS` 映射（未知步骤回退 workflow.md 标题 + 无 icon/color）。
- [ ] 资源节点：中文 label（任务 PRD/设计文档/实施计划/审查报告），`x=520`、`y=120+index*256`。
- [ ] 步骤布局：`x=80`、`y=120+index*132`（index = 已触发列表顺序）。
- [ ] 资源边（只在两端都存在时生成）：1.1→prd/design/implement（写）、prd/design/implement→2.1（读）、2.2→review（写）、review→2.3（读）。
- [ ] 步骤链：相邻已触发步骤之间生成边（含 fail/pass 分支规则：2.2→2.3 `when:fail`、2.2→3.2 `when:pass`、2.3→2.1 回环，若两端存在）。

## 第 3 步：新增 9 个预设

- [ ] `src/client/model/library.ts` 的 `PRESETS` 追加：`create-task`、`research`、`context`、`activate`、`criteria`、`rollback`、`retrospective`、`spec-update`、`commit`（id/labelKey/descKey/promptKey/output）。
- [ ] `src/client/i18n/library.ts` 补中英文案（label/desc/prompt/rule）。
- [ ] `src/shared/appearance.ts` 的 `KIND_LOOK` 补 icon/color（见 design.md 映射表）。
- [ ] 未知步骤回退：`presetAppearance` 已有通用样子。

## 第 4 步：接线与图更新

- [ ] `specruneTask.ts`：图结构变化（document JSON 不同）时更新派生实例 document，不重建实例。
- [ ] 保持状态推进（advance）与 `tracked` 去重逻辑不变。

## 第 5 步：测试

- [ ] `tests/host/workflowSteps.spec.ts`：`readTriggeredSteps` 多步去重、顺序、空集合、消息类工具不误判。
- [ ] `tests/host/deriveGraph.spec.ts`：只生成已触发步骤、预设映射（中文名/icon/color）、资源边只连已触发、布局坐标、1.0 位置。
- [ ] `tests/host/specruneTask.spec.ts`：触发集合变化 → document 更新、实例复用、状态高亮。
- [ ] `tests/client/library.spec.ts`（或既有）：9 个新预设存在且文案齐全。

## 第 6 步：验证

```bash
cd /Users/Dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
cd /Users/Dae/Downloads/codes/SpecRune && node --test plugins/dsh/test/
```

基线：workflow-lite watchKit 1 + listView 2；SpecRune locate.js 1。既有失败不计入本任务。

## 回滚

- workflow-lite 分支改动可独立回退；SpecRune 端无改动。
