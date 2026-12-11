# Review ledger

inline: weaker freshness —— 本会话没有子代理派发工具，check 与 fix 都由主会话内联执行；
每一轮从本账本出发重新过一遍，不凭上一轮的印象。

## Findings

### F1 · major · `core/internal/cli/autoupdate.go`（`acquireAutoUpdateLock` 的加锁失败分支）
Evidence: `design.md`「权衡」与 `prd.md` R1.3 声称「异常环境下每轮一行，靠 256 KiB 轮转兜底」，
但 `rotateAutoUpdateLog` 原来只在 `runAutoUpdate` 里调用，加锁失败根本走不到触发——这一行没有
上限。追溯：`prd.md` R1.3、`req:upgrade-contract#auto-update-actions` 日志条款、
`req:guides/logging-guidelines#two-output-streams`。
- R1 open: 加锁失败的日志行不走轮转，环境持续异常时日志无限增长。
- Fix1 fixed: 失败分支写日志之前调用 `rotateAutoUpdateLog`；新增
  `TestAutoUpdateLockFailureLogRotatesWhenOversize`。变异验证：去掉这一调用，用例转红。
- R2 verified: 当前 diff 的 `acquireAutoUpdateLock` 失败分支先调 `rotateAutoUpdateLog` 再写日志；
  `TestAutoUpdateLockFailureLogRotatesWhenOversize` 在 Windows 与 WSL 通过；轮转时机的规范措辞
  见 F6。

### F2 · major · `core/internal/cli/autoupdate_test.go`（`TestAutoUpdateLockReleasedWhenHolderKilled`）
Evidence: `prd.md` 验收 2 写的是「拿到锁**并触发升级**」，用例后半段只断言拿到锁，没有走
`maybeTriggerAutoUpdate`。
- R1 open: 真实场景的收尾（下一个 hook-serve 触发升级）没有被断言。
- Fix1 fixed: 后半段改为预置落后版本后调用 `maybeTriggerAutoUpdate`，断言 spawn 发生。
- R2 verified: 用例后半段预置 `.version` 后调 `maybeTriggerAutoUpdate` 并断言 spawn；两平台通过。

### F3 · major · `core/internal/cli/autoupdate_unix.go`、`autoupdate_windows.go`（`unlockAutoUpdateFile`）
Evidence: `release` 忽略了解锁的返回值，关句柄也会放锁——解锁的范围要是和加锁对不上，没有任何
用例看得见。追溯：`specrune-review` 清单「logic without a test」、
`req:guides/testing-guidelines#same-family-members`（lock / unlock × 两个平台，unlock 这两个成员
没有用例）。
- R1 open: 解锁逻辑没有测试。
- Fix1 fixed: 新增 `TestAutoUpdateUnlockMakesLockAvailableBeforeClose`（两平台同一份）。变异验证：
  把解锁改成空操作，Windows 与 Linux 都转红。
- R2 verified: 用例在当前 diff 中，Windows 与 WSL 通过；重做变异（两平台解锁改空操作）均转红。

### F4 · nit · `core/internal/cli/autoupdate.go`（`writeAutoUpdateLockInfo`）
Evidence: 每次 acquire 都是新句柄，偏移恒为 0，`Seek(0)` 是为不存在的情形加的兜底
（`specrune-review`「Scope discipline」）。
- R1 open: 冗余的 Seek。
- Fix1 fixed: 删除。
- R2 verified: `writeAutoUpdateLockInfo` 里已无 Seek。

### F5 · minor · `prd.md`（Risks）
Evidence: 原文写「Windows 上持锁期间不得在同进程内关闭该文件的其他句柄……这条只是写进注释的
纪律」，但探针实测 Windows 上关闭同进程的其他句柄**不会**放锁，代码注释里也没有这条纪律——
工件与事实不符。
- R1 open: PRD 的风险表述失实。
- Fix1 fixed: 改为陈述实测事实，以及并发用例为什么能在两平台都用 goroutine 写。
- R2 verified: `prd.md` Risks 已改。

### F6 · minor · `.specrune/spec/upgrade-contract.md`、`.specrune/spec/guides/logging-guidelines.md`（日志轮转时机）
Evidence: 两处原文都是「下一次触发在写摘要之前」改名；F1 修复后加锁失败那一行也会先轮转，
条款要跟上（`req:guides/quality-guidelines#comment-doc-conventions`：说明与代码对不上比废话更糟，
规范同理）。
- R1 open: 规范措辞落后于实现。
- Fix1 fixed: 两处改为「下一次写日志之前（触发的摘要，或加锁失败的那一行）」。
- R2 verified: 两处规范措辞已改，`specrune specs --check` 通过。

