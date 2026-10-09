# 旧 journal 条目的生成与格式

> 生成代码已随 commit `6397ea7`（feat(session): 逐会话记录取代共享 journal/index 写入）
> 删除。当前 `core/internal/trellis/session.go` 只保留**读侧**所用的正则与 `journalFiles`。
> 完整旧实现可通过 `git show 6397ea7^:core/internal/trellis/session.go` 取回
> （下文行号标 `old:` 即指该 1746 行版本）。

## 1. 当前 session.go 保留的部分

- `core/internal/trellis/session.go:70-73`
  - `sessionHeadingRe = regexp.MustCompile("^## Session (\\d+):")`
  - `journalTrailingRe = regexp.MustCompile("(\\d+)$")`
  - 注释明说 `sessionHeadingRe 只读旧 journal`。
- `core/internal/trellis/session.go:205-233` `journalFiles(devDir)`：列 `journal-*` 前缀
  且 `.md` 后缀（`FileJournal = "journal-"`，`paths.go:47`），尾部数字排序，取不到数字→0。

## 2. 条目精确形状（`generateSessionContent`，old:1045-1106）

契约注释（old:1045-1050）明说形状不是排版：

```
\n\n## Session <N>: <title>\n
<marker>\n
\n
**Date**: <today>\n
**Task**: <title>[<packageLine>][<branchLine>]\n
\n
### Summary\n
\n
<summary><mainChangesSection>\n
\n
### Git Commits\n
\n
<commitTable><testingSection>\n
\n
### Status\n
\n
[OK] **Completed**<nextStepsSection>\n
```

逐项：

- 标题行：old:1088 `"## Session " + strconv.Itoa(sessionNum) + ": " + title`。
- 标记行紧接标题：old:1089 `marker`。
- `**Date**: <today>`：old:1091，`today` 为 `YYYY-MM-DD`（日粒度）。
- `**Task**: ` 写的是**标题的副本**：old:1092 `"**Task**: " + title`。
- `**Package**: <pkg>`：old:1074-1077，仅 `pkg != ""` 时追加。
- `**Branch**: \`<branch>\``：old:1078-1081，仅非空时追加，值用反引号包裹。
- `### Summary`：old:1094，正文为 `<summary>` + `renderMainChanges(changes, extra)`。
- `### Git Commits`：old:1098；表格 old:1062-1072：
  - 有提交：表头 `| Hash | Message |\n|------|---------|`，行 `| \`<oid>\` | <escaped subject> |`。
  - 无提交：单行 `(No commits - planning session)`。
- `### Testing`：经 `renderBulletSection("Testing", tests, "- [OK] ")`（old:1084）接在
  commit 表之后；无条目整段消失（`renderBulletSection` old:1030-1042，返回 ""）。
- `### Status`：old:1102-1104，正文 `[OK] **Completed**`。
- `### Next Steps`：`renderBulletSection("Next Steps", nextSteps, "- ")`（old:1085）。

`escapeMarkdownCell`（old:726-731 / 现 session.go:359-364）：折叠空白、转义 `\` 与 `|`。

## 3. `**Date**` / `**Task**` / `**Branch**` 字段（读侧正则）

读侧（`timeline.go`）用自己的一套行首锚，**刻意不复用** `sessionHeadingRe`（注释
`core/internal/trellis/timeline.go:63-64`：CRLF 下 `$` 的 `\r` 问题）：

- `timelineDateRe`   `timeline.go:66`  `^\*\*Date\*\*:[ \t]*(.*)$`
- `timelineTaskRe`   `timeline.go:67`
- `timelineBranchRe` `timeline.go:68`（取值再 `Trim(..., "`")`，`timeline.go:328`）
- `timelineCommitRe` `timeline.go:69`  ``^\|[ \t]*`([0-9a-fA-F]{7,40})`[ \t]*\|`` ——
  **只认数据行，不认表头**，故 `Hash` 与 `Commit` 两种表头都能解析。
- `timelineStatusRe` `timeline.go:70`、`timelineBulletRe` `timeline.go:71`
- `**Package**: ` 剥离：`timelinePackageRe` `timeline.go:72`，`parseTimelineEntry` 里用于
  把 `**Task**:` 值里的 `**Package**:` 去掉（`timeline.go:323`）。

字段只在**无小节**（`section == ""`）时匹配，命中即定值（`timeline.go:312-331`）；
正文小节名白名单 `timelineSectionEnds`（`timeline.go:73-76`）。

## 4. 轮转（journal-N.md 编号）

- 上限来自配置 `max_journal_lines`，默认 `2000`：
  - 模板：`core/internal/trellis/scaffold.go:48`（`max_journal_lines: 2000`）。
  - 读配置：old:1531 `maxLines := cfg.MaxJournalLines()`。
- 轮转判据：old:1639 `if currentLines+contentLines > maxLines` → 新建
  `journal-<currentNum+1>.md`（old:1640-1646）。
- 新文件头：old:1119-1124 `createNewJournalFile` → `journalHeaderForPartAt(...)`；
  头部含 `Total Sessions` 计数（读侧 `maxSessionInIndex`/`maxSessionAcrossRefs`
  也抓 `Total Sessions`，old:487-500 / 454-485）。
- `latestJournalInfo`（old:543-566）取编号最大的文件与行数；`journalFileNum`
  按尾数字排序（现 `timeline.go:238-247`、`session.go:205-233`）。

## 5. 「指纹标记」机制（重试收敛）

- 前缀 `sessionMarkerPrefix = "<!-- trellis-session:"`（old:57）。
- 版本 `sessionMarkerVersion = 2`（old:60）；v1 无 `v=` 段。
- `renderMarker`：old:361-363 → `<!-- trellis-session: v=2 fp=<16hex> -->`。
- 旧 v1 正则：old:91 `^<!-- trellis-session: fp=([0-9a-f]{16}) -->$`。
- 指纹：`hashPayload` = sha256 → 前 16 hex（old:309-313）；payload 由
  `fingerprintPayload` 规范化（old:324-358）。v2 不含日期；v1 含 `date`
  （old:365-382）。
- 放置位置：标记紧接 `## Session N:` 标题下一行（old:1089）。
- 定位：`findMarkerEntries`（old:814-852）在标题行下 **3 行窗口**内找标记；
  找不到标题则编号记为 `-1`（格式损坏，不猜）。
- 生效标记解析：`ResolveEffectiveMarker`（old:910-958），v2 直接命中；否则用
  `**Date**:` 重算 v1 指纹比对（`entryDateOf` old:896-908）。

## 6. 现存语料

- `.trellis/workspace/Jia Sui/journal-1.md`，131212 字节（PRD 记 ~1827 行 / ~60 条）。
- 根 `.gitattributes` 现有 `.trellis/workspace/*/journal-*.md merge=union`（见 07）。

## 7. 迁移相关注意

- 文件级前导（`## Session` 之前的 header 文本）被 `splitTimelineEntries` 直接丢弃
  （`timeline.go:254-273`：标题前无 `cur`，不收集）。
- 旧条目**无稳定 ID**，只有 `## Session N:`（可能跨分支重号）与日粒度 `Date`。
- `Num` 字段是投影序，不是存储值（`timeline.go:87-92,119-123`）。
