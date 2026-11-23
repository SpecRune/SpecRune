# Review ledger

## Findings

**修复轮（Round 1 → Round 2）**：F1–F10 全部 open → fixed，处置见各条「处置」行；Round 2 由新一次检查复核（见文末）。

### F1 · major · core/internal/specrune/appendix.go:45
Evidence：终止判据只认 `"# "` / `"## "`（空格），而附录标题正则 `core/internal/specrune/appendix.go:16` 用 `\s+` 允许制表符——两处对「什么算标题」定义不一致。实测（/tmp/probe 直接调 `splitAppendix`）：输入 `"# T\n\n## 附录\n\nx\n\n##\t后记\n\ny\n"` → `body="# T\n\n"`、`warn=""`，即 `##\t后记` 之后的正文被当时附录静默切走，违反 prd.md:36-38 R2「附录不在文件末尾时不切分，并告警」，且无任何测试覆盖制表符形态。
- R1 open: 抽一个标题解析（`^#{1,6}[ \t]+`）供附录识别与终止判断共用；或把 :16 正则收紧为 ` +`，与仓库既有 `headingLevel`（`core/internal/specrune/speccheck.go:829`）口径对齐。补一条 `##\t附录` + `##\t后记` 的用例。
- 处置 fixed：新增 `atxHeading`（`^ {0,3}(#{1,6})(?:[ \t]+(.*))?$`）与 `headingOf()`，附录识别与终止判定共用同一解析；用例 `TestSplitAppendixTerminatorSharesHeadingRule` 四条（制表符后续标题 / 三空格缩进后续标题 / 两空格缩进附录 / 制表符附录）。

### F2 · minor · core/internal/specrune/appendix.go:16
Evidence：`  ## 附录`（1–3 空格缩进，CommonMark 合法二级标题）不识别、不告警、整份注入（/tmp/probe 实测 2 与 4 空格缩进均 `ref=nil`、`warn=""`）。作者按 Markdown 习惯缩进后附录失效却查不出原因——正是 design「切分规则」为 `：` 子标题给出的同一条理由。仓库自己的围栏判定（`core/internal/specrune/speccheck.go:783`）已接受「≤3 空格仍算围栏」，两处缩进口径不一致。
- R1 open: 识别前允许 `^ {0,3}`（或至少对「看起来像附录但不是」的情况发一条 warning）。
- 处置 fixed：同 F1 的 `atxHeading` 已允许 ≤3 空格缩进，用例覆盖「缩进两空格的附录标题」。

### F3 · minor · core/internal/specrune/assets/skills/specrune-update-spec/references/code-spec-shape.md:75
Evidence：references 写「Match is exact — `## 附录` or `## Appendix`, case-insensitive, with an optional `{#anchor}` suffix」，漏掉 `：`/`:` 子标题；同一技能包 `SKILL.md:101` 却写「optional `{#anchor}` suffix or `：`/`:` subtitle」，实现（`core/internal/specrune/appendix_test.go:TestSplitAppendixAcceptsSubtitle`）也接受子标题。SKILL.md 自己声明 shape 的权威在 references，故读者照 references 会漏掉一种合法写法、或以为 `## 附录：命令清单` 无效。
- R1 open: 让 references 与 SKILL.md 措辞一致（补 `：`/`:` 子标题），三处副本同步后重跑 `TestSkillCopiesMatchEmbeddedSourceEverywhere`。
- 处置 fixed：references 改写为「optional `{#anchor}` suffix, optional `：`/`:` subtitle」，并补「围栏内标题只是示例」「契约块留正文」两条；三处副本 md5 一致。

### F4 · minor · .specrune/tasks/11-23-spec-appendix-inject/design.md:96
Evidence：适用范围表写「research 报告 | 否（不在正文注入路径）」，但实现只排除任务产物——`core/internal/specrune/context.go:854` `if !c.IsArtifact`，而 research 报告经 `implement.jsonl`/`check.jsonl` 注入时同样走 `materializeFile`。新构建二进制实测（/tmp/compprobe）：`.specrune/tasks/probe/research/report.md` 带 `## 附录` → 块内出现指针、附录正文消失，与表里「否」相反。
- R1 open: 改表（承认 research 报告同样切分，理由与 spec 相同）或按 `isResearchDoc` 排除；二者都比现状「表与代码各说各话」好。
- 处置 fixed：design「适用范围」改为「research 报告 | 是（同样经 `materializeFile` 注入，没有单独的排除分支——它不是 `IsArtifact`）」。

