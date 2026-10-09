# Design — 子代理派发迁移到 pi-subagents 进程内机制

## 架构前后对比

```
旧：trellis_subagent ──execFileSync──> specrune CLI ──RPC──> daemon ──os/exec──> pi --mode json 子进程
     （主进程事件循环阻塞 0-30min）         （编译+spawn 一体，快照记在 spawn）

新：trellis_subagent ──execFile(异步)──> specrune context compile ──> 编译 JSON + 快照
     │
     └─getSubagentsService().spawn("trellis-<role>", 编译上下文+prompt)
          └─ pi-subagents 进程内子会话（复用运行时，live widget 显示进度）
               └─ pi.events: subagents:completed/failed(id) ──> getRecord(id).result ──> 工具结果
```

daemon 职责从「编译 + 派发 + 收割」收窄为「状态机 + 编译 + 快照」；运输层整体删除。

## 数据流与契约

### 1. `specrune context compile`（新子命令）

```
specrune context compile --role implement|check|research --task <ref> --context-key <key> --json
```

- stdout 输出单行 JSON：`{"role": "...", "task": "...", "context": "<编译产物全文>", "snapshotId": "..."}`。
- 编译逻辑 = 现 `subagent spawn` 里 spawn 前的编译步骤原样搬出（`internal/daemon/subagent.go` 中候选与物化部分，参考 `context.go` 的 `compileContext` 路径）。
- 快照记录（§4.4）在编译成功时落盘，`snapshotId` 回传——注入可观测性契约不变，只是记录时机从 spawn 提前到 compile。
- research 无 task 的既有豁免（`context.go:263`）保留：`--task` 省略时 research 走 spec 目录树概览，其余角色报错。
- 走 CLI 直连 daemon RPC（与现有 task 命令同路径）；预期耗时毫秒级。

### 2. 扩展派发路径（`trellis_subagent.execute`）

```ts
// 伪代码骨架
const svc = (await import("@gotgenes/pi-subagents")).getSubagentsService();
if (!svc) return textResult("需要 pi-subagents 扩展：pi install npm:@gotgenes/pi-subagents");

const compiled = await runCliAsync(["context", "compile", "--role", role, "--task", task, "--json"]); // execFile，非 sync
const { context, snapshotId } = JSON.parse(compiled);
const prompt = context + "\n\n---\n\n" + userPrompt;

const id = svc.spawn(`trellis-${role}`, prompt, { foreground: true, description });
const record = await waitForCompletion(svc, id, timeoutMs);   // pi.events 按 id 订阅 + 超时 abort
render(record);
```

- **waitForCompletion**：订阅 `SUBAGENT_EVENTS.COMPLETED` / `FAILED`，按 agent id 过滤，resolve 后 `getRecord(id)` 取终态；`timeout` 参数到点调 `svc.abort(id)`，结果标注 `state: "timeout"`。事件订阅在派发前完成，避免竞态窗口。
- **foreground: true** 的作用是让 pi-subagents 把它标记为前台（绕过并发队列、UI 内联渲染），服务本身仍然立即返回 id——等待逻辑在我们这边。
- **onUpdate**：首个 `subagents:started` 事件时推一次 "agent started"（可选）；完成通知 UI 由 pi-subagents 自己渲染，我们不重复做。
- 失败映射沿用现有语义：record.status 为 error/aborted → 工具结果 `isError: true`（现有 `tool_result` 钩子按 `details.state` 判定，保留该契约，state 取值改为 completed/failed/aborted/timeout）。

### 3. 递归闸门（替换 `SPECRUNE_SUBAGENT_CHILD`）

- 扩展初始化（注册工具与钩子之前）：从 pi 上下文取自己的 session 文件路径，读首行 JSON；含 `parentSession` 字段 → 判定子会话 → 不注册 `trellis_subagent`、不挂 systemPrompt/上下文注入钩子，直接 `return`。
- 该闸门同时覆盖 pi 的 `/fork`、`/clone` 会话（工作流工具不应在其中嵌套派发，语义正确）。
- 旧环境变量在 Go 侧（`childEnv`）与扩展侧的读取代码一并删除。
- 边界：会话文件在 session_start 时已创建（pi-subagents 先 newSession 再 bindExtensions），首行可读；读失败按「非子会话」处理并附 console 警告——闸门宁可漏关不可误关，误关会让主会话失去派发能力。

### 4. 不做的事

- 不用 `registerWorkspaceProvider`（全局唯一席位，不应被工作流占用）。
- 不传 `inheritContext`（子代理的上下文由 curated context 显式给定，继承父对话会引入噪音且绕过清单机制）。
- 不动 `.pi/agents/*.md`：工具约束、角色定义原样生效。

## 兼容与迁移

- `specrune subagent spawn` CLI 删除。全仓已核实无引用（skills/channel/文档无 `subagent spawn` 调用）。
- `ipc.SubagentSpawnParams` 与 `subagent.spawn` RPC 方法删除；`ipc/methods.go` 同步清理。
- `internal/daemon/subagent_test.go`、`pi_windows_test.go`：随被删代码改造或删除，保留其中仍适用的编译逻辑测试（搬到 compile 路径）。
- dogfood 实例 `.pi/extensions/specrune/index.ts` 由重建后的二进制重新落盘（`InstallPiPlatform` force 路径）。

## 回滚

单任务单分支，`git revert` 即可整体回退；规格 §2 决策记录注明裁决与放弃能力，回滚时同步回退规格。

## 风险

| 风险 | 缓解 |
|---|---|
| pi-subagents 未安装（新环境 init 后默认没有） | 工具报可操作错误；`specrune init` 的 notes 提示（install 侧加一行 note，低成本低风险） |
| 编译产物 + prompt 超 prompt 尺寸限制 | 编译侧已有单文件上限与总字节预算（§4.1），沿用量；超限时 compile 返回裁剪结果而非失败（现有行为） |
| 事件竞态（spawn 后才订阅漏掉完成事件） | 先订阅后 spawn；另以 getRecord 轮询兜底（500ms，仅作 fallback） |
| 子会话判定误判（读不到会话头） | 宁漏关不误关 + 警告日志 |
