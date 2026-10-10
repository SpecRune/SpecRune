# SpecRune 对 `@gotgenes/pi-subagents` 的依赖面清单与全链路时序

调研基线：worktree `SpecRune-subagent-compat`（branch `research/subagent-compat`，基线 85fd6cf）。
扩展源码以主仓 `/mnt/c/Users/jiasui/Documents/Repos/SpecRune/.pi/extensions/specrune/index.ts` 为准，
已 diff 确认与 worktree 内嵌源 `core/internal/trellis/piplatform/extension.ts` **逐字节一致**。
pi-subagents 包版本：**21.8.1**（`~/.pi/agent/npm/node_modules/@gotgenes/pi-subagents`，下称 PS）。

---

## 1. 依赖面清单（每条带 文件:行号）

### 1.1 服务发现：Symbol 全局键

| # | 依赖项 | SpecRune 侧 | pi-subagents 侧 |
|---|---|---|---|
| D1 | 服务键 `Symbol.for("@gotgenes/pi-subagents:service")` | `index.ts:294`（`SUBAGENTS_SERVICE_KEY`） | `src/service/service.ts:169`（`SERVICE_KEY`），`publishSubagentsService`/`getSubagentsService`（:172-184） |
| D2 | 发现方式：`globalThis[symbol]`，**不走动态 import** | `index.ts:296-302`（`getSubagentsService`，注释说明原因：扩展在项目目录，模块解析看不到 agent 级 npm 树） | 发布/注销由 PS 扩展入口管理（`unpublishSubagentsService` 在 shutdown/reload 时调用） |

### 1.2 服务接口：扩展只声明结构化子集

扩展 `index.ts:285-293` 自声明 `SubagentsService`（TS 结构化类型，真服务实现更多方法即可）：

| # | 方法 | SpecRune 侧用法 | PS 侧定义（`src/service/service.ts`） |
|---|---|---|---|
| D3 | `spawn(type, prompt, options?) → string`（立即返回 id） | `index.ts:666`（`dispatchSubagent` 内） | `service.ts:117`；适配层 `src/service/service-adapter.ts:60-81` 转 `manager.spawn` |
| D4 | `getRecord(id) → SubagentRecord \| undefined` | 500ms 轮询兜底 `index.ts:633-641` | `service.ts:120` |
| D5 | `abort(id) → boolean` | 超时/信号中止时 `index.ts:646, 653` | `service.ts:126` |
| — | 未使用的其余方法：`listAgents / steer / resume / waitForAll / hasRunning / registerWorkspaceProvider` | — | `service.ts:119-149`。规格 §4.5 明确不用 `registerWorkspaceProvider`（全局唯一席位）与 `inheritContext` |

SpawnOptions 实际消费的字段（PS `service.ts:103-113` 全集为 `description / model / maxTurns / thinkingLevel / inheritContext / foreground / bypassQueue`）：

| # | 字段 | SpecRune 传值 | PS 侧语义 |
|---|---|---|---|
| D6 | `foreground: true` | `index.ts:666` 硬编码 | `service-adapter.ts:74-80`：转成 `background: {kind:"explicit", isBackground:false}` → **绕过并发队列、不广播完成 nudge**（`subagent-manager.ts:296-323`「Foreground agents bypass the concurrency queue」）。服务 spawn 仍立即返回 id，等待逻辑在扩展侧 |
| D7 | `description` | `index.ts:989`（`"${agent}: ${prompt.slice(0,80)}"`） | 进入 record 与事件 payload |

### 1.3 数据形状：SubagentRecord 与状态词表

