# Review ledger

## Findings

### F1 · major · plugins/dsh/panel/test/source.test.mjs:854-862
Evidence: 新增源码级用例标题写「记录维度：会话记录读取面与会话清单分派」，但实际只断言三处——
`readSessionRecords` 存在、路由返回体含 `sessionRecords`、`docKeys` 的 record 条件。前端真正
渲染记录清单的两处关键逻辑没有任何断言：

- 把 `plugins/dsh/panel/lib/client.js:1368` 的 `activeTab === "record" ? recordBody` 删掉
  （`body` 退回只有 `docBody`）后，`node --test plugins/dsh/panel/test/source.test.mjs
  plugins/dsh/panel/test/hosts.test.mjs` 仍 66/66 通过。此时只有会话记录、没有 `record.md`
  的任务点开「记录」标签正文为空（验收标准第 1 条「列出该任务全部会话记录……点击展开
  Markdown 正文」静默回归）。
- 把 `plugins/dsh/panel/lib/client.js:1331-1339` 的 `if (docs.record) recordItems.push({...})`
  （`record.md` 历史兼容项）删掉后，同一命令仍 66/66 通过（验收标准第 2 条「`record.md`
  存在的任务仍显示其内容」静默回归）。

对照回退：M1 route 字段改 `[]`、M2 排序反转、M3 删短名兜底、M4 删 1 MiB 截断、M5 删
`docKeys` record 条件，均能被现有测试抓到；因此不是整套测试失效，而是记录渲染链没有回归
保护。建议在 `source.test.mjs` 增加源码级断言（如 `const recordBody = activeTab === "record"`、
`activeTab === "record" ? recordBody`、`name: "record.md"` / `recordItems.push`），或把
`recordItems` 抽成可单测的纯函数。

- R1 open: 待补前端记录渲染的回归断言；修复后需 fresh round 验证。
- R2 verified: `source.test.mjs:864-870` 已含 4 条渲染链断言（`recordItems = sessionRecords.slice()`、`const recordBody = activeTab === "record"`、`activeTab === "record" ? recordBody`、`if (docs.record) ... name: "record.md"`）。独立回退 M6 删 `activeTab === "record" ? recordBody`、M7 删 `record.md` 兼容项，均使 `node --test plugins/dsh/panel/test/source.test.mjs` 1 条失败（54 tests / 53 pass / 1 fail）；恢复后 `shasum -a 256` 与基线 `f3514475…` 一致。

### F2 · minor · plugins/dsh/panel/lib/index.js:328-331
Evidence: `.specrune/spec/backend/disk-format.md:154` 明确「畸形记录（缺闭合 `---`、缺 `id`）
读取时跳过该条，不整体失败」。`readSessionRecords` 只校验闭合 `---` 与 `task`，没有校验 `id`；
临时仓库写入 `---\nschema: 1\ntask: 11-23-no-id\n---\nbody` 后，`readSessionRecords(root,
"11-23-no-id")` 返回该文件。正常 `specrune session record` 产物都有 `id`，所以不阻塞本任务
验收，但这是读侧契约的边界差异。建议加 `id` 非空校验并补一条「缺 id 跳过」单测；若有意
保持宽松展示，应在 `#task-record-read` 中明确豁免。

- R1 open: 待确认是否补校验/补测试。
- R2 verified: `index.js:331-332` 已加 `const id` 与 `if (!task || !id) continue;`；`record-session-records.test.mjs:61-75` 有「缺 id 的畸形记录被跳过」用例；`dsh-panel-state.md:31` 已写明「畸形记录（缺闭合 `---` 或缺 `id`）跳过」。
  独立删 `!id` 后该单测 6 tests / 5 pass / 1 fail（失败的正是「缺 id 的畸形记录被跳过」），恢复后 `shasum -a 256` 与基线 `00664a9b…` 一致。原始 F2 的「整行缺 id」场景已闭环；空值 `id:` 的相邻边界见 F4。

