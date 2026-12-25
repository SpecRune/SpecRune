# PR #212 安装器复审

本次编号对应 [jsfaint 在 363555c3 上的评审](https://github.com/SpecRune/SpecRune/pull/212#pullrequestreview-6501020825)，与原任务合入前的内部评审分开记录。

## Findings

### F1 · blocker · plugins/codex/src/goal-install.mjs:230

- PR open · 安装器只扫描回执，首次绑定在写入回执前可能丢失技能、程序或 Hook。
- Fix1 fixed · 运行时先在工作树根持共享锁，继续独占回执目录。安装器在同一工作树和已有回执目录上取得独占锁，覆盖检查、变更和回滚。缺少加锁程序、加锁失败和未确认成功均停止。
  Proof: `plugins/codex/test/goal/test_isolation.py:638` 起五例在 363555c3 上均失败。暂停 pin 时，项目卸载和原生插件升级都错误退出 0。暂停宿主卸载时，首次 pin 错误进入 running。暂停 finish 或 archive 时，安装器仅凭回执退出，未检测到锁。修复后五例均通过。另在 `plugins/codex/test/native-command.test.mjs:337` 独立持有目录锁，接入安装器前 goal install 错误退出 0，接入后项目、全局、独立入口均拒绝写入，释放后可重试。

### F2 · major · plugins/codex/src/goal-install.mjs:50

- PR open · JSON.parse 静默覆盖同一对象内的同名键，重写混合配置会丢失用户内容。
- Fix1 fixed · 回执与 Hook 共用解码后的逐对象键检查。宿主在初始化、技能和文件操作前检查，独立安装和卸载也检查原文。
  Proof: `plugins/codex/test/goal-install.test.mjs:235` 和 `plugins/codex/test/install.test.mjs:1999` 修前对顶层重复键和转义同名键错误退出 0。修后顶层、嵌套及转义用例拒绝变更，原文和受管文件均保留。

### F3 · major · plugins/codex/src/goal-install.mjs:287

- PR open · 独立安装对目标文件内全部 codex-hook 放行，无法区分实际受管命令。
- Fix1 fixed · 项目清单、CLI 命令和事件模板共同确认会话 Hook，保留同组其他用户命令。
  Proof: `plugins/codex/test/goal-install.test.mjs:257` 与 `plugins/codex/test/install.test.mjs:2026` 修前无清单的外来路径及有清单但篡改的路径均错误退出 0。修后这些输入和篡改参数、类型、超时、事件、matcher、数量及清单的用例均拒绝，真实宿主安装留下的合法命令与用户命令可共存。

## Rounds

### Round 1 — 2026-12-25
Diff: git diff --cached 363555c3，暂存树 e367e1a21548e9ecfec2884b20500194941b154d
Reviewer: specrune-check

- F1 reopened · blocker · `plugins/codex/src/install.mjs:577`。显式指定范围时，两层目录锁均生效。自动沿用全局宿主时，`npm/cli/lib/installer-core.mjs:1855` 可把另一项目 B 写入 projectDir，导致只锁 B，遗漏实际调用目录 A。临时 HOME 中用本机 CLI 和仓内模拟 Codex 注册全局，在 A 持有工作树锁并写 running 回执。在 A 执行 `uninstall -g` 退出 1，但 `uninstall --dir B` 退出 0，删除全局市场和清单。全局变更须同时保护两端。
- F2 verified · `plugins/codex/src/native-command.mjs:67`。核对修复前 Proof，重跑顶层、嵌套、Unicode 转义重复键测试，项目宿主和独立入口均拒绝变更，文件字节保留。
- F3 verified · `plugins/codex/src/goal-install.mjs:50`。核对修复前 Proof，重跑无清单、命令、类型、超时、事件、matcher、重复处理器和清单篡改用例。合法宿主清单与同组用户命令的对照通过。

Candidate: red
New: none
Reopened: F1
Verified: F2, F3
Notes: git diff --cached --check 与七项定向 Node 用例通过。核对本机 Goal Go 竞态检测、26 项隔离回归和三条安装路径各 22 个节点的通过记录。第一次 task pr 运行受临时目录别名及超时影响，待复测。
Verdict: red

- F1 Fix2 fixed · `plugins/codex/src/install.mjs:578`。自动沿用全局宿主时，按真实路径去重，对调用目录和指定项目分别检查可见工作树并在同一事务中持锁。
  Proof: `plugins/codex/test/install.test.mjs:2089` 修复前在 A 持锁时，`install --dir B` 和 `uninstall --dir B` 均错误退出 0，断言期望 1，后者移除了全局 Hook。修复后两项分别验证 A、B 任一端持锁或有运行中回执均拒绝变更，宿主状态和技能调用保持不变，释放后可重试。七项定向测试均通过。

### Round 2 — 2026-12-25
Diff: git diff --cached 363555c3，暂存树 d0441e41b292123a54ccd9ccb0916fadc0e69502
Reviewer: specrune-check

- F1 verified · `plugins/codex/src/install.mjs:578`。复核 Fix2 对照并重跑 `plugins/codex/test/install.test.mjs:2089`。自动沿用全局安装时，调用目录 A 和指定目录 B 都受保护。任一端持锁或有运行中回执时，安装和卸载均拒绝变更，释放后可重试。首次 pin 尚未写回执的竞态用例也通过。
- F2 verified · `plugins/codex/src/native-command.mjs:67`。核对修复前记录并重跑宿主和独立入口用例。顶层、嵌套及 Unicode 转义后重复的键均被拒绝，原文件字节保留。
- F3 verified · `plugins/codex/src/goal-install.mjs:50`。核对修复前记录并重跑独立安装用例。缺失或篡改清单、替换命令、参数、事件、matcher、类型、超时及重复处理器均被拒绝。合法宿主与同组用户命令可共存。

Candidate: green
New: none
Reopened: none
Verified: F1, F2, F3
Notes: 独立运行 git diff --cached --check 和 10 项定向 Node 测试均通过。已核对 Go 竞态检测、26 项隔离回归和三条安装路径各 22 个节点的通过记录。

主会话复核

- 本机 macOS arm64，`TMPDIR=/private/tmp DYLD_LIBRARY_PATH=/opt/homebrew/opt/node/lib WF_CODEX="$(command -v codex)" task pr` 通过，使用 Node 26.11.1。六组 Node 测试共 543 项，其中 Codex 148 项，无失败或跳过。核心 CLI、共享安装器和其他宿主的实现未改动。
- 早期运行遇到 macOS 临时目录路径别名、复制 Homebrew Node 后找不到动态库，以及既有的 npx 超时测试偶发失败。改用真实临时目录并显式提供动态库目录。独立 Node 24 也通过三项启动器测试。超时测试单独连续三次通过，未修改阈值。最终完整预检复用了 Go 已通过的 CLI 测试缓存。
- Goal 模块 `go test -race -count=1 ./...` 通过 12 项顶层测试。隔离与恢复通过 26 项，包含 5 项新增并发场景。全局插件升级竞态用仓内模拟 Codex CLI 驱动，其他步骤执行真实安装器及 Go 程序。
- 用预览包在 macOS arm64 上执行项目安装、默认全局插件和市场导出。最终修复重新打包后，真实 Codex CLI 0.180.0-alpha.5.1 在每条路径均完成 22 个检查点、4 个子线程和两次评审技能读取。响应和计划批准由本地回环服务模拟。其余三种目标只验证交叉编译与产物格式，未复测桌面 Persistent。
- PR #212 的目标为 main，已包含 #211 的合并提交 e2342177。全局安装器只保护调用位置与选定项目可见的工作树。

Verdict: green
