# Review — 实例状态串台与「全部最后执行」

## 主会话自查（Round 1）

**问题 1（全部最后执行）**：`runCursor` 的 `last` 在「下游都接上了」时取「同一时刻写下的全部」。
恢复派生实例时 `followPatch` 一次调用把全部步骤标 done（`at` 全相同）→ 全部命中。
改成只取**链尾**（没有下游也在该集合里的）。真实数据验证：该任务 8 步 → `last` 只有 `3.4`。

**问题 2（改一个实例其他也改）**：`useRun` 的 `writeDraft` effect 在 `id` 变化那一次仍带着
上一个实例的 `draft` → 写进新实例的 localStorage key → 新实例 `readDraft` 读出来。
抽出 `draftTarget`：id 刚变返回 `null`（跳过），归属改成新 id。

**变异**：`last` 不取链尾 → 2 红；`draftTarget` 无守卫 → 2 红。

**门禁**：全量 1181/3（基线）、tsc 0、biome 0 error、build 0。fork `c0199ad` + `445b567`。

## Findings

### F1 · major · tests/client/runDraftTarget.spec.ts:14
Evidence: `draftTarget` 的同实例 / 切换 / A→B→A 三种序列都有测试，但测试只覆盖纯函数，覆盖不到
`useRuns.ts:346-350` 的 effect 接线——而问题 2 的 bug 正是接线（effect 在 `id` 变化那一次仍写旧
`draft`）。实测：把 effect 改回原 bug 写法
`void draftOwner; writeDraft(id, draft, note)`（保留 `draftTarget` 函数不动）后，
`runDraftTarget.spec.ts` 仍 `Tests 3 passed (3)`。也就是说，原 bug 原样回来时这套回归测试全绿，
它抓不住自己要防的缺陷。
- R1 open: 见上。PRD AC 3「两处都要有能在 CI 跑的确定性测试」字面满足，但问题 2 的测试属于
  checklist 的「a test too weak to catch the bug」。
- R2 verified: `afd526f` 抽出 `writeDraftFor(owner, id, draft, note, write)`，effect 只剩
  `writeDraftFor(draftOwner, id, draft, note, writeDraft)` 一行；新增 3 条行为测试 + 1 条源码断言。
  独立复现：把 effect 改回裸 `writeDraft(id, draft, note)` → `runDraftTarget.spec.ts` 1 红
  （源码断言 `not.toMatch(/^\s+writeDraft\(id, draft, note\)/mu)`），行为测试仍绿；把
  `writeDraftFor` 内部去掉守卫 → 行为测试 2 红、源码断言绿。两者互补，原 bug 的接线回归已能被抓住。

### F2 · minor · src/client/app/useRuns.ts:404
Evidence: 切换实例的重置 effect（404-416）清掉了 `view` / `lastGood` / `overwritten` / `note` /
`draft` / `notify` / `saved`，但没有 `setConflicts([])`。上一个实例的冲突会留在新实例上：
`RunView.tsx:792` 因 `conflicts.length > 0` 显示草稿条，`RunDraftBar.tsx:205-213` 因此把保存按钮
置灰，直到 `load(true)` 的 `apply` 用 `setConflicts(rebased.conflicts)` 覆盖；若 load 失败
（`fail` 只 `setError`），旧冲突会一直挂着，用户在新实例上点「保留我的 / 用磁盘的」只会清掉一条
不属于它的冲突。
- R1 deferred: 显示层残留，无数据写入；load 成功后即被覆盖，窗口是本地 RPC 往返。建议后续任务
  与 `error` 一起在重置 effect 里清掉。
- R2 deferred: 主会话确认按 deferred 跟进，本任务不改。

### F3 · minor · src/client/app/useRuns.ts:404
Evidence: 同上 effect 没有 `setError(null)`。切换实例后、新实例 load 完成前，`RunView.tsx:1027`
仍显示上一个实例的读取错误；load 失败时会被新错误覆盖，load 成功时由 `apply` 里的
`setError(null)` 清掉。
- R1 deferred: 与 F2 同因，窗口短；建议一并处理。
- R2 deferred: 主会话确认按 deferred 跟进，本任务不改。

