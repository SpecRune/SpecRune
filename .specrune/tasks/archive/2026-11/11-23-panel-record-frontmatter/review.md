# Review ledger

## Findings

### F1 · major · plugins/dsh/panel/lib/index.js:345
Evidence: `body` 的前导空行剥离用 `/^\r?\n+/`，对 CRLF 文件只吃掉第一个 `\r\n`。实测 `"---\r\n...\r\n---\r\n\r\n### Git Commits\r\n"` 解析出的 body 为 `"\r\n### Git Commits\r\n"`（node 探针）。仓库真实 `.specrune/sessions/*.md` 共 124 个文件，其中 107 个含 CRLF；按当前实现解析出的 96 条合法记录中 83 条 `body` 以 `\r` 开头，仅 13 条以 `###` 开头。R1 要求 body「去掉 frontmatter 段（含其后空行）」，spec `dsh-panel-state.md:31` 同述；验收 1「正文从 `### Git Commits` 开始」在真实数据上字面不成立。现有测试夹具 `record-session-records.test.mjs:26-27` 只造 LF，使 `body.startsWith("### Git Commits")` 假绿，真实 CRLF 形态无覆盖。建议修复：`replace(/^(?:\r?\n)+/, "")`，并补 CRLF 夹具。
- R1 open: 2026-11-23 首轮发现。
- R2 verified: `index.js:345` 现为 `replace(/^(?:\r?\n)+/, "")`；临时改回 `^\r?\n+` 后 CRLF 用例红（1 failing），恢复后 sha256 `e577e594…` 与实验前一致。真实数据 96 条有效记录 body 以 `\r` 开头 0 条，CRLF 样例 `20261013T083938-b9b4.md` body 以 `### Git Commits` 开头。

### F2 · minor · plugins/dsh/panel/test/record-session-records.test.mjs:86-98
Evidence: 「frontmatter 缺可选 meta 字段时省略空值」用例只覆盖六个可选字段全部缺失（断言 `meta === {}`），未覆盖「键存在但值为空/纯空格」的取值路径；`field()` 的 `[ \t]*` 正是防止空值吞下一行的实现点。真实会话文件普遍存在空值字段（124 个中 76 个 `platform:` 为空）。实现本身经探针验证正确（`title:   ` / `platform:` → `{status:"Completed"}`），属测试缺口，不改变需求。
- R1 deferred: 非阻塞；建议与 F1 修复同轮补一条空值夹具（如 `title:   ` + `platform:` 空值、相邻字段保留）。
- R2 verified: `record-session-records.test.mjs:122-139` 已补「键存在但值为空/纯空白时省略」用例；临时改为无条件 `meta[k] = v` 后该用例变红（2 failing），恢复后 sha256 一致。

## Rounds

### Round 1 — 2026-11-23
Diff: working tree vs HEAD（5 files，84 insertions / 9 deletions）
Reviewer: specrune-check
Candidate: red
New: F1, F2
Verified: none

验证命令与关键输出：
- `node --test plugins/dsh/panel/test/` → `tests 87 / pass 87 / fail 0`（基线全绿；F1 是 CRLF 覆盖缺口，LF 夹具测不出）。
- `specrune specs --check` → `规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件。`（exit 0）。
- `node --check plugins/dsh/panel/lib/index.js` / `client.js` → 语法 OK（仓库无 JS lint/typecheck 配置）。
- 回退敏感性（临时修改后逐字节恢复，sha256 与实验前一致）：
  - E1 `client.js`: `f.body || f.content` → `f.content`：`source.test.mjs` 红（1 failing：记录维度…）。
  - E2 `index.js`: `body = content`（删 body 切片）：`record-session-records.test.mjs` 红（4 failing）。
  - E3 `index.js`: 删 meta 解析（`meta = {}`）：`record-session-records.test.mjs` 红（2 failing）。
  - E4 `client.js`: 删前端 meta 行渲染：`source.test.mjs` 红（1 failing）。
  - 恢复后 sha256：`client.js 9285e397…`、`index.js 52effbc7…`（与实验前一致；工作树 `git diff --stat` 未变）。
- 真实数据探针（`.specrune/sessions/*.md`）：124 文件 / 107 含 CRLF；96 条合法记录中 83 条 body 以 `\r` 开头、13 条以 `###` 开头、0 条空 body。

其他核查：
- R2 形状 `{name, at, bytes, truncated, content, body, meta}` 与 spec 一致；`Object.keys(row).sort()` 断言已锁。
- R3 前端：meta 行复用既有 `sp-note`（client.js:330 已定义），无新增 CSS；`record.md` 项无 body/meta，`f.body || f.content` 自动回落 content 且 meta 行不渲染；research（client.js:1324）仍用 `f.content`，review/其他文档维度未受影响。
- R5 spec `dsh-panel-state.md:30-34` 的字段集、空值省略、1 MiB 生切与实现一致；CRLF 前导空行差异计入 F1。
- 已知范围外未计：`cd plugins/dsh && npm test` 的部署漂移守卫与 locate.js `/private/var` 环境差异。
- 观察（不计 finding）：`f.body || f.content` 在 body 为空字符串的合法记录（有 id/task、无正文）会回退渲染含 frontmatter 的 content；当前 `.specrune/sessions` 0 例，且 R3 明确要求 `||`，是否改为 `f.body !== undefined ? f.body : f.content` 属产品判断。

