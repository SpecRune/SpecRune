# Review ledger

## Findings

### R1-1 · minor · src/host/rpc/graph.ts:362-386
Evidence: `graph/versionRestore`、`graph/versionNote` 没有派生图守卫，直接调用仍走 `repository.restoreVersion` / `noteVersion` 读 `versions/<图名>/<n>.json`，对派生图得到 `not_found`「图 X 不存在」。PRD 需求 1 与 design 表格只列 `versionSave` / `versionLoad` / `versionDelete` 三个端点；客户端派生图右栏不渲染 `VersionList`，画布版本对话框的 `graph/versions` 对派生图返回空表（graph.ts:317-325），restore/note 在 UI 上不可达。
- R1 deferred: 超出本任务验收范围（PRD 只要求三个版本端点），当前 UI 不可达；建议后续把同类版本端点统一收口。

### R1-2 · nit · src/client/ui/hub/workflows/HubWorkflows.tsx:546-583
Evidence: 原内联右栏在 `editing`（画布正开着这张）时渲染「当前」标记（`d310f8e` 版 HubWorkflows.tsx:466-474）；新的派生图分支只渲染只读名，派生图在画布打开时右栏不再显示「当前」。design.md 明确派生图只给「只读的名字、一行说明和「打开」」，未要求该标记。
- R1 deferred: 非验收项、信息小丢失；建议主会话决定是否补一行只读的「当前」。

### R1-3 · nit · .specrune/tasks/12-04-derived-hub-actions-guard/prd.md:17
Evidence: 需求 2 写「改为一行说明「跟随 SpecRune 任务实时生成」+（保留）导出按钮与「打开」」，与需求 3（「客户端隐藏导出按钮」）及验收 4（「派生图不显示导出按钮」）矛盾；实现按验收 4 隐藏。
- R1 deferred: 任务文档自身矛盾，check 角色不改 task artifacts；建议主会话修正 PRD 需求 2 的措辞。

### R1-4 · nit · src/host/rpc/pack.ts:180-192
Evidence: `pack/export` 原顺序先校验 `pack` 数组（`throw new Error('pack must be a list of keys')`），再在参数对象里求值 `requireString(input, 'name')`；现 `name` 提前到守卫前。当 name 缺失且 pack 非法时，错误从 pack 校验变为 `missing name`。`name` 必填契约不变，仓库内无测试依赖该顺序（grep 无 `pack must be a list of keys` 断言）。
- R1 deferred: 仅错误优先级微变，不影响契约。

### R1-5 · minor · tests/host/graphDerived.spec.ts:1519-1534
Evidence: 新增测试只验证 `versionLoad` / `versionDelete` 的派生图 blocked；这两个端点的**文件图正常路径**没有任何测试（全仓 grep `graph/versionLoad|graph/versionDelete` 只命中本文件）。若某处守卫条件误写成对文件图也成立，`versionSave` 的文件图断言能兜底，但 versionLoad/versionDelete 不会红。
- R1 deferred: 代码审查确认三处守卫条件一致且正确（`byName.has(name)`），文件图路径未改；建议后续补文件图 versionLoad/versionDelete 回归测试。

## Rounds

### Round 1 — 2026-12-04
Diff: working tree vs HEAD d310f8e（5 改 + 1 新增测试：`rpc/graph.ts`、`rpc/pack.ts`、`HubWorkflows.tsx`、`i18n/hub.ts`、`tests/host/graphDerived.spec.ts`、`tests/client/hubWorkflowsDetail.spec.ts`）
Reviewer: specrune-check（hub-guard-check-1）
Candidate: green
New: R1-1, R1-2, R1-3, R1-4, R1-5
Verified: none（首轮）
Notes:
- 验收 5 条逐条核对通过：派生图 versionSave 返回 `blocked`「跟随 SpecRune 任务的派生图实时生成，不存版本」（不再 `not_found`）；右栏派生图无版本列表/存为版本/标签/改名/删除/导出，只留只读名 + 说明 + 打开；文件图四类操作齐全且 `versionSave` 仍存成 v1；派生图导出隐藏且 `pack/scan|export` blocked；全量测试 2 次均 2147 passed / 3 failed（watchKit 1 + listView 2）。
- 基线独立复现：在干净 `d310f8e` worktree（/tmp/wl-review-base，仅链接 node_modules）跑 `tests/client/listView.spec.ts` + `tests/host/watchKit.spec.ts`，同样 3 条红，确认与本改动无关。
- 文件图路径逐属性对比 `git show d310f8e:src/client/ui/hub/workflows/HubWorkflows.tsx`：`TitleEdit`（value/onCommit/testId）、`TagRow`（name/tags/catalog/colors/onChange/onColor）、事实行（factRow/facts/versions 条件）、导出按钮、`DeleteButton`（label/title/desc/onConfirm）、`VersionList`（key/name/subject/signal/before/onRestored/onChanged）与 `deleteDesc`、`versionSignal`、`{...(editing ? { before: props.flush } : {})}` 均等价；`factRow` 原仅用于事实行一处。
- 变异验证 4 处（改后即恢复，三文件 sha256 与变异前一致：graph.ts 0335cf7b…、pack.ts 17686996…、HubWorkflows.tsx 0a6f04b7…）：
  1. 去掉 versionSave 守卫 → `graph/versionSave` 用例红（`not_found` vs `blocked`）；
  2. 去掉 rename 源守卫 → `graph/rename` 用例红；
  3. 去掉 pack/scan + pack/export 守卫 → `pack/scan / pack/export` 用例红；
  4. `derived` 恒 false → 客户端派生图 2 条红、文件图 1 条绿。
- 回归：biome check src/ tests/ 0（1090 files）；tsc --noEmit 0；build 0；`core/` 不存在，`git status --porcelain core/` 空；构建后 `git status` 仍只有预期 5 改 + 1 新增。
- 数据流：`graph/list` 的 `followEntry` 给 `source: 'specrune'`，`arrangeWorkflows` → `withTags` 保留 entry 引用，`selected.source` 不丢；`onPick` 的 `primeVersions` 对派生图走已有 `graph/versions` 空表守卫，不报错。

## Fix record — 主会话（R1-1 / R1-3）

**R1-1（minor → 已修）**：`versionRestore` / `versionNote` 也是版本端点，直调仍 `not_found`（UI 不可达）。
同类问题一次收干净：两处都补派生图 `blocked`（同一文案），测试循环扩到四个端点；
变异（去掉 `versionRestore` 守卫）→ 测试红，恢复后 sha256 `40fa4663…` 一致。

**R1-3（nit → 已修）**：`prd.md` 需求 2 原写「保留导出按钮」，与需求 3/验收 4 矛盾；已改为「不渲染导出按钮」。

**R1-2/R1-4/R1-5** 维持 deferred（派生图不显示「当前」标——design 只要求名字+说明+打开；
`pack/export` 的 name 校验提前只改错误优先级；文件图 versionLoad/versionDelete 正常路径无既有测试，另议）。

全量 2147/3（基线）、biome 0（1090 文件）、tsc 0、build 0。

## Verdict

**Round 1 — Verdict: green**（主会话确认，2026-12-04）。

- 验收 5 条逐条通过（check 代理独立核对 + 主会话逐项复核）；
- 变异 4 处 + 主会话补的 `versionRestore` 1 处，全部 killed；
- 文件图路径逐属性对比 `d310f8e` 原实现，等价；
- R1-1/R1-3 已修，R1-2/R1-4/R1-5 deferred；
- 全量 2147/3（基线，连跑 2 次）、biome 0（1090 文件）、tsc 0、build 0；
- fork 提交 `f6a9377`。