### F5 · minor · core/internal/specrune/compile_appendix_test.go:57
Evidence：`if i, j := strings.Index(res.Block, "truncated at"), strings.Index(res.Block, "appendix omitted"); i >= 0 && j < i` —— 该用例正文仅 20 字节，永远不触发 `truncated at`，`i < 0` 使断言恒不执行；`context.go:860-871` 里「正文被截断时指针排在 truncateNotice 之后」与「正文不以 `\n` 结尾时补一个换行」两条逻辑因此无测试（行为本身正确：/tmp/compprobe 用超 24576 字节正文实跑，块尾是 `…truncated at 24576 bytes…]` 换行后紧跟指针）。
- R1 open: 加一个正文超过 `max_file_bytes` 的用例（body 截断 + 附录同时存在），断言 `Index("truncated at") < Index("appendix omitted")` 且指针自成一行。
- 处置 fixed：新增 `TestAppendixPointerAfterTruncateNotice`（4000 行正文 + 附录，断言顺序、指针自成一行、附录正文不进块、账本同时记 `Truncated` 与 `Appendix`）；原用例里那条恒不执行的断言改为注释指向新用例。

### F6 · minor · .specrune/spec/injection-chain.md:63
Evidence：#injection-snapshot 逐条列举快照内容（注入块全文 / 条目清单 / 被裁候选 / 标识），本改动新增的「附录被有意切出、附段级事实」既不是被裁候选也不是条目正文，规范里没有记录；AGENTS.md 规定约定的权威在 `.specrune/spec/`，技能文案与代码注释都不是权威层。`specs --check` 不会因此变红（规范与代码无交叉断言），属于门禁看不见的规范缺口。
- R1 open: 在 req:injection-chain#injection-snapshot 补一句「有意省略（末段附录）记 `entries[].appendix`，与 dropped/truncated 三分」。
- 处置 fixed：`.specrune/spec/injection-chain.md` 的「注入快照」清单新增一条（附录切出记 `appendix{...}`，与「截断」「被裁」三分）；该文件已顶到 24KB，同时删掉一段已退役行内删除线旧文（`~~控制台 API …~~`）腾空间，现 24556 字节。

### F7 · nit · core/internal/specrune/snapshot.go:68
Evidence：`// SnapshotAppendix 是被切出的附录段的段级事实（0-based 无、1-based 全文行号）。` —— 「0-based 无」读不通，本意应是「无 0-based 偏移；行号 1-based、含 frontmatter」。
- R1 open: 改注释措辞。
- 处置 fixed：改为「行号是全文 1-based、含 frontmatter 的绝对行号，不是相对段落的 0-based 偏移」。

### F8 · nit · core/internal/specrune/appendix.go:106
Evidence：`stripHeadingAnchor` 只剥末尾一个 `{#…}`，`## 附录 {#a} {#b}` 不被识别（/tmp/probe 实测 `ref=nil`）。退化输入，不影响现实写法。
- R1 open: 可不修；若要修，循环剥到无 `{#` 为止。
- 处置 fixed：`stripHeadingAnchors` 循环剥完所有尾部 `{#…}`，用例 `TestSplitAppendixStripsRepeatedAnchors`。

### F9 · nit · core/internal/specrune/spectemplates.go:417
Evidence：init 骨架第 5 条只说「a trailing `## 附录` … is cut out on injection」，没说「必须是文件最后一段」。新仓第一次写 spec 就可能把附录写在中间，结果是整份注入 + 一条 warning（不丢内容，但读者会以为约定没生效）。SKILL.md 与 references 都写了 last-section 约束，唯独新仓第一眼看到的骨架没写。
- R1 open: 补半句「as the file's last section」。
- 处置 fixed：骨架第 5 条改为「the file's **last** section」，并补「写在中段则什么都不切、整份注入并告警」。

### F10 · nit · core/internal/specrune/assets/skills/specrune-update-spec/SKILL.md:88
Evidence：边界小节只正面写「history/provenance 进附录」，没有反面写「契约块与验收判据必须留正文」（prd.md:33 R1 原话）；`references/code-spec-shape.md:64-78` 同。把 `spec:req` 块挪进附录后 `specs --check` 仍然绿（校验读全文），只是不再注入，属于「合法但静默失效」的写法。
- R1 open: 加一句禁令（「contract blocks and acceptance criteria stay in the body; a `spec:req` block in the appendix is still checked but never injected」）。
- 处置 fixed：SKILL.md 与 references 各补一句（「合法且静默失效是最坏的组合」），三处副本一致。

