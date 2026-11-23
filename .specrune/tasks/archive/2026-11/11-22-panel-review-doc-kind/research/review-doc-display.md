# 面板详情「审查」维度（review.md）实现调研

> 目标：给 DSH 面板（`plugins/dsh/panel`）的任务详情补第六维产物文档「审查」（`review.md` 评审台账）。
> 结论先行：面板的文档维度是「两张表 + 通用渲染」，只需在宿主 `DOC_FILES` 与前端 `DOC_ORDER`/`DOC_LABEL` 各加一项，读取、渲染、标签、截断全部复用现有机制。

## 1. 需求现状

- 面板任务详情现有五维产物文档：PRD / 设计 / 实施 / 记录 / 调研。
- 缺「审查」：`review.md` 是任务收尾时的评审台账，与 `record.md`/`research.md` 同属没有 `has*` 声明的可选文档。
- 目标维度顺序：概览 / PRD / 设计 / 实施 / 记录 / 调研 / **审查**。

## 2. 面板现状

| 维度 | 现状 |
| --- | --- |
| 文档表（宿主） | `plugins/dsh/panel/lib/index.js:218` 的 `DOC_FILES` 仅 5 项 |
| 文档表（前端） | `plugins/dsh/panel/lib/client.js:41-42` 的 `DOC_ORDER`/`DOC_LABEL` 仅 5 项 |
| 读取口径 | `readTaskDocs(dir)` 按 `DOC_FILES` 逐个 `readFileSync`，1 MiB 字节生切，缺文件 `files[key]=false` 且不进 `docs` |
| 标签出现条件 | `docKeys = DOC_ORDER.filter(k => docs[k] || …)`（client.js:1155）——**以 docs 里有没有为准** |
| 渲染 | `docBody` 走通用 `docs[activeTab].content` → `MarkdownText`（client.js:1268-1272） |
| 截断 | 超 1 MiB 显示「已截断：原始 N 字节…」 |
| 归档任务路径 | 宿主侧 `dir` 已由 CLI 解析（index.js 收到的是已定位目录），无需额外处理 |

**关键**：标签与正文都以 `docs` 字典为准。只要宿主把 `review.md` 读进 `docs.review`，前端 `docKeys` 自动带上它，无需改渲染分支。

## 3. 实现路径（最小改动）

统一的「加一维文档」方法 = **① 文档表加项 + ② 读取循环自动跟进 + ③ 标签文案加项**，其余复用。

### 3.1 宿主侧 `plugins/dsh/panel/lib/index.js`
- `DOC_FILES`（约 218-224 行）在 research 之后追加一行 `["review", "review.md"]`。
- `statTimes`/`readTaskDocs` 因遍历 `DOC_FILES`，自动包含 review（`times.files.review`、`files.review`、`docs.review`），无需改函数体。
- `/specrune/task` 处理器（约 1482-1495 行）已展开 `files/docs`，无需改。

### 3.2 前端 `plugins/dsh/panel/lib/client.js`
- `DOC_ORDER`（41 行）末尾加 `"review"`；
- `DOC_LABEL`（42 行）加 `review: "审查"`。
- `docBody` / 标签条 / 截断提示全部复用，无需改渲染逻辑。顺序放在 research 之后。

### 3.3 测试
- `plugins/dsh/panel/test/source.test.mjs`：加断言钉住 `DOC_FILES` 含 `review.md`、`DOC_LABEL` 含「审查」，防回退（符合仓库「改动有回归断言」的门槛）。

### 3.4 部署链（DSH 面板特有，别忘）
DSH 运行时加载的是 `<DSH_HOME>/specrune/panel/lib/{client.js,index.js}` **部署副本**，不是仓库源。三层链：开发源 ①→ 全局包 ②→ 运行时 ③。改完源必须重新部署，否则重启 DSH 仍是旧代码（仓库有 `deploy-drift.test.mjs` 守卫，本机存在运行时副本时会比对三层一致）。

## 4. 落单方式

- 已落单：`panel-review-doc-kind`「面板详情补「审查」维度（review.md）」。
- 交付：`index.js` 一处表项、`client.js` 两处表项、`source.test.mjs` 回归断言。
- 验收：含 `review.md` 的任务详情标签条出现「审查」，正文 Markdown 正常、超限有截断提示；无 `review.md` 的任务不出现该标签。

## 5. 风险与注意

- **仅以「docs 里有没有」决定标签**：有 `review.md` 但读取失败时不会误显空标签。
- **顺序**：review 放 research 之后，与现有文档顺序一致。
- **字段名**：`docs` 用字符串键 `review`，文件名固定 `review.md`。
- **不要顺手提交无关改动**：SpecRune 工作区可能有 `.template-hashes.json` 等工具升级遗留，按规矩不捎带。
