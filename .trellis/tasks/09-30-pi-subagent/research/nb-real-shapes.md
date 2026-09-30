# NB（nicobailon/pi-subagents）实机载荷取证：派发接缝的真实形状

取证日期：2026-09-30。目的：给 §30.3 的「接缝形状」一段提供原始依据——初版适配器的
三处形状假设全错，本文是它们的对照底本。

## 1. 环境与做法

| 项 | 值 |
|---|---|
| 宿主 | pi 0.99.1（`pi -e <probe> -a -p --no-session --offline -nt`） |
| 扩展 | `npm:pi-subagents`（NB，nicobailon），用户级 package |
| 换装 | 临时把 packages 列表在 GG（`@gotgenes/pi-subagents`）↔ NB 之间来回换；取证后用 `trap` 还原了 pi 原始设置，GG 已装回 |
| 载体 | 探针扩展（`-e` 临时扩展，退出即删）+ `pi.events` 双向 RPC + `bash sleep` 撑 turn |

探测手法三件套，缺一不可：

1. **探针扩展**：`-e` 挂一个临时扩展，在 `init` 里注册 `pi.events.on(...)` 监听
   `subagents:rpc:v1:request` / `subagent:async-started` / `subagent:async-complete`，
   收到即 `console.error(JSON.stringify(...))`。落盘方式决定了能看见全部键——
   这里直接打整个 payload，不做字段挑选。
2. **`pi.events` RPC**：反向调用 NB 的方法面（`ping`/`spawn`/`status`）以取得回信。
   请求发 `subagents:rpc:v1:request`，回信按 `subagents:rpc:v1:reply:<requestId>`
   定址。**探针自己不能 emit NB 的方法**（NB 才是服务提供方），只能由真正的
   `subagent` 工具调用触发 spawn——所以 spawn 的回信是通过监听请求 + 在工具调用
   前后打点拿到的。
3. **`bash sleep` 撑 turn**：NB 的 run 要几十秒才回终态，而 `-p`（print）模式下一轮
   结束进程就退。在同一条 assistant turn 里串一条 `bash sleep 90`，让 turn 不结束、
   探针的异步监听有机会收到终态事件。

## 2. ping 回信（能力与通道自述）

```json
{ "version": 1,
  "data": {
    "version": 1,
    "methods": ["ping","status","manage","spawn","steer","interrupt","stop","resume","cost"],
    "capabilities": {
      "status": true,
      "statusProjection": { "version": 1, "untargeted": "in-memory-when-ready", "targeted": "executor" },
      "asyncSpawn": true, "steer": true, "stop": true, "resume": true,
      "processTerminalProof": { "version": 1, "lifecycleArtifactVersion": 3 },
      "cost": { "version": 1 } },
    "events": ["ready","request","replyPrefix","asyncComplete","childStatus","processTerminal"],
    "session": { "cwd": "<cwd>", "sessionId": "<sid>", "sessionFile": "<path>" } } }
```

两条事实值得单独记：

- `events` 是 NB **对自己通道名的自述**（`ready` 对应 `subagents:rpc:v1:ready`、
  `replyPrefix` 对应 `subagents:rpc:v1:reply:`、`asyncComplete` 对应
  `subagent:async-complete`），不是我们要订阅的完整通道名；`childStatus` 与
  `processTerminal` 本版没有对应载荷用到。
- `capabilities.status` 是唯一可直接消费的开关：它为 false 时 status RPC 不会有回信，
  轮询兜底纯属白跑一次往返。

## 3. spawn 回信：run id 在 `data.details.runId`

```json
{ "version": 1, "requestId": "<rid>", "method": "spawn", "success": true,
  "data": {
    "text": "Run fan-out: 1/64 used, …",
    "details": { "mode": "single", "runId": "<uuid>", "results": [],
                 "asyncId": "<aid>", "asyncDir": "<dir>",
                 "launchContractDigest": "<sha256>", "launchResolvedExtensions": [],
                 "context": "fresh", "timeoutMs": 900000, "deadlineAt": "<iso>",
                 "runFanoutBudget": { "used": 1, "limit": 64, "remaining": 63 },
                 "missionId": null, "missionPath": null, "mission": null } } }
```

**`data` 顶层没有 `runId`、也没有 `id`。** `details.asyncId` 是异步句柄，与 run id
不是同一个值，不能混用。

## 4. `subagent:async-started`

键：`lifecycleArtifactVersion, id(=runId), pid, sessionId, completionOwnerId, mode,
agent, task, goal, cwd, asyncDir, …`——**run id 只在 `id`**，没有 `runId` 键。

