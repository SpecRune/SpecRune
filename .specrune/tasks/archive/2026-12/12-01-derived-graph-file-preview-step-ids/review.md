# 复核记录：派生图资源预览与步骤编号

## Fix record（2026-12-01，第二轮）

首轮实施后复核发现两项验收端到端未达成；本轮补完，其余三项（资源路径、步骤编号、归档回退）已合格。

### 缺口 1 · 资源卡预览 md（验收 1）

- **现象**：`run/file` 走 `RunService`（磁盘实例），派生实例只在 `DerivedRuns` 内存 → `invalid_args：实例 id 不合法`。
- **修复**：
  - `host/rpc/run.ts` 的 `run/file`、`run/lines`、`run/image`、`run/dir` 先查 `deps.derived.sourceOf(id)`，命中则走派生读取面。
  - 新增 `host/runs/derivedFiles.ts`：把派生文档 + 实例 `cwd` 当成实例记录，**复用** `files.ts` 的
    `resolveRunFile` / `readRunFile` / `readRunDir` / `readRunImage` 与 `lines.ts` 的 `readRunLines`，
    路径规则与磁盘实例完全一致；派生实例没有历史版本，带 `version` 的请求回 `not_found`。
  - `DerivedRuns.sourceOf(id)` 提供内存里的 document 与 cwd（不建完整视图、不碰磁盘）。
- **测试**：`tests/host/graphDerived.spec.ts` 新增「派生实例的文件读取」两条：
  `run/file` 返回 markdown 正文且 `display` 为仓库根相对路径（`.specrune/tasks/12-01-demo/prd.md`）；
  `run/lines` 按行读同一份文件；读文件后 `workflows/` 下无整图副本。

### 缺口 2 · 拖动派生图节点后保存并重启保留（验收 5）

- **现象**：客户端把派生图设为 `readOnly`，`edit()` 忽略 `moveNodes`，`save()` 不发 `graph/save`。
- **修复**：
  - `client/model/editor.ts` 新增 `canLayout`（打开即可改布局）与 `canApplyEdit`
    （内容编辑要 `canEdit`；`moveNodes` 在派生图放行）。
  - `client/app/useWorkflow.ts`：`edit` 用 `canApplyEdit`；`save` 用 `canLayout`（派生图只写布局，
    host 侧 `graph/save` 只写 `layouts/<图名>.json`）；`undo` / `redo` 用 `canLayout`
    （派生图历史里只有挪节点）。
  - `readOnly` 语义保留：增删改节点、连线、改文案等内容编辑仍被静默忽略。
- **测试**：`tests/client/editor.spec.ts` 新增派生图的 `canLayout` / `canApplyEdit` 分支，
  以及 idle / broken 下布局也不可改的边界。
- **边界**：视口仍存浏览器 localStorage（`client/app/viewport.ts`，拖动、缩放是浏览状态）；
  服务端布局里的 `viewport` 在 `graph/load` 时应用，作为没有浏览器记忆时的兜底。验收要的
  「拖动节点 → 重启后位置保留」走布局文件。

### 首轮补充（已接受）

- 派生图 `settings.outputRoot` 改为 `.`（仓库根）：`run/file` 对「被步骤写的资源」会先拼产出根目录
  （`itemLocation` → `resolveItemPath`），保留 `taskRef` 会把仓库根相对路径拼成双份。
  已加 `resolveRunFile` 回读测试。

## 验证（2026-12-01）

| 仓库 | 命令 | 结果 | 基线 |
|---|---|---|---|
| workflow-lite | `pnpm --config.verify-deps-before-run=false test` | 1993 tests：1990 pass / 3 fail | 1984：1981 / 3；失败项完全相同（watchKit 1 + listView 2） |
| workflow-lite | `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 0 | 0 |
| workflow-lite | `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 0 | 0 |
| SpecRune | `node --test plugins/dsh/test/` | 144 tests：143 pass / 1 fail | 142：141 / 1；失败同为 `locate.js` 的 `/private` vs `/var` |

新增测试：workflow-lite +4（`run/file`、`run/lines`、`canApplyEdit` 派生分支、idle/broken 边界）。

## 未改动

- `prd.md` / `design.md` / `implement.md` 未改。
- 未 commit / push / PR。