### F4 · minor · src/shared/runCursor.ts:9
Evidence: 模块顶部注释仍写「最后执行 = 最近做完的那一步（同一次调用写下的几步一起算）」，与本次
改成「只取链尾」的行为矛盾（`c0199ad` 只更新了 199-201 的行内注释）。顶部注释是读者理解 `last`
语义的第一入口，会把「a→b 只标 b」误读成实现偏差。
- R1 deferred: 注释漂移，不影响运行；建议把第 9 行改成「同一次调用写下的几步只算链尾」。
- R2 verified: `afd526f` 已改：顶部注释现为「同一次调用写下的几步只算**链尾**（没有下游也在这一
  批里的那一步）——恢复实例时一次调用会写下全部步骤，全算「最后执行」会让每张卡都挂标」，与
  `last` 的链尾实现一致。

### F5 · nit · tests/shared/runCursor.spec.ts:109
Evidence: 新增的两个测试覆盖了单链全部同时间与 a→b，但没有并行分支（两个链尾）与循环回边
（`fix→review`）的同时间场景。实测语义正确（并行 b/c 同时间 → 两个都标；循环内互为下游时回退到
全标，且修复前后一致），但这类场景没有测试锁住。
- R1 deferred: AC 未要求，属于补强。
- R2 deferred: 未变，仍建议后续补并行/循环同时间场景。

### F6 · minor · tests/client/runDraftTarget.spec.ts:70
Evidence: 源码断言只锁「effect 调用 `writeDraftFor(draftOwner, id, draft, note, writeDraft)`」，
不锁 `draftOwner` 必须来自跨渲染稳定的 `useRef(id)`，也不锁 effect 依赖数组。独立复现：把
`const draftOwner = useRef(id)` 改成 `const draftOwner = { current: id }`（每渲染新建对象，
tsc 0），`runDraftTarget.spec.ts` 仍 7/7 绿——但真实行为回归：切换 A→B 时该对象 `current` 已是
B，`draftTarget` 返回 `id` 而不是 `null`，旧草稿会被写进新实例 key（原 bug 以另一种形式回来）。
建议补一条低成本断言：`expect(source).toMatch(/const draftOwner = useRef\(id\)/)`。
- R2 deferred: 当前代码正确（`useRef(id)`），属于回归防护补强，不阻塞本轮。

### F7 · nit · tests/client/runDraftTarget.spec.ts:76
Evidence: 源码断言用相对路径 `readFileSync('src/client/app/useRuns.ts')`，依赖测试进程 cwd 是仓库
根（`pnpm test` / CI 满足；从子目录或 IDE 以别的 cwd 跑会红）；正向正则是纯文本匹配，注释里写出
完整调用也能满足（当前源码注释里只有反例 `writeDraft(id, draft, note)`，不在行首缩进，不会被
负向断言误判）。
- R2 deferred: 不影响 CI 门禁，建议后续改用 `import.meta.url` 定位文件。

## Rounds

### Round 1 — 2026-12-09
Diff: fork `/Users/dae/Downloads/codes/dsh-workflow-lite` HEAD `445b567`（含 `c0199ad`），工作区干净
（`git status --porcelain` 空）。
Reviewer: specrune-check（rundraft-check-1）
Candidate: red
New: F1, F2, F3, F4, F5
Verified: none
Notes:
- **问题 1 真实数据（自己跑）**：用 `~/.dsh/workflow-lite/projections/12-04-omlx-steer-085-core.json`
  的 document（8 步：1.0→1.1→1.3→1.4→1.5→2.1→2.2→3.4）构造「一次调用把 8 步全标 done、`at` 全相同」
  的 state，跑当前 `runCursor`：`last = ['3.4@1:done']`；同一 state 跑
  `git show c0199ad^:src/shared/runCursor.ts`（旧版）：`last` = 全部 8 步。修复前 8 个、修复后 1 个，
  符合 AC「真实 8 步任务 → 只标 3.4」。