## 5. `subagent:async-complete`：终态词是 `state`，产出在 `results[].output`

键：`lifecycleArtifactVersion, id(=runId), runId, agent, mode, success:true,
state:"complete", summary:"specrune-research:\n好的", timeoutMs, deadlineAt,
results:[{ agent, sessionName, context:"fresh", output:"好的", outputState:"present",
success:true, sessionFile, model, usage, acceptance, status, summary, … }], outputs,
exitCode, timestamp, durationMs, totalTokens, totalCost, truncated, artifactsDir, cwd,
asyncDir, sessionId, completionOwnerId, sessionFile, intercomTarget,
notificationDeliveredAt, triggerTurn, intercomDelivered`。

要点：

- **没有 `outcome` 字段**，顶层也没有 `status`；终态词只有 `state:"complete"`。
- `id` 与 `runId` 同值并存（匹配时两个都认）。
- 顶层 `summary` 带 `"<agent>:\n"` 前缀，`results[].output` 才是干净产出。

## 6. status 回信：三个终态证据来源

请求：`{version:1, requestId, method:"status", params:{runId}}`——**参数键是 `runId`**。

```json
{ "version": 1, "requestId": "<rid>", "method": "status", "success": true,
  "data": {
    "text": "Status target: run …\nState: running\n…",
    "details": { "mode": "single", "results": [],
      "runFanoutBudget": { "used": 1, "limit": 64, "remaining": 63 },
      "lifecycleStatus": { "processTerminal": { "version": 1, "state": "pending",
                          "runId": "<rid>", "runnerProcessInstanceId": "<pid>" } },
      "spawnBudget": { … }, "activeAsyncCapacity": { … } },
    "fleet": { "version": 1, "entries": [ … ], "totalActive": 1, … },
    "asyncSnapshot": { "kind": "…", "version": 1, "generatedAt": "<iso>", "caps": { … },
      "omitted": 0,
      "runs": [ { "id": "<rid>", "kind": "async", "label": "…", "state": "running",
                  "startedAt": "<iso>", "updatedAt": "<iso>", "activity": "running",
                  "children": [] } ] } } }
```

`processTerminal.state` 的状态词表（实测四值）：`pending | observed | unknown |
not-started`。`observed` 表示 runner 进程确已退出——它是「run 结束了」的最后一道
兜底证据，但**不带成败语义**。

## 7. 三处错位与修法

| # | 初版假设 | 实测 | 症状 | 修法 |
|---|---|---|---|---|
| 1 | run id 在 `data.runId` | `data.details.runId` | run 照常跑完，但同步抛 `spawn reply carried no run id`，**成功被报成 failed** | 先读 `details.runId`，`details.asyncId`、顶层 `runId`/`id` 降为防御性退回项 |
| 2 | 终态词源 `outcome`（退到 `status`） | 顶层 `state` | 终态事件判不了 → 只能靠轮询兜底，事件路径整体失效 | 词源加 `state`；`success:false` 才作失败证据，`success:true` 不作成功证据 |
| 3 | status DTO 直接给 `status`/`output` 字段 | 证据分散在 `details.results` / `details.lifecycleStatus.processTerminal` / `asyncSnapshot.runs` | 轮询路径恒判不出终态，悬挂到超时 | 专用解析 `parseNbStatus`：run 快照 state → results[].success/output → processTerminal |
| 4 | 产出口径取顶层 `summary` | `summary` 带 `"<agent>:\n"` 前缀 | 模型收到带前缀的输出 | 优先 `results[].output`，`summary` 只作兜底 |

附带一条解析规则：三者都读不出成败词时，**仅在 `processTerminal.state === "observed"`
时按 failed 收敛**并注明「结果不可读」——不收敛等于无限等，谎报成功等于把失败当交付。

## 8. 结论与时效

- 形状随 NB 版本演进：本文记录的是 2026-09-30 探测到的 `pi-subagents` 0.x 行为，
  **不是** NB 的稳定契约。因此 §30.3 的解析实现保持防御式（多词源、多层退回项、
  判不了就不判），本文只作为「当前实现所对齐的形状」的凭据。
- 回归资产同步：e2e harness 的假 NB 夹具已按本文形状重建（见
  `core/internal/trellis/piplatform/testdata/e2e/harness.mjs` 顶部的 `nbPingData` /
  `nbSpawnData` / `nbStatusData` / `nbAsyncComplete` / `nbAsyncStarted`），并新增两条
  断言钉住错位 1 与 2。夹具若再漂回「形状假设」，整套回归会给不存在的接口背书。
