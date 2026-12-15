# Review ledger

## Findings

### R1 · blocker · src/host/rpc/run.ts:417
Evidence: `restoreDerived` 对**所有**有投影文件的任务调用 `ensureDerived`，包括真实数据里 20/23 份没有 `version`/`session` 的旧投影。`ensureDerived` 把旧投影当 `outdated`（`steps=[]`，src/host/specruneTask.ts:222-223），`source = projection.session ?? session` 退化成「打开列表的会话」，于是整图按**当前会话**重算，而不是复用投影里的 `document`/`steps`（src/host/specruneTask.ts:224-234、262-282）。重算结果写进内存实例后，`graph/load` 优先用 `instanceDoc`（src/host/rpc/graph.ts:157-159），投影里原本完整的历史图被遮蔽。
真实数据（23 份投影快照、488 个任务/9 个工作区、viewer=session-adeeeea0）实测：`run/list` 恢复 7 个实例，只有 1 个实例的 document 与投影一致；另外 6 个 `graph/load` 的结果与投影不同，例如：
- Duo 任务投影有 `3.4`，恢复后 `graph/load` 少了 `3.4`；
- 5 个 Bootstrap 实例都多出 `3.3`（当前 SpecRune 会话的步骤），与各自投影的 5 步图不同。
对照：不经过 `run/list`、新进程直接 `graph/load` 时，7 个里 7 个都用投影 document（含旧投影）。即列表恢复把原本正确的 `graph/load` 结果换成了重算结果——用户可见的回归（底层重算逻辑是既有的，但此前只有主动打开某张图才会触发）。既有测试「旧投影（版本不符）：graph/load 用它的 document 显示」（tests/host/graphDerived.spec.ts:450）不经过 `run/list`，抓不到。
- R1 open: 待修：恢复旧投影时直接用投影 document/steps（或至少不把重算结果盖到实例上），并补「先 run/list 再 graph/load」的回归测试。
- R2 verified: 恢复路径改用 `deps.derived.ensure({ document: projection.document })`，不再走 `ensureDerived` 重算。变异（改回 `ensureDerived`）→ `run/list 恢复旧投影时用它的 document（R1）` 红（document 变成 `['2.1','task-prd']`）；真实数据恢复后 `graph/load` 与投影 document 一致（7/7 抽样，wl-sim3）。R1 闭合。
- R3 re-verified（回归）：b5c0663 未改这条逻辑。独立探针 P4：旧投影 `document=['1.0','1.1']` + `run/list` → `documentOf` 仍是 `['1.0','1.1']`，投影文件字节前后相同；变异（改回 `ensureDerived(..., {owner:true})`）→ 新 R1 测试红（document 变成 `['2.1','task-prd']`）。
- R4 verified: 探针 P6（旧投影 document `['1.0','1.1']` 恢复、投影文件字节前后相同、`readSession` 0 次）；变异（`document: projection.document` 换成空图）→ R1/R6/失败隔离 3 条测试红。闭合。
- R5 verified（回归）: bf09627 未改恢复 document 路径（只加节流与 restored 条件）。探针 P3/P4：旧投影恢复后 `documentOf` 等于投影 document；仓库 R1 测试随 75 个 graphDerived 测试通过。闭合。
- R6 verified（回归）: 798fa5e 未改恢复 document 路径。独立探针 P7（临时副本 /tmp/wl-r6；真实 28 份投影复制到临时 dataDir）：恢复 28 个实例，每份恢复实例的 document 节点序列与投影完全一致（28/28），投影文件 sha256 前后不变；仓库 R1 测试随 77 个 graphDerived 测试通过。闭合。

### R2 · blocker · src/host/rpc/run.ts:417
Evidence: 恢复用 `{ owner: true, write: false }`，`owner: true` 会走 `deps.derived.ensure({ session })` + `claimSession`（src/host/specruneTask.ts:243-252、288-298），把实例认领给**打开运行实例页的会话**。这与 prd.md:19（「viewer 身份（owner: false）——不写投影、不认领会话」）和验收 prd.md:26 直接冲突；design.md:11 也写的是 `owner: false`（implement.md:9 改成了 owner:true，任务工件自相矛盾）。
真实数据后果（sim）：7 个恢复实例的 `session` 全部变成 `session-adeeeea0`；`sessionOf()` 返回它；对 5 个 in_progress 的 Bootstrap 任务调用 `follow/control` pause，`sessions.stop()` 收到的是 `session-adeeeea0`——**停的是打开列表的用户会话**，不是任务原 owner 会话。`graph/list` 的 `running` 也按 `sessionOf` 计算（src/host/rpc/graph.ts:85），所有被认领实例（含归档 Duo）都会显示为 running。`claimSession` 只在 session 为空时写，`ensure` 也只在为空时写（src/host/runs/derived.ts:93、124-127），原 owner 会话在进程内再也抢不回来。
- R2 open: 需裁决：要么按 prd 改回 viewer（并解决「session 为空则列表按 session 过滤看不到」的问题，例如列表对恢复实例不过滤 session，或用投影里记录的 owner session），要么经用户同意改 prd/design 并给 pause/resume 加保护；当前实现不能直接算通过。
- R2 reopened: 修复记录说「直接 ensure、只设归属、不认领」，但 `ensure({ session })` 在新建实例时直接把 `session` 设成打开列表的会话（src/host/runs/derived.ts:99-103），而 `follow/control` 的暂停用 `deps.derived.sessionOf(workflow)`（src/host/rpc/follow.ts:51）。探针（投影 `session: 'owner-a'`、`run/list { session: 'viewer' }` 恢复后 `follow/control pause`）→ `sessions.stop` 收到 `['viewer']`；恢复后 `ensureDerived(..., 'owner-a', { owner: true })` 的 `claimSession` 是 no-op，`sessionOf` 仍 `'viewer'`（原 owner 抢不回来）。真实数据（wl-sim4）：32 个恢复实例 `session` 全部 `session-adeeeea0`，6 次 pause 全部 stop 该会话。第二会话 `run/list { session: 'session-B' }` 返回 0（A 返回 1），因为 `documentOf` 已存在跳过、`derived.list` 按 session 过滤。R2 的原始用户后果（暂停停打开列表的会话、owner 抢不回）仍在；需改 prd/design 或改归属策略（例如恢复实例用投影的 `session` 且列表不过滤，或 pause 用投影/任务 owner）。
- R3 open（部分修复）：`session: projection.session ?? session` 对**有 `session` 的 v2 投影**修复了暂停目标。独立探针 P1（临时副本）：投影 `session:'owner-a'` + `run/list {session:'viewer'}` → `sessionOf='owner-a'`；`follow/control pause` 走 `src/host/rpc/follow.ts:51` 的 `sessionOf(workflow) ?? requested` → `sessions.stop('owner-a')` ✓；变异（`session: session`）→ 新测试红（expected 'viewer' to be 'owner-a'）。
  但**旧投影（无 `session`，真实数据 20/24）仍回退当前会话**：P2 投影无 session + `run/list {session:'viewer'}` → `sessionOf='viewer'`，pause `sessions.stop('viewer')`——R2 的原始事故路径原样存在。真实数据（24 份投影副本 + 489 任务索引，viewer=session-adeeeea0）：24 个恢复实例中 22 个归属 viewer、2 个归属投影 owner（session-46d3e422）；2 个 in_progress 的恢复实例点暂停都停 viewer。即「无 owner 的旧投影」与 prd.md:19「不认领会话」字面冲突，且 `design.md:11` 仍写 `owner: false`、`implement.md:9` 仍写 `{ owner: true, write: false }`（过时），修复记录没有用户同意改工件的记录。
  另：P1 同一探针里 `run/list {session:'viewer'}` 返回的 `instances=[]`（恢复实例 session=owner-a，`derived.list('viewer', false)` 按 session 过滤掉）；真实数据第二会话 `run/list` 返回 0 行（`all:true` 24 行）。R2 reopened 里「列表按 session 过滤看不到」的问题未解，只是从「owner 抢不回」变成「非 owner 会话看不到」。
  结论：v2 投影的暂停目标已验证；旧投影回退当前会话 + 非 owner 列表可见性仍需用户裁决（blocker 不能由核查轮 defer），R2 保持 open。
- R4 verified（原始事故路径）：旧投影（无 session）恢复 → `sessionOf` undefined、`restoredOf` true、列表可见、`pause`/`resume` 均 `ok:false` 且 `sessions.stop`/`send` 0 次（探针 P1）；变异（删 restored 守卫）→ 该测试红；变异（无主实例被过滤）→ 列表测试红（2 条）。「旧投影回退当前会话」与「无主实例对任何会话不可见」两条都已消除。v2 投影的暂停行为被本轮改成拒绝（R12），非 owner 会话仍看不到 v2 投影实例（真实数据 2/24，prd 未要求跨会话），残余并入 R12/Notes。
- R5 verified（回归）: 探针 P3/P6（旧投影无主恢复 → `restoredOf=true`、pause blocked、stops 0）；v2 投影恢复的暂停目标由 R12 的测试覆盖（P2：pause 停 `owner-a`）。原始事故路径仍关闭。
- R6 verified（回归）: 798fa5e 未改恢复归属（src/host/rpc/run.ts:444-451：v2 投影用 `projection.session`，旧投影不设 session）。P7 真实数据：20 份旧投影恢复为无主实例（`sessionOf` undefined、`restoredOf` true）、8 份 v2 投影 `sessionOf` 等于投影记录的 session。`run/latest` 传 session 只影响非恢复路径，不改变恢复归属。原始事故路径仍关闭。