## Findings

### R1-1 · major · workflow-lite `src/host/runs/derivedFiles.ts:117,139`
Evidence: 新增的 `readDerivedDir`（117 行）与 `readDerivedImage`（139 行）**没有任何测试**。`tests/host/graphDerived.spec.ts` 只覆盖 `run/file` 与 `run/lines`（同文件 232、250 行）；`tests/host/runs.spec.ts:809` 的 `run/dir` 用例用的是磁盘实例 id，走不到派生分支。把这两个函数体改坏不会有任何用例变红（对照：去掉 `rpc/run.ts` 的 `run/file` 派生路由，两条新测试立刻红，见「变异验证」）。`check.jsonl` 指定的判据是 `.specrune/spec/guides/quality-guidelines.md`，理由写明「新函数必须有单测」。可达性：`run/image` 在派生实例里可达（FileViewer 渲染 Markdown 内嵌图走 `useRunImages` → `run/image`，`src/client/app/useRunFile.ts:263`）；`run/dir` 目前对派生图不可达（派生资源只有 `ARTIFACTS` 那 4 份 md，`src/host/deriveGraph.ts:56-61`），属防御性路由。建议补两条测试（派生文档加一个文件夹项 / 一份 md 内嵌图，断言 `run/dir`、`run/image` 正常返回）。
- R1 open: 2026-12-01，独立复核发现；未修（复核轮不改代码）。
- R2 verified: 2026-12-02，`tests/host/graphDerived.spec.ts:416`（`run/dir`）与 `:438`（`run/image`）覆盖；分别把 `readDerivedDir` / `readDerivedImage` 函数体改 `fail('not_found')` → 各 1 红；还原后 `derivedFiles.ts` sha256 `af5e6c87…` 一致。

### R1-2 · major · workflow-lite `src/host/deriveGraph.ts:267` · `src/client/ui/shell/workflowView/useCanvasDisplay.ts:90` · `src/host/runs/runReader.ts:285`
Evidence: Goal 第一句是「派生图的资源卡能预览 Markdown 内容（当前点击无内容）」；验收 1 的括号把它收窄成「`run/file` 成功返回文本」，那一半已成立（见验收逐条）。但**默认视图里点击资源卡仍然没有内容**：① 派生图从工作流中心打开走模板视图（`onOpenWorkflow` → `openTemplate`，`src/client/ui/shell/WorkflowView.tsx:729`），不会自动打开派生实例（`DerivedRuns.view` 恒 `current: false`，`src/host/runs/derived.ts:146`）；② 派生资源节点只写 `label/description/items`，没有 `view`（`src/host/deriveGraph.ts:267`），而 `displayOf` 要求 `data.view !== undefined`（`src/shared/display.ts:145`）、`buildNodes` 据此才给展示卡（`src/client/ui/canvas/flow/buildNodes.ts:249`）→ 派生资源卡不是展示卡，没有「打开」入口；③ 模板视图打开资源项要 `useCanvasDisplay.open`，它要求 `run/latest` 已经给过这一项（`src/client/ui/shell/workflowView/useCanvasDisplay.ts:90-101`），而 `run/latest` 只扫磁盘实例（`src/host/runs/runReader.ts:285-290`），派生实例不进 `instances.json` → 永远 `null`。现在修好的 `run/file` 派生路由只有**运行实例视图**右栏能走到（`RunResourceDetail` → `FileViewer`），模板视图没有入口。建议：给 `run/latest` 加派生分支并给派生资源节点一个默认 `view`（两处都不大），或让派生图默认打开实例视图；否则应把验收 1 明确限定在运行视图，另开任务补默认视图。
- R1 open: 2026-12-01，独立复核发现；未修（复核轮不改代码）。
- R2 verified: 2026-12-02，链路测试 `graphDerived.spec.ts:378`（`graph/load` → `displayTargets` → `run/latest` → `run/file`）成立；去掉资源 `view` → 2 红；删整个 `run/latest` 派生处理 → 3 红；只删现场建实例分支 → 1 红；还原后 `deriveGraph.ts` sha256 `fcc0f493…`、`run.ts` sha256 `088c0a8b…` 一致。只删 `sourceOfWorkflow` 分支不红（现场建分支兜底，见 Round 2 变异 4a），属性能退化而非功能错误，不据此重开。

