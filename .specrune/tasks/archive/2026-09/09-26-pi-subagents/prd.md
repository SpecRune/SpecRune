# PRD — 子代理派发迁移到 pi-subagents 进程内机制

## Goal

自研子进程派发链路（extension → CLI → daemon RPC → 平台相关 pi 解析 → 子进程）存在结构性缺陷：扩展用 `execFileSync` 同步等待子代理跑完，阻塞 pi 主进程事件循环，派发期间整个终端卡死；且每个子代理都是一次完整的 pi 冷启动（加载全部全局包与 MCP server）。本次把 spawn 运输层替换为 pi-subagents 的进程内派发（SubagentsService），daemon 收窄回它真正的价值：任务状态机 + 上下文编译 + 注入快照。

## Confirmed facts

**自研链路的病灶（已实锤）**
- 卡死直接原因：`.pi/extensions/specrune/index.ts:164` 的 `execFileSync`，上限 30 分钟（`SPAWN_TIMEOUT_MS`），期间 pi 事件循环完全阻塞、TUI 失去响应。
- 子代理 = 完整 `pi --mode json` 冷启动，加载全部全局包（pi-subagents、MCP 适配器等），启动慢且每个子代理重复烧上下文。
- daemon socket 有约 3 次/秒的连接重连洪水（`daemon.log` 28 分钟 5200 行"连接结束: EOF"）。
- 会话身份握手脆弱：降级模式下活跃任务指针不持久化，派发必须手动传 task ref。
- Windows 专有补丁已积累两处（`pi_windows.go` shim 解析、`hideSubagentWindow` 窗口隐藏）。

**pi-subagents 能力（已核实 `public.d.ts`）**
- `getSubagentsService()` 经 `Symbol.for` 发布在 globalThis，动态 import 可取；未安装时返回 undefined。
- `spawn(type, prompt, options?)` 立即返回 agent id；`options` 支持 description/model/maxTurns/thinkingLevel/inheritContext/foreground/bypassQueue。**没有** systemPrompt/cwd/tools 参数——curated context 只能进 prompt，工具约束走 `.pi/agents/*.md` frontmatter（已存在）。
- `getRecord(id)` 返回状态快照（含 result）；`SUBAGENT_EVENTS.COMPLETED/FAILED` 经 `pi.events` 广播（extensions.md:84 确认 `pi.events` 为跨扩展通信通道）。
- 自带 live 进度 widget、steer、resume、并发上限（后台默认 4）。

**递归闸门的替代方案（已核实）**
- 子进程方案靠 `SPECRUNE_SUBAGENT_CHILD` 环境变量，进程内子会话与父共享环境，失效。
- pi 会话头记录 `parentSession` 字段（session-format.md:72-75，`newSession({parentSession})` 创建的会话），扩展读自己会话文件首行即可判定"我是子会话"。pi-subagents 的子会话正是经 `newSession({parentSession})` 创建（`create-subagent-session.ts`），且子会话会 `bindExtensions` → specrune 扩展会在子会话中重新初始化，闸门必须在扩展初始化处生效。

**删除范围（已核实无外部依赖）**
- channel 子系统与全部 skills 不引用 `subagent spawn` CLI，删除不波及。
- 待删：daemon 的 spawn 编排（`internal/daemon/subagent.go`、`pi.go` 的 `buildSubagentCommand`/`ResolvePiCommand`/`childEnv`/`hideSubagentWindow`、`pi_unix.go`/`pi_windows.go`、`ipc` 对应方法、CLI `subagent spawn` 命令及其测试）。
- 待保留：daemon 的任务状态机、上下文编译（现为 spawn 内部步骤，需独立成 `specrune context compile` 子命令）、注入快照记录（§4.4 契约不变，记录时机从 spawn 移到 compile）。

## Requirements

1. **规格先行**：
   - `docs/需求规格.md` §2 新增决策记录：运输层换 pi-subagents 的裁决、理由（卡死/冷启动/维护成本）、明确放弃的能力（主会话崩溃后子代理继续存活——进程内子代理随主进程消亡）。
   - §4.5 重写为进程内派发契约：编译-派发两步模型、事件等待、闸门新语义。
2. **daemon/CLI**：新增 `specrune context compile --role <r> --task <ref> --json` 子命令，返回编译后的上下文 JSON 并记录注入快照；删除 §Confirmed facts 中列出的 spawn 编排代码。
3. **扩展重写**（`.pi/extensions/specrune/index.ts` + 模板源 `piplatform/extension.ts`）：`trellis_subagent` 改为——异步调 `context compile`（execFile，非 sync）→ `svc.spawn("trellis-<role>", 编译上下文 + 用户 prompt, { foreground: true, description })` → 订阅 `SUBAGENT_EVENTS` 按 id 等待完成 → `getRecord(id).result` 作为工具结果返回；`timeout` 参数映射为超时 `svc.abort(id)`；服务缺失（undefined）时报可操作错误（提示安装 `@gotgenes/pi-subagents`）。
4. **递归闸门替换**：扩展初始化时读自己会话文件首行，含 `parentSession` 则不注册 `trellis_subagent`、不做工作流上下文注入；删除 `SPECRUNE_SUBAGENT_CHILD` 相关代码。
5. **CLI 调用全部异步化**：扩展内不再有任何 `execFileSync`。
6. **agent 定义不动**：`.pi/agents/trellis-*.md` 原样（pi-subagents 按 type 名原生加载）。
7. **dogfood 同步**：重建二进制后刷新本仓库 `.pi/extensions/specrune/index.ts`。

## Acceptance Criteria

- [ ] `specrune context compile --role implement --task <ref> --json` 返回编译上下文 JSON，且 daemon 侧注入快照有记录。
- [ ] 派发 trellis-implement 执行一个轻任务：**派发期间 TUI 保持响应**（工具执行中键盘输入不丢失、进度可见），完成后结果完整出现在工具结果里。
- [ ] 子会话内无 `trellis_subagent` 工具、无工作流上下文注入（读子会话转录验证）。
- [ ] 未安装 pi-subagents 时，工具返回含安装指引的错误而非静默失败。
- [ ] `grep -r "SubagentSpawn\|execFileSync\|SPECRUNE_SUBAGENT_CHILD" core/ .pi/` 零命中（测试文件中的针对性改造除外）。
- [ ] `go build ./...` 与 `go test ./...` 通过（core/ 下）。
- [ ] 规格文档无内部矛盾（§2 决策、§4.5 契约、§4.4 快照三处一致）。

## Out of scope

- 上一任务 `09-26-trellis-research`（触发文案）：挂起，改动点在本任务落地后依然成立，届时以新机制派发作为其验收路径。
- channel 子系统（worker 派发是独立机制，未受影响）。
- steer / 后台并行 / resume 的工具参数暴露（服务已具备，工具面暂不加，避免一次变更多）。
- socket 重连洪水排查（与派发无关的独立病灶，另行处理）。

## Open questions

无。
