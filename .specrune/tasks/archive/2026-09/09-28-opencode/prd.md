# OpenCode 逐轮注入快照补齐

## Goal

让无子代理派发的 OpenCode 宿主（及共用同一注入链的 Pi 宿主）也能产生「注入快照」，
补齐逐轮注入**稳定段**的字节稳定可观测性——看板不再恒空，前缀缓存是否失效可回放。

## Confirmed Facts

- 快照唯一落盘点是 `CompileContext` 末尾的 `SaveSnapshot`（`core/internal/trellis/context.go:402`）；
  `CompileContext` 唯一产品调用点是 `context compile`（`core/internal/cli/context.go:208`），
  只由子代理派发触发。OpenCode 不做子代理派发（§23.2-3），故 `.trellis/.specrune/snapshots/` 恒空。
- 逐轮注入走 `session.context`（OpenCode `mode=split`，Pi `mode=stable`），渲染唯一实现是
  `renderSessionMode`（`cli/context.go:124`），CLI 直调与 hook-serve 桥共用 `localSessionContext`（`cli/context.go:100`）。
- 会话上下文自带 stable/volatile 二分（`sessionctx.go:263-290`），但整链**没有 hash / 字节稳定标记**。
- 看板与 `snapshot diff` 复用只需 `SnapshotMeta.{id,createdAt,hash,bytes,kind,...}` + `Block`；
  `Entries/Dropped/Limits` 可空（`console.go:291-317`、`DiffSnapshots` 快速路径依赖 `Hash`）。
- 硬约束：§23.2-5「逐轮路径不产生注入快照」、§26.6「不改 trellis 领域逻辑」、
  `cli/context.go:272-276`「每轮极快且无副作用」、§26.5「绝不阻塞推理循环」。
  仓库约定：**改行为先改规格**（沉淀在 §27）。

## Requirements

- 在 `localSessionContext` 渲染后，仅当 `mode∈{stable,split}` 时，对**稳定段**（`RenderSessionStable`）
  计算 `sha256`；与「同一会话上一次会话快照」的 hash 相同则**不写盘**。
- 变化时落一份会话快照：`Meta.Kind="session"`、`ContextKey=<会话键>`、`Hash`、`Bytes`、
  `TaskRef/TaskName`（取自活跃任务，可空）、`Block=稳定段全文`；`Entries/Dropped/Limits` 空，`Stable=false`。
- 共用现有索引与 50 份上限；会话快照的 `Latest` 键独立于子代理（按 kind 命名空间），互不覆盖。
- 记录是 **best-effort**：失败静默吞掉，绝不改变 `session.context` 的返回，绝不阻塞注入。
- `snapshot list` 与看板需能区分类型（会话 / 子代理）。

## Acceptance Criteria

- [ ] 连续多轮、稳定段字节不变时，`snapshot list` 条目不增长（无新会话快照文件落盘）。
- [ ] 稳定段变化后，`snapshot list` 出现一份 `Kind=session` 新快照，`snapshot diff <旧> <新>` 能定位首个差异行。
- [ ] 会话快照带 `kind:"session"`/`hash`/`block`，可被看板与 `snapshot diff` 原样消费。
- [ ] 子代理 `context.compile` 快照行为不回归（既有记录缺 `kind` 时按 subagent 处理）。
- [ ] 记录失败时 `session.context` 仍返回注入文本（不因观测失败丢注入）。
- [ ] `go test ./...` 与 `task lint` 通过。

## Key Decisions

| # | 决策 | 结论 |
|---|---|---|
| D1 | 记录对象与触发时机 | **稳定段、仅字节变化时落盘**（写盘低频，冲击最小） |
| D2 | 触发点归属 | **共用 Go `session.context`**（两宿主同时覆盖，单一实现；§23.3 加注记） |
| D3 | 索引与保留 | **共享索引 + `Kind` 类型标记**，50 份共享上限 |

## Out of Scope

- 不改宿主 TS（`ocplatform/plugin.ts`、`piplatform/extension.ts`）。
- 不给 OpenCode 补子代理派发（§23.3 非目标维持）。
- 不记录 volatile 段；不引入分类保留额度或跨进程文件锁（记为已知风险，见 design §6）。

## Open Questions (blocking)

- 无。

## Artifact Status

- `prd.md` ✅ / `design.md` ✅ / `implement.md` ✅
- `research/` 7 份取证 ✅
- `implement.jsonl` 4 条 / `check.jsonl` 3 条 ✅
