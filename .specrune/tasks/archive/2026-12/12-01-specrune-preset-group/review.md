# Review ledger

## Findings

### R1-1 · major · workflow-lite:src/client/ui/editor/Library.tsx:305,312,329,336
Evidence: 本次新增的步骤库分组渲染（「常用步骤」只渲染 `common`、「SpecRune 步骤」渲染 `specrune`、两节计数）没有任何自动化测试。`tests/client/library.spec.ts` 只 import `src/client/model/library.ts`，不 import `src/client/ui/editor/Library.tsx`；vitest 配置 `include: ['tests/**/*.spec.{ts,tsx}']`，仓库内没有 `.spec.tsx` 组件测试；`tests/cdp-ui.mjs` 不在 `pnpm test` 门禁内，且只覆盖 builtin 折叠、`wl-lib-preset-scan` 拖拽与 `wl-lib-preset-review` 点击，不检查 specrune 节或两节计数。
实测变异：把 `common.map` 改回 `PRESETS.map`、`count={common.length}` 改回 `PRESETS.length`（并补 `PRESETS` import），`tsc --noEmit` 仍通过，`pnpm test` 仍只有基线 3 个失败（2 failed files / 141 passed；3 failed / 1957 passed），**没有新增红**。恢复后 7 个文件 sha256 与变异前完全一致。
影响：验收 1（SpecRune 步骤节 14 项、可折叠、计数正确）与验收 4（「常用步骤」只含 5 个通用预设）的 UI 行为无回归保护；implement.md 第 6 步「步骤库渲染测试」未落实。数据层 `PRESET_GROUPS`/`presetsOf` 已有测试，但覆盖不到该渲染行为。
- R1 open: 需补一条能捕获「常用步骤渲染全部 PRESETS」的测试（组件渲染测试，或在 `tests/cdp-ui.mjs` 增加 specrune 节/计数断言并纳入验收脚本），或由用户明确接受 UI 仅靠人工验收。

### R1-2 · minor · workflow-lite:src/client/model/library.ts:179-183
Evidence: `presetsOf` 的 `filter((preset): preset is StepPreset => preset !== undefined)` 是 design.md「找不到跳过（防御）」明确要求的分支，但没有测试覆盖。`tests/client/library.spec.ts:164-171` 只验证当前所有组 id 都存在，没有构造缺失 id 的输入。`check.jsonl` 列出的 `quality-guidelines.md` 要求「新函数必须有单测」。
- R1 open: 建议为「组里引用不存在的 id 时跳过」补一条单测（可导出可注入的组映射，或直接构造含缺失 id 的 `PRESET_GROUPS` 视图）；不阻塞本轮 green 条件之外的功能验收。

### R1-3 · minor · workflow-lite:site/src/content/docs/editing/steps.md:18（英文版 site/src/content/docs/en/editing/steps.md:18）
Evidence: 中英文文档都写「步骤库有三组：常用步骤、基础、我的步骤」，本次实现是四组（基础、常用步骤、SpecRune 步骤、我的步骤）；两页的截图 `assets/shots/library.webp` / `assets/shots/en/library.webp` 也未包含新节。用户可见文档已与实现不一致。任务交付物未列文档，故不阻塞功能验收。
- R1 open: 建议同批或后续更新文档文字与截图；若主会话判定不在本任务范围，可记录 defer。

### R1-4 · nit · workflow-lite:src/client/ui/editor/StepPanel.tsx:4,57
Evidence: 注释仍用「常用步骤」指代所有内置步骤（「**常用步骤**是内置的」「常用步骤（只读）」），但现在内置步骤分成「常用步骤」与「SpecRune 步骤」两组，`PresetView` 同时服务两组。注释会误导后续维护者。行为无影响。
- R1 open: 建议把注释改成「内置步骤」。

## Rounds

### Round 1 — 2026-12-01
Diff: workflow-lite `feat/specrune-derived-graph` 工作区 vs HEAD，7 个文件（appearance/library/i18n/Library.tsx/deriveGraph/2 个测试）；SpecRune 仓库 `core/` 干净。
Reviewer: specrune-check（preset-group-check-1）
Candidate: red
New: R1-1, R1-2, R1-3, R1-4
Verified: none