### R1-3 · minor · `.specrune/spec/plugins/workflow-lite-bridge.md:40,49`
Evidence: 规范写「路径推导只做最小一档」并逐条列了规则（40-42 行），stale 表写「指针指向的目录不存在 → `stale: true`」（49 行）。实现新增了归档回退（`plugins/dsh/specrune_task.js:98,167`）：指针指向已归档任务时 `stale: false`、`taskDir` 指向 `tasks/archive/<YYYY-MM>/<task>`。这两处描述已不完整/不准确，规范的「验证」清单（101-111 行）也没列归档回退测试。不阻塞本任务（prd 需求 5 明确要这个行为），但下一位读者会按规范以为归档回退不存在。建议收尾时用 `specrune-update-spec` 补「目录不在时回退归档区」一段、stale 表加一行、验证清单加一条。
- R1 open: 2026-12-01，独立复核发现；规范修改归主会话（check 代理不改 spec）。
- R2 deferred: 2026-12-02，minor，复核轮不改 spec；defer 理由成立（规范修改归主会话 / `specrune-update-spec` 收尾）。待补：`workflow-lite-bridge.md` 的「路径推导只做最小一档」加归档回退一段、`stale` 表加「目录不存在但归档区有同名目录 → `stale: false`」、验证清单加归档回退用例。不阻塞本任务（prd 需求 5 明确要归档回退）。

## Rounds

### Round 1 — 2026-12-01

Diff: 工作区 vs HEAD。SpecRune：`plugins/dsh/specrune_task.js`、`plugins/dsh/test/specrune-task.test.mjs`。workflow-lite（`feat/specrune-derived-graph`，基于 `ba8e715`）：15 个修改文件 + 新增 `src/host/runs/derivedFiles.ts`、`src/host/store/layouts.ts`（与派发单一致，逐文件 `git diff` 看过全量）。
Reviewer: specrune-check（derived-fix-check-1，独立复核；未采用实施代理自述）。
Candidate: red
Verdict: 不记录（主会话裁定）。
New: R1-1, R1-2, R1-3
Verified: 无（此前没有 ledger；本文件上半部分是实施代理的 fix record，不是复核记录）

#### 核查范围

- 验收 7 条逐条（prd.md 23-30 行）。
- 布局持久化：`layouts/<图名>.json` 的命名（`normalizeName` + `checkName`，与 `repoCore.resolveName` 逐字一致）、原子写（`writeFileAtomic`：临时文件 + fsync + rename）、`graph/load` 应用、重启语义、文件图路径未动。
- 派生读取面：`run/file|lines|image|dir` 的派生分支、路径解析（实例 cwd = `task.repoRoot`、资源值仓库根相对）、`version` 回 `not_found`、不落盘。
- 客户端放行：`canLayout` / `canApplyEdit` 派生分支、内容编辑仍禁用、`readOnly` 语义（`loaded` 重置历史，撤销栈里只有 `moveNodes`）。
- 归档回退：扫描范围（只认 `.specrune/tasks/` 的直接子目录）、找不到仍 stale、`taskRef` 原样、与 `followTasks` 的归档 taskDir 一致。
- 变异验证 6 处（4 处必查 + 2 处补充）。

#### 命令结果

| 仓库 | 命令 | 结果 |
|---|---|---|
| workflow-lite | `pnpm --config.verify-deps-before-run=false test`（第 1 次） | 1993 tests：4 fail / 1989 pass（比基线多 1，输出被 tail 截断，失败项身份丢失；与 SpecRune 测试并发跑） |
| workflow-lite | 同上（第 2 次） | 1993：3 fail / 1990 pass = 基线（watchKit 1 + listView 2） |
| workflow-lite | 同上（第 3 次） | 1993：3 fail / 1990 pass = 基线 |
| workflow-lite | 同上（变异全部还原后终态） | 1993：3 fail / 1990 pass = 基线 |
| workflow-lite | `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 0（1076 files，no fixes） |
| workflow-lite | `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 0 |
| SpecRune | `node --test plugins/dsh/test/` | 144：143 pass / 1 fail = 基线（`package.test.mjs` 的 `locate.js`，`/private/var` vs `/var`） |
| SpecRune | `git status --porcelain core/` | 空 |

