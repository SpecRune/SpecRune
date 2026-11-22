# 面板/手机端「review 文档显示」统一实现路径调研

> 目标：把「详情页显示 review.md（评审台账）」这件事在 **DSH 面板** 与 **手机客户端（Agents-Anywhere iOS）** 两端统一成同一套口径与实现方法。
> 结论先行：手机端已按「docs 里有就显示」的自然扩展方式完成；DSH 面板只差把 `review.md` 加进两张文档表（`DOC_FILES` / `DOC_ORDER`+`DOC_LABEL`），其余（读取、渲染、标签、截断）全部复用现有机制。

## 1. 需求现状

- **手机端（Agents-Anywhere iOS）已实现**：任务 `11-16-specrune-mobile-board` 的详情页标签能力里已含「审查」=`review.md`。用户原话：「详情页做成概览/PRD/设计/实施/记录/调研/审查，把 review.md 也可以显示进去」。
- **DSH 面板（SpecRune `plugins/dsh/panel`）尚未实现**：现有文档维度是五维（PRD/设计/实施/记录/调研），缺「审查」。这就是用户说的「面板中增加 review 文档显示」被取消/未落地的功能点。
- 用户现在的要求：**调研清楚两端现状，统一实现路径与方法**（不是马上分头乱改）。

## 2. 两端现状对比

| 维度 | DSH 面板（`plugins/dsh/panel`） | 手机端（`ios/Packages/SpecRuneKit` + `Views/SpecRune`） |
| --- | --- | --- |
| 文档种类枚举 | 无枚举，两张表：宿主 `DOC_FILES`（index.js:218）、前端 `DOC_ORDER`/`DOC_LABEL`（client.js:41-42） | `SpecRuneDocKind` enum（DTO.swift:151-172），含 `.review` |
| 是否已有 review | **否**（两张表都只有 5 项） | **是**（`case review`，label「审查」，fileName `review.md`） |
| 读取口径 | `readTaskDocs(dir)` 按 `DOC_FILES` 逐个 `readFileSync`，1 MiB 字节生切，缺文件 `files[key]=false` 且不进 `docs` | `SpecRuneClient.taskDetail`：prd/design/implement 按 `has*` 门控读，**record/research/review 一律试读**（`try?`，缺失即 nil 容错） |
| 标签出现条件 | `docKeys = DOC_ORDER.filter(k => docs[k] || …)`（client.js:1155）——**以 docs 里有没有为准** | `availableDocs = SpecRuneDocKind.allCases.filter { detail.docs[$0] != nil }`（SpecRuneTasksView.swift:484-486）——**以 docs 里有没有为准** |
| 渲染 | `docBody` 走通用 `docs[activeTab].content` → `MarkdownText`（client.js:1268-1272） | `docBody(kind)` 走 `detail.docs[kind]` → `ChatMarkdownView` Markdown 渲染 |
| 截断 | 超 1 MiB 显示「已截断：原始 N 字节…」 | DTO 带 `truncated`，UI 同款提示 |
| 归档任务路径 | 宿主侧 `dir` 已由 CLI 解析（index.js 收到的是已定位目录），无需额外处理 | 有 `relativeTaskDirectory` 处理 `archive/<月>/<dir>`（M1 修过） |

**关键一致性**：两端的标签出现逻辑本质相同——「任务详情里 docs 字典有没有该键」。手机端之所以「只加枚举就生效」，是因为 `allCases` 自动纳入 `.review`、读取循环已含 `.review`。DSH 面板同理：**只要宿主把 `review.md` 读进 `docs.review`，前端 `docKeys` 自动会带上它**，无需改前端渲染分支。

## 3. 统一实现路径（最小改动，两端同构）

统一的「加一维文档」方法 = **① 枚举/表加项 + ② 读取循环加项 + ③ 标签文案加项**，其余复用。