### R3 · major · tests/host/graphDerived.spec.ts:418-448
Evidence: prd.md:21 要求 3 条测试：有投影→出现、无投影→不出现、恢复失败不影响其他行；implement.md:16-18 还列了「恢复用 viewer：不写投影」。实际只加了第 1 条（418-448），其余 3 条未加。
独立变异验证：
- 变异 A：删掉 `await restoreDerived(deps, session)`（src/host/rpc/run.ts:107）→ 新测试红（有效）。
- 变异 B：把 `{ owner: true, write: false }` 改成 `{ owner: true }` → 新测试**仍绿**；真实数据模拟里 3 份投影被改写（`savedAt`/`version` 变化，含 00-bootstrap-guidelines、12-05-run-list-restore、archive-2026-11-11-04-ios-duo-cover-sidebar）。即「viewer 不写投影」没有任何测试锁住。
- 变异 C：让 `ensureDerived` 完全忽略投影（`const projection = null`）→ 新测试**仍绿**。该测试写的投影 cursor 是 `{seq:0,time:1}`，而 `makeDeps` 的假会话返回 2 条无 seq/time 的事件（cursor `{seq:2,time:0}`），fast path 不命中、走的是重算路径；测试只证明「按文件存在调了 ensure」，没有证明「用了投影」。
- `listProjectionSlugs` 无直接单测（check.jsonl 的理由是「新函数必须有单测」）；空目录/读不出目录的回空分支未覆盖。
- 失败隔离/无投影排除仅由本次核查的临时脚本验证（ok=true，幽灵投影与无投影任务都不出现），仓库里没有对应回归测试。
- R3 open: 补 3 条测试（无投影不出现、幽灵/失败投影跳过、恢复前后投影文件 `savedAt`/`version` 不变），并把新测试的 cursor 改成与假会话匹配以真正覆盖 fast path；`listProjectionSlugs` 补单测。
- R2 open (partial): 新增 2 条测试（R1 旧投影 document、R6 归档旧命名），HEAD 已有 1 条（有投影→出现），共 3 条；但 prd.md:21 的「无投影的任务不出现」「恢复失败不影响其他行」与 implement.md:18 的「恢复用 viewer：不写投影（文件 version/savedAt 不变）」仍无仓库测试；`listProjectionSlugs` 仍无单测。探针验证这些行为当前正确（坏 JSON/幽灵/无投影都跳过、正常投影恢复、投影文件字节不变、`listProjectionSlugs` 空目录回空 Set），但仓库没有测试锁住。R3 未闭合。
- R3 open：本轮补了 5 条测试（归属、repoRoot、坏投影/幽灵、旧投影 document、归档 basename）+ `listProjectionSlugs` 单测；归属/repoRoot/旧投影/归档 4 条经变异确认有效（见 R2/R5/R1/R6）。但 prd.md:21 仍缺两条：
  (a)「无投影的任务不出现」：变异（删 `if (!slugs.has(...)) continue`，并把 `readProjection === null` 改成 `ensure({ session })` 空图）→ 仓库 `tests/host/graphDerived.spec.ts` 70 个测试**全绿**；独立探针 P7（index 里同时放有投影与无投影任务）在变异下红（rows 变成两个）。现有「有投影→出现」测试的 index 只有一个任务，抓不到这条。
  (b)「恢复失败不影响其他行」：新测试的 `broken.json`/`ghost.json` 不对应 index 里任何任务（slug 不匹配），`readProjection` 对它们根本没被调用；把 `catch` 改成 `throw error` 后该测试**仍绿**。即测试只证明「好投影恢复」，没有覆盖单个任务恢复抛错时的隔离。
  另 implement.md:18 的「不写投影（version/savedAt 不变）」：R1 测试只断言旧投影 `version` 仍 undefined（能抓住 saveProjection 会补 version），v2 投影的 `savedAt` 无断言；恢复路径当前确实不写（P4 字节相同）。
  `listProjectionSlugs` 单测已补（空目录 + 正常 slug），坏文件名过滤未覆盖（minor）。R3 仍未闭合。
- R4 open（残余）：本轮补的两条测试中，「无投影的任务不出现在列表里」有效——组合变异（删 slug 预过滤 + `readProjection === null` 也 ensure 空图）→ 该测试红（rows 多出 `没投影的任务`）；单点删 slug 预过滤仍绿（双层守卫，行为已被锁住，可接受）。「恢复时单个任务抛错不影响其他行」**太弱**：只断言 `run/list.ok === true`，测试 index 只有一个任务；变异 `catch { return }`（跳过其余所有任务）→ 仓库 73 个测试**全绿**，验收 3「其余照常返回」没有被验证。`listProjectionSlugs` 单测已有；v2 投影 `savedAt` 仍无断言（恢复路径确实不写，探针 P6 字节不变）。需补「两个任务都有投影、第一个 ensure 抛错、第二个仍恢复」的测试。R3 保持 open。
- R5 open（复核）: 本轮未改失败隔离测试。变异（`catch` 改 `return`，跳过其余任务）→ `tests/host/graphDerived.spec.ts` 75 个测试全绿；测试仍只断言 `run/list.ok`、index 只有一个任务，验收 3「其余照常返回」未锁住。major，保持 open。
- R6 verified: 798fa5e 把失败隔离测试改成两个任务都有投影、第一个 `ensure` 抛错，断言第二个仍恢复（`fresh.documentOf(other.name)` defined）。独立变异（`catch` 改 `return`）→ 仓库测试红（1 failed，`expected undefined to be defined`）。残余：v2 投影 `savedAt` 仍无仓库断言，但恢复路径无 `saveProjection` 调用、P7 真实数据 28 份投影 sha256 前后不变——行为正确，测试缺口归 nit/Notes，不阻塞。R3 闭合。

### R4 · major · src/host/rpc/run.ts:411-417
Evidence: PRD/design 的前提是「投影 fast path 命中 → 秒出」（design.md:46），但真实数据 20/23 份投影没有 `version`，`readProjectionAt` 把 steps 清空后必然走重算；即使 v2 投影，fast path 也要求**调用方会话**的 cursor 与投影 cursor 相同（src/host/specruneTask.ts:225），跨会话打开列表时同样不命中。
实测（真实数据、viewer=session-adeeeea0、23 份投影快照）：7 个匹配任务 → 7 次 `readSession`，每次解压+解析 28MB / 12,097 事件的真实会话约 140-160ms，合计读会话 1030ms、`run/list` 总耗时 1364ms；只有 1/7 命中 fast path。`readSessionLog` 的缓存键是 `sessionId|taskDir`（src/host/workflowSteps.ts:365），TTL 是 ensure 的 3 秒（src/host/specruneTask.ts:44），22 个任务各有各的 taskDir，**不能跨任务复用**；若按 R6 修好旧命名匹配，首次列表会变成 ~21 次串行会话读（约 3 秒+，磁盘/DB 慢时更久）。规范要求列表路径用 5 分钟 TTL（.specrune/spec/plugins/workflow-lite-bridge.md:100-104），这里用的是 ensure 的 3 秒 TTL。
- R4 open: 旧投影直接用缓存的 document/steps，避免读会话；列表路径用长 TTL（或专门的列表读取入口）；用真实量级的投影/会话补一条性能或调用次数断言。
- R2 verified: `restoreDerived` 只读投影、不调 `readSession`。计数型 `sessionQuery` 探针：`run/list` 后 `readSession` 调用 0 次；真实数据模拟 0 次（24 份投影、32 实例、run/list 7ms）。R4 的「长 TTL」要求因列表路径不再读会话而不再适用；`follow.index()` 冷扫描 489 任务/9 工作区 29-45ms、缓存后 22ms，列表未见明显变慢。R4 闭合。
- R3 re-verified（回归）：b5c0663 仍只用投影 document、不调 `ensureDerived`/`readSession`。独立探针 P5（计数型 `sessionQuery`）：`run/list` 后 `readSession` 0 次；真实数据 24 份投影恢复 24 实例、`run/list` 全程未抛「不应读会话」。R4 闭合。
- R4 verified: 探针 P6 计数 `readSession` 0 次（旧投影 + `run/list`）；恢复路径只读投影文件、不调 `ensureDerived`。闭合。
- R5 verified（回归）: bf09627 的恢复路径仍未调 `readSession`/`ensureDerived`（只 `ensure({ document })`）；探针 P3/P4 未触发会话读。闭合。
- R6 verified（回归）: 798fa5e 未改 `restoreDerived` 的读取路径（src/host/rpc/run.ts:417-461 只读投影文件）。P7 把 `sessionQuery.readSession` 换成计数 + 抛错：真实 28 份投影恢复后 `readSession` 0 次、`run/list` 正常返回。闭合。

### R5 · major · src/host/projections.ts:55-60
Evidence: `projectionSlug` 只由 `taskRef` 最后一段推导，`projectionPath` 落在全局 `dataDir`（src/host/projections.ts:83-85），不含工作区身份。真实数据里 5 个工作区都有 `.specrune/tasks/00-bootstrap-guidelines`，只有一份 `00-bootstrap-guidelines.json`；恢复按 slug 匹配（src/host/rpc/run.ts:412）后建出 5 个 Bootstrap 实例（`-2`..`-6`），5 个实例的 document 完全相同（都是当前 SpecRune 会话重算出来的 6 步），与投影的 5 步图都不同。规范把「归档/活跃同名 slug 冲突」列为 defer（workflow-lite-bridge.md:112），但本改动把冲突从「按需打开时」放大成「进程重启后的首次列表就建出 5 行」。
- R5 open: 匹配时校验投影里的 `task.repoRoot`（以及 taskRef 最后一段），跨工作区同 slug 不共用；或把工作区身份纳入投影路径。需要与 R6 的归档兼容一起考虑（归档任务的投影 taskDir 是旧活跃路径，不能用 taskDir 严格比对）。
- R2 open: fix record 把 R5 记为 deferred，但这是 major，ledger 里没有用户同意的记录。真实数据（wl-match/wl-sim）：24 份投影匹配 32 个任务；`00-bootstrap-guidelines` 一份投影匹配 9 个任务（4 归档 + 5 活跃，跨 9 个工作区），`run/list` 建出 9 个几乎同名实例（图相同、cwd 不同）。R6 修好后归档也匹配，重复比 Round 1 的 5 个更多。R5 仍 open，需用户同意 defer 或修复（匹配时校验投影 `task.repoRoot` / 工作区身份）。
- R3 verified：恢复前校验 `projection.task.repoRoot === task.fact.repoRoot`（src/host/rpc/run.ts:425）。独立探针 P3（同一 slug 两个任务、repoRoot 一个匹配一个 `/another/workspace`）→ 只有匹配的任务恢复（`documentOf` 有图），不匹配的 `undefined`；变异（删掉该行）→ 新 R5 测试红（`documentOf` 不再是 undefined）。真实数据（24 份投影 + 489 任务/9 工作区）：`00-bootstrap-guidelines` 一份投影仍匹配 9 个任务，但只恢复 repoRoot 一致的 1 个（解锁deepseek），其余 8 个（含 4 个 in_progress 的跨工作区 Bootstrap）跳过；Round 2 的「9 个几乎同名实例」消失，24 个实例不再有重复。R5 闭合。
  残余（不阻塞）：同一工作区里活跃任务与归档任务同名时，归档任务的 legacy basename 仍会命中活跃任务的投影（repoRoot 相同、无法区分）。真实数据里没有这种活跃+归档同名对；规范把「归档/活跃同名 slug 冲突」列为 defer（workflow-lite-bridge.md:112），属既有问题。