核查范围：
- 通读 `prd.md`、`design.md`、`implement.md`、`check.jsonl`、`implement.jsonl`；按 `check.jsonl` 读 `.specrune/spec/guides/quality-guidelines.md`，按 `implement.jsonl` 读 `.specrune/spec/plugins/workflow-lite-bridge.md`、`.specrune/spec/plugins/dsh-plugin-conventions.md`。
- 通读 7 个改动文件的完整 diff，以及 `src/client/model/library.ts`、`src/client/ui/editor/Library.tsx`、`src/host/deriveGraph.ts`、`src/shared/appearance.ts`、`src/client/i18n/library.ts` 的相关上下文与两个测试全文；grep 全仓引用 `PRESETS`/`PRESET_GROUPS`/`presetsOf`/`侦察`/`scan`/`wl-lib-preset`。

命令结果：
- `pnpm --config.verify-deps-before-run=false test`：2 failed files / 141 passed；3 failed tests / 1957 passed（1960）。失败为基线：`tests/host/watchKit.spec.ts` 1 个、`tests/client/listView.spec.ts` 2 个；无新增失败。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：exit 0，Checked 1073 files，No fixes applied。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：exit 0。
- `git -C /Users/Dae/Downloads/codes/SpecRune status --porcelain core/`：空，exit 0。
- workflow-lite `git status --porcelain`：仅 7 个预期 modified，无 untracked。

变异验证（恢复后 7 个文件 sha256 与变异前逐字一致，`diff` 输出 SHA256 IDENTICAL）：
1. 删除 `explore` 预设（`src/client/model/library.ts`）→ `tests/client/library.spec.ts` 6 failed / 17 passed（红）。恢复后 sha256 `79b9c4b5…` 一致。
2. `deriveGraph.ts` 的 1.1 改回 `{ preset: 'scan', label: '侦察', … }` → `tests/host/deriveGraph.spec.ts` 2 failed / 19 passed（红）。恢复后 sha256 `d57083d0…` 一致。
3. `SPECRUNE_STARTER_STEPS` 的 1.1 改回 `scan` → `tests/client/library.spec.ts` 1 failed / 22 passed（红）。恢复后 sha256 `79b9c4b5…` 一致。
4. `Library.tsx` 的「常用步骤」渲染改回 `PRESETS.map` + `count={PRESETS.length}` → `pnpm test` 仍只有基线 3 个失败（2 failed files / 141 passed；3 failed / 1957 passed），**无新增红**；`tsc --noEmit` 仍通过。恢复后 sha256 全部一致。对应 R1-1。

验收逐条：
1. 「SpecRune 步骤」分组 14 项、可折叠、计数正确：`PRESET_GROUPS.specrune` 14 项、`SectionHead count={specrune.length}`、`toggle('specrune')` + `Presence` 实现正确；i18n 标签与 PRD 列表逐项一致。人工核查通过；**渲染层无自动化测试**（R1-1）。
2. 1.1 显示「需求探索」（explore），派生图与示例一致：`SPECRUNE_STEP_PRESETS['1.1']` 为 explore/需求探索/checklist/blue；`SPECRUNE_STARTER_STEPS` 1.1 为 explore，`presetData` 生成 label 需求探索；两处测试分别锁定。通过。
3. SpecRune 示例 14 步全部来自 SpecRune 组、无「侦察」：`SPECRUNE_STARTER_STEPS` 的 14 个 preset 与 `PRESET_GROUPS.specrune` 完全一致（顺序也一致）；测试断言节点 label 与预设数据一致、1.1 为需求探索、无侦察。通过。
4. 「常用步骤」仍含原 5 个通用预设（含 scan），默认示例行为不变：`PRESET_GROUPS.common` 为 scan/implement/review/fix/report；`starterGraph` 仍用 scan 主线，位置/边测试通过。通过（渲染层无测试，见 R1-1）。
5. 既有 + 新增测试通过（基线失败除外）：3 个失败全部为给定基线，无新增；biome/tsc 通过。通过。

