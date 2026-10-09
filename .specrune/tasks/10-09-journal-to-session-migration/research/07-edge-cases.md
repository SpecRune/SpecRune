# 边界情况

## 1. 多开发者目录

- 读侧只读**当前开发者**的 workspace：`timeline.go:139-140`
  `WorkspaceDir(repoRoot)`（`paths.go:206-212` = `.trellis/workspace/<Developer()>`）。
- 其它开发者目录（`.trellis/workspace/<other>/journal-*.md`）**不进时间线**，迁移前
  就不可见。
- 迁移若要求「不丢历史」，需自行枚举 `.trellis/workspace/*/` 下全部目录，而不是靠
  `WorkspaceDir`（它只给一个）。`sessionRecordFiles` 是全局目录（`sessionrecord.go:84`），
  记录本身与开发者名无关（§51.7 / `paths.go`）。
- 现存仓库只有一个 `workspace/Jia Sui/`。

## 2. 无身份

- `Developer(repoRoot)`：`paths.go:192-203`，顺序 env `TRELLIS_DEVELOPER` → 本 checkout
  `.developer` → 主 worktree `.developer`，全空返回 ""。
- `WorkspaceDir`：`paths.go:206-212`，dev=="" 返回 ""。
- 读侧：`collectTimeline` 在 dir=="" 时**跳过整个 legacy 段**（`timeline.go:140`），
  不报错、不 panic（`TestTimelineNoJournalOrIdentity` `timeline_test.go:297-314`）。
- 写侧：`AddSession` 不再要求身份，`developer` 字段为空（`session.go:699`）——迁移生成的
  记录也应允许 `developer` 为空（PRD R6 要求「取自来源目录」，来源目录即开发者名）。
- 风险：无身份 + 只读 journal 时，旧历史在迁移前**读不到**；迁移应基于目录枚举而非
  `WorkspaceDir`。

## 3. 同一天多条条目

- 旧 journal 只有日粒度 `**Date**`（`timeline.go:66`，`time.Parse("2006-01-02")`）。
- 同一天的 legacy 条目时间键相等 → 靠 `fileNum`（文件号）再 `seq`（条目序）打破
  （`timeline.go:216-221`）。
- 新记录有秒级 `created` + 时区（`session.go:760` RFC3339），可直接区分。
- 迁移合成 `created` 时，若把同日多条都设为同一时刻，排序将依赖 ID（`tie`）；
  要「显示顺序与迁移前一致」（PRD R3），需保证合成时刻/ID 递增且与 `fileNum+seq` 同序。

## 4. 畸形 journal 条目

- 文件前导（首个 `## Session` 之前的文本）被丢弃：`splitTimelineEntries`
  （`timeline.go:254-273`）不收集标题前内容。
- 标题不匹配 `sessionHeadingRe` 的块 → `parseTimelineEntry` 的 `Num == 0` → 跳过
  （`timeline.go:290-292`；`collectTimeline:149-151`）。
- `journalFiles` 收录条件是 `journal-` 前缀 + `.md`，尾数字只用于排序；`journal-readme.md`
  这类手写文件**会被收录**且 num=0 排最旧（`session.go:217-226`；`TestTimelineIgnoresNonJournalFiles`
  注释 `timeline_test.go:190-195`）。迁移须决定这类文件如何处置。
- 条目缺字段是常态（`TestTimelineToleranceForMissingFields`）；缺失字段留空不编造。
- `**Task**:` 的值可能包含 `**Package**:`（旧版把两者拼在本行），读侧用
  `timelinePackageRe` 剥离（`timeline.go:72,323`）；迁移要复刻这一步。

## 5. CRLF

- 本仓在 Windows 上 journal 走**宿主换行**（`io.go:13-26` 契约；journal 属于该组）。
- 行切分统一走 `PyReadLines`（`session.go:179-190`）：`\r\n`/孤立 `\r` 折成 `\n`，尾换行
  不产生空行。
- `entryTimelineNum` 额外 `TrimRight(heading, "\r")`（`timeline.go:277`）。
- 读侧正则注释（`timeline.go:63-64`）说明为何不复用 `sessionHeadingRe` 的 `(?m)$`。
- 回归用例：`timeline_test.go:135`、`sessionrecord_test.go:58`。
- 迁移读 journal 应走 `PyReadLines`，写记录走 `WriteTextHostNewline`（`io.go:52`）。

## 6. `.gitattributes` 的 journal `merge=union`

- 规则文本：`core/internal/trellis/scaffold.go:708-727` `TrellisGitattributes()`，
  规则行 `.trellis/workspace/*/journal-*.md merge=union`（scaffold.go:725）。
- 增量安装：`EnsureGitattributes` `scaffold.go:741-767`（不存在→写；已含→跳过；缺→追加），
  去重正则 `journalMergeUnionRe` `scaffold.go:770`。
- **调用点只有 `import`（`import_flow.go:188`）与 `update`（`lifecycle.go:327`）；
  `init`/scaffold 不再写它**（与 §51.6「fresh 安装不再铺设该规则」一致）。
- 语义：`merge=union` 是 **git 合并层**规则，只影响并行分支/worktree 合并旧 journal，
  **不影响本地文件读取**；迁移在本地读 journal 时该规则不参与。
- 本仓根 `.gitattributes` 当前确有该行（`journal-1.md` 被 union 合并）。
- 若迁移**删除/归档**旧 journal（PRD Q2 未决），该规则的存废需与文件处置一并裁决；
  只要旧 journal 仍在版本库里被并行编辑，union 规则仍有意义。

## 7. 其它已观察事实

- 本仓 `.trellis/sessions/` 已被 git 跟踪（3 个 `*.md`），且未进
  `ProtectedPaths` / `hashExcludePatterns` → `update` 会报「不再分发」孤儿（见 04 §5）。
- 运行中的宿主注入可能仍输出旧 `## JOURNAL FILE` 段（观察到的会话上下文），说明
  **已安装的二进制可能滞后于源码**；判断读路径行为以源码/新构建为准。
- `idempotency_key` 是可选 frontmatter 键（`sessionrecord.go:56-58,186-188`），不在 §51.2
  必需键集里；迁移生成原样字段时通常不带。
- 记录 status 仅 `Completed`/`Pending`（`sessionrecord.go:31-34`）；旧 journal 正文状态来自
  `### Status` 的 `[OK] **Completed**` 等（`timeline.go:70`），迁移需把正文 status 提升为
  frontmatter（`parseSessionRecord` 已有回退逻辑，`sessionrecord.go:161-164`）。