#### 变异验证（每处都跑聚焦用例；还原后 sha256 与原文件一致）

| # | 变异 | 结果 | 还原校验 |
|---|---|---|---|
| 1 | `deriveGraph.artifactValue` 直接返回绝对路径（去掉相对路径） | `tests/host/deriveGraph.spec.ts` 2 红（资源节点路径、`.specrune/tasks/<task>` 相对路径） | `deriveGraph.ts` sha256 `daeb31b7…` 一致 |
| 2 | 步骤 `label` 去掉编号（回退 `preset.label` / `step.title`） | `deriveGraph.spec.ts` 3 红（编号 + 预设名、提示词、1.0 排序） | 同上 |
| 2b | `library.specruneStarterGraph` 的 label 去掉编号 | `tests/client/library.spec.ts` 1 红（14 步带编号） | `library.ts` 与还原前 `git diff` 逐行一致 |
| 3 | `graph/save` 派生分支改回 `blocked` | `tests/host/graphDerived.spec.ts` 3 红（写布局、load 应用、重启保留） | `rpc/graph.ts` sha256 `f8dbbf8d…` 一致 |
| 4 | 去掉 SpecRune 的归档回退 | `plugins/dsh/test/specrune-task.test.mjs` 1 红（归档回退） | `specrune_task.js` sha256 `02e71833…` 一致 |
| 5 | 去掉 `run/file` 的派生路由（补测） | `graphDerived.spec.ts` 2 红（run/file、run/lines） | `rpc/run.ts` 与还原前 `git diff` 逐行一致 |
| 6 | `canApplyEdit` 去掉 `moveNodes` 派生分支（补测） | `tests/client/editor.spec.ts` 1 红（只放行 moveNodes） | `editor.ts` sha256 `54f2ef39…` 一致 |

变异后两仓库回到核查前状态：workflow-lite 15 修改 + 2 新文件，SpecRune 2 修改 + 任务目录，`git diff --stat` 与开始时相同。

#### 验收逐条

1. **资源卡点击显示 md**：部分成立。`run/file` 对派生实例返回 markdown 正文、`display` 是仓库根相对路径（测试 + 变异 5 钉住）；但默认（模板）视图里点击没有入口，见 R1-2。
2. **步骤节点显示「1.1 需求探索」「2.1 实现」**：成立（`deriveGraph.ts:227`，测试 + 变异 2）。
3. **SpecRune 示例 14 步显示编号**：成立（`library.ts:475`，测试 + 变异 2b）。
4. **归档任务 → `currentTask` 返回归档目录、资源可预览**：前半成立（`specrune_task.js:166-172`，两条测试 + 变异 4，`taskRef` 原样）；后半代码路径成立（`followTasks` 的归档 `taskRef` → `relative(repoRoot, …)` → `run/file` 按 cwd 解析），但 workflow-lite 侧没有归档任务的专门测试（现有的是通用嵌套任务路径测试），见「未验证项」。
5. **拖动派生图节点不再保存失败 / 重启保留 / `workflows/` 无整图副本**：成立。`graph/save` 只写 `layouts/<图名>.json`（`rpc/graph.ts:151-158`），`graph/load` 应用（`rpc/graph.ts:115-117`），重启由新仓储 + 新 `DerivedRuns` 读文件验证（`graphDerived.spec.ts:354`），`workflows/` 无副本与布局文件里无 prompt/edges 有断言。移动画布：视口不进文档（`Edit` 无视口动作），平移不会触发保存；布局里的 `viewport` 是兜底。
6. **文件图保存行为不变**：成立。派生判断挪到 `normalizeDocument` 之后只影响派生图（文件图两条路径都会先过 `normalizeDocument`），`graphDerived.spec.ts:395` 的「文件图照常保存、删除」+ 全套测试通过。
7. **测试通过（基线）**：成立，3 个基线失败（watchKit 1 + listView 2），与实施代理自述一致；第 1 次多出的 1 个失败未能复现（见上表）。

#### 未验证项

