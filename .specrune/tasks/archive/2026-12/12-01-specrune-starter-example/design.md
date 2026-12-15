# 设计：插入示例增加 SpecRune 流程

## 一、目标与边界

把画布空态的「插入示例流程」从单个 `starterGraph(t)` 改成**示例注册表 + 下拉选择**，新增 SpecRune 流程示例。改动全在 workflow-lite fork 的 client 层：

- `src/client/model/library.ts`：示例注册表与 SpecRune 示例图定义。
- `src/client/ui/canvas/Canvas.tsx` / `src/client/ui/shell/WorkflowView.tsx`：入口从单按钮改为下拉。
- `src/client/i18n/library.ts`：示例名与节点文案。

不改派生图生成、不改 SpecRune。

## 二、示例注册表

```ts
export interface StarterExample {
  id: 'default' | 'specrune'
  labelKey: LocaleKey
  build(t: T): { settings: WorkflowSettings; nodes: WorkflowNode[]; edges: StarterEdge[] }
}

export const STARTERS: readonly StarterExample[] = [
  { id: 'default', labelKey: 'starter.example.default', build: starterGraph },
  { id: 'specrune', labelKey: 'starter.example.specrune', build: specruneStarterGraph },
]
```

- 保留 `starterGraph(t)` 作为默认示例（现有行为不变）。
- 新增 `specruneStarterGraph(t)`：14 步 + 4 资源 + 边，坐标见下。

## 三、SpecRune 示例图

步骤（按 workflow.md 顺序，用任务 A 的预设 id 取中文名/icon/color）：

| 步骤 id | 预设 id | 中文名 |
|---|---|---|
| 1.0 | create-task | 创建任务 |
| 1.1 | scan | 侦察 |
| 1.2 | research | 调研 |
| 1.3 | context | 配置上下文 |
| 1.4 | activate | 激活任务 |
| 1.5 | criteria | 完成标准 |
| 2.1 | implement | 实现 |
| 2.2 | review | 审查 |
| 2.3 | fix | 修复 |
| 2.4 | rollback | 回滚 |
| 3.1 | retrospective | 调试复盘 |
| 3.2 | spec-update | 更新规范 |
| 3.3 | commit | 提交 |
| 3.4 | report | 汇总 |

- 坐标：步骤 `x=80`、`y=80 + index*132`；资源 `x=520`、`y=80 + index*256`。
- 资源：任务 PRD / 设计文档 / 实施计划 / 审查报告，`items` 用相对路径占位（`.specrune/tasks/<task>/prd.md` 等），`note` 提示按任务改。
- 边：
  - 步骤链 1.0→1.1→1.2→1.3→1.4→1.5→2.1→2.2；
  - 2.2→2.3 `when: 'fail'`；2.2→3.2 `when: 'pass'`；2.3→2.1 回环；
  - 3.2→3.3→3.4；
  - 资源读写：1.1→prd/design/implement（写）、prd/design/implement→2.1（读）、2.2→review（写）、review→2.3（读）。
- 节点 data 用 `presetData(preset, t)`（已有）生成 label/description/prompt，再加 `icon`/`color`（`presetAppearance`）。
- 步骤节点不声明 `output`：`presetData` 的 `output` 一律剥离（变量名 `_output`），产出由资源卡承载，
  避免与 1.1 / 2.2 的写边重复。

## 四、入口与交互

- 画布空态按钮「插入示例流程」改为下拉菜单（现有 UI kit 的菜单组件），两项：默认流程、SpecRune 流程。
- 选中后 `wf.edit({ type: 'addGraph', ...example.build(t) })`。
- 菜单文案走 i18n：`starter.example.default` / `starter.example.specrune`。

## 五、兼容与回滚

- 默认示例行为不变；旧图不受影响。
- 回滚：revert client 层改动；示例只是新增数据。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 「插入示例」按钮 → 下拉菜单两项 | 改动小，复用现有菜单组件；入口不增多 |
| B | 两个并列按钮（默认 / SpecRune） | 直观但占画布空态空间，示例再多就挤 |
| C | 点击后弹对话框选示例 | 最重，示例只有两个时不值 |

选 **A**：一个入口 + 下拉，扩展性好（以后加示例只加注册项）。

## 六、决策摘要

- **选择**：方案 A（下拉菜单 + 示例注册表）。
- **原因**：改动集中在 client 层，入口不膨胀，新增示例只加注册项。
- **代价/权衡**：多一次点击；菜单组件要复用现有 UI kit。
- **影响范围**：`library.ts`、`Canvas.tsx`、`WorkflowView.tsx`、`i18n/library.ts`、测试。
- **重新评估条件**：示例超过 4 个或需要分组时，改对话框/画廊。
