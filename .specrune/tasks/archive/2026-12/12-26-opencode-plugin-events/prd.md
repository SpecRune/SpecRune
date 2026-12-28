# OpenCode 插件安装与工作流回执接入

## Goal

提供 OpenCode 2.x 原生插件入口，保留现有安装方式，核验版本兼容、并发会话绑定与真实工具回执。

## 接手顺序

等待 `12-26-workflow-receipts`。与 Pi 子任务共用样例但不相互阻塞。向 dsh-workflow-lite 的 `12-26-app-follow-integration` 提供 OpenCode 候选包及加载验证方式。

本任务仅保存在本地，未关联 Issue。直接读取本目录的三份 Markdown。项目仍使用在线追踪配置，未经另行授权不要执行 tracker push、adopt 或发布操作。

## Confirmed Facts

- `plugins/opencode/package.json:6` 暴露安装命令。`plugins/opencode/src/plugin.ts:1025`、`plugins/opencode/src/plugin.ts:1061` 使用 setup 入口。
- `plugins/opencode/src/plugin.ts:951`、`plugins/opencode/src/plugin.ts:988` 为部分 shell 命令写会话票据，`core/internal/specrune/active.go:500` 在多票据冲突时不会猜测归属。

## Requirements

- 为 OpenCode 2.x 提供宿主可加载的原生包入口，保留现有 `.opencode/plugins/specrune.ts` 和全局安装路径。多种来源并存时避免重复注册。
- 新事件显式传递宿主会话身份与工作目录，以真实完成通知配对工具请求。保留旧票据兼容，出现歧义时明确降级。
- 安装与运行时能力分开诊断。对不兼容版本给出升级或可用入口提示，不能只根据安装退出码报告运行正常。

## 交付物

- OpenCode 原生插件入口、安装兼容和能力诊断。
- 显式会话关联与实际工具结果适配。
- 跨版本、并发、停用、重装测试和联调说明。

## 验收标准

- [x] 在真实 2.x 进程中验证原生包、全局、项目三种路径分别可加载，观察到稳定上下文和工作流注入。重复安装和升级不产生双重回调。
- [x] 对 1.18.13 或等效旧入口夹具复现不兼容，并得到可操作提示或实际兼容证明。插件列表为空不单独作为加载失败依据。
- [x] 同一仓库两会话在 30 秒内交错调用 start、current 等命令，明确身份的事件各归其主。身份不足时不写入错误任务。
- [x] 工具失败、取消、缺失完成回执、子代理和工作树切换不会被解释为主任务成功。断开后活动可失效。
- [x] 制品可按来源安全卸载与重装，保留用户修改。交付兼容矩阵、脱敏记录及 CLI 和 App 都能回放的样例。

## Out of Scope

不承诺所有旧版均支持，不修改 OpenCode 本体，不篡改用户 shell 命令，不自动发送后续消息或启动后台目标循环。

## Open Questions

无阻塞规划的问题。开始实施前按项目工作流确认范围与前置条件。
