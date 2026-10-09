# 既有测试与守护契约

## 1. 字节稳定 / stable-volatile 边界

### `core/internal/trellis/sessionctx_render_test.go`
| 测试 | 锁住的契约 |
|---|---|
| `TestRenderSessionTextDefaultByteStable`（:56-63） | `default` 模式输出**逐字节**等于 `goldenDefaultSessionText`（:13-49）。这是一个硬编码的 golden 串，钉住 CLI/OpenCode 的既有输出，拆分重构不得改动。 |
| `TestRenderSessionStableExcludesVolatile`（:67-79） | stable **必须**含 `## DEVELOPER` / `## PATHS` / `Archive:`；**不得**含 `GIT STATUS` / `RECENT COMMITS` / `CURRENT TASK` / `ACTIVE TASKS` / `MY TASKS` / `JOURNAL FILE`。 |
| `TestRenderSessionVolatileExcludesStable`（:81-93） | volatile **必须**含 GIT/CURRENT TASK/ACTIVE TASKS/MY TASKS/JOURNAL；**不得**含 `## DEVELOPER` / `## PATHS` / `## PACKAGES`。 |

注意：这些测试**只锁“哪些段在哪个半区”**，不锁 stable/volatile 两段自身的 hash 或字节稳定性——逐轮上下文没有 hash 标记（见 `sessionctx-render.md` §4）。

`core/internal/trellis/sessionctx_test.go:14-30`：`TestRenderSessionTextPathsLockArchiveLine` 钉住 PATHS 四条路径（含 `Archive:` 登记偏差）。

## 2. 快照落盘 / 保留策略

### `core/internal/trellis/snapshot_test.go`
- `TestSnapshotRetentionMatchesSpec`（:18-57）：`MaxSnapshotIndex==50 && MaxSnapshotFiles==50`；写入 62 份后索引裁到 50、磁盘文件 ≤50，并校验 latest 指向最新 ID（:65-70）。
- `TestSaveSnapshotCreatesIndex`（:78-87）：`SaveSnapshot` 必须写出 `index.json`。

### `core/internal/cli/context_compile_test.go`
- 单行 JSON 契约，四个键 `role/task/context/snapshotId` 恒在（:14-18,43-55）。
- `TestContextCompileResearchWithoutTask`（:70-98）：编译成功必须回传 snapshotId，且该快照能在 `ListSnapshots` 里查到（:88-97）——锁住“编译产出与看板可见是同一份”（§4.4）。
- `TestContextCompileImplementWithTask`（:126-158）：同上。
- `TestContextCompileImplementWithoutTaskFails`（:100-112）：错误须含“活跃任务”。

### `core/internal/console/console_test.go`
- `TestStatusSnapshotHasNoDaemonFields`（:41-67）：`/api/status` 载荷含 `snapshots` 键，且无守护进程字段（:66-67）。

## 3. hook-serve 往返与预算（全仓唯一真跑往返）

### `core/internal/cli/hookserve_test.go`
| 测试 | 锁住的契约 |
|---|---|
| `TestHookServeRoundTrip`（:49-101） | 帧协议 + `session.context`(stable/volatile) + `workflow.state` 三个方法能往返；stable 不含 GIT STATUS、volatile 含之；面包屑非空。 |
| `TestHookServeUnknownMethodReportsError`（:103-117） | 未知方法必须回带 `error` 字段（不是静默）。 |
| `TestHookServeSplitModeInOneCall`（:180-201） | `mode=split` **一次调用拿两段**；stable/volatile 必须分列，且 split 不填 `text`（:198-200）。 |
| `TestHookServeCallsAreIndependent`（:212-229） | per-call 语义：两次独立调用，第二次必须报改后的值（方向与常驻版相反）。 |
| `TestHookServeNewProcessAfterChildKilled`（:237-260） | 坏流下的桥干净退出、不回响应；新桥照常工作。 |
| `TestHookServeBudgetTier`（:267-280） | `session.context=800ms`、`workflow.state=200ms`、未知方法=200ms。 |
| `TestHookServeBudgetServesSlowContext`（:287-299） | 300ms 假派发在 800ms 档必须送达、在 200ms 档必须判超预算。 |

## 4. 插件/扩展源码文本断言（TS 无运行时）

### `core/internal/trellis/ocplatform/plugin_contract_test.go`
- `TestPluginDoesNotCallContextCompile`（:21-27）：源码**不得**出现 `"context.compile"`。
- `TestPluginInjectsPerTurnViaSessionContext`（:33-42）：必须出现 `"session.context"` / `"workflow.state"` / `mode: "split"`。
- `TestPluginHasNoBudgetConstants`（:54-61）：**不得**出现 `BUDGET_MS` / `CONTEXT_DEADLINE_MS` / `COMPILE_BUDGET_MS`。
- `TestPluginSpawnsPerCallHookServe`（:71-89）：必须 spawn `hook-serve`；不得有 `"daemon", "run"` / `daemon.token` / `node:net` / `detached: true`。
- `TestPluginHasNoResidentBridgeState`（:102-139）：不得有常驻复用结构；必须有 `child.stdin?.end()` / `child.kill()` / `detached: false` / `child.stdout?.on("close"`；必须有熔断 `MAX_SPAWN_FAILURES` / `RETRY_COOLDOWN_MS`。
- `TestPluginTicketRegexAcceptsWindowsPaths`（:150-162）：票据正则认路径前缀与 `.exe`。
- `TestPluginPushesVolatileViaContentNotParts`（:167-175）：易变段 push 用 `content` 字段，不得出现 `parts: [`。

### `core/internal/cli/pi_extension_bridge_test.go`
- 断言 extension.ts 源码含 `"session.context"` / `"workflow.state"`（:74-75）；per-call spawn `"hook-serve"`（:72）。

### `core/internal/cli/env_contract_test.go`
- 对内嵌 TS 的 `process.env` 扫描（§23.4 提到继续通过，:1291）。

## 5. 对“逐轮会话快照”的现有守护含义

- 现有测试**不含**任何“逐轮注入产生快照”的断言；相反 `plugin_contract_test.go` 明确禁止插件出现 `context.compile`，而快照唯一落点是 `CompileContext`。
- 任何新方案若在 hook-serve/插件里新增落盘，需新增往返测试（hookserve_test.go 是模板），并注意 §26.7 的文本断言方向（TS 侧不得出现预算常数/常驻结构）。
- stable/volatile 的字节稳定目前只由 `plugin_contract_test.go` / `pi_extension_bridge_test.go` 的**源码文本**守护，没有行为级 hash 断言——这正是本任务要补的观测缺口。