### F11 · minor · .specrune/spec/injection-chain.md:72
Evidence：F6 新增的清单条写「与「截断」「被裁」三分，互不覆盖」，但同一次编译里两种事实可同时挂在**同一条** entry 上：`core/internal/specrune/compile_appendix_test.go:202`（`TestAppendixPointerAfterTruncateNotice`）断言 `entry.Truncated && entry.Appendix != nil`（正文超 24576 B + 末尾附录）；R1 已实读的磁盘快照也是同条目 `truncated: true` 与 `appendix:{…}` 并存。规范是权威层，这句话按「互斥」读会被实现直接打脸；`implement.md:29` 自己的定义是「三者互不覆盖（测试断言同一次编译里三者可同时出现且各自清晰）」，搬进规范时丢了「可同时出现」。
- R2 open：改为「三者各自独立、可同时出现：附录切出不等于截断，也不等于被裁」。
- 处置 fixed（R2→R3）：规范改为「；与「截断」「被裁」各自独立、可并存」（`injection-chain.md:72`）；`implement.md` 同步改为「各自独立、可同时出现」。
- R3 verified（2026-11-23）：`injection-chain.md:72` 现文「与「截断」「被裁」各自独立、可并存」与实现一致——`compile_appendix_test.go:229` 断言同一条 entry 同时满足 `entry.Appendix != nil` 与 `entry.Truncated`，本轮单跑 `TestAppendixPointerAfterTruncateNotice` PASS；`implement.md:29` 同口径。文件 24571 B / 上限 24576 B（`config.go:18`、闸门 `speccheck_gate_test.go:195`），闸门绿；其余 52 份 spec 最大 24570 B，无一份超限。

### F12 · minor · .specrune/tasks/11-23-spec-appendix-inject/design.md:30（另 :36、:75、implement.md:29）
Evidence：F1/F2 的修复把解析统一成 `core/internal/specrune/appendix.go:13` 的 `^ {0,3}(#{1,6})(?:[ \t]+(.*))?$`（≤3 空格缩进、制表符、1–6 级），但任务产物仍写旧口径：`design.md:30` 命中正则 `^##\s+(附录|appendix)(\s*[:：].*)?$`（不认缩进），`:36` 终止判据写 `^# ` / `^## `（不认制表符与缩进）——正是 F1 指出的「两处对标题定义不一致」的原文；`:75` 与 `implement.md:29` 仍说 `Reason` 取 `appendix-deferred | appendix-not-trailing`，而 `core/internal/specrune/snapshot.go:70` 的注释与实现都只写 `appendix-deferred`（未切分只发 warning、不挂事实；探针实测中段附录条目 `appendix=nil`）。照 design 重做会原样复现 F1。
- R2 open：`:30`/`:36` 改成与 `atxHeading` 同口径；`:75` 与 `implement.md:29` 收成单值 `appendix-deferred`。
- 处置 fixed（R2→R3）：`design.md:30` 改为「CommonMark ATX 标题（≤3 空格缩进 + 1-6 个 `#` + 空格/制表符）」+ 标题名正则；`:36` 改为「层级 ≤2 的标题，判定与识别用同一个 ATX 解析」；`:75` 与 `implement.md:29` 收成单值 `appendix-deferred`（未切分只发 warning）。
- R3 verified（2026-11-23）：`design.md:30`（≤3 空格缩进 + 1-6 个 `#` + 空格/制表符、「4 空格缩进是代码块」）、`:36`（终止与识别同一个 ATX 解析、层级 ≤2、`###`/`---` 不终止）、`:75` 与 `implement.md:29`（`Reason` 单值 `appendix-deferred`）逐条对上 `appendix.go:13`/`:39`/`:50`/`:69` 与 `snapshot.go:70-76`；全仓 `appendix-not-trailing` 只作为 warning 字符串出现（`appendix.go:51` + 两处文案），从不写进 `Reason`。照 design 重实现会落回同一套判据，F1 不会复现（另见本轮变异 ② ）。未钉住的两条分支记 F15。

### F13 · nit · .specrune/spec/injection-chain.md:79
Evidence：F6 的处置删掉行内退役句（`~~控制台 API 支持读取任意两份快照…~~`）腾出 133 B——删法**没有越界**：`index.md:24` 明写「历史留在 git，不留在这里：退役的契约正文删掉」，`spec-health` 的退役块预算也鼓励压缩，被删内容是已退役且已被「已改写（v0.4.0…）」取代的叙述，不构成现行承诺。副作用是留下的句子以「**已改写（v0.4.0，控制台删除）**：」起头，主语随删除消失；同文件 `:220` 还保留着同构的 `~~…~~ **已改写（2026-09-27）**` 写法 ⇒ 同一文件两种口径。
- R2 open（可选）：把「已改写」改成「快照读取已改写」，+12 B（24556 → 24568 B），仍在 `DefaultContextInjectionMaxFileBytes=24576`（`core/internal/specrune/config.go:18`；闸门 `core/internal/specrune/speccheck_gate_test.go:195`）之内。
- 处置 fixed（R2→R3）：改为「**快照读取已改写（v0.4.0，控制台删除）**」；同批改动后全文件 24571 B（余 5 B）。
- R3 verified（2026-11-23）：`injection-chain.md:79` 现文「**快照读取已改写（v0.4.0，控制台删除）**：任意两份快照的读取与 diff 由…承担」——主语「快照读取」在场，句子成立；`git diff HEAD` 显示整段由「行内删除线旧文 + 新句」换成单句，符合 `index.md:24`「退役的契约正文删掉」。同文件 `:220` 保留删除线是因为改写句仍指向前文（「断言方向反转」），两种形态各自自洽、不冲突。24571 B，闸门绿。

