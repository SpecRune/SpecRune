# Review ledger

## Findings

### F1 · major · plugins/dsh/skills/specrune-goal/SKILL.md:42–60

Evidence: 入口要求检查绑定，缺失或未激活时停止写入，仅例外允许父子交接和归档。`.specrune/workflow.md:281–285,352–366` 允许先用 `--no-start` 创建任务，用户随后明确确认激活。首次 `task current --json` 返回有效 `contextKey`、`source: none`，退出 1。与技能第 21–26 行和 `task-workflow.md:119–121` 同轮确认要求冲突。首次 SDK 实验由脚本直接启动。补入前置查询后，未绑定和已绑定同一计划的两种情况都能实际激活并创建目标。
- R1 open: 区分首次明确确认的计划与激活后丢失绑定。核对工作树、会话、任务身份和已有目标，只允许用户明确确认后首次启动。启动后确认原任务已绑定且进行中再创建目标。不放宽继续和恢复时的限制。

## Rounds

### Round 1 — 2026-12-31
Diff: a5ad91b7 → e0ec979b
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F1
Verified: 无

单人只读核对四个 DSH 文件及 9 份客户端记录。两套桌面宿主的目标契约各 38 项通过。额外无安装模拟通过 8 项，跳过依赖宿主的组。语法、差异、安装包哈希和冻结目录核对通过。

### Fix 1

- F1 fixed — 仅在用户直接确认首次激活、没有未完目标、会话和任务身份已核实时，允许同一计划已绑定或尚无指针。启动后必须复核同一会话绑定同一任务实例且状态为 `in_progress`，才能创建目标。续轮和恢复不适用此例外。
- Proof: `plugins/dsh/skills/specrune-goal/SKILL.md:45–69`，`plugins/dsh/test/goal-host-contract.test.mjs:909` 的「J. 首次确认允许同一计划或尚未绑定，续轮和恢复不得自行重绑」在修复前因缺少首次明确确认和有效 `contextKey` 的条件而断言失败，修后通过。goal-host-contract 与 package 两组在 DSH NEXT、DeepSeek Harness 各通过 65 项。无宿主通过 44 项，仅跳过宿主组。

### Round 2 — 2026-12-31
Diff: a5ad91b7 → 90b6ba48
Reviewer: specrune-check
Candidate: green
Verdict: green
New: 无
Verified: F1

- F1 verified: `plugins/dsh/skills/specrune-goal/SKILL.md:56–68` 只允许用户确认的首次启动，创建前再次核对绑定。`plugins/dsh/test/goal-host-contract.test.mjs:909–916` 在修前文本首条断言失败，修后通过。真实客户端的同一计划、未绑定计划均可同轮激活。取消后不自动重绑。

独立复跑 16 项技能和包契约、两种桌面模块各 21 项，核对两套各 65 项测试、无宿主对照和 10 组真实 SDK 日志。协调会话核对冻结树、工作区和任务原件均未变。模型回答为回环脚本。

### Round 3 — 2027-01-02

Diff: 5cede0ee → b2251f51
Reviewer: specrune-check
Candidate: green
Verdict: green
New: 无
Verified: F1

- 上游移除工作流命令并完成技能改名后，核对首次激活例外、续轮禁止重绑及 `specrune-retro`。插件只注册一份与包内文件一致的目标技能，工作流命令注册数为零。
- 合并预览通过 `task pr`、`go vet ./...` 和规格检查。Go 全库、502 项 Node 通过，Node 无跳过。既有模拟 npx 的 200 毫秒用例初次未记到调用，单独三次和全量复跑通过，时限及断言未变。DSH 测试目录单跑 91 项，两套桌面安装的宿主模块各 65 项，隔离 SDK 的 10 组场景通过。使用本机模拟回答，未操作桌面界面。
