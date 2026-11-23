# 设计：面板记录维度显示任务会话记录

## 方案概览

「记录」维度从「单文档 `record.md`」扩展为「多来源清单」：会话记录（按任务匹配）+ `record.md`（历史兼容）。宿主扩展读取面，前端复用调研维度的清单渲染。

## 数据流

```
GET /specrune/task?repo=&ref=
  → CLI: specrune task show <ref> --json  → r.data { dir, path, title, ... }
  → dir = resolve(r.data.path)              任务目录绝对路径
  → readTaskDocs(dir)                       docs.record（若 record.md 存在）
  → readSessionRecords(repo, r.data.dir)    ← 新增：按任务目录名匹配会话记录
      扫 <repo>/.specrune/sessions/*.md
      frontmatter: task: <任务目录名>  → 匹配才保留
      → [{ name, at, bytes, truncated, content }] 按文件名倒序
  → reply { ...r.data, files, docs, times, researchFiles, sessionRecords, context }

前端 TaskDetail
  → const sessionRecords = t.sessionRecords || []
  → docKeys = DOC_ORDER.filter(k =>
        docs[k]
        || (k === "research" && researchFiles.length > 0)
        || (k === "record" && sessionRecords.length > 0))   ← 新增条件
  → activeTab === "record" → recordBody（清单，复用 sp-research* 样式）
      items = [...sessionRecords, record.md(若有，固定末尾)]
      每项：name / at / bytes / 展开正文 Markdown / 截断提示
```

## 改动点

### 1. `plugins/dsh/panel/lib/index.js`
新增 `export const readSessionRecords`（放在 `readResearchFiles`（#129 后位于 293–311 行）之后、`readTaskDocs`（312 行）之前；`export` 便于单测直接 import，与 `readResearchFiles` 同风格）：

```js
// 会话记录（读侧）：按 frontmatter task 匹配任务目录名；文件名即 UTC 时间序。
const readSessionRecords = (repo, taskRef) => {
  const dir = join(repo, ".specrune", "sessions");
  let names;
  try { names = readdirSync(dir); } catch { return []; }
  const rows = [];
  for (const name of names) {
    if (!/\.md$/i.test(name)) continue;
    const abs = join(dir, name);
    let raw, st;
    try { st = statSync(abs); raw = readFileSync(abs); } catch { continue; }
    if (!st.isFile()) continue;
    const text = raw.toString("utf8");
    const m = text.match(/^---\r?\n([\s\S]*?)\r?\n---/);
    if (!m) continue;
    const task = (m[1].match(/^task:\s*(.*)$/m) || [])[1]?.trim() || "";
    if (!task) continue;
    const short = taskRef.replace(/^\d{2}-\d{2}-/, "");
    if (task !== taskRef && task !== short) continue;
    rows.push({
      name,
      at: isoOf(st.mtime),
      bytes: raw.length,
      truncated: raw.length > MAX_DOC_BYTES,
      content: raw.subarray(0, MAX_DOC_BYTES).toString("utf8"),
    });
  }
  rows.sort((a, b) => String(b.name).localeCompare(String(a.name)));
  return rows;
};
```

路由（`GET /specrune/task`）返回体加：
```js
sessionRecords: readSessionRecords(repo, r.data.dir || basename(dir)),
```
（`basename` 已在文件顶部从 `node:path` 导入；需确认导入表。）

### 2. `plugins/dsh/panel/lib/client.js`
- TaskDetail 内新增 state：`const [openRecordName, setOpenRecordName] = useState(undefined);`
- `const sessionRecords = t.sessionRecords || [];`
- `docKeys` 增加 `k === "record" && sessionRecords.length > 0`
- 新增 `recordItems` / `recordBody`（照抄 `researchItems`/`researchBody` 的结构，样式类复用 `sp-research*`；`recordItems = sessionRecords.slice()` 保持宿主文件名倒序，`record.md` 若存在则作为历史兼容项固定附在清单末尾，不参与会话记录的时间序；其 `at` 取 `times.files.record` 仅用于展示）
- `body:` 三元加 `activeTab === "record" ? recordBody : ...`

