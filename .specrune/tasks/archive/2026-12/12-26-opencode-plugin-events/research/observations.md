# 验证记录 · OpenCode 插件安装与工作流回执接入

| 证据项 | 内容 |
| --- | --- |
| 状态 | VERIFIED · 仅覆盖下述基线事实和隔离试验 |
| 基线 | SpecRune `15a8645c8d` 的本地工作树，含当时尚未提交的改动 |
| 时间 | 2026-12-26 |
| 来源 | 下列源码入口和上次调研的隔离实验 |

## 源码入口

- `plugins/opencode/package.json:6` 暴露安装命令。`plugins/opencode/src/plugin.ts:1025`、`plugins/opencode/src/plugin.ts:1061` 使用 setup 入口。
- `plugins/opencode/src/plugin.ts:951`、`plugins/opencode/src/plugin.ts:988` 为部分 shell 命令写会话票据，`core/internal/specrune/active.go:500` 在多票据冲突时不会猜测归属。

## 已观察到的行为

OpenCode 2.6.7 项目与全局安装均能注入。真实 shell 执行 task start 和 current 可生成正确指针。30 秒内多张相同目录票据会使绑定降级。1.18.13 需要不同入口，现有包安装成功但运行拒绝加载。上述测试使用本机回环服务，未连接真实用户会话。

## 证据边界

实验用临时项目和合成数据。进度回放、真实 CLI 测试和真实宿主加载分别记录。此处没有对计划中的功能作验收结论。

## 真实宿主基线复测 · 2026-12-26

用 OpenCode 2.6.7、本地固定流式响应及隔离配置执行真实 shell。原生包可通过 `./server` 入口加载，多个来源使用相同插件 ID 时只运行一次初始化。1.18.13 使用旧式 `server()`，原入口加载失败但进程退出码为零，需给出可操作的诊断。

同一个真实服务器上，两个客户端使用相同工具调用 ID，交错执行相同命令时，旧票据不能可靠地将命令绑定给各自会话。在一次性探针中，通过 `tool.transform` 保留每次执行的异步上下文，用 `shell.create.before` 的进程环境注入真实身份，两次命令均取到各自的会话，命令原文未变。必须结合会话、消息及调用身份区分请求。主会话身份可用 `session.get` 核实。

工具完成通知本身不能代表 shell 成功。退出 7 时仍收到 completed，结果内的 exitCode 为 7。后台命令返回 running、空退出码，子任务派发也可能返回 running。中止时可见执行信号的 aborted 或 interrupted 事件。不能向主任务归入子会话工具的成功。