- 真机 / 浏览器端到端没跑（没起 GUI、没构建客户端包）：验收 1 的模板视图结论来自代码路径（R1-2），验收 5 的「拖动后重启位置保留」来自 host 测试 + 客户端代码（`canApplyEdit`/`canLayout`），未在真机拖一次。
- 归档任务在 workflow-lite 侧的资源预览没有专门测试，只有通用嵌套路径测试 + 代码推导。
- `implement.md` 第 26 行提到的「SpecRune 仓库改动需同步到 `~/.dsh/specrune`」未做（真机验证前置，不属本次核查）。

#### Promote 候选（留给 finish-work，复核轮不写 spec）

- `Promote: 派生图的布局（节点位置 / 视口）是算不回来的用户数据，存 <dataDir>/layouts/<图名>.json；图内容仍不落盘 → .specrune/spec/plugins/dsh-plugin-conventions.md#derived-not-persisted`（作为该节「实例」的一条补充；规则跨任务、长期有效、可验证）。

## Fix record（2026-12-02，Round 1 复核修复）

### R1-1 · `readDerivedDir` / `readDerivedImage` 补测（已修）

- `tests/host/graphDerived.spec.ts` 新增：
  - `run/dir 列派生实例资源里的文件夹`：派生文档放一个 `folder` 项，`run/dir` 返回里面的 `a.md`。
  - `run/image 读派生实例里的图片（文件自己与 md 内嵌），非图拒绝`：`.png` 返回 `image/png` + base64；
    Markdown 里 `src` 相对路径可读；`.txt` 返回 `invalid_args`。
- 顺带补 `run/stat`（展示卡问「在不在」）：派生实例直接 stat，`versions` / `revision` 恒 0；
  断言并入 `run/file` 用例。
- 变异验证：把 `readDerivedDir` / `readDerivedImage` 函数体改成 `fail('not_found')` → 上述两条红；
  `readDerivedStat` 改成空 `stats` → `run/file` 用例红。还原后 sha256 与原文件一致。

### R1-2 · 默认（模板）视图的资源预览（已修）

- **`run/latest` 派生分支**：
  - 已有派生实例 → `readDerivedLatest` 按资源 id + 路径原文匹配，`statRunPath` 出 `{ instance, item, size, mtime }`。
  - 实例还没建（工作流中心直接开图、没有会话跟随这个任务）→ 用 follow index 的 task 现场生成文档并
    `DerivedRuns.ensure` 一个内存实例，再走同一读取；图内容仍不落盘。
- **派生资源节点默认 `view`**：`deriveGraph.artifactNodes` 给每个产物资源加
  `{ ...defaultView('markdown', 0), height: 200 }`（整卡 38 + 200 = 238，资源列间距 256 放得下），
  `displayOf` 非 null → `buildNodes` 出展示卡；模板视图的 `displayTargets` 会问 `run/latest`，
  `LatestView` → `run/file` 派生分支读正文。
- 另路由 `run/stat`：派生实例的展示卡直接 stat，不再落到磁盘实例报 `invalid_args`。
- 测试：`run/latest` 命中派生实例；无实例时现场建、随后 `run/file` 可读；
  `deriveGraph` 断言资源节点 `view` + `displayOf`；`displayTargets` 断言派生资源进模板视图查询目标。
- 变异验证：去掉 `view` → `deriveGraph` 用例红；去掉 `run/latest` 派生分支 → `run/latest` 用例红；
  去掉「现场建实例」分支 → 新用例红。均还原。

### R1-3 · bridge 规范 drift（defer）

- 规范 `workflow-lite-bridge.md` 的「路径推导只做最小一档」与 stale 表仍按「目录不存在 → stale」写，
  归档回退未进规范。
- **本轮 defer**：规范修改归主会话 / 收尾（`specrune-update-spec`），实施轮不改 spec；收尾时补
  「目录不在时回退 `tasks/archive/<YYYY-MM>/<task>`」一段、stale 表加一行、验证清单加一条。
  不阻塞本任务（prd 需求 5 明确要归档回退）。

### 验证（2026-12-02）

| 仓库 | 命令 | 结果 | 基线 |
|---|---|---|---|
| workflow-lite | `pnpm --config.verify-deps-before-run=false test` | 2000 tests：1997 pass / 3 fail | 1984：1981 / 3；失败项完全相同（watchKit 1 + listView 2） |
| workflow-lite | `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 0 | 0 |
| workflow-lite | `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 0 | 0 |
| SpecRune | `node --test plugins/dsh/test/` | 144 tests：143 pass / 1 fail | 142：141 / 1；失败同为 `locate.js` 的 `/private` vs `/var` |

