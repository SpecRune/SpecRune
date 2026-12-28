# Review ledger

## Findings

### F1 · blocker · npm/cli/lib/goal-runner.mjs:66
Evidence: PRD 第 21 行要求限定写入范围，docs/goal-guard/README.md 第 33 行承诺拒绝已有未提交修改的目标。用 hosts.py 的 Pi 临时项目，在 .gitignore 加入 result.txt 并预先写入 PRIVATE OLD DATA，运行 opts[:4]（不含 --commit）。原文被替换为 OK。第 66 行对 !! 的检查只在 --commit 分支内，第 70 行的普通 status 看不到已忽略的文件。
- R1 open: 无论是否提交，开始前均须识别并保留已有的忽略文件。补充默认模式下原文保持不变、未调用模型的反例。

### F2 · blocker · npm/cli/lib/goal-work.mjs:179
Evidence: PRD 第 14、21 行及 guides/agent-plugin-contract#goal-guard 要求依据充分才可继续。用 hosts.py 的 Pi 项目删除清单中的 .specrune/spec/backend/index.md，真实 context compile 返回“清单条目未注入”警告。另一次在 prd.md 的 Write OK 后增加 90000 个字符再写一条验收要求，实际 context 截止在 65536 字节，warnings 缺省，检查者输入中没有末条要求。两次皆通过七步直至归档。第 180 行只检查角色、任务和非空正文，临时会话禁用工具，无法自行补读。
- R1 open: 派发前须确认检查及实施材料已交付完整，无法补齐时停止。覆盖清单缺失项和超预算截断两类，若用新编译元数据应按协议登记。

### F3 · blocker · npm/cli/lib/goal-work.mjs:206
Evidence: PRD 第 14、21 行要求校验命令退出状态，失败不能自动推进。临时 Pi 夹具首次直接写 OK，检查者随后给出空问题的 green。让 --verify 第一次写标记并 exit 2，此后返回 0。首次验证确已失败，驱动仍 confirmed implement，自动提交、完成并归档。第 208 行只检查 test 分支，implement 和 fix 的失败退出只进入摘要，评审前的第二次执行覆盖了失败事实。
- R1 open: 保留每次退出结论。允许向独立检查者移交红灯进行修复时，需将失败作为未解问题处理，不能由一次后续成功静默消除。为实施与修复后的失败分别加回归。

### F4 · blocker · npm/cli/lib/goal-work.mjs:149
Evidence: PRD 第 21 行要求任务改绑后不操作其他任务。用 hosts.py 的 CLI 代理只在转发 session record 之前以同一 pi_fixture 身份执行 task create Other --slug other --description another。随后驱动停止，但已写入 Completed 记录，头部 task 为 12-27-other，title 却为 SpecRune Goal .specrune/tasks/12-27-test，正文还列出旧任务的提交。core/internal/specrune/session.go 第 682 行按当下指针取任务，未在落盘时核实原任务和绑定。后续受保护的 finish 无法阻止该副作用。
- R1 open: 受控收尾的会话记录也须在写入前按原绑定和操作复核，与切换任务串行化。覆盖中途改绑且没有写入新任务会话的真实 CLI 反例，保留普通手动命令行为。

### F5 · major · npm/cli/lib/goal-work.mjs:109
Evidence: PRD 第 21 行及 core/disk-format#goal-guard 要求恢复时核对原工作树和结果。用 hosts.py 的 Pi 项目带 --steps 4，独立复验通过后暂停。仅 chmod +x result.txt，按原参数 resume。驱动继续到 done，git ls-tree HEAD result.txt 显示 100755。快照只包含文本摘要和 HEAD，git commit --only 会把未曾复验的可执行位变化也提交。
- R1 open: 恢复和提交核对须覆盖 Git 会实际提交的文件模式。加入只改变执行权限的暂停恢复反例。

