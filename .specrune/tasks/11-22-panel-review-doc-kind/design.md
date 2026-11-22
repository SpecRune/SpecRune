# 设计：面板详情补「审查」维度（review.md）

## 方案概览

两端同构的「加一维文档」扩展：宿主加文档表项、前端加排序/标签表项，其余全部复用。

## 数据流（DSH 面板）

```
/specrune/task 路由 (index.js:1482-1495)
  → readTaskDocs(dir)  按 DOC_FILES 逐个 readFileSync，1MiB 字节生切
      { files: {review:bool,...}, docs: {review:{content,bytes,truncated},...} }
  → statTimes(dir)     按 DOC_FILES 取每份 mtime → times.files.review
  → reply { ...r.data, files, docs, times, researchFiles, context }

前端 TaskDetail (client.js:1150-1320)
  → docs = t.docs
  → docKeys = DOC_ORDER.filter(k => docs[k] || (research && researchFiles))
  → 标签条按 docKeys + DOC_LABEL 渲染
  → activeTab ∈ docKeys；docBody 走 docs[activeTab] → MarkdownText
```

**关键**：review 有独立文档 `docs.review` 且无目录形态，走与 prd/design 相同的 `docBody` 单文档路径即可，不需要 research 那套清单视图。

## 改动点（逐处）

### index.js
- `DOC_FILES`（218-224）追加 `["review", "review.md"]`。
- 不触碰 `readTaskDocs`/`statTimes`/`readResearchFiles`/路由——它们都遍历 `DOC_FILES`。

### client.js
- `DOC_ORDER`（41）末端追加 `"review"`。
- `DOC_LABEL`（42）追加 `review: "审查"`。
- 不触碰 `docBody`/标签条/截断分支。

### source.test.mjs
- 新增断言：`DOC_FILES` 源码含 `["review","review.md"]`（或 `"review.md"`）；`DOC_LABEL` 源码含 `审查`。

## 备选方案

- **A（采用）**：宿主 DOC_FILES + 前端 DOC_ORDER/DOC_LABEL 加项，复用全部现有机制。最小、同构、无契约破坏。
- **B**：新增 `hasReview` flags 门控 —— 需改 CLI 输出契约，超出范围；手机端已证明试读容错足够。
- **C**：research 式目录清单 —— review.md 是单文件，不适用。
- 选 A：与手机端 `availableDocs` 的「docs 有则显示」同构，两端标签顺序一致。

## 与手机端对齐

| | 面板 | 手机端 |
|---|---|---|
| 存放 | `docs.review`（字符串键） | `detail.docs[.review]`（枚举键） |
| 文件名 | `review.md` | `.review.fileName = "review.md"` |
| 标签 | `DOC_LABEL.review = "审查"` | `SpecRuneDocKind.review.label = "审查"` |
| 出现条件 | `docs.review` 存在 | `allCases.filter{docs[$0]!=nil}` |
| 顺序 | research 之后 | allCases 中 research 之后 |

## 风险

- 部署漂移：只改源；部署副本由用户安装流程刷新。`deploy-drift.test.mjs` 会因本机副本未更新而红，这是既有机制，不属本任务范围（在 prd 验收已注明）。
- 缺文件容错：review 走试读路径，读不到即不出现标签，与手机端一致。