### F14 · nit · core/internal/specrune/appendix_test.go:184
Evidence：F2 的放宽（`^ {0,3}`）没有反向用例。在 /tmp 变异副本里把 `appendix.go:13` 的 `{0,3}` 改成 `{0,4}`，`go test -run 'TestSplitAppendix|TestAppendix' ./internal/specrune` 仍 27 全绿 ⇒「四空格缩进 = 代码块」这条边界没有任何测试钉住。当前行为正确（探针：`headingOf("    ## 附录")` 不命中；端到端 `    ## 附录` 整份注入）。
- R2 open：补负向用例（`    ## 附录` 不切分、`    ## 后记` 不终止）。
- 处置 fixed（R2→R3）：`TestSplitAppendixTerminatorSharesHeadingRule` 加两个反向子用例（四空格附录不切分、四空格后续标题不终止），并重构成 `wantSplit bool` 字段（原写法靠 `want==""` 推断「应切分」，加反向用例后会误判）。
- R3 verified（2026-11-23）：/tmp 副本实做三处变异后跑 `go test -run 'TestSplitAppendix|TestAppendix' ./internal/specrune`：① `{0,3}`→`{0,4}` → 3 failed（`四空格缩进的附录是代码块而非标题` 的 body 被切成 `"# 规范\n\n"`；`四空格缩进的后续标题不终止` 报 `appendix-not-trailing`）；② 终止判据回 `HasPrefix("# "/"## ")` → 2 failed（`制表符分隔的后续标题`、`缩进三空格的后续标题` 变成静默切分、warning 为空）；③ `stripHeadingAnchors` 改单次剥离 → `TestSplitAppendixStripsRepeatedAnchors` failed（`ref=<nil>`）。四个正向 + 两个反向子用例各自都能抓到变异，`wantSplit bool` 重构后没有恒真/恒假子用例。

### F15 · minor · core/internal/specrune/appendix_test.go:186

Evidence：`design.md:30` 把「层级为 2」写成硬规则、`:37` 另申明「`---` 分隔线不算终止」，但这两条分支都没有测试钉住。`/tmp/r3mut` 变异验证：① `appendix.go:39` 的 `level == 2` 改成 `level >= 2`（`### 附录` 也会被识别）→ `TestSplitAppendix|TestAppendix` 29 个用例全绿；② `appendix.go:50` 终止循环前插一句 `if l := lineText(data, starts[j]); l == "---" { return data, nil, "appendix-not-trailing" }` → 仍全绿。全仓 `grep -rn "### 附录"` 零命中，确认无用例覆盖 `###`/`#` 附录与 `---` 终止。当前行为正确（R1 探针实测 `### 附录` 不识别、附录后 `---` 不终止），且方向安全（误判的后果是多注入而非丢契约），故不阻塞本任务。
- R3 deferred：建议在 `TestSplitAppendixTerminatorSharesHeadingRule` 或 `TestSplitAppendixShapes` 补两条子用例——`### 附录`（及 `# 附录`）不切分；`# 规范\n\n## 附录\n\nx\n\n---\n\ny\n` 仍切分（`---` 不终止）。与 F14 同类（missing edge test），一次编辑即可，但改测试要新开一轮复核，本轮按「收尾轮只验 F11–F14」的边界不动它。

## Rounds

### Round 1 — 2026-11-23
Diff: working tree vs HEAD (`5f4d17c`)，11 改 3 新增
Reviewer: specrune-check（inline，本会话无子代理派发工具）
Candidate: red
New: F1–F10
Verified: prd 验收标准 1、2、3、4 通过（证据见下）；第 5 条部分通过（文案已写、三处副本一致、门禁绿，但 F3/F9/F10 说明措辞不足）
Notes：
- 已排除的怀疑（不再复查）：① 预算降级分支不会造「声称汇报了但指针没进块」的错账——`context.go:889-895` 在清空 `appendix` 之后才走索引行/丢弃两条返回，实测 `--budget 190` 时块内无指针、快照该条目**无** `appendix` 键、`warnings` 含 `appendix pointer dropped: budget exhausted: …`；② `Appendix`/`Truncated`/`dropped` 三者互不覆盖，实测超 24576 字节的 spec 在磁盘快照里同时是 `truncated: true` 与 `appendix: {startLine:3004,endLine:3006,bytes:21,reason:"appendix-deferred"}`，`dropped` 为 `null`；③ `TestAppendixPointerDegradesWhenBudgetTight` 的 `budget := len(full.Block) - (end + 1)` 恰好等于「去掉指针的整块字节数」，算式正确，不是偶然值；④ `--check` 从未跳过附录（speccheck.go 零改动，`git status` 可证）；⑤ 无附录文件的注入确实逐字节不变（旧二进制与新构建二进制对 9 种形态输出完全相同）。

