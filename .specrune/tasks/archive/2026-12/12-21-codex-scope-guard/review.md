# Review ledger

关联 PR #203 的归档后复核，承接 12-21-codex-global-host 的 F1 至 F3。

## Findings

### F4 · blocker · npm/cli/lib/installer-core.mjs:1204

Evidence: 两份清单都存在时，项目 agents 为目录链接会使探测逻辑吞掉校验错误，自动卸载错误选择全局。全局清单损坏时会反向卸载项目。已使用隔离 HOME、真实 CLI 和两个独立项目复现两个方向。
- R1 open: 自动探测与实际操作的校验需要分离，不能把校验异常当成未安装。
- Fix1 fixed: Codex 单独探测清单目录项，选定范围后才校验归属和链接。两处清单同时存在时沿用共享安装器的冲突提示。
  Proof: plugins/codex/test/install.test.mjs:808，项目 agents 为链接和全局清单损坏两种场景中，原先查询、预览卸载、实际卸载的退出码均为 0。修复后均为 1，提示指定 --scope，文件快照不变且未调用技能移除。
- R2 verified: 核对 Fix1 的失败记录并复跑双清单测试。两种异常均会阻断自动选择，明确指定异常范围仍按原规则报错。

### F5 · blocker · plugins/codex/src/install.mjs:939

Evidence: CODEX_HOME 位于项目 .codex/specrune/profile 时，项目卸载预览计划删除整个 .codex/specrune，实际递归清理将包含用户数据。
- R1 open: 旧项目副本清理应保护嵌套目录和链接目标。
- Fix1 fixed: 旧项目不再递归清理目录。仅移除已知二进制和空目录，在共享安装器处理旧清单之前排除链接和用户根。
  Proof: plugins/codex/test/install.test.mjs:818、839、862，原逻辑删除嵌套清单和 bin 链接。首次收窄清理后，已登记的旧路径仍会经链接删除文件，也会误删用户根下的同名二进制。补齐检查后用户文件全部保留，正常旧副本预览和实际删除一致。
- R2 reopened: 验收项 3 仍漏掉跨平台旧清单。按 plugins/codex/test/install.test.mjs:839 的 bin 目录链接场景，在 macOS 使用 Windows 旧清单及同名目标 specrune/bin/specrune.exe。内存文件系统复测 uninstall --scope project --dry-run --force 返回 0 并列出删除 1 项。plugins/codex/src/install.mjs:129、606 只匹配当前平台名称，实际卸载会在 npm/cli/lib/installer-core.mjs:2390 沿目录链接删除该目标。
- Fix2 fixed: 校验旧版清单和二进制路径时同时识别 specrune 和 specrune.exe，不再根据当前平台推断清单的来源。
  Proof: plugins/codex/test/install.test.mjs:860，在 macOS 对 Windows 旧清单执行项目强制卸载，修复前退出 0，期望 1。修复后两种名称均退出 1，原清单和链接指向的文件保持不变。
- R3 verified: 复核 Fix2 的失败记录，确认两种旧清单路径均在共享安装器处理前受检。复跑 bin 目录链接用例，specrune 与 specrune.exe 两种名称均阻断强制卸载，清单和链接目标保持原样。

## Rounds

### Round 1 — 2026-12-21

Diff: 867343a4...3d9a310d，PR #203 归档后的独立复核。
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F4, F5
Verified: F1, F2, F3
Notes: 原任务验收项 3 尚有两条边界路径，转入本次修复跟踪。

### Round 2 — 2026-12-21

Diff: working tree vs 3d9a310d
Reviewer: specrune-check
Candidate: red
Verdict: red
New: none
Verified: F4
Notes: 6 个指定回归用例均通过，git diff --check 通过。F5 的原始场景已修复，跨平台旧清单仍需保护。

### Round 3 — 2026-12-21

Diff: working tree vs 3d9a310d
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Verified: F5
Notes: 6 个双清单与旧副本清理回归用例及 git diff 3d9a310d --check 均通过。跨平台场景使用两种文件名的旧清单在同一宿主测试，未在 Windows 上实测。
