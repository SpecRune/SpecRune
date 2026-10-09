# 读侧路径（`core/internal/trellis/timeline.go`）

## 1. `collectTimeline` 聚合

`timeline.go:136-201`。两代合并、稳定排序、投影 `#N`：

- legacy 分支 `timeline.go:139-164`：
  - `if dir := WorkspaceDir(repoRoot); dir != ""`（140）——身份为空时 `WorkspaceDir`
    返回 ""（`paths.go:206-212`），整段跳过。
  - `journalFiles(dir)`（141，定义 `session.go:205-233`）→ 逐文件
    `PyReadLines`（`session.go:179-190`）→ `splitTimelineEntries`（147）→
    `parseTimelineEntry`（148）→ `e.Num <= 0` 跳过（149-151）。
  - 排序键：`**Date**:` 按 `time.Parse("2006-01-02")`（158-160），失败 `hasWhen=false`；
    `fileNum` 来自 `journalFileNum(filepath.Base(f))`（146）；`seq` 为条目在文件内的序（156）。
- 新记录分支 `timeline.go:166-194`：
  - `sessionRecordFiles(repoRoot)`（167）→ `parseSessionRecord`（172）→ 组 `TimelineEntry`
    （177-185）。`seq = i`，`tie = rec.ID`（187-188）。
  - 时间键来自 `parseSessionRecordTime(rec.Created)`（190-192）。

## 2. 排序与投影

- `timelineItemLess`：`timeline.go:207-223`
  - 两边都有时间键才比时间（209-212）；只有一边有 → 无日期者视为更旧在前（213-214）。
  - 时间相同 → 比 `fileNum`（216-218）→ `seq`（219-221）→ `tie`（记录 ID，222）。
- `sort.SliceStable`（196）后 `items[i].entry.Num = i + 1`（197-199）。
- 因此**确定性依赖**：
  - 记录：`created` 可解析时按时间；不可解析时回退 `fileNum=0, seq=文件枚举序, tie=ID`。
  - legacy：`Date` 日粒度，同日靠 `fileNum + seq`。
  - 唯一性依赖记录 ID 唯一（`sessionRecordFiles` 按文件名排序，`sessionrecord.go:97`）。

## 3. `splitTimelineEntries` / `parseTimelineEntry`

- `splitTimelineEntries`：`timeline.go:254-273`。以 `sessionHeadingRe.MatchString` 分块；
  标题之前的行（文件前导）被丢弃；每块 `timelineChunk{lines}`（249-251）。
- `entryTimelineNum`：`timeline.go:276-286`。取 `## Session N` 的 N；先
  `strings.TrimRight(heading, "\r")` 防 CRLF。
- `parseTimelineEntry`：`timeline.go:289-333`。标题行用 `strings.Cut(line, ": ")` 取
  `Title`（295-297）；`timelineSections` 抽 commits/status/nextStep（299）；
  头部字段仅在无小节时匹配（312-331）。
- `timelineSections`：`timeline.go:339-371`。记录与 legacy **共用**（335-338 注释）。
  注意只认 `### ` 小节名（342-350）。

## 4. 正文取回

- `TimelineEntryBody(repoRoot, num)`：`timeline.go:111-118`。记录返回**文件全文**
  （frontmatter + 正文），legacy 返回区块原文；未命中 `ok=false`。

## 5. 删掉 legacy 读取后变成死代码的部分

若 `collectTimeline` 的 legacy 分支（`timeline.go:139-164`）被移除：

**必然变死（仅 legacy 读路径/其测试引用）：**
- `session.go:71` `sessionHeadingRe`（`splitTimelineEntries`/`entryTimelineNum` 用）
- `session.go:72` `journalTrailingRe`（`journalFiles`/`journalFileNum` 用）
- `session.go:205-233` `journalFiles`
- `timeline.go:66-68` `timelineDateRe` / `timelineTaskRe` / `timelineBranchRe`
- `timeline.go:72` `timelinePackageRe`（只在 `parseTimelineEntry` 用）
- `timeline.go:238-247` `journalFileNum`
- `timeline.go:249-251` `timelineChunk`
- `timeline.go:254-273` `splitTimelineEntries`
- `timeline.go:276-286` `entryTimelineNum`
- `timeline.go:289-333` `parseTimelineEntry`
- `timelineItem` 的 `fileNum` / `seq` 字段（`timeline.go:129-130`）——记录分支仍设
  `seq = i`（187），排序里 `fileNum` 恒 0，实际成为冗余。

**继续使用（不能删）：**
- `timeline.go:69` `timelineCommitRe`、`:70` `timelineStatusRe`、`:71` `timelineBulletRe`、
  `:73-76` `timelineSectionEnds` —— `timelineSections` 抽记录正文仍在用。
- `sessionRecordDate` / `parseSessionRecordTime`（记录时间键）。
- `TimelineDefaultLimit`（40）、`RenderTimelineLines` 等渲染。

## 6. 调用方

- `RecentTimeline`（`timeline.go:84-94`）、`AllTimelineEntries`（96-104）、
  `TimelineEntryBody`（111-118）。
- 注入：`sessionctx.go:248` `ctx.Timeline = RecentTimeline(repoRoot, TimelineDefaultLimit)`；
  `sessionctx.go:438` `appendTimelineSection`。
- CLI：`core/internal/cli/session.go:142` `cmdSessionLog` 用 `AllTimelineEntries`（154）、
  `TimelineEntryBody`（176）、`RecentTimeline`（197）。
