# Review ledger

> 范围：fork `dsh-workflow-lite` 的 `ce85681..HEAD`（5 个提交，HEAD `99ca861`）+ SpecRune `e2cd90a0`。
> 本轮是第 1 轮独立核查（check 子代理 recent-check-1）。fork 工作区干净，HEAD 未变。

## Findings

### R1-1 · major · tests/host/specruneTask.spec.ts:788-807

Evidence: 用例「ensure 的 TTL 覆盖新事件：4 秒后新增步骤必须进 document（R1-1 单点覆盖）」会间歇性红。
实测（HEAD `99ca861`、工作区干净）：

- 干净全量 `pnpm --config.verify-deps-before-run=false test` 跑 2 次：1 次 3 失败（基线），1 次 4 失败（多出的正是本用例）；
- 整个文件连跑 7 次：3 红 4 绿；单独 `-t "ensure 的 TTL 覆盖新事件"` 跑 5 次全红；
- 插桩（临时改测试、已还原）：两次 `flush()` 之后 `env.reads.length` 仍是 1，第二次 ensure 没跑；把等待换成 60ms 真实定时器后 `reads=2`、`2.1` 出现、用例转绿。

根因：`ensureDerived` 末尾 `await saveProjection(...)` 写盘（src/host/specruneTask.ts:282-291），`runSerial`（同文件 308-316）把第二次通知排在上一次 ensure 的整条 promise 之后；测试只用两个 `setImmediate` 的 `flush()`，覆盖不到写盘那段 I/O，断言早于第二次 ensure。

影响：验收「全量测试通过（基线 watchKit 1 + listView 2）」的基线不成立——同一份代码可能是 3 或 4 个失败。与本次 5 个提交无关（它们只动 `ShowScene.tsx` / CSS），是投影缓存（任务 12-04）引入的测试时序脆弱。

建议修法（机械）：第二次 `fire` 之后改用 `await vi.waitFor(() => expect(...).toContain('2.1'))`，保留 `keepCache: true`。

- R1 open: 待修/待下一轮验证。
- R2 verified: `d310f8e` 改用 `vi.waitFor`；单文件独立复跑 5/5 绿（每次 36/36）；变异去掉 `ensureDerived` 投影命中判断那处 `readSessionCursor(..., ENSURE_CACHE_MS)`（src/host/specruneTask.ts:197）→ 该用例红（`expected [ '1.0', '1.1' ] to include '2.1'`，1067ms，waitFor 超时）；恢复后 sha256 一致、工作区干净。

### R1-2 · minor · .specrune/spec/plugins/workflow-lite-bridge.md:96

Evidence: 规格写「SpecRune 的步骤按 4 列换排，`1.4→1.5` 正好在换排点」，但每排几个是 `showLayout` 按视口算的（src/client/model/showLayout.ts:1160-1180 的 `fitOf`/`rows` 循环；同一张图在不同宽度下测试里 `perRow` 取到 3 或 5：tests/client/showLayout.spec.ts:689、708）。「4 列」只是用户当时窗口下的观察值；窗口更宽/更窄时换排点会移到别的步骤，而「回环始终展开」的结论不变。

建议：改成「14 步在常见窗口下换排成 4 列（`perRow` 按视口算）」或只写「落在换排点（如 1.4→1.5）」。

- R1 open: 交给主会话写 spec 时一并改（本轮不改 spec）。
- R2 verified: `799e8161` 已改成「按视口 `perRow` 换排后 `1.4→1.5` 常落在换排点」，与 `showLayout` 的 `fitOf`/`rows` 按视口计算一致。

### R1-3 · minor · .specrune/spec/plugins/workflow-lite-bridge.md:98

Evidence: 「代价是……可能压住中间卡片」方向反了。展示视图的线画在卡片**底下一层**：`.lines` 在 DOM 中先于卡片、`position: absolute`、`pointer-events: none`（src/client/ui/show/show.module.css:40-44），卡片 `background: var(--wl-panel)` 不透明（src/client/ui/faces/card.module.css:17-22），CSS 注释也明写「线画在卡片底下一层」（show.module.css:291-297）。回环不会盖住卡片，只会从卡片底下穿过、在卡片之间的空白处露出来。

