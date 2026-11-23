# Review ledger

## Findings

### F1 · minor · core/internal/specrune/session.go:668-669
Evidence: `AddSession` 的函数注释仍写「同 session 已存在的记录被覆盖（沿用原 id 与 created）而非新写一条」。本次改动把同函数内的行内注释（`session.go:729`）改成了「同 session 的 Pending 记录覆盖（Completed 记录不动）」，但函数头注释没同步，两处对同一行为给出相反描述。对应 R1 / R5 的同步要求。
- R1 open: 改为「同 session 的 **Pending** 记录被覆盖…；Completed 记录不动，另写一条」。
- R2 verified: `session.go:669-670` 函数头注释已改为「同 session 的 Pending 记录被覆盖（沿用原 id 与 created）而非新写一条；同 session 的 Completed 记录不动」，与 `:730` 行内注释一致。

### F2 · minor · core/internal/specrune/session.go:98-99
Evidence: `SessionRecordOptions.IdempotencyKey` 字段注释仍写「幂等键用于跨会话识别「同一笔记录」」——这正是 R4 要求从帮助文案里去掉的那句承诺（`git grep` 证实幂等键只写不查：`session.go:767` 写入，`sessionrecord.go:209-210` 渲染，无任何读取方）。R4/Deliverables 只点名 `core/internal/cli/session.go:118`，所以 R4 本身已满足；但同一句假话留在 Go doc 里，读源码的人仍会被误导。
- R1 open: 删去「幂等键用于跨会话识别「同一笔记录」」，与 `cli/session.go:118` 对齐为「随记录持久化，不参与收敛」。
- R2 verified: `session.go:99-100` 改为「它不参与重试收敛——收敛只按 `session` 标识且仅覆盖 Pending 记录」；「同一笔记录」字样在 Go 源 / 技能 / 规格 / README 中 `grep` 0 命中。

### F3 · minor · core/internal/specrune/sessionrecord.go:315-316
Evidence: `sessionRecordOlder` 的 `case okA != okB: return !okA`（只有一边 `created` 能解析时无 created 者视为更旧）没有任何测试覆盖。变异验证：把 `return !okA` 改成 `return okA` 后 `go test -run 'TestAddSession|TestFindSessionRecordBySession'` **全绿**（其余三种变异都被拦下，见 Round 1 Notes）。现有用例里所有记录的 `created` 都可解析。
- R1 open: 在 `TestFindSessionRecordBySession` 补一组：同 session 两条 Pending，一条 `created` 置空（或乱码）、一条正常，断言命中正常那条（「取最新」= 有 created 者更新）。
- R2 verified: `sessionrecord_test.go:202-212` 补 sess-e（一边 `created` 空）/ sess-f（一边 `created` 乱码）两组，断言可解析的那条为最新。变异 `return !okA` → `return okA` 现在 `TestFindSessionRecordBySession` FAIL（`:208`、`:211` 两条断言都红）；结果与文件遍历顺序无关（`sessionRecordFiles` 按名升序，两种顺序推演均命中同一条）。

### F4 · nit · core/internal/specrune/session.go:25
Evidence: 文件头约束 2 写「重跑同一条命令覆盖同一条记录，而不是写下第二条」。改动后只对 Pending 记录成立；若中断发生在提交成功之后，重跑会另写一条。建议加「未完成（Pending）的」限定词。
- R1 open: 可选。
- R2 verified: `session.go:25-26` 加了「未完成（Pending）的」限定并补「已完成的记录不动」。

### F5 · nit · core/internal/specrune/sessionrecord.go:305
Evidence: 注释称判据「与读侧 timelineItemLess 同构」，但 `timeline.go:166` 的平局键是 `rec.ID`，本函数（`:318`）用的是文件名。对规范的 `<id>.md` 两者等价，手改过文件名时分叉。PRD R2 明确要求「再按文件名」，行为正确，只是注释把「同构」说满了。
- R1 open: 把「同构」改成「对齐（平局键按 PRD 用文件名）」即可。
- R2 verified: `sessionrecord.go:305-307` 「同构」改「对齐」，并点明读侧平局键是 `rec.ID`（`timeline.go:138` / `:166` 已核实）、写侧按 PRD 用文件名。

### F6 · nit · core/internal/cli/session.go:102
Evidence: 帮助段落写「同 session **上一条**记录还是 Pending …时覆盖那一条」，规格（`sessions-memory.md:257`）与 R2 写的是「已有 Pending 记录（多条取最新）」。正常写入流下 Pending 必然是最近落盘的那条，所以两种说法在实践里一致；但「上一条」容易让人以为只检查最新一条。建议与规格措辞对齐。
- R1 open: 可选。
- R2 verified: `cli/session.go:102-103` 改为「同 session 已有 Pending 记录（…，多条取最新）时覆盖那一条」，与规格 `sessions-memory.md:257` 措辞一致。