- **问题 1 语义**：同一次调用写 a→b → 只标 b（新）/ 两个都标（旧）；并行分支 b、c 同时间 done →
  两个链尾都保留（新 = 旧 = `[b, c]`）；循环 `scan→review→(pass)report / (fail)fix→review` 全部同
  时间 done → 新 = 旧 = `[fix]`（`fix→review` 回边让 `fix` 进 frontier，链尾分支未生效；不是本次
  回归）。循环内只有 `review`、`fix` 同时间 done（互为下游）→ 链尾集合为空，回退到全标（新 = 旧），
  是保底行为，可接受。
- **问题 1 与原设计意图**：顶部注释（第 9 行）仍写「一起算」，与任务要求的新语义矛盾 → F4。
- **问题 2 effect 顺序（读代码确认）**：`writeDraft` effect 声明在 346-350，重置 effect 声明在
  404-416；同一组件内 deps 变化的 effect 按声明顺序执行，所以切换时先跑 `writeDraft`（`draftOwner`
  仍是旧 id → `draftTarget` 返回 `null` → 跳过），再跑重置（`readDraft(新 id)`）。守卫确实阻止
  「旧草稿写进新 key」；首次挂载 `useRef(id)` 初值 = id，不会误跳过；A→B→A 每次切换都跳过。
- **问题 2 其它串台路径**：`overwritten` / `note` / `notify` / `saved` 已重置；`conflicts`（F2）与
  `error`（F3）未清，`toast` 最多残留 3.2s，`saving` 未重置。额外观察到既有路径（非本任务 diff）：
  `save()` 在 `id` 变化后仍用旧闭包执行，返回后 `resetDraft([])` / `setNote('')` / `setConflicts([])`
  会作用到当前（新）实例，随后草稿写入 effect 会把空草稿写进新实例 key——若保存 A 期间切到有草稿的
  B，B 的草稿会丢。窗口是本地 RPC 往返，概率低；建议开后续任务，不在本轮展开。
- **变异**：`last` 不取链尾（`last = [...sameTime].sort(order)`）→ `runCursor.spec.ts` 2 红；
  `draftTarget` 无守卫（直接 `return id`）→ `runDraftTarget.spec.ts` 2 红；
  **effect 恢复旧接线（不用 `draftTarget`）→ `runDraftTarget.spec.ts` 3 绿**（F1 的证据）。
- **回归**：全量 1184（1172 passed + 3 failed + 9 skipped），失败 = `tests/host/watchKit.spec.ts` 1 +
  `tests/client/listView.spec.ts` 2，与基线一致；`tsc --noEmit` 0；`biome check .` 0 error（168
  warnings + 1 info）；`tsdown` build 0；SpecRune `specs --check` 真错误 5（文档示例 90）。
- Candidate 为 red 只因 F1（major）；F2-F5 已 deferred。

### Round 2 — 2026-12-09
Diff: fork `/Users/dae/Downloads/codes/dsh-workflow-lite` HEAD `afd526f`（在 `445b567` 上新增
`writeDraftFor` + 4 条测试 + F4 注释），工作区干净（`git status --porcelain` 空）。
Reviewer: specrune-check（rundraft-check-1）
Candidate: green
Verified: F1, F4
New: F6, F7
Notes:
- **F1 独立复现**：变异 A（effect 改回裸 `writeDraft(id, draft, note)`，保留 `writeDraftFor`）→
  `runDraftTarget.spec.ts` 1 红（源码断言负向匹配）、行为测试 6 绿；变异 B（effect 改回
  `draftTarget` + 内联 guard，正确但绕开 `writeDraftFor`）→ 源码断言正向匹配红；变异 C
  （`writeDraftFor` 内部去掉 `if (target === null) return`）→ 行为测试 2 红、源码断言绿。
  三条变异证明「行为测试守决策、源码断言守接线」互补，主会话声称的「改回旧接线 → 红」属实。
- **`writeDraftFor` 测试等价性**：effect 现在只剩
  `writeDraftFor(draftOwner, id, draft, note, writeDraft)` 一行（`useRuns.ts:360-362`），
  `writeDraftFor` 的 3 条测试直接验证 owner/id 的写入决策（同实例写、切换不写、A→B→A 每次
  切换不写），与 effect 的核心行为等价；`draftOwner = useRef(id)` 初值与依赖数组不在测试范围
  （无 jsdom），由源码断言部分覆盖 → 残余缺口见 F6。