未验证项：
- 未运行浏览器端 e2e（`tests/cdp-ui.mjs` 等）：需要 Chrome/CDP 环境，且不在 `pnpm test` 门禁；因此步骤库实际渲染、折叠、计数没有端到端证据（与 R1-1 相关）。
- 未在 SpecRune 仓库运行 Go 测试或 `task pr`：本次改动只在 workflow-lite fork，SpecRune `core/` 无改动。
- 未验证 `lib/` 构建产物：`lib/` 被 `.gitignore` 忽略，不属于提交内容。
- 未构建 `site/` 文档，未验证文档页面的实际渲染（R1-3）。

Notes：功能实现、映射同步、分组数据与既有行为均正确；阻塞 green 的只有 R1-1（新增 UI 渲染逻辑无测试，任务要求的第三个变异未变红）。R1-1 需主会话安排修复或由用户明确接受；本代理不记录最终 Verdict。

## Fix record

### Round 1 修复 — 2026-12-01（实施代理 preset-group-impl）

#### R1-1 · major · 步骤库分组渲染无自动化测试 — 已修复

- 修复方式：`src/client/model/library.ts` 新增 `LibrarySection` 与 `librarySections(presets, groups)`，返回 `[{ id, titleKey, items, count }]`（顺序 common → specrune，`count` 即 `items.length`）；`src/client/ui/editor/Library.tsx` 的两节改为遍历 `librarySections()` 渲染，标题、项与计数全部取自同一份输出，不再直接 `PRESETS.map` / `PRESETS.length`。
- 测试：`tests/client/library.spec.ts` 新增「librarySections：常用 5 项、SpecRune 14 项，标题与计数同源（渲染按它取）」：断言节顺序 `['common','specrune']`、titleKey `['lib.builtin','lib.specrune']`、count `[5,14]`、items 与 `PRESET_GROUPS` 逐项一致、`count === items.length`。
- 变异验证：把 `librarySections` 的 common 改为 `[...presets]`（即全部 15 个 PRESETS）→ `tests/client/library.spec.ts` **2 failed / 23 passed（红）**；恢复后 `sha256sum -c` OK，25 passed。

#### R1-2 · minor · `presetsOf` 防御分支无测试 — 已修复

- `presetsOf(group, presets = PRESETS, groups = PRESET_GROUPS)` 与 `librarySections(presets = PRESETS, groups = PRESET_GROUPS)` 改为可注入。
- 新增测试「组里引用了不存在的 id 时跳过（防御分支）」：`common: ['scan','missing','implement']` → items `['scan','implement']`、count 2；`specrune: []` → items `[]`、count 0。

#### R1-3 · minor · site 文档仍写三组 — 已修复（截图 defer）

- `site/src/content/docs/editing/steps.md` 与 `site/src/content/docs/en/editing/steps.md`：图注与正文改为四组（基础 / 常用步骤 / SpecRune 步骤 / 我的步骤），并列出 SpecRune 步骤 14 项。
- 截图 `assets/shots/library.webp` / `assets/shots/en/library.webp` 未更新：需浏览器运行 `tests/docs-shots.mjs` 重新生成，属二进制产物且不在本任务交付物，记录 defer。

#### R1-4 · nit · StepPanel.tsx 注释 — 已修复

- 文件头「**常用步骤**是内置的」→「**内置步骤**（常用步骤 + SpecRune 步骤）是只读的」；分节注释「常用步骤（只读）」→「内置步骤（只读）」。

#### 验证结果

- `pnpm --config.verify-deps-before-run=false test`：2 failed files / 141 passed（143）；3 failed / 1959 passed（1962）。3 个失败仍为基线（`tests/host/watchKit.spec.ts` 1 个、`tests/client/listView.spec.ts` 2 个），无新增失败；通过数较修复前 +2（新增两条测试）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：exit 0，Checked 1073 files，No fixes applied。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：exit 0。
- 目标测试：`tests/client/library.spec.ts` + `tests/host/deriveGraph.spec.ts` 共 46 passed。
- 未 commit / push；`prd.md` 未改；review.md 仅追加本段。