新增测试：workflow-lite +7（`run/dir`、`run/image`、`run/stat` 断言、`run/latest` 命中、无实例现场建、
模板视图链路、资源 `view` + `displayTargets`；其中 `run/stat` 并入既有用例）。

未 commit / push / PR；`prd.md` 未改。

### Round 2 — 2026-12-02

Diff: 工作区 vs HEAD。SpecRune：`plugins/dsh/specrune_task.js`、`plugins/dsh/test/specrune-task.test.mjs`；workflow-lite（`feat/specrune-derived-graph`，基于 `ba8e715`）：15 个修改文件 + 新增 `src/host/runs/derivedFiles.ts`、`src/host/store/layouts.ts`。逐文件看过全量 diff，并独立复跑 R1-1 / R1-2 的测试与变异。

Reviewer: specrune-check（derived-fix-check-2，独立复核；未采用实施代理自述与 Round 1 结论）。
Candidate: green
Verdict: 不记录（主会话裁定）。

#### 核查范围

- R1-1：`readDerivedDir` / `readDerivedImage` 的测试与变异。
- R1-2：`run/latest` 派生分支（已有实例 + 现场建）、派生资源默认 `view`、`graph/load → displayTargets → run/latest → run/file` 全链路，及三处变异。
- R1-3：defer 理由是否成立。
- 回归：验收 6 条（prd 23-30 行）+「测试通过」；布局持久化、归档回退、步骤编号、派生读取面、文件图行为。
- 新函数单测（`quality-guidelines.md` 判据）：`derivedFiles.ts`、`layouts.ts`、`artifactValue`。

#### 命令结果

| 仓库 | 命令 | 结果 | 基线 |
|---|---|---|---|
| workflow-lite | `pnpm --config.verify-deps-before-run=false test`（第 1 次） | 2000 tests：1997 pass / 3 fail | 1984：1981 / 3；失败项同为 `watchKit.spec.ts` 1 + `listView.spec.ts` 2 |
| workflow-lite | 同上（第 2 次） | 2000：1997 / 3 | 同上 |
| workflow-lite | 同上（第 3 次，列出失败项） | 2000：1997 / 3；失败项 = `watchKit` 1 + `listView` 2 | 同上 |
| workflow-lite | `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 0（1076 files，no fixes） | 0 |
| workflow-lite | `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 0 | 0 |
| workflow-lite | `vitest run tests/host/graphDerived.spec.ts tests/host/deriveGraph.spec.ts` | 63 / 63 pass | — |
| SpecRune | `node --test plugins/dsh/test/` | 144 tests：143 pass / 1 fail | 142：141 / 1；失败同为 `locate.js` 的 `/private` vs `/var` |
| SpecRune | `git status --porcelain core/` | 空 | 空 |

新增测试 7 条与 fix record 自述一致（1993 → 2000）。

#### 变异验证

每处都先跑聚焦基线（63 条全绿），变异后只跑对应用例；还原后 `sha256sum` 与变异前一致，`git status` 与核查前相同（workflow-lite 15 修改 + 2 新文件；SpecRune 2 修改 + 任务目录）。

| # | 变异 | 结果 | 还原校验 |
|---|---|---|---|
| 1 | `readDerivedDir` 函数体改 `fail('not_found')` | `run/dir` 1 红（`graphDerived.spec.ts:424`） | `derivedFiles.ts` sha256 `af5e6c87…` 一致 |
| 2 | `readDerivedImage` 函数体改 `fail('not_found')` | `run/image` 1 红（`:452`） | 同上 |
| 3 | 去掉派生资源节点的 `view` | `deriveGraph` 的 view 用例 + 模板链路 2 红 | `deriveGraph.ts` sha256 `fcc0f493…` 一致 |
| 4a | 只删 `run/latest` 的 `sourceOfWorkflow` 分支 | **不红**（7 条 run/latest 全绿；现场建实例分支兜底） | `run.ts` sha256 `088c0a8b…` 一致 |
| 4b | 删整个 `run/latest` 派生处理（已有实例 + 现场建） | 3 红（命中、现场建、模板链路） | 同上 |
| 5 | 只删「实例还没建时现场建」分支 | 无实例用例 1 红（`:353`） | 同上 |
| 6 | `readDerivedStat` 直接返回空 `stats` | `run/file` 用例 1 红（`:286` 的 stat 断言） | `derivedFiles.ts` sha256 一致 |
| 7 | SpecRune 去掉归档回退（`findArchivedTaskDir` 返回空） | 归档回退用例 1 红（`specrune-task.test.mjs`） | `specrune_task.js` sha256 `02e71833…` 一致 |

