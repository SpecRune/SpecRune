# 资源读线从卡片左边出 — Review

## 主会话自查（Round 1）

**根因（实测折点证实）**：`routeFileLink` 对 `read` 恒返回 `file: 'out'`（卡片右边缘）。
资源在右、步骤在左时，读线从卡片右边出发**绕整列卡片外侧**（x=824）再折回左侧，
横段挤在卡片间的窄缝里，三条读线在右侧竖段还叠在一起 → 看起来「没连上」。

修复前折点：`prd→2.1: [[810,190],[824,190],[824,330],[94,330],[94,344]]`
修复后折点：`prd→2.1: [[520,190],[506,190],[506,330],[94,330],[94,344]]`（起点=卡片左边缘）

**修法**：`read` 且 `file.x > step.x + step.w` → `file: 'in'`（卡片左边）；资源在左仍是 `'out'`。

**变异**：读线恒 `'out'` → `route.spec` 的 routeFileLink 用例**红** ✓。

**数据层已排除**：4 条资源边都在、`takenEdges` 里读边都是 taken（不是淡出/聚光）。

**门禁**：全量 1155/3（基线）、biome 0 error、tsc 0、build 0。

**注意**：这是画布**视觉**改动，主会话无法在无浏览器环境验证真实观感——需用户重启后确认。

## 严重缺陷（主会话自查发现，已回滚）

**我的改动把线弄没了。** `routeFileLink` 返回 `file: 'in'`，`buildEdges` 把它当成边的
`sourceHandle: 'in'`——但资源卡的 `in` 句柄是 **`type="target"`**（只作边终点），
`out` 才是 `type="source"`。React Flow 的边要求 sourceHandle 是 source 型句柄，
否则**整条边不渲染** → 用户看到「四件套 md 产物完全不连线了」。

**已 `git revert b28cfc7`（`caf4804`）**，恢复原来的 `file: 'out'`。

**正确的做法**（若还要修观感）：给资源卡**左侧加一个 `type="source"` 的句柄**（如 `outLeft`），
`FileHandle`/`FILE_SPOTS` 加它，读线在资源位于右侧时用它——句柄类型必须匹配，
不能拿 target 型当 source。

本轮教训：**改了句柄 id 必须核对该句柄的 `type`**；这是纯视觉改动，本应先在真机看一眼再提交。

## 正确修法（e85812d）

- `FileHandle` 加 `outLeft`；`FILE_SPOTS.outLeft = { side:'left', at:0.3 }`；
- `ResourceCard` / `DisplayCard` 各加一个 **`type="source"`** 的 `outLeft` 句柄（左侧 30% 处）；
- `routeFileLink`：`file.x > step.x + step.w` → `file: 'outLeft'`；
- 真实数据（`12-04-omlx-steer-console`）：读线 `handles.source = 'outLeft'`、折点起点 x=520（卡片左边缘），
  `used` 含 `outLeft`（句柄会显示）；
- 变异（读线恒 `out`）→ `route.spec` 红；
- 全量 1155/3（基线）、biome 0 error、tsc 0、build 0。

**关键差异**：上次用 `in`（target 型）当边 source → 整条边不渲染；这次 `outLeft` 是 source 型，合法。

---

### Round 1 — 2026-12-07（e85812d）

Diff: fork `dsh-workflow-lite` `e85812d` vs `caf4804`（`git show e85812d`），工作区干净
Reviewer: specrune-check（readline-check-1）
Candidate: red

**独立验证结论（全部自跑，未采信自报）**

- ✅ 真实投影 `12-04-omlx-steer-console`（归档 taskDir）经 `deriveDocument`+`buildRoutes`：
  `task-prd/design/implement → 2.1` 三条读线 `handles.source === 'outLeft'`，折点起点 x=520（卡片左边缘），
  无 x>810 绕外点；`used` 里三张资源卡均含 `outLeft`。
  实测折点：prd `[[520,151.4],[509.5,151.4],[509.5,206],[96.2,206],[96.2,212]]`；
  design `[[520,407.4],…,[96.2,308]]`；implement `[[520,663.4],…,[96.2,308]]`。
- ✅ `outLeft` 是 `type="source"`（ResourceCard / DisplayCard）；`@xyflow/system getEdgePosition`
  以 `sourceHandle='outLeft'` 返回非空（sourceX=520, sourcePosition=left）——这次能真正渲染。
- ✅ 不回归：`routeFileLink('read',…资源在左)` → `out`；`write` → `in`；bus 场景仍用 `outBus/inBus`
  （`busRoute` 不经 `routeFileLink`，探针 bus 边 `source=outBus`）。
