# Review ledger

## Findings

### F1 · nit · core/internal/specrune/context.go:395
Evidence: 注释与两处测试注释把 stdout 的读者写成「主会话」（`context.go:395-396`、`compile_admission_test.go:125`、`context_compile_test.go:311`）。按 host 模型工具派发的现行契约，`context compile` 由**子代理**自己执行并解析 stdout，主会话只在 inline 模式下读它；`.specrune/spec/subagents.md:86` 也只要求子代理读 `context` 与 `snapshotId`。注释里的「为什么」把受益方说错了，不影响行为。
- R1 deferred: 仅措辞，建议改成「解析 stdout 的一方（子代理；inline 模式下为主会话）」。属实现者判断，本轮不改。

### F2 · nit · .specrune/spec/backend/injection-chain-impl.md:129
Evidence: 失败表新行「同一原因文本也进 `res.Warnings`」以 `:398` 作锚。`:398` 是 `res.Dropped = append(` 所在行，对「进 Dropped」列是对的（与旧锚 `:363` 同义）；但本次新增的事实（Warnings）落在 `core/internal/specrune/context.go:404`。
- R1 deferred: 锚点与所在列一致，可接受；若想指向新增行为，改为 `:398-404`。顺带记录：同表 `:117` 的 `dedupeCandidates`（`:555`）已漂移到 `:592`，不在本 diff 内，属 specrune-update-spec 范畴。

### F3 · nit · core/internal/cli/codex_hook.go:194
Evidence: ghost 条目现在在 Codex 正文出现两次：`Warning: <rel>：<reason>`（`:194-196`）与 `Dropped: <rel> — <reason>`（`:202-204`），头部 `warnings=%d`（`:186`）从 0 变 1。与既有「索引行也放不下」行（`injection-chain-impl.md:128`）同形；符合 `.specrune/spec/codex-host.md:86-88`「included/truncated/dropped/warnings 状态」「警告必须进入正文」。`codex_hook_test.go:271-279` 是直接构造 `CompileResult` 的渲染级测试，不受影响。
- R1 deferred: 在契约内；重复形状沿用的是既有先例，不在本任务范围。

### F4 · nit · core/internal/specrune/context.go:404
Evidence: 实测文案：`清单条目未注入 .specrune/spec/backend/injection-chain-impl.md：物化失败表格行（:129）与「丢了的记进 Dropped 并在 stderr 说明」（:299-301）需同步（路径不存在——清单里写的路径可能错了）`。清单声明的 reason 自带全角括号，原因成了第三个括号。真话没问题（R1 要求与 `Dropped.Reason` 同串；`.specrune/spec/injection-runtime.md:278-279` 的「不得沿用声明 reason」由尾部的「路径不存在——」满足），只是可读性略差。
- R1 deferred: 不违背 `injection-runtime.md:272-289`；拆开就得破坏「同一串」规则，收益小于代价。

## Rounds

### Round 1 — 2026-11-23
Diff: `871d8a4..e0ebfe3`（实现提交 `e06d78a`；5 文件 +129/−3）
Reviewer: specrune-check（主会话内联执行，无子代理派发工具）
Candidate: green
Verdict: **green**（主会话记录）。F1、F2 在评审后由主会话当轮修掉（注释受益方措辞、锚点 `:398-404`）；F3、F4 按 deferred 维持。Notes 里「角色模板不读 stdout warnings」一条另立任务。
New: F1–F4（全部 nit，deferred）
Verified:
- AC1 `core/internal/specrune/compile_admission_test.go:127-172`：`len(res.Warnings)==1`（`:157`）、含路径（`:159-161`）、以 `":"+Dropped[0].Reason` 结尾（`:164`）；Dropped 恰 1。核的是断言本身。
- AC2 `compile_admission_test.go:174-227`：`res.Snapshot.Warnings` 非空（`:187`）；读盘快照 JSON 有 `warnings` 键且 `warnings[0]` 含 `dropped[0].reason`；Block 不含「未能读取」。
- AC3 `core/internal/cli/context_compile_test.go:314-362`：端到端 stdout 单行 JSON 的 `warnings` 含 ghost 路径（`:343`）；`loadCompileSnapshot` 的 `Dropped[0].Reason` 含「不存在」。
- AC4：同测试后半段清单全存在时断言无 `warnings` 键；既有 `:129-138` 用例继续绿。
- AC5：`injection-chain-impl.md:129` 已更新；`./bin/specrune_v0.11.3_linux_amd64 specs --check` exit 0（53 文件 / 77 示例）；`## 附录`（`impl.md:375`）未动；3 个 `TestDoctorSharedCLI*` 为已知 Windows 红、与本任务无关，未重跑全量。
- 范围：生产改动仅 `context.go:395-404`（+5/−1），其余为 2 个测试文件 + 1 行 spec；stdout 仍四键 + `warnings,omitempty`（`core/internal/ipc/methods.go:105`、`:178`），无新键；`DroppedEntry`、`readManifest`（`:539`）未动；`Hash` 只取 `Block`（`context.go:475-477`），R4「逐字节不变」由构造保证。
- 变异检查：注释掉 `context.go:404` → 恰好 3 个新断言失败（`compile_admission_test.go:157`、`:187`；`context_compile_test.go:343`），其余全绿；还原后 `git diff` 为空。
- 负例探针（临时测试已删，git status 干净）：(a) 只有 prd.md、无 design/implement → `warnings=[] entries=2`，无误报（`artifactCandidates` 先 `fileExists`，`core/internal/specrune/task.go:549`）；(b) 同一缺失路径写两次 → 1 条告警 + 1 条 dropped（`dedupeCandidates` 在 `context.go:373`，物化之前）；(c) 目录按文件声明 / 空目录 / 文件按目录声明 → 原因分别为「该路径是目录，清单却按单文件声明」「目录下没有 markdown 文件」「该路径不是目录，无法展开其中的规范文件」，均真实；不可读文件在 Windows go.exe 下 chmod 无效、无法复现，按代码走 `（读取失败：%v）`；(d) Codex：`warnings=%d` 计入 ghost，正文双写见 F3，符合 `codex-host.md:86-88`。
- 提交卫生：`987a153` / `871d8a4` / `e0ebfe3` 只动任务目录；`e06d78a` 只动 3 个交付物；无混入。
- 定向测试全绿：specrune 包 `TestDropped*` / `TestManifestMissing*` / `TestGhost*` / `TestSpecCheckGateActiveManifestsFitBudget` / `TestContextCompile*`，cli 包 `TestContextCompile*`（11 个）；`gofmt -l` 为空；`go vet` 干净。
Notes:
- 超出本任务范围、只报给主会话：11 份角色模板与 `subagents.md:86` 都没有让子代理读 stdout 的 `warnings`；非 Codex 宿主下这条告警只到子代理的工具输出，不进 prompt 正文（`injection-runtime.md:276-277`）。PRD 已明确列为 Out of scope，建议另开任务：角色模板加一句「若 compile 输出含 `warnings`，须在报告中转述」。
- 预存漂移（非本 diff）：`context.go:326-327` 注释「res.Warnings 只走 stderr」已过时（stdout JSON 也带）；`impl.md:117` 的 `:555` 实为 `:592`。
- 未重跑全量套件（约 4 分钟且含 3 个已知 Windows 红），按要求只跑定向用例。