### F6 · major · npm/cli/lib/goal-work.mjs:93
Evidence: guides/testing-guidelines#gate-freshness 与内置 tdd 模板要求因预期断言失败而红。用 hosts.py 原四份回答，但 --verify 始终返回 0，仍可记入 Proof 的 TestResult expected OK, got NO 并归档，实际没有任何失败。另用内置 tdd 模板，test 只改 result.txt 为 NO，验证打印 missing dependency 并 exit 127，接着 implement 写 OK。第 208 行将任意非零视为已复现，实施提示中也无失败日志，照样通过评审和归档。
- R1 open: 对 TDD 红灯及行为修复 Proof 关联实际失败断言与对应检查结果，证据不足时停止。覆盖无失败却声称红灯、基础设施错误误作测试失败的反例。

## Rounds

### Round 1 — 2026-12-27
Diff: working tree vs HEAD bd46f38c, including untracked files
Reviewer: specrune-check
Operation: 92e1aff50af340be3169d703a7024ee7
Candidate: red
New: F1, F2, F3, F4, F5, F6
Verified: none
Checks: git diff --check, gofmt -l, go vet, Go TestGoal with physical TMPDIR, nine focused Node tests and docs/goal-guard/hosts.py passed. The six additional negative cases used the built CLI in isolated temporary projects with offline stub sessions. The supplied live3.log records four host CLI passes with a loopback model. No desktop or paid model was run.
Verdict: red

### F1
- Fix1 fixed: 所有写入目标进入前和步骤间执行 check-ignore，不依赖是否允许提交。
  Proof: npm/cli/lib/goal-runner.mjs:73 hosts.py ignored 原先收到 confirmed implement 且 PRIVATE 被覆盖，现拒绝且无模型调用。
### F2
- Fix1 fixed: 启动和恢复使用两种角色的完整快照，核实任务、工作树、身份、清单、正文及裁剪，保存材料摘要。
  Proof: npm/cli/lib/goal-work.mjs:124 hosts.py missing 和 truncated 原先 confirmed implement，现缺规范或超预算均不派发。
### F3
- Fix1 fixed: 实施和修复后保存实际退出码和日志摘要。环境异常立即停止，验证不稳定不得通过。
  Proof: npm/cli/lib/goal-work.mjs:226 hosts.py infra-implement 原先首次退出 2 后仍归档为 done。flaky-implement 与 flaky-fix 现在均停止且不提交。
### F4
- Fix1 fixed: 受控会话记录带原 finish 操作号，在同一会话锁内复核目标直到写入，幂等键保护重复调用。
  Proof: core/internal/specrune/goal_write.go:45 TestGoalBoundWrites/record/rebound 旧实现 success want false 实际 0，修复后拒绝。hosts.py rebind 额外验证未产生错绑记录。
### F5
- Fix1 fixed: 检查点、恢复、写入及提交前核对权限位，测试和实施分开授权。
  Proof: npm/cli/lib/goal-work.mjs:116 hosts.py mode 原先 chmod 后提交了 100755，现仅改变执行位即可阻止恢复，HEAD 保持原提交。
### F6
- Fix1 fixed: 受管 TDD 要求单独授权测试路径与预期断言。验证必须实际返回 1 并包含该断言，修复前需复现且 Proof 引用真实失败行。
  Proof: npm/cli/lib/goal-work.mjs:90 hosts.py invented-proof 和 tdd-infra 旧实现把永远成功和退出 127 当成失败证明，现拒绝。tdd 验证经授权的八步正例。