### Round 2 — 2026-12-01

Diff: workflow-lite `feat/specrune-derived-graph` 工作区 vs HEAD，10 个文件（8 个源码/文档 + 2 个测试）；SpecRune 仓库 `core/` 干净。
Reviewer: specrune-check（preset-group-check-2）
Candidate: red
New: R2-1, R2-2
Verified: R1-2, R1-4
Still open: R1-1（部分修复）
Deferred: R1-3（截图部分）、R2-1、R2-2

核查范围：
- 重读 `prd.md`、`design.md`、`implement.md`、`check.jsonl`、`implement.jsonl`，以及 `check.jsonl` 列的 `.specrune/spec/guides/quality-guidelines.md`、`.specrune/spec/plugins/workflow-lite-bridge.md`、`.specrune/spec/plugins/dsh-plugin-conventions.md`。
- 通读 10 个文件的完整 diff 与 `src/client/model/library.ts`、`src/client/ui/editor/Library.tsx`、`src/host/deriveGraph.ts`、`src/shared/appearance.ts`、`src/client/i18n/library.ts`、`src/client/ui/editor/StepPanel.tsx` 的相关全文；grep 全仓 `PRESETS`/`PRESET_GROUPS`/`presetsOf`/`librarySections`/`侦察`/`wl-lib-`/`lib.specrune`。
- 逐条复核 R1-1~R1-4 的 fix record 与当前代码/测试是否一致，不采信自我报告。

命令结果：
- `pnpm --config.verify-deps-before-run=false test`：2 failed files / 141 passed（143）；3 failed / 1959 passed（1962）。失败全部为基线：`tests/host/watchKit.spec.ts` 1 个、`tests/client/listView.spec.ts` 2 个；无新增失败。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：exit 0，Checked 1073 files，No fixes applied。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：exit 0。
- `git -C /Users/Dae/Downloads/codes/SpecRune status --porcelain core/`：空，exit 0。
- workflow-lite `git status --porcelain`：仅 10 个预期 modified，无 untracked；`git diff --check HEAD` 干净。

变异验证（变异前备份于 /tmp/review2-backup，恢复后 `shasum -c` 全部 OK；library.ts `cbccb8b2…`、Library.tsx `ee8146d9…`）：
1. R1-1 指定变异：`librarySections` 的 common 改为 `[...presets]`（全部 15 个 `PRESETS`）→ `tests/client/library.spec.ts` **2 failed / 23 passed（红）**；恢复后 sha256 一致。
2. 渲染层等价变异（R1-1 原始 evidence 的形态）：`Library.tsx` 的 common 节 items 与 count 改用 `PRESETS` / `PRESETS.length` → `tsc` 通过，`tests/client/library.spec.ts` **25 passed（全绿）**；恢复后 sha256 一致。
3. 仅计数变异：`count={section.count}` → `count={PRESETS.length}`（items 仍取 `section.items`）→ 同样 **25 passed（全绿）**；恢复后 sha256 一致。

逐条复核：
- R1-1 · major · **open（部分修复）**：数据层修复真实有效——`LibrarySection` 与 `librarySections(presets, groups)` 存在，返回 `{id,titleKey,items,count}`，顺序 common → specrune；`Library.tsx` 已遍历 `librarySections()` 渲染，不再出现 `PRESETS.map`/`PRESETS.length`；新增测试断言节顺序、titleKey、count [5,14]、items 与 `PRESET_GROUPS` 逐项一致、`count === items.length`，均通过。但 R1-1 的 open 要求是「捕获『常用步骤渲染全部 PRESETS』」的测试：数据层变异红只能证明 `librarySections` 被锁定；变异 2/3 证明渲染层与 `librarySections()` 的绑定仍无自动化保护——把 common 节改回 `PRESETS` 渲染，`tsc` 与 25 条测试全绿。原 finding 的 evidence 未完全消除。
  - 建议：在 `tests/cdp-ui.mjs` 用已有的 `wl-lib-section-specrune-count` / `wl-lib-preset-specrune-*` 断言两节计数与项数，并纳入可重复的验收脚本；或补组件渲染测试。若主会话/用户接受「数据层测试 + 薄渲染」为折中，需按 major 的 defer 规则取得用户同意后记录，不能由核查代理自行关闭。
