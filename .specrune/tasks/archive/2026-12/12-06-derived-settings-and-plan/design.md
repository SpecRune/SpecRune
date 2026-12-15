# 设计：派生图设置与派发计划

## 一、设置持久化

**存储**：`<dataDir>/derived-settings/<图名>.json`，内容就是 `WorkflowSettings` 的子集（用户改得动的字段）。
- 写：`graph/save` 对派生图**不写图文件**，写这份设置（原子写）。
- 读：`deriveDocument` 生成时读它，**合并到派生的默认设置之上**（用户的赢）。

**为什么不用 layouts**：`layouts/` 存的是「用户摆的位置」，语义是布局；设置是另一类用户数据，混在一起会让
「删布局 = 丢设置」。分开两个文件、都按图名归属。

## 二、`outputRoot` 的 `.` 语义

现状 `normalizeRoot('.') → undefined`（= 没配）。于是：
- 用户明确写 `.` → 存成 undefined → 下次显示 `DEFAULT_OUTPUT_ROOT`（`.workflow-lite/runs/{instance}/out`）
- 但用户看到的是 `.`（因为派生图硬编码 `.`）→ **两者不一致，改动丢失**。

修：
- **存盘**用 `WORKSPACE_ROOT` 原样（`'.'` 是合法值，与「没配」区分）；
- **显示**：`rootOf` 已经是「没配用默认」，`. ` 原样显示为「工作区根目录」；
- `normalizeRoot` 增加 `keepWorkspaceRoot` 参数，写路径时传 true。

## 三、派发计划

`plan/build` 现在直接 `compileWorkflow(repository, …)`。改：
1. 先查派生实例（`deps.derived.documentOf(name)`）或投影（`readProjection`）；
2. 有 document → 用它编译（`compileWorkflow` 需要接受「直接给 document」的重载，或抽出 `compileDocument`）；
3. 都没有 → 走原来的文件路径（文件图行为不变）。

## 四、兼容与回滚

- 文件图完全走原路径，一行不改。
- 派生图的设置文件是新增的只读回退（没有文件 = 派生默认值），删了不影响图。
- 回滚：删设置文件读取 + plan 的派生分支。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 设置单独存 + derive 合并；plan 用内存 document | 用户改动有落点；文件图路径不变 |
| B | 把设置塞进 layouts | 「删布局 = 丢设置」，语义混 |
| C | 派生图设置只留在内存 | 重启就丢，等于没修 |

选 **A**。

## 五、决策摘要

- **选择**：方案 A。
- **原因**：派生图不落盘是契约，但**用户设置必须落盘**（它是用户数据，不是派生数据）；plan 不需要图文件，只要 document。
- **代价/权衡**：多一个 `derived-settings/` 目录；`plan/build` 多一条分支。
- **影响范围**：`deriveGraph.ts`、`rpc/graph.ts`（save）、`rpc/plan.ts`、`store/paths` 或新 `store/derivedSettings.ts`、测试。
- **重新评估条件**：派生图支持更多可编辑字段时，设置文件跟着扩。

## 备注

**问题 4（md 产物加载慢）**：没诊断出来——需要知道具体入口（画布资源卡点开？右栏？）。记录在 PRD 的 Out of Scope，这一轮不动。
