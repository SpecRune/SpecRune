# 派生图实时跟随进度与步骤库预设映射

## Goal

对话进行到哪个 SpecRune 步骤，派生图就实时画到哪个步骤：**只显示已触发的步骤，不预绘未到步骤**；步骤节点映射到 workflow-lite 步骤库预设（复用 5 + 新增 9），显示中文名/图标/颜色；资源节点带读写边；布局与旧图一致。

## Confirmed Facts

- workflow-lite 步骤库有 5 个内置预设：`scan`（侦察，blue）、`implement`（实现，green）、`review`（审查，amber）、`fix`（修复，coral）、`report`（汇总，teal）；icon/color 由 `presetAppearance(id)` 给出，文案在 `i18n/library.ts`。
- 旧图（上一轮方案，`~/.dsh/workflow-lite/workflows/specrune-12-01-specrune-workflow-bridge.json`）是静态坐标：步骤一列 `x=80`、间隔 132；资源一列 `x=520`、间隔 256；节点 data 带中文 label/description/icon/color/prompt；边含步骤链（`2.2→2.3#fail`、`2.2→3.2#pass`、`2.3→2.1` 回环）与资源读写边（1.1→prd/design/implement、prd/design/implement→2.1、2.2→review、review→2.3）。
- 当前派生图（`deriveGraph.ts`）：步骤从 workflow.md 全部 14 步生成（英文标题、无 icon/color），资源 `x=-380` 且无边，只生成步骤顺序链。
- 当前 workflow.md 的 14 步：1.0 Create task、1.1 Requirement exploration、1.2 Research、1.3 Configure context、1.4 Activate task、1.5 Completion criteria、2.1 Implement、2.2 Review — fresh check、2.3 Fix findings and re-review、2.4 Rollback、3.1 Debug retrospective、3.2 Spec update、3.3 Commit changes、3.4 Wrap-up reminder。
- 会话事件 `tool/call` 形状：`{ type:'tool/call', data:{ name, arguments } }`；`name='bash'` 时 `arguments.command` 是命令原文，`specrune context --mode phase --step N.N` 可从中解析（R5-1 已修）。
- DSH `sessionQuery.readSession` 返回 `{ session, inheritedEventCount, events }`。
- 派生实例在 `DerivedRuns` 内存里，`ensure` 已支持更新 document（图结构可变，实例复用）。

## Requirements

1. 派生图只包含**已触发步骤**：从会话事件收集 `specrune context --mode phase --step N.N` 的调用（去重、按 workflow.md 顺序），未触发的步骤不生成节点。
2. 图随进度**实时增长**：每轮 assemble/notify 重算触发集合，新增步骤时更新派生实例的 document；已显示节点不丢失。
3. **步骤预设映射**：14 步 → 步骤库预设；复用 `scan`/`implement`/`review`/`fix`/`report`，新增 9 个预设（调研、创建任务、配置上下文、激活任务、完成标准、回滚、调试复盘、更新规范、提交），每个带中文名/icon/color/文案/产出。
4. 步骤节点显示映射后的中文名、icon、color；保留步骤 id（如 `1.2`）作为节点 id。
5. **资源读写边**：按旧图规则生成（1.1 写 prd/design/implement、prd/design/implement→2.1 读、2.2 写 review、review→2.3 读）；只连已触发的步骤；资源节点保留中文 label。
6. **布局**：步骤一列（`x=80`，间隔 132）、资源一列（`x=520`，间隔 256）；修复 1.0 位置异常。
7. 任务刚建立、尚无任何 `--step` 调用时：派生图至少显示当前 phase 的第一步（避免空图），不预绘后续步骤。
8. 既有派生图测试更新并通过（原「全部步骤」断言改为「已触发步骤」）。

## Acceptance Criteria

- [ ] 会话只触发 1.1/1.3/1.4/2.1 时，派生图只出现这 4 个步骤节点（+ 资源），2.2 及之后不出现；触发 2.2 后该节点实时出现。
- [ ] 14 步全部映射到步骤库预设：5 个复用 + 9 个新增，节点显示中文名/icon/color。
- [ ] 资源节点有读写边（1.1→prd/design/implement、prd/design/implement→2.1、2.2→review、review→2.3），且只连已触发步骤。
- [ ] 布局与旧图一致：步骤一列 `x=80`、资源一列 `x=520`；1.0 不再出现在左下角。
- [ ] 既有测试 + 新增测试通过（workflow-lite 基线失败除外）。

## 交付物

- workflow-lite 派生图生成器改动（触发步骤集合、预设映射、资源边、布局）
- workflow-lite 步骤库新增 9 个预设（library.ts + i18n + appearance）
- 测试（派生图生成、触发集合、资源边、布局）

## Out of Scope

- SpecRune 示例（「插入示例」）——单独任务 B
- 修改 SpecRune 的 workflow.md
- 派生图执行（仍不可执行）

## Open Questions

- 新增 9 个预设的产出文件（output）与文案：按旧图语义默认（如「调研」→ research-notes.md），实现时定稿。
