# pi 扩展移除第三方 subagent 运输层，派发改由宿主工具

## Goal

删掉 `plugins/pi` 扩展里的 GG/NB 双适配器、接缝探测、降级文案与 `specrune_subagent` 工具，改为「扩展只识别宿主提供的派发工具、把派发纪律写进 prompt 稳定段」；同步改 `.specrune/spec` 的运输契约与引用网、Go/Node 一致性测试，以及三份 agent 定义与六份技能文案里对已删工具的指称。

起因：pi 本无内建 subagent，此前猜测的「pi 最新版支持了 subagent」不成立——用户实际看到的是 **billion-context 自己在 pi 里注册的 `acp_delegate`**（`/acp` 也是 bili 的命令，pi 文档与二进制里没有 acp）。既然派发本来就是模型对宿主工具的普通调用，扩展那约九百行裸接缝字面量（GG 的 `Symbol.for` 服务、NB 的 `subagents:rpc:v1:*` 信封）就只是耦合：任一家改接缝即断，且与宿主的 delegate 工具互斥（bili 见到 `pi-subagents` 安装会自行 stand-down，两套派发并存时两段 prompt 互相打架）。

## Confirmed Facts

### 一、宿主的派发面与角色语义不一样，不能一句话抹平

| 工具名 | 谁注册 | 角色从哪来 | 传什么 |
| --- | --- | --- | --- |
| `acp_delegate` | billion-context（`session_start` 里 `pi.registerTool`） | 写死的固定集合，`agent: "Role of the delegate. One of: reviewer, worker, researcher, planner, oracle"`，`AGENT_NAMES = Object.keys(AGENTS)` | 宿主角色；角色定义要靠任务文本让子代理自己去读 |
| `subagent` | pi-subagents（GG / NB） | `.pi/agents/<type>.md`，文件名即角色名 | `specrune-implement` 等角色名 |
| `Agent` | pi-subagents-lite | 同上 | 同上 |

实证：`acp_delegate` 全包搜不到 `.pi/agents` 的读取点，`pi.subagents.agents` 配置只给 per-role 的 `{model, thinkingLevel}` 默认值；传 `specrune-implement` 会被参数声明挡住。→ 派发指引必须按探测结果给两套措辞。

### 二、扩展删掉运输层后，curated context 的交付方式必须跟着变

原先扩展调 `specrune context compile` 拿单行 JSON，把 `context` 拼进 spawn 的 prompt、把 `snapshotId` 塞进工具结果 `details`。工具没了，这条链只能由子代理自己走：agent 定义正文（`.pi/agents/specrune-*.md`）必须写明「开工前先 `specrune context compile --role <r> --task <ref> --json`，读 `context` 字段，失败或为空先报缺口」。快照落盘时机、字段形状、目录格式都不变，变的是记录者。

### 三、守护测试是按「接缝字面量」写的，删代码后必须先写 spec 才能转绿

`TestSpecCheckGateRepoGoCommentsAreGreen` 要求 Go 注释里的 `req:` 标记都能解析到 spec 锚点。新测试引用 `req:subagents#subagent-host-dispatch` / `#host-dispatch-guard`，spec 未改时这两条必然悬空——**spec 与代码在同一提交里成对落地**，不是可选步骤。

## Requirements

1. `plugins/pi/src/extension.ts`：删运输层、双适配器、`registerTool`、`tool_result` 状态映射、`PiToolResult`/`SubagentInput`、角色表与派发编排；新增 `DELEGATE_TOOL_HINTS`、`detectDelegateTool(pi)`、`DISPATCH_SECTION = "specrune-dispatch"`、`dispatchBrief(tool)`；`before_agent_start` 无条件注入派发指引（桥不可用也注入）；`session_start` 按探测结果给出两种 notify 文案。
2. 三份 agent 定义（`plugins/pi/agents/*.md` + `.pi/agents/` 安装副本）补「Compile your curated context」；六份技能文案（embedded / `.agents` / Claude plugin 各两份）删掉 `skills` 参数括注，改指引主会话在派发 prompt 里点名。
3. spec：`subagents.md` 的运输契约整节换成 `{#subagent-host-dispatch}`（背景与裁决 / 识别与降级 / 派发指引载体 / agent 定义契约 / 守护 / 非目标）；`injection-chain.md` 的 `{#subagent-dispatch}` 与技能加载契约同步；`injection-runtime.md`、`engineering.md`、`backend/agent-plugin-contract.md`、`index.md`、`scope.md`、`guides/subagent-dispatch-thinking-guide.md` 的引用与措辞同步。
4. 测试：`pi_extension_bridge_test.go` 用反向守卫替换运输契约测试（接缝字面量出现即红）+ 正向钉住识别层；`agents_consistency_test.go` 的技能断言改口径；`plugins/pi/test/package.test.mjs` 断言扩展源码不含 `specrune_subagent`/`registerTool`/`SubagentTransport`。

## Acceptance Criteria

- [x] `plugins/pi/src/extension.ts` 不含 `registerTool`、`specrune_subagent`、`@gotgenes/pi-subagents`、`subagents:rpc:v1:`、`subagent:async-complete`、`interface SubagentTransport`，也不再有 `execFile`/`runCli` 死代码
- [x] 扩展能被 Node type-stripping 直接加载（`import()` 成功，default 为函数）
- [x] `.pi/extensions/specrune/index.ts`、`.pi/agents/*.md`、`.agents/skills/*` 与插件源字节一致
- [x] `go test -count=1 ./...` 全绿（2240 passed，8 packages）
- [x] `node --test plugins/pi/test/*.mjs` 全绿（43 passed）
- [x] `gofmt -l` 无输出；Go 注释里的 `req:` 标记全部可解析
- [x] 探不到派发工具的会话里，注入文案明说「就地做」且禁止声称派发过子代理

## Out of Scope

- 不引官方示例子进程运输（`examples/extensions/subagent`），不做进程内 `createAgentSession`：v0.1.1 否决过的自研 spawn 链路不复活。
- 不接管宿主的超时 / 取消 / 并发 / 失败标注（`acp_delegate_wait`、`_cancel`、`syncTimeoutMinutes`、`maxConcurrent` 归宿主）。
- 不依赖 bili 的 stand-down 判据与任何一家的服务符号、RPC 信封；不 import 宿主模块。
- 不动 Go core、hook-serve 桥、OpenCode / Claude / Codex / DSH 插件、ChildSessionGate 判据、ContextCompiler 与 `specrune context compile` CLI 契约。

## Open Questions

- 无。派发参数校验、失败语义、超时都已明确归属宿主；扩展侧只保留「识别 + 指引」。
