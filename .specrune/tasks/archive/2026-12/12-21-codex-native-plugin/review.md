# Review ledger

## Findings

### F1 · blocker · plugins/codex/src/native-plugin.mjs:116-134,155-177

Evidence: PRD 验收 2 和 req:codex-host#codex-native-plugin 要求保留用户设置并拒绝来源不明的目录。使用隔离的真实 Codex 安装后，向配置追加 `["plugins"."specrune@specrune-local".options]` 和 `extra = true`，卸载返回 0，用户子表被删除。已有 `["marketplaces"."specrune-local"]` 指向外部目录时，预览返回 0，安装会把来源改成本次路径，回退又将 Codex 生成的带引号表头当成用户并发修改，留下错误登记。只含另一个 `["marketplaces"."other"]` 的正确配置也可触发回退残留。
- R1 open: 对带引号的父表做一致的归属检查，无法确认时在运行 CLI 前停止。验证用户子表、外部市场和回退场景中配置均得到保护。
- Fix1 fixed: plugins/codex/src/native-config.mjs:35 与 plugins/codex/src/native-plugin.mjs:230 统一识别引号键，回退也核对 Codex 沿用的父表引号。
  Proof: plugins/codex/test/native-plugin.test.mjs:127,294,332 修复前同名外部市场和用户子表未抛错，真实 CLI 对其他带引号市场安装后回退失败。修复后三项通过，另测 :342 故障后按原字节回退。
- R2 verified: 核对 :127、:294、:332 和 :342 的回归断言。隔离运行 Codex 时拒绝外部同名市场，带引号的用户子表阻止卸载并保留原文，其他市场可以共存。

### F2 · blocker · plugins/codex/src/native-command.mjs:31-61

Evidence: PRD 验收 3 要求防止重复注入。使用隔离的真实 Codex 配置 `[[hooks.SessionStart]]`、`[[hooks.SessionStart.hooks]]`、`type = "command"` 以及三引号多行字符串，命令正文另起一行写 `specrune codex-hook`。预览和安装均返回 0，用户 Hook 与新插件同时注册。另一个市场的 `["plugins"."specrune@workflow-lite-local"]` 也未阻止预览和登记。
- R1 open: 冲突检查应覆盖跨行命令和带引号的插件表，无法确认时在任何写入前退出，保留已卸载插件的信任记录作为反例。
- Fix1 fixed: plugins/codex/src/native-command.mjs:61 改读同一份 TOML 字符串投影，覆盖引号表、多行命令与转义。
  Proof: plugins/codex/test/native-command.test.mjs:116-122 修复前引号键、转义插件名和跨行命令预览均返回 0，期望 1。修复后三项通过，信任记录、注释及说明反例均不误报。
- R2 verified: 复测带引号的插件登记和多行命令，安装与预览均在写盘前退出。转义键和残留信任记录的正反例通过。

### F3 · major · plugins/codex/src/install.mjs:543

Evidence: 共享安装器在 `npm/cli/lib/installer-core.mjs:2486` 的只读查询路径也调用 `detectOtherScope`。在隔离环境中成功执行原生插件安装后，原有 `status --json` 和 `status --scope project --json` 均返回 1，无 JSON 输出，只要求先卸载插件。此回归会中断现有宿主状态查询。
- R1 open: 在项目安装时执行冲突保护，保留只读宿主状态查询的返回契约。
- Fix1 fixed: plugins/codex/src/install.mjs:544,911 限定为 install，直接编程调用也经过互斥检查。
  Proof: plugins/codex/test/install.test.mjs:589-599 修复前登记插件后 status 返回 1，期望 0。修复后 JSON 与登记前一致，默认安装与强制安装仍被拦截。
- R2 verified: 安装真实原生插件后，status --json 及显式 --scope project 查询均成功且返回合法状态。默认安装仍在初始化前拒绝重复登记。

### F4 · major · plugins/codex/src/native-command.mjs:44-47

Evidence: PRD 验收 3 和 req:codex-host#codex-native-plugin 要求反向安装也受保护。仅在目标项目 `.codex/config.toml` 登记 `[plugins."specrune@specrune-local"]`、`enabled = true` 时，原生插件预览正确拒绝，但 `install --scope project --dry-run` 和 `install --force --dry-run` 均返回 0 并计划初始化项目。反向检查只读了用户配置。
- R1 open: 按项目安装器实际目标目录和用户目录检查插件登记，覆盖显式 `--dir` 及 `--force`，在自动初始化前阻止冲突。
- Fix1 fixed: plugins/codex/src/native-command.mjs:45 同时核查用户目录与实际目标 .codex 中的注册。
  Proof: plugins/codex/test/native-command.test.mjs:212-218 修复前 --dir 与 --force 的项目预览在目标已有插件时返回 0，期望 1。修复后被拦截且未初始化项目。
- R2 verified: 仅在目标项目登记插件时，--dir 配合 --force 的预览和安装均拒绝写入，目标未创建 .specrune。

## Rounds

### Round 1 — 2026-12-21
Diff: working tree vs upstream/master，包括未跟踪的插件源文件和测试。
Reviewer: independent specrune-review
Candidate: red
New: F1, F2, F3, F4
Verified: none
Notes: 使用真实 Codex CLI 运行 `node --test plugins/codex/test/native*.test.mjs`，24 项通过，零跳过。另用临时 HOME、CODEX_HOME 和项目复核配置归属、重复注册、卸载、禁用恢复及旧命令兼容性，发现以上缺口。三个事件、模板、共享资产隔离和独立命令打包方向与任务一致。规格已覆盖插件职责，暂无另需提升的长期决策。本轮仅写本账本，完整预检和会话运行证据由协调会话核对。

Verdict: red

### Round 2 — 2026-12-21
Diff: git diff upstream/master，包含暂存的代码、测试、打包与规格变更。
Reviewer: independent specrune-review
Candidate: green
New: none
Verified: F1, F2, F3, F4
Notes: 逐项核对修复前失败断言与当前实现。task lint 通过，启用真实 Codex 的安装器和 npm 打包测试通过 100 项，无跳过。额外用临时用户目录、项目及真实 Codex CLI 交叉验证原四项复现、其他插件和市场配置保留、市场源和缓存缺失后的重装。插件复用现有三事件模板，状态查询未声明信任，未引入新的共享资产。职责已写入 req:codex-host#codex-native-plugin，无新增待提升决策。全量预检与 app-server 会话结果由主会话记录。
Verdict: green