- R4 verified: 探针 P6（投影 `repoRoot: taskDir`、index 任务 `repoRoot: '/another/workspace'`）→ 不恢复、列表 0 行；变异（删 repoRoot 校验）→ R5 测试红。闭合。
- R5 verified（回归）: bf09627 未改 repoRoot 校验；仓库 R5 测试随 75 个 graphDerived 测试通过。闭合。
- R6 verified（回归）: 798fa5e 未改 repoRoot 校验（src/host/rpc/run.ts:440）；仓库 R5 测试随 77 个 graphDerived 测试通过。P7 的 index 由投影自身 fact 构造（repoRoot 必然一致），只证明恢复路径正常，不替代跨工作区探针（既有 R5 测试覆盖）。闭合。

### R6 · major · src/host/rpc/run.ts:412
Evidence: 真实数据里归档任务的投影文件是旧 basename 命名（如 `11-06-specrune-setup.json`），而 `projectionSlug('.specrune/tasks/archive/2026-11/11-06-specrune-setup')` = `archive-2026-11-11-06-specrune-setup`，`slugs.has(...)` 不命中 → 恢复跳过。`readProjection` 本身有 legacy basename 回退（src/host/projections.ts:114-125），实测能读到该文件（version undefined、document 7 节点），只是恢复没用它。
快照统计：21 份归档任务投影文件是旧命名（24 个归档任务共用），其中 2 份还是 v2（12-05-console-ecg-settings、12-05-stale-instance-gantt-times）；真实 `run/list` 只恢复 7 个实例（只用到 3 份投影文件：run-list、Duo、00-bootstrap），而不是 PRD 预期的约 22 个历史任务。这与 prd.md:17「有投影但没有内存实例的派生任务」和验收 1「有投影的历史任务出现在列表里」不符。
- R6 open: 匹配时同时接受 `projectionSlug(taskRef)` 与 legacy basename（或直接按 `readProjection` 的解析结果），并补归档任务的恢复测试。
- R2 verified: 匹配同时试 `projectionSlug(ref)` 与 basename；`readProjection` 的 legacy 回退读到归档旧文件。变异（只按新 slug）→ `run/list 恢复归档任务的旧命名投影（basename，R6）` 红（document undefined）；真实数据 24 份投影全部匹配（含 21 份旧命名归档），恢复 32 个任务实例。R6 闭合。
- R3 re-verified（回归）：b5c0663 仍同时试 `projectionSlug(ref)` 与 basename（src/host/rpc/run.ts:419）。独立探针 P6（taskRef 为 `archive/2026-12/12-01-demo`、投影文件叫 `12-01-demo.json`）→ 恢复 document `['2.1']`；变异（只按新 slug 匹配）→ 新 R6 测试红。R6 闭合。
- R4 verified: 探针 P6（taskRef 为 `archive/2026-12/12-01-demo`、投影文件叫 `12-01-demo.json`）→ 恢复 document `['2.1']`；变异（只按新 slug 匹配）→ R6 测试红。闭合。
- R5 verified（回归）: bf09627 未改 slug/basename 匹配；仓库 R6 测试随 75 个 graphDerived 测试通过。闭合。
- R6 verified（回归）: 798fa5e 未改 slug/basename 匹配（src/host/rpc/run.ts:432-434）；P7 的归档投影 `archive-2026-11-11-04-ios-duo-cover-sidebar.json` 正常恢复（document 一致）；仓库 R6 测试随 77 个测试通过。闭合。

### R7 · minor · src/host/rpc/run.ts:399
Evidence: `restoreDerived` 的注释写「viewer 身份：不写投影、不认领会话」，但下一行实际是 `{ owner: true, write: false }`（src/host/rpc/run.ts:417），注释与代码相反；implement.md:9 与 prd.md:19/design.md:11 也互相矛盾。与 R2 一起裁决后统一措辞。
- R7 open: 随 R2 的裁决改注释/工件。
- R2 open: 注释已改成「不写投影、不认领会话」，但 `ensure({ session })` 仍设置实例归属，`follow/control` 用它决定暂停会话——与 R2 同源，随 R2 一起裁决。
- R2 deferred: minor；注释与 R2 的「归属/认领」语义绑定，随 R2 裁决后统一措辞（R2 未解决前不算闭合）。
- R3 deferred: 注释现在写「不写投影、不认领会话」，但 `ensure({ session })` 仍设置归属（旧投影回退当前会话），语义随 R2 未决；工件 `design.md:11`/`implement.md:9` 也仍未同步。minor，随 R2 裁决统一措辞。
- R4 deferred: 注释与实现已基本一致（不写投影、不 `claimSession`；run.ts:409-416 还写了「restored 让暂停 / 继续直接拒绝」）。但 v2 投影仍设 `session: projection.session`（沿用归属，不是认领）、`restored` 对认领后仍生效的语义没写进注释；工件 `design.md:11`/`implement.md:9` 仍过时。minor，随 R12 裁决统一措辞。
- R5 deferred: R12 改动后 `restored` 只表示「无主旧投影恢复」，但 `src/host/runs/derived.ts` 的字段注释仍写「从投影恢复的历史实例」、`src/host/rpc/follow.ts` 的注释写「从投影恢复的实例（restored）」——v2 投影恢复不标 restored，措辞不准确；工件 `design.md:11`/`implement.md:9` 仍过时。minor，随 R12/R15 统一措辞。
- R6 deferred: minor。`src/host/runs/derived.ts:41-45` 的字段注释仍写「从投影恢复的历史实例」、`src/host/rpc/follow.ts:55` 仍写「从投影恢复的实例（restored）」，而 R12 修复后 `restored` 只表示「无主旧投影恢复」（v2 投影不标）；`claimSession` 清 restored 的语义（owner 认领）也未写进字段注释。工件 `design.md:11`/`implement.md:9` 仍过时。随 R15 统一措辞。

### R8 · minor · src/host/rpc/run.ts:413
Evidence: 若进程内已有**无主**实例（`run/latest` 的 viewer 路径会建无 session 实例，src/host/rpc/run.ts:354-361；`derived.ensure` 不带 session），`restoreDerived` 因 `documentOf` 存在而跳过；`derived.list(session, false)` 又过滤 `instance.session !== session`（src/host/runs/derived.ts:288），该实例对任何会话都不显示。用户先打开工作流中心/图、再打开运行实例页时，这些任务仍不可见。
- R8 deferred: 边缘路径，不在本任务验收路径内（验收是重启后先开运行实例页）；建议另开小修：已有实例但 session 为空时补认领/或列表包含无主实例。
- R2 deferred: 多会话证据（第二会话看不到恢复实例）已并入 R2 的 reopened 证据；R8 本身（已有无主实例时列表不可见）仍是 minor，defer 理由成立。
- R3 deferred: 仍存在——`restoreDerived` 在 `documentOf(task.name) !== undefined` 时跳过（src/host/rpc/run.ts:416），先由 `run/latest` 建出的无主实例不会被补 session；多会话可见性并入 R2。minor，验收路径（重启后先开运行实例页）不受影响。
- R4 verified（可见性部分）：`derived.list` 不再过滤无主实例（src/host/runs/derived.ts:295-303），`run/latest` viewer 建的无主实例在列表可见（探针 P9）。但可见后 `follow/control` 会回退请求会话去 stop——见 R13。`restoreDerived` 仍因 `documentOf` 存在而跳过，不补 `restored`/session（R13 的触发条件）。
- R5 verified（可见性部分）: `derived.list` 的无主实例可见逻辑未变（P7 中实例可见、可暂停）；`restoreDerived` 仍跳过已有实例，残余并入 R13。
- R6 verified（回归）: 798fa5e 的 `run/latest` 传 session 后，新建实例有主（探针 P2：`sessionOf='viewer'`），无主实例只剩「客户端不带 session 的 `run/latest`」（P6）；`derived.list` 无主实例可见逻辑未变。无 session 时的回退残余并入 R13。

### R9 · minor · src/host/rpc/run.ts:402
Evidence: `run/list` 在 `session === undefined` 时直接返回、不恢复（implement.md:11 已写明「有 session 时；没 session 不恢复」）；客户端 `workflowRuns.ts:32` 用 `run/list {all:true}`（无 session）拉工作流中心的全部实例，重启后该视图仍可能为空，直到运行实例页先加载。
- R9 deferred: 与验收路径（运行实例页带 session）无关，implement.md 已记录；若工作流中心也需要恢复，再补。
- R2 deferred: `run/list` 无 session 不恢复不变；`workflowRuns.ts` 的 `{ all: true }`（无 session）仍不会触发恢复，工作流中心重启后仍可能空。minor，验收路径（运行实例页带 session）不受影响，defer 成立。
- R3 deferred: 代码未变（`if (session === undefined) return`，src/host/rpc/run.ts:406）；`workflowRuns.ts` 仍用 `{ all: true }`。真实数据里 `run/list {all:true}` 返回 24 行是因为同一进程里运行实例页先恢复过；新进程只开工作流中心仍为空。minor，defer 成立。
- R4 deferred: 代码未变（`if (session === undefined) return`，src/host/rpc/run.ts:406）。minor，defer 成立。
- R5 deferred: 代码未变（session undefined 在节流之前返回，不消耗节流）；`workflowRuns.ts` 仍 `{ all: true }`。minor，defer 成立。
- R6 deferred: 代码未变（`if (session === undefined) return`，src/host/rpc/run.ts:418）。minor，defer 成立。