- **F4 复核**：`runCursor.ts` 顶部注释已改为「只算链尾（没有下游也在这一批里的那一步）」，与
  `last` 实现一致。
- **回归**：全量 1188（1185 passed + 3 failed），失败 = `tests/host/watchKit.spec.ts` 1 +
  `tests/client/listView.spec.ts` 2，与基线一致（新增 4 条 `runDraftTarget` 测试全绿）；`tsc
  --noEmit` 0；`biome check .` 0 error（168 warnings + 1 info）；`tsdown` build 0；SpecRune
  `specs --check` 真错误 5（文档示例 90）。
- **F2/F3/F5**：主会话确认 deferred，未变。
- Candidate green：F1/F4 verified，F2/F3/F5/F6/F7 均 deferred（终态），无新 blocker/major；本轮
  只写了本 ledger。

## Fix pass（F1 major + F4 minor）

**F1（major，核查说得对）**：`runDraftTarget.spec.ts` 只测 `draftTarget` 纯函数。核查把
`useRuns.ts` 的 effect 改回旧接线（`writeDraft(id, draft, note)`）后**测试仍全绿** ——
原 bug 原样回来测试看不见。这就是「test too weak to catch the bug」。

**修法（两层）**：
1. 抽出 `writeDraftFor(owner, id, draft, note, write)`，effect 只剩一行调用它 ——
   接线错误的表面积从「一段逻辑」缩到「一个调用」；
2. 加**源码断言测试**：`useRuns.ts` 里不能出现行首的裸 `writeDraft(id, draft, note)`，
   必须出现 `writeDraftFor(draftOwner, id, draft, note, writeDraft)`。

**变异验证**：effect 改回旧接线 → **红** ✓（这条正是核查指出抓不到的）。

> 说明：项目没有 React hook 测试设施（无 jsdom / testing-library），引入它们是一个独立决定。
> 源码断言是零依赖的替代，能守住「接线」这一层；`writeDraftFor` 的行为由 3 条纯函数测试覆盖。

**F4（minor）**：`runCursor.ts` 顶部注释仍写「同一次调用写下的几步一起算」，与新行为矛盾。
已改为「只算链尾（没有下游也在这一批里的那一步）」，并说明原因。

**F2 / F3（minor，deferred）**：`conflicts` / `error` 切换实例时未清，但 load 成功后会覆盖，
窗口很短；已记录。

**核查的额外观察（非本任务 diff，记为后续）**：`save()` 的 in-flight 旧闭包在切换实例后仍可能
`resetDraft([])`，有清空新实例草稿的风险。**已单列为待跟进问题**，不在本任务范围内（本任务只保证
草稿写入不串台）。

**门禁**：全量 1185/3（基线）、tsc 0、biome 0 error、build 0。fork `afd526f`。

## Fix pass 2（F6）

核查独立发现：把 `const draftOwner = useRef(id)` 改成 `{ current: id }`（每渲染新建对象，
**tsc 也发现不了**）→ 行为回归（切换时 `current` 已是新 id，`draftTarget` 返回 id 而非 null，
旧草稿又写进新 key），但 7 条测试全绿。

**已补**：源码断言加 `expect(source).toMatch(/const draftOwner = useRef\(id\)/)`。
变异（改成普通对象）→ **红**。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-09）。

- 问题 1（全部最后执行）verified：真实 8 步任务 `last` 从 8 个 → 只 `3.4`；并行分支两个链尾都保留、
  循环场景新=旧（非回归）；
- 问题 2（草稿串台）verified：`writeDraftFor` 行为测试 3 条 + 源码断言守接线 + 守 `useRef` 稳定性；
  三种变异（裸接线 / 绕开 writeDraftFor / 非 ref）各自红；
- F2/F3/F5 deferred（`conflicts`/`error` 切换时未清但窗口短）；
- **核查的额外观察已单列为后续跟进**：`save()` 的 in-flight 旧闭包在切换实例后仍可能
  `resetDraft([])`，有清空新实例草稿的风险（不在本任务 diff 内）；
- 全量 1185/3（基线）、tsc 0、biome 0 error、build 0；
- fork `c0199ad`（last）→ `445b567`（草稿）→ `afd526f`（接线测试）→ `d8b577e`（ref 断言）。
