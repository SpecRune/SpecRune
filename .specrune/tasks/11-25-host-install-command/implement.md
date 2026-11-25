# host install 实施清单

## 开工前

- [x] 确认既有安装链路：`npm i -g <插件包>` → `<安装器>` 无参等价 install（前置任务已归档）。
- [x] 确认 Go 侧无 spawn npm 先例，但 `core/internal/cli/autoupdate.go:628`/`:695` 有 Windows `.cmd` 处理可复用。
- [ ] `specrune task start`（需用户批准后）。

## 步骤

1. **映射真源** — 新增 `core/internal/specrune/hosts.go`：`HostInstaller`、`HostInstallers()`、`HostInstallerFor()`、`HostInstallCommands()`；`SkillsAdapters` 改为从中派生（`core/internal/specrune/skillsinstall.go:45` 保持导出名不变）。
2. **执行缝** — 新增 `core/internal/cli/hostrun.go`：`hostRunner` 接口 + 默认实现（`LookPath`、`Run`），Windows `.cmd`/`.bat` 走 `ComSpec /d /s /c`，复用 `isCmdShimPath`、`quoteWindowsArg`（`core/internal/cli/autoupdate.go:656`、`:710`）。
3. **命令实现** — 新增 `core/internal/cli/host.go`：`cmdHost` + `hostHelp`，接入 `core/internal/cli/cli.go:101-161` 的 `switch`（`case "host":`）。实现 PRD 的 R1–R5：参数解析、前置探测、顺序执行、`--dry-run`、失败兜底。
4. **去重** — `core/internal/cli/misc.go:229-235` 与 `core/internal/cli/cli.go:222` 改为引用 `specrune.HostInstallCommands()`，删除写死五行。
5. **测试** — `core/internal/cli/host_test.go`（stub `hostRunner`）：dry-run 零调用、正常顺序与透传、npm 缺失、安装器缺失、安装器非 0、未知 adapter 退出 2、`-g`/`--developer` 透传。更新 `core/internal/cli/init_test.go:125`、`core/internal/cli/help_contract_test.go:147-155` 的锁定断言。
6. **文档** — `.specrune/spec/cli-commands.md` 命令表加 `host install` 行（写盘、退出码）；`README.md` 与五个 `plugins/*/README.md` 增加 `specrune host install --adapter <a>` 推荐路径，保留手动两行作为等价方案。

## 验证命令

```bash
# 在 core/ 下（仓库根没有 go.mod）
cd core && go test ./internal/cli/... ./internal/specrune/...
cd core && go vet ./...
go run ./cmd/specrune host install --adapter opencode --dry-run
go run ./cmd/specrune host install --adapter nope      # 期望退出 2
go run ./cmd/specrune specs --check
task lint
task test
```

真实链路（可选，会联网）：`specrune host install --adapter opencode --dry-run` 与一次真实安装。

## 风险点

- `core/internal/cli/cli.go:222` 与 `misc.go:229-235` 的文案被两个测试逐字锁定：改真源必须同步改断言，否则 `go test ./internal/cli/` 红。
- Windows 下 `.cmd` 不经 `cmd.exe` 会直接失败（Go 1.19+ 行为），必须走 `ComSpec`。
- 子进程继承 stdio 后，测试里不能用真实 npm；必须注入 `hostRunner`，否则 CI 会联网。
- 安装器会回调全局 `specrune`，前置探测漏掉会得到一段 Node 侧报错，用户体验差。

## 回滚点

- 单 commit 可回退：`hosts.go` + `host.go` + `hostrun.go` 新增文件，其余是把硬编码换成函数调用。