### Round 2 — 2026-11-23
Diff: working tree vs HEAD (`5f4d17c`)，12 改 3 新增（与 R1 同一工作树）
Reviewer: specrune-check（inline，本会话无子代理派发工具）
Candidate: red
Verified: F1–F10 全部 `verified`（逐条证据见文末「Round 2 复核证据」）；R1 的处置全部成立，代码侧没有引入新缺陷
New: F11（minor）、F12（minor）、F13（nit）、F14（nit）
Must-fix（再修一轮）：F11、F12；F13、F14 建议同一次编辑顺手做
Notes：R1 的五条「已排除的怀疑」本轮抽样复验未翻案（预算降级分支、三者共存、逐字节不变）

### Round 3 — 2026-11-23（收尾轮）
Diff: working tree vs HEAD (`5f4d17c`)，13 改 3 新增（与 R1/R2 同一工作树，仍未提交）
Reviewer: specrune-check（inline，本会话无子代理派发工具）
Candidate: green
Verified: F11、F12、F13、F14
New: F15（minor，已 deferred，不阻塞）
Notes：只做窄复核（F11–F14 的 fixed 是否成立、前 10 条是否回退）；逐条证据、命令与变异记录见文末「## Round 3 复核证据（2026-11-23）」。

## 命令与真实结果（本轮实跑）

| 命令 | 结果 |
| --- | --- |
| `./bin/specrune_v0.11.2_linux_amd64 context compile --role check --task 11-23-spec-appendix-inject --json` | 成功，`context` 35 205 字符（评审依据，落 /tmp/ctx.md） |
| `go test -count=1 -timeout 500s ./...`（core/） | rc=0，全绿（cli 16.4s / specrune 12.7s / mem 1.1s / ui 0.1s，其余 no test files） |
| `go test -count=1 -run 'TestSplitAppendix…\|TestAppendix…\|TestNoAppendix…' ./internal/specrune` | rc=0 |
| `go test -run 'TestSkillCopiesMatchEmbeddedSourceEverywhere\|TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource\|TestSpecCheckGateIsGreen\|TestSpecCheckGateRepoGoCommentsAreGreen' ./internal/specrune` | `4 passed` |
| `gofmt -l .`（core/） | 无输出 |
| `go vet ./...`（core/） | 无输出，rc=0 |
| `golangci-lint run ./...`（core/） | `0 issues.` |
| `./bin/specrune_v0.11.2_linux_amd64 specs --check` | rc=0，`规格引用校验通过`；53 文件 / 691.7 KB / 10391 行，最大 storage-guidelines.md 24.0 KB |
| `go build -o /tmp/specrune_new ./cmd/specrune` + `context compile --role implement --task probe --repo /tmp/compprobe --json` | 块内只有正文 + 指针 `[SpecRune: appendix omitted (lines 5-7, 32 bytes) — read …:5-7 when needed]`，附录正文不出现 |
| 同上，正文 3 000 行（超 24576） | 块尾 `…truncated at 24576 bytes…]` + 换行 + 指针；磁盘快照条目 `truncated: true` 且带 `appendix` |
| 同上，`--budget 190 / 150` | 指针被弃、正文照旧、`warnings` 含 `appendix pointer dropped: budget exhausted: …`，快照条目无 `appendix` 键 |
| 旧二进制 vs 新二进制对 9 种无附录形态（普通 / 围栏 / 无尾换行 / CRLF / `### 附录` / `## 附录怎么用` / 空文件 / `~~~` 围栏 / 未闭合围栏）同仓编译 | `context` 字符串完全相同，`warnings` 均为空 ⇒ R5 逐字节不变成立 |
| /tmp/specprobe2：向 `.specrune/spec/backend/quality-guidelines.md` 追加 `## 附录` + 坏锚点 + 坏路径，`specs --check --json` | rc=1，附录所在行（311）同时报 `anchor-ref` 与 `path-ref` ⇒ 附录不是校验盲区 |
| /tmp/probe：直接调 `splitAppendix` 跑 26 种边界形态 | 结果见 F1/F2/F8；其余（无尾换行 / CRLF / frontmatter 行号 / 空文件 / BOM / 附录后 `---` / 附录后 `###` / 围栏内标题 / 两个附录只切最后一个 / `## 附录怎么用` / `### 附录`）均符合设计预期 |
| `md5sum` 三处技能副本 | SKILL.md 三份同为 `3747a712…`，references/code-spec-shape.md 三份同为 `028bef86…` ⇒ 副本一致 |

