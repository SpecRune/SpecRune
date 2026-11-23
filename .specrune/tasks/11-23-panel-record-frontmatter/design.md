# 设计：面板会话记录正文排版（frontmatter 拆为元信息 + 正文）

## 方案概览

读取时把 frontmatter 与正文分离：`meta`（结构化键值）+ `body`（去掉 frontmatter 的正文）。前端展开区顶部一行小字展示 meta，正文渲染 body；`content` 保留原样兼容。

## 数据流

```
readSessionRecords(repo, taskRef)
  读文件 text
  m = text.match(/^---\r?\n([\s\S]*?)\r?\n---/)      # frontmatter 段
  → task/id 匹配（既有）
  → meta = { title, status, created, developer, platform, branch }（空值省略）
  → body = text.slice(m[0].length).replace(/^(?:\r?\n)+/, "")
  → { name, at, bytes, truncated, content, body, meta }

前端 recordBody 展开区
  meta 有值 → h("div", { className: "sp-note" }, [title,status,created,branch].filter(Boolean).join(" · "))
  正文 → MarkdownText({ text: f.body || f.content })
  record.md 项（无 body/meta）→ f.body || f.content 落到 content，行为不变
```

## 改动点

### 1. `plugins/dsh/panel/lib/index.js`（readSessionRecords）
- 在 task/id 校验之后、`rows.push` 之前，解析 meta 与 body：
  ```js
  const field = (k) => (m[1].match(new RegExp(`^${k}:[ \\t]*(.*)$`, "m")) || [])[1]?.trim() || "";
  const meta = {};
  for (const k of ["title", "status", "created", "developer", "platform", "branch"]) {
    const v = field(k);
    if (v) meta[k] = v;
  }
  const body = text.slice(m[0].length).replace(/^(?:\r?\n)+/, "");
  ```
- `rows.push({ name, at, bytes, truncated, content, body, meta })`。
- 注意：`content` 仍为全文（既有契约不变）。

### 2. `plugins/dsh/panel/lib/client.js`（recordBody 展开区）
- 展开容器内、`MarkdownText` 之前插入元信息行：
  ```js
  (f.meta && (f.meta.title || f.meta.status || f.meta.created || f.meta.branch)) &&
    h("div", { className: "sp-note" },
      [f.meta.title, f.meta.status, f.meta.created, f.meta.branch].filter(Boolean).join(" · "))
  ```
- `MarkdownText` 的 `text` 改为 `f.body || f.content`。
- 不新增 CSS（`sp-note` 是既有灰色小字样式）。

### 3. 测试
- `record-session-records.test.mjs`：在既有夹具的 frontmatter 里写 `title/status/created`，断言返回项 `meta.title`/`meta.status` 正确，且 `body` 不含 `schema:`/`id:`、以 `### Git Commits` 开头；`content` 仍含 frontmatter（兼容）。
- `source.test.mjs`：断言 CLIENT 含 `f.body || f.content` 与 meta 渲染逻辑。
- `specs --check`。

### 4. 规格
- `dsh-panel-state.md#task-record-read`：清单项形状改为 `{name, at, bytes, truncated, content, body, meta}`，说明 `body` 去 frontmatter、`meta` 键集、空值省略。

## 备选方案

- **A（采用）**：宿主拆 meta/body，前端元信息行 + body。结构化、正文干净、无新 CSS。
- **B**：前端正则剥 frontmatter 只渲染正文。最省事但丢 title/status/created 信息。
- **C**：frontmatter 包 yaml 代码块。保留原文但技术噪音重、占空间。
- 选 A：信息不丢且排版最干净。

## 风险

- frontmatter 字段值可能含 ` · ` 或很长（title）：一行小字可能过长；用 `sp-note` 单行样式，超长自然换行（浏览器默认），可接受。
- 旧记录缺 title/status：元信息行按存在字段拼接，最少显示 created/branch；全缺则不显示该行（退化到只渲染 body，仍比现在好）。
- `body` 为空（只有 frontmatter 的畸形记录）：`f.body || f.content` 会退回全文；但此类记录已按畸形规则跳过，不会出现。
