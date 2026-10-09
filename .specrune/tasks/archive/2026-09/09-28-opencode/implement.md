# 实施清单：逐轮会话快照

> 本文件是执行顺序与验证手段，不替代 PRD / 设计。改行为先改规格（步骤 0）。

## 0. 规格先行（不可跳过）

- [ ] 在 `docs/需求规格.md` 追加 **§27 逐轮会话快照（2026-09-28 追加）**：目标、契约（稳定段、变化时落盘、
  `Kind=session`、共享索引与 50 保留、best-effort 不阻塞）、非目标、守护机制。
- [ ] §23.2-5 就地加注「已由 §27 改写」（保留原文，不重排编号）。
- [ ] §4.4 加一行指针指向 §27。
- [ ] §26.6 声明 carve-out：本任务新增的会话快照领域函数属 §27 授权。

## 1. 数据模型（`core/internal/trellis/snapshot.go`）

- [ ] `SnapshotMeta` 增 `Kind string \`json:"kind,omitempty"\``。
- [ ] `latestKey` 扩为 kind 感知：session → `"session|"+contextKey`；其余键形不变。
- [ ] `LoadLatestSnapshotMeta` 增 kind 参数（或新增 `LoadLatestSessionSnapshotMeta`）。
- [ ] 新增 `SaveSessionSnapshot(repoRoot, contextKey, stableText, taskRef, taskName string) (*SnapshotMeta, error)`：
  - 算 `sha256(stableText)`；与 `LoadLatestSessionSnapshotMeta` 的 `Hash` 相同则**直接返回 nil**（不写盘）；
  - 否则组装 `SnapshotRecord{Meta{Kind:"session",...}, Block: stableText}` 并 `SaveSnapshot`。

## 2. 子代理快照标类型（`core/internal/trellis/context.go`）

- [ ] `CompileContext` 组装 `SnapshotRecord` 时设 `Meta.Kind = "subagent"`（旧记录空值仍视为 subagent）。

## 3. 落点接线（`core/internal/cli/context.go`）

- [ ] `localSessionContext` 在 `renderSessionMode` 之后：
  - `mode=="stable"` 用 `res.Text`；`mode=="split"` 用 `res.Stable`；其余 mode 跳过。
  - best-effort 调 `SaveSessionSnapshot`，错误吞掉（不阻断响应）。
  - `TaskRef/TaskName` 取 `ctx.CurrentTask`（nil 时留空）。

## 4. CLI 展示（`core/internal/cli/misc.go`）

- [ ] `snapshot list` 增「类型」列：`Kind=="session"` 显示 `会话`，否则 `子代理`。
- [ ] 确认 `snapshot show/diff` 无需改（复用 `Block`/`Hash`）。

## 5. 看板（`web/`）

- [ ] `web/src/types.ts` 的 `SnapshotMeta` 增 `kind?: string`。
- [ ] `web/src/app.ts` 行内加类型徽章（会话 / 子代理）。
- [ ] `task build:console` 重建 `core/internal/console/webroot`（前端有改动才需跑）。

## 6. 测试与守护

- [ ] 新增 `core/internal/trellis/session_snapshot_test.go`：
  - 同 stable 文本两次 → 只落一份；换文本 → 再落一份；
  - `Kind=="session"`、`Block`/`Hash` 正确、`ListSnapshots` 可见。
- [ ] `hookserve_test.go` 新增往返：`session.context mode=stable` 后 `ListSnapshots` 出现 `Kind=session`；再调一次条目不增。
- [ ] 更新 `snapshot_test.go` 适配 `latestKey` / Kind（保留 50 上限断言）。
- [ ] 确认 `plugin_contract_test.go` / `pi_extension_bridge_test.go` 仍通过（TS 无改动，仍禁 `context.compile`）。

## 7. 验证命令

```bash
# 在 core/ 下
go test ./...
go vet ./...
# 仓库根
task lint
task build        # 确认二进制可构建（webroot 已更新）
```

## 8. 风险点 / 回滚

- 风险点：`snapshot.go`（索引键改动）、`cli/context.go`（热路径新增 I/O）、`web/src/app.ts`（前端构建产物）。
- 回滚：移除 `localSessionContext` 的记录调用即回现状；`Kind` 追加字段与旧记录兼容，无数据迁移。