### F7 · nit · core/internal/cli/session.go:118
Evidence: `--idempotency-key` 一行约 104 列，邻近选项（`cli/session.go:109-110` 的 `--commit-subject`）按 ~80 列折行并用续行缩进。仓内没有帮助文本宽度测试，纯外观。
- R1 open: 可选，按 `--commit-subject` 的样式折成两行。
- R2 verified: `cli/session.go:118-119` 折成两行，续行缩进 30 列与 `--commit-subject`（`:109-110`）一致；首行 104 → 82 列。

### F8 · nit · core/internal/specrune/session_add_test.go:157-181
Evidence: AC2 写「标题 / 正文更新」，`TestAddSessionConvergesToPendingRecord` 只断言 `Title`；它传了 `Summary: "这次提交进去了。"` 却没在磁盘上核对（`parseSessionRecord` 不填 Summary）。可加一句 `strings.Contains(raw, "这次提交进去了。")`。另：`writeRecord` 用 `os.WriteFile` 写 LF，而真实落盘走 `WriteTextHostNewline`（Windows 为 CRLF）；CRLF 解析已由 `sessionrecord_test.go:97-105` 单独覆盖，不构成缺口，只是测试夹具与真实字节形态略有出入。
- R1 open: 可选。
- R2 verified: `session_add_test.go:179-185` 补 `strings.Contains(string(raw), "这次提交进去了。")`；首条记录「在途」没有 Summary，该文本只能来自第二次写入，断言非空洞。

### F9 · nit · core/internal/cli/session.go:102-103
Evidence: 括注「已落盘但提交被挡住」只覆盖 `CommitOutcomeBlocked`；规格 `sessions-memory.md:262` 写的是「自动提交被 gitignore 挡住**或失败**」，代码 `session.go:817` 对 Blocked 与 Failed 两种结局都改写 Pending。`5f3c937` 原文「已落盘但未提交」两者都覆盖，fix pass 收口 F6 时顺手改窄了。操作条件「已有 Pending 记录」本身正确，只是括注不全。
- R2 open: 可选，「提交被挡住」→「提交未完成」即可。

## Rounds

### Round 1 — 2026-11-23
Diff: `git diff master...HEAD`（merge-base `47ff0d6`；commits `ebeef64` plan、`5f3c937` fix；10 files, +326/-40）
Reviewer: specrune-check（inline，只读；本轮未改任何代码/规格/任务产物，唯一写入是本文件）
Candidate: yellow
Verdict: (由主会话记录)
New: F1, F2, F3, F4, F5, F6, F7, F8
Verified: none（首轮）
Notes:
- **无 blocker / major。** R1–R5、AC1–AC5 逐项核对通过：
  - R1 `sessionrecord.go:293`；R2 `:296` + `sessionRecordOlder` `:307-319`；R3 `session.go:786-788` 条件未动，`exists` 现在只表示「命中 Pending」；R4 `cli/session.go:118`；R5 `sessions-memory.md:257-259`。
  - AC1 `TestAddSessionCompletedRecordIsNotOverwritten`；AC2 `TestAddSessionConvergesToPendingRecord`；AC3 `TestAddSessionConvergesOnlyToPendingRecord`（Pending 比 Completed 旧/新两种摆法）+ `TestFindSessionRecordBySession` sess-b；AC4 第三段保留在 `TestAddSessionCompletedRecordIsNotOverwritten`（原 `TestAddSessionConvergesBySession` 改名）；AC5 见下。
- **(a) `rec.Status` 比对不会漏掉真实 Pending**：`renderSessionRecord` 用常量 `sessionRecordStatusPending` 写 `status: Pending`（`session.go:820-822` 的 Pending 改写）；`parseSessionRecordFrontmatter` 按首个 `:` 切分后 `TrimSpace`，CRLF 经 `PyReadLines`（`session.go:171-172`）先归一，`status: Pending\r` 也回到 `"Pending"`；正文无 `### Status`，回退分支不参与。`parseSessionRecordTime` 返回值类型 `(time.Time, bool)`，无指针，`ta/tb` 只在 `okA && okB` 时使用——不存在 nil 解引用。
- **(b) 无其他调用方依赖旧「覆盖 Completed」语义**：`findSessionRecordBySession` 全仓唯一生产调用点 `session.go:730`；`Resumed` 只在 `session.go:801` 赋值、测试里读取，`core/internal/cli/session.go:327-346` 与 `core/internal/ipc/methods.go` 都不消费它；CLI 输出文案（`:345`）不含覆盖语义；`printCommitCheckpoint`（`session.go:659`）只在刚改写为 Pending 后打印，仍为真。
- **(c) 三处文案**：`cli/session.go:102-103` 真实（F6 措辞建议）；`:118` 真实（F7 折行建议）；规格 `:257-259` 真实、与 R1/R2 一致。另发现 Go doc 里两处过时句子（F1、F2）。
- **(d) 规格文件**：`git diff master...HEAD -- .specrune/spec/sessions-memory.md` 仅 1 个 hunk（`@@ -254,8 +254,9 @@`，覆盖 254-262 行）；`## 附录` 在 `:374`，未被触及；`git ls-files --eol` → `i/lf w/lf`，工作树 0 个 CR 字节；仓内无 `.gitattributes`。
- **(e) 变异验证**（在 `%TEMP%` 的 `core/` 副本上做，仓库未动，副本已删）：
  1. 删掉 `|| rec.Status != sessionRecordStatusPending` → `TestAddSessionCompletedRecordIsNotOverwritten`、`TestAddSessionConvergesOnlyToPendingRecord/Pending_比_Completed_旧`、`TestFindSessionRecordBySession` 三处 FAIL ✅
  2. `sessionRecordOlder` 恒 `false`（不取最新）→ `TestFindSessionRecordBySession` FAIL（sess-c/sess-d）✅
  3. `return !okA` → `return okA` → **全绿**（缺口，即 F3）❌
  4. 文件名平局键 `<` → `>` → `TestFindSessionRecordBySession` FAIL（sess-d）✅
