# 技术设计 — 注入流程修复

## 架构与边界

本任务只在两个边界上动刀，领域逻辑（编译、渲染、状态推导）仍全部留在 Go 一处：

```
Pi 进程内（extension.ts，transport 层）
  │  node:net 常驻 AF_UNIX 连接（移植自 .opencode/plugins/specrune.ts 的 DaemonClient）
  ▼
守护进程（Go，领域逻辑，单一实现）
  ├─ session.context（mode=stable | volatile | default）
  └─ workflow.state（逐轮面包屑）
```

- **TS 侧只做 transport 与会话状态缓存**，不解释任何字段含义（§4.3-5 单实现不变）。
- **不新增 RPC 方法**：复用 `session.context` / `workflow.state`，只给 `session.context`
  增加 `stable` / `volatile` 两个渲染模式；`default` 输出逐字节不变，CLI 与 OpenCode 不受影响。

## ⚠ 实施中发现的硬阻塞（2026-09-27，已实测）

**原 P0 方案（移植 OpenCode 的 `net` 常驻 socket 客户端）在 Pi 宿主上不可行。**

- Pi 由 **Node** 启动（`pi.ps1` / `pi.cmd` 均调用 `node dist/bundle/cli.js`），不是
  OpenCode 的 Bun。
- Node 在 Windows 上不支持 AF_UNIX：实测 `net.createServer().listen(<path>.sock)`
  与 `net.connect({path: <daemon.sock>})` 均返回 `EACCES: permission denied`
  （Node v26.10.0，Windows 11）。连 Node 自建自连都失败，与本仓库守护进程无关——
  libuv 在 Windows 把 `path` 当命名管道语义，开不了真正的 AF_UNIX 端点。
- 结论：Windows（本项目首要平台）上，Pi 扩展无法连守护进程的 AF_UNIX 套接字；
  照搬 OpenCode 实现会直接打断注入。OpenCode 之所以可行，是因为它跑在 Bun 上。

## 分层修复

### P0 修复后的方向（待裁决）：常驻 Go 子进程 stdio 桥

保留「逐轮不 spawn」的目标，但把 transport 换成跨平台可行的方案：

- 新增隐藏 CLI 子命令（如 `specrune hook-serve`）：从 stdin 读 Content-Length 帧请求、
  向 stdout 写帧响应，内含 `session.context` / `workflow.state` 的进程内实现（复用现有
  Go 函数，满足 §4.3-5 单实现）。
- 扩展在会话首次进入 SpecRune 项目时 spawn 一次，之后逐轮复用 stdin/stdout 管道；
  200ms deadline，子进程退出则带熔断重启。
- 跨平台单一路径，不依赖 Node 的 AF_UNIX，不引入新依赖，不违反 §10.2。
- 子代理 `context compile` 仍走 CLI 异步 `execFile`。

（备选：Windows 留 CLI spawn、POSIX 用 socket——但首要平台仍是每轮 spawn，不推荐。）

### 原 P0 方案（已废弃）

- 从 `.opencode/plugins/specrune.ts` 移植 `DaemonClient`：`node:net` + Content-Length 分帧 +
  `daemon.token` 令牌 + 连接复用 + 断线重连 + 200ms `callTimeoutMs`。
- 逐轮 `workflow.state` 与每轮 `session.context(volatile)` 走此连接；
  启动 `session.context` 同样走连接。
- 连接不可达/超时时**降级**：本轮只跳过本次注入，保留上一次的块（微缓存），不阻塞推理循环。
- 子代理的 `context compile` 仍走 CLI 异步 `execFile`（非逐轮，一次派发一次调用，
  带进程内兜底与单行 JSON 契约）——刻意保留，缩小 transport 重写的爆炸半径。
- 退役 `TURN_CACHE_MS` 的「1500ms 打补丁」语义，改为「同一轮 `before_agent_start`
  多次触发时的短合并窗口」，并在注释中写明它不是常驻连接的替代品。

### P1a：稳定上下文改用 pi 结构化 prompt 段

- 不再 `return { systemPrompt }`（那是 `forceSystemPrompt`，整体替换该 run 的 prompt）。
- 改为就地写入 `event.systemPromptOptions.sections["specrune-context"] = <stable 文本>`；
  pi 的 `buildSystemPromptSections` 会按名字包标签，`diffSystemPromptSections` 只在变化时
  向 transcript 追补 delta——既保住前缀缓存，又让 pi 自己拥有注入时机的决定权
  （`extensions.md:101` 的推荐路径）。
- section 内容前缀哨兵 `<!-- trellis-hook-injected -->`（§4.3-2）。

### D1：易变项拆出 systemPrompt，走 message 增量

- `session.context` 新增两个模式：
  - `stable`：DEVELOPER / PACKAGES / PATHS / schema 标记——每会话算一次，进 section。
  - `volatile`：GIT / CURRENT TASK / ACTIVE TASKS / MY TASKS——每轮取一次；
    与上一次逐字节不同才作为 append-only message 送达（哨兵包裹，`display:false`）。
  - `default`：保持现有 `RenderSessionText` 逐字节不变（CLI / OpenCode / `--json` 依赖）。