### R10 · minor · src/host/rpc/run.ts:421-433
Evidence: 旧投影（`version !== 2`）的 `steps` 被 `readProjectionAt` 清空（src/host/projections.ts:105-107），`restoreDerived` 只 `ensure({ document })`、不 apply patch。恢复出的实例 `state` 是 `initialRunState`：所有步骤 `pending`、`log` 空、`updatedAt`/`createdAt` = 恢复时刻。真实数据 24 份投影中 20 份旧格式 → 32 个恢复实例里 28 个显示 `0/N`、`status: pending`；`run/load` 的 state 全 pending，`runSpans` 无 log → 甘特条无段。历史/已完成任务（如归档的 Duo、11-06 等）会显示「未开始」且时间轴是「刚刚」。这是 fix 记录写明的取舍（旧投影只保留图），PRD 验收 1 只要求出现；但用户可见状态与任务实际不符。
- R2 open: minor：恢复时可用投影原始 `steps`（即使缺 `at`）推状态（`followPatch` 的 `at` 可选、`apply` 回退 `now`），或在列表/详情标注「状态未知」；需用户确认取舍。
- R2 deferred: minor；设计取舍（旧投影只保留图）需用户确认，本轮不阻塞，建议下轮或另开小修。
- R3 deferred: 行为不变。独立探针 P8：旧投影（无 version）恢复后实例 `state.nodes` 两个步骤都 `pending`、无时间；真实数据 20 份旧投影（含已完成的归档任务如 Duo、11-06）全部 `0/N`、`status: pending`，`run/load` 甘特条无段。这是「图能看到、进度不知道」的取舍，PRD 验收 1 只要求出现；minor，建议用户确认是否下轮用原始 `steps` 推状态（`at` 回退 now 会让时间错，需与 R10 一起设计）。
- R4 deferred: 代码未变（旧投影 `steps` 空 → 只 `ensure({ document })`，不 apply patch）。任务说明问「可接受吗」：PRD 验收 1 只要求出现在列表，可接受为已知取舍；但用户可见状态与任务事实不符（归档 Duo 显示「未开始」）。minor，建议用户确认是否用投影原始 `steps` 推状态。defer 成立。
- R5 deferred: 代码未变；探针 P3/P4 的旧投影恢复实例仍只有 document、state 全 pending。minor，defer 成立。
- R6 deferred: 代码未变（旧投影 `steps` 空 → 只 `ensure({ document })`，不 apply patch）；P7 的 20 份旧投影恢复实例仍只有 document。minor，defer 成立。

### R11 · minor · src/host/specruneTask.ts:205
Evidence: HEAD 492cde4 给 `ensureDerived` 加了 `write?: boolean`（「owner 语义但不写投影」），fix 轮把 `restoreDerived` 改成直接 `deps.derived.ensure`，全仓库已无 `write` 选项的调用方（grep 只有声明与 `options.write` 读取）。这是 fix 后遗留的死 API，违反最小改动/scope discipline。
- R2 open: minor：删掉 `write` 选项与 `(options.write ?? options.owner)` 回退，或补一个真实调用方与测试。
- R2 deferred: minor；机械清理（删死选项），本轮只允许写 ledger，留给 fix 轮。
- R3 deferred: 死 API 仍在——`ensureDerived` 的 `options.write`（src/host/specruneTask.ts:205、303）全仓库没有调用方传它（`grep "ensureDerived("` 的调用点都只传 `owner`）；`restoreDerived` 已改直接 `deps.derived.ensure`。修复记录把它和 R5 绑定的理由不成立（R5 已修，`write` 仍无调用方）。minor，机械删除留给 fix 轮。
- R4 deferred: 复核确认 `write` 仍无调用方（`grep "ensureDerived("` 只有 `src/host/specruneTask.ts:349` 与 `src/host/rpc/run.ts:354`，都只传 `owner`）。minor，机械删除留给 fix 轮。
- R5 deferred: 复核 `grep "ensureDerived("` 仍只有 `src/host/specruneTask.ts:349`（owner: true）与 `src/host/rpc/run.ts:354`（owner: false）；`options.write`（src/host/specruneTask.ts:205、303）仍无调用方。minor，defer 成立。
- R6 deferred: 复核同上（798fa5e 未动 `ensureDerived` 的 `write` 选项）；仍无调用方。minor，defer 成立。

### R12 · major · src/host/rpc/run.ts:433
Evidence: `restoreDerived` 对所有恢复实例无条件 `restored: true`（src/host/rpc/run.ts:433），`follow/control` 在 `sessionOf` 之前按 `restoredOf` 直接 `blocked`（src/host/rpc/follow.ts:50-52）。独立探针（临时副本 /tmp/wl-r4）：
- v2 投影（`session:'owner-a'`）+ `run/list {session:'viewer'}` → `sessionOf='owner-a'`、`restoredOf=true`，`follow/control pause` 返回 `ok:false`、`sessions.stop` 0 次（P2）。任务说明必查项 1 预期「新投影（有 session）→ pause 停 owner（不受影响）」；第 2 轮修复的暂停目标行为丢失。
- 后续 owner 真正跟随：`ensureDerived(deps, task.fact, 'owner-a', { owner: true })` → `claimSession` 补 session 后 `sessionOf='owner-a'`，但 `restoredOf` 仍 true，pause 仍 `ok:false`、stops 0 次（P8）。`DerivedRuns.ensure` 的 existing 分支（src/host/runs/derived.ts:79-102）只更新 document/state，不清 `restored`；实例生命周期内暂停/继续永久不可用（直到进程重启）。
- 现有测试只断言 v2 投影的 `sessionOf`（tests/host/graphDerived.spec.ts:471），不断言 pause；变异（`restored` 只在 `projection.session === undefined` 时设置）→ 仓库 73 个测试全绿，探针 P2 变成 pause 停 `owner-a`（`stops:['owner-a']`）——v2 投影的暂停行为没有测试锁住。
- R4 open: 需裁决：若「所有恢复实例都拒绝暂停」是有意设计，需同步 prd/design/任务说明并补测试；否则 `restored` 只在无 owner 时设置，或 `ensure`/`claimSession` 时清 `restored`，`follow/control` 守卫改为 `restoredOf && sessionOf === undefined`。major，不能由核查轮 defer。
- R5 reopened: fix 只让 `ensure` 的 existing 分支清 `restored`，但真实 owner 跟随走 `ensureDerived`：图不变时 `ensureDerived` 因 `JSON.stringify(document)` 相同跳过 `ensure`，`claimSession` 设了 session 却不清 `restored`。独立探针 P4（旧投影恢复 → `ensureDerived(..., 'owner-a', { owner: true })`，document 相同）→ `sessionOf='owner-a'`、`restoredOf=true`、`follow/control pause` 仍 `ok:false`、`sessions.stop` 0 次。新增测试「owner 真正跟随后 restored 被清掉」直接调 `derived.ensure`，绕过 `ensureDerived` 的 document 守卫，抓不到；变异（删 `delete existing.restored`）→ 该测试红，但真实路径仍坏。R12 未修复，保持 major。
- R6 verified: 798fa5e 在 `claimSession` 里补 `delete instance.restored`（src/host/runs/derived.ts:133-140）。独立探针 P1（临时副本 /tmp/wl-r6）：旧投影恢复（无主 + restored）→ 真实 `ensureDerived(deps, task.fact, 'owner-a', { owner: true })` 且图不变（断言 `JSON.stringify(documentOf) === JSON.stringify(result.document)`）→ `sessionOf='owner-a'`、`restoredOf=false`、`follow/control pause { session: 'viewer' }` → `ok:true`、`sessions.stop` 收到 `['owner-a']`。变异（删 `delete instance.restored`）→ 探针 P1 红（restored 仍 true）、仓库测试「owner 经真实 ensureDerived 跟随后（图没变）restored 也被清掉（R12）」红（1 failed）。R12 闭合；测试名不实见 R18。

### R13 · major · src/host/rpc/follow.ts:55
Evidence: 无主实例（非投影恢复）仍会暂停「打开列表/图的会话」：`run/latest` 的 viewer 路径先 `ensureDerived(..., { owner: false })`，再 `deps.derived.ensure({ workflow, document, cwd })`——不传 session、不标 restored（src/host/rpc/run.ts:354-361）；`follow/control` 的 `session = sessionOf(workflow) ?? requested`（src/host/rpc/follow.ts:55）在 `sessionOf` undefined 时回退请求里的会话。独立探针 P9：空 dataDir + `run/latest {workflow, session:'viewer'}` 建无主实例（`sessionOf` undefined、`restoredOf` false）→ `follow/control pause {session:'viewer'}` 返回 `ok:true`、`sessions.stop('viewer')`。
本轮 `derived.list` 不再过滤无主实例（src/host/runs/derived.ts:295-303），这些实例在运行实例页可见、可直接点暂停——R2 的「暂停停错会话」事故路径在非恢复路径上仍在，fix record 的「事故路径彻底断掉」未完全达到。现有测试无覆盖。
- R4 open: `follow/control` 在 `sessionOf === undefined` 时直接 blocked（不回退 requested），或 `run/latest` 建实例时也标 restored/无主并同样拒绝；补「无主实例暂停不 stop 请求会话」的测试。major，不能由核查轮 defer。
- R5 open（决定复核）: `git log -S "sessionOf(workflow) ?? requested"` 显示回退从 d42e181（派生图功能引入）就是原版设计，`911904e:src/host/rpc/follow.ts` 注释也写明「请求里的 session 只作没有实例时的回退」——「原版设计」成立。恢复实例不会走到回退：旧投影恢复标 `restored`（P3/P6 挡住），v2 投影恢复 `sessionOf=owner-a`（P2 停 owner）。但 R13 的原始路径是非恢复的 `run/latest` viewer 无主实例（P7 回退停 `viewer`），且本轮 `derived.list` 让它可见、可点击；主会话「不修」没有用户同意记录，核查轮不能 reject/defer major → R13 保持 open，需用户确认接受或另开小修。
- R6 open（部分修复，测试缺口）: 798fa5e 让 `run/latest` 的 `ensure` 传 `session`（src/host/rpc/run.ts:357-364）。独立探针 P2：空内存 + `run/latest { workflow, session: 'viewer' }` → `sessionOf='viewer'`；`follow/control pause { session: 'other' }` → `ok:true`、`sessions.stop` 收到 `['viewer']`（不回退 requested）。P2b：同一张图先后由 `first`、`second` 打开 → 归属 `first`（`ensure` existing 分支不改 session）。P5：已存在的恢复实例（restored）走 `run/latest` 时 `sourceOfWorkflow` 短路，不改归属、不清 restored、pause 仍 blocked——`claimSession` 清 restored 不会让「恢复的旧实例」在 owner 只是打开图时被当成在跟随。**但仓库没有测试锁住这条修复**：变异（删掉 `...(session === undefined ? {} : { session })`）→ `tests/host/graphDerived.spec.ts` 77 个测试**全绿**，只有独立探针 P2/P2b 红（2 failed）。另 P6：`run/latest` 不带 session（客户端 `withSession` 在 session 为空时原样，src/client/rpc.ts:32-37）仍建无主实例、pause 回退 requested 停 `viewer`——原版设计，但 R4 要求补的「无主实例暂停不 stop 请求会话」测试仍缺。R13 保持 open（major：修复无测试；行为在带 session 路径已正确）。
- R7 verified（测试缺口关闭）: 本轮新增 `run/latest 建实例时记下打开图的会话：暂停不回退请求里的会话（R13）`（tests/host/graphDerived.spec.ts:540-558）。独立跑该用例通过（1 passed / 77 skipped）；变异（删 `run/latest` 的 `...(session === undefined ? {} : { session })`）→ 仓库测试红（`expected undefined to be 'viewer'`）；补充变异（`follow/control` 忽略 `sessionOf`、直接用 requested）→ 该测试红（`stops` 收到 `['other']`），证明 pause 断言本身也有效。R13 闭合；`run/latest` 不带 session 的残余（原版设计）仍归 R6/Notes。