| # | 依赖项 | SpecRune 侧 | PS 侧 |
|---|---|---|---|
| D8 | record 字段子集 `id/type/status/result/error` | `index.ts:277-284`（自声明 `SubagentRecord`） | `service.ts:53-76` 全集多出 `description/isBackground/pendingQuestion/toolUses/turnCount/maxTurns/startedAt/completedAt/lifetimeUsage/compactionCount/outputFile` |
| D9 | `SubagentStatus` 七值词表 `queued\|running\|completed\|steered\|aborted\|stopped\|error` | `index.ts:280`（类型注解）+ `index.ts:305`（`TERMINAL_STATES = {completed, aborted, stopped, error}`） | `src/lifecycle/subagent-state.ts:24-31`；终态判据 `isTerminalErrorStatus = error|stopped|aborted`（:44-46），`isActiveStatus = running|queued`（:39-41） |
| D10 | 终态映射：completed→成功；error→failed；aborted/stopped→aborted | 事件路径 `index.ts:625-631`；轮询路径 `index.ts:633-641`；结果呈现 `index.ts:1013-1033` | `subagent-state.ts:43`「excludes the successful steered」 |

**已知缝隙（steered）**：`markSteered` 是终态（置 `completedAt`，`subagent-state.ts:302-310`），但 `steered ∉ TERMINAL_STATES`。正常路径安全：steered 非错误 → PS 走 `subagents:completed` 事件（`src/observation/subagent-events-observer.ts:46-54`），扩展的 completed handler 一律 `finish("completed")`。但**事件丢失、退化为纯轮询时**，`steered` 记录永远不会命中轮询终态集合，等待悬挂到 timeout。抽象运输层时应把「终态词表」作为接口的一部分显式定义，而不是散在轮询集合里。

### 1.4 事件通道与 payload

| # | 依赖项 | SpecRune 侧 | PS 侧 |
|---|---|---|---|
| D11 | `pi.events.on("subagents:completed")` / `("subagents:failed")` | `index.ts:625-631`；**先订阅后 spawn**，两者在同一轮事件循环同步完成（`index.ts:666` spawn 在订阅之后） | `subagent-events-observer.ts:38-54`：completed/failed 由**同一观察者**按 `record.isTerminalError()` 二选一发出 |
| D12 | payload 形状：至少 `{id, status, result?, error?}`，扩展按 `id` 匹配、按 `status` 细分 | `index.ts:614-619`（`matches` 按 id）、`index.ts:625-631` | `src/observation/notification.ts:166-185`（`buildEventData`：id/type/description/result/error/status/toolUses/durationMs/tokens） |
| D13 | `pi.events.on("subagents:started")`（仅进度展示） | `index.ts:668-672` | `subagent-events-observer.ts:36-41` |
| — | 未订阅：`subagents:created / resuming / resumed / compacted / update` | — | `service.ts:156-167`（`SUBAGENT_EVENTS` 常量）+ observer 各 handler |

事件经 `pi.events`（宿主总线）而非 PS 内部 emitter：扩展只依赖宿主的 `pi.events.on` 返回退订函数这一宿主契约（`index.ts:621-624`）。

### 1.4b 子会话创建机制（递归闸门的物理基础）

| # | 依赖项 | SpecRune 侧 | PS 侧 |
|---|---|---|---|
| D14 | 子会话经 `sessionManager.newSession({parentSession})` 创建，会话头首行含 `parentSession` 字段 | `index.ts:37-44`（文件头契约 3 详注）、`index.ts:444-456`（`isChildSession` 读 `ctx.sessionManager.getHeader().parentSession`）、`index.ts:686-696`（session_start 判定 + `setActiveTools` 摘除 `specrune_subagent`） | `src/lifecycle/create-subagent-session.ts:261`（`sessionManager.newSession({ parentSession: params.parentSession?.parentSessionId })`）。同一机制亦被 pi 的 /fork、/clone 使用——判据不是 PS 专属，是「pi 进程内子会话」的共性 |

### 1.5 agent 定义的加载归属

