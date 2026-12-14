# Review ledger

## Findings

### F1 · minor · core/internal/cli/lifecycle.go:33
Evidence: 本轮新增的 req:core/ui-guidelines#single-reader 要求「一次问答只能用一只读取器」，而
`confirmPrompt` 自建 `bufio.NewReader(a.Stdin)`，与 `chooseOption` 用的 `a.lineReader()` 并存；
`update` 的「继续？确认 → 冲突菜单」正是这条路径。同类位置：`core/internal/cli/import_flow.go:934`
的 `pickBackupIndex`。
- R1 open: 见上。
- Fix1 fixed: 两处改用 `a.lineReader()`，删掉各自的 `bufio` import。
  Proof: 无运行时差异可证——WSL pty（`script -qec` 一次性喂 `y\n1\n`）下变异体与修复体输出逐字节
  一致：canonical 模式按行交付，双读者抢读在本仓各交互入口不可复现。故按 `minor` 定级、按读 diff
  结算，不主张测试红。
- R2 verified: diff 复核两处均只剩 `a.lineReader()`，`bufio` 已从两个文件的 import 块移除，
  `go build ./...` 与 `gofmt -l` 干净。

## Rounds

### Round 1 — 2026-12-14
Diff: 工作树 vs HEAD（f8eba8e2 代码提交、d8faca40 规范提交之后）
Reviewer: 主会话（`inline: weaker freshness`，本会话无子代理派发工具）
Candidate: red
Verdict: red
New: F1
Verified: none
Notes: 同轮跑了 `go build ./...`、`go vet ./...`、`gofmt -l`、`go test ./...`（全绿，cli 273s）、
`specrune specs --check`、`specrune task validate`；实测体积 14.50 MB（基线 16.35）、
`go list -deps` 无 charm、管道零 ESC、`CLICOLOR_FORCE=1` 有 ESC、`--json` 零 ESC 且单值可解析。
pty 手测覆盖 init 预览（默认/改单项/选类型）、workflow 选择（有效/非法重问/EOF 兜底）、
update（确认 + 六项冲突菜单 + 默认项标 `[2]`）。逐条对 PRD 验收：5 条全部满足。

### Round 2 — 2026-12-14
Diff: 同上 + F1 修复（`lifecycle.go`、`import_flow.go`）
Reviewer: 主会话（`inline: weaker freshness`）
Candidate: green
Verdict: green
New: none
Verified: F1
Notes: 修复后重跑 `go build ./...`、`go vet ./internal/cli`、`gofmt -l internal/cli`、
`go test ./internal/cli`（274s 全绿）；pty 复跑 update 确认→冲突菜单仍正常。
Promote: 无——本轮对规范的五处修改属 PRD R8 交付物（撤销 09-27 裁决并同步现状），不是从 design
里抽出的可推广规则，不需要另走 `specrune-finish-work` 的提升步骤。
