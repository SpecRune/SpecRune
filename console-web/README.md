# SpecRune 控制台前端（console-web）

只读看板的前端，TS + Vite，**零运行时依赖**（vanilla TS，不引框架，避免给单二进制附带构建链负担）。

## 它做什么

与守护进程内嵌的只读 HTTP 服务（`core/internal/console`，监听 `127.0.0.1:7717`）通信，提供：

- 概览卡片（仓库 / 活跃任务 / 注入快照 / 子代理）
- 仓库列表 + 单仓库详情（活跃任务、任务表、规范覆盖）
- **注入快照回放**：逐条看命中规范与被裁候选及其原因
- **注入快照 diff**：选两份快照做行级差异，直接看出前缀缓存从哪一行失效
- 会话指针、子代理实例
- 通过 SSE（`/api/events`）实时刷新，守护进程不可用时回退磁盘直读
- **子代理实时活动条**：`subagent` 事件流式到达时即时显示角色 / 状态 / 百分比，
  不经刷新（进度是流式的，轮询只能拿到某一瞬间的快照）

## 开发

```bash
npm install
npm run dev      # 本地 dev server，配合已启动的守护进程（或 go run ./cmd/... console）
```

`npm run dev` 起的 dev server 代理到后端的 `127.0.0.1:7717`，因此开发时仍需有一个控制台后端在跑（可临时用 `go run ./cmd/specrune console` 启动）。

## 构建与内嵌

```bash
npm run build    # tsc 类型检查 + vite build
```

构建产物**直接输出到 `../core/internal/console/webroot`**，`core` 包通过 `//go:embed all:webroot` 内嵌进 `specrune-daemon` 二进制。因此：

- `core/internal/console/webroot/` 是**提交进仓库**的构建产物（go:embed 要求编译时目录存在，`go build ./...` 才能始终可编译）。
- 改了前端源码后，必须 `npm run build` 再 `go build`，否则二进制里还是旧页面。
- `base: "./"` 让资源走相对路径，看板部署在任意路径都能正确加载。

## SSE 事件

| 事件 | 负载 | 触发时机 |
|---|---|---|
| `changed` | `state.changed` 的原始 params，或兜底 tick 的 RFC3339 时间戳 | 守护进程广播「状态变了」，或 5s 兜底 tick |
| `subagent` | `subagent.event` 的原始 params（`id`/`role`/`event`/`percent`…） | 子代理跑出一步进度 |

后端只维持**一条**到守护进程的订阅连接，由所有 SSE 客户端共享再扇出给它们，
因此多开标签页不会增加守护进程的连接数，也不会让它重复推。

## 设计取舍

看板刻意保持「单文件、零依赖、可被无 npm 的机器打开审查」。如果未来引入框架，注意这会放大单二进制的附带体积——本项目的收益来自「交付速度」而非「体积最优」，但前端体积不该成为新的负担。
