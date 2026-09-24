# pi-extension — SpecRune 的 Pi 扩展薄壳

把 SpecRune 守护进程的能力接进 Pi Agent：**会话握手**、**规范上下文注入**、**工具调用只读审计**、**子代理进度渲染**。

由 Pi 经 [jiti](https://github.com/unjs/jiti) 直接加载 TypeScript，**没有编译步骤**，也没有运行时依赖（devDependencies 只有 `typescript` 和 `@types/node`，用于类型检查）。

## 为什么这一层必须是 TS

守护进程和控制台是 Go，但有两件事 Go 做不到：

1. **注入**：上下文块要进 Pi 的 `systemPrompt`，这件事只有宿主侧的代码能做；
2. **子代理进度的可视化**：要调 Pi 自己的 `pi-tui`，Go 侧够不着。

所以扩展是薄壳：**协议、调度、状态都在 Go 侧**，这里只负责「把字节搬到 Pi 的 API 上」。

## 文件结构

| 文件 | 职责 |
|---|---|
| `src/types.ts` | 契约的子集，字段名严格对齐 `core/internal/ipc/methods.go` |
| `src/framing.ts` | LSP 风格 `Content-Length` 分帧的增量解析（对应 `core/internal/ipc/frame.go`） |
| `src/client.ts` | JSON-RPC 2.0 客户端：并发 id、调用超时、微缓存、通知分发 |
| `src/daemon.ts` | 套接字路径解析、惰性拉起守护进程 |
| `src/adapter.ts` | 隔离两版 Pi API（`@earendil-works` / `@mariozechner`） |
| `src/render.ts` | 子代理进度 TUI |
| `src/index.ts` | 三个生命周期钩子 + 对外 API |
| `scripts/smoke.ts` | 端到端冒烟测试 |

## 对外 API

```ts
sessionStart(raw)       // 会话开始：惰性拉起守护进程 + 握手
beforeAgentStart(raw)   // Agent 启动前：编译上下文并注入 systemPrompt
toolCall(raw)           // 工具调用：只记录，不拦截、不修改
getAuditLog()           // 审计环形缓冲（最多 256 条）
startSubagentTui(sink?) // 订阅 subagent.event 渲染进度；幂等
stopSubagentTui()
configureClient(cfg)    // 测试注入：覆盖传输目标与客户端选项
```

## 设计要点

**注入预算是硬约束。** 默认单次调用超时 200ms（见 `client.ts` 的 `callTimeoutMs`）。
超时不是错误，是一次降级：

```
守护进程活且快  → 用本次编译结果，并写入微缓存
守护进程慢/死了 → 用微缓存里「上一轮的块」
两者都没有      → 跳过本轮注入，不写任何东西
```

**微缓存按 `repoRoot|taskRef|agent` 分片，上限 16 份**（`client.ts` 的 `cacheSet`）。
长时间运行不会无界增长。

**没有任何路径能让扩展卡住 Agent 的推理循环。** 握手失败只告警；注入降级只是少一次注入。

## 已知限制

### Windows 上 Node 未必能用 AF_UNIX

Go 侧守护进程用 AF_UNIX 域套接字，而 libuv 在部分 Windows 机器上会直接报 `EACCES`
——连 `net.createServer().listen({ path })` 都不行。这不是 SpecRune 的问题：同一个
路径上，Go 写的 server 和 client 之间往返完全正常。

为此：

- `client.ts` 把**底层传输做成可注入的**（`RpcClientOptions.dial`）。协议逻辑跟传输层无关，
  换成什么流都能跑同一份代码；
- `daemon.ts` 对 `spawn` / `connect` 的 `'error'` 事件都挂了监听者——这两个分支在
  「守护进程不在」时必然触发，而 Node 会把没有监听者的 `'error'` 当成未捕获异常、
  直接终止宿主进程；
- `scripts/smoke.ts` 起一个本机回环上的 mock 守护进程来验证全部协议行为，并在本机能
  连上真实守护进程时自动补跑实时用例。

如果目标机器上 Node ↔ 守护进程不通，症状是每次注入都走降级（Agent 仍正常工作，
只是拿不到规范上下文），而不是崩溃。

### Pi API 未定版

需求规格 §8 写明 Pi 扩展 API 未定版，两种包名并存。`adapter.ts` 里的两版实现是
按规格描述的**最佳努力**，字段名标注了 `TODO(verify)`，需在真正接入对应 Pi 包时
按文档核对。换 Pi 版本只改 `adapter.ts`，握手 / 注入 / 缓存逻辑不动。

### 不要写参数属性

`jiti` 和 `node --experimental-strip-types` 只做**类型擦除**、不做语法转译。
`constructor(private x: T)` 这类 TS 参数属性会被原样保留成 JS 而抛 `SyntaxError`。
同样地，`enum` / `namespace` / 装饰器也都不能用。

## 验证

```bash
npm install
npm run typecheck          # tsc --noEmit
npm run smoke              # 端到端冒烟：分帧 + 协议 + 三个钩子 + TUI
```

冒烟测试会用**真实守护进程抓下来的响应字节**作为 golden vector（`scripts/smoke.ts`
里的 `REAL_PING_PAYLOAD`），确保 TS 侧的字段名跟守护进程实际输出对齐，而不是跟
注释里抄的那份定义对齐。