### 3.1 手机端（已完成，作为参考基准，无需改动）
- `DTO.swift`：`SpecRuneDocKind` 已含 `case review`，`fileName` 自动 `review.md`，`label` 为「审查」。
- `SpecRuneClient.swift:200`：`[.record, .research, .review]` 试读循环已含 review。
- `SpecRuneTasksView.swift`：`availableDocs` 用 `allCases` 自动纳入，零改动。
- 契约 `contracts/specrune/1.0/schemas/task-detail.response.schema.json`：`docs` 是 `additionalProperties` 开放对象、`DocPresence` 已 `additionalProperties:boolean`，因此 review 键**不破坏**校验；但描述字符串仍写着「键固定为 prd/design/implement/record/research」，**描述滞后**（建议补描述 + `properties` 显式加 `review`，纯文档性）。

### 3.2 DSH 面板（待实施，改动点共 3 处源文件）
1. **宿主侧 `plugins/dsh/panel/lib/index.js`**
   - `DOC_FILES`（约 218-224 行）追加一行 `["review", "review.md"]`。
   - `statTimes`/`readTaskDocs` 因遍历 `DOC_FILES`，自动包含 review（`times.files.review`、`files.review`、`docs.review`），无需改函数体。
   - `/specrune/task` 处理器（约 1482-1495 行）已展开 `files/docs`，无需改。
2. **前端 `plugins/dsh/panel/lib/client.js`**
   - `DOC_ORDER`（41 行）末尾加 `"review"`；
   - `DOC_LABEL`（42 行）加 `review: "审查"`。
   - `docBody` / 标签条 / 截断提示全部复用，无需改渲染逻辑。顺序建议放在 research 之后（与手机端 `allCases` 顺序一致：prd/design/implement/record/research/review）。
3. **（可选但推荐）契约与测试同步**
   - `plugins/dsh/panel/test/source.test.mjs`：加断言钉住 `DOC_FILES` 含 `review.md`、`DOC_LABEL` 含「审查」，防回退（符合仓库「改动有回归断言」的门槛）。
   - Agents-Anywhere 的 `contracts/specrune/1.0`：补 `DocPresence.properties.review` 与描述。

### 3.3 部署链（DSH 面板特有，别忘）
DSH 运行时加载的是 `<DSH_HOME>/specrune/panel/lib/{client.js,index.js}` **部署副本**，不是仓库源。三层链：开发源 ①→ 全局包 ②→ 运行时 ③。改完源必须重新部署，否则重启 DSH 仍是旧代码（仓库有 `deploy-drift.test.mjs` 守卫，本机存在运行时副本时会比对三层一致）。手机端则走 iOS 正常构建，无此问题。

## 4. 建议的落单方式

- 本需求是「面板补 review 文档显示」的单一功能面，**可作为一个后端/面板任务**在 SpecRune 仓库落单：
  - 标题：`面板详情补「审查」维度（review.md）`
  - slug：`panel-review-doc-kind`
  - 交付：index.js 两处、client.js 两处、（可选）source.test.mjs 断言、（可选）Agents-Anywhere 契约描述同步。
  - 验收：打开含 review.md 的任务，详情标签条出现「审查」，正文 Markdown 正常、超限有截断提示；无 review.md 的任务不出现该标签。
- 手机端已实现，**不需要再改**，只在契约描述上对齐即可。两端最终呈现一致：概览/PRD/设计/实施/记录/调研/**审查**。

## 5. 风险与注意

- **仅以「docs 里有没有」决定标签**：两端都如此，因此「有 review.md 文件但读取失败」不会误显空标签，行为一致。
- **顺序**：review 放 research 之后，两端一致，避免同任务两端标签顺序不同。
- **契约 DTO 与面板字段名**：手机端 DTO 用枚举，面板用字符串键 `review`，只要 fileName 都是 `review.md` 即对齐。
- **不要顺手提交无关改动**：SpecRune 工作区可能有 `.template-hashes.json` 等工具升级遗留，按规矩不捎带。
