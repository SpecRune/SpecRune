# 验证记录 · 为 Pi 和 OpenCode 提供可跟随的 SpecRune 工作流记录

| 证据项 | 内容 |
| --- | --- |
| 状态 | VERIFIED · 仅覆盖下述基线事实和隔离试验 |
| 基线 | SpecRune `15a8645c8d` 的本地工作树，含当时尚未提交的改动 |
| 时间 | 2026-12-26 |
| 来源 | 下列源码入口和上次调研的隔离实验 |

## 源码入口

- `plugins/pi/package.json:6`、`plugins/opencode/package.json:6` 有各自安装命令，现有安装器已支持项目及全局范围。
- `core/internal/cli/hookserve.go:253` 已处理 session.context 和 workflow.state。`core/internal/specrune/active.go:822` 写入会话的任务绑定。这些事实不足以单独证明每一步的执行结果。

## 已观察到的行为

OpenCode 2.6.7 和 Pi 1.6.0 均在隔离环境加载现有插件并注入工作流。使用宿主真实进程、本机固定响应服务，未使用真实用户对话。OpenCode 1.18.13 的安装返回成功但运行时拒绝当前插件入口。现有两个插件未提供完整 Goal 循环。

## 证据边界

实验用临时项目和合成数据。进度回放、真实 CLI 测试和真实宿主加载分别记录。此处没有对计划中的功能作验收结论。