### 3. 测试
- 新增 `record-session-records.test.mjs`：直接 `import { readSessionRecords }`，临时目录造 `.specrune/sessions/*.md`，覆盖：目录名匹配、短名兜底、其他任务不匹配、空 task 跳过、按文件名倒序、无 sessions 目录返回 `[]`（仿 `research-files.test.mjs` 的 `writeAt` + `utimesSync` 写法）。
- `source.test.mjs`：断言 `readSessionRecords` 存在、`/specrune/task` 返回体含 `sessionRecords`、`docKeys` 含 record 条件。
- `hosts.test.mjs`：真装配用例——临时 repo 写 `.specrune/sessions/` 三份记录（本任务 2 份、其他任务 1 份）+ 假 `SPECRUNE_BIN` 输出 `task show --json`；GET 后断言 `sessionRecords` 返回 2 份、倒序、不含其他任务（追加在 #129 的 researchFiles 真装配用例之后）。

### 4. `.specrune/spec/backend/dsh-panel-state.md`
新增契约节（放在 `#task-research-read` 之后）：

```md
## 任务详情的记录读取面 {#task-record-read}

`GET /specrune/task` 的 `sessionRecords` 由 `readSessionRecords(repo, taskRef)` 产生：
扫 `<repo>/.specrune/sessions/*.md`，取 frontmatter `task` 等于任务目录名（短名兜底）的记录；
清单项形状固定 `{name, at, bytes, truncated, content}`，按文件名（UTC 时间戳）倒序，
正文 1 MiB 字节生切。前端「记录」标签的条件是 `docs.record` 或 `sessionRecords` 非空；
`record.md` 保留为历史兼容来源，固定附在清单末尾，不参与会话记录的时间序。
```

## 备选方案

- **A（采用）**：记录维度聚合清单（会话记录 + record.md）。复用调研清单 UI，完整展示多份会话。
- **B**：新增独立「会话」维度。标签七个且与「记录」语义重复，不采用。
- **C**：只显示最新一份会话记录。无需改渲染分支，但多份历史丢失、record.md 被挤掉，不采用。
- 选 A：语义最自然、复用现有清单形态、成本可控。

## 匹配规则

| 任务 `task` 字段 | 是否匹配 `11-23-panel-record-session-records` |
|---|---|
| `11-23-panel-record-session-records` | ✅ 主匹配（目录名） |
| `panel-record-session-records` | ✅ 短名兜底 |
| `11-23-other-task` | ❌ |
| 空 / 任务标题文本 | ❌（数据债，接受） |

归档任务：目录名不变，仅路径移到 `archive/<月>/`，匹配不受影响。

## 性能

- 121 份文件 × ~3 KB ≈ 360 KB/次详情打开；`readFileSync` 全读后只保留匹配项。
- 若日后 sessions 数量级增长，可退化为「先读前 1 KB 判 frontmatter，命中再读全文」；当前不做，保持 KISS。

## 与 #129 的关系

#129（`feat/research-file-display`）已合入基线：它扩展了 `readResearchFiles`（index.js 269–300）、
在 `hosts.test.mjs` 末尾新增真装配用例、在 `dsh-panel-state.md` 新增 `#task-research-read`。
本任务的 `readSessionRecords` 在其后新增函数、新测试文件独立、spec 节追加在其后，
均基于已含 #129 的基线开发，**无冲突**；唯一需注意的是设计里的行号以 #129 后为准。

## 风险

- `task` 字段历史格式不统一（24 份空、少数写标题）→ 这些记录显示不出来，属既有数据债。
- 同名会话记录（同任务多次）排序依赖文件名（UTC 时间戳），跨时区无影响。
- `record.md` 与 session 记录同名冲突：清单里以 name 区分（`record.md` vs `YYYYMMDDTHHMMSS-xxxx.md`），不会冲突。