建议：改成「中段常驻，回环会从中间卡片底下穿过」。

- R1 open: 同上。
- R2 verified: `799e8161` 已改成「层叠上不会压住卡片（线层在卡片之前、`pointer-events: none`）；代价是中段可见但不可悬停/点击」，与 show.module.css:40-44、card.module.css:17-22 一致。

### R1-4 · minor · src/client/ui/show/ShowCutLine.tsx:2-3（及 src/client/ui/show/show.module.css:79-82）

Evidence: 组件模块注释仍写「平时只画两头，端点是空心点；悬停……中段从两个端点往中间长出来，端点收起」，CSS 注释写「平时只有两头……悬停时中段长出来」。`ShowScene` 是唯一调用方且恒传 `open`（ShowScene.tsx:259），折叠态在应用里已不存在——注释描述的是没人走的分支。

建议：改成「唯一调用方恒开；折叠分支保留给上游/将来」，或删掉 `open` prop 与 `.cutGrow`/`.cutEnd` 的折叠样式（本轮不建议删，保持与上游可合并）。

- R1 open: 局部注释问题，可 defer。
- R2 deferred: 注释描述的是没人走的折叠分支，属局部质量、不影响行为；删 `open` prop 会碰上游合并，另开任务。注：Fix record 里 R1-4 的 defer 理由误写成提交历史（`9aaf295`+`f3a7d60`），以本条为准。

### R1-5 · minor · src/client/ui/show/ShowCutLine.tsx:109-110

Evidence: 只有 `cut.head` / `cut.tail` 两条 `cutHit` 接悬停/点击；`open` 恒真后中段一直可见但不可悬停、点击也不弹短卡（`.cutHit` 之外 `pointer-events: none`：show.module.css:40-44）。用户看到整条线却只能点两头。

影响：交互不一致，不影响正确性（箭头/端点仍可点）。不是本轮引入（`5a999af` 起实例视图就是这样），但 `99ca861` 把范围扩到模板视图。

- R1 open: 可 defer 或另开任务。
- R2 deferred: 不是本轮引入（`5a999af` 起实例视图如此）；spec 新段已把「中段可见但不可悬停/点击」记为已知代价，交互改进另开任务。

### R1-6 · minor · tests/（展示层无自动化断言）

Evidence（变异验证，改动已还原，工作区干净）：

- 把 `ShowScene.tsx:259` 的 `open` 改回 `open={lineLit(line)}`，全量测试仍只有基线失败（3/4 个，均与本行无关）；`grep` 显示没有任何 spec 导入 `ShowScene`（唯一 `ui/show` 导入是 tests/client/showLineCard.spec.ts），`tests/cdp-show.mjs` 只截图、不判 `open`。
- 把 `canvas.module.css:489` 的 `opacity` 改成 0.45，全量测试同样只有基线失败；`tests/cdp-runs.mjs:442` 只判 `linkDim` 类名是否存在，不读透明度。

结论：两处改动都没有自动化回归网，真机/人工验收是唯一防线（与 spec 新段「真机四种视图」的教训一致）。不是本轮新增的缺口（展示层本来就没有组件测试），记录在案。

- R1 open: 记录缺口；是否补组件测试属设计决定（超出本任务「只动文档」的范围）。
- R2 deferred: 缺口仍成立（本轮未补组件测试）；prd 只要求「全量测试 + biome + tsc」，补展示层组件测试属设计决定，另开任务。

### R1-7 · minor · pnpm-workspace.yaml / 本机环境

Evidence: 直接 `pnpm test`（`package.json` 的入口）会在跑 vitest 前失败：`ERR_PNPM_IGNORED_BUILDS`（esbuild@0.19.3 的 build script 未批准），并且 pnpm 会往 `pnpm-workspace.yaml` 写一行占位 `allowBuilds: esbuild: set this to true or false`，把工作区弄脏（本轮已 `git checkout` 还原）。用 `pnpm --config.verify-deps-before-run=false test` 可正常跑（本轮门禁用这条）。