### F3 · major · plugins/dsh/panel/lib/client.js:1330-1340
Evidence: 宿主 `readSessionRecords` 返回的 `at` 来自文件 mtime（`index.js:337`），而 R1 要求会话记录按文件名（`YYYYMMDDTHHMMSS`，UTC 时间序）倒序（`prd.md:30`）；`record-session-records.test.mjs:77-90` 还专门构造「mtime 与文件名顺序相反」的夹具，断言宿主按文件名返回。前端却把 `sessionRecords` 与 `record.md` 合并后再次按 `at` 重排：
`recordItems.sort((a, b) => String(b.at || "").localeCompare(String(a.at || "")))`（`client.js:1340`）。
用上述夹具复现：宿主顺序是 `20261121…` → `20261120…` → `20261119…`，前端按 `at` 排成 `20261119…` → `20261120…` → `20261121…`，即记录清单顺序整体反转；长会话（文件名取开始时间、mtime 取结束时间）也会出现同样错序。验收第 1 条「时间倒序」因此只在 mtime 恰好同序时成立，且现有 source 断言只钉了 `recordItems = sessionRecords.slice()`，没有任何顺序回归测试。
- R2 open: 建议保留宿主文件名倒序，不要对整个 `recordItems` 按 `at` 重排；`record.md` 按 PRD 允许的方式排最前或单独按时间插入，并补一条前端顺序测试/可单测的纯函数。
- R3 verified: `client.js:1330` 为 `const recordItems = sessionRecords.slice();`，其后仅 `if (docs.record) recordItems.push({ name: "record.md", ... })`（`1331-1338`），全文无 `recordItems.sort(`；`source.test.mjs:869` 新增 `assert.doesNotMatch(CLIENT, /recordItems\.sort\(/)`，`:870-871` 断言 `record.md` 兼容项在副本之后。独立回退把 `recordItems.sort((a, b) => String(b.at || "").localeCompare(String(a.at || "")))` 加回 `slice()` 之后，`node --test plugins/dsh/panel/test/source.test.mjs` → 54 tests / 53 pass / 1 fail（失败用例「记录维度：会话记录读取面与会话清单分派」）；恢复后 `client.js` shasum `ff38d0a6…` 与基线一致。

### F4 · minor · plugins/dsh/panel/lib/index.js:330-332
Evidence: `task` / `id` 的解析用 `^id:\s*(.*)$`（`m` 标志），`\s*` 可跨行；当记录为 `id: ` 空值、下一行是 `task: 11-23-panel-record-session-records` 时，`id` 被解析成 `"task: 11-23-panel-record-session-records"`，`!id` 校验放行，记录被 `readSessionRecords` 返回（临时仓库实测 1 条，按 `disk-format.md:154` / `dsh-panel-state.md:31` 应为 0 条）。同类问题会让现有 28 份 `task: ` 空值记录被解析成 `"status: Completed"`（当前只因不匹配任务目录而未显示）。`record-session-records.test.mjs:61-75` 只覆盖「整行缺 id」，未覆盖空值 `id:`；核心侧 `parseSessionRecord` 对空 ID 是跳过，读侧存在跨层差异。
- R2 open: 建议按行解析 frontmatter（与 `core/internal/specrune/sessionrecord.go` 同口径）或把正则改为仅匹配同一行空白，如 `^id:[^\S\r\n]*(.*)$`，并补空值 `id:` / 空值 `task:` 后接其他键的用例。
- R3 verified: `index.js:331-333` 已改为 `/^task:[ \t]*(.*)$/m`、`/^id:[ \t]*(.*)$/m`，并在 `!task || !id` 时 `continue`；`record-session-records.test.mjs:77-101` 覆盖空值 `id:` 与空值 `task:`。独立回退把两处 `[ \t]*` 改回 `\s*` 后，`node --test plugins/dsh/panel/test/record-session-records.test.mjs` → 8 tests / 6 pass / 2 fail（正好是「id 为空值（下一行有 task）时跳过该记录」与「task 为空值（下一行是任务名）时跳过该记录」）；恢复后 `index.js` shasum `d4bb675e…` 与基线一致。

## Rounds

### Round 1 — 2026-11-23
Diff: working tree vs HEAD —— 已跟踪 5 个文件（`.specrune/spec/backend/dsh-panel-state.md`、
`plugins/dsh/panel/lib/index.js`、`plugins/dsh/panel/lib/client.js`、
`plugins/dsh/panel/test/source.test.mjs`、`plugins/dsh/panel/test/hosts.test.mjs`）；未跟踪
`plugins/dsh/panel/test/record-session-records.test.mjs` 与任务目录
`.specrune/tasks/11-23-panel-record-session-records/`。未发现越界改动。

