# Design — SpecRune 面板任务时间显示与排序口径统一

> PRD 见同目录 `prd.md`。本文只写裁决级设计与边界，实现清单见 `implement.md`。

## 架构与边界

改动**只在面板插件目录内**：产品代码是 `plugins/dsh/panel/lib/client.js`；测试用例追加到 `plugins/dsh/panel/test/source.test.mjs`。不改 `Taskfile.yml`、不改 `core/`、不改 `task.json` 格式。

| 不动 | 理由 |
|---|---|
| `plugins/dsh/panel/lib/index.js`（宿主） | `born` / `at` 字段保留继续返回，前端不再消费即可；不改宿主路由与 stat 逻辑，缩小回归面 |
| `core/`（CLI / Go） | 用户明确不改 CLI；`createdAt` / `completedAt` 的日期精度由磁盘规范固定 |
| `task.json` 格式 | 不改字段、不新增 `updatedAt`、不做迁移 |
| 详情「记录」「调研」的文件时间排序 | 它们不是任务主时间，另行处理（Out of Scope） |

改动落点（同一文件）：

| 区域 | 现状 | 改动 |
|---|---|---|
| `ProjectExpand.stampOf` | 活跃取 `born`、归档取 `at` | 改为业务日期标签：活跃 `创建 YYYY-MM-DD`、归档 `创建 YYYY-MM-DD · 完成 YYYY-MM-DD` |
| `ProjectExpand.timeOf` | 解析 `born` / `at` | 改为解析 `createdAt`（活跃）/ `completedAt \|\| createdAt`（归档） |
| `byTime` / `byTimeForArchive` | 基于文件系统时间比较 | 改为基于业务日期比较；同日期按目录名升序固定 |
| 任务行时间 span | `sp-stamp` 单值 + `建立/归档/最后写入` tooltip | 活跃单日期、归档双日期；tooltip 只讲创建/完成语义 |
| 段头排序按钮 tooltip | 只有"从晚到早" | 补充按创建/完成日期排序的说明 |
| 归档组头 | `归档 · YYYY-MM` 无说明 | tooltip 说明"按归档月份分组，组内按完成日期排序" |

测试接线：

| 文件 | 改动 |
|---|---|
| `plugins/dsh/panel/test/source.test.mjs`（修改） | 在现有源码级测试末尾追加 `#region task-time-pure` 提取与纯函数用例；沿用该文件已有的 `CLIENT` 读取与 `new Function` 提取方式 |

新增纯函数区间 `#region task-time-pure`（client.js 内，零构建工具，沿用 `wizard-chain-pure` 的可测试模式）：

```js
// #region task-time-pure
// taskTimeDate(task, archived) -> 'YYYY-MM-DD' | ''
// taskTimeLabel(task, archived) -> { primary, secondary } / 展示字符串
// compareTaskTime(a, b, archived, dirMul) -> number
// #endregion task-time-pure
```

## 数据流与契约

**输入**：`GET /specrune/tasks` 返回的 CLI `TaskSummary`（含 `createdAt` / `completedAt` / `archiveMonth` / `dir`），宿主仍补 `born` / `at`，但本设计不消费。

**时间语义契约**：

| 任务状态 | 主时间值（排序键） | 行显示 | 缺失行为 |
|---|---|---|---|
| 活跃（`archiveMonth` 为空） | `createdAt` | `创建 YYYY-MM-DD` | `创建 —`，排最后 |
| 归档（`archiveMonth` 非空） | `completedAt \|\| createdAt` | `创建 YYYY-MM-DD · 完成 YYYY-MM-DD` | 完成缺失显示 `完成 —`，排序回退创建日期 |

- **显示 = 排序**：活跃行的 `创建` 就是排序键；归档行的 `完成` 就是排序键，避免"行上显示 A、实际按 B 排"。
- **同日期稳定序**：日期毫秒相等时按 `dir` 升序（固定，不随 `sortDesc` 翻转），保证切换方向时同值组不跳动。
- **无时间**：`createdAt` 与 `completedAt` 都缺失时 `NaN`，无论升降序恒排最后，同组按 `dir` 升序。
- **归档分组**：先按 `archiveMonth`（目录名）排序，组内再按完成日期；`archiveMonth` 排序方向跟随 `sortDesc`。
- **日期解析**：只接受 `YYYY-MM-DD` 前缀（兼容未来带时间后缀的写入），按本地日期构造 `new Date(y, mo-1, d)`；非法值按缺失处理。

## 兼容与迁移

- 不新增/不修改持久化字段；旧任务 `createdAt` 必有（CLI 创建时写入），`completedAt` 可为空（`canceled` 归档任务）——已定义回退与 `完成 —`。
- `t.born` / `t.at` 仍由宿主返回，前端不消费；后续如需目录时间，可在独立字段中重新引入，不影响本次契约。
- 排序默认方向仍为 `从晚到早`，用户无感切换；日期粒度从"秒级假精度"回退到"日期级真语义"，属于有意的行为变更（PRD Goal / Out of Scope 已记录）。
- 部署：`client.js` 属零构建 bundle，直接编辑；按 `dsh-panel-state.md#panel-deploy-to-runtime` 三层链同步，不涉及数据库/配置迁移。

## 备选方案

| 方案 | 为什么不选 |
|---|---|
| **A. 业务日期：活跃 `createdAt`、归档 `completedAt`（采用）** | 唯一稳定、可解释、与详情同源的时间；日期精度是 CLI 的硬约束，排序不再被文件系统污染 |
| B. 保留文件系统 `born` / `at` 作为排序键 | 复制、迁移、`git checkout` 会重置时间：实测 44% 归档行 mtime 跨月、大段同秒聚簇，排序退化为目录名字典序——正是本次要修的乱象 |
| C. 业务日期为主、文件系统时间放 tooltip | 主显示干净，但 tooltip 仍暴露第二套时间，用户仍会问"为什么有两个创建时间"；用户已选只显示业务日期 |
| D. 引入"最近活动" = `max(createdAt, completedAt, mtime, session.created)` | 需要第三个时间源与会话扫描，语义复杂、跨列表不一致，KISS 不符；列入 Out of Scope |
| E. 改 CLI 在 `task.json` 写 ISO 时间戳 | 用户明确不改 CLI；且旧任务无法回填真实时刻，只能新任务有精度，反而形成两套数据 |

## 风险与回滚

| 风险 | 处置 |
|---|---|
| 归档行两个日期变宽，挤压标题 | 时间用 10.5px 等宽数字、`flex:none`；标题 `flex:1` 已有省略号与 tooltip；窄容器实测后再决定是否需要缩短"创建/完成"前缀 |
| 归档组头月份与行完成日期跨月（业务事实） | 组头已标"归档"，tooltip 明示"按归档月份分组、组内按完成日期"；不强行对齐 |
| 日期解析跨时区 | 全部按本地日期构造，不经过 UTC 字符串解析；仅取 `YYYY-MM-DD`，不显示时区 |
| 部署漏一层导致 GUI 仍旧 | implement.md 固定三步部署 + `diff` 校验；anti-goal #5 |
| 回滚 | 单文件 `client.js` + 一个测试文件；`git checkout -- plugins/dsh/panel/lib/client.js` 即恢复；运行时副本按旧全局包重装；无数据迁移 |
