# 设计：投影缓存格式版本化

## 一、版本字段

- `DerivedProjection` 加 `version: number`；常量 `PROJECTION_VERSION = 2`。
- `saveProjection` 写入 `version: PROJECTION_VERSION`（调用方不用传，内部补）。
- `readProjection`：`version !== PROJECTION_VERSION`（缺失也算旧格式）→ **`document` 保留、`steps` 清空**
  （整份 `null` 会让跨会话打开归档任务退回 phase 单步，R1-1）；`session?: string` 记录写它的会话。

## 二、为什么是「steps 作废重算」而不是「整份作废」或「就地补 at」

- 旧投影的 `steps` 缺 `at`，无法从投影本身恢复（`at` 来自会话事件）。
- **`document` 不能跟着作废**：它是跨会话打开归档任务时唯一完整的图，作废就退回 phase 单步（R1-1）。
- 重算一次的成本 = 一次 `readTriggeredSteps`（有 5 分钟会话缓存，通常几秒内）。
- 投影是只读缓存，作废没有数据损失。

## 三、兼容与回滚

- 旧投影作废 → 首次打开慢一次，之后写新投影、走 fast path。
- 回滚：去掉版本校验（旧投影重新可用，但甘特条回退零宽）。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 加 `version`，旧的无版本作废 | 干净、可演进；首次慢一次 |
| B | 只校验 `steps` 是否带 `at`（有则复用） | 不需要版本号，但「部分带 at」时判断含糊 |
| C | 启动时批量删 `projections/` | 粗暴，用户无感知但不可控 |

选 **A**。

## 四、决策摘要

- **选择**：方案 A（版本号作废）。
- **原因**：投影是可重建缓存；版本号是后续格式演进的标准做法。
- **代价/权衡**：旧投影首次打开要重算（一次）；用户可能感知到一次慢。
- **影响范围**：`projections.ts`、测试。
- **重新评估条件**：投影格式再变时递增 `PROJECTION_VERSION`。