- R1-2 · minor · **verified**：`presetsOf(group, presets, groups)` 与 `librarySections(presets, groups)` 可注入；`librarySections(PRESETS, { common: ['scan','missing','implement'], specrune: [] })` 测试通过，缺失 id 跳过、count 2/0，覆盖 filter 分支。
- R1-3 · minor · **deferred（截图部分）**：中英文 `steps.md` 已改为四组并列出 14 项，文字与实现/PRD 一致；截图 `assets/shots/library.webp` / `assets/shots/en/library.webp` 仍是旧版（二进制、需 `pnpm docs:shots` 与浏览器），未更新。
- R1-4 · nit · **verified**：`StepPanel.tsx` 文件头与分节注释已改为「内置步骤（常用步骤 + SpecRune 步骤）」。

验收逐条：
1. 「SpecRune 步骤」节 14 项、可折叠、计数正确：`PRESET_GROUPS.specrune` 14 项、`SectionHead count={section.count}`、`toggle('specrune')` + `Presence` 正确；数据层有测试，渲染层无测试（R1-1）。人工核查通过。
2. 1.1 显示「需求探索」（explore），派生图与示例一致：`SPECRUNE_STEP_PRESETS['1.1']` 为 explore/需求探索/checklist/blue；`SPECRUNE_STARTER_STEPS` 1.1 为 explore；两处测试分别锁定。通过。
3. SpecRune 示例 14 步全部来自 SpecRune 组、无「侦察」：`steps.map(presetId)` 与 `PRESET_GROUPS.specrune` 逐项一致，节点 label 无「侦察」；测试通过。
4. 「常用步骤」仍含原 5 个通用预设（含侦察）：`PRESET_GROUPS.common` 为 scan/implement/review/fix/report；`starterGraph` 仍用 scan 主线；测试通过。
5. 既有 + 新增测试通过（基线除外）：3 个失败均为给定基线，无新增；biome/tsc 通过。

新 finding：
- R2-1 · nit · workflow-lite:src/client/ui/editor/StepPanel.tsx:4
  Evidence: R1-4 修复后的注释「**内置步骤**（常用步骤 + SpecRune 步骤）是只读的：只读展示提示词与产出」重复「只读」两次，读起来别扭；行为无影响。
  - R2 deferred: 建议改为「**内置步骤**（常用步骤 + SpecRune 步骤）只读：展示提示词与产出，不能改。」不影响验收。
- R2-2 · nit · workflow-lite:src/client/model/library.ts:179-183,210-212
  Evidence: `presetsOf` / `librarySections` 的 `presets` 注入参数没有被任何测试使用（R1-2 的测试只注入 `groups`，`presets` 始终传默认值），是 R1-2 修复引入的未使用扩展点；不影响行为。
  - R2 deferred: 可删掉 `presets` 参数（测试只需 groups 注入），或补一条用自定义 presets 的测试；不阻塞。

未验证项：
- 未运行浏览器 e2e（`tests/cdp-ui.mjs`、`tests/docs-shots.mjs`）：需要测试实例（`dsh --profile workflow-lite-dev --port 3190`）、headless Chrome 与 `DSH_WEB_TOKEN`；因此步骤库实际渲染/折叠/计数与截图仍无端到端证据（R1-1、R1-3）。
- 未构建 `site/` 文档；只核对了 markdown 文字与 PRD/实现的逐项一致性。
- 未在 SpecRune 仓库跑 Go 测试或 `task pr`：本次改动只在 workflow-lite fork，`core/` 无改动。
- 未验证 `lib/` 构建产物（`.gitignore` 忽略，不属于提交内容）。

Notes：数据层实现、映射同步、分组顺序、i18n、文档文字均正确，命令门禁与基线一致。Candidate 为 red 的唯一原因是 R1-1 的 open 条件（渲染层等价变异仍绿）未满足，不是功能回归；R1-1 的最终处置（补 cdp/组件测试，或用户接受折中）由主会话决定。本代理不记录最终 Verdict，未修改任何代码/规范/任务产物，只追加本段。

