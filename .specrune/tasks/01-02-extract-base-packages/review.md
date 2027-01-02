# Review ledger

## Findings

### F1 · minor · .specrune/spec/cli-contract.md:34
Evidence: 迁出后 `core/internal/specrune/paths.go`、`platform.go`、`io.go` 已不存在（现为 `core/internal/disk/...`），但 live spec 仍留 5 处旧路径：`.specrune/spec/cli-contract.md:34`（paths.go）、`:36`（platform.go）、`:52`（platform.go）、`.specrune/spec/task-workflow.md:194` 与 `:196`（io.go）。本步已同步另外 7 个 spec 文件的同类路径（disk-format.md、cli-command-surface.md、engineering.md、injection-chain-impl.md、storage-guidelines.md、agent-plugin-contract.md），这两处漏改。
- R1 deferred: 纯文档漂移，不触发门禁（`TestSpecCheckGate`、cli env contract 测试均绿）；prd Out of Scope 把规格最终收口交给收尾子任务 `01-02-retire-specrune-package`（其 prd 验收第 2 条覆盖「规格与目录文档已同步到 9 包结构」）。收尾任务一并改，或父会话本轮顺手改这 5 处路径。

### F2 · nit · core/internal/archtest/direction_test.go:25
Evidence: 允许表里 `decisions: {"disk", "specrune"}` 仍放行 decisions→specrune，但迁移后 decisions 实际只 import `specrune/internal/disk`（`grep -rhoE '"specrune/internal/[a-z]+"' core/internal/decisions/*.go` 只剩 disk）。这条允许边是迁移前残留，会让未来的 decisions→specrune 反向依赖静默通过。
- R1 deferred: 允许边表是许可清单不是实际边清单，prd 只硬性规定 `disk: {fslock, jscompat}`、`config: {disk, tracker}` 且要求无环；不阻塞。可选收窄为 `{"disk"}`。

### F3 · nit · core/internal/cli/credproc_windows.go:15
Evidence: 注释仍写 `specrune/hookproc_windows.go`，该文件已移到 `core/internal/disk/hookproc_windows.go`（未改动文件里的注释，迁移后变陈旧）。
- R1 deferred: 纯注释，无行为影响。

## Rounds

### Round 1 — 2027-01-02
Diff: working tree vs HEAD (8d7bdd66)
Reviewer: specrune-check
Candidate: green
Verdict: green
New: F1, F2, F3
Verified: none

Checks:
- `cd core && gofmt -l .` → 空；`go fix -diff ./...` → 空；`go vet ./...` → 通过；`golangci-lint run ./...` → No issues found；`go build ./...`、`task build` → 通过。
- `cd core && go test ./...` → 全绿（cli 271.6s、specrune 132.6s、mem 5.8s，其余 ok/cached；FAIL 0）。
- `go test ./internal/archtest/ -count=1 -v` → 4 passed；`go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` → 18 passed。
- 测试规模核对：`internal/specrune` 128 个 `_test.go`、`internal/archtest` 3 个、`internal/cli` 87 个；全仓 `func (Test|Benchmark|Fuzz|Example)*` 1837 vs HEAD 1835（仅新增 archtest 的 2 个尺寸测试，无删除）。
- 负例（在仓库外临时副本 `/tmp/neg` 复跑，仓库未改动）：加未登记包 → `core/internal/unregpkg 不在允许表内` 红；加 `disk → specrune` 未登记边 → `方向不允许` 红；`internal/cli/big.go` 1201 行 → `超过单文件上限 1200` 红；删掉豁免表里的 `store.go` → `已不存在：从 exemptFileLines 删除` 红。
- 行为核对：19 个迁出文件与 HEAD 原件做词法级比对（忽略 package 行、导出大小写重命名、`disk.`/`config.` 限定符与 import），无逻辑/字符串字面量改动；`active.go + platform.go` 与 `disk/platform.go + specrune/active.go` 合并词法多重集只差 package 行、`fmt`↔`disk` import、`disk.` 限定符与拆出的 `const`。213 个改动文件的同口径比对只出现限定符、import、局部变量避让重命名（`config`→`onDisk`/`cfgYAML`）与一处测试路径字面量（`core/internal/specrune/paths.go`→`core/internal/disk/paths.go`）。
- 兼容别名/转发函数：`type/var/const X = disk|config.Y` 与单表达式转发函数 grep 均无命中；`specrune` 未再声明已迁出的导出符号；`NewKernelLock` 是跨包构造必需（`workflow_store.go:252`），非别名。
- 依赖方向：`disk → {fslock, jscompat}`、`config → {disk, tracker}` 与源码 import 一致，无环；两包均不 import 任何上下文包。
- 磁盘格式/CLI 输出：无字符串字面量改动，`.specrune/spec` 9 个改动文件均为路径/测试位置同步。

Notes:
- `task npm:test`（1/162 失败：`ensureGlobalCli：EACCES 不重试` 清理临时目录 EPERM）与 `task plugins:test`（1 失败：dsh `quarantineLegacy`）在本机 Windows 红，但 `git diff HEAD -- npm plugins` 为空，失败在未改动的 JS 测试，与本 diff 无关；`task lint`、`task test`、`task build` 三段绿。
- 待提交步骤（design.md）：纯移动提交与断言提交分开、负例结果写进提交说明；当前工作区全部改动未暂存（`git diff --cached` 为空）。