### F7 · nit · `.specrune/spec/core/directory-structure.md#runtime-paths`（既有，非本任务引入）
Evidence: 该节判据是「清空后能重建 → `.runtime/`，不能 → `.state/`」，而 `auto-update.json` /
`auto-update.lock` / `auto-update.log` 清空后都能重建，却一直在 `.state/`（`upgrade-contract`
指定路径）。追溯：`specrune-review` Step 2「相关规范即使在改动文件之外也不能漏」。
- R2 open: 判据的字面与自动升级三个文件的归属不一致。
- R2 deferred: 既有张力，不是本任务引入的；本任务不改路径（`prd.md` R3）。锁文件恰恰不能进
  「整目录可删」语义更重的目录，真要改判据得连 `req:architecture#data-contract`、`disk-format`
  一起对齐，另立任务。本任务在 `upgrade-contract` 点明了锁文件与「`.state/` 可整目录删除」
  的关系（见 F8）。

### F8 · minor · `.specrune/spec/upgrade-contract.md#auto-update-actions`（锁条款与 `req:architecture#data-contract` 的关系）
Evidence: `req:architecture#data-contract` 承诺「`.specrune/.state/` 可整目录删除并自动重建」，
新条款写「锁文件不删除」，两条并列会让读者以为矛盾；实际是删的那一刻恰好有进程持锁时最多
多触发一轮升级。
- R2 open: 两条规范的关系没有交代。
- Fix1 fixed: 条款改为「实现不去删锁文件」，并补一句：`.state/` 可整目录删除的承诺不变，
  删的那一刻恰好有进程持锁时最多多触发一轮升级，不丢数据。

### F9 · nit · `core/internal/cli/autoupdate.go`、`autoupdate_test.go`、`autoupdate_{unix,windows}.go`（本任务新写的注释）
Evidence: `req:guides/quality-guidelines#comment-doc-conventions`——「非必要不写注释」，判据是删掉
之后读者会不会做错改动。diff 里有 6 处复述名字或行为：`autoUpdateLockFile 是锁文件的内容：…`、
`autoUpdateLock 是一次持锁：…`、`errAutoUpdateLockBusy 表示…`、`acquireAutoUpdateLock` 里复述
「打开锁文件并」「被占用直接放弃本轮」的部分、`writeAutoUpdateLockInfo 在拿到锁之后改写锁文件
内容。`、测试常量 `autoUpdateLockHelperEnv 是…的环境开关`；平台文件里另有 3 处（两个
`lockAutoUpdateFile` 的 doc 复述 `LOCK_EX|LOCK_NB` 与错误映射，`autoUpdateLockOffset` 复述
常量值）。
- R2 open: 复述式注释。前 6 处由另一个会话（用户另开的 `specrune-update-spec` 会话，08:43，
  未绑定任务）清掉并报告了后 3 处；它的 edit 落在本会话重构之前，对平台文件没生效。
- Fix1 fixed: 前 6 处采用那个会话的删除；后 3 处由本会话处理——删两个 `lockAutoUpdateFile`
  的 doc（`SyscallConn` 的说明已在 `withAutoUpdateLockFd` 上），`autoUpdateLockOffset` 只留
  「为什么挪到正文之外」。清理后两平台重跑 `go build`、`go vet`、六目标交叉 vet、
  `AutoUpdate|HookServe` 用例、`task lint` 全过，行为没变。
- R2 open: 同一个会话指出的真正缺口——`implement.jsonl` 没带 `quality-guidelines.md`，写代码
  的那一刻看不到那几条判据。
- Fix2 fixed: `implement.jsonl` 加入 `.specrune/spec/guides/quality-guidelines.md`。

## Rounds

### Round 1 — 2026-12-11
Diff: working tree vs HEAD（`e498d23e`），分支 `feature/autoupdate-lock-takeover-race`
Reviewer: main session（inline: weaker freshness）
Candidate: red
Verdict: red
New: F1, F2, F3, F4, F5, F6
Verified: none
Notes:
- 本轮就地修了 F1–F6（代码、规范、任务工件都动过），按契约不能判绿，待下一轮 fresh 验证。
- 修复后的门禁：`task lint`（`go fix -diff` 无命中、`golangci-lint` 0 issues）、`gofmt -l` 空、
  `go vet ./internal/cli/`、六个发布目标交叉 vet 全过；`AutoUpdate|HookServe` 用例在 Windows 与
  WSL 全绿（辅助进程用例按设计 SKIP）。
