# 执行计划 — 注入流程修复

> 发布顺序：先 Go（可独立测试），再 TS transport，最后同步嵌入副本与规格。
> 每个阶段结束跑一次验证命令，再进入下一阶段。

## 0. 前置检查

- [ ] 在 `core/` 下 `go build ./...` 通过（确认起点干净）。
- [ ] 确认 `.pi/extensions/specrune/index.ts` 与
      `core/internal/trellis/piplatform/extension.ts` 当前逐字节相同。

## 1. Go：预算记账修复（P2a）

- [ ] `core/internal/trellis/context.go`：`materialized` 增 `Inlined bool`；
      `materializeFile` 在二进制、预算耗尽两分支置 false；`CompileContext` 改用 `!m.Inlined`。
- [ ] 新增/补测试（`core/internal/trellis/context_test.go` 或就近已有测试文件）：
      预算耗尽 → Dropped + 原因；二进制 → Dropped；截断收入 → Entries。
- [ ] 验证：`go test ./internal/trellis/ -run Context -count=1`

## 2. Go：上下文渲染的 stable / volatile 拆分（D1）

- [ ] `core/internal/trellis/sessionctx.go`：新增 `RenderSessionStable` 与
      `RenderSessionVolatile`；`RenderSessionText` 一行不动（default 输出逐字节不变）。
- [ ] `core/internal/cli/context.go`：`localSessionContext` 的 mode switch 增
      `stable` / `volatile`；`contextHelp` 补模式说明。
- [ ] `core/internal/daemon/handler.go`：`sessionContext` switch 同步增两个模式。
- [ ] 测试：stable 不含 GIT/ACTIVE TASKS；volatile 不含 DEVELOPER/PATHS；
      default 输出与改动前逐字节一致（回归锚）。
- [ ] 验证：`go test ./internal/cli/ ./internal/trellis/ -count=1`

## 3. TS：pi 扩展重写（P0 / P1a / D1 / P2b / P3）

改 `core/internal/trellis/piplatform/extension.ts`（唯一真源）：

- [ ] 移植 `specRuneDir()` / `resolveSocketPath()` / `readDaemonToken()` / `DaemonClient`
      （含分帧、令牌现读、200ms 预算、重连、微缓存）。
- [ ] `before_agent_start`：stable → `sections["specrune-context"]`（哨兵前缀）；
      volatile + breadcrumb → 变化时才 message（哨兵前缀）；
      删除 `return systemPrompt`。
- [ ] 常驻连接的降级路径：不可达/超时 → 保留上次块，不阻塞。
- [ ] `hasContextExport` 改整串匹配。
- [ ] `startupCache` / 去重表设 LRU 上限。
- [ ] 更新顶部契约注释（spawn → 常驻连接；section 机制）。

## 4. 同步嵌入副本与规格

- [ ] 把 extension.ts 覆盖到 `.pi/extensions/specrune/index.ts`（保持逐字节相同）。
- [ ] `docs/需求规格.md`：§4.3 记录 pi 结构化 section 机制与「易变走 message 增量」；
      §13.3/§13.4 校准 TS 侧 socket/环境读取。
- [ ] 若 `env_contract_test.go` / `pi_extension_bridge_test.go` 因新读取或去重逻辑变红，
      按契约表补登记、按新语义更新断言（不得放宽守卫）。
- [ ] 验证：`go test ./internal/cli/ -count=1`（含嵌入资产与 env 契约守护）。

## 5. 全量验证

- [ ] `go build ./...`
- [ ] `go vet ./...`
- [ ] `go test ./... -count=1`
- [ ] `golangci-lint run ./...`（若本机可用）
- [ ] `specrune specs --check`（悬空引用不新增）

## 风险文件与回滚点

| 文件 | 风险 | 回滚 |
|------|------|------|
| `piplatform/extension.ts` | transport 重写，回归窗口最大 | 单文件还原 + 同步 `.pi/` 副本 |
| `context.go` | 记账语义变化 | 字段独立，直接还原 |
| `sessionctx.go` | 新增函数，不改 default → 低 | 直接还原 |
| `docs/需求规格.md` | 规格编号只追加，不改既有 §号 | `git checkout` 该文件 |

## 预启动检查

- [ ] 三份工件齐备（prd/design/implement）。
- [ ] `implement.jsonl` / `check.jsonl` 均有真实条目。
- [ ] `specrune task start` 在 worktree 内执行（绑定本会话，记录分支 `fix/injection-flow`）。

## 显式不做

- 不改 OpenCode 插件行为（它已合规，仅作参照）。
- 不新增 RPC 方法。
- 不给 `default` 模式换输出顺序。
- 不做 daemon 侧 session context 的 TTL 缓存（登记为风险，必要时另立任务）。