- 逐轮面包屑（`workflow.state`）仍走 message，与 volatile 块合并进同一条
  `specrune-runtime-context` 消息，只在合并文本变化时追加。

### P2a：预算记账修复

- `materialized` 增加显式 `Inlined bool`（内容是否真的进了块）。
- `materializeFile`：二进制与「总预算耗尽只留索引行」两种情形置 `Inlined=false`；
  截断但仍含正文置 `true`。
- `CompileContext` 循环改用 `if !m.Inlined` 判定 Dropped，删掉永不命中的字符串前缀嗅探。
- 补测试：预算耗尽 → 候选出现在 `Dropped` 且原因含「总预算已耗尽」；二进制同理；
  被截断但收入 → 出现在 `Entries`。

### P2b：会话标识重复检测覆盖非行首

- `hasContextExport` 改为整串匹配 `/TRELLIS_CONTEXT_ID\s*=/`（同时覆盖
  `export X=`、`X=`、`$env:X =`），避免 `cd x && export X=` 被二次前缀注入。

### P3：主会话注入带哨兵

- section 与 message 两条主会话注入均以 `INJECTION_SENTINEL` 起头（§4.3-2）。

### P3：缓存有界

- `startupCache` 与逐轮去重表按 LRU 设上限（如各 16 条），`session_shutdown` 仍全清；
  未发 shutdown 的宿主不再无界增长。

## 数据流与契约

```
before_agent_start
  ├─ root = resolveRoot(ctx)              // 仍按会话 cwd 解析
  ├─ childSession 闸门                     // 不变
  ├─ stable = client.sessionContext(mode=stable, contextKey, repoRoot)   // 缓存一次
  ├─ volatile = client.sessionContext(mode=volatile, contextKey, repoRoot)
  ├─ breadcrumb = client.workflowState(contextKey, repoRoot, prompt)
  ├─ sections["specrune-context"] = SENTINEL + stable
  └─ return { message } 仅当 volatile/breadcrumb 合并文本较上次变化
```

- contextKey 仍由 `getKey()` 解析（事件 → ctx → `TRELLIS_CONTEXT_ID` → 进程级兜底），
  RPC 显式传入。platform 缺省可不传（两个 handler 均以 contextKey 定位活跃任务）。
- 令牌每次调用现读 `daemon.token`，覆盖启动竞态与轮换。

## 兼容性 / 迁移

- `session.context` 的 `default` 输出不变 → CLI、OpenCode 插件、`--json` 不受影响。
- Go `materialized` 是包内私有结构，改字段无外部契约影响。
- 嵌入 `extension.ts` 与仓库内 `.pi/extensions/specrune/index.ts` 必须同步；
  `.trellis/.template-hashes.json` 会记录为「用户改过」，update 时逐项询问（预期行为）。
- 新增 TS 侧环境变量读取（`SPEC_RUNE_SOCKET`）已在 §13.3 登记；`HOME`/`LOCALAPPDATA`/
  `XDG_CACHE_HOME` 属 host-native，不进契约表。

## 权衡与取舍

- **保留 compile 走 CLI**：非逐轮，换取更小的改动面；若后续要统一，另立任务。
- **每轮取 volatile 会跑 git**：这是「不陈旧」的代价。用 200ms deadline 兜住最坏情况；
  若实测偏慢，再由 daemon 侧加短 TTL 缓存（本次不做，登记为风险）。
- **section 在任务切换时会追加一整段**：只有变化时才发生，符合 §4.3-1 的字节稳定目标
  （未变时不追加）。

## 回滚

- 全部改动在 `fix/injection-flow` worktree/branch 内；`git revert` 单提交即可。
- extension.ts 有嵌入副本，回滚需同时还原两处；`.pi/extensions` 可由 `specrune update` 重铺。
- Go 侧改动（context.go / sessionctx.go / handler.go）互相独立，可分别 revert。

## 机制前史（补记，2026-09-27）

本任务的「Node/Windows 不能用 AF_UNIX」不是新发现，是有前科的：

- `36ccd9c` 引入 `pi-extension/`（Node 直连 AF_UNIX 的 TS 扩展），其 README 已逐字记下
  「libuv 在部分 Windows 机器上直接报 EACCES」；`114d35b` 因「无人加载的平行实现」将其
  整体删除，Pi 回落逐轮 CLI，这堵墙随之被遗忘。
- 同批删掉的 `client.ts` 带一个可注入的传输层（`RpcClientOptions.dial`），即后来被
  反复提议的「通用传输层」——它建过、没人用、删了。结论：通用传输层属 YAGNI，真正
  缺的是「一条在每个宿主运行时都真能用的传输」，而不是抽象。
- §10.2 已明确否决 Win32 命名管道（选 AF_UNIX 的收益就是「命名管道工作量归零」）。

因此本次改走常驻 stdio 桥，而不是重提 socket / 命名管道 / 通用层。前史已同批补记到
需求规格 §4.3-3。
