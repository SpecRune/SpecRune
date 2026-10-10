# 新记录格式与写侧（`core/internal/trellis/sessionrecord.go`）

## 1. 常量与结构

- `sessionrecord.go:26-39`
  - `sessionRecordSchema = 1`（格式版本；未知版本仍尽力解析，`sessionrecord.go:27-29`）
  - 状态 `sessionRecordStatusCompleted = "Completed"` / `...Pending = "Pending"`（31-34）
  - ID 布局 `sessionRecordIDLayout = "20060102T150405"`（UTC，36-37）
  - `sessionRecordIDHexLen = 4`（38）
- `SessionRecord` 结构 `sessionrecord.go:45-71`：frontmatter 字段 + `Commits []CommitEvidence`
  + 解析出的 `NextStep` + 仅写侧用的正文原样字段（`Summary`/`Changes`/`Content`/
  `Tests`/`NextSteps`）。

## 2. 目录与文件枚举

- `SessionRecordsDir(repoRoot)` = `.trellis/sessions`：`sessionrecord.go:77-79`
  （注意与运行时指针 `SessionsDir` = `.trellis/.runtime/sessions`，`paths.go:168-171`
  同名末段、父目录不同）。
- `sessionRecordFiles`：`sessionrecord.go:84-103`，只收 `*.md`，`sort.Strings`
  **按文件名升序**（= UTC 时间戳序），不解析文件内容。

## 3. 解析

- `parseSessionRecordFrontmatter`：`sessionrecord.go:110-127`
  - 首行须为 `---`；无闭合 `---` → `(nil,0,false)`（125-126）。
  - `key: value` 子集，`strings.Cut(line, ":")` 首个冒号作分隔，未知键保留在 map
    但不进结构体（108-123）。
- `parseSessionRecord`：`sessionrecord.go:133-166`
  - 缺闭合 frontmatter 或 `id` 为空 → `ok=false`，调用方跳过该条（131-132,151-153）。
  - `schema` 走 `strconv.Atoi`，失败留 0（154）。
  - 正文经 `timelineSections(lines[bodyStart:])` 抽 commits/status/nextStep（156-160）。
  - **frontmatter `status` 是权威**，正文 `Status` 只在 frontmatter 空时回退（161-164）。

## 4. 渲染

- `renderSessionRecord`：`sessionrecord.go:173-208`
  - frontmatter 固定键序：`schema/id/session/created/developer/platform/branch/task/
    status/title`；`idempotency_key` 仅非空才写（186-188）。
  - 正文段落：`### Git Commits`（表头 `| Commit | Message |`，与 journal 的 `Hash`
    不同，但数据行解析规则兼容，注释 168-172）、`### Summary`、
    `### Main Changes`（`renderMainChanges`，`session.go:483-491`）、
    `### Testing`（`- [OK] `）、`### Next Steps`（`- `）。
  - 无提交时写 `(No commits - planning session)`（197-199）。

## 5. ID 生成与同秒冲突

- `generateSessionRecordID(now, exists)`：`sessionrecord.go:214-224`
  - `now.UTC().Format(...)` + `-` + `randomHex(4)`；`exists` 命中则重生成，最多 64 次；
    仍冲突 → `randomHex(16)` 兜底（222-223）。
- `randomHex`：`sessionrecord.go:227-234`，`crypto/rand`；失败退化为纳秒取模。

## 6. 同 session 覆盖语义

- `findSessionRecordBySession(repoRoot, session)`：`sessionrecord.go:239-254`
  - `session` 空 → 不匹配（每次新记录，236-242）。
  - 遍历 `sessionRecordFiles` 解析，命中 `rec.Session == session` 返回路径与记录。
- `sessionRecordIdentity(contextKey)`：`sessionrecord.go:260-265`
  - 优先显式 `ContextKey`，其次环境 `EnvContextID`（= `TRELLIS_CONTEXT_ID`，`paths.go:67`）。
- 写侧 `AddSession` 收敛逻辑：`session.go:750-761`
  - 命中既有记录 → 沿用 `existingRec.ID` 与 `existingRec.Created`，覆盖**同一文件**；
  - 未命中 → `generateSessionRecordID(now, exists)` 生成新 ID，`created = now.Format(RFC3339)`。
  - 覆盖=既有文件路径 `SessionRecordsDir/<id>.md`（`session.go:783-784`）。

## 7. 原子写

- `WriteTextHostNewline`：`io.go:52-54` → `WriteFileAtomic`（`io.go:60-100`）：
  临时文件 + `Sync` + `rename`；Windows 上 rename 已存在文件会失败，故先 `os.Remove`
  再 rename（注释明说「原子打了折」，`io.go:90-98`）。
- 记录写点：`session.go:799`（首次），`session.go:827`（提交失败改写 `status: Pending`）。
- 记录走**宿主换行**（Windows=CRLF），见 `io.go:13-26` 的分组契约。

## 8. `created` 解析与展示

- `sessionRecordDate`：`sessionrecord.go:280-288`，解析成功取 `YYYY-MM-DD`，否则前 10 字符。
- `parseSessionRecordTime`：`sessionrecord.go:291-302`，依次试 `time.RFC3339`、
  `2006-01-02T15:04:05`、`2006-01-02`，全败 → `ok=false`（排序回退）。

## 9. 写侧流程 `AddSession`（`session.go:689-848`）

- 无身份不再是前置：`developer := Developer(repoRoot)` 可空（699）。
- 预检（705-742）：幂等键、commit token、subject override、commit evidence、活跃任务、包、分支。
- 重试收敛（744-761）。构造记录（763-781）。写盘（799）。
- 自动提交 `autoCommitWorkspace`（`session.go:571-644`）：
  - `session_auto_commit:false` → `Skipped`（572-575）。
  - 非 git 仓库 → `Blocked`（579-582）。
  - stage 范围 `SafeTrellisPathsToAdd`（`session.go:517-561`）：**本次记录文件 + 当前
    任务目录**；不再 stage workspace（514-515 注释）。
  - 处理 gitignore（永不 `-f` 重试，616-619,648-672）。
- 提交失败/阻塞 → 改写 `Pending` 并报检查点（823-834）；成功则校验 HEAD 含 `id: <id>`
  （836-843）。