补充：本轮全量 `go test ./...` 首次挂住 >5 分钟未出结果，`pgrep` 发现同一仓库另有一个并行 `go test ./...` 进程（193183）在跑，判断为 build cache 竞争而非代码问题；杀掉后分跑 + 重跑全量均绿。`./bin/specrune_v0.11.2_linux_amd64` 是改动前构建的二进制（用它编译仍会注入附录正文），端到端新行为验证一律用 `go build` 出的 /tmp/specrune_new。

## 无法验证 / 未做

- **真实收益未验证**：本仓 `.specrune/spec/` 目前 0 份文件含 `## 附录`（grep 无命中），无法用真实规范证明「体积下降、注入变快」；prd Out of Scope 也明确不含搬迁本仓 spec。只能证明机制成立。
- **体积统计口径未一并调整**：`specs --check` 的树体积按整文件字节算，附录（不注入的部分）仍计入；`spec-health.md:42` 声明该数字「只报告、不设闸门」，故不构成 finding，但读者若把该数字当注入成本会被误导（本任务 Out of Scope 不含段落级预算）。
- **未验证子代理实际收到的上下文**：本会话没有派发工具，无法用真实子代理回指 `snapshotId` 验证；快照是在编译成功处直接读磁盘 JSON 核对的。
- **未审 5 分钟超时那次实现代理的中间产物**：其无最终报告，只按当前工作树评审。

## Round 2 复核证据（2026-11-23）

### 逐条复核

| Finding | 状态 | 本轮证据 |
| --- | --- | --- |
| F1 | verified | `atxHeading`/`headingOf` 共享解析（`core/internal/specrune/appendix.go:13,107`）；探针：`##\t后记`、`   ## 后记` 均终止并告警，`#` 单行终止，`####### 七` 不终止（继续切分），`##附录` 不识别；变异回旧的 `HasPrefix("# "/"## ")` 终止逻辑 → `TestSplitAppendixTerminatorSharesHeadingRule` 两个子用例红 |
| F2 | verified | 探针：`  ## 附录`/`##\t附录` 被切分；`    ## 附录`（四空格代码块）、`\t## 附录`（制表符缩进）不识别；端到端 `v3-indent` 出指针、`v4-4sp` 整份注入。测试缺口另记 F14 |
| F3 | verified | 三副本 md5 一致（SKILL.md `db743cb4…` ×3、code-spec-shape.md `f9d16d7b…` ×3），语义与实现一致（`{#anchor}`、`：`/`:` 子标题、围栏内是示例、`## 附录怎么用` 无分隔符不算）；`TestSkillCopiesMatchEmbeddedSourceEverywhere` 绿 |
| F4 | verified | design.md:96 改为「是」；`IsArtifact` 只在 `core/internal/specrune/context.go:719`（prd/design/implement）置位；探针：`.specrune/tasks/resprobe/research/report.md` 带附录 → entry `appendix{5,7,19,appendix-deferred}` |
| F5 | verified | `compile_appendix_test.go:202` 新增用例；变异删掉「指针前补换行」→ 该用例红（`指针必须自成一行，实际前缀尾部 "or the full content]"`，说明 truncateNotice 真的被触发）；原用例恒不执行的断言已改为注释（`:42`） |
| F6 | verified | `.specrune/spec/injection-chain.md:72` 新增条目，键名与实现一致；删法判为合规（`index.md:24`），副作用另记 F13；新增句的「互不覆盖」措辞另记 F11 |
| F7 | verified | `core/internal/specrune/snapshot.go:69-70` 已改为「全文 1-based、含 frontmatter 的绝对行号，不是相对段落的 0-based 偏移」 |
| F8 | verified | `stripHeadingAnchors` 循环（`appendix.go:116`）；探针 `## 附录 {#a} {#b}`、`## 附录{#a}`、`## 附录 {#}` 全部识别；变异回单次剥离 → `TestSplitAppendixStripsRepeatedAnchors` 红 |
| F9 | verified | init 实跑骨架（`/tmp/r2init`）第 5 条含「the file's **last** section」与「中段则整份注入 + 告警」；`spectemplates.go:416` |
| F10 | verified | SKILL.md:104 与 references:80 各有「contract stays in the body」一句（含 `spec:req`/断言围栏移入附录仍查但不注入，合法且静默失效），三副本一致 |

### Round 2 实际跑过的命令