4a 说明：只删「已有实例」分支时，现场建实例分支会用同一份 `deriveDocument` 重建/复用实例，功能仍正确（多一次 `follow.index()` 扫描），所以测试不红；删整个派生处理才红。实施代理 fix record 的「去掉 `run/latest` 派生分支 → 红」只在「整个派生处理」口径下成立，记在这里避免下一轮误读。

#### 逐条复核结论

- **R1-1 verified**：`readDerivedDir` / `readDerivedImage` 都有直接测试，变异 1/2 各 1 红；`readDerivedStat` 也被 `run/file` 用例钉住（变异 6）。`readDerivedFile` / `readDerivedLines` / `readDerivedLatest` 原有测试仍在。
- **R1-2 verified**：派生资源节点默认 `view`（`deriveGraph.ts:267`；`deriveGraph.spec.ts:314` 断言 `view` + `displayOf` 非 null），`displayTargets` 包含该资源（`graphDerived.spec.ts:386`），`run/latest` 两条分支都有测试（`:322` 已有实例、`:353` 现场建），完整链路测试（`:378`）从 `graph/load` 到 `run/file` 读到正文。变异 3 / 4b / 5 分别让对应断言红。模板视图的 UI 点击（`useCanvasDisplay.open` → `LatestView`）未真机验证，但数据链路已钉住。
- **R1-3 deferred**：defer 理由成立——`workflow-lite-bridge.md` 的「路径推导只做最小一档」与 stale 表仍按「目录不存在 → stale」写，归档回退未进规范；check 代理不改 spec，归主会话 / `specrune-update-spec` 收尾。R1-3 是 minor，可 defer；不阻塞本任务（prd 需求 5 明确要归档回退）。

#### 新 finding

#### R2-1 · minor · workflow-lite `src/host/rpc/run.ts:341`
Evidence: `run/latest` 在任何图（包括**文件图**）上都先执行 `const task = (await deps.follow.index()).byName.get(workflow)`；生产装配的 `follow.index()` 会先 `repository.list()` 再扫全部工作区任务（`src/index.ts:125-128`），而模板视图的 `useLatestOutputs` 按 `LATEST_POLL_MS` 轮询（`src/client/app/useDisplayStats.ts:126`）。文件图的返回结果不变（生产下 `reserved` 让派生图名避开文件图名，`byName.get` 不会命中同名任务，仍走 `deps.runs.latest`），所以不是正确性回归；但文件图模板视图每轮多一次全工作区扫描 + 一次 `repository.list()`。建议先判 `if (!(await deps.repository.load(workflow)).exists)` 再查 follow，文件图路径一行不改。severity minor（性能/依赖面，不改行为）。
- R2 deferred: 2026-12-02，minor；不阻塞本任务，留给后续优化或主会话决定是否本轮顺手修。

#### R2-2 · minor · workflow-lite `src/host/store/layouts.ts:54,66`
Evidence: 新文件的错误分支没有测试：`readLayout` 的「坏 JSON / 坏形状 / 读不了 → null（用默认位置）」是注释写明的行为契约（`:53-63`），`saveLayout` 的名字非法 → `blocked`（`:66-88`）也没有用例；`tests/host/graphDerived.spec.ts:480-580` 只覆盖正常 save / load / 重启。`layoutOf` / `applyLayout` / 序列化有间接覆盖。按 `quality-guidelines.md`「新函数必须有单测」这是缺一个边界用例，不改变需求。
- R2 deferred: 2026-12-02，minor；建议补「坏布局文件 → graph/load 用默认位置」与「非法图名 → graph/save blocked」两条，不阻塞本任务。

#### 验收逐条