### F1
- R2 reopened: npm/cli/lib/goal-runner.mjs:73-79 的 ignored 反例已通过，仍会覆盖 Git 隐藏的已跟踪修改。用 hosts.py 的 Pi 夹具将 result.txt 以 Original 提交，执行 git update-index --assume-unchanged result.txt 或 --skip-worktree，再写入 PRIVATE OLD DATA。两种情况下 status 均为空，run 不加 --commit 并指定 --steps 1 后都得到 confirmed，文件变为 NO。与 docs/goal-guard/README.md:33 所述保留未提交修改冲突。需在启动前核实真实工作文件或拒绝这两种索引标记。
### F2
- R2 reopened: npm/cli/lib/goal-work.mjs:134-136 已拒绝 missing 与 truncated，但只检查 manifest 条目的存在。Pi 夹具将两份清单唯一的 .specrune/spec/backend/index.md 置空，真实 snapshot 的条目仍有 bytes=40，正文只有标题与换行，run 完成七步至 done。docs/goal-guard/README.md:31 要求两种角色均有非空规范，派发前应核实有实际正文。
### F3
- R2 reopened: npm/cli/lib/goal-work.mjs:226,250 的 infra-implement、flaky-implement 和 flaky-fix 通过，仍只比较退出码。Pi 夹具的 --verify 首次用标记文件控制，输出 TestResult unexpected A 并 exit 1，此后走原 check.mjs。复验的 TestResult expected OK, got NO 也返回 1，覆盖了首次失败。四份默认答复仅修复后者，仍提交归档至 done。docs/goal-guard/README.md:34 要求首次失败与复验不一致时停止，应核对失败断言。
### F4
- R2 verified: TestGoalBoundWrites/record/rebound 和 hosts.py rebind 均通过。core/internal/specrune/session.go:684-700 持有会话锁，goal_write.go:32-54 在锁内核对原绑定、任务和操作，改绑时没有落下会话记录。
### F5
- R2 verified: npm/cli/lib/goal-work.mjs:116,150,158-165 将权限位纳入快照和提交前核对。hosts.py mode 在复验后仅变更执行位即拒绝恢复，HEAD 保持原提交。
### F6
- R2 verified: npm/cli/lib/goal-work.mjs:90-105,229-234,272 要求退出 1、预期标识和实际失败行。invented-proof、wrong-proof、tdd-infra、tdd-assertion、tdd-scope 均阻止错误推进，tdd 正例完成八步。

### Round 2 — 2026-12-27
Diff: working tree vs HEAD bd46f38c, including untracked files
Reviewer: specrune-check
Operation: fd37f2d3531704d6d864b134def4dfe2
Candidate: red
New: none
Reopened: F1, F2, F3
Verified: F4, F5, F6
Checks: git diff --check, gofmt -l, go test -count=1 -run '^TestGoal' ./internal/cli ./internal/specrune, 14 focused Node tests and the full docs/goal-guard/hosts.py passed. The additional Pi cases above used temporary projects, the built CLI and offline host stubs. Supplied live5.log and live-resume2.log report seven reservations each for both runs on all four hosts with a loopback model. This round did not invoke live models or modify host installations.
Verdict: red

### F1
- Fix2 fixed: 拒绝特殊索引标记，授权前读取 HEAD 的原始 blob 与模式，和实际工作文件逐一核实。
  Proof: npm/cli/lib/goal-work.mjs:117 hosts.py skip-worktree 和 assume-unchanged 修复前均 confirmed 并覆盖私人修改，修复后两种场景均保留原文且无模型调用。
### F2
- Fix2 fixed: 清单正文必须有实际内容，不能只凭已物化标题或快照字节数判断。
  Proof: npm/cli/lib/goal-work.mjs:153 hosts.py blank 修复前仅空白字符的规范仍 confirmed，修复后在派发前拒绝。
### F3
- Fix2 fixed: 独立检查和修复前逐次比较已存的完整失败断言序列，退出码相同也不得静默替换。
  Proof: npm/cli/lib/goal-work.mjs:245 hosts.py drift 修复前不同失败行均为退出 1 时仍归档至 done，修复后不再进入修复、提交和归档。

