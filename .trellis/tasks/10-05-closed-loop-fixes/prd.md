# 闭环修复总账

父任务。**只持台账与执行顺序，不直接改代码。** 实际改动由子任务承担。

## Goal

修复 `10-05-skill-loop-audit` 查出的全部闭环漏洞。三份证据在
`.trellis/tasks/archive/2026-10/10-05-skill-loop-audit/research/`：

- `closed-loop-report.md` —— **综合结论，以此为准**
- `skill-reachability.md` / `workflow-consistency.md` / `asset-drift-and-orphans.md` —— 分层证据

## 已定裁决（不再重开讨论）

| 议题 | 裁决 |
|---|---|
| Phase 3 引导载体 | **修复 `completed` 可达性**，不搬家。`finish-work` 是 session 级（多任务 + journal），装不下 task 级的 3.3 |
| `completed` 不可达成因 | **与生俱来，非回归**。archive 清指针自初始提交 `6974d40` 就在；`finish` 从未转过状态 |
| `done` vs `completed` | **无业务差异，合并**。保留 `completed`；`done` 写侧删除、读侧保留兼容 |
| 解绑语义 | 解绑条件 = **归档或取消**，不是「完成」 |
| 兼容策略 | **甲**（硬删 + 读侧兼容）。不做 `done` 别名映射 —— 别名会让词表永不收敛 |

## 台账

状态：`待办` / `进行中` / `完成`

| # | 子任务 | 优先级 | 依赖 | 规格 | 状态 |
|---|---|---|---|---|---|
| C1 | 终态语义重构：`done` 合并 + 解绑解耦 + `finish` 保留指针 | P0 | — | §36 | **完成** `e2bf01d` |
| C2 | 资产生命周期：删 channel 孤儿 + `update` 差集可见 | P0 | — | §37 | **完成** `fd2fd1f` |
| C3 | 面包屑路由层：7 块补 skill 名 + step id + canceled 块 | P1 | C1 | §38 | **完成** `d6a9717` |
| C4 | 流程表面一致性：编号、死链、硬编码 step、门槛归属 | P1 | C1 | 扩 §37 | 待办 |
| C5 | `ValidateWorkflow` 补上注释宣称的不变量 | P1 | C3 C4 | 扩 §37 | 待办 |
| C6 | `{task}` 占位符渲染 | P3 | — | §24.3 已有案底 | 待办 |

### C1 的计划外产出（影响后续子任务）

| # | 发现 | 归入 |
|---|---|---|
| N2 | 谓词收窄的爆炸半径比预期大：`IsUnboundStatus` 只有 2 个生产调用点，但 `MY TASKS` 靠它表达「在手工作」，收窄后 `completed` 会混回清单（§35 修过的旧坑）。因此新增第三个谓词 `IsActiveTask` | 已在 C1 内解决，C3/C4 写面包屑时注意这三个谓词别混用 |
| N3 | 「写盘失败报错」这条 AC 无法用 chmod 注入测试——**Windows 上 chmod 不阻止写入**，那样的测试会绿着什么都没断言。已在 §36.6 如实记录缺口 | 若要真守护，需给 `WriteTaskJSON` 加注入缝，属独立设计变更 |
| N4 | `disk-format.md` 与 §36 矛盾（词表、归档判据、两谓词表）。§35.5 点名它是 fork 对齐前置条件 | 已在 C1 内同步 |

### C2 的计划外产出（影响后续子任务）

