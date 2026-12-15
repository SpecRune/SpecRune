# 设计：SpecRune 步骤库分类与示例修正

## 一、目标与边界

步骤库把 SpecRune 的 14 步单独一组；1.1 改用「需求探索」（explore）。改动全在 workflow-lite fork 的 client/shared 层：

- `src/client/model/library.ts`：`explore` 预设、`PRESET_GROUPS` 分组定义。
- `src/client/ui/editor/Library.tsx`：新增「SpecRune 步骤」节。
- `src/client/i18n/library.ts`：`explore` 与分组标题文案。
- `src/shared/appearance.ts`：`explore` 的 icon/color。
- `src/host/deriveGraph.ts`：1.1 映射 `scan → explore`。
- 测试：分组、explore、映射、示例。

## 二、分组结构

```ts
export const PRESET_GROUPS: Readonly<Record<'common' | 'specrune', readonly string[]>> = {
  common: ['scan', 'implement', 'review', 'fix', 'report'],
  specrune: [
    'create-task', 'explore', 'research', 'context', 'activate', 'criteria',
    'implement', 'review', 'fix', 'rollback', 'retrospective', 'spec-update', 'commit', 'report',
  ],
}
```

- `PRESETS` 保持扁平（唯一 id），分组只引用 id；`implement/review/fix/report` 在两组各出现一次（同一预设、同一 id）。
- 步骤库渲染按组取 `PRESETS.find(id)`，找不到跳过（防御）。
- 分组顺序：基础 → 常用步骤（common）→ **SpecRune 步骤**（specrune）→ 我的步骤。

## 三、`explore` 预设

| 字段 | 值 |
|---|---|
| id | `explore` |
| label | 需求探索 / Requirement exploration |
| desc | 把需求问清楚，写下验收标准 |
| icon | `checklist` |
| color | `blue` |
| output | 无（任务 PRD 由资源卡承载） |

- 1.1 的映射改为 `explore`；派生图与 SpecRune 示例同步。

## 四、步骤库渲染

- `Library.tsx` 的 `Section` 加 `'specrune'`，`SECTIONS` 顺序 `basic → common（原 builtin）→ specrune → custom`。
- 「常用步骤」节只渲染 `common` 组（5 项），不再渲染全部 `PRESETS`。
- 「SpecRune 步骤」节渲染 `specrune` 组（14 项），可折叠、计数。
- 折叠状态沿用 `SECTIONS_KEY`（新增 `'specrune'` 值）。

## 五、兼容与回滚

- 通用组保留 `scan`（侦察），行为不变；只是 SpecRune 不再用它。
- 回滚：revert client/shared 层改动；映射回到 `scan`。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | `PRESET_GROUPS` 按 id 分组；`implement/review/fix/report` 在两组复用 | 不重复定义；同一预设出现两次是刻意（通用 + SpecRune 语境） |
| B | 为 SpecRune 建 14 个专属 id（`specrune-implement` 等） | 两组完全独立，但重复定义 4 个预设与文案，映射表也要改 |
| C | 不分组，只在 SpecRune 示例里换 1.1 | 最小改动，但不满足「步骤库专门分类」 |

选 **A**：复用 id 避免重复，分组只解决展示；1.1 换 `explore` 解决语义。

## 六、决策摘要

- **选择**：方案 A（按 id 分组、复用通用预设）。
- **原因**：同一预设在不同语境出现是合理的；不重复定义文案与样式。
- **代价/权衡**：`implement/review/fix/report` 在两组各显示一次，用户可能疑惑；用分组标题区分语境。
- **影响范围**：library.ts、Library.tsx、i18n、appearance、deriveGraph、测试。
- **重新评估条件**：若两组需要不同 prompt/产出，再拆专属 id。
