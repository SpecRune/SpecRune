# Review ledger

## Findings

### F1 · major · plugins/dsh/panel/lib/client.js:1457
Evidence: `design.md:58` 要求「非法值按缺失处理」，`design.md:52` 要求完成日期缺失时排序回退创建日期；`prd.md:23` 同样要求 completedAt 缺失回退 createdAt，`design.md:54` 要求显示与排序同源。实测从 `client.js` 提取的 `taskTimeDate({ dir: "a", createdAt: "2026-11-20", completedAt: "not-a-date" }, true)` 返回 `""`，`taskTimeValue` 返回 `NaN`：该归档行的时间标签与 `completedAt` 为空/缺失的归档行完全相同（`创建 2026-11-20 · 完成 —`），却按「无时间」恒排最后，而不是回退创建日期排序。`source.test.mjs:922-926` 只覆盖活跃任务的非法日期，未覆盖归档 completedAt 非法值的回退。建议改为 `taskTimeDay(t.completedAt) || taskTimeDay(t.createdAt)`（或等价地先做有效值回退），并补归档非法日期用例。
- R1 open: 首轮发现，当前 diff 未修复。
- Fix1 fixed: `taskTimeDate` 改为归档侧 `taskTimeDay(t.completedAt) || taskTimeDay(t.createdAt)`，非法 completedAt 回退创建日期；`source.test.mjs` 新增「归档 completedAt 非法时回退 createdAt」用例（含 taskTimeValue 相等与标签 `完成 —` 断言）。（需要新一轮复核）
- R2 verified: 当前 `client.js:1457-1459` 已是 `taskTimeDay(t.completedAt) || taskTimeDay(t.createdAt)`；`source.test.mjs:952-958` 覆盖归档 completedAt 非法值。独立提取当前源码求值：`taskTimeDate({createdAt:"2026-11-20",completedAt:"not-a-date"}, true)` 返回 `"2026-11-20"`，`taskTimeValue` 为 `1795104000000`（与 createdAt 相同），标签 `创建 2026-11-20 · 完成 —`；与无时间任务比较在升降序均返回 `-1`（不排最后）。

### F2 · minor · plugins/dsh/panel/test/source.test.mjs:952-956
Evidence: 用例名「源码不再让任务行时间消费 born / at」声称守住 `prd.md:24` requirement 3 与 anti-goal #1，但断言只检查旧函数名 `stampOf(` / `timeOf(` 和旧 tooltip 文案；没有断言 `t.born` / `t.at`，测试夹具也不带 `born` / `at`。把 `taskTimeDate` 改成 `taskTimeDay(t.born || t.createdAt)`（归档侧 `t.at || t.completedAt`）时上述 7 个新用例仍会全绿，回归守卫名不副实；`prd.md:40` 交付物要求「生产实现守卫」。建议在 `task-time-pure` region 内断言不出现 `born` / `at`，或在夹具中放入会改变结果的 `born` / `at`。
- R1 open: 首轮发现，当前 diff 未修复。
- Fix2 fixed: 新增夹具带 `born` / `at` 但结果只取 `createdAt` / `completedAt` 的用例；并在 `#region task-time-pure` 区间断言不出现 `.born` / `.at`，旧 `stampOf` / `timeOf` 守卫保留。（需要新一轮复核）
- R2 verified: `source.test.mjs:960-969` 的夹具同时带 `born: "2026-10-18…"` 与 `at: "2026-11-23…"`，断言仍取 `createdAt` / `completedAt`；`source.test.mjs:971-978` 对 region 断言 `assert.doesNotMatch(region, /\.born\b|\.at\b/)`，并保留旧 `stampOf` / `timeOf` / 旧 tooltip 守卫。把实现改回 `t.born || t.createdAt` / `t.at || t.completedAt` 会使夹具与 region 断言失败。

## Rounds

### Round 0 — 2026-11-25（规划评审，非代码轮次）
Diff: 无（任务处于 planning，工作树只有任务目录）
Reviewer: 主会话（规划自检）
Candidate: —
Verdict: —
New: none
Verified: none

Notes:

