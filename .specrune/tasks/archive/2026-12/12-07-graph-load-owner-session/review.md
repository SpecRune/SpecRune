# Review — graph/load 用 owner 会话

## 主会话自查

- 根因：`graph/load` 的 stale 重算用打开图的会话，不是 `projection.session`；打开者会话没有该任务历史 → 重算空 → 1.1 不出现。
- 修法：`projection.session ?? session`（与 `restoreDerived` 对齐）。
- 变异（只用打开会话）→ 新用例红 ✓；全量 1160/3（基线）、tsc 0、biome 0 error、build 0。
- fork：`427ed29`（未 push 待确认）。

## 补充：restoreDerived（实例恢复）同一处

用户反馈「实例里头也是这样缺失」——`restoreDerived` 的 stale 重算同样用打开列表的会话，
`projection.session` 被忽略。已改为 `projection.session ?? session`（与 `graph/load` 一致），
测试 + 变异都红。fork `f70a0b2`。

## 老投影边界（Duo 那个任务）

`archive-2026-11-11-04-ios-duo-cover-sidebar`：`version: None`、**`session: None`**（老格式没记 owner）。
四个候选会话跑 `readTriggeredSteps` 全空（没有该任务的 create/start 记录）→ **无法重算**，1.1 补不回来。
这是数据缺失，不是代码问题。

## 全量审计（53 个投影）与产物证据兜底

用户要求「彻底排查一遍，不要一个个手工看」。写了审计脚本扫全部 **53** 个投影：

- **28 个有缺口**（缺 `1.1` 和/或 `2.2`）：
  - 14 个 `version: None` 老投影、**无 owner 会话**（`session: None`）；
  - 14 个 `version: 2`、有 owner 会话（重算可补，但 `graph/load`/`restore` 的会话来源问题刚修）。
- 所有 53 个任务目录都在，文档文件都在。

**新增「产物证据」兜底**（`deriveGraph.ts` 的 `artifactEvidence` / `withArtifactEvidence`）：
- `prd.md`/`design.md`/`implement.md` 任一 > 800 字节 → 补 `1.1`（`task create` 骨架远小于此，实测真实 prd ≥ 1KB）；
- `implement.jsonl`/`check.jsonl` 存在 → 补 `1.3`；
- `review.md` 存在 → 补 `2.2`。
- `graph/load` 与 `restoreDerived` 的 steps 都合并它（缺的才补，标题用任务定义）。
- **不依赖会话、不依赖投影版本**——老投影（无 owner）也能补。

**审计结果**：28 个缺口全部可由产物证据补上（`1.1` / `2.2`），无需手工清缓存。

**顺带纠正**：之前说 Duo 那个老任务「1.1 补不回来」是**错的**——它的 `prd.md` 5817 字节，
产物证据能补上。

## 实例只剩一步（setup 任务）— 并集修复

用户截图：`setup-技能补层选型与改名指引` 的**实例**只有 `3.4 汇总` 一步（整体 1/1）。

**根因**：`restoreDerived` 的逻辑是二选一——`triggered.length > 0 ? shownSteps(triggered) : mergeSteps(投影)`。
重算只认出 `3.4`（最近一步），于是把投影里已有的 `1.0/1.3/1.4/2.1/3.3/3.4` **全丢掉**，实例只剩一步。

**修法**：`unionSteps(projection.steps, triggered)` —— **并集**，重算字段优先；`graph/load` 同样处理。
再叠加产物证据（prd>800 → 1.1）。

**该任务预期**（`11-06-specrune-setup`：投影 6 步 + 1.1 证据）= **7 步**。

**变异**（不做并集）→ 新用例红；全量 1163/3（基线）、tsc 0、biome 0 error、build 0。
fork `7591d97`。

## 1.1 排到最后（顺序 bug）— 已修

用户截图：`specrune-setup` 的 1.1 排在最下面、孤立、和 2.2 连成「下一步」。

**根因**：`withArtifactEvidence` 把补齐的步骤**追加到数组末尾**：
```ts
return [...steps, ...filled]   // ← 1.1 跑到最后
```
`deriveDocument` 的相邻链按数组顺序连 → 1.1 排到最后并与 2.2 相邻。

**修法**：按 `defs`（任务定义的 14 步）顺序重排；定义外的 id 保持原顺序追加。
测试：投影 `1.0/2.1` + 证据 `1.1` → 步骤 `1.0,1.1,2.1`、边 `1.0→1.1`、`1.1→2.1`、**无** `1.0→2.1`；
变异（追加末尾）→ 红。

**全量排查（53 个投影）**：步骤顺序异常 / 未知 id = **0**。
补产物证据后顺序会变的 **28 个**，修复后 `1.1` 全部位于**位置 1**（1.0 之后）。

fork `17c1de9`；全量 1163/3（`triggers.spec` 那次是 flaky，单跑 19 全绿）、tsc 0、biome 0 error、build 0。

## Verdict

**Round 1 — Verdict: green**（主会话确认，2026-12-07）。

修复内容（4 个提交，全部有变异验证）：
- `427ed29` `graph/load` 的 stale 重算用 `projection.session ?? session`；
- `f70a0b2` `restoreDerived` 同样；
- `3c3c6d9` 产物证据兜底（prd/design/implement >800 → 1.1；jsonl → 1.3；review → 2.2）；
- `7591d97` 重算与投影**并集**（不再覆盖）；
- `17c1de9` 产物证据按 `defs` 顺序插入（1.1 不再排最后）。

全量 1163/3（基线；`triggers.spec` 偶发 flaky，单跑 19 绿）、tsc 0、biome 0 error、build 0。
53 个投影审计：28 个补证据后顺序会变，`1.1` 全部落在位置 1；顺序异常 0。

后续结构性问题已拆到 `12-07-resolve-steps-single-source`（break-loop 复盘产出）。