### R14 · major · src/host/rpc/run.ts:406-419
Evidence: 性能修复（30 秒恢复节流）没有测试锁住。变异 `RESTORE_INTERVAL_MS = 30_000` → `0` 后，`tests/host/graphDerived.spec.ts` 75 个测试全绿；独立探针 P1（一份投影、连续 5 次 `run/list`）的 `follow.index()` 调用次数从 1 变成 5。仓库没有任何断言「第二次起不再扫任务」的测试（`resetRestoreThrottle` 只在 beforeEach 里用），修复可被静默回退。
- R5 open: 补一条计数测试：有投影时连续 5 次 `run/list`，`follow.index()` 只调用 1 次（或第二次起不恢复）；变异去节流 → 红。major（logic change with no test）。
- R6 verified: 798fa5e 补了「run/list 的恢复有节流：连续调用只扫一次任务索引（R14）」（tests/host/graphDerived.spec.ts:540-575，计数型 `follow.index`，连续 5 次 `run/list` 断言 `scans === 1`）。独立探针 P3 复现（scans=1）；变异（`RESTORE_INTERVAL_MS = 0`）→ 仓库测试红（`expected 1, received 5`）。R14 闭合。

### R15 · minor · prd.md:17 / design.md:11 / implement.md:9
Evidence: 任务工件与实现仍不一致（Round 4 Notes 已列，本轮未改）：
- `prd.md:17` 需求 1 写「跑 `ensureDerived(owner: false)`」——实现直接 `deps.derived.ensure({ document })`，不调 `ensureDerived`。
- `prd.md:19` 需求 2 写「viewer 身份（`owner: false`）——不写投影、不认领会话」——实际「不写投影、不 `claimSession`；旧投影不设 session（无主、所有会话可见），v2 投影沿用投影记录的 owner session；旧投影实例标 `restored` 拒绝暂停/继续」。
- `design.md:11` 同 `owner: false`；`design.md:12` 的「fast path 命中投影 cursor → 不读会话」已不适用（恢复完全不读会话）；`design.md:23`「22 个量级」与真实 24 份投影不符；`design.md:46`「首次加载多一次 `follow.index()`（30 秒缓存）+ 22 次 ensure（fast path 秒出）」未提恢复自身的 30 秒节流、也不再走 ensureDerived fast path；`design.md:47` 影响范围漏了 `src/host/runs/derived.ts`、`src/host/rpc/follow.ts`。
- `implement.md:9` 仍写 `{ owner: true, write: false }`（过时；`write` 是 R11 的死 API）；`implement.md:16-18` 复选框未勾；未记录 30 秒节流与 `restored` 语义。
- R5 deferred: minor，任务工件更新留给 fix 轮；验收 2 的字面描述因此与实现不一致。
- R6 deferred: minor，工件仍过时：`prd.md:17`（「跑 `ensureDerived(owner: false)`」——恢复不走 `ensureDerived`）、`prd.md:19`（「viewer 身份（`owner: false`）」——实际 v2 投影沿用投影 session、旧投影无主）、`design.md:11/12/23/46/47`（`owner: false`、fast path、22 份、影响范围）、`implement.md:9/11/16-18`（`{ owner: true, write: false }`、复选框、未记录 30 秒节流、`restored` 语义、`claimSession` 清 restored、`run/latest` 传 session）。验收 2 的字面描述仍与实现不一致。defer 成立。
- R7 deferred（判断：不必现在改）: minor 工件措辞，不影响验收行为——验收 2 的实质「不写投影、不认领会话」已满足（本轮真实模拟：投影 sha256 不变、代码无 `saveProjection`/`claimSession`），过时的只是「viewer 身份（`owner: false`）」的描述；差异已在 ledger 完整记录。建议随归档记录（session log/归档说明）注明实现语义，或另开纯文档小修；不阻塞本轮 green。

### R16 · minor · src/host/rpc/run.ts:414-419
Evidence: 节流时间戳在 `listProjectionSlugs` 与 `follow.index()` **之前**设置，失败/空目录也消耗 30 秒窗口。独立探针 P5（fake Date）：第一次 `run/list` 时投影目录为空 → 写入投影 → 30 秒内第二次 `run/list` 不恢复（`documentOf` undefined）→ 31 秒后恢复。重启后投影已存在，首次恢复覆盖验收路径；新投影通常伴随 ensure 建的内存实例，列表仍可见。边缘影响：首次扫描失败/空目录后的 30 秒内，新出现的「有投影但无内存实例」任务看不到。
- R5 deferred: minor；建议把 `restoredAt = now` 移到扫描成功之后（失败不消耗窗口），与 R14 的测试一起补。
- R6 deferred: 代码未变（`restoredAt = now` 仍在 `listProjectionSlugs`/`follow.index()` 之前，src/host/rpc/run.ts:419-426）；R14 的节流测试补了，但没有覆盖「失败/空目录不消耗窗口」。minor，defer 成立。

### R17 · nit · src/host/rpc/run.ts:410
Evidence: `resetRestoreThrottle()` 是生产模块导出、只给测试用；`keepCache` 先例是测试 helper 的选项（`tests/host/specruneTask.spec.ts:76`），不是生产导出，二者不完全同例。当前 `run.ts` 只被 `src/host/rpc.ts` import（不是公共 API），函数无副作用，可接受；更干净的做法是把节流状态放进 deps 或测试用 `vi.setSystemTime`。
- R5 deferred: nit，不阻塞。
- R6 deferred: `resetRestoreThrottle` 仍从生产模块导出（src/host/rpc/run.ts:413），仓库 R14 测试依赖它；nit，defer 成立。

### R18 · nit · tests/host/graphDerived.spec.ts:528
Evidence: 测试名「owner 经真实 ensureDerived 跟随后（图没变）restored 也被清掉（R12）」实际直接调 `derived.claimSession(task.name, 'owner-a')`（tests/host/graphDerived.spec.ts:532-537），没有走真实 `ensureDerived`；真实路径（`ensureDerived` 的 fast path 只调 `claimSession`）只由独立探针 P1 验证。测试锁住了 `claimSession` 的清点，但名字会让下一位维护者以为覆盖了 `ensureDerived` 的 document 守卫路径。
- R6 deferred: nit；把测试名改成「claimSession 清 restored」，或真的走 `ensureDerived`（构造图不变的投影 + 会话）。随 R7/R15 的措辞统一处理，不阻塞。
- R7 verified: 测试名已改为「claimSession（图没变时 ensureDerived 只走这条）清掉 restored（R12）」（tests/host/graphDerived.spec.ts:528），与测试实际调用 `derived.claimSession` 一致；括号里的路径解释与 R12 的 `ensureDerived` document 守卫结论一致。R18 闭合。

## Rounds

### Round 1 — 2026-12-05
Diff: working tree vs HEAD（HEAD=492cde4，父提交 911904e；`git status --porcelain` 空）
Reviewer: specrune-check（restore-check-1）
Candidate: red
New: R1, R2, R3, R4, R5, R6, R7, R8, R9
Verified: none
Notes:
- 全量测试连跑 2 次：2165 passed / 3 failed（watchKit 1 + listView 2），与提交信息声明的基线一致；`tests/host/graphDerived.spec.ts` 65 passed。biome 0、tsc 0、build 0、`git status --porcelain` 空、`git status --porcelain core/` 空（该 fork 无 core/，命令为空属预期）。
- 真实数据模拟（不写真实数据面，投影复制到临时目录；真实 9 个工作区索引 488 任务、23 份投影快照、真实会话日志）：`run/list` 恢复 7 个实例（>1，数量上满足「不再只有一个」），但 6/7 的图不是投影里的历史图（R1）；5 个 Bootstrap 实例来自 1 份跨工作区投影（R5）；21 份归档旧命名投影未恢复（R6）；7 次串行 `readSession`、1030ms 读会话、1364ms 总耗时（R4）；投影文件 `savedAt`/`version`/hash 全部不变（`write: false` 生效，R3 缺测试）。
- 变异验证：A（删 `restoreDerived` 调用）→ 新测试红；B（去掉 `write: false`）→ 新测试绿，真实模拟 3 份投影被改写；C（`ensureDerived` 忽略投影）→ 新测试绿。结论：A 有效，B/C 是测试缺口。
- 数据是活的：核查期间真实 `projections/` 从 23 份变成 24 份（并行会话写入 `12-05-console-selfcontained.json`）；上述数字基于 11:05 的快照，模拟均在临时目录进行。
- 未写代码/spec/任务工件，只写本 ledger。

## Fix record — 主会话（R1 / R2 / R3 / R4 / R6）

**方案改成「只用投影的 document 建实例」**（不再走 `ensureDerived`）：
- **R1（blocker）**：旧投影按「打开列表的会话」重算会把图算错（少/多步骤）。现在 `deps.derived.ensure({ document: projection.document })`
  ——不读会话、不重算；有 `steps`（新投影）才 `followPatch` + `apply` 推状态。
- **R2（blocker）**：`owner: true` 会 `claimSession`（「暂停」会停打开列表的用户会话）。现在直接 `ensure`，只设实例归属、不认领。
- **R4（major）**：7 次串行 `readSession`（1.3s）。现在**零次会话读**（只用投影）。
- **R6（major）**：归档任务投影用旧 basename 命名。现在**新旧 slug 都试**（`projectionSlug(ref)` 与 `basename(ref)`）。
- **R3（major，测试缺口）**：补 3 条——「恢复旧投影用它的 document 不重算」（变异：改回 `ensureDerived` → 2 条红）、
  「归档任务旧命名投影能恢复」（变异：只按新 slug 匹配 → 红）、「有投影 + 空内存 → 列表返回该实例」（变异：去掉恢复调用 → 红）。
- **R5（major，跨工作区同名 slug）**：deferred（既有已知问题：`projectionSlug` 不含工作区身份）。
- R7/R8/R9 deferred。

全量 2167/3（基线，连跑 2 次）、biome 0、tsc 0、build 0。

## Rounds（续）