- `prd.md` 验收标准 5 条、交付物 3 项，`decompose_reason` 已记录；Open Questions 已清空（显示口径已由用户确认）。
- `design.md` 含 `## 备选方案`（A–E），覆盖业务日期 / 文件系统时间 / 混合 / 最近活动 / 改 CLI 五条路线；风险与回滚已列。
- `implement.md` 步骤与验收对应：步骤 1 覆盖 AC1/AC4（排序与显示同源），步骤 2 覆盖 AC2/AC3（双日期与详情同源），步骤 3 覆盖 AC5（测试），步骤 4 为部署与 GUI 验收。
- 待实现完成后进入 Round 1 代码评审；本轮不代替代码评审。

### Round 1 — 2026-11-25
Diff: working tree vs HEAD（`plugins/dsh/panel/lib/client.js`、`plugins/dsh/panel/test/source.test.mjs`）
Reviewer: specrune-check
Candidate: red
Verdict: —
New: F1, F2
Verified: none

Notes:

- 已逐条核对 `prd.md` 5 条验收标准与 `design.md` 的时间语义契约；显示与排序主路径同源（活跃 createdAt、归档 completedAt 回退 createdAt、同日期 dir 升序、无时间最后、归档组按 archiveMonth 分组）。
- 聚焦测试：`node --test plugins/dsh/panel/test/package.test.mjs plugins/dsh/panel/test/source.test.mjs` → 64 pass / 0 fail；全量面板测试 `node --test plugins/dsh/panel/test/*.test.mjs` → 96 pass / 0 fail；`node --check plugins/dsh/panel/lib/client.js` 通过；`git diff --check` 干净。
- 部署链核对（`dsh-panel-state.md#panel-deploy-to-runtime`）：开发源、全局 npm 包、运行时副本三者 `client.js` SHA-256 同为 `6bc3cf8f807bf8a430c1cafce25bd67f780a3dd49af5422f0f709fab612d629d`；`specrune-dsh status` 显示 `panel/lib/client.js: 正常`。
- `disk-format.md#task-json-keys` 的 `createdAt` / `completedAt` 语义与实现一致（归档 canceled 任务 completedAt 为空时回退 createdAt、显示 `完成 —`）。
- `task plugins:test` 退出 1：唯一失败为 `plugins/opencode/test/install.test.mjs` 的临时目录 `/private/var` 前缀差异（macOS 路径规范化），与本 diff 无关，已单独复现；面板相关测试均绿。
- `implement.md` 的步骤 4 复选框未勾选，但按上述 hash 核对部署已完成；建议主会话收尾时同步任务产物状态。

### Round 2 — 2026-11-25
Diff: working tree vs HEAD（`plugins/dsh/panel/lib/client.js`、`plugins/dsh/panel/test/source.test.mjs`）
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Verified: F1, F2

Notes:

- 本轮从 `review.md` 账本出发复核当前 diff：F1 的归档 `completedAt` 非法值回退 `createdAt` 已落实，F2 的 `born` / `at` 守卫（带文件系统时间夹具 + region 源码断言）已落实，均标记 `verified`。
- 逐条重查 `prd.md` 5 条验收标准与 `design.md` 时间语义契约：活跃行仅 `创建 YYYY-MM-DD`；归档行 `创建 … · 完成 …`（缺失 `完成 —`），组内按 `completedAt || createdAt`；同日期按 `dir` 升序固定不随方向翻转；无时间任务恒排最后；归档组按 `archiveMonth` 分组/排序；详情页 `client.js:1189-1190` 仍用同一 `createdAt` / `completedAt` 字段。未发现新的 blocker/major。
- 测试与检查：`node --check plugins/dsh/panel/lib/client.js` 通过；`node --test plugins/dsh/panel/test/package.test.mjs plugins/dsh/panel/test/source.test.mjs` → 66 pass / 0 fail；全量面板 `node --test plugins/dsh/panel/test/*.test.mjs` → 98 pass / 0 fail；`git diff --check` 干净。
- 部署链三层 `client.js` SHA-256 均为 `c37279f99e4d53c77909c3795967f0f20074d91268a72950cc3ff563f9ca8162`（`diff -q` 开发源 ↔ 全局 npm 包 ↔ 运行时副本均无差异）；`specrune-dsh status` 显示 `panel/lib/client.js: 正常`。
- `disk-format.md#task-json-keys`：`createdAt` 为 `YYYY-MM-DD`、`completedAt` 初始为 `null`；实现按空值回退创建日期、显示 `完成 —`，一致。
- 非阻塞提醒：`implement.md` 步骤 4 的复选框仍未勾选（部署 hash 已核对），建议主会话收尾时同步任务产物状态。
