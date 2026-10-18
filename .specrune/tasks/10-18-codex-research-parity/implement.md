# 实施清单

- [x] 更新 `req:subagents#codex-delivery-recovery`：Codex research 的任务报告例外与无任务退化。
- [x] 改 Codex 内嵌 research 模板：身份核对 → 报告写入 → 与其它宿主同构的证据卡 → 文件边界。
- [x] 扩展 research 模板一致性测试，覆盖 DSH/Codex 与安装副本。
- [x] 用当前源码的安装命令刷新本仓 Codex 受管副本与管理哈希。
- [x] 在 `core/` 下运行定向及全量 Go 测试；运行 `specrune spec check`、`git diff --check`，核对原检出目录未变化。

## 验证记录与现存门禁

- `go test ./...`：清理继承的跨宿主会话环境变量后通过；首次运行因环境里同时存在 Codex/测试注入的 Claude 会话 ID，`TestDispatchResolvesSessionBoundTask` 按身份冲突契约失败。
- 干净临时目录执行 `go run ./cmd/specrune init --codex`：安装模板与内嵌源逐字节相同、TOML 可解析、受管 SHA-256 匹配。
- `specrune specs --check`：真实错误 0；文档示例提示 67。`git diff --check`、`gofmt -d` 与任务清单校验通过。
- 初次检查基于 `dd12d5b`：本机 `golangci-lint` 2.15.0 全量检查有 7 处位于未改文件的告警，CI 钉定 2.14.0 有其中 6 处；`--new-from-rev=HEAD` 为 `0 issues`。上游随后在 `c827147`、`d8bd9cd` 修复这些既有告警。本分支变基到上游 `6aae4b9` 后，使用 CI 钉定 2.14.0 重跑全量 lint：`0 issues`。
- `go fix -diff ./...` 在变基前列出未改文件的已有现代化建议；本次改动的 Go 测试文件无命中。
