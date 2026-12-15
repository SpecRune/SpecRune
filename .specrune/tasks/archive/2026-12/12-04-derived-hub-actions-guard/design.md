# 设计：派生图在中心页的操作收口

## 一、host 守卫（五个端点）

统一判据：`(await deps.follow.index()).byName.has(name)` 命中 = 派生图。

| 端点 | 现状 | 改为 |
|---|---|---|
| `graph/versionSave` | `not_found`「图 X 不存在」 | `blocked`「跟随 SpecRune 任务的派生图实时生成，不存版本」 |
| `graph/versionLoad` | `not_found` | `blocked`（同上） |
| `graph/versionDelete` | `not_found` | `blocked`（同上） |
| `graph/rename` | 只挡目标名是派生图 | 源是派生图也 `blocked`「派生图名由任务标题决定，不能改名」 |
| `pack/scan` / `pack/export` | `readVersion` → `not_found` | `blocked`「派生图不能导出为包」 |

`graph/tags`、`graph/delete` 已有 `blocked`，不动。

## 二、客户端右栏

`HubWorkflows` 选中派生图（`selected.source === 'specrune'`）时：
- **不渲染**：`VersionList`（含「存为版本」）、`TitleEdit`（改名）、`TagRow`（标签）、`DeleteButton`、导出按钮；
- **改为渲染**：一行说明「跟随 SpecRune 任务实时生成，进度见画布」+「打开」按钮（沿用现有 `onOpen`）；
- 标题仍是图名（只读文本，不是可编辑的 `TitleEdit`）。

判据用 `source`（`WorkflowEntry.source === 'specrune'`，`followEntry` 已给），不靠名字猜。

## 三、测试

- host：四个端点（versionSave/versionLoad/versionDelete/rename）+ `pack/scan` 对派生图返回 `blocked`（文案含「派生图」）；文件图行为不变。
- 客户端：SSR 渲染 `HubWorkflows` 选中派生图 → 无 `wl-hub-version-save` / `wl-hub-wf-title` 可编辑 / 标签行 / 删除按钮 / 导出按钮；有说明文字。

## 四、兼容与回滚

- 文件图路径一行不改；派生图原本就做不了这些操作（只是报错更准）。
- 回滚：删守卫 + 恢复右栏渲染。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 隐藏 + host `blocked` | 用户已确认；文案准确、不误导 |
| B | 保留按钮但置灰 + tooltip | 占位置、仍会点、解释成本高 |
| C | 给派生图加「快照/版本」 | 内容可重建、会过时；用户已明确不做 |

选 **A**。

## 五、决策摘要

- **选择**：方案 A（隐藏 + blocked）。
- **原因**：派生图内容可重建、布局已自动存、版本语义对只读图无意义；`not_found` 是误导。
- **代价/权衡**：右栏对派生图较空（只剩说明 + 打开），但语义诚实。
- **影响范围**：`rpc/graph.ts`（4 端点）、`rpc/pack.ts`（2 端点）、`HubWorkflows.tsx`、i18n、测试。
- **重新评估条件**：需要「一次性留档/分享」时另开任务做快照导出（不进版本列表）。
