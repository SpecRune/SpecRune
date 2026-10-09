# Pi 侧对照与 hook-serve 桥

## 0. 澄清：`core/internal/trellis/platform.ts` 不存在

该路径没有文件。Pi 侧宿主逻辑的实际位置是 `core/internal/trellis/piplatform/extension.ts`（`go:embed` 见 piplatform/embed.go:24,49，落盘为 `.pi/extensions/specrune/index.ts`）。`core/internal/trellis/` 下的 `.ts` 只有 `ocplatform/plugin.ts` 与 `piplatform/extension.ts`。

## 1. hook-serve 的方法表与帧协议在哪

- 命令入口：`core/internal/cli/cli.go:94`（case "hook-serve"），实现 `cmdHookServe`
- 方法表：`core/internal/cli/hookserve.go:152-193` `hookDispatch`，**只有两个方法**：
  - `session.context`（:154-172）：解析 `repoRoot/mode/contextKey`，走 `localSessionContext`，回填 `Text/Stable/Volatile/Status`
  - `workflow.state`（:173-188）：解析 `repoRoot/contextKey/prompt`，走 `localWorkflowState`，回填 `Block/Skipped/Status`
  - 默认分支返回 `未知的 hook 方法 %q`（:189-190）
- 帧协议：LSP 式 `Content-Length`，实现在 `core/internal/ipc/frame.go`（被 `ipc.ReadMessage` / `ipc.WriteMessage` 调用，hookserve.go:31,66）。**刻意不走 jsonrpc/token**（hookserve.go:18-20；ipc/methods.go:5-10 说明方法表退役、只剩 frame.go 协议）。
- 预算档位表：hookserve.go:79-99（`session.context=800ms`，其余默认 200ms）
- 响应形状：`hookResponse` hookserve.go:136-145
- 请求形状：`hookRequest` hookserve.go:128-132（`id/method/params`）

## 2. 是否支持新增一个「记录快照」类方法？

**技术上很容易**：在 `hookDispatch` 的 switch 加一个 case 即可（hookserve.go:152），帧协议与响应结构都能容纳（`hookResponse` 可按需加字段，:136-145）。默认预算 200ms（:83-84），若新方法要跑 git 则需在 `hookServeBudgets` 登记更高档（:79-81）。

**但规格层面被明确禁止**：§23.2-5 “逐轮路径不产生注入快照——快照只由 context.compile 落（§4.4）”；§26.6 “不改 trellis 包的领域逻辑（任务、会话、快照、git 读取）”。详见 `spec-constraints.md`。

## 3. 两个宿主调的是同一组方法吗？

**方法名同一组**（`session.context` + `workflow.state`），**模式用法不同**：

| | 方法 | mode | 调用点 |
|---|---|---|---|
| OpenCode | `session.context` | **split**（一次两段） | plugin.ts:404 |
| OpenCode | `workflow.state` | — | plugin.ts:438 |
| Pi | `session.context` | **stable**（单独） | extension.ts:733（`fetchContext(..., "stable")` :544-552） |
| Pi | `session.context` | **volatile**（单独） | extension.ts:755 |
| Pi | `workflow.state` | — | extension.ts:756（`fetchBreadcrumb` :555-563） |

两侧都在 `hookDispatch` 的同一张方法表里被解析（hookserve.go:154,173）——`mode` 是 `session.context` 的参数，`split`/`stable`/`volatile` 都由 `renderSessionMode` 处理（cli/context.go:124-156）。差异只在宿主侧调用次数：OpenCode 一次 split，Pi 两次单段。

## 4. Pi 逐轮注入细节（extension.ts:722-806）

- 稳定段缓存在 `stableCache`（每会话每根一次，:526,731-749），进 `systemPromptOptions.sections["specrune-context"]`（:791-793），老宿主退化整体替换 `systemPrompt`（:796-805）。
- 易变段+面包屑逐轮取，与上一轮 `lastTurn` 逐字节相同则**不重复送达**（append-only，:764-779）。
- 降级：桥不可用（两次都 null）保留上一轮块、本轮不追加（:780-782）；熔断同 OpenCode（:250-270）。

`pi_extension_bridge_test.go:74-75` 在源码文本上断言 Pi 侧出现 `"session.context"` 与 `"workflow.state"` 两个字面量。
