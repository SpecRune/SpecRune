# Review ledger

## Findings

### F1 · blocker · plugins/codex/src/install.mjs:533

Evidence: 项目根下有项目清单，`.codex` 链接到另一个目录，其中有三个模板角色和标准 Hooks。在隔离目录运行 `uninstall -g --dir <项目>/.codex`，退出码为 0，三个角色和 hooks.json 均被删除，项目清单仍在。违反验收项 3。
- R1 open: 校验只查真实路径的父目录，遗漏链接所在的项目清单。全局写入前应同时检查指向同一根目录的项目清单，加入目录链接回归用例。

- Fix1 fixed: 分别检查指定目录、解析链接后的目录与工作目录所属项目的安装清单，拒绝对同一目录进行跨范围操作。
  Proof: plugins/codex/test/install.test.mjs:792，链接入口卸载在修复前返回 0，断言要求 1。修复后从链接和真实目录两种入口调用均拒绝，三个角色与 Hooks 都保留。
- R2 verified: 已复核 Proof，链接与实际目录两个入口的全局卸载均被拒绝，项目文件保留。

### F2 · major · plugins/codex/src/install.mjs:562

Evidence: 用其他宿主的 specrune-install.json 和对应文件执行 `status -g --dir <宿主根> --json`，实测返回 installed=true，files 列出其他宿主的文件。违反验收项 2。
- R1 open: status 提前返回绕过全局清单归属校验，查询和自动探测均可能认错安装。应让读取及写入遵循相同的清单归属约定。

- Fix1 fixed: 查询和自动探测复用全局清单检查，拒绝识别其他宿主的清单。
  Proof: plugins/codex/test/install.test.mjs:808，外部清单查询在修复前返回 0，断言要求 1。修复后查询、安装、卸载均返回 1，原清单和文件不变。
- R2 verified: 已复核 Proof，外部清单的查询、安装和卸载已统一拒绝，清单和文件均保持不变。

### F3 · blocker · plugins/codex/src/install.mjs:569

Evidence: 在隔离项目将 `.codex/agents` 链到用户 Codex 的 `agents/`，用户目录含三个未改动的模板。项目无清单，执行 `uninstall --scope project` 未加 `--force` 即返回 0，用户目录内角色数从 3 降为 0。违反验收项 3。
- R2 open: 项目侧只检查宿主根是否重叠，遗漏子目录链接。需要在项目侧同样保护子代理目录，验证卸载不会删除用户角色。

- Fix2 fixed: 项目和全局复用同一项配置链接检查。目标目录内的 agents、hooks.json 和清单为链接时，读写均在执行文件操作前停止。
  Proof: plugins/codex/test/install.test.mjs:825，项目卸载在修复前返回 0，断言要求 1。修复后返回 1，三个全局子代理均保留。
- R3 verified: 已复核 Proof，两个范围均在操作文件前检查配置链接。项目卸载命中 agents 目录链接时退出 1，三个全局角色仍在。

## Rounds

### Round 1 — 2026-12-21

Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F1, F2
Verified: none
Notes: 对照四条验收项、安装器规范、CLI 帮助和回归测试，使用临时 HOME 和独立项目复现上述问题。git diff --check 通过。

### Round 2 — 2026-12-21

Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F3
Verified: F1, F2
Notes: 两项定向回归和 git diff --check 均通过。另用隔离目录复现项目子目录链接导致的跨范围删除。

### Round 3 — 2026-12-21

Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Verified: F3
Notes: 复核安装范围选择、清单归属、Hooks 合并和卸载路径，F1、F2、F3 三条定向回归全部通过，git diff --check 通过。本轮仅写审查记录。全仓升级超时用例由主审另行核查。