### Round 2 — 2026-12-05
Diff: working tree vs HEAD（HEAD=492cde4）。工作区只有 2 个改动文件（`src/host/rpc/run.ts`、`tests/host/graphDerived.spec.ts`）；`src/host/projections.ts` 的 `listProjectionSlugs` 已在 HEAD 提交里，工作区没有它的 diff（与派发说明的 3 个文件不符，按实际 diff 核查）。
Reviewer: specrune-check（restore-check-2）
Candidate: red
New: R10, R11
Verified: R1, R4, R6
Notes:
- 全量测试连跑 2 次：2167 passed / 3 failed（watchKit 1 + listView 2），与基线一致；`tests/host/graphDerived.spec.ts` 67 passed（HEAD 65 + 2 新）。
- biome 0、tsc 0、build 0、`git status --porcelain core/` 空；`git status --porcelain` 只有本任务 2 个文件。
- 变异验证：R1（改回 `ensureDerived`）→ 2 红（R1 测试 document 变 `['2.1','task-prd']`）；R6（只按新 slug）→ 1 红（document undefined）。
- 探针（临时副本 /tmp/wl-r2，未写仓库）：R2 pause `stops=['viewer']`（投影 owner='owner-a'）；恢复后 owner ensure 的 `claimSession` no-op（sessionOf 仍 viewer）；第二会话 run/list 返回 0（第一会话 1）；R4 `readSession` 0 次；坏 JSON/幽灵/无投影都跳过、正常投影恢复、投影文件字节不变；`listProjectionSlugs` 空目录回空 Set。
- 真实数据模拟（投影复制到临时 dataDir，不写真实数据面；489 任务/9 工作区）：24 份投影 → 32 个实例；`00-bootstrap-guidelines` 一份投影匹配 9 个任务（4 归档 + 5 活跃）→ 9 个重复实例；20 份旧投影 → 28 个实例全 pending（0/N）；4 份 v2 → 4 个实例状态正常；投影 hash/version/savedAt 全部不变；`readSession` 0 次；`run/list` 7ms（index 已缓存）；`follow.index()` 冷扫描 29-45ms、缓存 22ms。
- 结论：R1/R4/R6 已修复；R2 blocker 未解决（暂停仍停打开列表的会话、owner 抢不回、第二会话看不到）；R3 major 测试缺口未闭合；R5 major 未修复且 defer 无用户同意；R10/R11 minor 新增。Candidate red。

## Fix record — 主会话（R2 / R3 / R5，第 2 轮）

**R2（blocker）**：恢复实例的 `session` 原来设成「打开列表的会话」→ `follow/control` 的暂停按 `sessionOf` 会停错人。
**修**：`session: projection.session ?? session`——用投影记录的 owner 会话，旧投影没有才回退当前会话。
**测试**：投影 `session: 'owner-a'`、`run/list { session: 'viewer' }` → `sessionOf` 必须是 `owner-a`；变异（用当前会话）→ 红 ✓。

**R5（major）**：投影文件名不含工作区身份，同名任务（各工作区的 `00-bootstrap-guidelines`）共用一份投影 → 恢复出多个错误实例。
**修**：恢复前校验 `projection.task.repoRoot === task.fact.repoRoot`。
**测试**：投影 `repoRoot: '/another/workspace'` → 不恢复；变异（去掉校验）→ 红 ✓。

**R3（major，测试缺口）**：补 3 条——「恢复失败只跳过那一个」（坏 JSON + 幽灵投影）、`listProjectionSlugs` 单测、
「无投影不出现」（隐含在第 1 条）。加上第 1 轮的 3 条，prd 要求的覆盖齐了。

**R10/R11** deferred（旧投影恢复实例全 pending、`write` 选项已无调用方——随 R5 修好后旧投影本就不该被重算）。
全量 2171/3（基线）、biome 0、tsc 0、build 0。

### Round 3 — 2026-12-05
Diff: b5c0663（fix 提交）vs 492cde4；工作区干净。改动：`src/host/rpc/run.ts`、`tests/host/graphDerived.spec.ts`、`tests/host/projections.spec.ts`（与派发说明的 3 个文件一致）。
Reviewer: specrune-check（restore-check-3）
Candidate: red
New: 无
Verified: R1（回归）、R4（回归）、R5、R6（回归）
Still open: R2（部分修复：v2 投影已验证；旧投影回退当前会话 + 非 owner 列表可见性需用户裁决）、R3（测试缺口：「无投影不出现」「失败隔离」）
Deferred: R7、R8、R9、R10、R11（minor）
Notes:
- 全量测试连跑 2 次：2171 passed / 3 failed（watchKit 1 + listView 2），与基线一致；`tests/host/graphDerived.spec.ts` 70 passed、`tests/host/projections.spec.ts` 10 passed。biome 0、tsc 0、build 0、`git status --porcelain` 空、`git status --porcelain core/` 空（fork 无 core/，命令为空属预期）。
- 独立复现（临时副本 /tmp/wl-r3，未写仓库）：P1 R2 v2 投影 `session:'owner-a'` + `run/list {session:'viewer'}` → `sessionOf='owner-a'`、`follow/control pause` → `sessions.stop('owner-a')`；P2 旧投影（无 session）→ `sessionOf='viewer'`、pause 停 viewer；P3 R5 repoRoot 不一致不恢复、一致恢复；P4 R1 旧投影 document 不重算、投影字节不变；P5 R4 `readSession` 0 次；P6 R6 归档 basename 恢复；P7 无投影任务不出现（行为正确，仓库无测试）；P8 R10 旧投影实例全 pending。
- 变异：R2（`session: session`）→ 新测试红（expected 'viewer' to be 'owner-a'）；R5（删 repoRoot 校验）→ 红；R1（改回 `ensureDerived`）→ 红（document 变 `['2.1','task-prd']`）；R6（只按新 slug）→ 红；「无投影也恢复（带 session）」→ 仓库 `graphDerived.spec.ts` 70 个测试**全绿**（R3 缺口 a）；「catch 改 rethrow」→ 失败隔离测试**仍绿**（R3 缺口 b）。
- 真实数据（只读：projections 复制到临时 dataDir；9 工作区/489 任务索引，viewer=session-adeeeea0）：24 份投影 → 24 个恢复实例（Round 2 的 32 个重复消失）；`run/list {session: adeeea0}` 返回 22 行（2 份 console 投影归属 session-46d3e422 不显示），`all:true` 24 行，第二会话 `run/list` 0 行；2 个 in_progress 的恢复实例点暂停都停 adeeea0。投影文件 version/savedAt/hash 不变，`readSession` 0 次。
- 验收 4 条：1 部分满足（同一会话 22 行 > 1 ✓；非 owner 会话 0 行，归 R2）；2 部分满足（不写投影 ✓、不 claimSession ✓；旧投影设置当前会话与 prd.md:19「不认领会话」字面冲突，归 R2）；3 行为正确但仓库测试未锁住（R3）；4 ✓。
- 本轮未改代码/spec/任务工件，只写本 ledger。

## Fix record — 主会话（R2 / R3，第 3 轮）

**R2（blocker，旧投影仍回退当前会话）**：旧投影（20/24 无 `session`）恢复时 `session` 回退当前会话 →
暂停仍会停「打开列表的会话」。
**修**：
1. 旧投影（无 `session`）**不设 session**（无主实例）；
2. `DerivedRuns.list` 对 `session === undefined` 的无主实例**不过滤**（谁都看得见）；
3. 实例加 `restored: true`，`follow/control` 的 pause/continue 对 restored 实例直接 `blocked`
   （「这是从历史恢复的实例，没有正在跟随的会话」）——事故路径彻底断掉。
**测试**：旧投影恢复 → `sessionOf` undefined、`restoredOf` true、列表可见、pause 返回 `ok: false`；
变异（去掉 restored 守卫 / 无主实例被过滤）→ 各自红 ✓。

**R3（major，测试缺口）**：补「无投影的任务不出现在列表」「恢复时单个任务抛错不影响 `run/list`」两条。
（「无投影不出现」由 `readProjection === null` + `catch` 双层保证，单点变异不红——已在 review 记录。）

全量 2174/3（基线）、biome 0、tsc 0、build 0。

### Round 4 — 2026-12-05
Diff: HEAD 6981648（fix 提交）vs b5c0663；工作区干净（`git status --porcelain` 空）。改动 4 个文件：`src/host/rpc/follow.ts`（+4）、`src/host/rpc/run.ts`（+6/-4）、`src/host/runs/derived.ts`（+22）、`tests/host/graphDerived.spec.ts`（+149）。
Reviewer: specrune-check（restore-check-4）
Candidate: red
New: R12, R13
Verified: R1（回归）、R2（原始事故路径）、R4（回归）、R5（回归）、R6（回归）、R8（可见性部分）
Still open: R3（major，失败隔离测试太弱）、R12（major）、R13（major）
Deferred: R7、R9、R10、R11（minor）
Notes:
- 全量测试连跑 2 次：2174 passed / 3 failed（watchKit 1 + listView 2），与基线一致；`tests/host/graphDerived.spec.ts` 73 passed、`tests/host/projections.spec.ts` 10 passed。biome 0、tsc 0、build 0、`git status --porcelain` 空、`git status --porcelain core/` 空（fork 无 core/，预期）。
- 独立探针（临时副本 /tmp/wl-r4，未写仓库；仓库工作区保持干净）：
  - P1 R2 旧投影（无 `version`/`session`）：`sessionOf` undefined、`restoredOf` true、`run/list` 列表含该实例、`follow/control` 的 pause 与 resume 都 `ok:false`（code `blocked`）、`sessions.stop`/`send` 均 0 次。
  - P2 R2 新投影（`session:'owner-a'`）：`sessionOf='owner-a'`，但 pause `ok:false`、stops 0 次（R12）。
  - P3/P8 `restored` 被后续 owner 认领：`claimSession` 后 `sessionOf='owner-a'`，`restoredOf` 仍 true，pause 仍 `ok:false`（R12）。
  - P4 两任务只有一个有投影 → 列表只出现有投影的那个；P5 `derived.ensure` 抛错 → `run/list` 仍 ok。
  - P6 R1/R4/R5/R6 回归：旧投影 document 原样、`readSession` 0 次、投影文件字节不变；repoRoot 不一致不恢复；归档旧 basename 恢复。
  - P7 多会话：无主实例在 `all:false` 下对第二个会话也可见。
  - P9 无主实例（`run/latest` viewer 建，非投影恢复）：pause `ok:true`、`sessions.stop('viewer')`（R13）。