## Fix record

### Round 2 修复 — 2026-12-01（实施代理 preset-group-impl）

#### R1-1 · major · 渲染层与 `librarySections()` 的绑定无自动化保护 — 已修复（方案 1：服务端渲染测试）

- 新增 `tests/client/libraryRender.spec.ts`：用 `react-dom/server` 的 `renderToStaticMarkup` 渲染 `Library`（`t={(k) => k}`、`templates=[]`、`focus=null`、空回调），node 环境断言渲染结果：
  - 两节标题 `lib.builtin` / `lib.specrune`；
  - 计数 `wl-lib-section-builtin-count` = 5、`wl-lib-section-specrune-count` = 14；
  - 「常用步骤」条目 testId 序列 = `PRESET_GROUPS.common`（5 项），「SpecRune 步骤」条目序列 = `PRESET_GROUPS.specrune`（14 项）；
  - `explore` 只出现在 SpecRune 节，且 `preset.explore.label` 出现在 HTML 中。
- 无需 mock：vitest 把 CSS 模块置空；`readCollapsed` 的 try/catch 在无 `window` 时按「全展开」处理。`Presence` 的 `useLayoutEffect` 在 SSR 会打 React 警告（stderr），不影响断言。
- **变异验证**：把 `Library.tsx` 的 common 节 items/count 改回 `PRESETS` / `PRESETS.length` → `tests/client/libraryRender.spec.ts` **3 failed（红）**：计数 5→15、common 条目 15 项、`explore` 出现在 common 节；恢复后 `sha256sum -c` OK。

#### R2-1 · nit · StepPanel 注释重复「只读」 — 顺手修复

- 「**内置步骤**（常用步骤 + SpecRune 步骤）是只读的：只读展示提示词与产出」→「**内置步骤**（常用步骤 + SpecRune 步骤）只读：展示提示词与产出」。

#### R2-2 · nit · `presets` 注入参数未被测试使用 — 顺手修复

- 删掉 `presetsOf` / `librarySections` 的 `presets` 注入参数，只保留测试实际使用的 `groups` 注入；R1-2 的缺失 id 测试改为 `librarySections({ common: [...], specrune: [] })`。

#### 验证结果（Round 2 修复后）

- `pnpm --config.verify-deps-before-run=false test`：2 failed files / 142 passed（144）；3 failed / 1962 passed（1965）。失败仍为基线（`tests/host/watchKit.spec.ts` 1 个、`tests/client/listView.spec.ts` 2 个），无新增；通过数较 Round 2 核查时 +3（新增渲染测试），测试文件 +1。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：exit 0，Checked 1074 files，No fixes applied。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：exit 0。
- 目标测试：`library.spec.ts` + `libraryRender.spec.ts` + `deriveGraph.spec.ts` 共 49 passed。
- 未 commit / push；`prd.md` 未改；review.md 仅追加本段。

### Round 3 — 2026-12-01

Diff: workflow-lite `feat/specrune-derived-graph` 工作区 vs HEAD：10 个 modified + 1 个 untracked（`tests/client/libraryRender.spec.ts`）；SpecRune 仓库 `core/` 干净。
Reviewer: specrune-check（preset-group-check-3，第 3/3 轮）
Candidate: green
New: none（R3-N 不适用）
Verified: R1-1, R1-2, R1-4, R2-1, R2-2
Deferred（维持）: R1-3（截图部分）

核查范围：
- 重读 `prd.md`、`design.md`、`implement.md`、`check.jsonl`、`implement.jsonl`，以及 `check.jsonl` 列的 `.specrune/spec/guides/quality-guidelines.md`（其指向的 `testing-guidelines.md` 通用判据「把被测的那处改坏，用例必须红在断言上」一并核对）与 `implement.jsonl` 列的 `.specrune/spec/plugins/workflow-lite-bridge.md`、`.specrune/spec/plugins/dsh-plugin-conventions.md`。
- 通读 10 个 modified 的完整 diff 与新增测试全文；重点：`tests/client/libraryRender.spec.ts` 全文、`Library.tsx` 的 `sections.map` 渲染路径、`library.ts` 的 `PRESET_GROUPS`/`presetsOf`/`librarySections`、`StepPanel.tsx` 注释、`deriveGraph.ts` 1.1 映射、`specruneStarterGraph` 14 步。
- 不采信 Round 1/2 结论与实施代理自我报告：逐条对当前代码/测试复核，关键变异自己重做。