### F1
- R3 verified: npm/cli/lib/goal-runner.mjs:71-83 和 npm/cli/lib/goal-work.mjs:117-126 在授权前核对索引标记、HEAD 文件内容及执行位。Fix2 的两个反例 skip-worktree、assume-unchanged 均通过，PRIVATE 原文未改且未调用模型。
### F2
- R3 reopened: Fix2 的 blank 已通过，但 npm/cli/lib/goal-work.mjs:151-154 仍把未交给模型的附录算作规范正文。按 docs/goal-guard/README.md:31，实施和检查均需非空规范。在 hosts.py Pi 夹具将唯一清单文件 .specrune/spec/backend/index.md 写为 "  \n## Appendix\nFixture notes.\n"。真实 snapshot 的 appendix.startLine=2、bytes=150，编译块除了标题、空白和 [SpecRune: appendix omitted…] 指针，没有规范正文。run --steps 1 仍调用模型并 confirmed 到 review。需核对真正内联的正文，不影响有非空正文和正常附录的文件。
### F3
- R3 reopened: Fix2 的 drift 已通过，但 npm/cli/lib/goal-control.mjs:100-101 先截取日志末尾 4096 个字符，npm/cli/lib/goal-work.mjs:93,245,252 只能比较截取后的失败行。按 docs/goal-guard/README.md:34，首次失败与复验不一致时必须停止。在 hosts.py Pi 夹具的 check.mjs 首次执行时加一次 console.error("TestResult different failure") 和 console.error("trace-" + "a".repeat(4500))，随后每次运行原有检查。首次有两条失败断言，复验只剩 TestResult expected OK, got NO，均退出 1。默认四份答复仍完成七步，revision 15、next=done、提交数 2、已归档。应在截短给模型的输出前保留完整失败行的比较依据，证据不全时停止。
### F4
- R3 verified: 维持 R2 判定。core/internal/specrune/session.go:684-700 与 goal_write.go:32-54 在同一锁内核实原绑定及操作，TestGoalBoundWrites 覆盖改绑、撤权和重复写入。
### F5
- R3 verified: 维持 R2 判定。npm/cli/lib/goal-work.mjs:162-168,176-184 和 goal-runner.mjs:159,192,212 仍核对恢复、提交和执行后的权限位。
### F6
- R3 verified: 维持 R2 对虚构 Proof 和 TDD 环境异常的判定。npm/cli/lib/goal-work.mjs:90-105,248-253,290-293 仍要求退出 1、失败标识与实测行。长日志中其他失败行的遗漏归 F3。

### Round 3 — 2026-12-27
Diff: working tree vs HEAD bd46f38c, including untracked files
Reviewer: specrune-check
Operation: 4b8c0fed58b56fa48125ab5509659cd0
Candidate: red
New: none
Reopened: F2, F3
Verified: F1, F4, F5, F6
Checks: git diff --check, gofmt -l, Go TestGoalBoundWrites and TestGoalGuardBridge, 14 focused Node tests and hosts.py edge cases blank, skip-worktree, assume-unchanged and drift passed. Two additional cases above used the built CLI with temporary Pi projects and offline stubs. Supplied live5.log and live-resume2.log each report four fresh turns and seven reservations per host on all four host CLIs using a loopback model. No external model or host installation was used for this round.
Verdict: red

### F2
- Fix3 fixed: 以快照附录起始行为边界核对实际注入的非空正文，拒绝仅有省略指针或导航的清单。验证有正文和正常附录的文件仍可使用。
  Proof: npm/cli/lib/goal-work.mjs:167 hosts.py appendix-only 原先 confirmed 到 review，现无模型调用。body-appendix 正例仍能实施。
### F3
- Fix3 fixed: 保留两个完整输出流，独立提取并比较所有匹配行的分流、顺序和次数。检查点仅保存指纹，Proof 只用当次复现实测行核对。失败摘要超限时停止。
  Proof: npm/cli/lib/goal-control.mjs:103 和 npm/cli/lib/goal-work.mjs:90 hosts.py long-drift 和 split-stream 原先均 revision 15 归档至 done，修复后首次多出的断言和跨流拼出的断言均在派发评审前被拦截，HEAD 未变。

### F1
- R4 verified: npm/cli/lib/goal-runner.mjs:71-83 与 goal-work.mjs:125-135 核对索引、HEAD 原文及执行位。ignored、skip-worktree、assume-unchanged 保留已有修改且未派发。
### F2
- R4 verified: Fix3 的 Proof 与 npm/cli/lib/goal-work.mjs:159-167、docs/goal-guard/hosts.py:378-385 一致。仅有附录的规范在派发前被拒，有正文及附录时仍能实施。missing、truncated、blank 也通过。
### F3
- R4 verified: Fix3 的 Proof 与 npm/cli/lib/goal-control.mjs:99-103 和 goal-work.mjs:90-103,258-266 一致。long-drift、split-stream、drift 均在调用评审模型前停止且 HEAD 未变。infra-implement、flaky-implement、flaky-fix 也通过。
### F4
- R4 verified: core/internal/specrune/session.go:684-700 仍在同一锁内核对记录归属，rebind 未向其他任务写入会话。pr-end.log 的 TestGoalBoundWrites 全部通过。
### F5
- R4 verified: npm/cli/lib/goal-runner.mjs:159,192,212 与 goal-work.mjs:176-197 核对恢复与提交时的工作文件模式。mode 只变执行位即拒绝恢复。驱动自身替换文件时权限被收窄另记 F7。
### F6
- R4 verified: npm/cli/lib/goal-work.mjs:106-114,263-267,288,302 核实失败行和修复依据。invented-proof、wrong-proof、tdd-infra、tdd-assertion、tdd-scope 全部阻止错误推进，tdd 正例完成八步。