影响：照抄 `pnpm test` 会拿到 exit 1 + 脏工作区；与 5 个提交无关，是 pnpm 11.21 的依赖审批行为。

- R1 open: 建议另开小任务（给 esbuild 一个 `onlyBuiltDependencies` / `allowBuilds: true`，或在文档里写清跑法）。
- R2 deferred: 本轮门禁仍用 `--config.verify-deps-before-run=false` 绕开（tsc/biome 也一样）；属本机 pnpm 11.21 依赖审批，另开小任务。

## 提交结论（`ce85681..HEAD`，5 个）

| 提交 | 结论 | 证据 |
|---|---|---|
| `9aaf295` linkDim 0.22→0.45 | **净效果零** | `git diff ce85681..HEAD -- src/client/ui/canvas/canvas.module.css` 为空；终值 0.22（canvas.module.css:489） |
| `f3a7d60` 回滚 0.22 | **净效果零**（正确回滚） | 同上，与 `ce85681` 时逐字节一致 |
| `5a999af` `open={lineLit(line) \|\| run !== undefined}` | **被覆盖** | `99ca861` 同一处改成恒真；终态无 `run !== undefined` 残留（ShowScene.tsx 只剩短卡处另一处 `open`） |
| `99ca861` `open` 恒真 | **正确** | 只有恒真、注释与实现一致（悬停仍经 `lineLit`→`lineActive` 加粗/光晕；`run` 仍在别处使用，无未用变量）；tsc/biome 绿。另见 R1-4/R1-5 |
| `e2cd90a0`（SpecRune）桥规范新段 | **正确，措辞两处需修** | 与代码一致（`open` 恒真）、与已有段落不重复（spec 内无「回环/折叠」他处）；R1-2、R1-3 |

## 教训入 spec 的判断（dispatch 第 4 项）

- **缓存 TTL 分层 + 测试 `keepCache`**：spec 里没有（`grep keepCache` 0 命中）。代码事实：`ENSURE_CACHE_MS = 3_000`（src/host/specruneTask.ts:43）用于 ensure；`LOG_CACHE_TTL_MS = 300_000`（src/host/workflowSteps.ts:339）是打开图的默认，注释明写「ensure 传 3 秒，打开图用默认 5 分钟」（同文件 305）。`keepCache` 陷阱真实存在（tests/host/specruneTask.spec.ts:76-82、771）。**值得写、不重复**；写的时候要和紧邻的「投影缓存（落盘）」bullet 分清：3 秒/5 分钟是**内存会话日志缓存**，落盘投影本身没有 TTL。
- **真机四种视图模式（模板/实例 × 编辑/展示）**：spec 里没有逐字对应；`core/ui-guidelines.md:13`、`guides/testing-guidelines.md:107` 的「测试绿真机坏」讲的是 TUI/平台，不是视图模式，**不算重复、值得写**。放 `#consumer` 段合适（这是消费者的展示行为）。
- Promote: 缓存 TTL 分层（ensure 3s / 打开图 5min）+ TTL 测试需 keepCache → .specrune/spec/plugins/workflow-lite-bridge.md#consumer
- Promote: 真机验收覆盖四种视图模式（模板/实例 × 编辑/展示） → .specrune/spec/plugins/workflow-lite-bridge.md#consumer

## Rounds

### Round 1 — 2026-12-04

Diff: fork `ce85681..HEAD`（HEAD `99ca861`，工作区干净）+ SpecRune `e2cd90a0`
Reviewer: specrune-check（recent-check-1）
Candidate: red
New: R1-1, R1-2, R1-3, R1-4, R1-5, R1-6, R1-7
Verified: none（首轮）

Notes:

