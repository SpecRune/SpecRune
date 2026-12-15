# 设计：派生图实时跟随与步骤库预设映射

## 一、目标与边界

把派生图从「静态 14 步 + 状态高亮」改成「**按已触发步骤实时增长**」，并把步骤节点从英文通用卡换成 workflow-lite 步骤库预设（中文名 + icon/color）。改动全部落在 workflow-lite fork：

- `src/host/workflowSteps.ts`：新增「已触发步骤」解析。
- `src/host/deriveGraph.ts`：按触发集合生成步骤、资源边、旧图布局。
- `src/client/model/library.ts` + `src/client/i18n/library.ts` + `src/shared/appearance.ts`：新增 9 个预设。
- `src/host/specruneTask.ts`：每轮把触发集合交给 `deriveDocument`，图变化时更新派生实例。

SpecRune 端**零改动**（仍只 `provide` 任务事实，不解析步骤、不碰画布）。

## 二、数据流

```
assemble（SpecRune，每轮）
  → notify(task)（有订阅者）
  → workflow-lite ensure(task)
      → follow.index()（任务目录扫描，给图名/步骤表）
      → readTriggeredSteps(sessionQuery, sessionId)   // 新增：已触发步骤
      → deriveDocument({ task, steps: 已触发步骤 })     // 只生成已触发节点
      → DerivedRuns.ensure({ document })               // 图结构更新，实例复用
      → advance()（状态高亮，沿用）
```

- 触发集合来源：`tool/call` 事件里 `name='bash'` 且 `arguments.command` 匹配 `specrune context --mode phase --step N.N`；去重后按 workflow.md 顺序排列。
- 空集合回退：取当前 `phase` 的第一步（`plan → 1.1`、`execute → 2.1`、`finish → 3.4`），避免任务刚建立时是空图。
- 图变化检测：`deriveDocument` 输出按节点/边 JSON 比较；不同才更新实例 document，避免每轮重排。

## 三、步骤 → 预设映射（14 步）

| SpecRune 步骤 | 预设 id | 中文名 | icon | color | 产出 |
|---|---|---|---|---|---|
| 1.0 Create task | `create-task`（新增） | 创建任务 | clipboard | blue | 无 |
| 1.1 Requirement exploration | `scan`（复用） | 侦察 | scan | blue | scan-notes.md |
| 1.2 Research | `research`（新增） | 调研 | book | violet | research-notes.md |
| 1.3 Configure context | `context`（新增） | 配置上下文 | layers | green | 无 |
| 1.4 Activate task | `activate`（新增） | 激活任务 | rocket | amber | 无 |
| 1.5 Completion criteria | `criteria`（新增） | 完成标准 | checklist | teal | 无 |
| 2.1 Implement | `implement`（复用） | 实现 | implement | green | changes.md |
| 2.2 Review — fresh check | `review`（复用） | 审查 | review | amber | review.md |
| 2.3 Fix findings and re-review | `fix`（复用） | 修复 | fix | coral | fix-notes.md |
| 2.4 Rollback | `rollback`（新增） | 回滚 | branch | pink | 无 |
| 3.1 Debug retrospective | `retrospective`（新增） | 调试复盘 | bug | slate | 无 |
| 3.2 Spec update | `spec-update`（新增） | 更新规范 | book | violet | 无 |
| 3.3 Commit changes | `commit`（新增） | 提交 | package | olive | 无 |
| 3.4 Wrap-up reminder | `report`（复用） | 汇总 | report | teal | 无 |

- 映射表放 workflow-lite 端 `SPECRUNE_STEP_PRESETS`（步骤 id → 预设 id），未知步骤回退通用卡（`label` 用 workflow.md 标题、无 icon/color）。
- 新增预设进 `PRESETS`（library.ts）+ `i18n/library.ts`（中英文案）+ `KIND_LOOK`（appearance.ts）。
- 步骤节点 id 保持 `1.0`/`1.1` 等，预设只提供展示数据（label/description/icon/color），不改变节点 id。

## 四、资源读写边

按旧图规则，且**只在两端节点都存在时生成**：

| 步骤 | 资源 | 方向 |
|---|---|---|
| 1.1 | prd.md / design.md / implement.md | 步骤 → 资源（写） |
| 2.1 | prd.md / design.md / implement.md | 资源 → 步骤（读） |
| 2.2 | review.md | 步骤 → 资源（写） |
| 2.3 | review.md | 资源 → 步骤（读） |

资源节点 label 用中文（任务 PRD / 设计文档 / 实施计划 / 审查报告），位置 `x=520`。

## 五、布局

- 步骤：`x=80`，`y=120 + index*132`（index 是触发顺序在已触发列表里的位置）。
- 资源：`x=520`，`y=120 + index*256`。
- 1.0 位置修复：不再用 workflow.md 的全局 index，改用触发列表 index；1.0 触发时排第一。

## 六、兼容与回滚

- 派生图仍不落盘、不可执行、四道防线不变。
- 旧文件图（`specrune-12-01-...`）不受影响；它是上一轮方案的孤儿图，可另行清理。
- 回滚：revert 本任务在 workflow-lite fork 的提交；SpecRune 端无改动。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 映射与触发集合都放 workflow-lite 端 | 预设是 workflow-lite 概念，改动集中 fork；代价是 SpecRune 改流程时 fork 要同步映射 |
| B | 映射放 SpecRune 端（`steps()` 服务返回预设 id/中文名/icon/color） | SpecRune 语义归属更纯，但要改契约、测试与桥文档，且把「预设」概念带进 SpecRune |
| C | 只改中文名/icon/color，不改触发显示 | 不满足「对话进行到哪画到哪」，只解决外观 |

选 **A**：用户要的「步骤库预设」是 workflow-lite 的概念，映射与预设定义放同一端改动最小；SpecRune 端保持「只交事实」。

## 八、决策摘要

- **选择**：方案 A（映射与触发集合在 workflow-lite 端）。
- **原因**：预设归属 workflow-lite；改动集中 fork，SpecRune 零改动。
- **代价/权衡**：SpecRune 改 workflow.md 步骤时 fork 要同步映射；未知步骤回退通用卡。
- **影响范围**：`deriveGraph.ts`、`workflowSteps.ts`、`specruneTask.ts`、`library.ts`、`i18n/library.ts`、`appearance.ts`、相关测试。
- **重新评估条件**：若 SpecRune 步骤频繁变化、或第三方也要消费映射，再把映射上移到 `specrune-task` 服务。
