# 为 Pi 和 OpenCode 提供可跟随的 SpecRune 工作流记录

## Goal

定义与宿主和画布解耦的工作流记录，补齐 Pi 和 OpenCode 插件安装、会话关联、执行结果和跨版本验收。

## 接手顺序

协调任务。用 `specrune task next 12-26-host-workflow-events` 查看顺序。先完成 `12-26-workflow-receipts`，随后可各自交付 Pi 和 OpenCode。对应桌面项目 dsh-workflow-lite 的 `12-26-app-host-follow`。后续 `12-26-shared-goal-guard` 独立排期。

本任务仅保存在本地，未关联 Issue。直接读取本目录的三份 Markdown。项目仍使用在线追踪配置，未经另行授权不要执行 tracker push、adopt 或发布操作。

## Confirmed Facts

- `plugins/pi/package.json:6`、`plugins/opencode/package.json:6` 有各自安装命令，现有安装器已支持项目及全局范围。
- `core/internal/cli/hookserve.go:253` 已处理 session.context 和 workflow.state。`core/internal/specrune/active.go:822` 写入会话的任务绑定。这些事实不足以单独证明每一步的执行结果。

## Requirements

- 在不依赖桌面 App 的情况下提供稳定的工作流记录，同时覆盖手动推进和授权运行。保留现有插件命令、技能、上下文和子代理行为。
- 将平台版本差异、插件入口和会话事件适配放回各自插件。CLI 提供可演进的数据语义，不依赖某一画布、仓库布局或模型。
- 让桌面消费者能区分“已安装、已加载、有绑定、正在运行、执行成功、失败或停止”。样例应可在没有宿主或账号的环境中复验。

## 交付物

- 通用工作流记录和跨项目可用的契约样例。
- Pi 扩展与安装、回执验证。
- OpenCode 插件与安装、版本及并发验证。

## 验收标准

- [x] 公共记录与两种宿主的子任务都有验收证据，旧 CLI 或插件缺少新能力时继续原有工作，不产生虚假活动。
- [x] 两端均从打包制品实测项目与全局加载、重复安装、更新、停用和卸载。原生入口与既有安装器不会双重注册。
- [x] 同仓两会话及不同工作树并发时归属明确，工具调用有可核对的结果或明确未知状态，失去身份时不猜测、不串线。
- [x] 交付版本化正反例、兼容矩阵与端到端说明，供独立消费者校验。Codex、DSH、Claude Code 既有接口回归通过。

## Out of Scope

不实现桌面窗口、画布和控制接口，不恢复旧 DSH 面板或其进程内专用桥，不启动模型、不常驻后台服务、不自动发布 npm 包。无人值守执行另行验收。

## Open Questions

无阻塞规划的问题。开始实施前按项目工作流确认范围与前置条件。
