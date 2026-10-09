# 注入链切换：OpenCode 改走 hook-serve stdio 桥

> 父任务 `09-27-rpc-stdio` 的第二个子任务。契约见 `09-27-spec-daemon-retire`。
> **本任务结束时套接字与 stdio 两条路同时活着**——这就是回滚点。

## Goal

让 OpenCode 插件与 Pi 扩展走同一条注入链：各自每次调用 popen 一个
`specrune hook-serve` 子进程，**每帧一进程、用完即毁**，走 stdio 帧管道。

守护进程在本任务结束时**仍可运行**，只是 OpenCode 不再连它。这样做的理由：
若 e2e 失败，可以只回退本任务，不必连带回退规格与删除。

## Requirements

### B1 桥改为 per-call：每帧一进程，用完即毁

- `plugin.ts` 的 `DaemonClient`（`:190-352`）替换为 stdio 客户端，
  协议与分帧对齐 Pi 侧 `HookBridge`（`extension.ts:113-248`）：
  `Content-Length` 分帧、`{id, method, params}` 请求、字符串 `error` 响应。
- **每次调用 spawn 一个 `hook-serve`，发一帧读完一帧就终止它**。
  **不做逐轮复用**——复用原本只为省掉重复的上下文构建，而实测证明那个节省从不发生
  （见 B2 与 §26.3）。因此**不需要**常驻结构：child 引用、`pending` 请求表、
  按 id 配对响应、`alive()` 存活探测、跨调用的 `buf` 累积，全部删除。
  一次调用只发一帧、只读一帧，所以也不存在「响应被错配」的可能。
- **不要复用 `ipc/jsonrpc.go`**——它带 `jsonrpc` 字段与 `token`，
  而 hook-serve 的协议刻意不含这两样（`hookserve.go:56-73`）。
  这是 `extension.ts:241`/`:212` 与 Go 侧形状不兼容的原因，不是 bug。
- spawn 参数对齐 `extension.ts:120-125`：`cwd=repoRoot`、
  `env: {...process.env, SPECRUNE_REPO: root}`、
  `stdio: ["pipe","pipe","ignore"]`、`windowsHide: true`、`detached: false`。
- 保留熔断：连续 3 次 spawn 失败 → 冷却 30s（`plugin.ts:116-120`）。
  **per-call 下熔断比原设计更要紧**：每轮都 spawn，二进制缺失会让每轮都失败，
  熔断是唯一的止血手段。
- 保留 `plugin.ts:198` 的 16 条微缓存作为失败降级路径。**它不是加速器**，
  桥不可用时才用——与被删的进程内缓存是两回事。
- 删除 `plugin.ts` 里的套接字专属代码：`readDaemonToken`（`:69-83`）、
  `resolveSocketPath`/`normalizeSocketPath`（`:42-67`）、
  `socketReachable`（`:96-111`）、`ensureDaemon`（`:122-169`）。

### B2 删除缓存与哨兵失效（不搬入）

> 原设计是「`sessionctxcache` 移入 hook-serve + 哨兵 mtime 失效」，**已作废**。
> 推翻它的实测见 §26.3：缓存 TTL 1s，而 `session.context` 每轮只调一次、
> 轮次间隔秒到分钟，**缓存永远命中不了**。每轮都付满 372ms 是既成事实，
> 常驻进程唯一的收益从未兑现。

- **删除 `core/internal/cli/sessionctxcache.go`（215 行）与 `sessionctxcache_test.go`
  （188 行）**——per-call 之后进程内不存在缓存，没有可测的对象。
- **删除哨兵失效的整条链路**：`cli.go` 的写方法表与 `repoRootOfParams` 失效函数、
  落哨兵的调用点，以及 `task.go` 里为补漏而加的显式 touch。
- **删除 `cachedSessionContext` 包装**，`hookDispatch` 直接调 `localSessionContext`。
  §26.3 原先要求「命中与未命中共用同一渲染路径」的约束**自动满足**——
  只有一条路径了，不需要约束。
- **`renderSessionMode` 保留**（`context.go`）：它是 split 渲染的唯一实现，
  与缓存无关。
- `daemon/sessionctxcache.go`（120 行）**保持原样**——守护进程必须仍可运行，
  删它属于 `09-27-daemon-teardown`。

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
- 预算分档：`session.context` 不因 200ms 而超时（800ms 档通过 / 200ms 档判超时）
- **per-call 语义**：连续两次调用各自拿到正确且独立的结果，不存在跨调用污染
- **子进程在两次调用之间被杀掉，下一次调用照常工作**（无「重起」逻辑需要测）
- spawn 失败时降级到 TS 微缓存；连续 3 次后进入 30s 冷却并告警

**删除**（per-call 之后没有可测对象，这是删除的正确性证据而非测试缺口）：
缓存命中、哨兵 mtime 失效、前缀相同仓库不误清、条目上限等
`sessionctxcache_test.go` 全部用例，连同该文件与 `sessionctxcache.go`。

## Acceptance Criteria

- [ ] OpenCode 端到端：`SPECRUNE_PLUGIN_DEBUG=1 opencode run --standalone --print-logs`
      出现「注入 STABLE N 字节」与「注入易变段 N 字节」两行（§25.4 口径）。
- [ ] **Pi 端到端首次出现同样两行**——这是 B3 修的 bug 的验收信号，
      修复前 Pi 只有面包屑。
- [ ] 守护进程缺席时注入链**完整工作**——这是 `hookserve.go:75-79` 写明的原意。
- [ ] **连续两轮注入（间隔 > 1s 且期间改了源码）时，volatile 段的 GIT STATUS
      必然是最新**——不再需要验证失效管道，每个进程都是全新的。
- [ ] `sessionctxcache.go` / `sessionctxcache_test.go` 已删除；
      `cli.go` 无哨兵失效链路；`task.go` 无为补漏加的显式 touch。
- [ ] TS 侧**无常驻复用结构**：不保存 child 引用、无 `pending` 请求表、
      不按请求 id 配对响应、无 `alive()` 存活探测。
- [ ] `go test ./...` 全过；B4 的五个 per-call 用例存在且通过。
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
| 子进程泄漏（宿主退出后残留） | 每次调用**读完就终止**，无长命进程可泄漏；`detached: false` |
| **每轮多付约 18ms 进程启动** | 相对 372ms 的 git 成本约 5%；换来 §26.3 的整类故障消失 |
| **二进制缺失导致每轮都 spawn 都失败** | per-call 下熔断比原设计更要紧——3 次失败 / 30s 冷却是唯一止血手段（§26.5） |