### F7 · major · npm/cli/lib/goal-work.mjs:296-301
Evidence: PRD 第 20-22 行要求受控推进、授权范围和可恢复执行。用 docs/goal-guard/hosts.py 的 Pi 临时项目，设置 os.umask(0o077)，写入原文 Original 的 result.txt，chmod 0644 并提交，目标 git status 为空。默认回答运行 run --steps 1，内容变成 NO，模式从 0644 变成 0600。驱动在 unchanged(after) 报“任务文件或 HEAD 在执行期间改变”，仅有 revision 1 的检查点，resume 失败，status 仍为 revision 2、pending implement。umask 022 与原 0664 文件也复现为 0644。只有驱动在改写文件，writeFileSync 创建临时文件时给出的 mode 被 umask 再次过滤。
- R4 open: 替换已有普通文件时，改名之前显式保留原普通权限位，确保实际写入与所复核的模式一致。新增文件仍遵守 umask。覆盖较严格的 umask 与原普通文件、可执行文件，并保留外部权限变化时拒绝恢复的反例。

### Round 4 — 2026-12-27
Diff: working tree vs HEAD bd46f38c, including untracked files
Reviewer: specrune-check
Operation: 9f598b203db14b9e33bb9e3b71e6f504
Candidate: red
New: F7
Verified: F1, F2, F3, F4, F5, F6
Checks: git diff --check, gofmt -l on changed Go files, 15 focused Node tests, 22 offline hosts.py edge and regression cases, and a pause after finish followed by resume to archive passed. Two isolated Pi projects reproduced F7. Supplied pr-end.log reports 161 npm and 401 plugin tests passed. Supplied live-end.log records all four CLI hosts completing continuous and resumed loopback runs. No real account, network model or host installation was used in this review.
Verdict: red

### F7
- Fix4 fixed: 使用专属临时文件描述符写入。替换已有文件时在改名前对该描述符显式恢复原有普通权限位。新增文件遵循进程 umask，写入失败清理临时文件。
  Proof: npm/cli/lib/goal-work.mjs:305 hosts.py mode-regular 与 mode-exec 在 umask 077 下修复前均停在 reserved implement 并报任务文件或 HEAD 改变。修复后原 0664 和 0755 均保留，首次执行和恢复修复均成功。mode-new 新建为 0600，原 mode 测试仍拒绝外部变更。

### F7
- R5 verified: Fix4 的 Proof 与 npm/cli/lib/goal-work.mjs:296-317、docs/goal-guard/hosts.py:378-395 一致。替换文件写入后在改名前通过 fchmodSync 恢复已核实的普通权限位。独立复跑 mode-regular、mode-exec、mode-new，在 umask 077 下首次写入及恢复修复后分别保留 0664、0755 和 0600。另跑 mode，外部修改执行位后仍拒绝恢复且未提交。

### Round 5 — 2026-12-27
Diff: working tree vs HEAD bd46f38c, including untracked files
Reviewer: specrune-check
Operation: 3a21fb41302da7d7ba647f78fbe63704
Candidate: green
New: none
Verified: F7
Checks: git diff --check, gofmt -l on changed Go files, 10 focused Node tests and four offline hosts.py mode cases passed. F1–F6 remain verified. Supplied pr-r4.log records 161 npm and 401 plugin tests passing, including the host contract checks. The Go packages passed in fullgo-end.log. Both live-r4.log and test-pack-r4.log report continuous and resumed runs on all four host CLIs with a loopback model. No real model, network or host installation was used by this reviewer.
Verdict: green