1. **资源卡点击显示 md**：成立。`run/file` 派生路由 + 模板视图数据链路（`graph/load → displayTargets → run/latest → run/file`）有测试，变异 3/4b/5 钉住；UI 点击未真机。
2. **步骤节点显示「1.1 需求探索」「2.1 实现」**：成立（`deriveGraph.ts:227`；`deriveGraph.spec.ts:225,253`）。
3. **SpecRune 示例 14 步显示编号**：成立（`library.ts:475`；`library.spec.ts:272-296`）。
4. **归档任务 → `currentTask` 返回归档目录、资源可预览**：前半成立（`specrune_task.js:165-172`，两条测试 + 变异 7）；workflow-lite 侧 `followTasks` 归档扫描有测试（`followTasks.spec.ts:76`）且资源路径按 `relative(repoRoot, taskDir)` 推导，但归档任务从 `graph/load` 到 `run/file` 没有专门端到端测试（未验证项）。
5. **拖动派生图节点不再保存失败 / 重启保留 / `workflows/` 无副本**：host 侧成立（`graph/save` 写 `layouts/<图名>.json`、`graph/load` 应用、新仓储 + 新 `DerivedRuns` 重启读回、`workflows/` 无副本与布局文件无 prompt/edges 断言；`graphDerived.spec.ts:480-580`）；客户端拖动未真机。
6. **既有测试 + 新增测试通过（基线除外）**：成立，3 个基线失败（watchKit 1 + listView 2），三次全量一致。

#### 未验证项

- 真机 / 浏览器端到端未跑：模板视图点击资源卡、拖动派生图节点后重启位置保留，均由代码路径 + host 测试推导。
- 归档任务在 workflow-lite 侧的 `graph/load → run/file` 端到端未测（只有 `followTasks` 归档扫描 + 通用相对路径测试）。
- `implement.md:26` 的「SpecRune 仓库改动需同步到 `~/.dsh/specrune`」未做（真机验证前置）。
- R2-1 的额外扫描开销未在真实多工作区 / 多任务环境量化。
- R2-2 的错误分支未测（见 finding）。

#### Promote 候选（留给 finish-work，复核轮不写 spec）

- 沿用 Round 1：`Promote: 派生图的布局（节点位置 / 视口）是算不回来的用户数据，存 <dataDir>/layouts/<图名>.json；图内容仍不落盘 → .specrune/spec/plugins/dsh-plugin-conventions.md#derived-not-persisted`。
- 新增候选：`Promote: 派生图的资源卡默认 view（模板视图的「上次执行」走 run/latest → run/file 派生读取面）→ .specrune/spec/plugins/workflow-lite-bridge.md#consumer`（跨任务、可验证；待主会话确认目标节）。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-02）。R1-1/R1-2 verified（模板视图链路、run/latest 派生分支、资源默认 view、dir/image 测试，变异验证红）；R1-3 deferred（收尾 update-spec）；R2-1/R2-2 minor deferred。真机验证（资源卡点开 md、拖动保存、重启位置保留）待宿主重启。

## 真机验证通过 — 2026-12-02 00:24

宿主重启（PID 8363，00:23:22），fork 已构建、SpecRune 插件已同步 `~/.dsh/specrune`。

1. **资源卡显示 md 内容**：派生图资源卡（任务 PRD/设计文档/实施计划/审查报告）在画布上直接渲染 Markdown 预览（Goal、资源路径、第 0 步等正文），不再是空白。
2. **步骤编号**：节点显示「1.0 创建任务」「1.1 需求探索」「1.2 调研」「1.3 配置上下文」「1.4 激活任务」「1.5 完成标准」「2.1 实现」。
3. **布局持久化**：拖动节点触发保存，生成 `~/.dsh/workflow-lite/layouts/派生图资源预览与步骤编号.json`（只含 nodes position + viewport，无节点/边/提示词）；手动改布局后切 tab 重新 `graph/load`，节点按新位置显示——load 应用与重启保留成立；`workflows/` 无整图副本；拖动无「保存失败」提示。
4. 步骤库「常用步骤 5 / SpecRune 步骤 14」正常。

未单独验证：资源卡点击打开全屏 FileViewer（卡片已直接显示内容，核心诉求达成）；归档任务的资源预览由单测覆盖。