Reviewer: specrune-check
Candidate: red
New: F1, F2
Verified: none（首轮）

验证命令与关键输出：

- `node --test plugins/dsh/panel/test/` → tests 82 / pass 82 / fail 0。
- `node --test plugins/dsh/panel/test/source.test.mjs plugins/dsh/panel/test/hosts.test.mjs
  plugins/dsh/panel/test/record-session-records.test.mjs` → tests 71 / pass 71 / fail 0。
- `cd core && go run ./cmd/specrune specs --check` → 规格引用校验通过，无悬空引用/孤儿规范（54 文件 / 708.2 KB）。
- `specrune task validate 11-23-panel-record-session-records` → `+ 校验通过`。
- `git diff --check HEAD` → 无空白错误。
- `cd plugins/dsh && npm test` → tests 212 / pass 209 / fail 3；3 条恰为派发说明中的已知项：
  `deploy-drift.test.mjs` 的 client.js/index.js 部署漂移 2 条，以及 `package.test.mjs:237` 的
  locate.js `/private/var` 路径差异；与本次 diff 无关，按要求只记录不计 finding。
- 回退敏感性（临时改文件后均已恢复，恢复后 `shasum -a 256` 与基线一致）：
  - M1 `sessionRecords: readSessionRecords(...)` → `[]`：source + hosts 2 条失败。
  - M2 排序翻转为升序：`record-session-records.test.mjs` 2 条失败。
  - M3 删短名兜底：短名用例 1 条失败。
  - M4 删 1 MiB 截断：截断用例 1 条失败。
  - M5 删 `docKeys` record 条件：source 1 条失败。
  - M6 删 `activeTab === "record" ? recordBody` 分派：66/66 仍全绿（F1）。
  - M7 删 `record.md` 兼容项：66/66 仍全绿（F1）。
- 边界手验（临时仓库）：非 `.md`、缺闭合 `---`、`task:` 带多余空格、`.MD` 大小写、
  空 task、`.md` 子目录均按预期跳过/匹配，未发现行为错误。
- 规格/实现一致性：`#task-record-read` 与 `readSessionRecords` 的扫描路径、目录名主匹配 +
  短名兜底、`{name, at, bytes, truncated, content}` 形状、按文件名倒序、1 MiB 字节生切一致；
  前端 `docs.record` 或 `sessionRecords` 非空才出现「记录」标签、`record.md` 同列清单也与
  规格文字一致。
- 已知 #8：`cd plugins/dsh && npm test` 的 2 条部署漂移守卫（未部署运行时副本，属
  `#panel-deploy-to-runtime` 预期）与 locate.js 的 `/private/var` 环境差异，均与本次改动无关。

### Round 2 — 2026-11-23

Diff: working tree vs HEAD —— 与 Round 1 相同：已跟踪 5 个文件（`.specrune/spec/backend/dsh-panel-state.md`、`plugins/dsh/panel/lib/index.js`、`plugins/dsh/panel/lib/client.js`、`plugins/dsh/panel/test/source.test.mjs`、`plugins/dsh/panel/test/hosts.test.mjs`）；未跟踪 `plugins/dsh/panel/test/record-session-records.test.mjs` 与任务目录 `.specrune/tasks/11-23-panel-record-session-records/`。未发现越界改动。

Reviewer: specrune-check
Candidate: red
New: F3, F4
Verified: F1, F2

验证命令与关键输出：

- `node --test plugins/dsh/panel/test/` → tests 83 / pass 83 / fail 0（Round 1 为 82，新增 F2 的缺 id 用例后 +1）。
- `node --test plugins/dsh/panel/test/source.test.mjs plugins/dsh/panel/test/hosts.test.mjs plugins/dsh/panel/test/record-session-records.test.mjs` → tests 72 / pass 72 / fail 0。
- `node --test plugins/dsh/panel/test/record-session-records.test.mjs` → tests 6 / pass 6 / fail 0。
- `specrune specs --check` → 规格引用校验通过：无悬空引用、无孤儿规范；54 文件 / 708.3 KB / 10585 行（退役块 72 行）。
- `cd core && go run ./cmd/specrune task validate 11-23-panel-record-session-records` → `+ 校验通过`。
- `git diff --check HEAD` → 无空白错误。
- `cd plugins/dsh && npm test` → tests 213 / pass 210 / fail 3；3 条仍恰为派发说明的已知项：`deploy-drift.test.mjs` 的 client.js/index.js 部署漂移 2 条，以及 `package.test.mjs:237` 的 locate.js `/private/var` 路径差异；与本次 diff 无关，按要求不计 finding。