- 红侧证据（修复前，`e498d23e` 的实现）：WSL `-count=300` 并发用例失败 39 次；
  `TestAutoUpdateLockReleasedWhenHolderKilled` 在 Windows 与 WSL 都确定性失败。
- Promote: none —— D1–D4 的规则已写进 `req:upgrade-contract#auto-update-actions`（自动升级专属
  契约）。「会被杀的持锁者用内核锁、不用 TTL + 接管」这条通则暂不提升：另两把锁仍是旧协议，
  等它们迁移时一起定，否则规范自相矛盾。
- 验收 1 的压测在本轮修复之后才启动（`-timeout 180m`；`go test` 给一个包的默认超时是 10 分钟，
  上千次重复不加会假红），结果记入下一轮。

### Round 2 — 2026-12-11
Diff: working tree vs HEAD（`e498d23e`），分支 `feature/autoupdate-lock-takeover-race`
Reviewer: main session（inline: weaker freshness）
Candidate: red
Verdict: red
New: F7, F8
Verified: F1, F2, F3, F4, F5, F6
Notes:
- 从账本出发逐条复核了 F1–F6 的修复：读当前 diff、重跑用例、重做变异。
- 本轮新增 F7（deferred）与 F8（就地修了规范；另把 `prd.md` 验收 1 的命令补上 `-timeout`），
  按契约不能判绿，待 Round 3 验证。
- 观察（不立项）：`//go:build !windows` 的平台文件现在用到 `syscall.Flock`，AIX 这类没有 `flock`
  的 GOOS 从此编不过；发布矩阵只有 windows / linux / darwin，与既有同 tag 文件保持一致，
  不为不支持的平台加文件。
- Promote: D4（Windows 字节范围锁落在正文之外；Unix `flock`；描述符经 `SyscallConn` 取）
  → `req:engineering#windows-go-implementation` 表加一行。理由：迁移另两把锁时会再用到，
  属于跨任务的平台收敛点，无冲突、无被取代的条款。留给 `specrune-finish-work` 写。
- Round 2 记完之后、Round 3 之前，工作区被另一个会话动过（见 F9）。本会话逐条核对后采纳，
  并把 F9 的后 3 处与清单缺口一并修掉；两平台重跑门禁与变异（M1 去轮转、M2 解锁空操作、
  M4 忽略回调错误均转红；M5 忽略 `Control` 自身的错误是预期幸存者——那个分支本机造不出来）。
  按契约这些编辑仍算在本轮的 fix 阶段，Round 3 做 fresh 验证。
- 现在只有本会话跟这个任务：另一个评审 PR #157 的会话（08:21）不动源码，做注释清理的会话
  已停在结论上。

### Round 3 — 2026-12-11
Diff: working tree vs HEAD（`e498d23e`），分支 `feature/autoupdate-lock-takeover-race`
Reviewer: main session（inline: weaker freshness）
Candidate: green
Verdict: green
New: none
Verified: F8, F9
Notes:
- 从账本出发：F8 的条款、F9 的注释与清单都已对当前 diff 复核；F7 维持 deferred。本轮没有
  编辑代码、规范或任务工件。
- 压测（验收 1，对着最终代码：四个 Go 文件的 SHA-256 前 16 位在压测启动前后一致）：
  WSL 干净环境 `-run 'AutoUpdate' -count=1000 -timeout 180m` → `ok 1808.585s`；Windows 原生
  `-count=200 -timeout 180m` → `ok 1042.770s`。修复前 `e498d23e`：WSL `-count=300` 失败 47 次。
- 全量门禁（两平台）：`cd core && go test ./... -count=1`（Windows 373 s、WSL 75 s，7 个包
  ok）、`go vet ./...`、`gofmt -l .` 空、`task lint`（`go fix -diff` 无命中、`golangci-lint`
  0 issues）、六个发布目标交叉 vet、`specrune specs --check`、`TestSpecCheckGate*` 全过。
- 变异（最终代码）：去掉加锁失败路径的轮转、把解锁改成空操作（两平台）、让 helper 忽略
  回调错误——各有用例转红；让 helper 忽略 `Control` 自身的错误没有用例能发现（那个分支
  本机造不出来），记为已知幸存者。
- Promote：D4 已由另一个会话经 `specrune-update-spec` 写入
  `req:engineering#windows-go-implementation`（表里一行「Windows 文件锁的锁范围」，只写路径、
  理由与代价，用指针指向锁契约与 `SyscallConn` 的理由）。本会话核对：内容与实现一致，
  `specs --check` 与闸门通过。收尾时不再重写。
- 未实测、如实记录：macOS 与 WSL1 的 `/mnt/c`（无环境）；真实不支持文件锁的文件系统
  （用接缝替身覆盖）。
