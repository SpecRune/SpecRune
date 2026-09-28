# OpenCode 逐轮注入接线

主文件：`core/internal/trellis/ocplatform/plugin.ts`（`go:embed` 见 ocplatform/embed.go:18,41，落盘为 `.opencode/plugins/specrune.ts`）。

## 1. 钩子注册（setup 闭包）— plugin.ts:559-583
| 钩子 | 处理器 | 作用 |
|---|---|---|
| `session.hook("prompt")` | `stashPrompt`（:571-573） | 暂存本会话最近一条用户 prompt（`workflow.state` 判跳过关键字用） |
| `session.hook("context")` | `injectContext`（:575-577） | **每轮注入** |
| `tool.hook("execute.before")` | `auditToolCall` + `writeShellTicket`（:579-582） | 只读审计 + shell 票据写端 |

文件头 :15-24 记录了钩子名（`session/prompt`、`session/context`、`tool/execute.before`）与 payload 形状。

## 2. injectContext 每轮实际调了什么 — plugin.ts:397-468

参数：`{ repoRoot, contextKey: "opencode_"+sessionID, platform: "opencode" }`（:399）。

调用序列：
1. **`session.context`，`mode: "split"`** — :404
   ```ts
   const split = await client.call<SessionCtxResult>("session.context", { ...params, mode: "split" }, repoRoot);
   ```
   一次拿 stable+volatile 两段（避免两次 git 成本，注释 :400-403）。响应形状接口 `SessionCtxResult`（:338-344）：`text/stable/volatile/status`。
2. **`workflow.state`** — :438-441（仅当 `ev.messages` 是数组）
   ```ts
   const wf = await client.call<WorkflowStateResult>("workflow.state", { ...params, prompt: lastPrompt.get(ev.sessionID) ?? "" }, repoRoot);
   ```
   响应形状 `WorkflowStateResult`（:346-350）：`block/skipped/status`。

拿到的东西怎么用：
- **stable** → push 进 `ev.system`（:408-431），前置 `cacheSet` 微缓存（:412-413）。稳定段进 system，前缀逐字节稳定。
- **volatile** → 与面包屑拼成一条 message push 进 `ev.messages`（:442-459），形状是 `{ id, role:"user", content:[{type:"text",text}], metadata:{specrune:true} }`（:453-458）。**必须是 `content` 不是 `parts`**（§23.2，测试 plugin_contract_test.go:167-175 锁死）。

## 3. 降级链

`HookBridge`（:126-276）：
- 熔断：连续 `MAX_SPAWN_FAILURES=3` 次 spawn 失败 → 冷却 `RETRY_COOLDOWN_MS=30_000`（:48-49,246-258）。
- 兜底超时 `BRIDGE_FALLBACK_MS=1500`（:112），**不是**预算；预算档位表只在 Go 侧 hookserve.go。
- 微缓存 `cache`（:134，上限 16 条 :270-275），键 `repoRoot|agent`（:260-262）。**是失败降级路径，不是加速器**。

injectContext 内的降级（:408-431）：
- split.ok 且 stable 非空 → 注入 system 并更新微缓存
- `!split.ok && reason !== "error"`（dead/timeout）→ 回退微缓存；无缓存则跳过
- split.ok 但 stable 为空 → 记“桥返回空段”跳过
- reason==="error"（桥应答了业务错误）→ 只记 debug，不回退缓存
- 易变段：`split.ok && volatile` 与 `wf.ok && block && !skipped` 各自判空，都空则跳过本轮
- 桥不在（非 error）时 `warnOnceBridgeDown()` 只告警一次（:464, 380-384）
- 任何异常被 try/catch 兜住并记 stderr（:465-467）

## 4. 与快照的关系

**当前逐轮路径不落任何快照**：injectContext 只调 `session.context` 与 `workflow.state`，二者在 Go 侧 `hookDispatch` 均不调用 `CompileContext`。契约断言也明确插件源码**不得出现** `"context.compile"`（plugin_contract_test.go:21-27）。