F1/F2 回退敏感性（临时改文件后均已恢复，恢复后用 `shasum -a 256` 与基线对比一致）：

- F1-M6：临时删 `activeTab === "record" ? recordBody` 后，`node --test plugins/dsh/panel/test/source.test.mjs` → 54 tests / 53 pass / 1 fail（失败于 `source.test.mjs:869` 的 `activeTab === "record" ? recordBody` 断言）；恢复后 `client.js` 为 `f35144751bde0ba9f45819214ec5812da1d7c3fef13b2502b23cbe1a5a857d05`。
- F1-M7：临时删 `record.md` 兼容项（`if (docs.record) { recordItems.push({ ... name: "record.md" ... }) }`）后，同一命令 → 54 tests / 53 pass / 1 fail（失败用例「记录维度：会话记录读取面与会话清单分派」）；恢复后同一 shasum。
- F2：临时把 `if (!task || !id) continue;` 改为 `if (!task) continue;` 后，`node --test plugins/dsh/panel/test/record-session-records.test.mjs` → 6 tests / 5 pass / 1 fail（失败用例「缺 id 的畸形记录被跳过」）；恢复后 `index.js` 为 `00664a9b875c2227b1e7ce3708151d712e4319b5008554139b3427d33fac8907`。

新 finding 复现：

- F3：用 `record-session-records.test.mjs:77-90` 同型夹具（文件名 19/20/21 与 mtime 顺序相反）调用 `readSessionRecords`，宿主顺序为 `20261121…`、`20261120…`、`20261119…`；按 `client.js:1340` 的 `recordItems.sort` 按 `at` 重排后变为 `20261119…`、`20261120…`、`20261121…`，顺序整体反转。
- F4：临时仓库写入 `---\nschema: 1\nid: \ntask: 11-23-panel-record-session-records\n---\n# 空 id\n`，`readSessionRecords(root, "11-23-panel-record-session-records")` 返回 1 条；按 `dsh-panel-state.md:31` / `disk-format.md:154` 应为 0 条。

R1-R6 与 5 条验收的静态核对：R1 扫描/匹配/形状/1 MiB、R2 路由字段、R3 `recordBody` 与 `record.md` 兼容项、R4 标签条件、R5 三组测试、R6 `#task-record-read` 均已落地；归档任务 `dir` 纯目录名路径由 `r.data.dir || basename(dir)` 覆盖，`record-session-records.test.mjs` 与 `hosts.test.mjs` 覆盖匹配隔离。除 F3 的排序问题外，未发现其他维度、样式、性能或越界副作用。

### Round 3 — 2026-11-23

Diff: working tree vs HEAD —— 与 Round 2 相同：已跟踪 5 个文件（`.specrune/spec/backend/dsh-panel-state.md`、`plugins/dsh/panel/lib/index.js`、`plugins/dsh/panel/lib/client.js`、`plugins/dsh/panel/test/source.test.mjs`、`plugins/dsh/panel/test/hosts.test.mjs`）；未跟踪 `plugins/dsh/panel/test/record-session-records.test.mjs` 与任务目录 `.specrune/tasks/11-23-panel-record-session-records/`。未发现越界改动。本轮为 fresh check，只写本 ledger，未改代码/规范/工件；回退验证的临时改动均已恢复（client.js `ff38d0a6…`、index.js `d4bb675e…`、source.test.mjs `071c22b9…`、record-session-records.test.mjs `a528b013…`、dsh-panel-state.md `83113496…`）。

Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3, F4

验证命令与关键输出：

