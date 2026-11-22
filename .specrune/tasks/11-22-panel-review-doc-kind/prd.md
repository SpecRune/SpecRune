# 面板详情补「审查」维度（review.md）

## Goal

DSH 面板（`plugins/dsh/panel`）的任务详情目前只有五维产物文档（PRD/设计/实施/记录/调研），缺「审查」（`review.md` 评审台账）。本任务把 review 作为第六维补进面板，复用现有读取/渲染/截断机制，与手机端（Agents-Anywhere SpecRuneKit）的「审查」标签口径对齐，使两端详情页呈现一致：概览/PRD/设计/实施/记录/调研/审查。

## Confirmed Facts

- 手机端已实现：`ios/Packages/SpecRuneKit` 的 `SpecRuneDocKind` 含 `case review`（label「审查」，fileName `review.md`），`SpecRuneClient.taskDetail` 的 `[.record, .research, .review]` 试读循环已含 review；`SpecRuneTasksView.availableDocs` 用 `allCases.filter{ docs[$0]!=nil }` 自动纳入，故手机端零 UI 改动即生效。
- 面板两端文档表均无 review：
  - 宿主侧 `plugins/dsh/panel/lib/index.js:218` 的 `DOC_FILES` 仅 5 项；`readTaskDocs`/`statTimes`/`readResearchFiles` 与 `/specrune/task` 路由均遍历该表，加项即自动跟进。
  - 前端 `plugins/dsh/panel/lib/client.js:41-42` 的 `DOC_ORDER`/`DOC_LABEL` 仅 5 项；标签出现条件 `docKeys = DOC_ORDER.filter(k => docs[k] || …)`（client.js:1155）以 **docs 里有没有该键** 为准；正文渲染 `docBody` 走通用 `docs[activeTab]`（client.js:1268-1272），无需改渲染分支。
- 两端标签出现逻辑同构（都以 docs 含该键为准），因此面板加项后行为与手机端一致。
- 面板运行时加载的是 `<DSH_HOME>/specrune/panel/lib/` 部署副本，仓库有 `deploy-drift.test.mjs` 三段一致守卫；本任务只改仓库源，部署由用户的安装/部署流程完成，不改部署机制。

## 备选方案

- **方案 A（采用）：最小加项，两端同构。** 宿主 `DOC_FILES` + 前端 `DOC_ORDER`/`DOC_LABEL` 各加一键，复用现有 `readTaskDocs`/`docBody`/截断提示；补源码级回归断言。
  - 优点：改动面最小（两个源文件各两处），零渲染逻辑改动，与手机端实现方式一致；不引入新读取路径，缺文件自然不显示标签。
  - 缺点：review 无 `has*` 标志，靠「试读失败即无」容错，与 record/research 同款（可接受，手机端亦然）。
- **方案 B：为 review 增加 `has*` 声明字段，按 flags 门控读取。**
  - 缺点：CLI 的 `task show --json` 不输出 `hasReview`，需改 CLI 契约，超出「面板补维度」范围；且手机端已证明试读容错足够。
- **方案 C：把 review 做成 research 那样的目录清单形态。**
  - 缺点：review.md 是单文件台账，非目录，不需要清单视图；徒增复杂度。
- **结论：选 A**，与手机端同构、最小改动、无契约破坏。

## Requirements

- R1 宿主侧 `index.js`：`DOC_FILES` 追加 `["review", "review.md"]`；`statTimes`/`readTaskDocs`/路由自动包含 review（`files.review`、`docs.review`、`times.files.review`），不改函数体。
- R2 前端 `client.js`：`DOC_ORDER` 末尾加 `"review"`；`DOC_LABEL` 加 `review: "审查"`；渲染/标签/截断复用现有逻辑，不改渲染分支。
- R3 顺序：review 置于 research 之后，两端一致（prd/design/implement/record/research/review）。
- R4 回归：`plugins/dsh/panel/test/source.test.mjs` 增加断言，钉住 `DOC_FILES` 含 `review.md` 与 `DOC_LABEL` 含「审查」，回退即红。

## 验收标准

- [x] `index.js` 的 `DOC_FILES` 含 `["review","review.md"]`，`/specrune/task` 返回体的 `files.review`/`docs.review` 在存在 review.md 时被读取。
- [x] `client.js` 的 `DOC_ORDER` 含 `"review"`、`DOC_LABEL.review === "审查"`，且 review 排在 research 之后。
- [x] 含 review.md 的任务打开详情时标签条出现「审查」，正文经 `docBody` Markdown 渲染；无 review.md 时不出现该标签（不出现空标签）。
- [x] `source.test.mjs` 新增断言通过；`task plugins:test` 中本任务相关用例全绿（deploy-drift 因本机副本漂移的既存失败不计入本任务范围）。

## 交付物

- `plugins/dsh/panel/lib/index.js`：`DOC_FILES` 加 review。
- `plugins/dsh/panel/lib/client.js`：`DOC_ORDER`/`DOC_LABEL` 加 review。
- `plugins/dsh/panel/test/source.test.mjs`：新增回归断言。

## Out of Scope

- 不改 CLI（不新增 `hasReview` 标志）。
- 不改手机端代码（已实现）。
- 不改部署机制/安装器（遵守 deploy-drift 守卫，只改源）。
- 不改契约 schema 的强制约束（可选文档性描述同步不在验收内）。

## Open Questions

- 无。
