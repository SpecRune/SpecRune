# 面板会话记录正文排版：frontmatter 拆为元信息 + 正文

## Goal

面板「记录」维度展开会话记录时，正文把文件 frontmatter（`---\nschema: 1\nid: ...\n---`）原样交给 Markdown 渲染：`---` 被当分隔线、键值行的换行被折叠成空格，用户看到「schema: 1 id: ... 都在一行」。本任务把 frontmatter 解析为结构化元信息，在展开区顶部以一行小字展示（title/status/created/branch），正文只渲染 frontmatter 之后的 Markdown 部分。

## Confirmed Facts

- `.specrune/sessions/<id>.md` 结构：`---` + 键值 frontmatter（schema/id/session/created/developer/platform/branch/task/status/title）+ `---` + 正文（`### Git Commits` / `### Summary` / `### Main Changes` / `### Testing` / `### Next Steps`）。
- 面板 `readSessionRecords`（index.js:316+）已用 `/^---\r?\n([\s\S]*?)\r?\n---/` 解析 frontmatter（当前只取 task/id 做匹配），返回 `{name, at, bytes, truncated, content}`；`content` 是含 frontmatter 的全文。
- 前端 `recordBody`（client.js:1350 附近）展开区用 `h(MarkdownText, { text: f.content })`，因此 frontmatter 被当普通段落渲染并折叠成一行。
- `record.md` 兼容项没有 frontmatter，正文即原文，行为不应改变。

## 备选方案

- **A（采用）：宿主返回 `meta` + `body`，前端顶部一行元信息 + 渲染 body。** 结构化、信息不丢、正文干净；改动集中在读取函数与展开区，无新 CSS（复用 `sp-note`/`sp-researchAt` 小字样式）。
- **B：前端正则剥掉 frontmatter，只渲染正文。** 改动最小，但 title/status/created 信息丢失，用户无法在展开区看到记录元数据。
- **C：把 frontmatter 包成 ```yaml 代码块渲染。** 保留原文但仍是「技术噪音」，且占纵向空间；不采用。
- **结论：选 A。**

## Requirements

- R1 宿主 `readSessionRecords`：解析 frontmatter 的 `title`/`status`/`created`/`developer`/`platform`/`branch`（均 `[ \t]*` 取值、空值省略），并返回 `body` = 去掉 frontmatter 段（含其后空行）的正文；保留 `content` 原样（兼容既有字段）。
- R2 返回项形状扩展为 `{name, at, bytes, truncated, content, body, meta}`（`meta` 为对象，空则为 `{}`）。
- R3 前端 `recordBody` 展开区：meta 有值时顶部显示一行小字（`title` · `status` · `created` · `branch`，缺省跳过），正文渲染 `f.body || f.content`；`record.md` 兼容项无 meta/body 时行为不变（渲染 content）。
- R4 测试：`record-session-records.test.mjs` 断言 meta 字段与 body 去 frontmatter；`source.test.mjs` 断言展开区用 `f.body || f.content` 且渲染 meta；`specs --check` 通过。
- R5 规格：`dsh-panel-state.md#task-record-read` 清单项形状补 `body`/`meta` 说明。

## 验收标准

- [x] 展开会话记录：正文从 `### Git Commits` 开始，不出现 frontmatter 键值行。
- [x] 展开区顶部显示元信息行（title/status/created/branch，存在的字段才显示），排版为一整行小字。
- [x] `record.md` 兼容项渲染行为不变（无 frontmatter 时原文照常）。
- [x] 单测与源码断言覆盖 meta/body；面板全套测试与 `specrune specs --check` 通过。

## 交付物

- `plugins/dsh/panel/lib/index.js`：`readSessionRecords` 解析 meta + body。
- `plugins/dsh/panel/lib/client.js`：展开区元信息行 + `f.body || f.content`。
- `plugins/dsh/panel/test/record-session-records.test.mjs`、`source.test.mjs`：断言。
- `.specrune/spec/backend/dsh-panel-state.md`：`#task-record-read` 补 body/meta。

## Out of Scope

- 不改 `.specrune/sessions/*.md` 文件格式与 `session record` 命令。
- 不改清单行（文件名/时间/字节数）的展示。
- 不新增 CSS 类（复用现有小字样式）。

## Open Questions

- 无。