| # | 发现 | 归入 |
|---|---|---|
| N5 | **哈希白名单必须有权威副本守护**。C2 开发期间我把 6 个 `ComputeHash` 值从换行的终端输出手抄进 Go 源码，`forum.md` 错一位（`…522b`→`…522e`），机制安静地判 `skip-modified`、不报错、文件没被清理，直到实跑 `update` 才暴露。已加 `testdata/channel-skill-hashes.txt`（取自 `git archive f128ae9^` 核验）由测试比对 | 已在 C2 内解决。**后续任何「把一批值抄进源码」的动作都要问一句：有没有权威副本可比对** |
| N6 | 上一轮把「`AnalyzeChanges` 差集不可见」列为 P0 是**误判** —— `PruneOrphanManifestKeys` 已覆盖该差集并自动剪除。误判源于把「`manifestprune.go` 里搜不到 `channel`」读成了「没有这个文件」。**教训：第一份研究报告的否定结论要回源核实，不能转述** | 已在 §37.5 记录 |
| N7 | 本次改动引入两处回归（`MigrationsForVersion` 噪声 + `MigrationMetadataFor` 误判破坏性）。后者今天无害**只因硬闸门恰好还要求 `pendingCount > 0`**，属偶然耦合 | 已在 C2 内修。**教训：改动共享判据时，要问「原本无害的另一个条件」是否会被我抽掉** |
| N8 | `printSafeFileDeleteSummary` 把哈希失配报成「已改动，跳过」，无法区分「用户改过」与「白名单抄错」。要真区分需动 `SafeFileDelete.Action` 这个所有未来条目共用的动作词表 | **留作独立任务**，未修 |

### C3 的计划外产出（影响后续子任务）

| # | 发现 | 归入 |
|---|---|---|
| N9 | **C1 × C3 相乘才出现的 interaction**：`canceled` 块原写「To work on it again: `task start`」——这句准确但**主动有害**，它把用户领进死路。`recordStartState` 只翻 `planning`（`store.go:769`），而 C1 的 `FinishTask` 拒绝 canceled（`store.go:851`），于是 `start` →干活 → `finish` 被挡死；单给 `set-status in_progress` 也不够（只翻状态不绑指针，面包屑仍 `no_task`）。**两个任务单独都发现不了这个洞** | 已在 C3 内修（块改为两条都给并写明原因） |
| N10 | **未决设计问题**：重新捡起一个 canceled 任务目前需要两条命令的特定组合。是否该让 `task start` 直接把它翻回 `in_progress`？支持：§15.2 本就允许终态可逆、`start` 语义就是「我要开工」；反对：§35 立 `canceled` 时刻意要保留「被放弃」这条记录 | **留给用户裁决**，C3 未动行为 |
| N11 | 测试把「折行位置」当成契约：`delegatedBlockUnchanged` 抄错换行即误报「块被改」。已改为归一化空白后比较——折行不再是契约，逐字比对仍在。**教训：断言语义，别断言排版** | 已在 C3 内修 |

### 顺序与依赖理由

- **C1 先做**：它是根。`completed` 不可达是所有 Phase 3 问题的共同上游；
  且 `done` 合并会改变谓词边界，C3/C4 的改法取决于合并后的形状。
- **C2 与 C1 无依赖**，可并行 —— 根因完全不同（资产生命周期 vs 状态机）。
- **C3 必须等 C1**：面包屑块的内容取决于哪些状态可达。
- **C4 必须等 C1**：tdd/native 编号与 `continue.md` 路由要按合并后的 step 表重排。
- **C5 必须最后**：它要检查的正是 C3/C4 修完后的状态；提前加检查会立刻爆一屏 issue。
- **C6 独立**：纯渲染 bug，不碰路由。

## 执行中发现的新问题（追加台账）

| # | 问题 | 归入 | 状态 |
|---|---|---|---|
| N1 | `task create` 不绑定会话，但 `workflow.md:237` 声称「创建任务即激活并把面包屑切到 planning」。实测创建后 breadcrumb 仍 `no_task` | C4 | 待办 |

## Acceptance Criteria

- [ ] C1–C6 全部 `完成`，各自有独立提交
- [ ] `docs/需求规格.md` 有 §36 / §37，且与实现一致
- [ ] 每条已确认漏洞都有对应改动或明确的「不修 + 理由」
- [ ] 不留 workaround：`done` 不作为别名或写入路径残留
- [ ] C5 的守护测试在 C1–C4 完成后**全绿通过**（若红，说明前序任务没修干净）

## Notes

- **规格先行**：C1/C2 改行为，必须先改 `docs/需求规格.md` 再动代码
- 调研任务已归档，其 `research/` 是本台账的证据来源，不要重新调研