# 面板记录维度显示任务会话记录

## Goal

DSH 面板任务详情的「记录」维度目前只读任务目录下的 `record.md`——那是 2026-09 时代的历史遗留（全仓仅 4 个老任务有），新任务永远不会出现该标签。本任务把「记录」维度扩展为**按任务匹配的会话记录清单**：读取 `.specrune/sessions/*.md` 中 frontmatter `task` 等于本任务目录名的记录，按时间倒序列出、点击展开正文；`record.md` 存在时作为兼容来源一并展示。

## Confirmed Facts

- 会话记录是 `.specrune/sessions/<id>.md`，由 `specrune session record` 生成；frontmatter 含 `task:` 字段（现代格式写任务目录名，如 `11-22-panel-review-doc-kind`），正文含 Git Commits / Summary / Main Changes / Testing / Next Steps。
- 仓库现有 **121 份**会话记录，其中 **118 份**有 `task` 字段；单份最大 5 KB（平均 2–3 KB），全量扫描约 300–600 KB。
- 一个任务可对应多份会话记录（同一任务多次会话），展示形态必须支持多份。
- 面板现状：
  - 宿主 `plugins/dsh/panel/lib/index.js`：`readTaskDocs(dir)` 读 `DOC_FILES`（六项，含 `record`）；`readResearchFiles(dir)`（#129 后为 `export`，聚合任务根 research.md / research-<slug>.md / research/ 三来源）返回多文件清单；`GET /specrune/task` 组装 `{...r.data, files, docs, times, researchFiles, context}`。`r.data.path` 是任务目录绝对路径，`r.data.dir` 是任务目录名（归档任务为纯目录名）。
  - 前端 `plugins/dsh/panel/lib/client.js`：`researchFiles` 已有成熟的**多文件清单**渲染（`researchBody`，client.js:1291+，含折叠/展开、mtime、字节数、1MiB 截断提示）；`docKeys = DOC_ORDER.filter(k => docs[k] || (k === "research" && researchFiles.length > 0))`（:1157）；`body:` 三元（:1319 附近）分派 overview / researchBody / docBody。
  - 「记录」维度当前走通用 `docBody`（单文档渲染），无法容纳多份会话记录。
- `record.md` 是历史遗留（Trellis 时代人工执行记录），现代流程不生成；保留读取以兼容 4 个老任务。
- 会话记录文件的 `task` 字段历史格式不完全统一（24 份为空、极少数旧记录写任务标题）——匹配不上的不显示，属可接受的数据债。

## 备选方案

- **方案 A（采用）：记录维度聚合为多文件清单。** 宿主新增 `readSessionRecords(repo, taskRef)` 按 `task` 匹配；前端「记录」维度复用 `researchBody` 的清单渲染，列表 = 会话记录（按时间倒序）+ `record.md`（若有）。
  - 优点：复用已有清单 UI，零新交互模式；一个任务多份会话可完整展示；`record.md` 兼容不丢。
  - 缺点：前端需要把「记录」从 `docBody` 单文档路径改到独立 `recordBody`，多一个渲染分支（约 30 行）。
- **方案 B：新增独立「会话」维度。** 标签变七个且语义与「记录」重复；不采用。
- **方案 C：记录维度只显示最新一份会话记录。** 不用改渲染分支，但多份会话丢失历史；且会把 `record.md` 挤掉；不采用。
- **结论：选 A**——「记录」语义天然容纳两者，复用调研清单 UI 成本最低。

## Requirements

- R1 宿主 `index.js` 新增 `readSessionRecords(repo, taskRef)`：扫 `<repo>/.specrune/sessions/*.md`，解析 frontmatter 的 `task` 字段；匹配 `taskRef`（任务目录名，主匹配）或短名（`taskRef` 以 `-<slug>` 结尾兜底）；返回 `{ name, at, bytes, truncated, content }[]`，按文件名倒序（文件名 `YYYYMMDDTHHMMSS` 即时间序），正文 1 MiB 截断（与现有文档同口径）。
- R2 `GET /specrune/task` 响应追加 `sessionRecords` 字段（`readSessionRecords(repo, r.data.dir || basename(dir))`）。
- R3 前端 `client.js`：「记录」维度改为独立 `recordBody` 清单渲染（复用 `researchBody` 的 `sp-research*` 样式）：列表 = 会话记录（时间倒序）+ `record.md`（存在时，排最前或按时间并入）；点击展开正文 Markdown，超限显示截断提示。
- R4 标签出现条件：`k === "record" && (docs.record || sessionRecords.length > 0)`；两者皆无时不出现「记录」标签。
- R5 测试：① 新增 `record-session-records.test.mjs`，直接 `import { readSessionRecords }` 覆盖匹配/排序/短名兜底/缺目录；② `source.test.mjs` 加源码级断言（`readSessionRecords` 存在、路由含 `sessionRecords`、`docKeys` 含 record 条件）；③ `hosts.test.mjs` 加真装配测试（临时 repo + 假 CLI，断言响应含 `sessionRecords`）。
- R6 规格：`.specrune/spec/backend/dsh-panel-state.md` 新增「任务详情的记录读取面」契约节（仿 #129 的 `#task-research-read`），写明 `sessionRecords` 来源、匹配规则、清单项形状与顺序。

## 验收标准

- [x] 含会话记录的任务：详情「记录」标签出现，列出该任务全部会话记录（时间倒序：name/时间/字节数），点击展开 Markdown 正文。
- [x] `record.md` 存在的任务：记录维度仍显示 record.md 内容（历史兼容不丢）。
- [x] 无 `record.md` 且无匹配会话记录的任务：不出现「记录」标签（不留空标签）。
- [x] 匹配隔离：其他任务的会话记录不串入；归档任务（`dir` 为纯目录名）同样能匹配。
- [x] `record-session-records.test.mjs`、`source.test.mjs`、`hosts.test.mjs` 新增用例通过，面板全套测试全绿；`specrune specs --check` 通过。

## 交付物

- `plugins/dsh/panel/lib/index.js`：`readSessionRecords` + 路由 `sessionRecords` 字段。
- `plugins/dsh/panel/lib/client.js`：记录维度 `recordBody` 清单渲染与标签条件。
- `plugins/dsh/panel/test/record-session-records.test.mjs`（新增）：纯读取函数单测。
- `plugins/dsh/panel/test/source.test.mjs`、`plugins/dsh/panel/test/hosts.test.mjs`：源码级与真装配回归。
- `.specrune/spec/backend/dsh-panel-state.md`：记录读取面契约。

## Out of Scope

- 不改 `record.md` 的内容或生成方式（它仍是历史遗留，不新写、不迁移）。
- 不改 `.specrune/sessions/*.md` 的格式与 `session record` 命令。
- 不做会话记录的分页/搜索（任务级最多几十份，全量列出即可）。
- 不改「记录」标签文案与位置顺序。

## Open Questions

- 无。