| # | 依赖项 | SpecRune 侧 | PS 侧 |
|---|---|---|---|
| D15 | `.pi/agents/<type>.md` 文件存在性校验 | `index.ts:512-518`（`hasDefinition`）、`index.ts:908-915`（缺定义时报错并指引 `specrune init --platform pi`） | `src/config/custom-agents.ts:17-29`：项目 `<cwd>/.pi/agents/*.md`（高优先）+ 全局 `$PI_CODING_AGENT_DIR/agents/*.md`（低优先），项目覆盖全局 |
| D16 | **类型名 = 文件名**（`basename` 去 `.md`），front-matter 的 `name:` 字段**不被读取** | 三份定义文件的 `name:` 只是文档性重复 | `custom-agents.ts:44`（`const name = basename(file, ".md")`）；`agent-types.ts:66-69` `resolveType` 大小写不敏感 |
| D17 | front-matter 字段 `description` / `tools`（工具约束由 PS 原生加载，SpecRune 不维护第二份角色定义） | `core/internal/trellis/piplatform/agents/specrune-{implement,check,research}.md`（embed 源，init 落盘） | `custom-agents.ts:56-76` 全集：`display_name / description / tools / model / thinking / max_turns / prompt_mode / inherit_context / run_in_background / locked / enabled`；tools 经 `BUILTIN_TOOL_NAMES` 白名单过滤 |
| D18 | 格式归属：**pi-subagents 自有约定，不是 pi 原生**。pi 本体资源类型只有 extensions/skills/prompts/themes（`pi-coding-agent` dist `package-manager.js` 的 `addAutoDiscoveredResources`），官方 docs 无 `.pi/agents`；内置默认 agent 仅 `general-purpose / Explore / Plan`（`agent-types.ts:31`） | 扩展的 `hasDefinition` 检查本质上是在预判 PS 的加载结果，防止「派发了但 PS 解析不到」 | 同上 |

### 1.6 部署前提

| # | 依赖项 | SpecRune 侧 |
|---|---|---|
| D19 | pi-subagents 已安装且启用（用户级 `packages` 列表含 `npm:@gotgenes/pi-subagents`；主仓环境已装，版本 21.8.1） | 服务缺失时不静默失败：`index.ts:928-940` 返回含安装指引（`pi install npm:@gotgenes/pi-subagents`）的 isError 结果 |

### 1.7 与派发相邻但**非** pi-subagents 依赖的契约（易混淆，单列）

- **Go CLI 编译契约**：`execFileAsync(BIN, ["context","compile","--role",role,"--json","--context-key",key, ...])`，超时 `CLI_TIMEOUT_MS=20000`（`index.ts:62, 941-961`）。这是 §4.5 定义的 SpecRune 自有契约，任何运输层都必须先走这一步。
- **注入哨兵**：prompt 拼接 `"${INJECTION_SENTINEL}\n${context}\n\n---\n\n${prompt}"`（`index.ts:996-999`），哨兵 `<!-- trellis-hook-injected -->` 与 Go 侧 `trellis.InjectionSentinel` 同值（`core/internal/trellis/context.go:215-219`）。
- **宿主工具面**：`pi.registerTool / pi.on / pi.events / getActiveTools / setActiveTools` 是 pi 宿主契约（`docs/extensions.md:164,184`），随运输层更换不消失。

---

## 2. 子代理全链路时序（当前实现）

