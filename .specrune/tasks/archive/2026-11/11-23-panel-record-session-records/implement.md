# 实施：面板记录维度显示任务会话记录

## 步骤

- [x] S1 `plugins/dsh/panel/lib/index.js`：新增 `export const readSessionRecords(repo, taskRef)`（放在 `readResearchFiles` 之后、`readTaskDocs` 之前），解析 frontmatter `task` 匹配（目录名主匹配 + 短名兜底）、按文件名倒序、1 MiB 截断。
- [x] S2 `plugins/dsh/panel/lib/index.js`：`GET /specrune/task` 响应加 `sessionRecords: readSessionRecords(repo, r.data.dir || basename(dir))`。
- [x] S3 `plugins/dsh/panel/lib/client.js`：`docKeys` 增加 `k === "record" && sessionRecords.length > 0`；新增 `openRecordName` state 与 `recordItems`/`recordBody`（复用 `sp-research*` 清单样式，含 record.md 兼容项）；`body:` 三元分派 `recordBody`。
- [x] S4 新增 `plugins/dsh/panel/test/record-session-records.test.mjs`：直接 import `readSessionRecords`，覆盖目录名匹配、短名兜底、其他任务不匹配、空 task 跳过、按文件名倒序、无 sessions 目录返回 `[]`。
- [x] S5 `plugins/dsh/panel/test/source.test.mjs`：新增源码级断言（`readSessionRecords`、路由 `sessionRecords`、`docKeys` 的 record 条件）。
- [x] S6 `plugins/dsh/panel/test/hosts.test.mjs`：新增真装配用例——临时 repo + 假 `SPECRUNE_BIN`，断言 `sessionRecords` 只含本任务记录、按时间倒序（追加在 #129 的 researchFiles 用例之后）。
- [x] S7 `.specrune/spec/backend/dsh-panel-state.md`：新增「任务详情的记录读取面」契约节（`#task-record-read`，放在 `#task-research-read` 之后）。
- [x] S8 本地验证：`node --test plugins/dsh/panel/test/` 全绿；`specrune specs --check` 通过；手工核对匹配规则（目录名/短名/其他任务）。

## 验证命令

- `node --test plugins/dsh/panel/test/record-session-records.test.mjs`
- `node --test plugins/dsh/panel/test/source.test.mjs`
- `node --test plugins/dsh/panel/test/hosts.test.mjs`
- `node --test plugins/dsh/panel/test/`
- `specrune specs --check`

## 基线说明

本任务基于已含 #129（`feat/research-file-display`）的 master 开发：
- `readResearchFiles` 为 `export` 且已聚合三来源（index.js 293–311 行）——本任务的新函数紧随其后；
- `hosts.test.mjs` 末尾已有 #129 的 researchFiles 真装配用例——新用例追加其后；
- `dsh-panel-state.md` 已有 `#task-research-read` 节——新契约节追加其后。
以上均不冲突。

## 备注

- `basename` 已在 `index.js` 顶部 `node:path` 导入表中，无需新增导入。
- 不改 `record.md` / `.specrune/sessions/*.md` 的格式与生成。
- 不改「记录」标签文案与顺序。