- `node --test plugins/dsh/panel/test/` → tests 85 / pass 85 / fail 0（Round 2 为 83，F4 新增 2 条空值用例后 +2）。
- `node --test plugins/dsh/panel/test/record-session-records.test.mjs plugins/dsh/panel/test/source.test.mjs plugins/dsh/panel/test/hosts.test.mjs` → tests 74 / pass 74 / fail 0。
- `node --test plugins/dsh/panel/test/record-session-records.test.mjs` → tests 8 / pass 8 / fail 0。
- `specrune specs --check` → 规格引用校验通过：无悬空引用、无孤儿规范；54 文件 / 708.3 KB / 10586 行（退役块 72 行）。
- `git diff --check HEAD` → 无空白错误（exit 0）；新测试文件单独 `git diff --no-index --check` 也无空白问题。
- `specrune task validate 11-23-panel-record-session-records` → `+ 校验通过`。
- `cd plugins/dsh && npm test` → tests 215 / pass 212 / fail 3；3 条仍恰为派发说明的已知项：`deploy-drift.test.mjs` 的 client.js/index.js 部署漂移 2 条，以及 `package.test.mjs:237` 的 locate.js `/private/var` 路径差异；与本次 diff 无关，按要求不计 finding。

F1-F4 复核：

- F1 verified（R2 闭环，本轮抽查）：`source.test.mjs:854-875` 仍含四条渲染链断言：`const recordItems = sessionRecords.slice();`、`const recordBody = activeTab === "record"`、`activeTab === "record" ? recordBody`、`if (docs.record) { recordItems.push({ ... name: "record.md" ... }) }`。
- F2 verified（R2 闭环，本轮抽查）：`index.js:333` 仍为 `if (!task || !id) continue;`；`record-session-records.test.mjs:61-75` 的「缺 id 的畸形记录被跳过」用例仍在。
- F3 verified：见 finding 下的 R3 证据；独立回退（临时加回 `recordItems.sort`）使 source 测试 54/53/1 红在「记录维度」用例，恢复后哈希一致。
- F4 verified：见 finding 下的 R3 证据；独立回退（`[ \t]*` → `\s*`）使 record 单测 8/6/2 红在两条空值用例，恢复后哈希一致。

完整复核（对比 prd R1-R6 与 5 条验收）：

- R1：`readSessionRecords` 扫描 `repo/.specrune/sessions/*.md`、frontmatter `task` 目录名主匹配 + `NN-MM-` 前缀短名兜底、`{name, at, bytes, truncated, content}` 形状、文件名倒序、1 MiB 字节生切，均与契约一致；真实仓库取 `11-22-panel-review-doc-kind` 等记录返回正确（`20261122T045111-e1bd.md` 1 条 1594B）。
- R2：`GET /specrune/task` 返回体 `sessionRecords: readSessionRecords(repo, r.data.dir || basename(dir))`，`specrune task show --json` 实测 `dir` 为纯目录名（归档任务 `11-01-drop-trellis-naming` 同为纯目录名）。
- R3/R4：`recordItems = sessionRecords.slice()` 保持宿主文件名倒序，`record.md` 固定附末尾、不重排；`docKeys` 条件为 `docs[k] || (k === "research" && researchFiles.length > 0) || (k === "record" && sessionRecords.length > 0)`；`body:` 三元分派 `recordBody`。
- R5：三组测试文件均存在且覆盖要求；record 单测 8 条覆盖目录名/短名兜底/其他任务不匹配/空 task/缺 id/空值 id/空值 task/文件名倒序/无目录/1 MiB 截断；hosts 真装配断言只含本任务两份且按文件名倒序；source 钉住宿主函数、路由字段、标签条件与渲染链。
- R6：`dsh-panel-state.md` 新增 `#task-record-read` 契约节（来源、匹配规则、形状、排序、畸形记录、标签条件、record.md 末尾）与实现一致；`specs --check` 通过。
- 验收 5 条：会话记录清单与展开、record.md 兼容、无记录不出现标签、匹配隔离与归档任务路径、三组测试与 specs 检查均满足。未发现新的 blocker/major/minor/nit，无回归或越界副作用。

## 最终裁决（主会话）

Verdict: green

- Round 1 Candidate red（F1 major、F2 minor）→ Round 2 Candidate red（F1/F2 verified，新 F3 major、F4 minor）→ Round 3 Candidate green（F1-F4 全部 verified，无新 finding）。
- 全部 finding 终态：F1 verified、F2 verified、F3 verified、F4 verified；无 open/fixed 遗留，无 blocker/major。
- 收尾依序：spec 更新（#task-record-read 已落）→ `specrune specs --check` → session record → task finish → archive。
