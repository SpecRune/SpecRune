# 注入流程修复（常驻连接 / 结构化 prompt 段 / 易变项增量 / 预算记账）

## Goal

把 SpecRune 在 Pi 宿主上的注入流程拉回需求规格 §4.3 的硬约束，并修掉调查中确认的
可观测性与正确性缺陷。参照同仓库已合规的 OpenCode 插件实现，不另造 transport；
领域逻辑（编译、渲染、状态推导）仍只留在 Go 一处。

## Confirmed facts（调查结论，含定位）

1. **pi 扩展逐轮 spawn CLI，违反 §4.3-3。** `.pi/extensions/specrune/index.ts`：
   `before_agent_start`(506) → `turnBreadcrumb`(338) → `safeCli`(256) →
   `execFileAsync("specrune", ["inject", …])`，每轮起一个进程；`TURN_CACHE_MS = 1500`(47)
   正是规格点名要消灭的上游补丁；`CLI_TIMEOUT_MS = 20000`(48) 使守护进程卡住时最多阻塞
   一轮 20s（首轮顺序两次 → 40s）。规格要求常驻连接、**200ms** deadline、超时降级。
   OpenCode 插件 `.opencode/plugins/specrune.ts` 已有合规 `DaemonClient`。
2. **用 `return systemPrompt` 整体替换，绕过 pi 结构化 prompt 段。** pi 类型
   `BeforeAgentStartEventResult` 只有 `message?`/`systemPrompt?`；事件携带可变的
   `systemPromptOptions`（含 `sections`/`appendSystemPrompt`），`extensions.md:101`
   推荐改段让 pi 追补 transcript delta。
3. **预算耗尽条目误记为「已注入」。** `core/internal/trellis/context.go:322` 用
   `strings.HasPrefix(m.Block, "[Trellis: not inlined")`，但 Block 以 `"=== <label> ===\n"`
   开头，永不命中 → 二进制与预算耗尽候选进 `Entries` 而非 `Dropped`，§4.4 失真。
4. **`hasContextExport` 只认行首**，`cd x && export TRELLIS_CONTEXT_ID=…` 会被二次注入。
5. **主会话注入无哨兵**（§4.3-2 要求），子代理 prompt 有。
6. **startupCache 无界**，仅 `session_shutdown` 清理。

## Requirements

- R1: pi 扩展逐轮注入不得 spawn 进程；改走守护进程常驻连接，单次 deadline 200ms，超时降级不阻塞。
- R2: 稳定上下文通过 pi 的结构化 prompt 段（`systemPromptOptions.sections`）注入，不再整体替换 systemPrompt。
- R3: 易变项（git、当前/活跃任务）拆出 systemPrompt，按变化以 append-only message 增量送达。
- R4: 预算耗尽与二进制候选如实记为 Dropped（含原因），并有测试。
- R5: 会话标识重复检测覆盖非行首写法。
- R6: 主会话注入块（section 与 message）均带哨兵，可识别去重。
- R7: startupCache 与逐轮去重表有界。

## Key Decisions

- D1（用户已裁决 2026-09-27）：**包含**易变项拆分为 message 增量。
- `session.context` 增 `stable`/`volatile` 两个渲染模式；`default` 输出逐字节不变
  （CLI / OpenCode / `--json` 不受影响）。
- 子代理 `context compile` 仍走 CLI 异步 execFile（非逐轮，缩小爆炸半径）。
- 移植 OpenCode 既有 `DaemonClient`，不新造 transport，不新增 RPC 方法。

## Acceptance Criteria

- [ ] AC1: pi 扩展对逐轮 `workflow.state` 与 `session.context` 的获取不再走 `execFile`
      spawn；改为进程内常驻 AF_UNIX 连接（源码可核，且由守护测试钉住）。
- [ ] AC2: `before_agent_start` 不再返回 `systemPrompt`；稳定文本写入
      `event.systemPromptOptions.sections`。
- [ ] AC3: volatile 块 + 面包屑仅在合并文本变化时作为 `specrune-runtime-context` message 送达，
      且以哨兵起头（§4.3-2）。
- [ ] AC4: 预算耗尽与二进制候选出现在 `Dropped` 且原因正确，截断但收入的出现在 `Entries`；
      该测试在删掉修复后变红（删除测试验证过）。
- [ ] AC5: `hasContextExport("cd x && export TRELLIS_CONTEXT_ID=y; foo")` 为 true（不再二次注入）。
- [ ] AC6: `session.context --mode default` 输出与改动前逐字节一致；`stable` 不含
      GIT/ACTIVE TASKS，`volatile` 不含 DEVELOPER/PATHS。
- [ ] AC7: `startupCache` 与逐轮去重表有上限，`session_shutdown` 仍全清。
- [ ] AC8: `go build ./...` / `go vet ./...` / `go test ./... -count=1` 全过；
      `specrune specs --check` 不新增悬空引用。
- [ ] AC9: 嵌入 `core/internal/trellis/piplatform/extension.ts` 与
      `.pi/extensions/specrune/index.ts` 逐字节相同。

## Out of Scope

- OpenCode 插件行为改动（已合规，仅作参照）。
- 新增 RPC 方法；daemon 侧 session context 的 TTL 缓存（登记为风险）。
- `default` 模式输出顺序调整。
- 自动合并到 master 的脚本化（工尾仍按 journal 既有流程：worktree 完成 → 合回 → 归档）。

## Risks / Deferred

- 每轮取 volatile 会执行 git 命令；用 200ms deadline 兜住最坏情况。若实测偏慢，
  另立任务在 daemon 侧加短 TTL 缓存。
- transport 重写回归窗口最大；改动集中在扩展单文件 + 其后端契约，可单文件回滚。
