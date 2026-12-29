# Review ledger

## Findings

### F1 · blocker · npm/cli/lib/goal-runner.mjs:321–335

Evidence: PRD 第 3 项要求进度不符或异常返回时不能误判成功。用隔离下游项目与真实 CLI，只改丢失确认后的 `status` 响应。`confirm-implement` 后把 `step` 从 `2.2` 改成 `99.99`，终端仍显示“可恢复（resume）”。`confirm-review` 到达终点后把 `round` 从 `1` 改成 `-1`，终端仍显示“已完成授权范围”。前台只检查了推进后的步骤号格式，终点未核对评审轮次。两次原命令都以 1 退出，没有重放。
- R1 open: 核对原请求与新进度对应的步骤和轮次。无法确认时提示保留现场并人工核查。为上述两种异常响应补回归。
- Fix1 fixed: 对照原许可或接续时的待确认状态核对步骤、操作和轮次，仅确认复审结果才增加一轮。跨步骤时原许可无法核实新编号，提示人工检查，不推断自定义编号。待下一轮独立复验。
  Proof: red first — npm/cli/test/goal-e2e.test.mjs:191 修复前断言失败，步骤 99.99 仍提示可恢复，轮次 -1 仍提示已完成授权范围。修复后两例均提示人工核查，四项定向测试通过。暂停修复、确认归档超时均仅追加一次状态查询，业务提交和归档各一次。

- R2 verified: 核对了失败记录和第 191 行断言。新步骤无法从原许可核实时转人工，复审轮次异常也不再提示已完成。

### F2 · blocker · npm/cli/lib/goal-runner.mjs:476–481

Evidence: 第 2 项验收要求在已知原运行时核对一次。信号撤权的 catch 吞掉了 GuardTimeout。两个视角独立复现。SIGINT、SIGTERM 的撤权超时都只报“撤权结果未知”和“已停止”。用真实 CLI、模拟 Pi 及真正的 SIGINT 丢弃已落盘的撤权响应，跟踪不到后续 status，另行查询才确认已撤权。显式 cancel 能正确核对。
- R2 open: 停止在途工作后，只对守卫超时核对原运行一次，保留非超时失败的原提示和非零退出，不重发撤权或补写回执。补充信号分支回归。
- Fix1 fixed: 只响应首次中断。信号处理时暂存撤权超时，等在途进程退出后再由前台统一核对。其他撤权失败保留原提示，待独立复验。
  Proof: red first — npm/cli/test/goal-e2e.test.mjs:247 修复前 SIGINT 漏查状态，连续 SIGTERM 和 SIGINT 又发了一次撤权。修复后两例均在模型退出且临时目录清理后只查询一次，退出码 2 的撤权失败仍不追加查询，七项定向测试通过。代理新增清理顺序检查，F1 断言现位于 npm/cli/test/goal-e2e.test.mjs:196。

- R3 verified: 第 247 行失败断言能捕获漏查和重复撤权。独立复审确认查询时子进程及其临时目录已清理，普通错误仍保留旧提示。另以实际信号和 900 毫秒写入延迟对照，单信号和连续信号都只撤权、查询各一次。

## Rounds

### Round 1 — 2026-12-29

Diff: working tree vs 3f736cf0
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F1
Verified: none

`git diff --check`、两个 Node 模块语法检查、Go `TestHookServeBudget*` 和现有三项超时回归通过。另用隔离项目复验 `pause-fix` 与 `confirm-archive`，两次均只追加一次 `status` 查询。恢复后仅新增一次业务提交、一次归档。

### Round 2 — 2026-12-29

Diff: working tree vs f8e92ac0, 74969edbb5e23df74b373d503b469ecaea488bb0
Mode: fan-out (requirements, engineering)
Lens: requirements · LensCandidate: red
Lens: engineering · LensCandidate: red
Candidate: red
Verdict: red
New: F2
Verified: F1

合入上游 #232 后并发只读复审。需求视角复核 F1、验收和七份规范，工程视角复核数据流、错误分支、语法、格式、vet、Go 时限与四项前台回归。两个视角均发现 F2，按较高严重度记录。前后比对代码、任务文件及工作树状态，未变化。

### Round 3 — 2026-12-29

Diff: working tree vs f8e92ac0, 3748ea1eb5b95a641fd3ee49d003a662c13a5b78
Mode: fan-out (requirements, engineering)
Lens: requirements · LensCandidate: green
Lens: engineering · LensCandidate: green
Candidate: green
Verdict: green
New: none
Verified: F2

两名新审查者并发只读核对。需求视角复核五项验收、平台边界、七份规范和用户说明。工程视角复验 F2、数据流、异常分支、清理顺序及回归强度。七项前台定向测试、三轮 Go 时限测试、vet、格式与语法检查通过。主会话复核前后工作树、差异和任务材料均未改变，F1 与 F2 均已验证。完整交付检查见[复验记录](verification.md)。
