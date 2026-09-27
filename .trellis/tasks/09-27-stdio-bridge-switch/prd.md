# 注入链切换：OpenCode 改走 hook-serve stdio 桥

> 父任务 `09-27-rpc-stdio` 的第二个子任务。契约见 `09-27-spec-daemon-retire`。
> **本任务结束时套接字与 stdio 两条路同时活着**——这就是回滚点。

## Goal

让 OpenCode 插件与 Pi 扩展走同一条注入链：各自 popen 一个常驻
`specrune hook-serve` 子进程，走 stdio 帧管道。

守护进程在本任务结束时**仍可运行**，只是 OpenCode 不再连它。这样做的理由：
若 e2e 失败，可以只回退本任务，不必连带回退规格与删除。

## Requirements

### B1 OpenCode 插件改 popen

- `plugin.ts` 的 `DaemonClient`（`:190-352`）替换为 stdio 客户端，
  协议与分帧对齐 Pi 侧 `HookBridge`（`extension.ts:113-248`）：
  `Content-Length` 分帧、`{id, method, params}` 请求、字符串 `error` 响应。
- **不要复用 `ipc/jsonrpc.go`**——它带 `jsonrpc` 字段与 `token`，
  而 hook-serve 的协议刻意不含这两样（`hookserve.go:56-73`）。
  这是 `extension.ts:241`/`:212` 与 Go 侧形状不兼容的原因，不是 bug。
- spawn 参数对齐 `extension.ts:120-125`：`cwd=repoRoot`、
  `env: {...process.env, SPECRUNE_REPO: root}`、
  `stdio: ["pipe","pipe","ignore"]`、`windowsHide: true`。
- 保留熔断：连续 3 次失败 → 冷却 30s（`plugin.ts:116-120`）。
- 保留 `plugin.ts:198` 的 16 条微缓存作为失败降级路径。
- 删除 `plugin.ts` 里的套接字专属代码：`readDaemonToken`（`:69-83`）、
  `resolveSocketPath`/`normalizeSocketPath`（`:42-67`）、
  `socketReachable`（`:96-111`）、`ensureDaemon`（`:122-169`）。

### B2 `hook-serve` 接管缓存与预算

- `sessionctxcache`（现 `daemon/sessionctxcache.go`，实测 120 行）移入 `hook-serve`。
  键、TTL 1s、上限 256、NUL 分隔全部沿用（`:60-62` 的防路径歧义理由保留）。
- **失效改为哨兵文件 mtime 比对**：写操作在 `.trellis/.runtime/` 落一个
  哨兵文件；子进程每次请求 `os.Stat` 比对 mtime，变了就清该仓库条目。
  取代 `daemon/watch.go`（实测 202 行 fsnotify）+ `broadcastStateChanged` 漏斗。
  净简化：CLI 写操作天然被覆盖，而现在的 watcher 恰恰看不见它们。
- 命中与未命中必须共用同一个 `splitResult`（`daemon/handler.go:270` 要一并搬），
  两份渲染逻辑分叉等于缓存变成「有时新有时旧」。
- 缓存是加速器：miss / 失效都只是退回现算。

### B3 预算分档在桥这一侧统一

- `session.context` → 800ms，其余方法 → 200ms。**契约落点已随前序任务迁移**：
  分档数字沿用 §25.2（`需求规格.md:1363-1368` 的表格，数字不变），
  而「生效点移到桥这一侧」的**权威表述是新节 §26.2**（`需求规格.md:1426-1442`）。
  实现照 §26.2 走。
- 生效点在 `cli/hookserve.go` 侧按方法查表；TS 侧不再自带 deadline 常数。
- **顺带修掉 Pi 的活 bug**：`extension.ts:48` 至今是单一
  `CONTEXT_DEADLINE_MS = 200`，`send()`（`:238`）对所有方法统一使用——
  §25.2 的 800ms 分档**只落到了 OpenCode**（`plugin.ts:374-375`）。
  按 §25.1 自己的分析，Pi 的稳定段/易变段至今每轮静默超时。
  这是 §25 已授权的修复，不是本次新增需求。
- 删除 `plugin.ts:374-375` 的两个常量与
  `plugin_contract_test.go` 中对应的文本断言（断言对象不存在了）。

### B4 测试先行

`plugin_contract_test.go:8-14` 说明 TS 无运行时，5 条全是文本断言，
换传输层**一条都不会红**。改之前先扩 `cli/hookserve_test.go`：

- split 模式一次调用拿两段（不付两次 git 代价）
- 缓存命中：两次相同请求，第二次不重新构建上下文
- 哨兵 mtime 变化后失效，且**前缀相同的仓库不被误清**（NUL 分隔的回归闸门）
- 子进程异常退出后扩展能重建
- 预算分档：`session.context` 不因 200ms 而超时

## Acceptance Criteria

- [ ] OpenCode 端到端：`SPECRUNE_PLUGIN_DEBUG=1 opencode run --standalone --print-logs`
      出现「注入 STABLE N 字节」与「注入易变段 N 字节」两行（§25.4 口径）。
- [ ] **Pi 端到端首次出现同样两行**——这是 B3 修的 bug 的验收信号，
      修复前 Pi 只有面包屑。
- [ ] 守护进程缺席时注入链**完整工作**——这是 `hookserve.go:75-79` 写明的原意。
- [ ] 连续两轮注入（间隔 > 1s 且期间改了源码）时，volatile 段的 GIT STATUS
      是最新的——验证哨兵 mtime 生效，不吃纯 TTL 的亏。
- [ ] `specrune task start` 后 1s 内的下一次注入不显示旧任务状态
      ——覆盖失效质量这一退化点。
- [ ] `go test ./...` 全过；B4 的五个新用例存在且通过。
- [ ] `plugin.ts` 中无 `node:net` 引用、无 `daemon run` spawn、无 token 读取。
- [ ] **守护进程此刻仍可运行**（`specrune daemon status` 正常）——
      这是本任务的可回滚性保证，若已消失说明提前越界动了删除。

## Out of Scope

- 不删除任何 daemon 代码（那是 `09-27-daemon-teardown`）。
- 不改 shell 票据机制（`plugin.ts:624-651`）——它本来就是文件机制。
- 不改 `trellis` 包领域逻辑。
- 不优化 `BuildSessionContext` 的 372ms 本身。

## Risks

| 风险 | 缓解 |
|---|---|
| TS 侧改动无自动验证 | B4 测试先行；e2e 是最终护栏 |
| 误复用 `ipc/jsonrpc.go` 导致协议不匹配 | B1 已写明「不要复用」及原因；hook-serve 往返测试会挡住 |
| 子进程泄漏（宿主退出后残留） | 绑定宿主生命周期、spawn 时 `detached: false`（对齐 `extension.ts`） |
| 缓存搬进子进程后多窗口各持一份 | 单仓库下 N=1；已在规格写明 |