- 门禁：`pnpm --config.verify-deps-before-run=false test` → 2143 用例，3–4 失败（基线 watchKit 1 + listView 2，外加 R1-1 的间歇失败）；`biome check src/ tests/` → 1089 文件 0 问题；`tsc --noEmit` → 0 错；SpecRune `git status --porcelain core/` 空。
- 变异：`open`→`lineLit(line)`、`linkDim`→0.45 各跑一次全量，均未被任何测试发现（R1-6）；两次改动都已还原，`git status --porcelain` 空、HEAD 未变。
- `ShowCutLine` 遮罩核对：mask = head + tail + 两半 grow（showCuts.ts:138-149，两半带 OVERLAP、合起来是整条 mid），`data-opened="true"` 时 dashoffset=0 → 中段整条露出，无空遮罩/断口；`cutEnd` 端点圆点被 `opacity: 0` 收起（show.module.css:111-113）；光晕/线都是整条 path，无接头。`open` 恒真没有遮罩或光晕副作用。
- 层叠与悬停：`.lines` 在卡片之前、`pointer-events: none`，卡片不透明在其上 → 回环不挡卡片、不抢卡片悬停；恒真的唯一交互代价是线中段不可点（R1-5）。
- 本轮只写了本文件；变异改动临时落盘后已还原（不是代码修复）。
- 建议：R1-1 是唯一 major（门禁不确定，修法机械）；R1-2/R1-3 在写 spec 时一并改；R1-4/R1-5/R1-7 可 defer，R1-6 记录缺口。

## Fix record — 主会话（R1-1 ~ R1-3）

**R1-1（major，间歇红）**：`ensure 的 TTL 覆盖新事件` 用固定次数 `flush()`，而 `ensureDerived` 末尾
`await saveProjection(...)` 写盘 + `runSerial` 排队，读太早 → 间歇红。
**修**：改用 `vi.waitFor` 等两次状态落定（第一次等 document 非空，第二次等含 `2.1`）。
连跑 3 次 36/36 绿；全量 2140/3（基线）。

**R1-2（spec 措辞）**：「按 4 列换排」→「按视口 `perRow` 换排」（`fitOf` 算，不是固定 4 列）。

**R1-3（spec 措辞）**：「可能压住中间卡片」说反了——线层在卡片之前、`pointer-events: none`、
卡片不透明，**不会压住**；真实代价是**中段可见但不可悬停/点击**（只有两头有判定区）。

**教训入 spec**（`workflow-lite-bridge.md` 的 consumer 段，新增两条）：
1. 会话日志缓存分层 TTL（`ensure` 3 秒 / 打开图 5 分钟）**且投影文件没有 TTL**；测试锁 TTL 要
   保留缓存（`fire(..., { keepCache: true })`）并推进时钟，否则任何 TTL 都会重读、变异全绿。
2. 验收要在**用户实际视图模式**里做（模板编辑/展示、实例编辑/展示四套渲染路径）——本项目多次
   「单测绿、真机坏」。

**deferred**：R1-4（`9aaf295`+`f3a7d60` 一改一回滚，历史保留）、R1-5（回环中段不可悬停，原版
`cutHit` 只有两头）、R1-6（CSS 透明度无测试）、R1-7（`pnpm test` 的 `ERR_PNPM_IGNORED_BUILDS`
陷阱，用 `--config.verify-deps-before-run=false` 规避）。

### Round 2 — 2026-12-04

Diff: fork `99ca861..d310f8e`（HEAD `d310f8e`，工作区干净）+ SpecRune `e2cd90a0..799e8161`
Reviewer: specrune-check（recent-check-2）
Candidate: green
New: none
Verified: R1-1, R1-2, R1-3
Deferred（本轮确认理由）: R1-4, R1-5, R1-6, R1-7

Notes:

