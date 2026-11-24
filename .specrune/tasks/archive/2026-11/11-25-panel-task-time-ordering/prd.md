# SpecRune 面板任务时间显示与排序口径统一

## Goal

让 dsh specrune 面板的任务列表只使用一条稳定的业务时间轴：活跃任务按创建日期显示与排序，归档任务同时显示创建日期与完成日期、组内按完成日期排序；不再用文件系统 birthtime / mtime 冒充任务时间，消除归档行跨月倒挂与同秒聚簇造成的"乱序"观感。不改 CLI。

## Confirmed Facts

- 面板任务列表当前的时间来源（[client.js](../../../plugins/dsh/panel/lib/client.js#L1444-L1470)）：
  - 活跃任务：显示与排序都用任务目录 `birthtime`（宿主补的 `t.born`），`task.json.createdAt` 只作兜底；
  - 归档任务：显示与排序都用任务目录 `mtime`（宿主补的 `t.at`），`task.json.completedAt` 只作兜底；
  - 归档组头按 `archive/<YYYY-MM>/` 目录名分组，排序用 `byTimeForArchive`（[client.js](../../../plugins/dsh/panel/lib/client.js#L1499-L1515)）。
- 宿主在 `/specrune/tasks` 用 `statSync(dir)` 补 `born`（birthtime，不可用退 mtime）与 `at`（mtime）（[index.js](../../../plugins/dsh/panel/lib/index.js#L1513-L1531)）。
- `task.json` 的 `createdAt` / `completedAt` 按磁盘规范只有 `YYYY-MM-DD` 精度（[disk-format.md](../../../.specrune/spec/backend/disk-format.md#L193-L194)）；CLI 写入口固定 `time.Now().Format("2006-01-02")`（`core/internal/specrune/store.go`、`core/internal/specrune/io.go`）。不改 CLI 则任务主时间只能是日期级。
- 实测本仓库 274 个归档任务：**120 / 274（44%）** 的目录 mtime 月份与归档组头月份不一致；2026-09 组 38 条只有 2 个不同 mtime（27 条同一秒），2026-10 组 140 条只有 8 个（75 条同一秒），2026-11 组 96 条只有 19 个（18 条同一秒）；**240 / 270** 的 mtime 日期 ≠ `completedAt`；**252 / 274** 的 birthtime 日期 ≠ `createdAt`。
- 详情页头部已显示 `createdAt` / `completedAt`（[client.js](../../../plugins/dsh/panel/lib/client.js#L1189-L1190)），与列表的文件系统时间不同源，同一任务会出现两个"创建时间"。
- 面板是零构建手写浏览器 bundle（`client.js` 顶部注明"手写契约，零构建工具"），直接编辑 `plugins/dsh/panel/lib/client.js`；测试用 `node --test` 的源码级断言（现有 `wizard-chain.test.mjs` 已有从 `#region` 区间提取纯函数求值的先例）。
- 部署链：开发源 `plugins/dsh/panel/lib/` → 全局 npm 包 `$(npm root -g)/specrune-dsh-host/panel/lib/` → `specrune-dsh install --force` → 运行时副本 `~/.dsh/specrune/panel/lib/`（[dsh-panel-state.md](../../../.specrune/spec/backend/dsh-panel-state.md#panel-deploy-to-runtime)）。只改仓库源不部署，DSH 加载的仍是旧代码。

## Requirements

1. **活跃任务**：时间列只显示 `创建 YYYY-MM-DD`，取值 `task.json.createdAt`；排序按同一值（默认倒序）。`createdAt` 缺失时显示 `创建 —`，排最后。
2. **归档任务**：时间列同时显示 `创建 YYYY-MM-DD · 完成 YYYY-MM-DD`，分别取 `task.json.createdAt` 与 `task.json.completedAt`；组内排序按 `completedAt`（缺失时回退 `createdAt`，`完成 —`），归档组仍按 `archiveMonth` 倒序分组。归档行的时间列不得出现文件系统 `mtime`。
3. **任务列表完全退出文件系统时间**：`t.born` / `t.at` 不再参与任务行的显示或排序，也不进入 tooltip；任务行的时间只来自 `task.json`。
4. **列表与详情同源**：详情页继续显示 `createdAt` / `completedAt`，与列表使用同一字段；同一任务不再出现两个不同的"创建时间"。
5. **排序规则**：`从晚到早 / 从早到晚` 开关对活跃（创建日期）与归档（完成日期）生效；同日期按目录名升序稳定排序，不随方向翻转；无时间任务无论方向恒排最后。归档组头保留 `归档 · YYYY-MM`，tooltip 说明"按归档月份分组，组内按完成日期排序"；排序按钮 tooltip 说明当前排序依据。
6. **纯函数与测试**：时间取值、标签、比较器抽到 `#region task-time-pure` 区间，在现有 `plugins/dsh/panel/test/source.test.mjs` 追加用例（沿用其源码级断言与 region 提取方式）覆盖：活跃/归档取值、completedAt 缺失回退、无时间排最后、升降序、同日稳定序、归档两个日期标签。

## 验收标准

- [ ] 活跃任务行只显示 `创建 YYYY-MM-DD`，排序键与显示值一致；不再出现目录 birthtime 的时分秒。
- [ ] 归档任务行同时显示 `创建 YYYY-MM-DD · 完成 YYYY-MM-DD`（完成缺失显示 `完成 —`），组内排序按完成日期；不再出现 mtime 导致的跨月行时间或同秒聚簇。
- [ ] 任务详情与列表对同一任务显示相同的创建/完成日期，不再出现两套"创建时间"。
- [ ] 排序开关 `从晚到早 / 从早到晚` 对活跃和归档均生效；同日期按目录名稳定，无时间任务恒排最后。
- [ ] `node --test plugins/dsh/panel/test/*.test.mjs` 通过，新增时间纯函数用例覆盖上述边界。

## 交付物

- `plugins/dsh/panel/lib/client.js`：`#region task-time-pure` 纯函数区间 + 任务行时间标签/排序改造 + 排序与归档组 tooltip 文案。
- `plugins/dsh/panel/test/source.test.mjs`：追加时间纯函数用例（活跃/归档取值、缺失回退、升降序、同日稳定、无时间排最后）与生产实现守卫；不新增测试文件、不改 `Taskfile.yml`。
- 部署验证：开发源 → 全局包 → `specrune-dsh install --force` → 运行时副本 `diff` 逐字节一致。

## Out of Scope

- 不改 CLI、`task.json` 格式及 `createdAt` / `completedAt` 的日期精度。
- 不改任务详情「记录」「调研」维度各自的文件时间与排序（它们不是任务主时间）。
- 不改工作树的 `lastCommit`、项目版本徽章等其他时间显示。
- 不做"最近活动"混合排序（本期不引入第三个时间源）。
- 不新增 `updatedAt` 或任何持久化字段。

## Open Questions

无。用户已确认显示口径：活跃行显示创建日期；归档行同时显示创建日期与完成日期。

---

## Coverage taxonomy

| # | 类 | 状态 |
|---|---|---|
| 1 | Goal & scope | covered（Goal / Out of Scope，单一业务时间轴） |
| 2 | Domain & data | covered（只用 task.json 的 createdAt / completedAt / archiveMonth，不改格式） |
| 3 | Interaction & states | covered（活跃、归档、排序开关、无时间、完成日期缺失） |
| 4 | Non-functional quality | covered（纯前端渲染，无新增请求/写盘，排序 O(n log n)，零构建） |
| 5 | Integration & dependencies | covered（不改 CLI / 宿主路由；部署链按 panel-deploy-to-runtime） |
| 6 | Edge cases & failure handling | covered（缺失字段、非法日期、同日、跨月归档、空列表） |
| 7 | Constraints & trade-offs | covered（日期精度由 CLI 固定；牺牲秒级显示换取稳定排序） |
| 8 | Completion signals | covered（Acceptance Criteria + task-time 纯函数测试） |

## Implicit requirements sweep

| 行 | 判定 |
|---|---|
| 崩溃不丢数据 | not-applying —— 只读展示，不写任何数据 |
| 敏感 / 个人数据 | not-applying —— 仅任务日期，无个人信息 |
| 权限 | not-applying —— 不新增任何权限或访问面 |
| 审计 —— 谁改了什么 | not-applying —— 前端只读渲染 |
| 失败时用户看到什么 | applied —— 无时间/非法日期显示 `—` 并排最后，不空行、不 NaN；已完成但缺完成日期标注 `完成 —` |
| 兼容性承诺 | applied —— 不改 task.json、CLI、宿主路由；仅改面板客户端；排序开关语义保持"从晚到早/从早到晚" |
| 无障碍 / 本地化 | applied —— 日期 `YYYY-MM-DD` 不依赖本地化格式；tooltip 用中文；排序不依赖颜色 |

## Anti-goals（即使能跑，任一条命中即判交付失败）

1. 任务行仍出现文件系统 birthtime / mtime 的时分秒或跨月时间——等于没解决"多时间维度"。
2. 列表与详情对同一任务仍显示两个不同的"创建时间"。
3. 显示与排序不同源：行上显示一个日期、实际按另一个日期排。
4. 为补精度而改 CLI、task.json 格式或新增持久化字段——用户明确不改 CLI。
5. 只改仓库源未部署到运行时副本，DSH 实际加载的仍是旧代码。