- ✅ 变异（读线恒 `out`）→ `tests/client/route.spec.ts` 红（`expected {…file:'out'}` vs `'outLeft'`）。
- ✅ 门禁（`e85812d` 导出树，不动 fork 工作区）：`test` 3 failed / 1146 passed / 9 skipped，
  3 failed = 基线 watchKit 1 + listView 2（与 `c1d27d3`/`b28cfc7` 同，非新增）；`tsc --noEmit` exit 0；
  `biome check src/ tests/` exit 0（0 error / 170 存量 warning）；`build` exit 0。

#### Findings

##### F1 · major · src/client/ui/canvas/cards/InputCard.tsx（缺 `outLeft`）/ src/client/model/route.ts:110

Evidence: `routeFileLink` 对「卡片在步骤右边」一律返回 `outLeft`，而 `routeEdge` 把 `ask` 也当 `read` 走
（`way = kind==='write'?'write':'read'`）。InputCard 只有 `id="out" type="source"`（右侧），**没有 `outLeft`**。
探针：输入卡在步骤右侧时 `buildRoutes` 给出 `handles.source='outLeft'`；`@xyflow/system getEdgePosition(sourceHandle='outLeft')`
对该节点 → `null` + error 008「Couldn't create edge for source handle id: outLeft」→ **整条 ask 边不渲染**。
改动前该场景用 `out`（InputCard 上存在）可正常渲染 → 属**回归**（静默丢线，与被修 bug 同类）。
触发条件：用户把输入卡手动拖到其读者步骤右侧（自动布局 `inputSpot` 默认放左侧，故默认态安全）。
- R1 open: 建议 InputCard 也补 `type="source"` 的 `outLeft`（左 30%），或让 `ask` 只在 `out` 上走。

##### F2 · major · .specrune/tasks/12-07-read-line-from-left/{prd,design,implement}.md

Evidence: 三份工件仍写 `file: 'in'`（prd:23/27、design:10/14/25、implement:7/11/26），而 `e85812d` 实现为 `outLeft`。
验收项 #1「资源在步骤右边 → 返回 `file:'in'`」按字面已不成立——修正为 `outLeft` 后工件未同步（spec drift）。
- R1 open: 主会话把三份工件的 `in` 改为 `outLeft` 并写清「`in` 是 target 型不能当边 source」。代码行为正确，仅工件滞后。

##### F3 · minor · src/client/ui/canvas/cards/ResourceCard.tsx:106-114 / DisplayCard.tsx:404-412

Evidence: 新 `outLeft` 句柄无条件渲染（无 `data-used` / `handleAux` 门控），与 StepCard 备用点「平时不露、挂上线才显示」
（`data-used={data.used.includes(...)}`）约定不一致 → 每张资源卡左侧常驻一个未使用的 source 圆点；定位用内联 `top:'30%'`
而非 `spotVar(FILE_SPOTS.outLeft)`。建议 + `data-used={data.used.includes('outLeft')}`（`used` 已含 outLeft）。
- R1 deferred（minor，不影响验收）：建议顺手统一。

##### F4 · minor · src/client/model/connect.ts:35-55（`dragKindOf` / `FILE_OUT`）

Evidence: `dragKindOf('resource','outLeft')` 返回 `null`、`FILE_OUT` 不含 `outLeft` → 从新的 `outLeft` 点手动拖线
起不了 `read` 也落不下（句柄是死的），但它作为 source 句柄常驻可见。
- R1 deferred（minor）：若保留可见句柄，建议把 `outLeft` 纳入 read 起点规则。

**已排除的潜在问题**：①读写同左已分离（read `outLeft` 30% / write `in` 50%，prd 读线 y≈151 vs 写线 y≈199，不再重叠）；
②资源在步骤上方走 bus，不经 `fileRight`，无误伤；③`fileLinkEnds` / `hitBy` 均基于 `routeFileLink`，自动随 `outLeft`，无需另改。
注：design/implement 两条读线仍共用 y=323 走廊重叠（都进 2.1 的 `read` 点），非本次验收项，且修复前三条全叠，属改善。

---

### Round 2 — 2026-12-07（43ece23）

Diff: fork `dsh-workflow-lite` `43ece23` vs `e85812d`（含中间 `33961bd`；`git show`），工作区干净
Reviewer: specrune-check（readline-check-1）
Candidate: green

**F1（ask 保护）— 已修并验证**
- 独立构造「输入卡 `ask-1` 在步骤 `1.0` 右侧」doc → `buildRoutes` 后 `handles.get('e-ask').source === 'out'`（探针 ✅）；
  bend 起点 x=760（输入卡右边缘），`getEdgePosition(sourceHandle='out')` 非空（可渲染）。