| 命令 | 结果 |
| --- | --- |
| `./bin/specrune_v0.11.2_linux_amd64 context compile --role check --task 11-23-spec-appendix-inject --json` | rc=0，`context` 35 249 字符，落 `/tmp/ctx.md` |
| `cd core && CGO_ENABLED=0 go build -trimpath -o /tmp/specrune_r2 ./cmd/specrune` | rc=0 |
| `go test -count=1 -timeout 900s ./...`（core/，后台跑一次，未并发） | rc=0 全绿（cli 17.1s / specrune 13.1s / mem 0.9s / ui 0.07s） |
| `go test -count=1 -run 'TestSplitAppendix\|TestAppendix\|TestNoAppendixBytesUnchanged' ./internal/specrune` | 28 passed |
| `go test -count=1 -run 'TestSkillCopiesMatchEmbeddedSourceEverywhere\|TestSpecCheckGate' ./internal/specrune` | 14 passed |
| `gofmt -l .`（core/） | 无输出 |
| `go vet ./...`（core/） | rc=0 |
| `golangci-lint run ./...`（core/） | `0 issues.` |
| `/tmp/specrune_r2 specs --check` | rc=0，53 文件 / 691.7 KB / 10392 行（退役块 77 行，最大 storage-guidelines.md 24.0 KB） |
| 旧二进制 vs 新二进制，同仓（`/tmp/r2repo`）10 种形态 `context compile --json` | 只有 4 处差异且都是本任务的目的行为：v2 基本附录、v3 缩进附录（F2）、v7 重复 anchor（F8）、v10 七井号后无终止（F1 口径）；v1/v4/v6/v9 逐字节相同；v5/v8 中段附录块内容相同、仅新增 `appendix-not-trailing` 告警 |
| 旧二进制 vs 新二进制，真实仓库 `context compile --role implement/check --task 11-23-spec-appendix-inject --json` | `context` 逐字节相同（53 297 / 35 249 字符），warnings 均空 ⇒ R5 在真实数据上成立 |
| `-overlay` 探针（不改仓库）：`splitAppendix` 16 种形态 + `headingOf` 18 种形态 + 端到端 10 文件 | 见 F1/F2/F8 证据；另验证 research 报告被切分（F4）、纯附录文件块形状（`=== header ===` + 指针，无空行）、列表续行内 `  ## 附录` 被当附录（CommonMark 下也算标题，不算缺陷） |
| `/tmp/r2mut` 变异副本四处：①终止判据回旧 `HasPrefix` ②删指针前换行 ③锚点单次剥离 ④`{0,3}`→`{0,4}` | ①②③ 对应用例变红；④ 仍全绿 ⇒ F14 |
| `/tmp/r2sp2` 全仓副本：向 `backend/quality-guidelines.md` 末尾追加 `## 附录` + 坏锚点 + 坏路径 | `specs --check --json` rc=1，第 311 行报 `anchor-ref: req:scope#history-only`（真错误）；坏路径按 gitignore 规则落 `path-example`（非硬错误口径），附录不是校验盲区 |
| `md5sum` 三处技能副本 | 两份文件各三份同一 md5 |
| `/tmp/specrune_r2 init --developer Probe --type backend` | rc=0，骨架第 5 条按预期渲染 |
| `git show HEAD:.specrune/spec/injection-chain.md \| wc -c` | 24 500 B；新增条目 189 B ⇒ 不删就 24 689 B，超 24 576 B 闸门 113 B；删行省 133 B，现 24 556 B |

### 其他观察（不计 finding）

- 包内现在有三套标题口径：`appendix.go:13` 的 `atxHeading`（CommonMark 式）、`speccheck.go:829` 的 `headingLevel`（`## `–`#### `，只认空格）、`ops.go` 的 `sectionHeading`。F1 只统一了「附录识别 ↔ 终止判定」这一对；`consistency.md:80` 为围栏状态机立过「单一状态机」的先例，标题解析同理，但收敛它们会动 `--check` 的口径，超出本任务范围——记在这里，避免下次又从零写第四个。
- `context.go:910/924` 两个预算降级分支里的 `Appendix: appendix` 实际恒为 nil（指针放不下时 `:893` 已把它清空），属防御性死赋值；不影响账本正确性。

## Round 3 复核证据（2026-11-23）
Diff: working tree vs HEAD (`5f4d17c`)，13 改 3 新增（与 R1/R2 同一工作树，仍未提交）
Reviewer: specrune-check（inline，本会话无子代理派发工具；本段由检查代理直接写入）
Candidate: green
Verified: F11、F12、F13、F14 全部 `verified`（证据见各条 R3 行）
New: F15（minor，已 deferred，不阻塞）
Notes：
- 本轮是窄复核：只判「F11–F14 的 fixed 是否成立」+「这四处修复没有把 F1–F10 弄回去」，未重开整场评审、也未新增范围外标准。
- F1–F10 的 R2 结论抽样复验未翻案：`TestSplitAppendixShapes`、`TestSplitAppendixAcceptsSubtitle`、`TestSplitAppendixStripsRepeatedAnchors`、`TestAppendixPointerAfterTruncateNotice` 全绿；技能三副本与 `TestSkillCopiesMatchEmbeddedSourceEverywhere` 绿；规范闸门 `TestSpecCheckGateSpecFilesFitMaxFileBytes` 绿。
- `go test ./...` 全程单进程跑完一次（未并发），rc=0。
- 工作树未被本轮改动：`git status --porcelain` 与开工时逐行一致；唯一写入是本文件。
- 观察（不计 finding）：`.specrune/spec/` 已有 6 份文件落在 24559–24571 B，距 24576 B 上限只剩 5–17 B。本轮只要求不超限（已满足），但下次往其中任一份加一行就先撞闸门——建议要动这类文件时先腾空间，而不是临场删句（F13 的副作用就是这么来的）。