### Round 2 — 2026-11-23
Diff: working tree vs HEAD（5 files，125 insertions / 9 deletions）
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2

验证命令与关键输出：
- F1（`plugins/dsh/panel/lib/index.js:345`）：现为 `replace(/^(?:\r?\n)+/, "")`。回退敏感性：临时改回 `replace(/^\r?\n+/, "")` → `node --test plugins/dsh/panel/test/record-session-records.test.mjs` 红（1 failing：CRLF 换行用例）；恢复后 sha256 `e577e5942a12c7ba8929e2b13864fbe17c1d6ca14258fcbe0395dd7be953a8c4` 与实验前逐字节一致，`git diff --stat` 未变。
- F2（`plugins/dsh/panel/test/record-session-records.test.mjs:122-139`）：已含「frontmatter 键存在但值为空或纯空白时省略该键，相邻字段保留」用例（`title:   ` / `status:` / `developer: ` / `platform:` 空值，`created`/`branch` 保留）。回退敏感性：临时改为无条件 `meta[k] = v` → 2 failing（该用例 + 缺字段用例）；恢复后 sha256 一致。
- 真实数据探针（import `readSessionRecords` 读 `.specrune/sessions/`，124 文件 / 107 含 CRLF / 96 条有效记录）：body 以 `\r` 开头 0 条、以 `\r\n` 开头 0 条、空 body 0 条；61 条以 `## ` 开头、35 条以 `### ` 开头（均为正文标题，无 frontmatter 残留）；`body` 全部为 `content` 后缀（0 条例外）。CRLF 样例 `20261013T083938-b9b4.md`：body 头 `"### Git Commits\r\n\r\n| Commit | Message |\r\n..."`。
- `node --test plugins/dsh/panel/test/` → `tests 89 / pass 89 / fail 0`（round 1 为 87，新增 CRLF 与空值 2 条）。
- `specrune specs --check` → `规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件。`（exit 0；54 文件 / 708.6 KB / 10588 行）。
- `node --check plugins/dsh/panel/lib/index.js` / `client.js` → 语法 OK；`git diff HEAD --check` → 无空白错误。
- `cd plugins/dsh && npm test` → `tests 219 / pass 216 / fail 3`：2 条部署漂移守卫（client.js/index.js 三层副本，未部署运行时副本，预期）+ 1 条 `locate.js` `/private/var` 环境差异；均为已知范围外，未计 finding。

R1-R5 与验收逐条：
- R1：meta 六字段（title/status/created/developer/platform/branch）均 `[ \t]*` 取值、空值省略；body 去 frontmatter 段及其后空行；content 保留全文。✓
- R2：返回形状 7 键 `{name, at, bytes, truncated, content, body, meta}`，meta 空为 `{}`（`Object.keys(row).sort()` 锁死）。✓
- R3：展开区 meta 行仅取 title/status/created/branch、`filter(Boolean).join(" · ")`，正文 `f.body || f.content`；record.md 项无 body/meta 时回落 content。✓
- R4：两测试文件覆盖 meta/body/CRLF/空值/1 MiB；全套与 `specs --check` 通过。✓
- R5：`dsh-panel-state.md:30-34` 已补 `body`/`meta` 键集与 1 MiB 说明。✓
- 验收 1：真实数据 96 条无 body 以 `\r` 开头，CRLF 样例从 `### Git Commits` 开始；验收 2：meta 行条件与字段顺序由 source.test 三条正则锁定；验收 3：record.md 走 `f.body || f.content` 回落；验收 4：89 测试 + specs check 通过。✓
- 副作用：research（client.js:1324 仍 `f.content`）、review（`docBody` 仍 `docs[activeTab].content`）、record.md 兼容项均未改，diff 仅 5 files。✓
- 观察（不计 finding）：`design.md:15` 伪代码仍写旧正则 `^\r?\n+`，属任务工件文字滞后、不在本轮 5 文件 diff 内；实现与 spec 以新正则为准。`f.body || f.content` 的空 body 回落行为与 round 1 相同（真实数据 0 例，产品判断）。

## 最终裁决（主会话）

Verdict: green

- Round 1 Candidate red（F1 major CRLF、F2 minor 空值测试）→ Round 2 Candidate green（F1/F2 全部 verified，无新 finding）。
- 全部 finding 终态：F1 verified、F2 verified；无 open/fixed 遗留，无 blocker/major。
- 收尾依序：`specrune specs --check` → session record → task finish → archive。