命令结果：
- `pnpm --config.verify-deps-before-run=false test` 第 1 次：2 failed files / 142 passed（144）；3 failed / 1962 passed（1965）。失败为基线：`tests/host/watchKit.spec.ts` 1 个、`tests/client/listView.spec.ts` 2 个。
- 同命令第 2 次：完全相同（2/142；3/1962），连续两次一致。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：exit 0，Checked 1074 files，No fixes applied。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：exit 0。
- `git -C /Users/Dae/Downloads/codes/SpecRune status --porcelain core/`：空（exit 0）。
- workflow-lite `git status --porcelain`：10 个预期 modified + 1 个 untracked；`git diff --check HEAD` 干净。
- 恢复后目标测试：`libraryRender` + `library` + `deriveGraph` 3 个文件 **49 passed**。

变异验证（R1-1 指定变异，独立执行；备份于 `/tmp/r3-backup`）：
- 变异：给 `Library.tsx` 补 `PRESETS` import，common 节的 items 改为 `section.id === 'common' ? PRESETS : section.items`、count 改为 `PRESETS.length`（testId 分支不动，等价于 R1-1 evidence 的「common 节改回 `PRESETS` / `PRESETS.length`」）。
- 结果：`tsc --noEmit` 仍 **exit 0**（证明不是红在编译）；`vitest run tests/client/libraryRender.spec.ts tests/client/library.spec.ts` → **libraryRender 3 failed / 0 passed**，`library.spec.ts` 25 passed（1 failed file / 1 passed；3 failed / 25 passed）。三条都红在断言：
  - `wl-lib-section-builtin-count` 期望 5、实际 15；
  - common 条目序列 15 项 ≠ `PRESET_GROUPS.common` 5 项；
  - `commonIds` 包含 `explore`。
- 恢复：`cp` 回备份后 `sha256sum -c` 8 个文件全部 OK（`Library.tsx` 回到 `ee8146d9…`），`git diff --stat HEAD` 与变异前一致；恢复后目标测试 49 passed。
- 结论：R1-1 的原始 open 条件（渲染层改回 `PRESETS` 必须红）已满足；红来自渲染断言，不是数据层测试自证。

逐条复核：
- R1-1 · major · **verified**：`tests/client/libraryRender.spec.ts` 用 `react-dom/server` 的 `renderToStaticMarkup` 渲染 `Library`（`t` 为恒等函数、`templates=[]`、`focus=null`、空回调），断言 ① 两节标题 `lib.builtin`/`lib.specrune`；② `wl-lib-section-builtin-count`=5、`wl-lib-section-specrune-count`=14；③ common 条目序列 = `PRESET_GROUPS.common`、specrune 条目序列 = `PRESET_GROUPS.specrune`；④ `explore` 只在 specrune 节且 `preset.explore.label` 出现在 HTML。变异红、恢复绿，原 finding 的缺口已消除。
- R1-2 · minor · **verified（维持）**：`presetsOf(group, groups = PRESET_GROUPS)`、`librarySections(groups = PRESET_GROUPS)` 可注入；`library.spec.ts:197` 用 `{ common: ['scan','missing','implement'], specrune: [] }` 覆盖缺失 id 跳过（items `['scan','implement']`、count 2/0），25 条 library 测试通过。
- R1-3 · minor · **deferred（截图部分，维持）**：中英文 `steps.md` 已改为四组并列出 14 项，逐项与 `PRESET_GROUPS.specrune` 的 i18n 文案一致；两张截图仍是 11-29 的旧文件（本次 diff 未包含它们，生成于本改动之前），不含新增的 SpecRune 节，需浏览器跑 `pnpm docs:shots` 重新生成（二进制产物），维持 Round 2 的 defer 理由。
- R1-4 · nit · **verified（维持）**：`StepPanel.tsx` 头注释已是「内置步骤」。
- R2-1 · nit · **verified**：注释现为「**内置步骤**（常用步骤 + SpecRune 步骤）只读：展示提示词与产出，不能改。」，重复的「只读」已去掉。
- R2-2 · nit · **verified**：`presetsOf`/`librarySections` 只剩 `groups` 注入参数，`presets` 参数已删；全仓无 `presetsOf(x, presets)` / 双参 `librarySections` 残留，测试改为只注入 groups。

