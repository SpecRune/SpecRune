# Review ledger

上游审查（PR jsfaint/SpecRune#104 CHANGES_REQUESTED）的 F1–F8 编号沿用；
本任务自身的新发现从 F9 起。

## Findings

### F1 · blocker · .specrune/spec/consistency.md / .specrune/spec/index.md（上游编号）
规范与行为不一致：规范说散文层不查 path-ref，代码却查。
- R1 verified: implement 已同步两处规范（consistency.md 的 path-ref 表行、第 45 行段、
  --json / --fix 条目；spec/index.md 判据段）。措辞与既有表格风格一致（「另有口径」内联
  在判定列，无自相矛盾）。根 `specs --check` 退 0，未引入新悬空。

### F2 · blocker · core/internal/specrune/speccheck.go（上游编号）
反引号/围栏内示例链接被报 path-ref 且被 fix 改写。
- R1 verified: 独立复现（临时 git 仓库 /tmp/sr-f2，围栏与行内反引号各含
  `.specrune/spec/old.md` 示例）：检查只报正文真链接，示例不报；夹具含 old.md 改名场景时
  fix 不改写反引号内示例（反引号 token 在散文层本就不进问题列表，F8 侧 Prose 跳过兜底）。
  回归测试 TestProseLinkSkipsCodeFencesAndInlineCode 红绿双向验证通过
  （破坏实现 → 红；还原 → 绿）。

### F8 · blocker · core/internal/specrune/specfix.go（上游编号）
散文链接 fix 按仓库根解释 Ref、假修复。
- R1 verified: 独立复现（/tmp/sr-f8，old.md → root-new.md rename 后散文 `[坏](old.md)`）：
  fix 报「散文链接需手工修」、Applied=false、文件未被改写、无新 commit、exit 1（诚实不修）；
  复检仍报 1 条 path-ref。测试 TestSpecFixSkipsProseLinks 红绿双向验证通过。

### F3 · major · speccheck.go（上游编号）fragment 未剥离
- R1 verified: `[章节](a.md#section)` 先剥 `#fragment` 再查存在性；`#纯锚` 跳过。
  TestProseLinkStripsFragment 锁定（整串不报、剥离后路径才报）。破坏实现时编译期即暴露
  （`idx` undefined），代码路径确实被测试驱动。

### F4 · major · speccheck.go（上游编号）index-ref 双报
- R1 verified: missingIndex[abs] 去重，TestProseLinkDedupesIndexRef 锁定
  （index-ref 恰 1 条、path-ref 不重复，`./ghost.md` 形态同样不重复）。

### F5 · major · .specrune/spec/guides/index.md:145（上游编号）语义悬空链接
- R1 verified: 新链接指向
  `../../../core/internal/specrune/assets/skills/specrune-update-spec/references/code-spec-shape.md`
  ——路径存在（与 .agents/ 拷贝 diff 相同），内容含「Required four / Optional three」，
  与句中「four required sections, three optional」语义一致。`../index.md` 保留且语义不再悬空。

### F6 · major · speccheck.go（上游编号）子目录 `..` 链接漏检
- R1 verified: 实现 `!proseLayer && !sf.IsIndex` 时只查含 `..` 的链接。
  自洽性验证：普通子目录坏链（不含 `..`）由 pathTokensInLine 恰好报 1 条（无双报、无漏报，
  TestSubdirProseDottedLinkChecked 断言 `plain-ghost.md` == 1）；guides/ 与 backend/ 夹具
  各报 1 条 `../ghost.md`、带 Prose 标记；可解析的 `../engineering.md` 不报。规范措辞
  （consistency.md 表行）与实现一致。
- 残余边界见 F10（nit）：子目录 **index** 文件的 `..` 链接不在任何检查面内。

### F7 · minor · speccheck_test.go（上游编号）注释归属与弱断言
- R1 verified: `TestTaskArtifactsResolveWithNoActiveTask` 的文档注释已移回其函数前；
  TestProseMarkdownLinkChecked 断言精确行号 6 且断言 Prose 标记；「四类跳过形态」计数已改。

### F9 · minor · core/internal/specrune/speccheck.go:281（新发现，R1）
混写围栏状态错乱：`inFence` 布尔对 ``` 与 ~~~ 共用，``` 开的围栏被 `~~~` 行假关闭
（CommonMark 要求同种定界符关闭）——围栏内示例被当活引用**误报**、围栏后正文反被**漏报**
（/tmp/sr-adv 复现：正文 `real-ghost.md` 未报）。
- R1 fixed: 改为 `fenceMarker` 记录开栏定界符、只由同种关闭（needs a fresh round）。
  回归断言并入 TestProseLinkSkipsCodeFencesAndInlineCode（inside-tilde-ghost 不报、
  post-tilde-ghost 报），临时还原旧布尔逻辑验证会红。golangci-lint / gofmt / go vet 干净。

