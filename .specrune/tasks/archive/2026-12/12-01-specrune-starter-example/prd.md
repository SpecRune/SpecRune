# 插入示例增加 SpecRune 流程

## Goal

workflow-lite 画布空态的「插入示例流程」从单个示例改为**多示例可选**，新增一个 **SpecRune 流程示例**（14 步预设映射 + 资源节点 + 读写/分支边，布局与派生图一致），用户插入后得到一张可编辑、可执行的文件图。

## Confirmed Facts

- 现有入口：`Canvas.tsx` 的「插入示例流程」按钮（`data-testid="wl-starter"`）→ `WorkflowView.tsx` 调 `wf.edit({ type: 'addGraph', ...starterGraph(t) })`。
- `starterGraph(t)`（`src/client/model/library.ts`）返回 `{ settings, nodes, edges }`：输入节点 + 资源节点 + `PRESETS` 里的 5 个预设步骤（scan/implement/review/fix/report）+ 边。
- 任务 A 已新增 9 个预设（create-task/research/context/activate/criteria/rollback/retrospective/spec-update/commit），`PRESETS` 共 14 个；`presetAppearance(id)` 给 icon/color。
- 派生图布局（旧图一致）：步骤 `x=80`、间隔 132；资源 `x=520`、间隔 256。
- 示例是普通文件图，可编辑/可执行；与派生图（只读、不可执行）无关。

## Requirements

1. **多示例入口**：「插入示例流程」按钮改为可选多个示例（默认流程 + SpecRune 流程），选中后插入对应图。
2. **SpecRune 示例**：14 个步骤节点（中文名/icon/color 来自预设），按 workflow.md 顺序排列。
3. **资源节点**：任务 PRD / 设计文档 / 实施计划 / 审查报告（相对路径占位，提示用户按任务改）。
4. **边**：步骤链（含 `2.2→2.3` fail、`2.2→3.2` pass、`2.3→2.1` 回环）+ 资源读写边（1.1 写三份、→2.1 读、2.2 写 review、review→2.3 读）。
5. **布局**：步骤一列 `x=80`、间隔 132；资源一列 `x=520`、间隔 256。
6. 文案走 i18n（中英文）。

## Acceptance Criteria

- [ ] 画布空态「插入示例」可看到至少两个选项（默认流程 / SpecRune 流程），选择后插入对应图。
- [ ] 选 SpecRune 流程后，画布生成 14 个步骤节点（中文名/icon/color 与预设一致）+ 4 个资源节点 + 步骤链与资源读写边。
- [ ] 布局与派生图一致：步骤 `x=80`、资源 `x=520`，节点不重叠。
- [ ] 插入的图可编辑、可执行（普通文件图，不是只读派生图）。
- [ ] 既有测试 + 新增测试通过（基线失败除外）。

## 交付物

- 示例注册表与多示例入口（library.ts + Canvas.tsx / WorkflowView.tsx）
- SpecRune 示例图定义（14 步 + 资源 + 边）与 i18n 文案
- 测试（示例选择、节点/边/布局断言）

## Out of Scope

- 派生图本身的生成逻辑（任务 A 已完成）
- 修改 SpecRune 的 workflow.md
- 示例的动态跟随（示例是静态可编辑图）

## Open Questions

- 多示例入口的呈现形式（下拉菜单 vs 两个按钮 vs 对话框）——design.md 选下拉菜单，实现时按现有 UI 组件落地。