- 变异（删 `if (kind === 'ask') route.file = 'out'`）→ 新测试「读线的 outLeft 只用于资源卡」红（`expected 'outLeft' to be 'out'`）✅。
- R2 verified。

**F2（工件同步）— 部分完成：prd 已同步，design/implement 仍残留 `in`**
- `prd.md` 三处已改 `outLeft`（需求 / 测试 / 验收），验收契约与实现一致 ✅。
- 但 `design.md:10` / `design.md:25` / `implement.md:7` / `implement.md:26` 代码片段仍写 `file: fileRight ? 'in' : 'out'`；
  `design.md:14` 把 `outLeft` 误述为 `FILE_SPOTS.in = {side:'left', at:0.5}`（实为 `outLeft = {side:'left', at:0.3}`）；
  `design.md:41`「读写共用左侧边（in）」亦过时。
- 降级为 minor（阻断性的「验收项字面不符」已随 prd 修复消失、代码行为正确），defer：建议主会话订正 design/implement 残留 `in` 片段，非阻塞。
- R2 deferred（minor，理由见上）。

**回归确认（✅）**
- 真实投影 `12-04-omlx-steer-console`：`task-prd/design/implement → 2.1` 仍 `source='outLeft'`、折点起点 x=520、无 x>810；`used` 含 `outLeft`。
- `routeFileLink`：资源在左 → `out`；资源在右 → `outLeft`；`write` → `in`。
- bus 场景仍 `outBus/inBus`（`busRoute` 不经 `routeFileLink`）。

**门禁（`43ece23` 导出树，未动 fork 工作区）**
- `test`：3 failed / 1147 passed / 9 skipped = 基线 watchKit 1 + listView 2（非新增）；`route.spec` 14 passed。
- `tsc --noEmit` exit 0；`biome check src/ tests/` exit 0（**0 error**，168 warning，较上轮 170 少 2——lead 清的 c1y/c2y 与格式化生效；
  且该测试里 `c1y=sy`、`c2y=ty` 与原写法数值等价，未削弱断言）；`build` exit 0。
- `specrune specs --check`：我实测 **真错误 6（断言判假 0）**，均为 `.specrune/spec/plugins/*` 既有 path-ref，与本任务（未改 `spec/`，`git status` 证实）无关。
  ⚠️ 与 lead 所述「真错误 5」**不一致**——非本改动引入，请 lead 复核基线计数。

**F3 / F4 判定（均可 defer）**
- F3（`outLeft` 句柄常驻、未按 `data-used` 门控）仍在：`ResourceCard.tsx:108` / `DisplayCard.tsx:406` 无条件渲染 → 纯观感、不影响验收 → **defer（minor）**。
- F4（`connect.ts` 不认 `outLeft`，从该点手动拖线无效）仍在：`FILE_OUT` 无 `outLeft` → 仅手动拖线受影响，自动路由不受影响 → **defer（minor）**。

**Note**：design/implement 两条读线仍共用 y=323 走廊（都进 2.1 的 `read` 点），非验收项且较修复前改善；如需完全区分需另开 nudge 任务。

## 归档前收尾（F2 残余 / F3 / F4）

- **F2 残余已订正**：`design.md` 的代码片段 `file: fileRight ? 'in' : 'out'` → `'outLeft'`；
  `FILE_SPOTS` 描述改成 `outLeft = {side:'left', at:0.3}`（source 型）；「读写共用左侧边（in）」→「read 30% / write 50% 分开」；
  `implement.md` 同步。`specs --check` 回到**真错误 5**（顺手把 bridge spec 里新引入的一处 `[path-ref] review.md` 改成文字）。
- **F3 / F4 deferred（minor）**：`outLeft` 句柄常驻未按 `data-used` 门控（纯观感）；
  `connect.ts` 不认 `outLeft`（手动从该点拖线无效，自动路由不受影响）。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-07）。

- F1（ask 边仍 `out`）verified（变异红）；F2 残余已订正；F3/F4 deferred minor；
- 真实数据：资源读线 `outLeft`、起点 x=520（卡片左边缘）、`used` 含 `outLeft`；资源在左仍 `out`、写线 `in`、bus 不变；
- 全量 1156/3（基线）、tsc 0、biome **0 error**、build 0、`specs --check` 真错误 5；
- fork 提交：`caf4804`（revert 错误改动）→ `e85812d`（outLeft 正确修法）→ `43ece23`（ask 保护 + 工件 + lint）。
