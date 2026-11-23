# 实施：面板会话记录正文排版（frontmatter 拆为元信息 + 正文）

## 步骤

- [x] S1 `plugins/dsh/panel/lib/index.js`：`readSessionRecords` 解析 `meta`（title/status/created/developer/platform/branch，空值省略）与 `body`（`text.slice(m[0].length)` 去前导换行），返回 `{name, at, bytes, truncated, content, body, meta}`。
- [x] S2 `plugins/dsh/panel/lib/client.js`：`recordBody` 展开区顶部加元信息行（`sp-note` 样式，`[title,status,created,branch].filter(Boolean).join(" · ")`），`MarkdownText` 的 text 改 `f.body || f.content`。
- [x] S3 `plugins/dsh/panel/test/record-session-records.test.mjs`：夹具 frontmatter 加 title/status/created，断言 `meta` 正确、`body` 不含 `schema:`/`id:` 且以 `### Git Commits` 开头、`content` 仍含 frontmatter。
- [x] S4 `plugins/dsh/panel/test/source.test.mjs`：断言 CLIENT 含 `f.body || f.content` 与 meta 渲染逻辑。
- [x] S5 `.specrune/spec/backend/dsh-panel-state.md`：`#task-record-read` 清单项形状补 `body`/`meta` 说明。
- [x] S6 验证：`node --test plugins/dsh/panel/test/` 全绿；`specrune specs --check` 通过；回退敏感性（删 body/`f.body || f.content` 断言变红）。

## 验证命令

- `node --test plugins/dsh/panel/test/record-session-records.test.mjs`
- `node --test plugins/dsh/panel/test/source.test.mjs`
- `node --test plugins/dsh/panel/test/`
- `specrune specs --check`

## 备注

- `content` 保留全文（既有契约）；`body` 是新增字段。
- `record.md` 兼容项没有 `body`/`meta`，前端 `f.body || f.content` 自动落到原文。
- 不新增 CSS。