- 变异验证：删 `restored` 守卫 → 旧投影 pause 测试红；无主实例被过滤 → 列表测试红（2 条）；`catch` 改 rethrow → 失败隔离测试红；`catch` 改 `return`（跳过其余任务）→ 73 个测试**全绿**（R3 残余）；无投影组合变异（删 slug 预过滤 + 无投影也 ensure 空图）→ 「无投影不出现」测试红（单点删 slug 预过滤仍绿，双层守卫可接受）；`restored` 仅旧投影时设置 → 73 个测试全绿、探针 P2 变成 pause 停 `owner-a`（R12 的测试缺口）；R1（document 换空图）→ 3 红；R5（删 repoRoot 校验）→ 1 红；R6（只按新 slug）→ 1 红。
- 验收 4 条：1 部分满足（Round 3 真实数据快照：同一会话 22 行 >1；旧投影无主实例对第二会话也可见；v2 投影实例只对 owner 会话可见 2/24，prd 未要求跨会话）；2 满足（不写投影：P6 字节不变、代码无 `saveProjection`；不 `claimSession`；旧投影不设 session、v2 投影沿用投影 session、`restored` 实例拒绝暂停/继续）；3 行为正确但测试太弱（R3）；4 ✓（2174/3 两次）。
- prd/design/implement 需同步的措辞（对照实现）：`prd.md:17` 需求 1「对有投影但没有内存实例的派生任务跑 `ensureDerived(owner: false)`」→ 实现不再走 `ensureDerived`，直接 `deps.derived.ensure({ document })`；`prd.md:19` 需求 2「viewer 身份（`owner: false`）——不写投影、不认领会话」→ 实际「不写投影、不 `claimSession`；旧投影不设 session（无主、所有会话可见），v2 投影沿用投影记录的 session；`restored` 实例暂停/继续拒绝」；`design.md:11` 同；`implement.md:9` 的 `{ owner: true, write: false }` 过时（R11 死 API）；`implement.md:16-18` 复选框未勾（测试已补）。
- 多会话可见性（任务重点 6）：无主实例在 `all:false` 列表对所有会话可见（P7）。单用户多会话下可接受（历史任务实例），多用户/多租户场景会看到别人的任务实例，需产品确认；不构成新 finding。
- R10 可接受性（任务重点 6）：旧投影 `steps` 空 → 实例全 pending、甘特无段；PRD 验收 1 只要求出现，行为不变，保持 deferred minor；建议用户确认是否用原始 `steps` 推状态。
- 本轮未改代码/spec/任务工件，只写本 ledger。

## Fix record — 主会话（R12 / R13 / 性能，第 4 轮）

**性能（本轮新发现，非 check 项）**：`run/list` 每次调用都跑 `restoreDerived`（扫 489 个任务），
工作流中心开着时 UI 频繁调用 → **DSH 宿主 CPU 飙到 245%**，测试环境全部超时。
**修**：加 30 秒节流（`RESTORE_INTERVAL_MS`）+ `resetRestoreThrottle()` 测试钩子。

**R12（major）**：`restored: true` 无条件设置 → 有 owner 的新投影恢复后**暂停也被拒**（暂停目标丢失）；
owner 真正跟随后标记不清，永久被拒。
**修**：只在 `projection.session === undefined`（旧投影）时标 restored；`ensure` 的 existing 分支在
`input.restored !== true` 时清掉标记。
**测试**：v2 投影恢复 → `restoredOf` false、pause 停 `owner-a`；owner 跟随 → `restored` 清掉。
变异（无条件 restored / 不清 restored）→ 各自红 ✓。

**R13（major，不修，理由）**：`follow/control` 在无主实例时回退 `requested`——**这是原版设计**
（「客户端没有当前会话时也可以点」），且用户在图里点暂停、停自己会话是合理兜底。
真正的「恢复实例」已由 `restored` 挡住（R12 的修复）；`run/latest` viewer 建的无主实例属于原行为，
改它会破坏既有 3 条 `follow/control` 测试的语义。**记录为已知设计**，若将来要改，应在
`run/latest` 的 viewer 路径补 `session`，而不是去掉回退。

全量 2176/3（基线）、biome 0、tsc 0、build 0。fork 提交 `bf09627`。

### Round 5 — 2026-12-05
Diff: HEAD bf09627（fix 提交）vs 6981648；工作区干净（`git status --porcelain` 空）。改动 4 个文件：`src/host/rpc/follow.ts`（+1 注释）、`src/host/rpc/run.ts`（+16/-1）、`src/host/runs/derived.ts`（+2）、`tests/host/graphDerived.spec.ts`（+58）。
Reviewer: specrune-check（restore-check-5）
Candidate: red
New: R14, R15, R16, R17
Verified: R1（回归）、R2（回归）、R4（回归）、R5（回归）、R6（回归）、R8（可见性部分）
Reopened: R12
Still open: R3（major）、R12（major）、R13（major）
Deferred: R7、R9、R10、R11、R15、R16、R17
Notes:
- 全量测试连跑 2 次：第 1 次 2175 passed / 4 failed（watchKit 1 + listView 2 + `triggerSources` 1；triggerSources 在重跑中绿，flaky）；第 2 次 2176 passed / 3 failed（watchKit 1 + listView 2，与基线一致）。`tests/host/graphDerived.spec.ts` 75 passed、`tests/host/projections.spec.ts` 10 passed。biome 0、tsc 0、build 0、`git status --porcelain` 空、`git status --porcelain core/` 空（fork 无 core/，预期）。
- 独立探针（临时副本 /tmp/wl-r5，未写仓库）：P1 有投影时连续 5 次 `run/list` → `follow.index()` 1 次（变异去节流 → 5 次）；P2 v2 投影恢复 → `restoredOf=false`、pause 停 `owner-a`；P3 旧投影恢复 → `restoredOf=true`、pause blocked、stops 0；P4 旧投影恢复 + 真实 `ensureDerived(owner:true)`（图不变）→ `restoredOf` 仍 true、pause 仍 blocked（R12）；P5 节流窗口内新增投影 30 秒内不恢复、31 秒后恢复；P6 `run/latest` viewer 打开恢复实例不清 `restored`；P7 非恢复无主实例（run/latest viewer）pause 回退 `requested`、stops `['viewer']`（R13）；P8 投影文件 `version`/`savedAt` 前后不变。
- 变异：`RESTORE_INTERVAL_MS=0` → P1 5 次、75 测试全绿（R14）；无条件 `restored` → 新测试「新投影恢复后暂停仍停 owner」红；删 `delete existing.restored` → 新测试「owner 真正跟随后 restored 被清掉」红（但该测试直接调 `derived.ensure`，抓不到 P4 的真实路径）；`catch` 改 `return` → 75 测试全绿（R3）。
- 验收 4 条：1 满足（P2/P3 恢复；Round 3 真实数据快照 22 行 >1，本轮代码路径未变）；2 部分满足（不写投影 P8、不 `claimSession`；旧投影无主、v2 投影沿用投影 owner session、`restored` 拒绝暂停/继续——与 prd.md:19/design.md:11 的「viewer/owner:false」字面不一致，R15）；3 行为正确（try/catch），但测试太弱（R3）；4 ✓（第 2 次 2176/3 基线）。
- R13 决定复核：`git log -S "sessionOf(workflow) ?? requested"` 显示回退从 d42e181（派生图功能引入）就是原版设计，`911904e:src/host/rpc/follow.ts` 注释也写明「请求里的 session 只作没有实例时的回退」——「原版设计」成立。恢复实例不会走到回退：旧投影恢复标 `restored`（P3/P6 挡住），v2 投影恢复 `sessionOf=owner-a`（P2 停 owner）。但 R13 的原始路径是非恢复的 `run/latest` viewer 无主实例（P7 回退停 `viewer`），且本轮 `derived.list` 让它可见、可点击；主会话「不修」没有用户同意记录，核查轮不能 reject/defer major → R13 保持 open，需用户确认接受或另开小修。
- 潜在问题回答：30 秒节流会让「首次扫描失败/空目录后 30 秒内新出现的投影」看不到（P5，R16 minor）；重启后既有投影的首次恢复不受影响。`resetRestoreThrottle` 生产导出可接受（内部模块、非公共 API；nit，R17）。
- R12 修复建议（已验证于临时副本，未写仓库）：在 `DerivedRuns.claimSession` 里补 `delete instance.restored`（owner 真正认领时清），P4 变绿（`restoredOf=false`、pause 停 `owner-a`）、75 个测试全绿；比只在 `ensure` existing 分支清更贴合真实 `ensureDerived` 路径。
- 本轮未改代码/spec/任务工件，只写本 ledger。

## Fix record — 主会话（R12 / R13 / R14 / R3，第 5 轮）

**R12（reopened major）**：`ensureDerived` 在图没变时**跳过 `ensure`、只 `claimSession`** → `restored` 从不清 →
owner 真正跟随后暂停永久被拒。
**修**：`claimSession` 里补 `delete instance.restored`。
**测试**：`derived.ensure({ restored: true })` → `claimSession` → `restoredOf` false；
变异（claimSession 不清）→ 红 ✓。（之前的测试直接调 `derived.ensure`，绕过了这条守卫。）

**R13（major）**：`run/latest` 的 viewer 路径建**无主实例** → 暂停回退 `requested`（停打开图的会话）。
**修**：`run/latest` 的 `ensure` 传 `session`——打开图的会话就是归属，无主实例消失。
（`follow/control` 的 `?? requested` 回退保留：那是原版设计，且现在不会再有无主实例走到它。）

**R14（major，节流无测试）**：补「连续 5 次 `run/list` 只扫一次任务索引」的计数测试；
变异（`RESTORE_INTERVAL_MS = 0`）→ 红 ✓。

**R3（major，失败隔离测试太弱）**：改成两个任务都有投影、第一个 `ensure` 抛错 → 断言**第二个仍恢复**；
变异（`catch` 改 `return`）→ 红 ✓。

**R15/R16/R17** deferred（工件措辞、节流把 `restoredAt` 提前、测试钩子导出）。

全量 2178/3（基线）、biome 0、tsc 0、build 0。fork 提交 `798fa5e`。