- **项目检查**：`go test ./internal/specrune/ -count=1` 仅 3 个既有 `TestDoctorSharedCLI*` 失败（doctor_cli_test.go，Windows 路径 JSON 转义，与本任务无关；`git diff master...HEAD | grep -ci doctor` = 0）；`go test ./internal/cli/` 全绿；`gofmt -l` 无输出；`go vet` 无输出；`specrune specs --check` 通过。
- **设计边界（非 finding，PRD 决策记录已评估）**：同 session 下若挂着一条任务 A 的 Pending，接着在同一进程收尾任务 B，B 的内容仍会覆盖 A 那条 Pending（收敛键仍只有 session）。PRD 已否决 session+task 做键的方案，此处仅留痕。
- **Candidate 说明**：按 specrune-review 的二值规则，F1–F3 为 minor 且 open → 在它们被修复（下一轮 verified）或由主会话 deferred 之前不能记 green。三者都是一行注释 / 一个用例的机械改动，建议主会话安排一次 fix pass 后再派一轮 fresh check；F4–F8 为 nit，可随同处理或直接 deferred。

### Round 2 — 2026-11-23
Diff: `git diff master...HEAD`（merge-base `47ff0d6`；commits `ebeef64` plan、`5f3c937` fix、`624c951` round-1 fix pass；11 files, +413/-45）
Reviewer: specrune-check（inline，只读；本轮未改任何代码/规格/任务产物，唯一写入是本文件）
Candidate: green
Verdict: (由主会话记录)
New: F9 (nit)
Verified: F1, F2, F3, F4, F5, F6, F7, F8
Notes:
- **旧 finding 逐条核实**：F1–F8 全部 verified（各条 R2 事件带 file:line）。fix pass 提交 `624c951` 只触及 6 个文件（3 个源码注释 / 帮助文案、2 个测试、本 ledger），无逻辑改动。
- **变异验证**（在 `%TEMP%\sr-r2-mut\core` 副本上做，仓库未动，副本已删）：M1 删 `|| rec.Status != sessionRecordStatusPending` → `TestAddSessionCompletedRecordIsNotOverwritten`、`TestAddSessionConvergesOnlyToPendingRecord`、`TestFindSessionRecordBySession` 三处 FAIL；M2 `sessionRecordOlder` 恒 `false` → FAIL；M3 `return !okA` → `return okA` → FAIL（R1 的缺口已补）；M4 文件名 `<` → `>` → FAIL；M5 `ta.Before(tb)` → `ta.After(tb)` → FAIL。五个变异全部被拦。
- **注释 / 文案漂移全仓 grep**：「同一笔记录 / 不会产生第二条 / 定位到自己上次写下的那条」在 Go 源、`.agents/`、`core/internal/specrune/assets/skills/`、`.specrune/spec/`、README 中 0 命中；唯一残留 `session.go:660`「它会覆盖同一条记录并重试提交」只在刚改写为 Pending 后打印，仍为真。`finish-work` 技能、`ipc/methods.go`、`cli-commands.md:305` 均不含覆盖语义描述。
- **EOL / 编码**：6 个改动文件 `git ls-files --eol` 均 `i/lf w/lf`，工作树 CR 字节 0；规格文件仍只有 1 个 hunk（`@@ -254,8 +254,9 @@`），`## 附录`（`:374`）未动。
- **项目检查**：`go test ./internal/specrune/ -count=1 -run 'TestAddSession|TestFindSessionRecordBySession'` 8/8 PASS；整包仅 3 个既有 `TestDoctorSharedCLI*` 失败（与本任务无关）；`go test ./internal/cli/` ok；`gofmt -l ./internal/specrune/ ./internal/cli/` 无输出；`go vet` 无输出；`specrune specs --check` 通过。
- **Candidate 说明**：R1 的 `Candidate: yellow` 按 skill 二值规则读作 `red`（R1 Notes 已自述），不改写历史。本轮无新 blocker / major，F1–F8 全部 verified，F9 为 nit（可 deferred），故记 `Candidate: green`。最终 Verdict 与 `task finish` 由主会话决定。
- **主会话处置 F9**：`cli/session.go:102-103` 括注改回「提交未完成」（同时覆盖 Blocked 与 Failed），不 deferred。