### 命令与真实结果（Round 3 实跑）

| 命令 | 结果 |
| --- | --- |
| `./bin/specrune_v0.11.2_linux_amd64 context compile --role check --task 11-23-spec-appendix-inject --json` | rc=0，`context` 62 314 字符（落 `/tmp/ctx_r3.md`） |
| `go test -count=1 -timeout 900s ./...`（core/，单进程） | rc=0 全绿（cli 20.0s / specrune 12.8s / mem 0.9s / ui 0.07s） |
| `go test -count=1 -v -run 'TestAppendixPointerAfterTruncateNotice\|TestSplitAppendixTerminatorSharesHeadingRule\|TestSplitAppendixStripsRepeatedAnchors' ./internal/specrune` | 3 个顶层用例全 PASS（含 6 个子用例） |
| `go test -count=1 -run 'TestSpecCheckGateSpecFilesFitMaxFileBytes\|TestSkillCopiesMatchEmbeddedSourceEverywhere\|TestSpecCheckGateIsGreen' ./internal/specrune` | 4 passed |
| `gofmt -l .`（core/） | 无输出 |
| `go vet ./...`（core/） | rc=0，无输出 |
| `/usr/sbin/golangci-lint run ./...`（core/） | `0 issues.` |
| `./bin/specrune_v0.11.2_linux_amd64 specs --check` | rc=0，`规格引用校验通过`；53 文件 / 691.7 KB / 10392 行（退役块 77 行），最大 `.specrune/spec/injection-chain.md` 24.0 KB |
| `wc -c .specrune/spec/*.md .specrune/spec/*/*.md` | 最大 24571 B（injection-chain.md），次之 24570（storage-guidelines.md）/ 24567 / 24559 / 24435 / 24417，全部 ≤ 24576 |
| `/tmp/r3mut`（真实仓库 `core/{go.mod,go.sum,internal,cmd}` 的副本）变异 ①`{0,3}`→`{0,4}` | 3 failed（两个四空格反向子用例 + 父用例） |
| `/tmp/r3mut` 变异 ②终止判据回 `HasPrefix("# "/"## ")` | 2 failed（制表符 / 三空格缩进的后续标题） |
| `/tmp/r3mut` 变异 ③`stripHeadingAnchors` 单次剥离 | 1 failed（`TestSplitAppendixStripsRepeatedAnchors`） |
| `/tmp/r3mut` 变异 ④`level == 2`→`level >= 2` | 29 passed ⇒ F15 |
| `/tmp/r3mut` 变异 ⑤终止循环加 `l == "---"` | 全绿 ⇒ F15 |
| 变异后 `cp /tmp/appendix.orig.go` 还原再跑 | 29 passed，证明变异是唯一变量 |

结论：F11–F14 的「fixed」全部成立，前 10 条没有回退，无新增 blocker/major。**Candidate: green**——这个工作树可以直接提交。

### F15 · 处置（Round 3 之后，主会话补测试，未新开评审轮）

F15 指出的两条分支已在 `core/internal/specrune/appendix_test.go` 的 `TestSplitAppendixTerminatorSharesHeadingRule` 里补成子用例，并 **实做变异验证**（/tmp 副本，真实仓库未动）：

| 新子用例 | 钉住的行为 | 对应变异 | 结果 |
| --- | --- | --- | --- |
| `三级标题不算附录` | `appendix.go:39` 认的是 `level == 2` | `level == 2` → `level >= 2` | 红（`body="# 规范\n\n正文\n\n" ref=&{StartLine:5 …}`） |
| `附录后的分隔线不终止` | `---` 不属于「还有正文」 | 终止循环加 `if strings.TrimSpace(line) == "---"` | 红（`得到 "appendix-not-trailing" 期望 ""`） |
| `附录后的一级标题终止切分` | `level <= 2` 的上界确实生效 | —（回归保护） | 绿 |

补完后重跑：`go test -count=1 -timeout 900s ./...`（core/，`/tmp/specrune-test9.log`）rc=0 全绿（cli 16.7s / specrune 12.1s / mem 1.1s / ui 0.08s）、`gofmt -l .` 空、`go vet ./...` 干净、`golangci-lint run ./...` `0 issues.`。

结论：F15 关闭，不是 deferred——只动测试，未改产品代码，故不需要第四轮 full check（Round 3 判定的 green 结论不受影响：新增用例在未变异的工作树上全绿）。