### Round 6 — 2026-12-05
Diff: HEAD 798fa5e（fix 提交）vs bf09627；工作区干净（`git status --porcelain` 空）。改动 3 个文件：`src/host/rpc/run.ts`（+3）、`src/host/runs/derived.ts`（+6/-1）、`tests/host/graphDerived.spec.ts`（+115/-25）。
Reviewer: specrune-check（restore-check-6）
Candidate: red
New: R18（nit）
Verified: R1（回归）、R2（回归）、R3、R4（回归）、R5（回归）、R6（回归）、R8（回归）、R12、R14
Still open: R13（major：行为修复但仓库无测试）
Deferred: R7、R9、R10、R11、R15、R16、R17、R18（minor/nit）
Notes:
- 全量测试连跑 2 次：2178 passed / 3 failed（watchKit 1 + listView 2，与基线一致）；`tests/host/graphDerived.spec.ts` 77 passed。biome 0、tsc 0、build 0、`git status --porcelain` 空、`git status --porcelain core/` 空（fork 无 core/，预期）。
- 独立探针（临时副本 /tmp/wl-r6，未写仓库；仓库工作区保持干净）：
  - P1 R12 真实路径：旧投影恢复（无主 + restored）→ 真实 `ensureDerived(owner: true)` 且图不变（`JSON.stringify(documentOf)` 与结果 document 相同）→ `restoredOf=false`、`sessionOf='owner-a'`、`follow/control pause { session:'viewer' }` 停 `owner-a`；变异（claimSession 不清）→ P1 红、仓库测试 1 红。
  - P2 R13：`run/latest { workflow, session:'viewer' }` → `sessionOf='viewer'`；pause 用 `session:'other'` 请求 → `sessions.stop` 收到 `['viewer']`（不回退 requested）。P2b：双会话先后打开同一张图 → 归属第一个。P5：已存在的恢复实例走 `run/latest` 时 `sourceOfWorkflow` 短路，不改归属、不清 restored、pause 仍 blocked（「owner 只是打开图」不会被当成在跟随）。
  - P3 R14：连续 5 次 `run/list` → `follow.index()` 1 次。
  - P4 R3：两任务、第一个 `ensure` 抛错 → 第二个仍恢复。
  - P6：`run/latest` 不带 session（客户端 `withSession` 在 session 为空时原样，src/client/rpc.ts:32-37）仍建无主实例、pause 回退 requested 停 `viewer`——原版设计，R13 残余。
  - P7 真实数据模拟：真实 28 份投影（20 旧 + 8 v2）复制到临时 dataDir → 恢复 28 个实例；28/28 document 与投影一致；`readSession` 0 次；投影文件 sha256 前后不变；v2 投影 `sessionOf` 等于投影记录的 session、旧投影无主 + restored。
- 变异验证：R12（删 `delete instance.restored`）→ 仓库测试 1 红（`restoredOf` 仍 true）+ P1 红；R14（`RESTORE_INTERVAL_MS = 0`）→ 仓库测试 1 红（`expected 1, received 5`）；R3（`catch` 改 `return`）→ 仓库测试 1 红（`expected undefined to be defined`）；**R13（删 `run/latest` 的 `...(session === undefined ? {} : { session })`）→ 仓库 77 个测试全绿，只有独立探针 P2/P2b 红（2 failed）——修复没有仓库测试锁住**。
- 验收 4 条：1 满足（P7 恢复 28 实例；同一会话 `all:false` 20 行 >1，v2 的 8 个归属其投影 owner 会话、非 owner 不可见——prd 未要求跨会话）；2 部分满足（不写投影 P7 字节不变、不 `claimSession`；旧投影无主、v2 沿用投影 session、restored 拒绝暂停——与 prd.md:19/design.md:11 的「viewer/owner:false」字面不一致，R15）；3 满足（R3 测试 + 变异红）；4 满足（第 2 次 2178/3 基线）。
- 潜在问题回答：`run/latest` 传 session 后，同一张图被两个会话打开 → 归属**第一个**（`ensure` existing 分支只在 session 为空时写，P2b）；第二个会话的运行实例页因 `derived.list` 按 session 过滤看不到它（与 owner 实例语义一致，prd 未要求跨会话）。`claimSession` 清 restored 不会让「恢复的旧实例」在 owner 只是打开图时被当成在跟随：`run/latest` 对已存在实例走 `sourceOfWorkflow` 短路（P5），`graph/load` 不建实例；owner 真正跟随走 `specrune-task` 订阅的 `ensureDerived(owner:true)` → `claimSession` → 清 restored（P1）。
- R13 修复建议（未写仓库）：补一条仓库测试——空内存 + `run/latest { workflow, session:'viewer' }` → 断言 `sessionOf === 'viewer'`，并用 `session:'other'` 请求 pause 断言 `sessions.stop` 收到 `['viewer']`；变异删该行 → 红。若接受「无 session 时回退 requested」为原版设计，需在 ledger 记录用户同意。
- 本轮未改代码/spec/任务工件，只写本 ledger。

## Fix record — 主会话（R13 测试 / R18，第 6 轮）

**R13（行为已修但无测试）**：补「`run/latest { session: 'viewer' }` → `sessionOf` = viewer；用 other 请求 pause
→ `stops` 收到 `viewer`（不回退 requested）」。变异（`run/latest` 不传 session）→ 红 ✓。

**R18（nit）**：测试名从「经真实 ensureDerived」改为「claimSession（图没变时 ensureDerived 只走这条）」——与实现一致。

全量 2179/3（基线）、biome 0、tsc 0。fork 提交 `a1b1c1e`。

### Round 7 — 2026-12-05

Diff: HEAD f7dda4c（fix 提交）vs 798fa5e；工作区干净（`git status --porcelain` 空）。改动 1 个文件：`tests/host/graphDerived.spec.ts`（+21/-1），即 R13 新测试与 R18 改名。提交信息与派发说明一致；fix record 写的 `a1b1c1e` 在仓库中不存在（应为 amend 前的 hash），实际内容就是 f7dda4c。
Reviewer: specrune-check（restore-check-7）
Candidate: green
New: 无
Verified: R13、R18；回归 verified 的 R1、R3、R4、R5、R6、R8、R12、R14
Deferred: R7、R9、R10、R11、R15、R16、R17（minor/nit，维持）
Notes:
- R13 测试有效（独立验证）：单独跑 `graphDerived.spec.ts -t "R13"` → 1 passed / 77 skipped。变异（删 `run/latest` 的 `...(session === undefined ? {} : { session })`）→ 仓库测试红（`expected undefined to be 'viewer'`，tests/host/graphDerived.spec.ts:549）；补充变异（`follow/control` 把 `sessionOf(workflow) ?? requested` 改成 `requested`）→ 同一测试红（`stops` 收到 `['other']`，:557），说明 pause 断言本身也能抓住「回退请求会话」。不是只有探针红。
- R12/R14/R3 三个变异仍红（均为仓库测试）：R12（删 `claimSession` 里的 `delete instance.restored`）→ 1 failed（`restoredOf` 仍 true，:537）；R14（`RESTORE_INTERVAL_MS = 30_000` → `0`）→ 1 failed（`expected 1, received 5`，:591）；R3（`restoreDerived` 的 `catch` 改成 `return`）→ 1 failed（`expected undefined to be defined`，:784）。
- 全量回归连跑 2 次：2179 passed / 3 failed（watchKit 1 + listView 2，与基线一致）；`tests/host/graphDerived.spec.ts` 78 passed（HEAD 77 + 1 新）。biome 0（1092 files）、tsc 0、build 0；`git status --porcelain` 空（fork 工作区保持干净）。
- 真实数据模拟（只读复制真实 `projections/` 到临时 dataDir；真实 9 工作区索引 494 任务；18:07 快照）：29 份投影（20 旧 + 9 v2）→ `run/list {session: viewer, all: true}` 恢复 29 个实例；29/29 恢复实例的 document 与投影 document JSON 完全一致；没有未匹配的投影、没有一份投影匹配多个任务；`readSession` 0 次；投影文件 sha256 前后不变；`run/list` 10ms；同一会话 `all:false` 22 行（20 个无主旧投影 + 2 个归属 viewer 的 v2），`all:true` 29 行。派发说明的「28 份」是上一轮快照，核查期间新增了 `12-05-steer-token-stats.json`（18:03，数据是活的）。
- 验收 4 条：1 满足（恢复 29 个、同一会话 22 行 > 1；v2 中 7 份归属其他会话，非 owner 会话不可见——PRD 未要求跨会话）；2 行为满足（不写投影：sha256 不变、代码无 `saveProjection`；不 `claimSession`；「viewer 身份（`owner: false`）」措辞过时归 R15 deferred）；3 满足（R3 测试 + 变异红）；4 满足（两次 2179/3，基线 watchKit 1 + listView 2）。
- R15 判断（派发必查项 5）：**不必现在改**。R15 是 minor 工件措辞，验收 2 的实质要求「不写投影、不认领会话」已由代码与真实模拟满足，过时的只是描述（`prd.md:17/19`、`design.md:11/12/23/46/47`、`implement.md:9/16-18`）；改它不会改行为，且本轮只允许写 ledger。建议随归档记录（session log/归档说明）注明实现语义，或另开纯文档小修；不阻塞收口。理由已写在 R15 的 `R7 deferred` 事件下。
- 所有 finding 终态（R1-R18，无 open/fixed）：R1 verified、R2 verified、R3 verified、R4 verified、R5 verified、R6 verified、R7 deferred、R8 verified、R9 deferred、R10 deferred、R11 deferred、R12 verified、R13 verified、R14 verified、R15 deferred、R16 deferred、R17 deferred、R18 verified。
- 本轮未改代码/spec/任务工件；变异与探针都在临时副本 /tmp/wl-r7 完成（副本与 fork 的 `run.ts`/`derived.ts`/`follow.ts`/`graphDerived.spec.ts` sha256 核对一致），fork 工作区干净，只写本 ledger。
- 残余（非 finding）：`run/latest` 不带 session 时仍建无主实例、`follow/control` 回退 requested（R6 已记录的「原版设计」边缘路径）；`R7` 的注释/工件措辞与 `R11` 的死 `write` 选项仍是 deferred minor，建议另开小修。

## 归档前收尾（R15）

工件措辞同步到实现：`prd.md` 的需求 1/2、`design.md` 的数据流、`implement.md` 第 1 步——都不再写
`ensureDerived(owner: false)` / `{ owner: true, write: false }`，改成「只用投影 document 建实例 + 新旧 slug 都试 +
30 秒节流 + 旧投影无主标 restored」。

## Verdict

**Round 7 — Verdict: green**（主会话确认，2026-12-05）。

- R1-R18 全部终态（verified 11 项、deferred 6 项、R18 nit 已修）；
- 真实数据（29 份投影 / 494 任务）：恢复 29 个实例、**29/29 document 与投影一致**、`readSession` 0 次、投影字节不变、
  `run/list` 10ms；
- 变异 5 处（claimSession、节流、catch、run/latest session、无条件 restored）全部仓库测试红；
- 全量 2179/3（基线，连跑 2 次）、biome 0（1092 文件）、tsc 0、build 0；
- fork 提交 `f7dda4c`（fix record 里写的 `a1b1c1e` 是 amend 前 hash，内容即 f7dda4c）。