```
主会话（pi 主进程）
│
├─ [启动] pi 加载扩展（.pi/settings.json → ./extensions/specrune/index.ts）
│    工厂阶段：registerTool("specrune_subagent") 先注册（此时拿不到会话身份）
│
├─ [session_start]
│    isChildSession(ctx)：读 sessionManager.getHeader().parentSession
│    ├─ 子会话 → setActiveTools 摘除 specrune_subagent；before_agent_start 全部短路
│    │            （递归闸门：宁漏关不误关，读失败按主会话处理并告警）
│    └─ 主会话 → 项目判定（.trellis/ 目录存在）→ ui.notify 提示可用
│
├─ [每轮] before_agent_start：per-call stdio 桥注入（与派发无关，略）
│
└─ [模型调用 specrune_subagent]
     ① 入参校验（类型化）
        normalizeAgent → AGENT_ROLES 白名单 → hasDefinition(.pi/agents/<name>.md)
        非法角色/缺定义 → isError 文本返回，不开工
     ② getSubagentsService()（globalThis[Symbol.for("@gotgenes/pi-subagents:service")]）
        缺失 → isError + 安装指引（不静默失败）
     ③ 编译（异步 execFile，CLI_TIMEOUT_MS=20s）
        specrune context compile --role <r> --json --context-key <key> [--task <ref>]
          → Go: cmdContextCompile（cli/context.go:183）→ trellis.CompileContext
            （manifest/artifact 物化 → 预算裁剪 → Entries/Dropped → hash/Stable
              → SnapshotRecord{Kind=subagent} 落盘 .trellis/.specrune/snapshots/）
          → 单行 JSON {role, task, context, snapshotId}
        编译失败/空块 → isError，不产生半截派发；快照已在编译成功处落盘
     ④ 派发（dispatchSubagent, index.ts:582-676）
        ④-1 先订阅 pi.events："subagents:completed" / "subagents:failed"（按 id 匹配）
        ④-2 启动 500ms 轮询 getRecord（事件丢失兜底；TERMINAL_STATES 判定）
        ④-3 timeout>0 → setTimeout 到点 abort + finish("timeout")
        ④-4 AbortSignal 中止 → abort + finish("aborted")
        ④-5 svc.spawn(agent, 哨兵+context+\n\n---\n\n+prompt,
                      {foreground:true, description})
              → PS service-adapter → manager.spawn（foreground 显式非后台：
                 绕过并发队列、不广播 nudge；spawn 同步返回 agentId）
        ④-6 补订 "subagents:started" → onUpdate 进度
     ⑤ 子会话（同进程内新 pi 会话）
        PS create-subagent-session：newSession({parentSession}) → 加载
        .pi/agents/<type>.md（front-matter tools 约束 + 正文 systemPrompt）
        → 跑完任务 → 终态写入 record；观察者发 completed/failed 事件
     ⑥ 等待收敛（事件优先、轮询兜底、超时/中止三重保险，settled 一次性）
        终态映射：completed→completed；error→failed；
                  aborted/stopped→aborted；（steered 走 completed 通道）
        工具结果 details = {kind:"specrune-subagent", state, agent,
                           subagentId, snapshotId, task}
     ⑦ tool_result 钩子：state ∈ {failed, aborted, timeout} → isError:true
        （子代理失败必须如实标出，防止模型基于「检查过了」继续走）
```

时序要点：

1. **订阅先于 spawn**：④-1 与 ④-5 在同一轮事件循环里同步完成，事件派发不可能插进中间（`index.ts:571-581` 函数注释）。
2. **编译与派发解耦**（§4.5 两步模型）：快照落盘在编译成功处，派发方崩溃后快照仍可反查（规格 §4.4）。
3. **等待逻辑在扩展侧**：PS 的 `spawnAndWait`（`subagent-manager.ts:305-323`，含 record.claim() 抑制广播）**未被使用**——扩展用 `spawn` + 自管等待，因此完成 nudge 的抑制靠 `foreground:true` 的显式非后台语义，而非 claim。
4. **递归闸门只关「派发工具 + 注入」**：`tool_call` 的 TRELLIS_CONTEXT_ID 身份注入在子会话里**保留**（身份通道，非工作流注入，`index.ts:813-819` 注释）。

---

## 3. 佐证与守卫测试

- `core/internal/cli/pi_extension_bridge_test.go`（159 行）：文本断言全部集中在**逐轮注入桥**（bash/powershell 双拦截、TRELLIS_CONTEXT_ID、per-call 桥、无常驻状态、无 TS 侧预算常数）。**没有任何断言涉及 subagent 派发区域**——改运输层不会触碰现有守卫，但按该文件的模式，新契约应补同类断言。
- 状态词表、事件名、Symbol 键三者在扩展内都是**字面量**（无 import），改 PS 侧任一名称不会编译失败，只会静默失联——这是依赖面里最脆的三处（D1/D9/D11），抽象时应集中为单一常量区并配文本守卫。