验收逐条：
1. 「SpecRune 步骤」分组 14 项、可折叠、计数正确：渲染测试断言标题、计数 14 与 14 项序列；`SectionHead` 的 `open`/`onToggle` 走 `toggle('specrune')`，`Presence show={open(id)}` 实现折叠。通过。
2. 1.1 显示「需求探索」，派生图与示例一致：`SPECRUNE_STEP_PRESETS['1.1']` = explore/需求探索/checklist/blue；`SPECRUNE_STARTER_STEPS` 1.1 = explore；`deriveGraph.spec.ts` 与 `library.spec.ts` 分别锁定。通过。
3. SpecRune 示例 14 步全部来自 SpecRune 组、无「侦察」：`SPECRUNE_STARTER_STEPS` 与 `PRESET_GROUPS.specrune` 逐项一致，测试断言 1.1 为需求探索且所有步骤 label ≠ 侦察。通过。
4. 「常用步骤」仍含原 5 个通用预设（含侦察），默认示例行为不变：`PRESET_GROUPS.common` 5 项；渲染测试计数 5 与序列一致；`starterGraph` 仍用 scan 主线。通过。
5. 既有 + 新增测试通过（基线除外）：两次全量均只有基线 3 个失败；biome/tsc 通过。通过。

新 finding：无。未发现新的 blocker/major，也没有把 R1-3 的截图部分另开 id。

未验证项：
- 未运行浏览器 e2e（`tests/cdp-ui.mjs`、`tests/docs-shots.mjs`）：需要测试实例、headless Chrome 与 `DSH_WEB_TOKEN`；折叠/展开的真实交互与截图仍未跑（R1-3 截图）。
- 未构建 `site/` 文档，只核对 markdown 文字与实现一致。
- 未在 SpecRune 仓库跑 Go 测试或 `task pr`：改动只在 workflow-lite fork，`core/` 无改动。
- 未验证 `lib/` 构建产物（`.gitignore` 忽略，不属于提交内容）。
- 观察（不构成 finding）：`libraryRender.spec.ts` 在 SSR 下会把 React 的 `useLayoutEffect` 警告打到 stderr，不影响断言；`src/client/ui/canvas/QuickAdd.tsx` 的右键加步骤菜单仍平铺 `PRESETS`，属 prd「步骤库之外的面板」Out of Scope。

Notes：第 3/3 轮；所有 finding 终态（R1-1/R1-2/R1-4/R2-1/R2-2 verified，R1-3 截图 deferred），无新 blocker/major，**Candidate: green**。本轮只临时变异并已按 sha256 逐字节恢复（`git diff` 与变异前一致），未留下任何代码/规范/任务产物改动，只追加本段。最终 Verdict 与是否 finish 由主会话记录。


## Verdict

**Round 3 — Verdict: green**（主会话确认，2026-12-01）。R1-1 已 verified（渲染测试 + 变异红）；R1-2/R1-4/R2-1/R2-2 verified，R1-3 截图 deferred；无新 blocker/major。真机渲染（步骤库四组、1.1 需求探索）待宿主重启后验证。

## 真机验证通过 — 2026-12-01 20:12

用户重启后确认：步骤库出现「SpecRune 步骤」分组（14 项，含「需求探索」），「常用步骤」仍为 5 个通用预设，1.1 显示「需求探索」而非「侦察」——验收 1/2/3/4 的真机渲染通过；R1-3 的文档截图仍 deferred（二进制产物，需 docs:shots）。
