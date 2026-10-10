# 拆除守护进程：删除 daemon 与 socket 平台层

> 父任务 `09-27-rpc-stdio` 的第三个子任务。
> 前置：`09-27-spec-daemon-retire`（规格已改）、`09-27-stdio-bridge-switch`（两条路已并存）、
> `09-28-inject-bridge-behavioral`（注入桥熔断/快败/微缓存三项行为基线已取证）。
> **本任务动刀删除，不可逆。**

## 前置条件（来自 09-28-inject-bridge-behavioral 的 check pass）

- **跑任何 Pi e2e 前先同步安装副本**：`.pi/extensions/specrune/index.ts` 落后
  `core/internal/trellis/piplatform/extension.ts` 6 行（缺 6f032a8 的缓存命中
  debug 行）。`.pi` 是 gitignored，`git status` 不会提示它旧了——直接复制 core
  源文件过去（**不要用 `specrune update`**，它会卡在 `.trellis/workflow.md`
  改动确认上）。此坑已让本仓库 e2e 静默测过一轮旧代码。
  **已闭合（2026-09-28 14:49 核验）**：两侧各 1040 行、`git diff --no-index`
  零差异。
- **AC5 补验（受阻项，可与本任务并行）**：「Pi 注入内容确实到达模型」在
  2026-09-28 10 时被 10 个 provider/模型全拒（zai 429 配额 **22:11:38 重置**、
  opencode 403），受阻未验证。补验 harness 与命令留档在
  `C:\Users\jiasui\AppData\Local\Temp\opencode\bridge-evidence\`，
  见 `09-28-inject-bridge-behavioral/prd.md` 的 AC5 与取证结果段。
  不阻塞本任务（本任务删 Go 侧 daemon/socket，与 Pi 到模型一环无交集）。
  **已闭合（2026-09-28 14:54 补验通过）**：用户将 pi 默认模型改为
  `opencode/space-bunny-free` 后一次成功——`--no-tools` 禁工具，模型仅凭
  系统提示注入内容复述出 5 项独有事实；证据
  `bridge-evidence\results\b4-verify-*.txt`。

## Goal

删掉守护进程层，净减约 3,700 行 Go。删除后 `specrune` 的每一个功能都在进程内完成。

**为什么能删**：没有一条依赖是正确性必需的。四类客户端全部有替代路径
（父任务 PRD 的「已确认事实 1」），且 `cli/cli.go:476-486` 的 `a.call`
在 20 处调用点里已有 17 处进程内 fallback——它们今天只是降级路径，
本任务把它们升为唯一路径。

## Requirements

### T1 塌陷跨进程自调用

- 删除 `cli/cli.go:476-486` 的 `a.call` 间接层与
  `daemon.CallWithFallback`。20 处调用点（`context.go` 5 / `misc.go` 5 /
  `session.go` 1 / `task.go` 9）改为直接调 `trellis.*` 或 `cli` 内的进程内实现。
- 3 处 `local=nil` 的硬依赖：`repo.register`/`repo.unregister` 随 T3 一起消失；
  `subagent.list` 的 handler 返回常量 `[]`（`daemon/handler.go:126-130`），
  自研 spawn 链路删除后已无生产者，一并删。

### T2 删除 daemon 包与平台层

| 目标 | 行数 |
|---|---|
| `internal/daemon/` 整目录 | 2,353 prod |
| `internal/ipc/jsonrpc.go` | 319 |
| `platform/afunix.go` + `peercred*.go` | 273 |
| `platform/lock.go` | 127 |
| `platform/autostart*.go` | 338 |

- `internal/ipc/frame.go`（78 行）**保留**——`hook-serve` 在用。
- `internal/ipc/methods.go`（443 行）**部分保留**：`SessionContextResult`、
  `WorkflowStateResult` 等类型被 CLI 结构体引用，只删方法常量与死 params 类型。
  逐个确认，不整文件删。
- 同时删掉 10 个零调用者方法：`daemon.reload`、`workflow.phase`、
  `task.rename`、`task.listContext`、`task.validate`、`task.setBranch`、
  `task.setScope`、`task.setMeta`、`snapshot.get`、`snapshot.diff`。
- 删 `session.handshake`：协议版本协商失去对象。
- 删 `daemon/notify.go`（127 行）：看板的 SSE 退化为既有的 5s tick
  （`console/console.go:511,543` 的注释明写这是设计好的降级路径）。

### T3 删除仓库注册表（D1）

- 删 `repos.json` 全部读写路径：`cli/misc.go:296-437` `cmdRepo`（4 个子命令）、
  `cli/misc.go:727-731` 注册表 fallback、`daemon/repo.go`（240 行）、
  `ipc` 的 `repo.*` 4 个方法常量与 handler 分支。
- **净收益**：`需求规格.md:1182-1190` 与 `cli/misc.go:392-400` 记录的
  「清理了但守护进程又把死路径写回」整类静默出错，从此不可能发生。

### T4 删除 daemon 命令族与契约

- CLI：`daemon run/start/stop/status/logs/restart/install-autostart/uninstall-autostart`
  （`cli/daemon.go` 446 行整文件）。
  连带 `cli/help_test.go`、`cli/parity_test.go:56,64`、
  `cli/entrypoint_test.go:13,52`、`cmd/specrune/main.go:3` 的单二进制说明。
- 环境变量：删 `SPEC_RUNE_SOCKET`、`SPECRUNE_NO_DAEMON_SPAWN`；
  保留 `SPECRUNE_BIN`、`SPECRUNE_REPO`、`SPECRUNE_PLUGIN_DEBUG`。
  同步 `cli/env_contract_test.go:56`。
- **不写迁移代码**（D2）：项目尚未发布，无存量安装。存量 autostart 条目
  若存在，让用户自行处理，不保留 Unregister 路径。

### T5 看板去 daemon 化

- `console/console.go`：删 `startNotifyWatch`/`stopNotifyWatch`（`:160-181`）、
  `onDaemonEvent`（`:191-203`）、`daemon.status` 调用（`:284`）、
  `subagent.list` 调用（`:485`）、`WatchNotifications`（`:173`）。
  `--no-daemon` 读盘 + 5s tick 从降级分支升为**唯一**路径。
- **删掉状态区，不留占位**（D3）：`web/src/app.ts:93` 状态点、
  `:317` 版本号（改读构建期常量）、`:319-325` pid/运行时长/监听器、
  `:330-331` 控制台地址/协议版本、`:286` 子代理计数（恒为 0）；
  `web/src/types.ts:36,167-168` 的 `daemonVersion`/`daemon`/`daemonUp` 字段。
  删掉守护进程后「后台有没有东西在跑」恒为「无」，任何替代显示都是撒谎。
- `web/` 改完跑 `npm run build`（`vite.config.ts:11` 输出直写
  `../core/internal/console/webroot`），否则 Go 侧 embed 的还是旧产物。

## Acceptance Criteria

- [ ] `core/internal/daemon`、`platform/afunix.go`、`platform/peercred*.go`、
      `platform/lock.go`、`platform/autostart*.go` 在仓库中不存在。
- [ ] `specrune daemon` 子命令不存在；`specrune --help` 无 daemon 条目。
- [ ] `grep -ri "daemon" core/` 除历史注释（如 `hookserve.go:75-79` 解释
      「刻意不走守护进程」）外无实质命中。
- [ ] `go build ./...` + `go vet ./...` 在 Windows 通过（仓库 spec 要求双平台）。
- [ ] `go test ./...` 全过。
- [ ] 每个原本 `local=nil` 的命令已删除或已有进程内实现——
      逐个核对 `cli/misc.go` 原 3 处。
- [ ] `specrune console` 能启动并正确显示任务状态（无 daemon 路径）。
- [ ] `specrune task *` / `context` / `inject` / `packages` / `specs` /
      `session record` / `snapshot list` 全部在守护进程缺席下正常工作。
- [ ] 端到端：OpenCode 与 Pi 双侧注入仍正常（承前一子任务的验收信号）。
- [ ] 净减 ≥ 3,000 行 prod Go（`cloc` 或等价手段计量）。
- [ ] 现有 `SPECRUNE_PLUGIN_DEBUG=1 opencode run --standalone --print-logs`
      仍输出注入日志——**证明删除没有打断前一子任务的成果**。

## Out of Scope

- 不改 `trellis` 包领域逻辑。
- 不改子代理派发链路（`subagent.list` 本就是常量空集，无可派发逻辑）。
- 不动 `web/` 之外的任何前端资产。
- 不清理用户目录下的 `daemon.sock`/`pid`/`token`/`lock` 残留文件
  （无存量安装，见 D2）。

## Risks

| 风险 | 缓解 |
|---|---|
| `methods.go` 类型被 CLI 结构体引用，整文件删会编译不过 | T2 已标注部分保留；implement 时逐个确认 |
| 删 `a.call` 时漏改某处调用点 | `go build` 兜底；验收第 4 条逐个核对原 3 处硬依赖 |
| 看板删了 SSE 后前端白屏或空转 | 5s tick 是既有实现（`console.go:543`）；改完必须实际起一次看板 |
| webroot 构建产物未同步，Go embed 旧 JS | T5 已显式要求跑 `npm run build`；验收要求实际起看板 |
| 删除动作不可逆 | 前置子任务保证注入链已独立可用；本任务失败可回退到前一子任务状态 |