- **R1-1 已真修好**：`tests/host/specruneTask.spec.ts` 的两段等待都换成 `vi.waitFor`（第一次等
  document 非空，第二次等含 `2.1`），保留 `keepCache: true`。独立复跑单文件 5 次：5/5 绿
  （每次 36/36，exit 0）。变异：去掉 `ensureDerived` 里投影命中判断那处
  `readSessionCursor(..., ENSURE_CACHE_MS)`（src/host/specruneTask.ts:197）→ 目标用例红
  （`expected [ '1.0', '1.1' ] to include '2.1'`，1067ms，waitFor 超时）；`git checkout` 恢复后
  sha256 与变异前一致（src `b9e07e95…`、tests `2184efc9…`），`git status --porcelain` 空。
  Round 1 的「7 跑 3 红」不再复现。
- **spec 更新（799e8161）核对**：R1-2 已改为「按视口 `perRow` 换排」（`showLayout` 的
  `fitOf`/`rows` 按视口算）；R1-3 已改为「层叠上不会压住卡片（线层在卡片之前、`pointer-events: none`）；
  代价是中段可见但不可悬停/点击」。新增两条教训：① 内存会话日志缓存分层 TTL（`ensure` 3 秒 /
  `LOG_CACHE_TTL_MS` 5 分钟，src/host/specruneTask.ts:43、src/host/workflowSteps.ts:339）且投影
  文件无 TTL（src/host/projections.ts 只有 `savedAt`、读时不判过期）；测试要 `keepCache`
  （tests/host/specruneTask.spec.ts:76-82）。② 真机验收覆盖模板/实例 × 编辑/展示四套渲染路径
  （代码有模板视图/实例视图、展示模式/编辑）。全文 grep「TTL/缓存/真机」：与 #cache-and-keys 的
  `sessionId→repoRoot` 缓存、下方「投影缓存」bullet 各讲一层，无重复、无矛盾。
- **回归**：全量 2143 用例连跑 3 次——RUN1 3 失败（watchKit 1 + listView 2，基线）、RUN3 同基线；
  RUN2 7 失败，多出的 4 条是 `tests/package.spec.ts` 的打包守卫（检查未跟踪的 `lib/types` 构建
  产物），失败时刻与 `lib/types` 重建（时间戳 13:55）重合，非本次 diff 引入，RUN1/RUN3 均绿。
  `biome check src/ tests/` → 1089 文件 0 问题；`tsc --noEmit` → 0 错（两条也要加
  `--config.verify-deps-before-run=false`，见 R1-7）；SpecRune `git status --porcelain core/` 空。
- **剩余 finding 终态**：R1-4~R1-7 的 deferred 均合理（R1-4 理由按上文更正；R1-5 已有 spec
  记录；R1-6 补组件测试属设计决定；R1-7 环境问题另开任务）。无新 blocker/major。
- 本轮只写了本文件；变异改动临时落盘后已还原（不是代码修复），最终 `git status` 空、HEAD 未变。
- R1-7 再次复现：本轮跑 pnpm 时它又往 `pnpm-workspace.yaml` 写了 `allowBuilds: esbuild: set this to true or false` 占位行，已 `git checkout` 还原（工作区干净）。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-04）。

- R1-1 verified：`vi.waitFor` 修好间歇红（5/5 绿），变异（去掉 `readSessionCursor` 的
  `ENSURE_CACHE_MS`）→ 目标用例红，恢复后 sha256 一致。
- spec 更新（`799e8161`）核对通过：两条教训与代码一致、无重复；R1-2/R1-3 措辞已修正。
- 回归：全量 2143 用例 3 次（RUN1/RUN3 = 基线 3 条；RUN2 多出 4 条 `package.spec.ts` 打包守卫，
  与 `lib/types` 重建时间戳重合，非本次 diff 引入，记为已知 flaky）；biome 0、tsc 0、`core/` 空。
- R1-4~R1-7 deferred 合理。

**范围结论**：`ce85681..HEAD` 五个提交——`9aaf295`+`f3a7d60` 净效果零（历史保留）、`5a999af` 被
`99ca861` 覆盖、`99ca861` 正确（`open` 恒真，无副作用）、`e2cd90a0` 正确（措辞已修）。