- R2 verified: 围栏状态机现为 `fenceMarker` 字符串（speccheck.go:285-303）：开栏记录
  ``` / ~~~ 定界符，仅同种关闭。独立复现（/tmp/sr-f9 临时 git 仓库，fresh 构建的 CLI）：
  正向混写（``` 开、~~~ 行出现、``` 关）——围栏内 inside-ghost.md 不报、围栏后正文
  real-ghost.md 报 1 条 path-ref（exit 1，Round 1 修复前漏报）；反向混写（~~~ 开、
  ``` 假关闭、~~~ 关）——inside2-ghost.md 不报、正文 real2-ghost.md 报，双向不回归。
  同种关闭（fenced-ghost.md / unclosed-ghost.md）由测试锁定。混写断言在
  TestProseLinkSkipsCodeFencesAndInlineCode（speccheck_test.go:184-188,195-204）。

### F10 · nit · .specrune/spec/guides/index.md:145（新发现，R1）
F5 新链接含 `..` 且 guides/index.md 是子目录 index 文件——按 F6 方案 index 文件不进链接
检查，且 pathLikeToken 排除含 `..` 的 token：这条链接不被任何检查守护，assets 移动后
规格腐化不可见。
- R1 deferred: 规范未承诺守护 index 文件的 `..` 链接（覆盖面写明「子目录非 index」），
  扩面属设计决策，留给主会话裁量。

## Rounds

### Round 1 — 2026-11-11 · 上游审查 F1–F8 修复轮
Diff: working tree vs HEAD（分支 fix/spec-dangling-refs-and-pathref，未 commit）
Reviewer: specrune-check
Candidate: red
New: F9（minor，已修需 fresh round）、F10（nit，deferred）
Verified: F1, F2, F3, F4, F5, F6, F7, F8（上游审查编号，全部对照当前 diff 独立复现验证）
Notes:
- 三个阻断项独立复现：F2（/tmp/sr-f2，反引号+围栏示例不报、正文真链接报）、
  F8（/tmp/sr-f8，fix 跳过不改文件不 commit 复检仍红）、F1（规范两处同步、根 specs --check 退 0）。
- 红绿双向：5 项破坏（围栏跳过 / Prose 跳过 / fragment 剥离 / 子目录 .. / 去重）中 4 项
  测试变红、1 项编译期暴露；F9 修复亦做旧逻辑还原红验证。
- 全量：`go test ./... -count=1` 仅剩已知 2 个 /private/var 失败
  （TestInstallSkillsUpdatesUnmodifiedOutdatedFile / TestInstallSkillsKeepsUserModifiedFile，
  与本 diff 无关，HEAD 上同样失败）；go vet、golangci-lint（0 issues）、gofmt 干净；
  根 `specs --check` 退 0；TestSkillCopies* 2 个全过。
- --json 兼容：新增 `prose` 为 omitempty 可选字段，JSON 可解析、既有键不变，
  旧消费者忽略未知字段不受影响。
- 本轮编辑了 speccheck.go（F9 修复）与 speccheck_test.go（F9 回归断言），
  故 Candidate: red；F9 需要下一轮 fresh check 验证。

### Round 2 — 2026-11-11 · F9 验证轮
Diff: working tree vs HEAD（与 Round 1 相同文件集：3 spec + 4 core 代码/测试 + 本台账，无新增改动）
Reviewer: specrune-check
Candidate: green
New: none
Verified: F9
Notes:
- 本轮零代码/spec/工件编辑，仅写本台账。
- 回归：`go test ./internal/specrune/ -run "Prose|SpecCheck" -count=1` 全绿；
  core 下 go vet 干净、gofmt 两文件无 diff；根 `specrune specs --check` 退 0。
- F1-F8 维持 R1 verified；F10 保持 deferred（nit，留主会话裁量）。

### Verdict — 2026-11-11 (main session)
Verdict: green
上游审查 F1-F8 修复轮：Round 1 全 verified 并自抓 F9（混写围栏漏报，已修），Round 2 F9 verified、Candidate green。F10（index 文件 .. 链接无守护面）deferred——扩面属设计决策，随 PR 描述向上游说明。

### Verdict — 2026-11-11 (main session)
Verdict: green
上游审查 F1-F8 修复轮：Round 1 全 verified 并自抓 F9（混写围栏漏报，已修），Round 2 F9 verified、Candidate green。F10（index 文件 .. 链接无守护面）deferred——扩面属设计决策，随 PR 描述向上游说明。
